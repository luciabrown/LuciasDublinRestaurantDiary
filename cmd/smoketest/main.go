// Command smoketest checks that a running deployment is actually serving
// traffic: it hits /healthz and /api/restaurants and confirms both respond
// as expected. Run manually after a deploy:
//
//	go run ./cmd/smoketest
//	go run ./cmd/smoketest -url https://dublin-food-diary.onrender.com
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/yourname/dublin-food-diary/internal/models"
)

func main() {
	url := flag.String("url", "https://dublin-food-diary.onrender.com", "base URL of the deployment to check")
	timeout := flag.Duration("timeout", 60*time.Second, "per-request timeout (Render free tier can take ~a minute to wake from idle)")
	flag.Parse()

	client := &http.Client{Timeout: *timeout}
	ok := true

	if err := checkHealthz(client, *url); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL /healthz: %v\n", err)
		ok = false
	} else {
		fmt.Println("OK   /healthz")
	}

	n, err := checkRestaurants(client, *url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL /api/restaurants: %v\n", err)
		ok = false
	} else {
		fmt.Printf("OK   /api/restaurants (%d restaurants)\n", n)
	}

	if !ok {
		os.Exit(1)
	}
}

func checkHealthz(client *http.Client, baseURL string) error {
	resp, err := client.Get(baseURL + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d, want 200", resp.StatusCode)
	}
	return nil
}

func checkRestaurants(client *http.Client, baseURL string) (int, error) {
	resp, err := client.Get(baseURL + "/api/restaurants")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("status %d, want 200", resp.StatusCode)
	}
	var restaurants []models.Restaurant
	if err := json.NewDecoder(resp.Body).Decode(&restaurants); err != nil {
		return 0, fmt.Errorf("decode response: %w", err)
	}
	return len(restaurants), nil
}
