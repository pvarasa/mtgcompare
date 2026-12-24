// Package scrappers contains the Go port of mtgcompare's shop scrapers
// used for the Python-vs-Go performance benchmark.
//
// Each shop file (singlestar.go, tokyomtg.go, blackfrog.go) is a direct
// port of mtgcompare/scrappers/<shop>.py: an exported pure parse function
// that takes the response body and returns []Record, plus the shop's
// URL path and query-param name. This file holds the shared types,
// the registry of shops, and the parallel fan-out (the Go equivalent of
// mtgcompare.shops.collect_prices).
package scrappers

import (
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Record is one (card × set × condition × language × foil) match from a shop.
// Fields and JSON shape mirror the dicts returned by the Python parsers,
// so the two implementations can be diffed by piping responses through jq.
type Record struct {
	Shop      string  `json:"shop"`
	Card      string  `json:"card"`
	Set       string  `json:"set"`
	PriceJPY  float64 `json:"price_jpy"`
	PriceUSD  float64 `json:"price_usd"`
	Stock     *int    `json:"stock"` // nil → JSON null, matches Python None for shops with no stock counts
	Condition string  `json:"condition"`
	Link      string  `json:"link"`
}

// ParseFunc parses one shop's HTML response into records.
// Pure: no IO, no globals. Mirrors parse_search_html in the Python parsers.
type ParseFunc func(body io.Reader, cardName string, fx float64) []Record

// Shop is one configured target: where to fetch, with what query param,
// and how to parse the response.
type Shop struct {
	Name   string
	URL    string
	Param  string
	Parser ParseFunc
}

// Shops returns the configured shop list, mirroring the production
// mtgcompare.shops registry. baseURL is the host root (in the bench:
// the mock server; in production each shop would point at its own origin).
//
// Mirrors the eight shops in mtgcompare/shops.py _SHOPS, including
// ENNDAL GAMES (currently disabled in production but kept here so the
// parallel fan-out has the same width).
func Shops(baseURL string) []Shop {
	return []Shop{
		{Name: "Hareruya", URL: baseURL + "/hareruya", Param: "kw", Parser: ParseHareruya},
		{Name: "TCGPlayer (Scryfall)", URL: baseURL + "/scryfall", Param: "q", Parser: ParseScryfall},
		{Name: "SingleStar", URL: baseURL + "/singlestar", Param: "keyword", Parser: ParseSingleStar},
		{Name: "TokyoMTG", URL: baseURL + "/tokyomtg", Param: "query", Parser: ParseTokyoMTG},
		{Name: "Card Rush", URL: baseURL + "/cardrush", Param: "keyword", Parser: ParseCardRush},
		{Name: "Cardshop Serra", URL: baseURL + "/serra", Param: "name", Parser: ParseSerra},
		{Name: "BLACK FROG", URL: baseURL + "/blackfrog", Param: "search", Parser: ParseBlackFrog},
		{Name: "MINT MALL", URL: baseURL + "/mintmall", Param: "name", Parser: ParseMintMall},
		{Name: "ENNDAL GAMES", URL: baseURL + "/enndalgames", Param: "name", Parser: ParseEnndal},
	}
}

// DefaultClient is the shared HTTP client. Connection reuse + sensible
// timeouts. Exported so tests can swap in a custom Transport if needed.
var DefaultClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     90 * time.Second,
	},
}

// Collect fans out to every shop in parallel, drops failures, and returns
// the concatenated records. Equivalent to mtgcompare.shops.collect_prices:
// one failing shop must not poison the rest.
func Collect(shops []Shop, card string, fx float64) []Record {
	if len(shops) == 0 {
		return nil
	}
	type batch struct {
		shop string
		recs []Record
	}
	ch := make(chan batch, len(shops))
	var wg sync.WaitGroup
	for _, s := range shops {
		wg.Add(1)
		go func(s Shop) {
			defer wg.Done()
			ch <- batch{shop: s.Name, recs: fetch(s, card, fx)}
		}(s)
	}
	wg.Wait()
	close(ch)
	out := make([]Record, 0, len(shops)*4)
	for b := range ch {
		out = append(out, b.recs...)
	}
	return out
}

// fetch issues the shop's search GET, hands the body to the parser, and
// logs (but swallows) transport errors. Returns nil on any fetch failure
// or non-2xx — matches the Python collect_prices behavior of treating a
// failed shop as "no records this round".
func fetch(s Shop, card string, fx float64) []Record {
	q := url.Values{}
	q.Set(s.Param, card)
	req, err := http.NewRequest(http.MethodGet, s.URL+"?"+q.Encode(), nil)
	if err != nil {
		log.Printf("scrappers: %s: build request: %v", s.Name, err)
		return nil
	}
	resp, err := DefaultClient.Do(req)
	if err != nil {
		log.Printf("scrappers: %s: fetch: %v", s.Name, err)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		log.Printf("scrappers: %s: HTTP %d", s.Name, resp.StatusCode)
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return s.Parser(resp.Body, card, fx)
}

// round2 rounds to 2 decimal places, matching Python's round(x, 2).
func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

// intPtr returns a pointer to v. Used for the optional Stock field.
func intPtr(v int) *int { return &v }
