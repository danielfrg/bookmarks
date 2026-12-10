# Bookmarks

A bookmark manager.

- One Chrome extension saves the bookmark and a full-page archive
  (SingleFile-style) as you see it.
- Every archive gets a stored reader-text version, indexed for full-text search.
- REST API and an MCP (`/mcp`) endpoint, so agents can search and read your bookmarks.
- Single Go binary with the web UI embedded; SQLite database.
- Inspired by [Linkding](https://linkding.link/) and basically a port from Python + Django to Go + Svelte (~10x less memory used!).

**Personal project**: This is completely vibe coded for my own personal use. I won't be accepting feature requests or PRs. You're welcome to fork it and make it your own.

![Bookmarks](docs/screenshot.png)

## Installation

### Docker

```zsh
docker run -it \
  -p 127.0.0.1:8080:8080 \
  -v bookmarks-data:/data \
  -e BOOKMARKS_PUBLIC_URL=http://localhost:8080 \
  ghcr.io/danielfrg/bookmarks:latest
```

- Open [http://localhost:8080](http://localhost:8080)
- The SQLite database, previews and archives are stored in `/data`
- The container runs as UID/GID 65532

Published images support Linux AMD64 and ARM64. `latest` tracks `main`.

### Standalone

Build the single binary with the frontend embedded (see [Build](#build)) and run it:

```sh
./bookmarks
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). Settings are environment variables, see
[Configuration](#configuration).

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

All settings are environment variables.

| Name | Default | Meaning |
| --- | --- | --- |
| `BOOKMARKS_ADDR` | `127.0.0.1:8080` | Address to listen on |
| `BOOKMARKS_DATA_DIR` | `./data` | Data directory; the database is `<DATA_DIR>/bookmarks.db` |
| `BOOKMARKS_PUBLIC_URL` | `http://127.0.0.1:8080` | Public origin of the app (no path) |
| `BOOKMARKS_MCP_ALLOWED_HOSTS` | unset | Extra comma-separated hostnames the MCP endpoint accepts (localhost is always allowed) |
| `BOOKMARKS_MAX_UPLOAD_MB` | `100` | Maximum uncompressed archive size, in MB |
| `BOOKMARKS_FAVICON_PROVIDER` | Google favicon service | Favicon URL template containing `{url}` |
| `BOOKMARKS_ALLOW_PRIVATE_FETCH` | `false` | Let the server fetch private/loopback addresses |

## Development

Requires Rust, Node, pnpm.

```sh
pnpm install
pnpm dev             # app server, queue worker and Vite dev server
cargo test           # tests
cargo clippy --all-targets
pnpm check           # frontend lint and format
pnpm types:check     # frontend type checks
pnpm test            # frontend unit tests
```

The design system is synced from the shared design system and is never edited by hand.

## Build

```sh
pnpm build           # frontend assets
cargo build --release
```
