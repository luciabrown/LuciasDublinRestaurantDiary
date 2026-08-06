package db

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/yourname/dublin-food-diary/internal/models"
)

// openTestDB opens a fresh SQLite file DB in a temp dir, isolated per test.
func openTestDB(t *testing.T) *DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	t.Setenv("DATABASE_URL", "file:"+dbPath)
	t.Setenv("TURSO_AUTH_TOKEN", "")

	database, err := Open()
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestUpsertInsertsNewRestaurantAsRed(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	err := database.Upsert(ctx, models.Restaurant{
		OSMID:   "node/1",
		OSMType: "node",
		Name:    "Test Cafe",
		Lat:     53.35,
		Lon:     -6.26,
		Cuisine: "irish",
		Address: "12 Main Street, Dublin",
	})
	if err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	got, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("List() returned %d restaurants, want 1", len(got))
	}
	r := got[0]
	if r.Name != "Test Cafe" || r.OSMID != "node/1" || r.Cuisine != "irish" || r.Address != "12 Main Street, Dublin" {
		t.Errorf("List()[0] = %+v, unexpected fields", r)
	}
	if r.Status != models.StatusUnvisited {
		t.Errorf("new restaurant status = %q, want %q", r.Status, models.StatusUnvisited)
	}
}

func TestUpsertUpdatesWithoutClobberingStatus(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	original := models.Restaurant{
		OSMID:   "node/1",
		OSMType: "node",
		Name:    "Old Name",
		Lat:     53.35,
		Lon:     -6.26,
		Cuisine: "irish",
		Address: "1 Old Street, Dublin",
	}
	if err := database.Upsert(ctx, original); err != nil {
		t.Fatalf("initial Upsert() error = %v", err)
	}

	before, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	id := before[0].ID

	// Simulate the user having marked this restaurant visited before a re-sync.
	if _, err := database.CycleStatus(ctx, id); err != nil {
		t.Fatalf("CycleStatus() error = %v", err)
	}
	if _, err := database.CycleStatus(ctx, id); err != nil {
		t.Fatalf("CycleStatus() error = %v", err)
	}
	afterCycles, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if afterCycles[0].Status != models.StatusVisited {
		t.Fatalf("status after two cycles = %q, want %q", afterCycles[0].Status, models.StatusVisited)
	}

	// Re-sync from OSM with changed name/location/cuisine, same osm_id.
	updated := models.Restaurant{
		OSMID:   "node/1",
		OSMType: "node",
		Name:    "New Name",
		Lat:     53.36,
		Lon:     -6.27,
		Cuisine: "italian",
		Address: "2 New Street, Dublin",
	}
	if err := database.Upsert(ctx, updated); err != nil {
		t.Fatalf("re-sync Upsert() error = %v", err)
	}

	after, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(after) != 1 {
		t.Fatalf("List() returned %d restaurants, want 1 (upsert should not create a duplicate row)", len(after))
	}
	r := after[0]
	if r.Name != "New Name" || r.Lat != 53.36 || r.Lon != -6.27 || r.Cuisine != "italian" || r.Address != "2 New Street, Dublin" {
		t.Errorf("re-synced fields not updated: %+v", r)
	}
	if r.Status != models.StatusVisited {
		t.Errorf("Upsert clobbered status: got %q, want %q (the central invariant of this system)", r.Status, models.StatusVisited)
	}
}

func TestUpsertEmptyCuisineAndAddressStoredAsNull(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	if err := database.Upsert(ctx, models.Restaurant{
		OSMID: "node/2", OSMType: "node", Name: "No Cuisine Or Address Listed", Lat: 53.3, Lon: -6.2,
	}); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	var cuisine, address *string
	if err := database.QueryRowContext(ctx, `SELECT cuisine, address FROM restaurants WHERE osm_id = ?`, "node/2").Scan(&cuisine, &address); err != nil {
		t.Fatalf("query cuisine/address: %v", err)
	}
	if cuisine != nil {
		t.Errorf("cuisine column = %q, want NULL for empty cuisine", *cuisine)
	}
	if address != nil {
		t.Errorf("address column = %q, want NULL for empty address", *address)
	}

	// List() should coalesce the NULLs back to empty strings for JSON output.
	got, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if got[0].Cuisine != "" {
		t.Errorf("List()[0].Cuisine = %q, want empty string", got[0].Cuisine)
	}
	if got[0].Address != "" {
		t.Errorf("List()[0].Address = %q, want empty string", got[0].Address)
	}
}

// TestAddressColumnMigration simulates a database created before the address
// column existed (schema.sql's CREATE TABLE IF NOT EXISTS is a no-op on an
// existing table), verifying Open() adds the missing column instead of
// failing on the next List/Upsert.
func TestAddressColumnMigration(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	t.Setenv("DATABASE_URL", "file:"+dbPath)
	t.Setenv("TURSO_AUTH_TOKEN", "")

	pre, err := Open()
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if _, err := pre.Exec(`ALTER TABLE restaurants DROP COLUMN address`); err != nil {
		t.Fatalf("simulate pre-migration schema: %v", err)
	}
	if err := pre.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	database, err := Open()
	if err != nil {
		t.Fatalf("Open() on pre-migration db error = %v", err)
	}
	t.Cleanup(func() { database.Close() })

	if err := database.Upsert(ctx, models.Restaurant{
		OSMID: "node/1", OSMType: "node", Name: "Test Cafe", Lat: 53.35, Lon: -6.26, Address: "12 Main Street",
	}); err != nil {
		t.Fatalf("Upsert() after migration error = %v", err)
	}
	got, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() after migration error = %v", err)
	}
	if len(got) != 1 || got[0].Address != "12 Main Street" {
		t.Errorf("List() after migration = %+v, want address to round-trip", got)
	}
}

func TestCycleStatusCyclesThroughAllStates(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	if err := database.Upsert(ctx, models.Restaurant{
		OSMID: "node/1", OSMType: "node", Name: "Test Cafe", Lat: 53.35, Lon: -6.26,
	}); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	rows, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	id := rows[0].ID

	wantSequence := []string{models.StatusWantToGo, models.StatusVisited, models.StatusUnvisited}
	for i, want := range wantSequence {
		got, err := database.CycleStatus(ctx, id)
		if err != nil {
			t.Fatalf("CycleStatus() call %d error = %v", i, err)
		}
		if got != want {
			t.Errorf("CycleStatus() call %d = %q, want %q", i, got, want)
		}
	}
}

func TestCycleStatusUnknownID(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	if _, err := database.CycleStatus(ctx, 999); err == nil {
		t.Error("CycleStatus() on nonexistent id = nil error, want an error")
	}
}

func TestListEmpty(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	got, err := database.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(got) != 0 {
		t.Errorf("List() on empty db = %d rows, want 0", len(got))
	}
}
