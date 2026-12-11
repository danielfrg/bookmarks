# The frontend is the same on every platform, so it is built once, on the build machine.
FROM --platform=$BUILDPLATFORM node:26.10.0-bookworm-slim@sha256:3ffc19ea878019d9e9ae8971732ad4a03cda44f167107173174b60ed7c65bed3 AS frontend
WORKDIR /src
RUN npm install --global pnpm@10.28.0
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY vite.config.ts tsconfig.json ./
COPY resources/ ./resources/
COPY public/ ./public/
RUN pnpm build && test -s public/build/manifest.json

# Go compiles for the target platform on the build machine, so nothing here runs under emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build
WORKDIR /src
# The modules first, so a change to the app does not download them again.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
# The SQLite driver is pure Go, so the binary is static and needs nothing from the base image.
RUN mkdir -p /out/app /out/data \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
       go build -trimpath -ldflags='-s -w' -o /out/app/bookmarks . \
    && chmod 700 /out/data
# The views are inside the binary; the built frontend is read from public/ next to it.
COPY --from=frontend /src/public/ /out/app/public/

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/app/ /app/
COPY --from=build --chown=65532:65532 /out/data/ /data/
ARG VCS_REF
LABEL org.opencontainers.image.source="https://github.com/danielfrg/bookmarks" \
      org.opencontainers.image.revision=$VCS_REF \
      org.opencontainers.image.licenses="Apache-2.0"
# Everything the app keeps lives in /data: the database, archives, favicons and previews.
# APP_KEY and APP_URL are set where the container runs.
ENV APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8080 \
    DATABASE_URL=sqlite:///data/database.sqlite \
    SESSION_DRIVER=database \
    CACHE_STORE=database \
    QUEUE_CONNECTION=database \
    BOOKMARKS_DATA_DIR=/data
WORKDIR /app
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/app/bookmarks"]
# Migrations, then the server and the queue worker together.
CMD ["start"]
