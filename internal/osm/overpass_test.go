package osm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// withEndpoints temporarily overrides overpassEndpoints for the duration of a test.
func withEndpoints(t *testing.T, endpoints []string) {
	t.Helper()
	original := overpassEndpoints
	overpassEndpoints = endpoints
	t.Cleanup(func() { overpassEndpoints = original })
}

func TestFetchFromParsesNodesAndWays(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"elements": [
				{"type": "node", "id": 1, "lat": 53.35, "lon": -6.26, "tags": {"name": "Node Cafe", "cuisine": "irish"}},
				{"type": "way", "id": 2, "center": {"lat": 53.34, "lon": -6.27}, "tags": {"name": "Way Bistro"}},
				{"type": "node", "id": 3, "lat": 53.30, "lon": -6.20, "tags": {}},
				{"type": "node", "id": 4, "lat": 0, "lon": 0, "tags": {"name": "Null Island Diner"}}
			]
		}`))
	}))
	defer srv.Close()

	got, err := fetchFrom(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("fetchFrom() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("fetchFrom() returned %d restaurants, want 2 (unnamed and 0,0 points should be skipped): %+v", len(got), got)
	}

	node := got[0]
	if node.OSMID != "node/1" || node.OSMType != "node" || node.Name != "Node Cafe" || node.Cuisine != "irish" {
		t.Errorf("node element parsed as %+v", node)
	}
	if node.Lat != 53.35 || node.Lon != -6.26 {
		t.Errorf("node element lat/lon = %v,%v, want 53.35,-6.26", node.Lat, node.Lon)
	}

	way := got[1]
	if way.OSMID != "way/2" || way.OSMType != "way" || way.Name != "Way Bistro" {
		t.Errorf("way element parsed as %+v", way)
	}
	if way.Lat != 53.34 || way.Lon != -6.27 {
		t.Errorf("way element should use center lat/lon, got %v,%v", way.Lat, way.Lon)
	}
}

func TestFetchFromNonOKStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "server busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	_, err := fetchFrom(context.Background(), srv.URL)
	if err == nil {
		t.Error("fetchFrom() error = nil, want error on non-200 status")
	}
}

func TestFetchFromMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer srv.Close()

	_, err := fetchFrom(context.Background(), srv.URL)
	if err == nil {
		t.Error("fetchFrom() error = nil, want error on malformed JSON")
	}
}

func TestFetchDublinRestaurantsFailsOverToNextEndpoint(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
	}))
	defer down.Close()

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"elements": [{"type": "node", "id": 1, "lat": 53.35, "lon": -6.26, "tags": {"name": "Backup Cafe"}}]}`))
	}))
	defer up.Close()

	withEndpoints(t, []string{down.URL, up.URL})

	got, err := FetchDublinRestaurants(context.Background())
	if err != nil {
		t.Fatalf("FetchDublinRestaurants() error = %v", err)
	}
	if len(got) != 1 || got[0].Name != "Backup Cafe" {
		t.Errorf("FetchDublinRestaurants() = %+v, want the mirror's data after the first endpoint fails", got)
	}
}

func TestFetchDublinRestaurantsAllEndpointsFail(t *testing.T) {
	down1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
	}))
	defer down1.Close()
	down2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}))
	defer down2.Close()

	withEndpoints(t, []string{down1.URL, down2.URL})

	_, err := FetchDublinRestaurants(context.Background())
	if err == nil {
		t.Error("FetchDublinRestaurants() error = nil, want error when every endpoint fails")
	}
}
