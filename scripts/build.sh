#!/usr/bin/env bash
# Build the LocalTube image locally from public sources: Chainguard bases from cgr.dev
# (pinned by digest in the Dockerfile) and npm packages from registry.npmjs.org (pinned
# by hash in web/package-lock.json). Nothing is pushed anywhere: the image stays in the
# local Docker engine. No credentials are needed.
#
#   scripts/build.sh            build localtube:latest (+ a timestamp tag)
#   docker compose up -d        run it at http://localhost:8000
#
# Needs: docker with buildx.
set -euo pipefail
cd "$(dirname "$0")/.."

TAG=${TAG:-$(date -u +%Y%m%d-%H%M%S)}

docker buildx build --load \
  --label org.opencontainers.image.title=localtube \
  --label org.opencontainers.image.created="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t "localtube:$TAG" -t localtube:latest .
echo ">> built localtube:$TAG (also tagged localtube:latest)"
echo ">> run:  docker compose up -d   then open http://localhost:8000"
