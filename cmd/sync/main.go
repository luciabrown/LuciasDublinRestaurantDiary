// Command sync fetches restaurants in Dublin from OpenStreetMap (via Overpass)
// and upserts them into the database, preserving any diary status you've
// already set. Run it once to seed the map, and periodically (e.g. via a
// GitHub Actions cron job) to pick up new restaurants.
package main

import (
	"context"
	"log"
	"time"

	"github.com/yourname/dublin-food-diary/internal/db"
	"github.com/yourname/dublin-food-diary/internal/osm"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	database, err := db.Open()
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer database.Close()

	log.Println("fetching restaurants from OpenStreetMap (Overpass)...")
	restaurants, err := osm.FetchDublinRestaurants(ctx)
	if err != nil {
		log.Fatalf("fetch from overpass: %v", err)
	}
	log.Printf("fetched %d restaurants, upserting...", len(restaurants))

	var upserted int
	for _, r := range restaurants {
		if err := database.Upsert(ctx, r); err != nil {
			log.Printf("warning: failed to upsert %s (%s): %v", r.Name, r.OSMID, err)
			continue
		}
		upserted++
	}
	log.Printf("done: %d/%d restaurants upserted (existing diary status untouched)", upserted, len(restaurants))
}
