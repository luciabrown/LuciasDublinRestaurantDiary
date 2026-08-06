// Package osm fetches restaurant points from OpenStreetMap via the Overpass API.
package osm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yourname/dublin-food-diary/internal/models"
)

// overpassEndpoints are tried in order; overpass-api.de is the canonical
// public instance but is shared/free and frequently returns 502/503/504
// under load, so we fall back to other public mirrors on failure.
var overpassEndpoints = []string{
	"https://overpass-api.de/api/interpreter",
	"https://overpass.kumi.systems/api/interpreter",
	"https://overpass.openstreetmap.fr/api/interpreter",
}

// DublinBBox covers inner Dublin postal districts 1, 2, 3, 4, 6, 6W, 8, and
// 14 rather than the full city and county — a deliberately small area since
// that's all this diary needs. south, west, north, east.
const DublinBBox = "53.29,-6.31,53.38,-6.15"

var query = fmt.Sprintf(`
[out:json][timeout:90];
(
  node["amenity"="restaurant"](%s);
  way["amenity"="restaurant"](%s);
);
out center tags;
`, DublinBBox, DublinBBox)

type overpassResponse struct {
	Elements []struct {
		Type   string                      `json:"type"`
		ID     int64                       `json:"id"`
		Lat    float64                     `json:"lat"`
		Lon    float64                     `json:"lon"`
		Center *struct{ Lat, Lon float64 } `json:"center"`
		Tags   map[string]string           `json:"tags"`
	} `json:"elements"`
}

// FetchDublinRestaurants queries Overpass for every restaurant in the Dublin
// bounding box and returns them as unsaved models.Restaurant values (status
// left blank; callers should Upsert, which defaults new rows to "red"). It
// tries each entry in overpassEndpoints in turn, moving to the next on any
// error, since the public Overpass servers occasionally time out or reject
// requests when busy.
func FetchDublinRestaurants(ctx context.Context) ([]models.Restaurant, error) {
	var lastErr error
	for _, endpoint := range overpassEndpoints {
		restaurants, err := fetchFrom(ctx, endpoint)
		if err == nil {
			return restaurants, nil
		}
		lastErr = fmt.Errorf("%s: %w", endpoint, err)
	}
	return nil, fmt.Errorf("all overpass endpoints failed, last error: %w", lastErr)
}

func fetchFrom(ctx context.Context, endpoint string) ([]models.Restaurant, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		strings.NewReader("data="+query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "dublin-food-diary/1.0 (local development)")

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("overpass request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("overpass returned %d: %s", resp.StatusCode, string(body))
	}

	var parsed overpassResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode overpass response: %w", err)
	}

	var out []models.Restaurant
	for _, el := range parsed.Elements {
		name := el.Tags["name"]
		if name == "" {
			continue // skip unnamed points, not useful on the map
		}
		lat, lon := el.Lat, el.Lon
		if el.Center != nil {
			lat, lon = el.Center.Lat, el.Center.Lon
		}
		if lat == 0 && lon == 0 {
			continue
		}
		out = append(out, models.Restaurant{
			OSMID:   el.Type + "/" + strconv.FormatInt(el.ID, 10),
			OSMType: el.Type,
			Name:    name,
			Lat:     lat,
			Lon:     lon,
			Cuisine: el.Tags["cuisine"],
			Address: formatAddress(el.Tags),
		})
	}
	return out, nil
}

// formatAddress builds a human-readable address from OSM's addr:* tags, e.g.
// "12 Main Street, Dublin". Any piece that's missing is simply omitted, since
// OSM address tagging is inconsistently complete.
func formatAddress(tags map[string]string) string {
	var line string
	switch {
	case tags["addr:housenumber"] != "" && tags["addr:street"] != "":
		line = tags["addr:housenumber"] + " " + tags["addr:street"]
	case tags["addr:street"] != "":
		line = tags["addr:street"]
	}

	var parts []string
	if line != "" {
		parts = append(parts, line)
	}
	if tags["addr:city"] != "" {
		parts = append(parts, tags["addr:city"])
	}
	return strings.Join(parts, ", ")
}
