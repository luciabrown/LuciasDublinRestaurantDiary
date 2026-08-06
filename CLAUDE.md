# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A personal, interactive Leaflet map of Dublin restaurants. Restaurants are never added by hand — they're pulled from OpenStreetMap via Overpass and synced into the database. Clicking a marker cycles its diary status: **red** (haven't been) → **yellow** (want to visit) → **green** (been there) → back to red.

## Commands

```bash
go run ./cmd/server   # run the web server (http://localhost:8080)
go run ./cmd/sync     # fetch/upsert restaurants from OpenStreetMap into the DB
go build ./...        # build everything
go vet ./...          # vet
go test ./...         # unit/integration tests (internal/db, internal/osm, cmd/server)
go run ./cmd/smoketest [-url ...]  # hit a live deployment's /healthz and /api/restaurants
```

Local dev needs no setup: with no `DATABASE_URL` set, the server uses `file:local.db` and applies `internal/db/schema.sql` automatically on startup. The map is empty until `go run ./cmd/sync` seeds it.

`go test ./internal/db/...` and `./cmd/server/...` need CGO (same `mattn/go-sqlite3` requirement as the app itself) — on this Windows dev machine they build fine from PowerShell but the cgo toolchain crashes when invoked from the Bash tool's Git Bash shell; run Go tests from PowerShell here. `go vet` has the same PowerShell-only quirk, unrelated to code changes.

### Tests

- `internal/models`, `internal/osm`, `internal/db`, `cmd/server` all have Go tests (`go test ./...`). `internal/osm`'s tests mock Overpass with `httptest`, no network needed. `internal/db`/`cmd/server` tests run against a real temp-file SQLite DB per test.
- `cmd/smoketest` is a manual post-deploy check — it hits a live URL's `/healthz` and `/api/restaurants` and exits non-zero if either fails. It is **not** run in CI (CI shouldn't hit the production Render deployment on every push).
- `e2e/` is a Playwright suite that drives a real headless Chromium against the actual server + Leaflet frontend, seeded via `cmd/e2eseed` (a fixture-only seeding binary, never run against a real DB). Run it locally with `cd e2e && npm install && npx playwright install chromium && npm test`.
- `.github/workflows/test.yml` runs `go build`/`go test` and the Playwright suite on every push/PR to `main`.

## Architecture

Two independent binaries share the `internal/` packages:

- **`cmd/server`** — `net/http` server (no framework) exposing the JSON API and serving the frontend. The frontend is embedded into the binary via `web/embed.go` (`//go:embed index.html static`), so deployment is a single self-contained binary with no separate static-asset step.
- **`cmd/sync`** — one-shot CLI that fetches Dublin restaurants from Overpass (`internal/osm`) and upserts them (`internal/db`). Meant to be run manually and periodically (e.g. GitHub Actions cron) to pick up newly added OSM restaurants.

Data flow: `internal/osm.FetchDublinRestaurants` queries Overpass for `IncludedAmenities` (`restaurant`, `pub`, `bar` — OSM has no `amenity=gastropub`, so pubs/bars are included to catch gastropubs and food-serving bars) in `DublinBBox` → returns unsaved `models.Restaurant` values → `internal/db.Upsert` inserts new rows (defaulting `status` to `red`) or updates `name`/`lat`/`lon`/`cuisine`/`address` on existing rows keyed by `osm_id` — **it never touches `status`**, so a restaurant's diary state always survives re-syncs. This upsert-without-clobbering-status behavior is the central invariant of the whole system; preserve it in any change that touches `db.Upsert` or the schema.

`DublinBBox` is deliberately scoped to inner Dublin postal districts (1/2/3/4/6/6W/8/14), not the full city+county — the wider box reliably 504'd against the public Overpass instance. `FetchDublinRestaurants` also fails over across `overpassEndpoints` (overpass-api.de, kumi.systems, openstreetmap.fr mirrors) since the public servers intermittently reject requests when busy, logging (`log.Printf`) each endpoint that failed before moving to the next. `fetchFrom` also logs (doesn't silently drop) every OSM element skipped for having no `name` tag or `0,0` coordinates, plus a per-endpoint summary count when anything is skipped — run `go run ./cmd/sync` and read stdout to see what got excluded and why.

`internal/db.Open()` picks the database purely from environment: no `DATABASE_URL` → local SQLite file (`mattn/go-sqlite3`, requires CGO); `DATABASE_URL=libsql://...` + `TURSO_AUTH_TOKEN` → hosted Turso over the same `libsql` driver. Both are driven through `database/sql` using the `libsql` driver name, since Turso is a SQLite-compatible fork — `schema.sql` and every query in `internal/db/db.go` is plain SQLite SQL with no branching between the two backends. Both env vars are `strings.TrimSpace`-ed before use — a Render deploy once failed with "invalid control character in URL" because a copy-pasted auth token carried a trailing newline. `Open()` also runs a one-off `addColumnIfMissing` migration for the `address` column (added after `restaurants` already existed in production, where `CREATE TABLE IF NOT EXISTS` is a no-op) — the same pattern should be reused for any future column additions rather than assuming `schema.sql` alone reaches an already-deployed database.

The frontend (`web/static/app.js`) is a single vanilla-JS file with no build step: it fetches `/api/restaurants`, renders one Leaflet marker per restaurant colored by status, binds a hover tooltip (name + address, shown/hidden automatically by Leaflet's default non-permanent tooltip behavior) and a click popup, and on click calls `POST /api/restaurants/{id}/cycle`, which advances status server-side (`models.NextStatus`) and returns the new value to update the marker color in place.

### API

- `GET /api/restaurants` — all restaurants as JSON
- `POST /api/restaurants/{id}/cycle` — advances that restaurant's status, returns `{"status": "..."}`
- `GET /healthz` — liveness check (excluded from request logging)

### Deployment

Docker build (`Dockerfile`) requires `CGO_ENABLED=1` for the `mattn/go-sqlite3` driver even though production traffic uses Turso over `libsql://`, not local files — CGO is a build-time requirement of the driver import, not a runtime dependency for the Turso path. Deploys to Render (`render.yaml`) as a Docker web service, live at https://dublin-food-diary.onrender.com; `DATABASE_URL`/`TURSO_AUTH_TOKEN` are set via the Render dashboard (`sync: false` in `render.yaml` prompts for them during Blueprint setup), not committed. `.github/workflows/test.yml` runs the Go and Playwright test suites on push/PR, but that's test-only — Render's own auto-deploy-on-push (not GitHub Actions) is what actually ships to production, and it doesn't wait on the workflow. Restaurant data sync (`cmd/sync`) is run manually, not on a schedule.
