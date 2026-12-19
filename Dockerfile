# VibeTube: Svelte SPA + Go backend in one static binary, on Chainguard hardened images.
# Sources are public: base images from cgr.dev (Chainguard's registry), npm packages
# from registry.npmjs.org. Nothing here needs credentials. Build with scripts/build.sh.
#
# Trust rests on two pins, so change them with care:
#   - Base images are pinned by digest. A tag can move; a digest cannot. Refresh with
#       docker buildx imagetools inspect cgr.dev/chainguard/<image>:<tag>
#     and, if cosign is installed, verify the new digest before pinning it:
#       cosign verify cgr.dev/chainguard/<image>@<digest> \
#         --certificate-oidc-issuer=https://token.actions.githubusercontent.com \
#         --certificate-identity=https://github.com/chainguard-images/images/.github/workflows/release.yaml@refs/heads/main
#   - npm packages are pinned by the sha512 hashes in web/package-lock.json. `npm ci`
#     refuses any tarball that does not match. Install scripts are off.
# There is no "# syntax=" line on purpose: it would pull an unpinned frontend image
# from Docker Hub, and the built-in frontend covers everything used here.

ARG REGISTRY=cgr.dev
ARG NODE_IMAGE=${REGISTRY}/chainguard/node:latest-dev@sha256:93392e072927d7aa481d63dea2c8cafb33363806b5f4eee119d589483250b1f6
ARG GO_IMAGE=${REGISTRY}/chainguard/go:latest@sha256:a511fcd77dfae89e28cea07d9febda45a03bd3e762489e848d8a49fa6eaa8200
ARG RUNTIME_IMAGE=${REGISTRY}/chainguard/static:latest@sha256:218b3cb8fca3cd3a092905bf31228eaa4f1f9e5c3034ebfb3939e2661b2fec44

# ---- 1. frontend --------------------------------------------------------------
FROM ${NODE_IMAGE} AS web
WORKDIR /app/web
COPY --chown=65532:65532 web/package.json web/package-lock.json ./
# Exact versions and hashes from the lockfile, public registry, no install scripts.
RUN npm ci --ignore-scripts --no-audit --no-fund --registry=https://registry.npmjs.org/
COPY --chown=65532:65532 web/ ./
RUN npm run check && npm run build

# ---- 2. backend (embeds the built frontend) -----------------------------------
FROM ${GO_IMAGE} AS build
WORKDIR /src
# Standard library only: no module downloads needed.
COPY go.mod ./
COPY main.go ./
COPY internal ./internal
COPY --from=web /app/web/dist ./web/dist
RUN go vet ./... \
 && CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/vibetube .

# ---- 3. runtime: static, distroless, non-root ---------------------------------
FROM ${RUNTIME_IMAGE}
COPY --from=build /out/vibetube /usr/bin/vibetube
ENV HOST=0.0.0.0 PORT=8000
EXPOSE 8000
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/usr/bin/vibetube", "healthcheck"]
ENTRYPOINT ["/usr/bin/vibetube"]
