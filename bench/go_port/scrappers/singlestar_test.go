package scrappers

import (
	"os"
	"strings"
	"testing"
)

func TestSingleStar_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "singlestar_force_of_will.html")
	defer f.Close()

	records := ParseSingleStar(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one Force of Will record in the fixture")
	}
	for _, r := range records {
		if r.Shop != "SingleStar" {
			t.Errorf("shop = %q, want SingleStar", r.Shop)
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
		if r.PriceUSD <= 0 {
			t.Errorf("price_usd = %v, want >0", r.PriceUSD)
		}
		if r.Stock == nil || *r.Stock <= 0 {
			t.Errorf("stock = %v, want >0", r.Stock)
		}
		if r.Condition != "NM" {
			t.Errorf("condition = %q, want NM", r.Condition)
		}
		if !strings.HasPrefix(r.Link, "https://www.singlestar.jp/") {
			t.Errorf("link = %q, want singlestar.jp prefix", r.Link)
		}
	}
}

func TestSingleStar_ParseCaseInsensitiveMatch(t *testing.T) {
	upper := countRecords(t, "singlestar_force_of_will.html", "FORCE OF WILL", ParseSingleStar)
	mixed := countRecords(t, "singlestar_force_of_will.html", "Force of Will", ParseSingleStar)
	if upper == 0 || upper != mixed {
		t.Fatalf("UPPER=%d Mixed=%d, want equal and >0", upper, mixed)
	}
}

func TestSingleStar_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "singlestar_force_of_will.html")
	defer f.Close()
	if recs := ParseSingleStar(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestSingleStar_HandcraftedRecordFieldMath(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="https://www.singlestar.jp/product/1" class="item_data_link">
        <span class="goods_name">意志の力/Force of Will 【英語版】 [DMR-青MR]</span>
        <span class="figure">15,000円</span>
        <p class="stock">在庫数 4点</p>
      </a>
    </li>`
	records := ParseSingleStar(strings.NewReader(html), "Force of Will", 150.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	got := records[0]
	want := Record{
		Shop: "SingleStar", Card: "Force of Will", Set: "DMR",
		PriceJPY: 15000, PriceUSD: 100, Stock: intPtr(4),
		Condition: "NM", Link: "https://www.singlestar.jp/product/1",
	}
	assertRecordEqual(t, got, want)
}

func TestSingleStar_SkipsSoldout(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="/product/1" class="item_data_link">
        <span class="goods_name">意志の力/Force of Will 【英語版】 [DMR-青MR]</span>
        <span class="figure">9,930円</span>
        <p class="stock soldout">在庫なし</p>
      </a>
    </li>`
	if recs := ParseSingleStar(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (soldout)", len(recs))
	}
}

func TestSingleStar_SkipsFoilPrefix(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="/product/1" class="item_data_link">
        <span class="goods_name">[FOIL] 意志の力/Force of Will 【英語版】 [DMR-青MR]</span>
        <span class="figure">20,000円</span>
        <p class="stock">在庫数 1点</p>
      </a>
    </li>`
	if recs := ParseSingleStar(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (foil)", len(recs))
	}
}

func TestSingleStar_SkipsJapaneseEdition(t *testing.T) {
	html := `
    <li class="list_item_cell">
      <a href="/product/1" class="item_data_link">
        <span class="goods_name">意志の力/Force of Will 【日本語版】 [DMR-青MR]</span>
        <span class="figure">13,830円</span>
        <p class="stock">在庫数 2点</p>
      </a>
    </li>`
	if recs := ParseSingleStar(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP edition)", len(recs))
	}
}

func openFixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open("../../../tests/fixtures/" + name)
	if err != nil {
		t.Fatalf("open fixture %s: %v", name, err)
	}
	return f
}

func countRecords(t *testing.T, fixture, card string, parse ParseFunc) int {
	t.Helper()
	f := openFixture(t, fixture)
	defer f.Close()
	return len(parse(f, card, 150.0))
}

func assertRecordEqual(t *testing.T, got, want Record) {
	t.Helper()
	if got.Shop != want.Shop || got.Card != want.Card || got.Set != want.Set ||
		got.PriceJPY != want.PriceJPY || got.PriceUSD != want.PriceUSD ||
		got.Condition != want.Condition || got.Link != want.Link {
		t.Errorf("record mismatch\n got=%+v\nwant=%+v", got, want)
	}
	switch {
	case got.Stock == nil && want.Stock == nil:
	case got.Stock == nil || want.Stock == nil:
		t.Errorf("stock pointer mismatch: got=%v want=%v", got.Stock, want.Stock)
	case *got.Stock != *want.Stock:
		t.Errorf("stock = %d, want %d", *got.Stock, *want.Stock)
	}
}
