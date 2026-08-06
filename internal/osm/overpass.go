// Package osm fetches restaurant points from OpenStreetMap via the Overpass API.
package osm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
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

// IncludedAmenities are the OSM amenity=* values queried for. OSM has no
// amenity=gastropub — pubs that serve food are tagged amenity=pub (sometimes
// with food=yes or a cuisine tag), which is why "pub" and "bar" are included
// here alongside "restaurant": leaving them out silently drops any gastropub
// or food-serving bar/pub from the results.
var IncludedAmenities = []string{"restaurant", "pub", "bar"}

var query = buildQuery(IncludedAmenities)

func buildQuery(amenities []string) string {
	var clauses strings.Builder
	for _, amenity := range amenities {
		fmt.Fprintf(&clauses, "  node[\"amenity\"=\"%s\"](%s);\n", amenity, DublinBBox)
		fmt.Fprintf(&clauses, "  way[\"amenity\"=\"%s\"](%s);\n", amenity, DublinBBox)
	}
	return fmt.Sprintf("[out:json][timeout:90];\n(\n%s);\nout center tags;\n", clauses.String())
}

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
		log.Printf("osm: %s failed, trying next endpoint: %v", endpoint, err)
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
	var skipped int
	for _, el := range parsed.Elements {
		osmID := el.Type + "/" + strconv.FormatInt(el.ID, 10)
		name := el.Tags["name"]
		if name == "" {
			log.Printf("osm: skipping %s (amenity=%s) — no name tag", osmID, el.Tags["amenity"])
			skipped++
			continue
		}
		lat, lon := el.Lat, el.Lon
		if el.Center != nil {
			lat, lon = el.Center.Lat, el.Center.Lon
		}
		if lat == 0 && lon == 0 {
			log.Printf("osm: skipping %s %q (amenity=%s) — no coordinates", osmID, name, el.Tags["amenity"])
			skipped++
			continue
		}
		out = append(out, models.Restaurant{
			OSMID:   osmID,
			OSMType: el.Type,
			Name:    name,
			Lat:     lat,
			Lon:     lon,
			Cuisine: el.Tags["cuisine"],
			Address: formatAddress(el.Tags),
		})
	}
	if skipped > 0 {
		log.Printf("osm: %s returned %d elements, skipped %d, %d usable", endpoint, len(parsed.Elements), skipped, len(out))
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
