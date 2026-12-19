#!/usr/bin/env python3
"""VibeTube relay: a plain reverse proxy for video bytes (stdlib only).

Run this on a host that can reach *.googlevideo.com. The VibeTube server (STREAM_RELAY=http://<this host>:8800) then fetches
GET /stream/<id> from here instead of from googlevideo.com directly.

Endpoints
  GET  /healthcheck        -> {"ok": true, "service": "vibetube-relay"}  (never needs a token)
  GET  /api/resolve?id=ID  -> JSON {id,title,author,duration,source,url,mimeType,quality,expires}
  GET/HEAD /stream/ID      -> muxed mp4 relayed from googlevideo, with Range support

Env
  RELAY_HOST   bind address (default 0.0.0.0)
  RELAY_PORT   port (default 8800)
  RELAY_TOKEN  shared secret, required unless RELAY_HOST is a loopback address (or
               RELAY_ALLOW_OPEN=1); when set, /stream and /api/resolve require the
               header "X-Relay-Token: <secret>" (keeps the relay from being an open proxy)
  PIPED_API    optional comma-separated Piped API base URLs (fallback resolver)

HARD CONSTRAINT: this process never contacts any *.youtube.com host (including
youtube-nocookie.com). Upstreams: youtubei.googleapis.com, *.googlevideo.com, Piped.
"""

import gzip
import hmac
import http.client
import ipaddress
import json
import os
import re
import socket
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# --- Android innertube client identity (bump these when YouTube starts refusing) ---
ANDROID_CLIENT_NAME = "ANDROID"
ANDROID_CLIENT_VERSION = "20.10.38"
ANDROID_SDK_VERSION = 34
ANDROID_UA = f"com.google.android.youtube/{ANDROID_CLIENT_VERSION} (Linux; U; Android 14) gzip"

# iOS innertube client: second choice when the Android client returns only adaptive
# (separate video/audio) formats. Unverified that it returns muxed formats; it is
# simply tried before falling back to Piped.
IOS_CLIENT_NAME = "IOS"
IOS_CLIENT_VERSION = "19.09.3"
IOS_DEVICE_MODEL = "iPhone14,3"
IOS_UA = f"com.google.ios.youtube/{IOS_CLIENT_VERSION} ({IOS_DEVICE_MODEL}; U; CPU iOS 15_6 like Mac OS X)"

# Innertube clients tried in order by innertube_resolve() when looking for a muxed
# (video+audio) mp4 with a plain url. "attempts" is how often one client is asked
# before moving on (responses sometimes lack formats once and are fine the next time).
INNERTUBE_CLIENTS = (
    {"name": ANDROID_CLIENT_NAME, "attempts": 2, "ua": ANDROID_UA, "client": {
        "clientName": ANDROID_CLIENT_NAME, "clientVersion": ANDROID_CLIENT_VERSION,
        "androidSdkVersion": ANDROID_SDK_VERSION, "hl": "en", "gl": "US"}},
    {"name": IOS_CLIENT_NAME, "attempts": 1, "ua": IOS_UA, "client": {
        "clientName": IOS_CLIENT_NAME, "clientVersion": IOS_CLIENT_VERSION,
        "deviceModel": IOS_DEVICE_MODEL, "hl": "en", "gl": "US"}},
)
NO_MUXED_MESSAGE = ("No muxed (video+audio) mp4 is available for this video; "
                    "only separate video/audio tracks were returned.")

NOT_VIDEO_MESSAGE = ("The video CDN (googlevideo.com) answered with a web page instead of video. "
                     "It is not reachable from this host: run the relay where it is.")

# Plain browser-ish UA for googlevideo and Piped requests.
BROWSER_UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

INNERTUBE_PLAYER_URL = "https://youtubei.googleapis.com/youtubei/v1/player?prettyPrint=false"
PIPED_INSTANCE_LIST_URL = "https://piped-instances.kavin.rocks/"
PIPED_BUILTIN_FALLBACK = "https://api.piped.private.coffee"

VIDEO_ID_RE = re.compile(r"^[A-Za-z0-9_-]{11}$")

RESOLVE_SAFETY_MARGIN = 300  # stop using a cached stream URL this long before it expires
PIPED_MAX_INSTANCES = 8
PIPED_TIMEOUT = 6
PIPED_TOTAL_BUDGET = 25
INSTANCE_LIST_TTL = 3600
CHUNK = 64 * 1024
SERVICE_NAME = "vibetube-relay"


def warn(msg):
    print(msg, file=sys.stderr, flush=True)


class ApiError(Exception):
    """An error that maps straight to an HTTP status + JSON message."""

    def __init__(self, status, message):
        super().__init__(message)
        self.status = status
        self.message = message


class UpstreamError(Exception):
    """An outbound request failed; message is safe to show/log (no secrets)."""

    def __init__(self, message, status=None):
        super().__init__(message)
        self.status = status


class ForbiddenHostError(UpstreamError):
    pass


# ----------------------------------------------------------------------------
# Outbound HTTP (the only place that talks to the network)
# ----------------------------------------------------------------------------

def _check_host(url):
    host = (urllib.parse.urlsplit(url).hostname or "").lower().rstrip(".")
    for banned in ("youtube.com", "youtube-nocookie.com"):
        if host == banned or host.endswith("." + banned):
            raise ForbiddenHostError(f"refusing to contact {host} (youtube.com hosts are off limits)")


class _GuardedRedirects(urllib.request.HTTPRedirectHandler):
    # A redirect must not be a way around the host guard.
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        _check_host(urllib.parse.urljoin(req.full_url, newurl))
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def _check_media_url(url):
    """A media address comes from a backend we do not control: a public Piped
    instance can name any host. Fetch it only over https and only from public
    addresses, so the relay cannot be pointed at this machine or its network.

    The name is resolved here and again when urllib connects. A host that changes
    its answer between the two could still get through. The relay has no cheap way
    to pin the address with urllib, so do not run it next to services that trust
    the local network.
    """
    _check_host(url)
    u = urllib.parse.urlsplit(url)
    if u.scheme != "https" or not u.hostname:
        raise ForbiddenHostError("refusing a media address that is not https")
    try:
        infos = socket.getaddrinfo(u.hostname, u.port or 443, type=socket.SOCK_STREAM)
    except OSError:
        raise UpstreamError("could not look up the media host") from None
    for info in infos:
        try:
            ip = ipaddress.ip_address(info[4][0].split("%")[0])
        except ValueError:
            raise ForbiddenHostError("refusing a media address that does not parse") from None
        mapped = getattr(ip, "ipv4_mapped", None)
        if not (mapped or ip).is_global:
            raise ForbiddenHostError("refusing to fetch media from a non-public address")


class _MediaRedirects(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        _check_media_url(urllib.parse.urljoin(req.full_url, newurl))
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def _make_opener(redirects, allow_http):
    # Built by hand: build_opener() would add the file:, ftp: and data: handlers.
    o = urllib.request.OpenerDirector()
    handlers = [urllib.request.ProxyHandler(), urllib.request.UnknownHandler(), urllib.request.HTTPSHandler(),
                urllib.request.HTTPDefaultErrorHandler(), redirects(), urllib.request.HTTPErrorProcessor()]
    if allow_http:
        handlers.append(urllib.request.HTTPHandler())  # a PIPED_API on plain http is the operator's choice
    for h in handlers:
        o.add_handler(h)
    return o


_opener = _make_opener(_GuardedRedirects, True)
_media_opener = _make_opener(_MediaRedirects, False)


def open_url(url, *, method="GET", headers=None, body=None, timeout=15, media=False):
    """Open a URL and return the (streaming) response. Raises UpstreamError.

    HTTP error statuses are raised as UpstreamError with .status set, except that
    the relay wants the raw HTTPError, so it is attached as .http_error.
    media=True is for an address a backend chose: see _check_media_url.
    """
    if media:
        _check_media_url(url)
    else:
        _check_host(url)
    req = urllib.request.Request(url, data=body, method=method, headers=headers or {})
    try:
        return (_media_opener if media else _opener).open(req, timeout=timeout)
    except urllib.error.HTTPError as e:
        err = UpstreamError(f"HTTP {e.code}", status=e.code)
        err.http_error = e
        raise err from None
    except urllib.error.URLError as e:
        raise UpstreamError(f"network error: {e.reason}") from None
    except (TimeoutError, socket.timeout):
        raise UpstreamError("timed out") from None
    except (OSError, http.client.HTTPException) as e:
        raise UpstreamError(f"{type(e).__name__}: {e}") from None


def _read_body(resp, limit=8 * 1024 * 1024):
    try:
        data = resp.read(limit)
    except (OSError, http.client.HTTPException) as e:
        raise UpstreamError(f"read failed: {type(e).__name__}: {e}") from None
    if (resp.headers.get("Content-Encoding") or "").lower() == "gzip":
        try:
            data = gzip.decompress(data)
        except (OSError, EOFError):
            raise UpstreamError("bad gzip body") from None
    return data


def fetch_json(url, *, payload=None, headers=None, timeout=15):
    """GET (or POST when payload is given) and decode a JSON body."""
    h = {"Accept": "application/json", "Accept-Encoding": "gzip"}
    h.update(headers or {})
    body = None
    method = "GET"
    if payload is not None:
        body = json.dumps(payload).encode()
        h["Content-Type"] = "application/json"
        method = "POST"
    try:
        resp = open_url(url, method=method, headers=h, body=body, timeout=timeout)
    except UpstreamError as e:
        # Try to surface Google's own error message (e.g. quota exceeded).
        he = getattr(e, "http_error", None)
        msg = None
        if he is not None:
            try:
                msg = json.loads(_read_body(he, 65536)).get("error", {}).get("message")
            except (ValueError, AttributeError, UpstreamError):
                msg = None
            finally:
                he.close()
        if isinstance(msg, str) and msg:
            raise UpstreamError(f"HTTP {e.status}: {msg[:160]}", status=e.status) from None
        raise
    try:
        raw = _read_body(resp)
    finally:
        resp.close()
    try:
        return json.loads(raw)
    except ValueError:
        # Dead Piped instances often answer 200 with a plain-text notice.
        snippet = raw[:60].decode("utf-8", "replace").strip().replace("\n", " ")
        raise UpstreamError(f"non-JSON response ({snippet!r})") from None


def reason_of(exc):
    return str(exc) if isinstance(exc, (UpstreamError, ApiError)) else f"{type(exc).__name__}: {exc}"


# ----------------------------------------------------------------------------
# Small helpers
# ----------------------------------------------------------------------------

def to_int(v):
    try:
        return int(v)
    except (TypeError, ValueError):
        return None


def height_of(fmt):
    h = to_int(fmt.get("height"))
    if h:
        return h
    m = re.match(r"(\d+)p", str(fmt.get("qualityLabel") or fmt.get("quality") or ""))
    return int(m.group(1)) if m else 0


# ----------------------------------------------------------------------------
# Piped (fallback backend)
# ----------------------------------------------------------------------------

_instances_lock = threading.Lock()
_instance_list = {"at": 0.0, "urls": []}
_last_good_instance = None


def piped_instances():
    pinned = [u.strip().rstrip("/") for u in os.environ.get("PIPED_API", "").split(",") if u.strip()]
    if pinned:
        urls = pinned
    else:
        with _instances_lock:
            stale = time.time() - _instance_list["at"] > INSTANCE_LIST_TTL
            if stale:
                # Cache failures too, so a dead list host is not retried per request.
                _instance_list["at"] = time.time()
                _instance_list["urls"] = []
                try:
                    data = fetch_json(PIPED_INSTANCE_LIST_URL, timeout=5)
                    if isinstance(data, list):
                        _instance_list["urls"] = [
                            str(d["api_url"]).rstrip("/")
                            for d in data
                            if isinstance(d, dict) and str(d.get("api_url", "")).startswith("https://")
                        ]
                except UpstreamError as e:
                    warn(f"piped instance list failed: {reason_of(e)}")
            urls = list(_instance_list["urls"])
        urls.append(PIPED_BUILTIN_FALLBACK)
    seen, out = set(), []
    for u in urls:
        if u not in seen:
            seen.add(u)
            out.append(u)
    last = _last_good_instance
    if last in out:
        out.remove(last)
        out.insert(0, last)
    return out[:PIPED_MAX_INSTANCES]


def piped_get(path):
    """GET <instance><path> across instances; returns decoded JSON of the first that works."""
    global _last_good_instance
    errors = []
    deadline = time.time() + PIPED_TOTAL_BUDGET
    for base in piped_instances():
        if time.time() > deadline:
            errors.append("time budget exhausted")
            break
        try:
            data = fetch_json(base + path, timeout=PIPED_TIMEOUT, headers={"User-Agent": BROWSER_UA})
            if not isinstance(data, dict):
                raise UpstreamError("unexpected JSON shape")
            if data.get("error"):
                raise UpstreamError(f"error: {str(data.get('message') or data['error'])[:100]}")
            _last_good_instance = base
            return data
        except UpstreamError as e:
            host = urllib.parse.urlsplit(base).hostname
            errors.append(f"{host}: {reason_of(e)}")
    short = "; ".join(errors[:3]) + (f" (+{len(errors) - 3} more)" if len(errors) > 3 else "")
    raise UpstreamError(short or "no instances available")


def piped_resolve(video_id):
    data = piped_get("/streams/" + video_id)
    cands = []
    for s in data.get("videoStreams") or []:
        if not isinstance(s, dict) or s.get("videoOnly") or not s.get("url"):
            continue
        if not str(s.get("mimeType", "")).startswith("video/mp4"):
            continue
        cands.append(s)
    if not cands:
        raise UpstreamError("no muxed mp4 stream in response")
    best = max(cands, key=height_of)
    url = best["url"]
    exp = to_int((urllib.parse.parse_qs(urllib.parse.urlsplit(url).query).get("expire") or [None])[0])
    dur = to_int(data.get("duration"))
    return {
        "title": data.get("title") or "",
        "author": data.get("uploader") or data.get("uploaderName") or "",
        "duration": dur if dur is not None and dur >= 0 else None,
        "url": url,
        "mimeType": best.get("mimeType"),
        "quality": best.get("quality") or (f"{height_of(best)}p" if height_of(best) else None),
        "expires": exp or int(time.time()) + 3600,
        "source": "piped",
    }


# ----------------------------------------------------------------------------
# innertube (primary resolver), via youtubei.googleapis.com
# ----------------------------------------------------------------------------

def _innertube_post(url, extra, client=None):
    client = client or INNERTUBE_CLIENTS[0]
    payload = {"context": {"client": dict(client["client"])}}
    payload.update(extra)
    return fetch_json(url, payload=payload, headers={"User-Agent": client["ua"]}, timeout=15)


def pick_muxed(streaming_data):
    """Best muxed (video+audio) format with a plain url from streamingData.formats, or None.

    streamingData.adaptiveFormats are separate video/audio tracks and are ignored
    (no muxing, no signature deciphering here). Prefers mp4, then the tallest.
    """
    cands = [f for f in (streaming_data or {}).get("formats") or [] if isinstance(f, dict) and f.get("url")]
    if not cands:
        return None
    return max(cands, key=lambda f: (str(f.get("mimeType", "")).startswith("video/mp4"),
                                     height_of(f), to_int(f.get("bitrate")) or 0))


def innertube_resolve(video_id):
    # The muxed list is sometimes empty (adaptive-only response). Ask each client in
    # INNERTUBE_CLIENTS in turn (ANDROID gets a second try), then give up so that
    # resolve() can fall back to Piped.
    first_reason, saw_ok = None, False
    for client in INNERTUBE_CLIENTS:
        for attempt in range(client["attempts"]):
            try:
                data = _innertube_post(INNERTUBE_PLAYER_URL, {
                    "videoId": video_id, "contentCheckOk": True, "racyCheckOk": True,
                }, client)
            except UpstreamError as e:
                if e.status is None:
                    raise  # network-level failure: another client will not help
                first_reason = first_reason or f"{client['name']}: {reason_of(e)}"
                break
            ps = data.get("playabilityStatus") or {}
            if ps.get("status") != "OK":
                first_reason = first_reason or str(ps.get("reason") or ps.get("status") or "not playable")[:200]
                break
            saw_ok = True
            sd = data.get("streamingData") or {}
            best = pick_muxed(sd)
            if best:
                vd = data.get("videoDetails") or {}
                ttl = to_int(sd.get("expiresInSeconds")) or 21600
                return {
                    "title": vd.get("title") or "",
                    "author": vd.get("author") or "",
                    "duration": to_int(vd.get("lengthSeconds")),
                    "url": best["url"],
                    "mimeType": best.get("mimeType"),
                    "quality": best.get("qualityLabel") or (f"{height_of(best)}p" if height_of(best) else None),
                    "expires": int(time.time()) + ttl,
                    "source": "innertube" if client is INNERTUBE_CLIENTS[0] else f"innertube-{client['name'].lower()}",
                }
            warn(f"resolve: innertube {client['name']} returned no muxed format "
                 f"(attempt {attempt + 1}/{client['attempts']})")
    raise UpstreamError(NO_MUXED_MESSAGE if saw_ok else (first_reason or "not playable"))


# ----------------------------------------------------------------------------
# Resolve (with cache)
# ----------------------------------------------------------------------------

_resolve_cache = {}   # id -> info dict
_resolve_lock = threading.Lock()
_resolve_id_locks = {}


def _fresh(info):
    return info["expires"] - RESOLVE_SAFETY_MARGIN > time.time()


def resolve(video_id):
    with _resolve_lock:
        info = _resolve_cache.get(video_id)
        if info and _fresh(info):
            return info
        idlock = _resolve_id_locks.setdefault(video_id, threading.Lock())
    # Per-id lock: the browser fires several range requests at once and they
    # should share one upstream resolution.
    with idlock:
        with _resolve_lock:
            info = _resolve_cache.get(video_id)
            if info and _fresh(info):
                return info
        errors = []
        for name, fn in (("innertube", innertube_resolve), ("piped", piped_resolve)):
            try:
                info = fn(video_id)
            except Exception as e:
                msg = reason_of(e)
                warn(f"resolve failed: {name}: {msg}")
                errors.append(f"{name}: {msg}")
                continue
            with _resolve_lock:
                # Signed addresses expire: drop the stale ones so the cache stays small.
                for k in [k for k, v in _resolve_cache.items() if not _fresh(v)]:
                    del _resolve_cache[k]
                _resolve_cache[video_id] = info
                _resolve_id_locks.pop(video_id, None)
            return info
        with _resolve_lock:
            _resolve_id_locks.pop(video_id, None)
        raise ApiError(502, "Could not resolve video. " + "; ".join(errors))


def drop_resolution(video_id, bad_url):
    # Only drop if it is still the URL that failed, so a concurrent request's
    # fresh resolution is not thrown away.
    with _resolve_lock:
        cur = _resolve_cache.get(video_id)
        if cur and cur["url"] == bad_url:
            del _resolve_cache[video_id]


def looks_like_html(http_error):
    """True when a 403 body starts like a web page: something other than the CDN answered."""
    try:
        head = http_error.read(512)
    except (OSError, http.client.HTTPException):
        return False
    text = head[:200].decode("utf-8", "replace").lower()
    return "<!doctype html" in text or "<html" in text


# ----------------------------------------------------------------------------
# HTTP handler
# ----------------------------------------------------------------------------

DISCONNECTS = (BrokenPipeError, ConnectionResetError, ConnectionAbortedError)


def relay_token():
    return os.environ.get("RELAY_TOKEN", "")


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "VibeTubeRelay"
    timeout = 30  # a client that stops sending or reading does not hold a thread for ever

    def log_message(self, fmt, *args):
        # Path only (no query string), never headers: the token cannot end up in logs.
        warn(f"{self.client_address[0]} {self.command} {self.path.split('?')[0][:60]} -> {args[1] if len(args) > 1 else '-'}")

    def _send(self, status, body=b"", content_type="text/plain; charset=utf-8", extra=None):
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        if self.command != "HEAD" and body:
            self.wfile.write(body)

    def _json(self, status, obj):
        body = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self._send(status, body, "application/json; charset=utf-8", {"Cache-Control": "no-store"})

    def do_HEAD(self):
        self._dispatch()

    def do_GET(self):
        self._dispatch()

    def _dispatch(self):
        try:
            self._route()
        except DISCONNECTS:
            self.close_connection = True
        except ApiError as e:
            self._safe_error(e.status, e.message)
        except Exception as e:
            warn(f"internal error: {type(e).__name__}: {e}")
            self._safe_error(500, "Internal server error.")

    def _safe_error(self, status, message):
        try:
            self._json(status, {"error": message})
        except DISCONNECTS:
            self.close_connection = True

    def _check_token(self):
        token = relay_token()
        if token and not hmac.compare_digest(self.headers.get("X-Relay-Token", "").encode(), token.encode()):
            raise ApiError(403, "bad relay token")

    @staticmethod
    def _valid_id(vid):
        if not VIDEO_ID_RE.match(vid):
            raise ApiError(400, "Invalid video id (expected 11 characters: letters, digits, - or _).")
        return vid

    def _route(self):
        parts = urllib.parse.urlsplit(self.path)
        path, qs = parts.path, urllib.parse.parse_qs(parts.query)

        if path == "/healthcheck":
            return self._json(200, {"ok": True, "service": SERVICE_NAME})
        if path == "/api/resolve":
            self._check_token()
            vid = self._valid_id((qs.get("id") or [""])[0])
            info = resolve(vid)
            return self._json(200, {"id": vid, "title": info["title"], "author": info["author"],
                                    "duration": info["duration"], "source": info["source"],
                                    "url": info["url"], "mimeType": info["mimeType"],
                                    "quality": info["quality"], "expires": info["expires"]})
        m = re.fullmatch(r"/stream/([^/]*)", path)
        if m:
            self._check_token()
            return self._relay(self._valid_id(m.group(1)))
        raise ApiError(404, "Not found.")

    def _open_upstream(self, video_id):
        """Resolve and open the media URL; re-resolve once on 403/404/410."""
        range_hdr = self.headers.get("Range")
        last = None
        for attempt in (0, 1):
            info = resolve(video_id)
            headers = {"User-Agent": BROWSER_UA, "Accept": "*/*"}
            if range_hdr:
                headers["Range"] = range_hdr
            try:
                return open_url(info["url"], headers=headers, timeout=20, media=True)
            except UpstreamError as e:
                last = e
                he = getattr(e, "http_error", None)
                if e.status == 416:
                    return he  # unsatisfiable range: pass it on to the client
                try:
                    if e.status == 403 and he is not None and looks_like_html(he):
                        warn(f"stream: googlevideo.com answered with an HTML page for {video_id}")
                        raise ApiError(502, NOT_VIDEO_MESSAGE)
                finally:
                    if he is not None:
                        he.close()
                if e.status in (403, 404, 410) and attempt == 0:
                    warn(f"stream: upstream {e.status} for {video_id}, re-resolving")
                    drop_resolution(video_id, info["url"])
                    continue
                break
        raise ApiError(502, f"Upstream refused the video stream ({reason_of(last)}).")

    def _relay(self, video_id):
        resp = self._open_upstream(video_id)
        try:
            status = getattr(resp, "status", None) or resp.getcode()
            self.send_response(status)
            # The upstream Content-Type is passed through as-is (no relabelling).
            self.send_header("Content-Type", resp.headers.get("Content-Type") or "video/mp4")
            length = resp.headers.get("Content-Length")
            if length:
                self.send_header("Content-Length", length)
            else:
                self.send_header("Connection", "close")  # unknown length: close-delimited body
                self.close_connection = True
            if resp.headers.get("Content-Range"):
                self.send_header("Content-Range", resp.headers["Content-Range"])
            self.send_header("Accept-Ranges", resp.headers.get("Accept-Ranges") or "bytes")
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            if self.command == "HEAD":
                return
            while True:
                try:
                    chunk = resp.read(CHUNK)
                except (OSError, http.client.HTTPException) as e:
                    warn(f"stream: upstream read failed for {video_id}: {reason_of(e)}")
                    self.close_connection = True
                    return
                if not chunk:
                    return
                try:
                    self.wfile.write(chunk)
                except DISCONNECTS:
                    self.close_connection = True  # player seeked/stopped: normal
                    return
        finally:
            resp.close()


class Server(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True

    def handle_error(self, request, client_address):
        if isinstance(sys.exc_info()[1], DISCONNECTS):
            return
        super().handle_error(request, client_address)


def main():
    host = os.environ.get("RELAY_HOST", "0.0.0.0")
    port = int(os.environ.get("RELAY_PORT", "8800"))
    if not relay_token() and host not in ("127.0.0.1", "::1", "localhost"):
        if os.environ.get("RELAY_ALLOW_OPEN") != "1":
            sys.exit(f"Refusing to listen on {host} without RELAY_TOKEN: anyone who can reach this port could stream through it.\n"
                     "Set RELAY_TOKEN here and STREAM_RELAY_TOKEN on the VibeTube server, or set RELAY_HOST=127.0.0.1.\n"
                     "RELAY_ALLOW_OPEN=1 starts it open anyway.")
        warn(f"WARNING: listening on {host} with no RELAY_TOKEN (RELAY_ALLOW_OPEN=1). Anyone who can reach this port can stream through it.")
    srv = Server((host, port), Handler)
    print(f"VibeTube relay on http://{host}:{port}" + (" (token required)" if relay_token() else " (no token: open relay)"), flush=True)
    try:
        srv.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        srv.server_close()


if __name__ == "__main__":
    main()
