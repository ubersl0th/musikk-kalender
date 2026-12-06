# Musikk-kalender

An advent calendar of songs: one new YouTube song every day from 1 to 24 December, styled like a rave.

- **Public page** (`/`): 24 doors. Only days up to today (Europe/Oslo time) are unlocked. Click a door, then hit **Drop it** to reveal the song. Opened doors are remembered in `localStorage`.
- **Admin** (`/admin`): log in with `ADMIN_PASSWORD` and manage the song (title, artist, YouTube link, note) for each day.

## Stack

| Layer | Choice |
|---|---|
| Server | Go `net/http` |
| Database | SQLite via `modernc.org/sqlite` (pure Go, no cgo) |
| Views | [templ](https://templ.guide) |
| Interactivity | [Datastar](https://data-star.dev) v1 (`datastar-go` SDK, SSE patches) |
| UI components | [DatastarUI](https://datastar-ui.com), vendored in `components/` (MIT, see `components/LICENSE.datastarui`) |
| CSS | Tailwind v4, standalone CLI (no Node) |
| Dev server | [templier](https://github.com/romshark/templier) hot reload |

### How the public flow works

1. `GET /` renders the grid. **The page contains no song data at all.**
2. Clicking an unlocked door runs `@get('/days/N')`. The server checks the date and patches the dialog body over SSE.
3. **Drop it** starts the CSS reveal animation and calls `@get('/days/N/reveal')`. This is the only endpoint that returns a song, and it refuses future days.
4. When the animation ends, the day is added to `$opened` and saved to `localStorage` through `assets/js/storage.js`. That helper is needed because `data-persist` is a Datastar Pro feature.

## Development

```sh
cp .env.example .env.local   # set ADMIN_PASSWORD / SESSION_SECRET (openssl rand -hex 32)
make dev                     # downloads tailwind to ./bin, installs templier, runs it
```

Open <http://localhost:7331>. templier regenerates the templ code, rebuilds, rebuilds the CSS and reloads the browser on save.

To test a specific date, set `DEV_NOW=2026-12-06T12:00` in `.env.local`.

```sh
make test    # go test ./...
make build   # bin/app with all assets embedded
```

## Configuration

| Variable | Default | Notes |
|---|---|---|
| `ADMIN_PASSWORD` | *(required)* | min 8 chars |
| `SESSION_SECRET` | *(required)* | min 32 chars, signs the admin cookie |
| `PORT` | `8080` | |
| `DB_PATH` | `musikk-kalender.db` | |
| `TIMEZONE` | `Europe/Oslo` | decides when doors unlock |
| `DEV` | `false` | serve assets from disk |
| `INSECURE_COOKIES` | `false` | `true` for plain-http local dev only |
| `TRUST_PROXY` | `false` | use `X-Forwarded-For` for the login rate limit (behind a proxy only) |
| `DEV_NOW` | – | freeze "now", e.g. `2026-12-06T12:00` |

## Deploy

```sh
docker build -t musikk-kalender .
docker run -p 8080:8080 -v kalender-data:/data \
  -e ADMIN_PASSWORD=... -e SESSION_SECRET=... musikk-kalender
```

Run it behind HTTPS, because the admin cookie is `Secure`. Health check: `GET /healthz`.
