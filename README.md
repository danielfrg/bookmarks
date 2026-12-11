# Bookmarks

A bookmark manager.

- One Chrome extension saves the bookmark and a full-page archive
  (SingleFile-style) as you see it.
- Every archive gets a stored reader-text version, indexed for full-text search.
- REST API and an MCP (`/mcp`) endpoint, so agents can search and read your bookmarks.
- One container with a single Go binary; SQLite database.
- Inspired by [Linkding](https://linkding.link/) and basically a port from Python + Django to Go + Svelte (~10x less memory used!).

**Personal project**: This is completely vibe coded for my own personal use. I won't be accepting feature requests or PRs. You're welcome to fork it and make it your own.

![Bookmarks](docs/screenshot.png)

## Installation

### Docker

```zsh
# Once: a key for the app's cookies and sessions
docker run --rm ghcr.io/danielfrg/bookmarks:latest key:generate --show

docker run -it \
  -p 127.0.0.1:8080:8080 \
  -v bookmarks-data:/data \
  -e APP_URL=http://localhost:8080 \
  -e APP_KEY=base64:... \
  ghcr.io/danielfrg/bookmarks:latest
```

- Open [http://localhost:8080](http://localhost:8080)
- The SQLite database, previews and archives are stored in `/data`; nothing else is written
- The container runs as UID/GID 65532
- One container runs everything: it migrates the database, then runs the server and the
  queue worker that fetches pages in the background
- It only answers requests for the host in `APP_URL` (and its subdomains) and for localhost

Published images support Linux AMD64 and ARM64. `latest` tracks `main`.

### Standalone

Build it (see [Build](#build)) and run it from the project directory, which holds the
`public/` and `storage/` folders the binary reads and writes:

```sh
./app start
```

Open [http://127.0.0.1:8000](http://127.0.0.1:8000). Settings are environment variables or
a `.env` file, see [Configuration](#configuration).

## Usage

### Search syntax

| Query | Meaning |
| --- | --- |
| `#tag` | Has the tag |
| `!unread` | Unread bookmarks |
| `!untagged` | Bookmarks without tags |
| `!basic` | Basic captures (no full archive) |
| `!noarchive` | Bookmarks with no archive at all |
| `"exact phrase"` | Phrase match |
| `foo and bar`, `foo or bar`, `not foo` | Boolean operators |

### Keyboard shortcuts

On the list, with no dialog open; `?` shows them in the app.

| Key | Action |
| --- | --- |
| `n` | Add a bookmark |
| `s` or `/` | Focus search |
| `j` / `k` or `↓` / `↑` | Move the highlighted row |
| `Enter` or `o` | Open the highlighted link in a new tab |
| `v` | View details |
| `e` | Edit |

### API tokens

Create API tokens in the web UI under **Settings → API**: give each app its own
named token (the Chrome extension, an agent). Every request to `/api` must send one,
as `Authorization: Bearer <token>`.

### Settings

**Settings** in the web UI holds what can change while the app runs: whether new
bookmarks start unread, how many are listed per page, whether favicons and preview
images are downloaded, and whether new bookmarks are sent to the Internet Archive.

**Auto-tagging** adds tags to new bookmarks by URL. One rule per line: a URL pattern
followed by the tags to add, for example `example.com/blog reading tech`. A host also
matches its subdomains, a path matches its subpaths, and `#` starts a comment.

**Import & export** moves bookmarks in and out as a Netscape HTML file, the format
browsers and other bookmark managers use. Importing a URL that is already saved adds
the file's tags to it and never erases what is stored.

### Endpoints

- `/mcp`: MCP server for agents (search, read, list tags and add bookmarks), over Streamable HTTP. It needs no token, and only answers on localhost and the hosts in `BOOKMARKS_MCP_ALLOWED_HOSTS`
- `/healthz`, `/readyz`: health checks

### Chrome extension

The Chrome extension lives in `extension/`; see [extension/README.md](extension/README.md)
to build it and load it unpacked.

## Configuration

Settings are environment variables. `.env.example` lists all of them; these are the ones
that matter when running the app. The defaults in the last column are the image's.

| Name | Default | In the image | Meaning |
| --- | --- | --- | --- |
| `APP_URL` | `http://localhost:8000` | set it | Public address of the app. In production only this host, its subdomains and localhost are answered |
| `APP_KEY` | none | set it | Secret for cookies and sessions, from `./app key:generate --show` |
| `APP_ENV` | `local` | `production` | `production` turns on host checks and hides error details |
| `SERVER_HOST`, `SERVER_PORT` | `127.0.0.1`, `8000` | `0.0.0.0`, `8080` | Address to listen on |
| `DATABASE_URL` | `sqlite:storage/app/database.sqlite` | `sqlite:///data/database.sqlite` | The SQLite database: a path relative to the project directory, or `sqlite:///absolute/path`. It never uses WAL, so it is safe on network storage |
| `BOOKMARKS_DATA_DIR` | `storage/app/data` | `/data` | Where archives, favicons and previews are kept |
| `BOOKMARKS_TRUSTED_HOSTS` | unset | unset | Other comma-separated hostnames the app is reached at. MCP does not answer on them |
| `BOOKMARKS_MCP_ALLOWED_HOSTS` | unset | unset | Extra comma-separated hostnames the MCP endpoint accepts (localhost is always allowed) |
| `BOOKMARKS_MAX_UPLOAD_MB` | `100` | `100` | Maximum uncompressed archive size, in MB |
| `BOOKMARKS_FAVICON_PROVIDER` | Google favicon service | same | Favicon URL template containing `{url}`; empty turns favicons off |
| `BOOKMARKS_ALLOW_PRIVATE_FETCH` | `false` | `false` | Let the server fetch private/loopback addresses |

Health checks: `/healthz` answers on any host; `/readyz` also checks the database and
follows the host rule above, so a probe by IP address must send the app's `Host`.

## Development

Requires Go, Node, pnpm.

```sh
pnpm install
cp .env.example .env # first time only
laravel key:generate # first time only
laravel migrate      # first time, and after adding a migration
pnpm dev             # app server, queue worker and Vite dev server
go test ./...        # tests
go vet ./...
pnpm check           # frontend lint and format
pnpm types:check     # frontend type checks
pnpm test            # frontend unit tests
```

The design system is synced from the shared design system and is never edited by hand.

## Build

```sh
pnpm build           # frontend assets
go build -o app .    # the binary

just image           # the container image
just smoke           # run the image and check it end to end
```
