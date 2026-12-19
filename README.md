# VibeTube

VibeTube is a YouTube-style app that runs on your own machine. You search for a video and play it. It has no accounts, and it keeps your history, subscriptions and playlists in the browser's `localStorage`.

The backend is one Go binary that uses only the standard library. The frontend is Svelte 5, built by Vite and embedded into that binary. The container image is about 15 MB.

## What it does

- Search with filters and suggestions, watch pages with related videos and read-only comments, channels, and playlists.
- A local library: history, resume positions, subscriptions, playlists, Watch later, likes and a queue. The You page exports and imports it.
- A miniplayer that keeps playing while you browse, and YouTube's keyboard shortcuts. Press `?` for the list.
- Picture in picture in a window that stays on top. Press `p`. It needs a Chromium browser. Other browsers get a pop-up window. Closing it brings you back to the video's page.
- The player's controls sit inside the video frame: seek, volume, subtitles, speed, theater mode and full screen.
- Sound only mode. Press `a`. The video keeps playing and a cover hides the picture.
- Five looks, chosen from the header: standard, Office worker (the page looks like a spreadsheet), Antique map, Christmas and Terminal. A look's stylesheet is downloaded only when the look is on.
- Generated SVG thumbnails. The app requests no images.

## How playback works

The player is the `www.youtube-nocookie.com` embed in an iframe, driven by `postMessage`. That is the only YouTube-owned host the browser loads. Neither the browser nor the server contacts any `*.youtube.com` host, and the server refuses such URLs on every outbound request.

Search results, watch pages, channels and playlists come from `youtubei.googleapis.com`. Suggestions come from `suggestqueries.google.com`.

Adding `?mode=stream` to a URL plays a muxed mp4 through the server's `/stream` endpoint instead of the embed. This is a fallback. It bypasses the terms of YouTube's embedded player, so keep it to private testing.

Stream mode works for few videos today. YouTube offers most videos only as separate picture and sound files, and its CDN stops a download after about the first minute unless the request carries an attestation token that this app cannot produce. When the stream fails, the player switches to the embed and says so under the video.

If you run `relay/relay.py` on another machine, set `RELAY_TOKEN` there and `STREAM_RELAY_TOKEN` here, and put TLS in front of it. It refuses to start on a non-loopback address without a token, unless you set `RELAY_ALLOW_OPEN=1`.

## Run it

You need Docker with buildx.

```sh
scripts/build.sh
docker compose up -d
```

Then open http://localhost:8000. The container listens on 127.0.0.1 only, runs as a non-root user with a read-only filesystem, and has no Linux capabilities.

## Layout

| Path | What is in it |
| --- | --- |
| `main.go` | Embeds the built frontend and starts the server. |
| `internal/server/` | The Go backend, one package, standard library only. `server.go` has the routes, `handlers.go` the JSON API, `stream.go` the `/stream` relay and `middleware.go` the security headers and the local-only check. `search.go`, `watch.go`, `comments.go`, `channel.go` and `playlist.go` read YouTube data, with the shared parsers in `entries.go`. `innertube_app.go`, `dataapi.go` and `piped.go` are the fallback backends. `upstream.go` makes every outbound request and holds the host guard. Tests sit beside the code, with fixtures in `testdata/`. |
| `web/src/` | The Svelte app. `pages/` has one component per route, `layout/` the header, sidebar and dialogs, `player/` the player and its state, `components/` the shared pieces, `lib/` the router, API client, saved library and thumbnail art, and `styles/` the stylesheets, with one file per look in `styles/skins/`. |
| `relay/relay.py` | The optional stream relay for another host. |
| `scripts/build.sh`, `Dockerfile`, `compose.yaml` | Build and run the container. |
| `legacy/` | The earlier Python server, kept for reference. |

## Develop

You need Go 1.25 and Node 24.

```sh
cd web
npm ci
npm run build   # go run needs web/dist to exist
npm run dev     # Vite on :5173, proxies /api and /stream to :8000
```

In another terminal, from the repository root:

```sh
go run .
```

The Go binary embeds `web/dist`. After `npm run build`, restart `go run .` or the browser keeps getting the old frontend.

Checks:

```sh
go vet ./... && go test ./...
cd web && npm run check && npm run build
```

## Configuration

The server reads these environment variables. All are optional.

| Variable | Purpose |
|---|---|
| `HOST`, `PORT` | Bind address and port. The defaults are `127.0.0.1` and `8000`. The image sets `HOST` to `0.0.0.0`, and `compose.yaml` publishes the port on 127.0.0.1 only. |
| `ALLOWED_HOSTS` | Extra host names the server accepts in the `Host` header. By default it accepts `localhost`, `127.0.0.1` and `::1`, and answers 403 to anything else. |
| `YOUTUBE_API_KEY` | A YouTube Data API key, used as a search fallback. |
| `PIPED_API` | Comma-separated Piped API base URLs, used as a last fallback. |
| `STREAM_RELAY` | Base URL of a `relay/relay.py` instance. With it set, `/stream` fetches video bytes from the relay. |
| `STREAM_RELAY_TOKEN` | Shared secret the relay expects in `X-Relay-Token`. |

`relay/relay.py` is a standalone Python server with no dependencies. Run it on a host that can reach `*.googlevideo.com` when the machine running VibeTube cannot. It reads `RELAY_HOST`, `RELAY_PORT`, `RELAY_TOKEN` and `PIPED_API`.

## Dependencies

The base images are Chainguard images from `cgr.dev`, pinned by digest in the `Dockerfile`. The npm packages come from `registry.npmjs.org`, pinned by sha512 in `web/package-lock.json`. The build runs `npm ci --ignore-scripts`, so no package runs code at install time.

After changing a dependency, run `npm audit` and `npm audit signatures` in `web/` and read the lockfile diff. Before changing an image digest, verify the new one with the `cosign verify` command in the `Dockerfile` header.

## Known limits

- The server parses undocumented responses from `youtubei.googleapis.com`. When their shape changes, pages come back empty until the parsers in `internal/server` are updated.
- There is no trending feed. Home and the topic chips run searches.
- Quality, captions and seeking inside the iframe belong to the embed.
- Stream mode needs a muxed mp4. Many videos now offer only separate video and audio tracks, and the server reports that instead of playing them.
- The player's own control bar replaces the embed's controls, so there is no quality picker and no subtitle language choice. The subtitles button toggles English.
- The picture-in-picture window keeps the title strip the browser draws. Only stream mode gets a frameless window.
- The frontend has no test runner. The Go tests cover the parsers, the caches and the feed.

`legacy/` holds the first version, a Python server with a single-file page. It is there for reference.

## License

Apache License 2.0. See [LICENSE](LICENSE).
