# Dublin Food Diary

Live at **https://dublin-food-diary.onrender.com**.

A personal, interactive map of Dublin restaurants. Every restaurant is pulled
automatically from OpenStreetMap — you never add one by hand. Click a marker
to cycle its status:

**red** (haven't been) → **yellow** (want to visit) → **green** (been there) → back to red

## Stack

- **Go** backend (`net/http`, no framework) — serves the API and the embedded frontend as a single binary
- **SQLite**, via [Turso](https://turso.tech) (a hosted, fully SQLite-compatible database — same SQL, same engine lineage as plain SQLite) so your data survives restarts on a free host. Point `DATABASE_URL` at a local `file:local.db` instead if you'd rather self-host a literal SQLite file somewhere with persistent disk.
- **Leaflet** + OpenStreetMap tiles for the map
- **Overpass API** to fetch restaurant data from OpenStreetMap
- Deploys to **Render**'s free web service tier; code lives on **GitHub**

## Local development

```bash
go run ./cmd/server
```

This uses `file:local.db` by default (no setup needed) and the schema is
applied automatically on startup. Open http://localhost:8080 — the map will
be empty until you seed it:

```bash
go run ./cmd/sync
```

This queries Overpass for every named `amenity=restaurant`, `pub`, or `bar` in
inner Dublin (postal districts 1/2/3/4/6/6W/8/14) — pubs and bars are included
because OSM has no `amenity=gastropub`; gastropubs and food-serving bars are
tagged as plain pubs/bars, so restaurant-only would silently miss them — and
inserts them, all defaulting to red. Re-running it later only adds new
restaurants and updates name/location/cuisine/address — it never resets a
status you've already set. The public Overpass API occasionally 504s under
load; sync automatically retries against a couple of mirror instances before
giving up. There's no automated re-sync — just re-run this command locally
whenever you want to pick up newly added restaurants.

`cmd/sync`'s output (stdout) logs anything that didn't make it onto the map:
which Overpass mirror failed and why (before falling back to the next one),
every OSM point skipped for having no name or no coordinates, and any
restaurant that failed to upsert into the database. If you're missing a place
you've been to, re-run `go run ./cmd/sync` and check that output — if it's
still not there, it's probably tagged with an `amenity` value outside
`restaurant`/`pub`/`bar` (see `internal/osm.IncludedAmenities`) or isn't
tagged as a point/way with a `name` in OSM at all.

## Deploying

1. Create a database at [app.turso.tech](https://app.turso.tech) (sign in,
   **Create Database**). From its page, copy the connection URL (**Connect**
   section) and generate an auth token (**Tokens** section).
2. Push this repo to GitHub.
3. On [Render](https://render.com), **New +** → **Blueprint**, pick the repo.
   Render detects `render.yaml` and, because `DATABASE_URL`/`TURSO_AUTH_TOKEN`
   are marked `sync: false` there, prompts you to paste in the two values
   from step 1 during setup. Deploy.
4. Seed the database by running `go run ./cmd/sync` locally once, with
   `DATABASE_URL`/`TURSO_AUTH_TOKEN` exported to match step 1.

Render's free tier spins down after 15 minutes idle, so the first request
after a break can take up to a minute to wake back up.

## Testing

```bash
go test ./...                        # backend unit/integration tests
go run ./cmd/smoketest                # checks the live deployment is up
cd e2e && npm install && npx playwright install chromium && npm test  # Leaflet UI, once
```

A GitHub Actions workflow (`.github/workflows/test.yml`) runs the Go tests and
the Playwright suite on every push/PR. It's test-only, separate from
deployment — Render auto-deploys on push regardless of whether the workflow
passes.

## API

- `GET /api/restaurants` — all restaurants as JSON
- `POST /api/restaurants/{id}/cycle` — advances that restaurant's status, returns `{"status": "..."}`
- `GET /healthz` — liveness check

## Project layout

```
cmd/server/    the web server (embeds web/ into the binary)
cmd/sync/      one-shot CLI: OpenStreetMap -> database
cmd/smoketest/ manual post-deploy check against a live URL
cmd/e2eseed/   seeds fixture data for the Playwright suite (e2e/ only)
internal/db/   schema + queries
internal/osm/  Overpass API client
web/           Leaflet frontend (HTML/CSS/JS)
e2e/           Playwright browser tests for the Leaflet frontend
```
