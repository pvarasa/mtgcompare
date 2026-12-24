package scrappers

import (
	"strings"
	"testing"
)

func TestScryfall_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "scryfall_force_of_will.json")
	defer f.Close()

	records := ParseScryfall(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one Force of Will record in the fixture")
	}
	for _, r := range records {
		if r.Shop != "TCGPlayer (Scryfall)" {
			t.Errorf("shop = %q, want TCGPlayer (Scryfall)", r.Shop)
		}
		if r.Card != "Force of Will" {
			t.Errorf("card = %q, want Force of Will", r.Card)
		}
		if r.Set == "" {
			t.Error("set empty")
		}
		if r.PriceUSD <= 0 || r.PriceJPY <= 0 {
			t.Errorf("prices = %v / %v, want >0", r.PriceUSD, r.PriceJPY)
		}
		if r.Stock != nil {
			t.Errorf("stock = %v, want nil", r.Stock)
		}
		if r.Condition != "NM" {
			t.Errorf("condition = %q, want NM", r.Condition)
		}
		if !strings.HasPrefix(r.Link, "http") {
			t.Errorf("link = %q, want http(s) prefix", r.Link)
		}
	}
}

func TestScryfall_ParseCaseInsensitiveMatch(t *testing.T) {
	upper := countRecords(t, "scryfall_force_of_will.json", "FORCE OF WILL", ParseScryfall)
	mixed := countRecords(t, "scryfall_force_of_will.json", "Force of Will", ParseScryfall)
	if upper == 0 || upper != mixed {
		t.Fatalf("UPPER=%d Mixed=%d, want equal and >0", upper, mixed)
	}
}

func TestScryfall_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "scryfall_force_of_will.json")
	defer f.Close()
	if recs := ParseScryfall(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestScryfall_HandcraftedFXConversion(t *testing.T) {
	page := `{
		"data": [{
			"name": "Foo",
			"set": "bar",
			"prices": {"usd": "50.00", "usd_foil": "100.00"},
			"purchase_uris": {"tcgplayer": "https://tcgplayer.example/foo"},
			"scryfall_uri": "https://scryfall.com/card/bar/1"
		}],
		"has_more": false
	}`
	records := ParseScryfall(strings.NewReader(page), "Foo", 150.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	want := Record{
		Shop: "TCGPlayer (Scryfall)", Card: "Foo", Set: "BAR",
		PriceJPY: 7500, PriceUSD: 50, Stock: nil,
		Condition: "NM", Link: "https://tcgplayer.example/foo",
	}
	assertRecordEqual(t, records[0], want)
}

func TestScryfall_SkipsPrintingsWithoutUSDPrice(t *testing.T) {
	page := `{
		"data": [
			{"name": "Foo", "set": "a", "prices": {"usd": "1.00"}, "purchase_uris": {}},
			{"name": "Foo", "set": "vma", "prices": {"usd": null}, "purchase_uris": {}},
			{"name": "Foo", "set": "b", "prices": {"usd": ""}, "purchase_uris": {}}
		],
		"has_more": false
	}`
	records := ParseScryfall(strings.NewReader(page), "Foo", 150.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1 (others have no USD)", len(records))
	}
	if records[0].Set != "A" {
		t.Errorf("set = %q, want A", records[0].Set)
	}
}

func TestScryfall_FallsBackToScryfallURIWhenNoTCGPlayer(t *testing.T) {
	page := `{
		"data": [{
			"name": "Foo",
			"set": "a",
			"prices": {"usd": "5.00"},
			"purchase_uris": {},
			"scryfall_uri": "https://scryfall.com/card/a/1"
		}],
		"has_more": false
	}`
	records := ParseScryfall(strings.NewReader(page), "Foo", 100.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	if records[0].Link != "https://scryfall.com/card/a/1" {
		t.Errorf("link = %q, want scryfall fallback", records[0].Link)
	}
}
