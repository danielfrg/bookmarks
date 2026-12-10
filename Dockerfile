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

FROM rust:1.100.0-bookworm@sha256:75d26c23c24cc6ea1cdabf0714a6bff8fd7bf3248716043fd7ae86dac7f41b94 AS build
WORKDIR /src
# The dependencies first, against an empty app, so a change to the app does not rebuild them.
COPY Cargo.toml Cargo.lock build.rs ./
RUN mkdir -p src database/migrations database/schema \
    && echo 'fn main() {}' > src/main.rs \
    && touch src/lib.rs \
    && cargo build --release --locked \
    && rm -rf src
COPY src/ ./src/
COPY database/ ./database/
RUN touch src/main.rs src/lib.rs && cargo build --release --locked
RUN mkdir -p /out/app/resources /out/data \
    && cp target/release/bookmarks /out/app/bookmarks \
    && chmod 700 /out/data
COPY resources/views/ /out/app/resources/views/
COPY --from=frontend /src/public/ /out/app/public/

FROM gcr.io/distroless/cc-debian13:nonroot@sha256:147226966a55b5d45e282d5c504872f2b0abcc2ef2a3a7eba44f8e175f872bdd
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
    DATABASE_URL="sqlite:///data/database.sqlite?mode=rwc&journal_mode=delete&busy_timeout=5000" \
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
