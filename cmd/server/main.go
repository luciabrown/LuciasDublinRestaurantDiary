// Command server serves the Dublin Food Diary: a Leaflet map backed by an
// API over your restaurants database.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/yourname/dublin-food-diary/internal/db"
)

func main() {
	database, err := db.Open()
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer database.Close()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, newHandler(database)))
}
