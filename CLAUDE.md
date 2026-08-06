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
```

There is no test suite in this repo currently. Local dev needs no setup: with no `DATABASE_URL` set, the server uses `file:local.db` and applies `internal/db/schema.sql` automatically on startup. The map is empty until `go run ./cmd/sync` seeds it.

## Architecture

Two independent binaries share the `internal/` packages:

- **`cmd/server`** — `net/http` server (no framework) exposing the JSON API and serving the frontend. The frontend is embedded into the binary via `web/embed.go` (`//go:embed index.html static`), so deployment is a single self-contained binary with no separate static-asset step.
- **`cmd/sync`** — one-shot CLI that fetches Dublin restaurants from Overpass (`internal/osm`) and upserts them (`internal/db`). Meant to be run manually and periodically (e.g. GitHub Actions cron) to pick up newly added OSM restaurants.

Data flow: `internal/osm.FetchDublinRestaurants` queries Overpass for `amenity=restaurant` in `DublinBBox` → returns unsaved `models.Restaurant` values → `internal/db.Upsert` inserts new rows (defaulting `status` to `red`) or updates `name`/`lat`/`lon`/`cuisine` on existing rows keyed by `osm_id` — **it never touches `status`**, so a restaurant's diary state always survives re-syncs. This upsert-without-clobbering-status behavior is the central invariant of the whole system; preserve it in any change that touches `db.Upsert` or the schema.

`DublinBBox` is deliberately scoped to inner Dublin postal districts (1/2/3/4/6/6W/8/14), not the full city+county — the wider box reliably 504'd against the public Overpass instance. `FetchDublinRestaurants` also fails over across `overpassEndpoints` (overpass-api.de, kumi.systems, openstreetmap.fr mirrors) since the public servers intermittently reject requests when busy.

`internal/db.Open()` picks the database purely from environment: no `DATABASE_URL` → local SQLite file (`mattn/go-sqlite3`, requires CGO); `DATABASE_URL=libsql://...` + `TURSO_AUTH_TOKEN` → hosted Turso over the same `libsql` driver. Both are driven through `database/sql` using the `libsql` driver name, since Turso is a SQLite-compatible fork — `schema.sql` and every query in `internal/db/db.go` is plain SQLite SQL with no branching between the two backends. Both env vars are `strings.TrimSpace`-ed before use — a Render deploy once failed with "invalid control character in URL" because a copy-pasted auth token carried a trailing newline.

The frontend (`web/static/app.js`) is a single vanilla-JS file with no build step: it fetches `/api/restaurants`, renders one Leaflet marker per restaurant colored by status, and on click calls `POST /api/restaurants/{id}/cycle`, which advances status server-side (`models.NextStatus`) and returns the new value to update the marker color in place.

### API

- `GET /api/restaurants` — all restaurants as JSON
- `POST /api/restaurants/{id}/cycle` — advances that restaurant's status, returns `{"status": "..."}`
- `GET /healthz` — liveness check (excluded from request logging)

### Deployment

Docker build (`Dockerfile`) requires `CGO_ENABLED=1` for the `mattn/go-sqlite3` driver even though production traffic uses Turso over `libsql://`, not local files — CGO is a build-time requirement of the driver import, not a runtime dependency for the Turso path. Deploys to Render (`render.yaml`) as a Docker web service, live at https://dublin-food-diary.onrender.com; `DATABASE_URL`/`TURSO_AUTH_TOKEN` are set via the Render dashboard (`sync: false` in `render.yaml` prompts for them during Blueprint setup), not committed. There is no CI/CD beyond Render's own auto-deploy-on-push — no GitHub Actions workflows exist in this repo. Restaurant data sync (`cmd/sync`) is run manually, not on a schedule.
