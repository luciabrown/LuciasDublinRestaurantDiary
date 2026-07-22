# Dublin Food Diary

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

This queries Overpass for every named `amenity=restaurant` in the Dublin
bounding box (roughly covering the city and county) and inserts them, all
defaulting to red. Re-running it later only adds new restaurants and updates
name/location/cuisine — it never resets a status you've already set.


## Project layout

```
cmd/server/    the web server (embeds web/ into the binary)
cmd/sync/      one-shot CLI: OpenStreetMap -> database
internal/db/   schema + queries
internal/osm/  Overpass API client
web/           Leaflet frontend (HTML/CSS/JS)
```
"# LuciasDublinRestaurantDiary" 
