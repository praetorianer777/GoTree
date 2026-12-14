<p align="center">
  <img src="assets/logo.svg" alt="GoTree — Go-powered genealogy software" width="300">
</p>

# GoTree

A lightweight, self-hosted family tree app. One Go binary with an embedded React UI and a single
SQLite file — no database server, no cloud account.

**Status:** early development.

## Planned features

- People, families, events, places, sources and citations
- Photos and documents attached to people and events
- Pedigree, descendant, hourglass and family-group views with pan & zoom
- GEDCOM 5.5.1 and 7.0 import and export
- Gramps import (`.gramps` XML or a `.gpkg` package) with shared events, place hierarchy,
  citations, photos and their face regions
- Relationship calculator ("how is A related to B?")
- Single user today, data model ready for multiple users and trees

## Stack

- Backend: Go, chi, SQLite (`modernc.org/sqlite`, no CGO), goose, sqlc
- Frontend: React, TypeScript, Vite, Tailwind CSS, React Flow
- Deployment: single binary (`go:embed`) or Docker image (`ghcr.io/praetorianer777/gotree`)

## Running

```bash
docker run -d -p 8080:8080 -v gotree-data:/data ghcr.io/praetorianer777/gotree
```

or download a binary from the releases page and run `./gotree`. Open http://localhost:8080.

Image tags: `latest` and `X.Y.Z` / `X.Y` are releases; `edge` is the newest commit on `main` that
passed CI (also as `sha-<commit>`), reporting a version like `0.1.0-dev+3c7d404`. Use `edge` to try
what is coming, not for the tree you rely on.

### Docker Compose

[`compose.yaml`](compose.yaml) runs the image with a named volume, a restart policy and a health
check:

```bash
curl -O https://raw.githubusercontent.com/praetorianer777/GoTree/main/compose.yaml
docker compose up -d
```

`GOTREE_TAG` picks the image tag (default `latest`), `GOTREE_PORT` the host port (default
`8080`) and `GOTREE_BIND` the host address (default `127.0.0.1`); set them in the shell or in a
`.env` file next to `compose.yaml`. The settings below go under `environment:`, where the file
lists them commented out.

> [!WARNING]
> A fresh GoTree lets whoever opens it first create the admin account. The compose file therefore
> publishes the port on `127.0.0.1` only, and `docker run -p 8080:8080` above is meant for your
> own machine. Before you make GoTree reachable from other machines, finish the setup in the
> browser or set `GOTREE_ADMIN_PASSWORD`, and serve it over https through a reverse proxy (see
> below); then set `GOTREE_BIND=0.0.0.0`, or point the proxy at `127.0.0.1:8080`.

To update, pull the new image and recreate the container; the data stays in the volume:

```bash
docker compose pull && docker compose up -d
```

The data lives in the Docker volume `gotree_gotree-data` (`docker volume inspect
gotree_gotree-data` shows where on disk); `docker compose down` keeps it, `docker compose down -v`
deletes it. To use a host directory instead, replace `gotree-data:/data` with a path such as
`./data:/data` and make it writable for UID 65532, the image's nonroot user.

The image's health check runs `gotree healthcheck`, which requests `/api/health` on the address
from `GOTREE_LISTEN_ADDR` and exits non-zero unless it answers 200; the binary offers the same
command outside Docker. It reads the settings the same way as the server, so pass it the same
`-listen` flag if you start the server with one.

| Setting | Flag | Environment | Default |
|---|---|---|---|
| Data directory (database, media) | `-data-dir` | `GOTREE_DATA_DIR` | `./data` (`/data` in Docker) |
| Listen address | `-listen` | `GOTREE_LISTEN_ADDR` | `:8080` |
| First admin account (only used while there is none) | | `GOTREE_ADMIN_USER`, `GOTREE_ADMIN_PASSWORD` | `admin`, unset |
| Largest upload (MB) | | `GOTREE_MAX_UPLOAD_MB` | `100` |

On first start GoTree asks you in the browser to create the admin account and name your tree.
For unattended installs, set `GOTREE_ADMIN_PASSWORD` instead.

GoTree speaks plain http and leaves TLS to a reverse proxy; do not expose it to the internet
without one. Behind a reverse proxy, terminate TLS there and forward `X-Forwarded-Proto: https` so the session
cookie is marked secure. Failed logins are throttled per client address; GoTree sees the proxy's
address, so the limit then applies to all clients together.

Behind a reverse proxy, allow request bodies as large as the upload limit.

### Users and members

Administrators manage accounts under **Settings → Users**: create a user with a temporary password
(they choose their own after signing in) or an invitation link (single use, valid 7 days), change
display names and roles, reset a password (a temporary one, or a reset link valid 72 hours, which
also stops the old password), disable and enable accounts, and delete them. A disabled account is
signed out everywhere and its API tokens stop working until it is enabled again. GoTree sends no
e-mail: pass the link on yourself. The last active administrator cannot be demoted, disabled or
deleted, nobody can disable or delete themselves, and an account that is the last owner of a tree
cannot be deleted until the tree has another owner.

**Service accounts** are for apps such as a voice diary: they cannot sign in and only work through
API tokens an administrator creates for them under Settings → Users
([docs/api.md](docs/api.md#service-accounts)). Every API token has scopes that say what it may
read and change ([docs/api.md](docs/api.md#scopes)).

The owners of a tree add existing accounts to it under **Settings → Members of …** as owner, editor or
viewer, change their roles and remove them; a tree always keeps an owner. Everyone changes their own
display name and password and signs out their other devices under **Settings → Account**. Changes to
accounts and members are recorded in the change log.

### Lost password

GoTree has no "forgot password" e-mail. An administrator can reset a password under Settings →
Users. When that is not possible, for example because the administrator's own password is lost,
whoever runs the server resets it with the binary itself, while GoTree keeps running:

```bash
docker compose exec gotree /gotree reset-password admin   # Docker Compose
./gotree reset-password admin                              # binary, same -data-dir as the server
```

It asks for the new password twice without showing it; scripts pipe it in with `--stdin` instead
(`--stdin` reads the first line). The password is never taken as an argument, where it would land
in the shell history. The same rules as at setup apply (at least 10 characters). The user is
signed out everywhere; their API tokens keep working. `--admin` also makes them an administrator,
for when no administrator is left. Service accounts have no password and are refused.

`gotree users` lists the usernames with their kind (person or service), role, status and last
sign-in, to find the right name:

```bash
docker compose exec gotree /gotree users
```

Both read the data directory like the server (`-data-dir` or `GOTREE_DATA_DIR`) and refuse one
that has no database yet.

### Recording voices

The story page, the person page (under **Voices**) and the media list can record a voice in the
browser, on phones too. Browsers only offer the microphone to pages served over **HTTPS** (or as
`http://localhost` on the same machine), so serve GoTree over HTTPS, e.g. behind the reverse
proxy above, to record from other devices; over plain http the recorder says so and uploads of
recordings made elsewhere still work.

Recordings are kept exactly as recorded: Opus in WebM from Chrome, Firefox and Android, AAC in MP4
(`.m4a`) from Safari and iOS. Both, like MP3, are fine for the archive; there is no need to convert
to WAV, which only takes up more space. GoTree does not transcribe: run a tool such as Whisper
wherever you like and upload its WebVTT, SRT or JSON on the recording's page or through the API
([docs/api.md](docs/api.md#upload-a-transcript)). The timed transcript then follows playback and
serves as the player's captions.

The migration map loads its background tiles from openstreetmap.org in the browser; everything
else GoTree shows comes from your own server.

### Immich

GoTree can show the photos of a person from your own [Immich](https://immich.app) and add the ones
you choose, with Immich's face boxes as face tags. Added photos stay in Immich and are linked, not
copied, unless you ask GoTree to keep a copy; backups contain only their details. Set the address and a read-only API key
under **Settings → Immich**; [docs/immich.md](docs/immich.md) lists the key permissions and shows
how to set the key from a file with curl.

### Backup and restore

Everything lives in the data directory: the database `gotree.db` and `media/` with the uploaded
files. Administrators can download both as one zip under **Import & export → Backup**; the
database in it is a consistent snapshot taken while GoTree keeps running. Copying the data
directory works too, but only while GoTree is stopped, since the database may have changes in
its `-wal` file that a copy taken mid-write would miss.

To restore, stop GoTree, unzip the backup into an empty data directory (so that `gotree.db` and
`media/` sit directly in it) and start GoTree again. Thumbnails are not in the backup; they are
made again when first shown.

Keep backups as safe as the server itself: the database in them holds every user's password hash
and the Immich API keys, as well as the whole tree. The same goes for copies of the data
directory; GoTree creates the database readable by its own user only (`0600`) and the Docker
image's data directory closed to other users (`0700`).

## Development

Requires Go and Node.js (LTS).

```bash
make dev     # API on :8080, Vite on :5173 with hot reload (proxies /api)
make build   # frontend + single binary ./gotree
make test    # ./run-tests.sh — the same gate the pre-push hook and CI use
```

The end-to-end tests (`web/e2e`, Playwright) use the installed Chrome or Chromium; set
`CHROME_PATH` if it is not found in the usual places.

Layout: `cmd/gotree` (entry point), `internal/` (`config`, `db` + migrations, `gendate` GEDCOM
dates, `store` domain logic, `api` HTTP handlers), `web/` (React app, embedded into the binary
via `web/embed.go`).

### Adding a language

GoTree speaks English and German. The UI follows the browser language until someone picks one in
Settings → Appearance, the account menu or the sign-in page; the choice is kept in `localStorage`.
To add a language:

1. Copy `web/src/locales/en.json` to `web/src/locales/<code>.json` and translate every value.
   Keep the `{{placeholders}}` and `<tags>`; plural keys (`_one`, `_other`) follow
   [i18next's plural rules](https://www.i18next.com/translation-function/plurals); a language with
   more plural forms than `_one` and `_other` needs its extra suffixes allowed in the key test below.
2. Register it in `web/src/i18n.ts` (`resources` and `languages`), add `language.<code>` with the
   language's own name to every locale, and allow the code in `web/public/theme.js`.
3. `gedDate.format` is `gedcom` to show dates as GEDCOM writes them (`ABT 12 MAR 1850`), or a BCP 47
   locale (`de-DE`) to spell them out with `Intl` and the `gedDate.*` phrases (`um 12. März 1850`).
4. `serverError.*` translates the server's English messages; the English values must match the
   server's text exactly, since they are how a message is recognized.
5. The calendar feed has its own few strings in `internal/api/calendar.go` (`feedLanguages`).

`web/src/locales/locales.test.ts` fails when a locale misses a key of English, has an extra or an
empty one, or uses a placeholder English does not pass.

## Releasing

`./release.sh` derives the next version from the Conventional Commits since the last tag, moves
the `[Unreleased]` section of `CHANGELOG.md` into the release, updates `VERSION`, commits and
tags. `./release.sh --dry-run` shows what it would do. Pushing the tag
(`git push origin main --follow-tags`) triggers the release workflow, which publishes binaries
for Linux, macOS and Windows and a multi-arch Docker image.

## License

[AGPL-3.0](LICENSE)

The logo builds on the Go gopher, designed by [Renée French](https://reneefrench.blogspot.com/) and
licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). See [NOTICE](NOTICE); the app
shows the same credit on the login page, in the sidebar and on share links.
