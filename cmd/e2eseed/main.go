// Command e2eseed seeds a fresh database with a small set of fixed
// restaurants. It exists only for the Playwright e2e suite (see e2e/) to get
// deterministic markers to render against — it is not part of the deployed
// application and is never run against a real database.
package main

import (
	"context"
	"log"

	"github.com/yourname/dublin-food-diary/internal/db"
	"github.com/yourname/dublin-food-diary/internal/models"
)

var fixtures = []models.Restaurant{
	{OSMID: "node/1000001", OSMType: "node", Name: "Fixture Bistro", Lat: 53.3498, Lon: -6.2603, Cuisine: "irish", Address: "1 Fixture Street, Dublin"},
	{OSMID: "node/1000002", OSMType: "node", Name: "Fixture Cafe", Lat: 53.3611, Lon: -6.3020, Cuisine: "italian", Address: "2 Fixture Street, Dublin"},
	{OSMID: "node/1000003", OSMType: "node", Name: "Fixture Diner", Lat: 53.3312, Lon: -6.2210, Cuisine: "american"},
}

func main() {
	database, err := db.Open()
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer database.Close()

	ctx := context.Background()
	for _, r := range fixtures {
		if err := database.Upsert(ctx, r); err != nil {
			log.Fatalf("seed upsert %s: %v", r.Name, err)
		}
	}
	log.Printf("seeded %d fixture restaurants", len(fixtures))
}
