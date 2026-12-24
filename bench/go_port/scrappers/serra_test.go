package scrappers

import (
	"strings"
	"testing"
)

func TestSerra_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "serra_force_of_will.html")
	defer f.Close()

	records := ParseSerra(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one Force of Will record in the fixture")
	}
	for _, r := range records {
		if r.Shop != "Cardshop Serra" {
			t.Errorf("shop = %q, want Cardshop Serra", r.Shop)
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
		if !strings.HasPrefix(r.Link, "https://cardshop-serra.com/") {
			t.Errorf("link = %q, want cardshop-serra.com prefix", r.Link)
		}
	}
}

func TestSerra_ParseCaseInsensitiveMatch(t *testing.T) {
	upper := countRecords(t, "serra_force_of_will.html", "FORCE OF WILL", ParseSerra)
	mixed := countRecords(t, "serra_force_of_will.html", "Force of Will", ParseSerra)
	if upper == 0 || upper != mixed {
		t.Fatalf("UPPER=%d Mixed=%d, want equal and >0", upper, mixed)
	}
}

func TestSerra_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "serra_force_of_will.html")
	defer f.Close()
	if recs := ParseSerra(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestSerra_SkipsJapaneseListings(t *testing.T) {
	html := `
    <div class="product-list__item">
      <a class="product-list__item__title--name" href="https://cardshop-serra.com/mtg/products/detail/1">(日)意志の力 / Force of Will【2XM】 No.051</a>
      <table class="product-list__item__table">
        <tr>
          <th class="product-list__item__table--type">NM</th>
          <td class="product-list__item__table--price">15,000円</td>
          <td class="product-list__item__table--count">/3</td>
        </tr>
      </table>
    </div>`
	if recs := ParseSerra(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP)", len(recs))
	}
}

func TestSerra_SkipsBelowNMGrades(t *testing.T) {
	html := `
    <div class="product-list__item">
      <a class="product-list__item__title--name" href="/mtg/products/detail/1">(英)意志の力 / Force of Will【2XM】 No.051</a>
      <table class="product-list__item__table">
        <tr><th class="product-list__item__table--type">NM-</th>
            <td class="product-list__item__table--price">14,000円</td>
            <td class="product-list__item__table--count">/2</td></tr>
        <tr><th class="product-list__item__table--type">EX</th>
            <td class="product-list__item__table--price">12,000円</td>
            <td class="product-list__item__table--count">/3</td></tr>
        <tr><th class="product-list__item__table--type">GD</th>
            <td class="product-list__item__table--price">9,000円</td>
            <td class="product-list__item__table--count">/1</td></tr>
      </table>
    </div>`
	if recs := ParseSerra(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (below NM)", len(recs))
	}
}

func TestSerra_SkipsZeroStockRows(t *testing.T) {
	html := `
    <div class="product-list__item">
      <a class="product-list__item__title--name" href="/mtg/products/detail/1">(英)意志の力 / Force of Will【2XM】 No.051</a>
      <table class="product-list__item__table">
        <tr>
          <th class="product-list__item__table--type">NM</th>
          <td class="product-list__item__table--price">15,000円</td>
          <td class="product-list__item__table--count">
            <span class="product-list__item__table--none">-</span>
            <span>/0</span>
          </td>
        </tr>
      </table>
    </div>`
	if recs := ParseSerra(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (none placeholder)", len(recs))
	}
}

func TestSerra_UsesActualPriceNotStrikethrough(t *testing.T) {
	html := `
    <div class="product-list__item">
      <a class="product-list__item__title--name" href="/mtg/products/detail/1">(英)意志の力 / Force of Will【2XM】 No.051</a>
      <table class="product-list__item__table">
        <tr>
          <th class="product-list__item__table--type">NM</th>
          <td class="product-list__item__table--price">
            <span class="product-list__item__table--price-original">18,000円</span>
            15,000円
          </td>
          <td class="product-list__item__table--count">/2</td>
        </tr>
      </table>
    </div>`
	recs := ParseSerra(strings.NewReader(html), "Force of Will", 150.0)
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	if recs[0].PriceJPY != 15000 {
		t.Errorf("price_jpy = %v, want 15000 (strike-through filtered)", recs[0].PriceJPY)
	}
}
