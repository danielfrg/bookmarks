# Agent Instructions

Bookmarks is a self-hosted, single-user bookmark manager.
A full-stack Laravel for Go application serves a REST API, an MCP endpoint, and an
Inertia + Svelte 5 + TypeScript frontend backed by SQLite. A Chrome extension
in `/extension` saves bookmarks and uploads full-page archives.

Read `PRODUCT.md` for user intent and `DESIGN.md` before changing the frontend.
The `README.md` and `justfile` are for humans: keep them current when changes are
user facing, avoid big restructures.

## Project Layout

The Go module is `app`; packages import each other as `app/models`, `app/actions`, and so on.

- `main.go` — Runs the application with `bootstrap.Options()`.
- `bootstrap/app.go` — Application options (`bootstrap.Options()`): configuration, routes, middleware, trusted hosts, the database driver, migrations, commands, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`, and `bare.go` for the routes that run outside both groups: files and MCP). The health check `/healthz` is the framework's health route.
- `handlers/` — Request handler packages organized by resource. `handlers/<resource>` serves the web UI and returns Inertia pages; `handlers/api/<resource>` serves `/api` and returns JSON resources; models are never returned directly. A handler both groups route to (`netscapeexports`) lives in `handlers/`; a query or rule two handlers share lives in `models`, `actions` or a service, not in one of the handler packages.
- `http/requests/` — Validated input structs shared by the web and API handlers (`NewBookmark`, `EditBookmark`, `RenameTag`, `BulkRequest`, `ArchiveUpload`), the list page's query string (`ListQuery`), and `BookmarkURL`, the one rule for a URL a bookmark can have. The bookmark and settings actions take column values (`db.Values`) and, for bookmarks, a tags list where nil leaves the tags alone.
- `http/resources/` — The JSON shapes of the API (`resources.Bookmark`, `resources.Tag`); the web pages get the same shapes as props.
- `http/guard/` — The middleware that decides who may call `/api` (`RequireAPIToken`) and `/mcp` (`ProtectMCP`).
- `actions/` — Rules shared by more than one caller, one flat package (saving and updating bookmarks, bulk actions, saved searches, renaming tags, creating and verifying API tokens, changing settings, Netscape import and export).
- `models/` — Database models, enums and scopes. `Settings` is a single row, read with `models.CurrentSettings(ctx)`.
- `services/services.go` — The app's own settings (`services.Bookmarks`, the `BOOKMARKS_*` variables) and the services built in `services.New`, read anywhere with `services.From(ctx)`.
- `services/<name>/` — `search`: the full-text index and bookmark search; `archivefiles`: gzipped archive files on disk; `images`: favicons and previews; `fetch`: the HTTP client for pages, which only connects to public addresses; `metadata`, `capture`, `reader`: page metadata, basic captures and reader text; `netscape`: reading and writing Netscape bookmark files.
- `mcp/` — The MCP endpoint: JSON-RPC answers (stateless, one answer per POST) and the tools with their schemas.
- `jobs/` — Background work, run by `queue:work`: `FetchMetadata`, `CapturePage`, `ExtractReaderText`, `SaveToWayback`. Listed in `jobs.All`. Each carries its bookmark as a `queue:"model"` field, so the worker reloads the row and drops the job when the bookmark is gone.
- `support/<name>/` — Framework-free helpers: `urls` (URL normalization), `autotags` (auto-tagging rules), `query` (the search query language), and `sqlite` (the app's SQLite driver).
- `commands/` — Console commands, listed in `commands.All`. `start.go` (`start`) is what the container runs: migrations, then the server and a queue worker as child processes that stop together.
- `database/migrations/` — Migrations, listed in `migrations.All`. `database/factories/` — Model factories for tests.
- `resources/views/` — The root HTML view, embedded in the binary by `resources/resources.go`.
- `resources/js/pages/` — Inertia Svelte page components.
- `resources/js/layouts/` — Page layouts (`AppLayout.svelte` wraps every page).
- `resources/js/components/` — Shared Svelte components.
- `resources/js/lib/` — Frontend helpers.
- `resources/js/design-system/` — Synced design system; never edited by hand.
- `tests/` — `tests/tests.go` holds `tests.New(t)`, which builds the app on an in-memory SQLite database with a temporary data directory. Feature and direct component tests live in `tests/feature/*_test.go` (package `feature_test`, fixtures in `tests/feature/testdata/`). Pure packages (parsers, normalizers) are tested next to their code in `<pkg>/<name>_test.go`. API tests make their requests through `tests.API(t, client)`, which sends a valid token; MCP tests post to `http://localhost/mcp`, a host MCP answers on. Queued jobs are discarded in tests: run one with `client.Attempt(job)`, assert on dispatch with `queuetest.New(client)`, and fake outgoing HTTP with `httpclienttest.New(client)` in any test that looks up a page.
- `extension/` — Chrome extension (WXT + Svelte 5), its own package.
  `extension/src/design-system/` is synced from the shared design system and is never
  edited by hand (change it there and run its sync).

Packages are layered, and a package imports only what is below it (Go forbids import cycles):
`handlers` and `mcp`, then `actions`, then `jobs`, then `services/<name>`, then `services`,
then `models`, then `support/<name>`.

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

- In production the app only answers its trusted hosts (`trustedHosts` in `bootstrap/app.go`): the `APP_URL` host and its subdomains, localhost, `BOOKMARKS_TRUSTED_HOSTS` and `BOOKMARKS_MCP_ALLOWED_HOSTS`. Only the last also opens MCP. `/healthz` is the only route exempt.
- Keep SQLite rollback journaling (no WAL); the database lives on NFS. The app's own SQLite driver in `support/sqlite` exists only for this: the framework's driver turns WAL on. Keep it the driver in `bootstrap/app.go`.
- Keep queries portable and full-text search behind its own interface; Postgres
  may replace SQLite later. Only `services/search` and its migration know about
  the FTS5 table, and with `support/sqlite` they are the only SQLite-specific code.
- SQLite stores timestamps as text in the framework's format. Never write a timestamp with raw SQL in another format (no `CURRENT_TIMESTAMP`, no hand-formatted strings): pass a `time.Time` in UTC as a bound value. Use `date.Now(ctx)`, never `time.Now()`, so tests control time.
- The search index is written by the actions (`SaveBookmark`, `UpdateBookmark`, `DeleteBookmark`,
  `RenameTag`, `DeleteTag`), in the same transaction as the change. Do not write
  bookmarks, tags or their links any other way without calling `search.Index` or
  `search.Rebuild`; in tests, call `search.Rebuild` after creating rows with factories.
- Routes: the REST API lives under `/api`, MCP at `/mcp`, files under `/archives`, `/favicons` and `/previews`, and health checks at `/healthz` and `/readyz`. The app pages are `/`, `/tags`, `/saved` and `/settings/{section}`; no catch-all, unknown paths are 404. The web UI changes data through web routes that redirect and are not pages: `POST /bookmarks`, `PATCH`/`DELETE /bookmarks/{id}`, `POST /bookmarks/bulk`, `POST /bookmarks/{id}/archives`, `POST /bookmarks/{id}/capture`, `POST /bookmarks/{id}/reader/extract`, `DELETE /archives/{id}`, `PATCH`/`DELETE /tags/{id}`, `POST /saved-searches`, `PUT`/`DELETE /saved-searches/{id}`, `POST /saved-searches/reorder`, `POST /tokens`, `DELETE /tokens/{id}`, `PATCH /settings/{section}`, `POST /import/netscape`. `GET /export/netscape` is a download.
- The web UI has no auth (it runs behind Cloudflare Access / internal network).
  Every `/api` request must carry an API token (`Authorization: Bearer` or `Token`),
  checked by middleware on the whole API group. Tokens are created
  and revoked only in the web UI (Settings → API, web routes `POST /tokens` and
  `DELETE /tokens/{id}`); no token route exists under `/api`. Only a token's SHA-256
  is stored, and the plaintext is shown once. MCP is open on its allowed hosts (localhost and
  `BOOKMARKS_MCP_ALLOWED_HOSTS`, checked by middleware on the MCP route), but a token it
  is sent must verify.
- MCP and the HTTP API share one service layer and validation: an MCP tool calls the same actions and services, and never queries around them.
- Agents get reader text (paged markdown), never raw archive HTML.
- Server-side fetches must block non-public addresses: every fetch of a page or its resources goes through the `fetch.Fetcher` in `services.From(ctx).Fetcher`, never through the framework's shared HTTP client.
- A new bookmark takes its defaults from the settings (unread, auto-tagging rules, Wayback) in `actions`, so every way of adding one behaves the same; saving an existing URL again does not reapply them.
- Background jobs are not edits: they must not change a bookmark's modified time, so they write with table queries (`db.Table("bookmarks")...Update`), which leave timestamps alone, instead of updating the model.
- `jobs` never imports `actions` (the actions dispatch the jobs, and Go forbids the cycle): what a job and an action both need lives in a service.
- Archive files live on disk (gzipped) in the data directory, not in the database.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Bookmarks`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Run everything locally: `pnpm dev` (server, queue worker, Vite)
- Typecheck frontend: `pnpm types:check`
- Frontend unit tests: `pnpm test` (`node --test` on `resources/js/lib/*.test.ts`)
- Lint/format frontend: `pnpm check` / `pnpm check:fix`
- Build frontend assets: `pnpm build`
- The app uses pnpm; where the bundled skills or framework docs say `npm run <script>`, use `pnpm <script>`.
- Container: `just image` builds it and `just smoke` runs `scripts/container-smoke.sh` against it. The image is distroless (no shell), runs as a non-root user with a read-only root, and writes only to `/data`.
- Extension: `just ext-install`, `just ext-dev`, `just ext-build`, `just ext-zip`.

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, and group small sets of related types together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Handlers return `*web.Response` and fail with `web.Fail(err)` or `web.Abort(status)`; below handlers, errors are returned (wrapped with `%w` when that adds context).
- Decoded structs carry a `json` tag on every field: the app builds with `encoding/json/v2` semantics, where field names match exactly.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers, no `utils` or `helpers` packages). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `httpclienttest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Name tests as sentences (`TestSavingAnExistingURLMergesIntoIt`). Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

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

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + Svelte + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
