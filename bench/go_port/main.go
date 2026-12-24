// goport is a benchmark-only HTTP service that mirrors the Python
// mtgcompare /search endpoint: fan-out to 3 shop scrapers in parallel
// and return the concatenated records. The actual parsing and orchestration
// live in the scrappers subpackage; this file is just the wiring.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"

	"mtgcompare-goport/scrappers"
)

const defaultCard = "Force of Will"

func main() {
	mock := envOr("MOCK_URL", "http://127.0.0.1:9001")
	fx := envFloat("FX_JPY_PER_USD", 150.0)
	addr := envOr("LISTEN_ADDR", "127.0.0.1:8002")

	shops := scrappers.Shops(mock)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		card := r.URL.Query().Get("card")
		if card == "" {
			card = defaultCard
		}
		records := scrappers.Collect(shops, card, fx)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(records)
	})

	fmt.Printf("Go /search listening on http://%s\n", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(v, 64)
	if err != nil {
		log.Printf("invalid %s=%q, using default %v", key, v, fallback)
		return fallback
	}
	return parsed
}
