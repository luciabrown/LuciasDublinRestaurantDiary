package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/yourname/dublin-food-diary/internal/db"
	"github.com/yourname/dublin-food-diary/internal/models"
)

func openTestDB(t *testing.T) *db.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	t.Setenv("DATABASE_URL", "file:"+dbPath)
	t.Setenv("TURSO_AUTH_TOKEN", "")

	database, err := db.Open()
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestHealthz(t *testing.T) {
	srv := httptest.NewServer(newHandler(openTestDB(t)))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestListRestaurantsEmpty(t *testing.T) {
	srv := httptest.NewServer(newHandler(openTestDB(t)))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/restaurants")
	if err != nil {
		t.Fatalf("GET /api/restaurants: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var got []models.Restaurant
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d restaurants, want 0", len(got))
	}
}

func TestListAndCycleRestaurant(t *testing.T) {
	database := openTestDB(t)
	if err := database.Upsert(t.Context(), models.Restaurant{
		OSMID: "node/1", OSMType: "node", Name: "Test Cafe", Lat: 53.35, Lon: -6.26, Address: "12 Main Street, Dublin",
	}); err != nil {
		t.Fatalf("seed Upsert() error = %v", err)
	}

	srv := httptest.NewServer(newHandler(database))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/restaurants")
	if err != nil {
		t.Fatalf("GET /api/restaurants: %v", err)
	}
	var restaurants []models.Restaurant
	if err := json.NewDecoder(resp.Body).Decode(&restaurants); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	resp.Body.Close()
	if len(restaurants) != 1 {
		t.Fatalf("got %d restaurants, want 1", len(restaurants))
	}
	if restaurants[0].Status != models.StatusUnvisited {
		t.Fatalf("initial status = %q, want %q", restaurants[0].Status, models.StatusUnvisited)
	}
	if restaurants[0].Address != "12 Main Street, Dublin" {
		t.Errorf("Address = %q, want %q", restaurants[0].Address, "12 Main Street, Dublin")
	}

	cycleResp, err := http.Post(srv.URL+"/api/restaurants/"+strconv.FormatInt(restaurants[0].ID, 10)+"/cycle", "", nil)
	if err != nil {
		t.Fatalf("POST cycle: %v", err)
	}
	defer cycleResp.Body.Close()
	if cycleResp.StatusCode != http.StatusOK {
		t.Fatalf("cycle status = %d, want 200", cycleResp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(cycleResp.Body).Decode(&body); err != nil {
		t.Fatalf("decode cycle response: %v", err)
	}
	if body["status"] != models.StatusWantToGo {
		t.Errorf("cycled status = %q, want %q", body["status"], models.StatusWantToGo)
	}
}

func TestCycleInvalidID(t *testing.T) {
	srv := httptest.NewServer(newHandler(openTestDB(t)))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/restaurants/not-a-number/cycle", "", nil)
	if err != nil {
		t.Fatalf("POST cycle: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
}

func TestCycleUnknownID(t *testing.T) {
	srv := httptest.NewServer(newHandler(openTestDB(t)))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/restaurants/999/cycle", "", nil)
	if err != nil {
		t.Fatalf("POST cycle: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", resp.StatusCode)
	}
}
