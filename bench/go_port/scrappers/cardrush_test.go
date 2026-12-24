package scrappers

import (
	"strings"
	"testing"
)

func TestCardRush_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "cardrush_force_of_will.html")
	defer f.Close()

	records := ParseCardRush(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one Force of Will record in the fixture")
	}
	for _, r := range records {
		if r.Shop != "Card Rush" {
			t.Errorf("shop = %q, want Card Rush", r.Shop)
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
		if r.Condition != "NM" {
			t.Errorf("condition = %q, want NM", r.Condition)
		}
		if !strings.HasPrefix(r.Link, "https://www.cardrush-mtg.jp/") {
			t.Errorf("link = %q, want cardrush-mtg.jp prefix", r.Link)
		}
	}
}

func TestCardRush_ParseCaseInsensitiveMatch(t *testing.T) {
	upper := countRecords(t, "cardrush_force_of_will.html", "FORCE OF WILL", ParseCardRush)
	mixed := countRecords(t, "cardrush_force_of_will.html", "Force of Will", ParseCardRush)
	if upper == 0 || upper != mixed {
		t.Fatalf("UPPER=%d Mixed=%d, want equal and >0", upper, mixed)
	}
}

func TestCardRush_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "cardrush_force_of_will.html")
	defer f.Close()
	if recs := ParseCardRush(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestCardRush_SkipsJapaneseListings(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="/p/jp1" class="item_data_link">
        <span class="goods_name">意志の力/Force of Will《日本語》【SOA】</span>
        <span class="figure">9,000円</span>
        <p class="stock">在庫数 5枚</p>
      </a>
    </li>`
	if recs := ParseCardRush(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP)", len(recs))
	}
}

func TestCardRush_SkipsGradedBelowNM(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="https://www.cardrush-mtg.jp/product/1" class="item_data_link">
        <span class="goods_name">[EX]意志の力/Force of Will《英語》【ALL】</span>
        <span class="figure">15,000円</span>
        <p class="stock">在庫数 4枚</p>
      </a>
    </li>`
	if recs := ParseCardRush(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (EX)", len(recs))
	}
}

func TestCardRush_AcceptsUnprefixedListingAsNM(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="https://www.cardrush-mtg.jp/product/2" class="item_data_link">
        <span class="goods_name">意志の力/Force of Will《英語》【DMR】</span>
        <span class="figure">12,000円</span>
        <p class="stock">在庫数 3枚</p>
      </a>
    </li>`
	records := ParseCardRush(strings.NewReader(html), "Force of Will", 150.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	r := records[0]
	if r.Set != "DMR" || r.PriceJPY != 12000 || r.Stock == nil || *r.Stock != 3 || r.Condition != "NM" {
		t.Errorf("record mismatch: %+v", r)
	}
}
