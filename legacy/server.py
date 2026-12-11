#!/usr/bin/env python3
"""LocalTube: a localhost YouTube-style test server (stdlib only).

Serves index.html, a small JSON API (search / meta / resolve) and a /stream/<id>
relay so the browser only ever talks to localhost. With STREAM_RELAY set, the
/stream bytes are fetched from a relay.py instance (everything else stays local).

HARD CONSTRAINT: this process never contacts any *.youtube.com host. Video data
comes from youtubei.googleapis.com (innertube, Android client), www.googleapis.com
(optional Data API), *.googlevideo.com (media) and Piped instances (fallback).
"""

import gzip
import html
import http.client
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
from collections import OrderedDict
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

# Thumbnails go through this Piped image proxy.
PIPED_IMAGE_PROXY = "https://proxy.piped.private.coffee"

NOT_VIDEO_MESSAGE = ("The video CDN (googlevideo.com) answered with a web page instead of video. "
                     "It is not reachable from here: set STREAM_RELAY to a relay.py that can reach it.")

# Plain browser-ish UA for googlevideo and Piped requests.
BROWSER_UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

INNERTUBE_PLAYER_URL = "https://youtubei.googleapis.com/youtubei/v1/player?prettyPrint=false"
INNERTUBE_SEARCH_URL = "https://youtubei.googleapis.com/youtubei/v1/search?prettyPrint=false"
DATA_API_SEARCH_URL = "https://www.googleapis.com/youtube/v3/search"
PIPED_INSTANCE_LIST_URL = "https://piped-instances.kavin.rocks/"
PIPED_BUILTIN_FALLBACK = "https://api.piped.private.coffee"

BASE_DIR = os.path.dirname(os.path.abspath(__file__))
VIDEO_ID_RE = re.compile(r"^[A-Za-z0-9_-]{11}$")

SEARCH_TTL = 3600          # seconds a search result stays cached
SEARCH_CACHE_MAX = 200
RESOLVE_SAFETY_MARGIN = 300  # stop using a cached stream URL this long before it expires
PIPED_MAX_INSTANCES = 8
PIPED_TIMEOUT = 6
PIPED_TOTAL_BUDGET = 25    # overall cap so 8 dead instances cannot hang a request for ~50 s
INSTANCE_LIST_TTL = 3600
CHUNK = 64 * 1024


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


_opener = urllib.request.build_opener(_GuardedRedirects)


def open_url(url, *, method="GET", headers=None, body=None, timeout=15):
    """Open a URL and return the (streaming) response. Raises UpstreamError.

    HTTP error statuses are raised as UpstreamError with .status set, except that
    the relay wants the raw HTTPError, so it is attached as .http_error.
    """
    _check_host(url)
    req = urllib.request.Request(url, data=body, method=method, headers=headers or {})
    try:
        return _opener.open(req, timeout=timeout)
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
# Small formatting / parsing helpers
# ----------------------------------------------------------------------------

def thumb(video_id):
    return f"{PIPED_IMAGE_PROXY}/vi/{video_id}/hqdefault.jpg?host=i.ytimg.com"


def yt_text(node):
    """innertube text object ({simpleText} or {runs:[{text}]}) -> str or None."""
    if isinstance(node, str):
        return node or None
    if not isinstance(node, dict):
        return None
    if isinstance(node.get("simpleText"), str):
        return node["simpleText"] or None
    runs = node.get("runs")
    if isinstance(runs, list):
        s = "".join(r.get("text", "") for r in runs if isinstance(r, dict))
        return s or None
    return None


def parse_clock(text):
    """'1:02:03' / '10:35' -> seconds, None when it is not a clock (e.g. LIVE)."""
    if not text or not re.fullmatch(r"\d+(:\d{1,2}){1,2}", text.strip()):
        return None
    secs = 0
    for part in text.strip().split(":"):
        secs = secs * 60 + int(part)
    return secs


def to_int(v):
    try:
        return int(v)
    except (TypeError, ValueError):
        return None


def format_views(n):
    """23617199 -> '23M views' (YouTube-style short form)."""
    n = to_int(n)
    if n is None or n < 0:
        return None
    if n == 1:
        return "1 view"
    for unit, suffix in ((10**9, "B"), (10**6, "M"), (10**3, "K")):
        if n >= unit:
            v = n / unit
            s = f"{v:.1f}".rstrip("0").rstrip(".") if v < 10 else str(int(v))
            return f"{s}{suffix} views"
    return f"{n} views"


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
                            if isinstance(d, dict) and str(d.get("api_url", "")).startswith("http")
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


def piped_search(q):
    data = piped_get("/search?" + urllib.parse.urlencode({"q": q, "filter": "videos"}))
    items = []
    for it in data.get("items") or []:
        if not isinstance(it, dict) or it.get("type") != "stream":
            continue
        vid = (urllib.parse.parse_qs(urllib.parse.urlsplit(str(it.get("url", ""))).query).get("v") or [""])[0]
        if not VIDEO_ID_RE.match(vid):
            continue
        dur = to_int(it.get("duration"))
        items.append({
            "id": vid,
            "title": it.get("title") or "",
            "author": it.get("uploaderName") or "",
            "duration": dur if dur is not None and dur >= 0 else None,
            "views": format_views(it.get("views")),
            "published": it.get("uploadedDate") or None,
            "thumbnail": thumb(vid),
        })
    return items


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
        "views": format_views(data.get("views")),
        "url": url,
        "mimeType": best.get("mimeType"),
        "quality": best.get("quality") or (f"{height_of(best)}p" if height_of(best) else None),
        "expires": exp or int(time.time()) + 3600,
        "source": "piped",
    }


# ----------------------------------------------------------------------------
# innertube (primary backend), via youtubei.googleapis.com
# ----------------------------------------------------------------------------

def _innertube_post(url, extra, client=None):
    client = client or INNERTUBE_CLIENTS[0]
    payload = {"context": {"client": dict(client["client"])}}
    payload.update(extra)
    return fetch_json(url, payload=payload, headers={"User-Agent": client["ua"]}, timeout=15)


def _find_renderers(root):
    """Collect compactVideoRenderer/videoRenderer objects in document order.

    The path to them changes between client versions, so walk the whole tree.
    """
    out, stack = [], [root]
    while stack:
        n = stack.pop()
        if isinstance(n, dict):
            for key in ("compactVideoRenderer", "videoRenderer"):
                if isinstance(n.get(key), dict):
                    out.append(n[key])
            stack.extend(reversed(list(n.values())))
        elif isinstance(n, list):
            stack.extend(reversed(n))
    return out


def innertube_search(q):
    data = _innertube_post(INNERTUBE_SEARCH_URL, {"query": q})
    items, seen = [], set()
    for r in _find_renderers(data):
        vid = r.get("videoId")
        if not isinstance(vid, str) or not VIDEO_ID_RE.match(vid) or vid in seen:
            continue
        title = yt_text(r.get("title"))
        if not title:
            continue
        seen.add(vid)
        author = yt_text(r.get("longBylineText")) or yt_text(r.get("shortBylineText")) or yt_text(r.get("ownerText"))
        items.append({
            "id": vid,
            "title": title,
            "author": author or "",
            "duration": parse_clock(yt_text(r.get("lengthText"))),
            "views": yt_text(r.get("shortViewCountText")) or yt_text(r.get("viewCountText")),
            "published": yt_text(r.get("publishedTimeText")),
            "thumbnail": thumb(vid),
        })
    return items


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
                    "views": format_views(vd.get("viewCount")),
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
# Data API v3 (optional, needs YOUTUBE_API_KEY)
# ----------------------------------------------------------------------------

def dataapi_search(q, key):
    url = DATA_API_SEARCH_URL + "?" + urllib.parse.urlencode({
        "part": "snippet", "type": "video", "maxResults": 20, "q": q, "key": key,
    })
    try:
        data = fetch_json(url)
    except UpstreamError as e:
        # Never let the key leak into logs or responses.
        raise UpstreamError(str(e).replace(key, "***"), status=e.status) from None
    items = []
    for it in data.get("items") or []:
        vid = ((it.get("id") or {}).get("videoId")) if isinstance(it, dict) else None
        sn = it.get("snippet") or {} if isinstance(it, dict) else {}
        if not isinstance(vid, str) or not VIDEO_ID_RE.match(vid):
            continue
        items.append({
            "id": vid,
            "title": html.unescape(sn.get("title") or ""),
            "author": html.unescape(sn.get("channelTitle") or ""),
            "duration": None,
            "views": None,
            "published": (sn.get("publishedAt") or "")[:10] or None,
            "thumbnail": thumb(vid),
        })
    return items


# ----------------------------------------------------------------------------
# Search (with cache) and resolve (with cache)
# ----------------------------------------------------------------------------

_search_cache = OrderedDict()  # key -> (expires_at, source, items)
_search_lock = threading.Lock()


def search(q):
    key = " ".join(q.lower().split())
    now = time.time()
    with _search_lock:
        hit = _search_cache.get(key)
        if hit and hit[0] > now:
            _search_cache.move_to_end(key)
            return {"source": hit[1], "cached": True, "items": hit[2]}
        _search_cache.pop(key, None)

    backends = []
    api_key = os.environ.get("YOUTUBE_API_KEY", "").strip()
    if api_key:
        backends.append(("dataapi", lambda: dataapi_search(q, api_key)))
    backends.append(("innertube", lambda: innertube_search(q)))
    backends.append(("piped", lambda: piped_search(q)))

    errors, empty_from = [], None
    for name, fn in backends:
        try:
            items = fn()
        except Exception as e:  # any backend failure just moves on to the next one
            msg = reason_of(e)
            warn(f"search failed: {name}: {msg}")
            errors.append(f"{name}: {msg}")
            continue
        if items:
            with _search_lock:
                _search_cache[key] = (time.time() + SEARCH_TTL, name, items)
                while len(_search_cache) > SEARCH_CACHE_MAX:
                    _search_cache.popitem(last=False)
            return {"source": name, "cached": False, "items": items}
        warn(f"search failed: {name}: no results")
        empty_from = empty_from or name
    if empty_from and len(errors) < len(backends):
        # Somebody answered properly but had nothing: a genuine empty result.
        return {"source": empty_from, "cached": False, "items": []}
    raise ApiError(502, "Search failed on all backends. " + "; ".join(errors))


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
                _resolve_cache[video_id] = info
            return info
        raise ApiError(502, "Could not resolve video. " + "; ".join(errors))


def drop_resolution(video_id, bad_url):
    # Only drop if it is still the URL that failed, so a concurrent request's
    # fresh resolution is not thrown away.
    with _resolve_lock:
        cur = _resolve_cache.get(video_id)
        if cur and cur["url"] == bad_url:
            del _resolve_cache[video_id]


# ----------------------------------------------------------------------------
# Stream relay config (STREAM_RELAY) and HTML-answer detection
# ----------------------------------------------------------------------------

def stream_relay_base():
    """STREAM_RELAY (trailing slash trimmed) or '' when unset. The host guard applies."""
    base = os.environ.get("STREAM_RELAY", "").strip().rstrip("/")
    if base:
        if not re.match(r"^https?://[^/\s]+$", base):
            raise ValueError("STREAM_RELAY must look like http(s)://host[:port] (no path)")
        _check_host(base)
    return base


def stream_relay_token():
    return os.environ.get("STREAM_RELAY_TOKEN", "").strip()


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


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "LocalTube"

    def log_message(self, fmt, *args):
        warn(f"{self.command} {self.path.split('?')[0][:60]} -> {args[1] if len(args) > 1 else '-'}")

    # -- low-level senders --------------------------------------------------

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

    def _error(self, status, message):
        self._json(status, {"error": message})

    # -- routing ------------------------------------------------------------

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
            self._error(status, message)
        except DISCONNECTS:
            self.close_connection = True

    def _route(self):
        parts = urllib.parse.urlsplit(self.path)
        path, qs = parts.path, urllib.parse.parse_qs(parts.query)

        if path in ("/", "/index.html"):
            return self._serve_index()
        if path == "/favicon.ico":
            self.send_response(204)
            self.end_headers()
            return
        if path == "/api/search":
            q = (qs.get("q") or [""])[0].strip()
            if not q:
                raise ApiError(400, "Missing search query (use ?q=...).")
            if len(q) > 200:
                raise ApiError(400, "Search query is too long (max 200 characters).")
            return self._json(200, search(q))
        if path in ("/api/meta", "/api/resolve"):
            vid = self._valid_id((qs.get("id") or [""])[0])
            # Metadata is always resolved locally (googleapis is reachable); only the
            # media bytes ever go through STREAM_RELAY.
            info = resolve(vid)
            if path == "/api/meta":
                return self._json(200, {"id": vid, "title": info["title"], "author": info["author"],
                                        "duration": info["duration"], "views": info["views"]})
            url, source = info["url"], info["source"]
            relay = stream_relay_base()
            if relay:
                # The signed googlevideo URL is useless to this browser. Hand out the
                # relay's clean stream URL instead, or the local proxy when the relay
                # needs a token (a <video> tag cannot send X-Relay-Token).
                url = f"/stream/{vid}" if stream_relay_token() else f"{relay}/stream/{vid}"
                source = "relay"
            return self._json(200, {"id": vid, "title": info["title"], "author": info["author"],
                                    "duration": info["duration"], "source": source,
                                    "url": url, "mimeType": info["mimeType"],
                                    "quality": info["quality"], "expires": info["expires"]})
        m = re.fullmatch(r"/stream/([^/]*)", path)
        if m:
            return self._relay(self._valid_id(m.group(1)))
        raise ApiError(404, "Not found.")

    @staticmethod
    def _valid_id(vid):
        if not VIDEO_ID_RE.match(vid):
            raise ApiError(400, "Invalid video id (expected 11 characters: letters, digits, - or _).")
        return vid

    def _serve_index(self):
        # Only this one file is ever served from disk, so there is no path to traverse.
        try:
            with open(os.path.join(BASE_DIR, "index.html"), "rb") as f:
                body = f.read()
        except OSError:
            raise ApiError(404, "index.html not found next to server.py.")
        self._send(200, body, "text/html; charset=utf-8", {"Cache-Control": "no-cache"})

    # -- /stream relay ------------------------------------------------------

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
                return open_url(info["url"], headers=headers, timeout=20)
            except UpstreamError as e:
                last = e
                he = getattr(e, "http_error", None)
                if e.status == 416:
                    # Unsatisfiable range: pass it on to the client.
                    return he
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

    def _open_via_relay(self, base, video_id):
        """Ask the relay for /stream/<id> (optional token). Errors pass through."""
        headers = {"User-Agent": "LocalTube", "Accept": "*/*"}
        if self.headers.get("Range"):
            headers["Range"] = self.headers["Range"]
        token = stream_relay_token()
        if token:
            headers["X-Relay-Token"] = token
        warn(f"stream: forwarding {video_id} to relay")
        try:
            return open_url(f"{base}/stream/{video_id}", method=self.command, headers=headers, timeout=30)
        except UpstreamError as e:
            he = getattr(e, "http_error", None)
            if he is None:
                raise ApiError(502, f"Could not reach the stream relay ({reason_of(e)}).")
            if e.status == 416:
                return he
            try:
                try:
                    msg = json.loads(he.read(65536)).get("error")
                except (ValueError, AttributeError, OSError, http.client.HTTPException):
                    msg = None
            finally:
                he.close()
            msg = msg if isinstance(msg, str) and msg else f"Relay returned HTTP {e.status}."
            if e.status in (401, 403):
                raise ApiError(502, f"Relay refused the request (check STREAM_RELAY_TOKEN): {msg}")
            raise ApiError(e.status if e.status in (400, 404) else 502, msg)

    def _relay(self, video_id):
        base = stream_relay_base()
        if base:
            resp = self._open_via_relay(base, video_id)
        else:
            resp = self._open_upstream(video_id)
        try:
            status = getattr(resp, "status", None) or resp.getcode()
            self.send_response(status)
            ct = resp.headers.get("Content-Type") or "video/mp4"
            self.send_header("Content-Type", ct)
            length = resp.headers.get("Content-Length")
            if length:
                self.send_header("Content-Length", length)
            else:
                # Unknown length: the only valid framing left on HTTP/1.1 is close-delimited.
                self.send_header("Connection", "close")
                self.close_connection = True
            if resp.headers.get("Content-Range"):
                self.send_header("Content-Range", resp.headers["Content-Range"])
            self.send_header("Accept-Ranges", resp.headers.get("Accept-Ranges") or "bytes")
            self.send_header("Cache-Control", (resp.headers.get("Cache-Control") if base else None) or "no-store")
            self.end_headers()
            if self.command == "HEAD":
                return
            while True:
                try:
                    chunk = resp.read(CHUNK)
                except (OSError, http.client.HTTPException) as e:
                    warn(f"stream: upstream read failed for {video_id}: {reason_of(e)}")
                    self.close_connection = True  # body is short; the connection is unusable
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
        # Aborted client connections are routine for a media relay; stay quiet.
        if isinstance(sys.exc_info()[1], DISCONNECTS):
            return
        super().handle_error(request, client_address)


def main():
    port = int(os.environ.get("PORT", "8000"))
    try:
        relay = stream_relay_base()
    except (ValueError, UpstreamError) as e:
        sys.exit(f"Bad STREAM_RELAY: {e}")
    srv = Server(("127.0.0.1", port), Handler)
    print(f"LocalTube running at http://localhost:{port}", flush=True)
    if relay:
        print(f"Streaming video via relay {relay}" + (" (token set)" if stream_relay_token() else ""), flush=True)
    try:
        srv.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        srv.server_close()


if __name__ == "__main__":
    main()
