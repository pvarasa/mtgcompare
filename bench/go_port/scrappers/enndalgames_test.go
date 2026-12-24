package scrappers

import (
	"strings"
	"testing"
)

func TestEnndal_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "enndalgames_force_of_will.html")
	defer f.Close()

	records := ParseEnndal(f, "Force of Will", 150.0)
	// Fixture may have no in-stock English NM rows; mirror the Python skip.
	if len(records) == 0 {
		t.Skip("fixture has no in-stock English NM Force of Will rows")
	}
	for _, r := range records {
		if r.Shop != "ENNDAL GAMES" {
			t.Errorf("shop = %q, want ENNDAL GAMES", r.Shop)
		}
		if r.Card != "Force of Will" {
			t.Errorf("card = %q, want Force of Will", r.Card)
		}
		if r.Set == "" {
			t.Error("set empty")
		}
		if strings.Contains(r.Set, "-") {
			t.Errorf("set %q should be bare set, not set-rarity", r.Set)
		}
		if r.Condition != "NM" {
			t.Errorf("condition = %q, want NM", r.Condition)
		}
		if !strings.HasPrefix(r.Link, "https://www.enndalgames.com/") {
			t.Errorf("link = %q, want enndalgames.com prefix", r.Link)
		}
	}
}

func TestEnndal_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "enndalgames_force_of_will.html")
	defer f.Close()
	if recs := ParseEnndal(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestEnndal_SkipsVariantPrefixedListings(t *testing.T) {
	html := `
    <div class="product_detail_wrapper">
      <a class="product_name" href="/p/1">【Foil】(SOA-MU)Force of Will/意志の力</a>
      <table class="item_stock_table">
        <tr><th>English NM</th>
            <td><span class="price">25,000 yen</span><span class="quantity">(2)</span></td></tr>
      </table>
    </div>`
	if recs := ParseEnndal(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (foil prefix)", len(recs))
	}
}

func TestEnndal_SkipsBoxTopperSetCodes(t *testing.T) {
	html := `
    <div class="product_detail_wrapper">
      <a class="product_name" href="/p/3">(2XM-Box_Topper-MU)Force of Will/意志の力</a>
      <table class="item_stock_table">
        <tr><th>English NM</th>
            <td><span class="price">50,000 yen</span><span class="quantity">(1)</span></td></tr>
      </table>
    </div>`
	if recs := ParseEnndal(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (box topper set code)", len(recs))
	}
}

func TestEnndal_SkipsJPNMAndBelowNMGrades(t *testing.T) {
	html := `
    <div class="product_detail_wrapper">
      <a class="product_name" href="/p/4">(SOA-MU)Force of Will/意志の力</a>
      <table class="item_stock_table">
        <tr><th>Japanese NM</th>
            <td><span class="price">15,999 yen</span><span class="quantity">(3)</span></td></tr>
        <tr><th>English EX</th>
            <td><span class="price">14,000 yen</span><span class="quantity">(2)</span></td></tr>
      </table>
    </div>`
	if recs := ParseEnndal(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP NM / EN EX)", len(recs))
	}
}

func TestEnndal_HandcraftedHappyPath(t *testing.T) {
	html := `
    <div class="product_detail_wrapper">
      <a class="product_name" href="/p/5">(DMR-MU)Force of Will/意志の力</a>
      <table class="item_stock_table">
        <tr><th>English NM</th>
            <td><span class="price">12,000 yen</span><span class="quantity">(2)</span></td></tr>
      </table>
    </div>`
	recs := ParseEnndal(strings.NewReader(html), "Force of Will", 150.0)
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	want := Record{
		Shop: "ENNDAL GAMES", Card: "Force of Will", Set: "DMR",
		PriceJPY: 12000, PriceUSD: 80, Stock: intPtr(2),
		Condition: "NM", Link: "https://www.enndalgames.com/p/5",
	}
	assertRecordEqual(t, recs[0], want)
}
