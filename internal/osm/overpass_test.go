package osm

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// withEndpoints temporarily overrides overpassEndpoints for the duration of a test.
func withEndpoints(t *testing.T, endpoints []string) {
	t.Helper()
	original := overpassEndpoints
	overpassEndpoints = endpoints
	t.Cleanup(func() { overpassEndpoints = original })
}

// captureLog redirects the standard logger to a buffer for the duration of a
// test, so log output (skip reasons, endpoint fallovers) can be asserted on.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	origOutput, origFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(origOutput)
		log.SetFlags(origFlags)
	})
	return &buf
}

func TestFetchFromParsesNodesAndWays(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"elements": [
				{"type": "node", "id": 1, "lat": 53.35, "lon": -6.26, "tags": {"name": "Node Cafe", "cuisine": "irish", "addr:housenumber": "12", "addr:street": "Main Street", "addr:city": "Dublin"}},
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
	if node.Address != "12 Main Street, Dublin" {
		t.Errorf("node element Address = %q, want %q", node.Address, "12 Main Street, Dublin")
	}

	way := got[1]
	if way.OSMID != "way/2" || way.OSMType != "way" || way.Name != "Way Bistro" {
		t.Errorf("way element parsed as %+v", way)
	}
	if way.Lat != 53.34 || way.Lon != -6.27 {
		t.Errorf("way element should use center lat/lon, got %v,%v", way.Lat, way.Lon)
	}
	if way.Address != "" {
		t.Errorf("way element Address = %q, want empty (no addr:* tags)", way.Address)
	}
}

func TestFetchFromLogsSkippedElements(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"elements": [
				{"type": "node", "id": 1, "lat": 53.35, "lon": -6.26, "tags": {"name": "Kept Cafe"}},
				{"type": "node", "id": 3, "lat": 53.30, "lon": -6.20, "tags": {"amenity": "bar"}},
				{"type": "node", "id": 4, "lat": 0, "lon": 0, "tags": {"name": "Null Island Diner", "amenity": "pub"}}
			]
		}`))
	}))
	defer srv.Close()

	buf := captureLog(t)
	got, err := fetchFrom(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("fetchFrom() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("fetchFrom() returned %d restaurants, want 1", len(got))
	}

	logOutput := buf.String()
	if !strings.Contains(logOutput, "node/3") || !strings.Contains(logOutput, "no name tag") {
		t.Errorf("log output missing skip reason for unnamed element node/3, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "node/4") || !strings.Contains(logOutput, "Null Island Diner") || !strings.Contains(logOutput, "no coordinates") {
		t.Errorf("log output missing skip reason for zero-coordinate element node/4, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "skipped 2") {
		t.Errorf("log output missing skip summary count, got: %s", logOutput)
	}
}

func TestBuildQueryIncludesRestaurantPubAndBar(t *testing.T) {
	for _, amenity := range []string{"restaurant", "pub", "bar"} {
		want := `"amenity"="` + amenity + `"`
		if !strings.Contains(query, want) {
			t.Errorf("query missing amenity filter %q; query sent to Overpass won't return %s venues\nquery:\n%s", want, amenity, query)
		}
	}
}

func TestFormatAddress(t *testing.T) {
	cases := []struct {
		name string
		tags map[string]string
		want string
	}{
		{"full address", map[string]string{"addr:housenumber": "12", "addr:street": "Main Street", "addr:city": "Dublin"}, "12 Main Street, Dublin"},
		{"street without housenumber", map[string]string{"addr:street": "Main Street", "addr:city": "Dublin"}, "Main Street, Dublin"},
		{"housenumber without street ignored", map[string]string{"addr:housenumber": "12", "addr:city": "Dublin"}, "Dublin"},
		{"city only", map[string]string{"addr:city": "Dublin"}, "Dublin"},
		{"street only, no city", map[string]string{"addr:housenumber": "12", "addr:street": "Main Street"}, "12 Main Street"},
		{"no address tags", map[string]string{"cuisine": "irish"}, ""},
		{"empty tags", map[string]string{}, ""},
	}
	for _, c := range cases {
		if got := formatAddress(c.tags); got != c.want {
			t.Errorf("%s: formatAddress(%v) = %q, want %q", c.name, c.tags, got, c.want)
		}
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

	buf := captureLog(t)
	got, err := FetchDublinRestaurants(context.Background())
	if err != nil {
		t.Fatalf("FetchDublinRestaurants() error = %v", err)
	}
	if len(got) != 1 || got[0].Name != "Backup Cafe" {
		t.Errorf("FetchDublinRestaurants() = %+v, want the mirror's data after the first endpoint fails", got)
	}

	if !strings.Contains(buf.String(), down.URL) {
		t.Errorf("log output should record the failed endpoint %s, got: %s", down.URL, buf.String())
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
