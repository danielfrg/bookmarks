# Agent Instructions

Bookmarks is a self-hosted, single-user bookmark manager.
A full-stack Laravel for Rust application serves a REST API, an MCP endpoint, and an
Inertia + Svelte 5 + TypeScript frontend backed by SQLite. A Chrome extension
in `/extension` saves bookmarks and uploads full-page archives.

Read `PRODUCT.md` for user intent and `DESIGN.md` before changing the frontend.
The `README.md` and `justfile` are for humans: keep them current when changes are
user facing, avoid big restructures.

## Migration

The app is being ported from a Go + Svelte implementation that still lives on the
`main` branch (`cmd/`, `internal/`, `frontend/`). It is the reference for behavior:
read it with `git show main:<path>` and port behavior, not structure. Remove this
section when the port is complete.

## Project Layout

- `src/app.rs` — Application configuration (`Application::configure()`), migrations, routing, and middleware.
- `src/routes/` — Route definitions (`web.rs`, `api.rs`, and `health.rs`, `files.rs` and `mcp.rs`, which run outside both groups).
- `src/http/handlers/` — Request handlers organized by resource. Handlers at the top level serve the web UI and return Inertia pages; handlers in `api/` serve `/api` and return JSON resources.
- `src/http/requests.rs` — Validated input structs shared by the web and API handlers (`NewBookmark`, `EditBookmark`, `RenameTag`).
- `src/http/resources.rs` — The JSON shapes of the API (`BookmarkResource`, `TagResource`); models are never returned directly.
- `src/actions/` — Rules shared by more than one caller (saving and updating bookmarks, bulk actions, saved searches, renaming tags, creating and verifying API tokens, changing settings, Netscape import and export).
- `src/http/middleware/` — Application middleware (including `HandleInertiaRequests`).
- `src/models/` — Database models and factories. `Settings` is a single row, read with `Settings::current()`.
- `src/services/` — `search.rs`: the full-text index and bookmark search; `archive_files.rs`: gzipped archive files on disk; `images.rs`: favicons and previews; `fetch.rs`: the HTTP client for pages, which only connects to public addresses; `metadata.rs`, `capture.rs`, `reader.rs`: page metadata, basic captures and reader text; `netscape.rs`: reading and writing Netscape bookmark files.
- `src/mcp/` — The MCP endpoint: `mod.rs` answers JSON-RPC messages (stateless, one answer per POST), `tools.rs` holds the tools and their schemas.
- `src/jobs/` — Background work, run by `queue:work`: `FetchMetadata`, `CapturePage`, `ExtractReaderText`, `SaveToWayback`.
- `src/support/` — Framework-free helpers: URL normalization, auto-tagging rules, and the search query language in `query/`.
- `src/config/` — Application configuration structs; `bookmarks.rs` holds the app's own settings (`BOOKMARKS_*`).
- `src/console/` — Console commands. `start.rs` (`start`) is what the container runs: migrations, then the server and a queue worker as child processes that stop together. `import_legacy.rs` (`import:legacy <file>`) copies the old app's database and is temporary: delete it with its test and the `rusqlite` dependency once production is imported.
- `database/migrations/` — SQL migrations.
- `resources/js/pages/` — Inertia Svelte page components.
- `resources/js/layouts/` — Page layouts (`AppLayout.svelte` wraps every page).
- `resources/js/components/` — Shared Svelte components.
- `resources/js/lib/` — Frontend helpers.
- `resources/js/design-system/` — Synced design system; never edited by hand.
- `tests/` — Feature and direct component tests (`#[laravel::test]`). Tests run on an in-memory SQLite database, set in `src/testing.rs`. API tests make their requests through `tests/common`'s `Api`, which sends a valid token. Queued jobs are discarded in tests: run one with `app.job(..)`, assert on dispatch with `queue::fake()`, and fake outgoing HTTP with `client::fake()` in any test that looks up a page.
- `extension/` — Chrome extension (WXT + Svelte 5), its own package.
  `extension/src/design-system/` is synced from the shared design system and is never
  edited by hand (change it there and run its sync).

### Vocabulary

- **Archive**: a saved full-page file (single-file HTML, PDF, or upload). Each
  has a source: `extension`, `server`, `upload`, or `import` (archives from a
  one-time migration; nothing creates new ones). There is no "archived
  bookmark" state; archive always means the file.
- **Basic capture**: a `server`-source archive (server-side fetch, no JavaScript). A
  bookmark with only basic captures shows a badge until the extension adds a full one.
- **Reader text**: markdown extracted from the latest archive. Separate from
  archives, stored, indexed, and re-extractable.

## Behavior Invariants

- In production the app only answers its trusted hosts (`trusted_hosts` in `src/app.rs`): the `APP_URL` host and its subdomains, localhost, `BOOKMARKS_TRUSTED_HOSTS` and `BOOKMARKS_MCP_ALLOWED_HOSTS`. Only the last also opens MCP. `/healthz` is the only route exempt.
- Keep SQLite rollback journaling (no WAL); the database lives on NFS.
- Keep queries portable and full-text search behind its own interface; Postgres
  may replace SQLite later. Only `src/services/search.rs` and its migration know about
  the FTS5 table, and they are the only SQLite-specific code.
- The search index is written by the actions (`bookmarks::save`, `update`, `delete`,
  `tags::rename`, `delete`), in the same transaction as the change. Do not write
  bookmarks, tags or their links any other way without calling `search::index` or
  `search::rebuild`; in tests, call `search::rebuild()` after creating rows with factories.
- Routes: the REST API lives under `/api`, MCP at `/mcp`, files under `/archives`, `/favicons` and `/previews`, and health checks at `/healthz` and `/readyz`. The app pages are `/`, `/tags`, `/saved` and `/settings/{section}`; no catch-all, unknown paths are 404. The web UI changes data through web routes that redirect and are not pages: `POST /bookmarks`, `PATCH`/`DELETE /bookmarks/{id}`, `POST /bookmarks/bulk`, `POST /bookmarks/{id}/archives`, `POST /bookmarks/{id}/capture`, `POST /bookmarks/{id}/reader/extract`, `DELETE /archives/{id}`, `PATCH`/`DELETE /tags/{id}`, `POST /saved-searches`, `PUT`/`DELETE /saved-searches/{id}`, `POST /saved-searches/reorder`, `POST /tokens`, `DELETE /tokens/{id}`, `PATCH /settings/{section}`, `POST /import/netscape`. `GET /export/netscape` is a download.
- The web UI has no auth (it runs behind Cloudflare Access / internal network).
  Every `/api` request must carry an API token (`Authorization: Bearer` or `Token`),
  checked by the `require_api_token` middleware on the `api` group. Tokens are created
  and revoked only in the web UI (Settings → API, web routes `POST /tokens` and
  `DELETE /tokens/{id}`); no token route exists under `/api`. Only a token's SHA-256
  is stored, and the plaintext is shown once. MCP is open on its allowed hosts (localhost and
  `BOOKMARKS_MCP_ALLOWED_HOSTS`, checked by the `protect_mcp` middleware), but a token it
  is sent must verify.
- MCP and the HTTP API share one service layer and validation: an MCP tool calls the same actions and services, and never queries around them.
- Agents get reader text (paged markdown), never raw archive HTML.
- Server-side fetches must block non-public addresses: every fetch of a page or its resources goes through `services::fetch::Fetcher`, never through the framework's shared HTTP client.
- A new bookmark takes its defaults from the settings (unread, auto-tagging rules, Wayback) in `actions::bookmarks`, so every way of adding one behaves the same; saving an existing URL again does not reapply them.
- Background jobs are not edits: they must not change a bookmark's modified time, so they write with plain queries instead of `update!`.
- Archive files live on disk (gzipped) in the data directory, not in the database.

## Commands

- Run tests: `cargo test` (filter by name, e.g. `cargo test posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `cargo run -- <command>` if the `laravel` CLI is not installed
- Lint Rust: `cargo clippy --all-targets`
- Format Rust: `cargo fmt`
- Run everything locally: `pnpm dev` (server, queue worker, Vite)
- Typecheck frontend: `pnpm types:check`
- Frontend unit tests: `pnpm test` (`node --test` on `resources/js/lib/*.test.ts`)
- Lint/format frontend: `pnpm check` / `pnpm check:fix`
- Build frontend assets: `pnpm build`
- The app uses pnpm; where the bundled skills or framework docs say `npm run <script>`, use `pnpm <script>`.
- Container: `just image` builds it and `just smoke` runs `scripts/container-smoke.sh` against it. The image is distroless (no shell), runs as a non-root user with a read-only root, and writes only to `/data`.
- Extension: `just ext-install`, `just ext-dev`, `just ext-build`, `just ext-zip`.

## Conventions

- Check the installed framework docs first. Never guess Laravel for Rust APIs from Laravel PHP or other Rust frameworks—use the `writing-laravel-rust-apps` skill to locate and read the exact Markdown docs for the installed `laravel-rust` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's factory and policy in the same file as the model, and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`index`, `show`, `create`, `store`, `edit`, `update`, `destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler module rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Rust. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`app.get`, `app.post`, etc.) with subsystem fakes (`queue::fake`, `mail::fake`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Frontend Conventions

- Read `DESIGN.md` before changing the frontend.
- The web UI gets its data as Inertia props and changes it with Inertia visits to web routes; it never calls `/api`.
- The list page keeps its state in the URL: filters (`q`, `filter`, `sort`, `page`) and the open dialog (`view`, `edit`, `new` with `url` and `title`). `resources/js/lib/list-url.ts` builds those URLs.
- Helpers imported by unit tests (`resources/js/lib/*.ts`) import each other with relative paths and the `.ts` extension, so `node --test` can load them.
- The design system (Cadence theme and ui-sdk components, described in `DESIGN.md`) is
  synced from the design-system repo with `pnpm sync`; never edit the synced folder.
- The synced folder is `resources/js/design-system/`, theme CSS included: it stays one
  folder under `js/` because the sync owns a single destination.
- Import the synced design-system CSS first, then `palette.css` if any, then
  `app.css` last, so app rules win ties with the theme; prefer tokens and class selectors
  over `!important`. `app.css` keeps `@layer ui-sdk;` as its first statement. This app has no
  `palette.css`; the extension's `lib/boot.ts` follows the same order.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-rust-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Rust style.
- `database-and-models` — Models, typed queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`Valid<T>`), query structs (`Query<T>`), authorization hooks, and custom rules.
- `auth-and-authorization` — Session/request authentication, auth pages, `#[policy]` structs, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-rust-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + Svelte + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-rust` — Upgrading `laravel-rust` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
