package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/yourname/dublin-food-diary/internal/db"
	"github.com/yourname/dublin-food-diary/web"
)

// newHandler builds the full HTTP handler (API + embedded frontend) for the
// given database. Split out from main so it can be exercised directly in
// tests via httptest, without binding a real port.
func newHandler(database *db.DB) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/restaurants", func(w http.ResponseWriter, r *http.Request) {
		restaurants, err := database.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load restaurants", http.StatusInternalServerError)
			log.Printf("list error: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(restaurants)
	})

	mux.HandleFunc("POST /api/restaurants/{id}/cycle", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		status, err := database.CycleStatus(r.Context(), id)
		if err != nil {
			http.Error(w, "failed to update status", http.StatusInternalServerError)
			log.Printf("cycle error: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": status})
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	mux.Handle("GET /", http.FileServer(http.FS(web.FS)))

	return logRequests(mux)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if !strings.HasPrefix(r.URL.Path, "/healthz") {
			log.Printf("%s %s", r.Method, r.URL.Path)
		}
	})
}
