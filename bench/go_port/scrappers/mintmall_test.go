package scrappers

import (
	"os"
	"strings"
	"testing"
)

func TestMintMall_StockMapExtractsInventory(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/fixtures/mintmall_force_of_will.html")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	stock := mintMallStockMap(string(raw))
	if len(stock) == 0 {
		t.Fatal("stock map should be non-empty when the JSON is present")
	}
	inStock := 0
	for _, e := range stock {
		if e.stock > 0 {
			inStock++
		}
	}
	if inStock == 0 {
		t.Fatal("fixture should have at least one in-stock spec")
	}
}

func TestMintMall_ParseReturnsRecordsWhenInStockEngNMExists(t *testing.T) {
	html := `
    <script>
    var specificationTreeSearchProductsTree = {"99":["2",false,true,"15000"]};
    </script>
    <div class="list_area">
      <a class="thumbnail" href="/products/detail.php?product_id=1"><span></span></a>
      <h4 class="recommend-title">【EMA】【ENG】《意志の力/Force of Will》</h4>
      <select name="specification">
        <option value="99">NM〜NM-</option>
      </select>
    </div>`
	recs := ParseMintMall(strings.NewReader(html), "Force of Will", 150.0)
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	r := recs[0]
	if r.Shop != "MINT MALL" || r.Card != "Force of Will" || r.Set != "EMA" || r.Condition != "NM" {
		t.Errorf("header mismatch: %+v", r)
	}
	if r.Stock == nil || *r.Stock != 2 {
		t.Errorf("stock = %v, want 2", r.Stock)
	}
	// 15000 base × 1.1 tax = 16500; ÷150 fx = 110
	if r.PriceJPY != 16500 {
		t.Errorf("price_jpy = %v, want 16500", r.PriceJPY)
	}
	if r.PriceUSD != 110.0 {
		t.Errorf("price_usd = %v, want 110.0", r.PriceUSD)
	}
	if !strings.HasPrefix(r.Link, "https://www.mint-mall.net/") {
		t.Errorf("link = %q", r.Link)
	}
}

func TestMintMall_SkipsJapaneseListings(t *testing.T) {
	html := `
    <script>var specificationTreeSearchProductsTree = {"1":["3",false,true,"10000"]};</script>
    <div class="list_area">
      <a class="thumbnail" href="/p/1"></a>
      <h4 class="recommend-title">【EMA】【JPN】《意志の力/Force of Will》</h4>
      <select name="specification"><option value="1">NM〜NM-</option></select>
    </div>`
	if recs := ParseMintMall(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP)", len(recs))
	}
}

func TestMintMall_SkipsFoilListings(t *testing.T) {
	html := `
    <script>var specificationTreeSearchProductsTree = {"2":["3",false,true,"10000"]};</script>
    <div class="list_area">
      <a class="thumbnail" href="/p/2"></a>
      <h4 class="recommend-title">【EMA】【ENG】【Foil】《意志の力/Force of Will》</h4>
      <select name="specification"><option value="2">NM〜NM-</option></select>
    </div>`
	if recs := ParseMintMall(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (foil)", len(recs))
	}
}

func TestMintMall_SkipsVariantSuffix(t *testing.T) {
	html := `
    <script>var specificationTreeSearchProductsTree = {"3":["1",false,true,"20000"]};</script>
    <div class="list_area">
      <a class="thumbnail" href="/p/3"></a>
      <h4 class="recommend-title">【DMR】【ENG】《意志の力/Force of Will》ボーダーレス版</h4>
      <select name="specification"><option value="3">NM〜NM-</option></select>
    </div>`
	if recs := ParseMintMall(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (borderless variant)", len(recs))
	}
}

func TestMintMall_SkipsZeroStock(t *testing.T) {
	html := `
    <script>var specificationTreeSearchProductsTree = {"4":["0",false,true,"10000"]};</script>
    <div class="list_area">
      <a class="thumbnail" href="/p/4"></a>
      <h4 class="recommend-title">【EMA】【ENG】《意志の力/Force of Will》</h4>
      <select name="specification"><option value="4">NM〜NM-</option></select>
    </div>`
	if recs := ParseMintMall(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (zero stock)", len(recs))
	}
}

func TestMintMall_FixtureProducesPlausibleRecords(t *testing.T) {
	f := openFixture(t, "mintmall_force_of_will.html")
	defer f.Close()
	records := ParseMintMall(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Skip("fixture has no in-stock ENG-NM Force of Will rows")
	}
	for _, r := range records {
		if r.Shop != "MINT MALL" {
			t.Errorf("shop = %q", r.Shop)
		}
		if r.Card != "Force of Will" {
			t.Errorf("card = %q", r.Card)
		}
		if r.Set == "" {
			t.Error("set empty")
		}
		if r.PriceJPY <= 0 || r.PriceUSD <= 0 {
			t.Errorf("prices = %v / %v", r.PriceJPY, r.PriceUSD)
		}
		if r.Stock == nil || *r.Stock <= 0 {
			t.Errorf("stock = %v", r.Stock)
		}
	}
}
