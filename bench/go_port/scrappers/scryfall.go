// Scryfall scraper — Go port of mtgcompare/scrappers/scryfall.py.
//
// Uses Scryfall's /cards/search REST API. Scryfall's prices.usd reflects
// the TCGPlayer market price — the de-facto US "what does this card cost"
// reference. We pull non-foil prices only (matches the Python behavior).
//
// In production the Python scraper paginates via has_more / next_page.
// For the bench harness we expect the mock to return a single page —
// ParseScryfall accepts one JSON page body at a time, matching the
// Python parse_search_response which loops over pages externally.
package scrappers

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

// scryfallPage is the slice of Scryfall's /cards/search payload we read.
// Fields we ignore (image_uris, oracle_text, etc.) are simply dropped by
// json.Unmarshal.
type scryfallPage struct {
	Data    []scryfallCard `json:"data"`
	HasMore bool           `json:"has_more"`
}

type scryfallCard struct {
	Name         string            `json:"name"`
	Set          string            `json:"set"`
	Prices       map[string]string `json:"prices"`
	PurchaseURIs map[string]string `json:"purchase_uris"`
	ScryfallURI  string            `json:"scryfall_uri"`
}

// ParseScryfall turns a single Scryfall /cards/search page into Records.
// fx is JPY-per-USD; Scryfall provides USD natively, so price_jpy is derived.
func ParseScryfall(body io.Reader, cardName string, fx float64) []Record {
	var page scryfallPage
	if err := json.NewDecoder(body).Decode(&page); err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	for _, c := range page.Data {
		if strings.ToLower(c.Name) != target {
			continue
		}
		usdRaw, ok := c.Prices["usd"]
		if !ok || usdRaw == "" {
			continue
		}
		priceUSD, err := strconv.ParseFloat(usdRaw, 64)
		if err != nil {
			continue
		}
		link := c.PurchaseURIs["tcgplayer"]
		if link == "" {
			link = c.ScryfallURI
		}
		out = append(out, Record{
			Shop:      "TCGPlayer (Scryfall)",
			Card:      c.Name,
			Set:       strings.ToUpper(c.Set),
			PriceJPY:  round2(priceUSD * fx),
			PriceUSD:  priceUSD,
			Stock:     nil,
			Condition: "NM",
			Link:      link,
		})
	}
	return out
}
