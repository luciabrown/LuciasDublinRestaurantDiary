// Package db wraps the database connection. It talks plain SQLite either way:
// - Local dev: DATABASE_URL="file:local.db"
// - Production: DATABASE_URL="libsql://<your-db>.turso.io" + TURSO_AUTH_TOKEN
// Turso (libSQL) is a SQLite-compatible fork, so schema.sql and every query
// below is ordinary SQLite SQL with no special syntax.
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"strings"

	_ "github.com/mattn/go-sqlite3"                      // enables file:... local SQLite DSNs
	_ "github.com/tursodatabase/libsql-client-go/libsql" // enables libsql://... (Turso) DSNs

	"github.com/yourname/dublin-food-diary/internal/models"
)

//go:embed schema.sql
var schema string

type DB struct {
	*sql.DB
}

// Open builds the connection string from env vars and applies the schema.
func Open() (*DB, error) {
	url := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if url == "" {
		url = "file:local.db"
	}
	if token := strings.TrimSpace(os.Getenv("TURSO_AUTH_TOKEN")); token != "" {
		url = fmt.Sprintf("%s?authToken=%s", url, token)
	}

	sqlDB, err := sql.Open("libsql", url)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	if _, err := sqlDB.Exec(schema); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	// schema.sql's CREATE TABLE IF NOT EXISTS is a no-op against a database
	// that already has the restaurants table from before the address column
	// existed, so add it here if missing (harmless on a fresh install, where
	// CREATE TABLE already included it).
	if err := addColumnIfMissing(sqlDB, "restaurants", "address", "TEXT"); err != nil {
		return nil, fmt.Errorf("migrate address column: %w", err)
	}
	return &DB{sqlDB}, nil
}

func addColumnIfMissing(sqlDB *sql.DB, table, column, sqlType string) error {
	rows, err := sqlDB.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = sqlDB.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, sqlType))
	return err
}

// List returns every restaurant, for the map.
func (d *DB) List(ctx context.Context) ([]models.Restaurant, error) {
	rows, err := d.QueryContext(ctx, `
		SELECT id, osm_id, osm_type, name, lat, lon, COALESCE(cuisine, ''), COALESCE(address, ''), status
		FROM restaurants
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Restaurant
	for rows.Next() {
		var r models.Restaurant
		if err := rows.Scan(&r.ID, &r.OSMID, &r.OSMType, &r.Name, &r.Lat, &r.Lon, &r.Cuisine, &r.Address, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CycleStatus advances a restaurant's status (red -> yellow -> green -> red)
// and returns the new value.
func (d *DB) CycleStatus(ctx context.Context, id int64) (string, error) {
	var current string
	if err := d.QueryRowContext(ctx, `SELECT status FROM restaurants WHERE id = ?`, id).Scan(&current); err != nil {
		return "", err
	}
	next := models.NextStatus(current)
	_, err := d.ExecContext(ctx, `
		UPDATE restaurants SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		next, id)
	if err != nil {
		return "", err
	}
	return next, nil
}

// Upsert inserts a restaurant from OSM data, or updates its name/location/cuisine
// if it already exists — WITHOUT touching its diary status.
func (d *DB) Upsert(ctx context.Context, r models.Restaurant) error {
	_, err := d.ExecContext(ctx, `
		INSERT INTO restaurants (osm_id, osm_type, name, lat, lon, cuisine, address)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(osm_id) DO UPDATE SET
			name = excluded.name,
			lat = excluded.lat,
			lon = excluded.lon,
			cuisine = excluded.cuisine,
			address = excluded.address,
			updated_at = CURRENT_TIMESTAMP`,
		r.OSMID, r.OSMType, r.Name, r.Lat, r.Lon, nullIfEmpty(r.Cuisine), nullIfEmpty(r.Address))
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
