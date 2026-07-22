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

const overpassURL = "https://overpass-api.de/api/interpreter"

// DublinBBox roughly covers Dublin city and county.
// south, west, north, east
const DublinBBox = "53.30,-6.35,53.40,-6.10"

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
// left blank; callers should Upsert, which defaults new rows to "red").
func FetchDublinRestaurants(ctx context.Context) ([]models.Restaurant, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, overpassURL,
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
		})
	}
	return out, nil
}
