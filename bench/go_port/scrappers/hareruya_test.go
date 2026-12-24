package scrappers

import (
	"strings"
	"testing"
)

func TestHareruya_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "hareruya_force_of_will_lazy.html")
	defer f.Close()

	records := ParseHareruya(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one Force of Will record in the fixture")
	}
	for _, r := range records {
		if r.Shop != "Hareruya" {
			t.Errorf("shop = %q, want Hareruya", r.Shop)
		}
		if r.Card != "Force of Will" {
			t.Errorf("card = %q, want Force of Will", r.Card)
		}
		if r.Set == "" {
			t.Error("set empty")
		}
		if r.PriceJPY <= 0 {
			t.Errorf("price_jpy = %v, want >0", r.PriceJPY)
		}
		if r.Stock == nil || *r.Stock <= 0 {
			t.Errorf("stock = %v, want >0", r.Stock)
		}
		if r.Condition == "" {
			t.Error("condition empty")
		}
		if !strings.HasPrefix(r.Link, "https://www.hareruyamtg.com/") {
			t.Errorf("link = %q, want hareruyamtg.com prefix", r.Link)
		}
	}
}

func TestHareruya_ParseCaseInsensitiveMatch(t *testing.T) {
	upper := countRecords(t, "hareruya_force_of_will_lazy.html", "FORCE OF WILL", ParseHareruya)
	mixed := countRecords(t, "hareruya_force_of_will_lazy.html", "Force of Will", ParseHareruya)
	if upper == 0 || upper != mixed {
		t.Fatalf("UPPER=%d Mixed=%d, want equal and >0", upper, mixed)
	}
}

func TestHareruya_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "hareruya_force_of_will_lazy.html")
	defer f.Close()
	if recs := ParseHareruya(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestHareruya_HandcraftedRecordFieldMath(t *testing.T) {
	html := `
    <div class="itemData">
      <a class="itemName" href="/en/products/detail/1?lang=EN">《Foo》[BAR]</a>
      <div class="itemDetail">
        <p class="itemDetail__price">¥ 15,000</p>
        <p class="itemDetail__stock">【NM Stock:4】</p>
      </div>
    </div>`
	records := ParseHareruya(strings.NewReader(html), "Foo", 150.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	want := Record{
		Shop: "Hareruya", Card: "Foo", Set: "BAR",
		PriceJPY: 15000, PriceUSD: 100, Stock: intPtr(4),
		Condition: "NM", Link: "https://www.hareruyamtg.com/en/products/detail/1?lang=EN",
	}
	assertRecordEqual(t, records[0], want)
}

func TestHareruya_SkipsZeroStock(t *testing.T) {
	html := `
    <div class="itemData">
      <a class="itemName" href="/en/products/detail/1?lang=EN">《Foo》[BAR]</a>
      <div class="itemDetail">
        <p class="itemDetail__price">¥ 15,000</p>
        <p class="itemDetail__stock">【NM Stock:0】</p>
      </div>
    </div>`
	if recs := ParseHareruya(strings.NewReader(html), "Foo", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (zero stock)", len(recs))
	}
}
