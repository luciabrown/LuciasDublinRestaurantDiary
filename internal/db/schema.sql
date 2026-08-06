CREATE TABLE IF NOT EXISTS restaurants (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    osm_id     TEXT UNIQUE NOT NULL,
    osm_type   TEXT NOT NULL,
    name       TEXT NOT NULL,
    lat        REAL NOT NULL,
    lon        REAL NOT NULL,
    cuisine    TEXT,
    address    TEXT,
    status     TEXT NOT NULL DEFAULT 'red' CHECK (status IN ('red', 'yellow', 'green')),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_restaurants_status ON restaurants(status);
