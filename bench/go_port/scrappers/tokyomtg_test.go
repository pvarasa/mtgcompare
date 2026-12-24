package scrappers

import (
	"strings"
	"testing"
)

func TestTokyoMTG_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "tokyomtg_force_of_will.html")
	defer f.Close()

	records := ParseTokyoMTG(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one Force of Will record in the fixture")
	}
	for _, r := range records {
		if r.Shop != "TokyoMTG" {
			t.Errorf("shop = %q, want TokyoMTG", r.Shop)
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
		if !strings.HasPrefix(r.Link, "https://tokyomtg.com/carddetails.html?sc=") {
			t.Errorf("link = %q, want carddetails.html prefix", r.Link)
		}
	}
}

func TestTokyoMTG_ParseCaseInsensitiveMatch(t *testing.T) {
	upper := countRecords(t, "tokyomtg_force_of_will.html", "FORCE OF WILL", ParseTokyoMTG)
	mixed := countRecords(t, "tokyomtg_force_of_will.html", "Force of Will", ParseTokyoMTG)
	if upper == 0 || upper != mixed {
		t.Fatalf("UPPER=%d Mixed=%d, want equal and >0", upper, mixed)
	}
}

func TestTokyoMTG_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "tokyomtg_force_of_will.html")
	defer f.Close()
	if recs := ParseTokyoMTG(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestTokyoMTG_HandcraftedInStockRecord(t *testing.T) {
	html := `
    <div class="pwrapper"><div class="border row m-2 py-1">
      <div class="w-25 mx-1">
        <a href="carddetails.html?sc=797"><div class="pwimgcontainer"></div></a>
        <span class="lang-badge">English Version</span>
      </div>
      <div class="col mx-2">
        <a href="carddetails.html?sc=797"><h3>Force of Will</h3></a>
        <h3><a href="./cardpage.html?p=s&s=17"><b>Alliances</b></a></h3>
        <h3>Uncommon</h3>
        <div class="tab-content">
          <div id="reg_1_0_0" class="tab-pane fade show active">
            <h3 class="mt-2 price-text">&yen;14,990<br />Stock: 1</h3>
          </div>
        </div>
      </div>
    </div></div>`
	records := ParseTokyoMTG(strings.NewReader(html), "Force of Will", 150.0)
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	want := Record{
		Shop: "TokyoMTG", Card: "Force of Will", Set: "Alliances",
		PriceJPY: 14990, PriceUSD: 99.93, Stock: intPtr(1),
		Condition: "NM", Link: "https://tokyomtg.com/carddetails.html?sc=797",
	}
	assertRecordEqual(t, records[0], want)
}

func TestTokyoMTG_SkipsOutOfStockRegular(t *testing.T) {
	// Active tab pane present but no price-text node → out of stock.
	html := `
    <div class="pwrapper"><div class="border row m-2 py-1">
      <span class="lang-badge">English Version</span>
      <div class="col mx-2">
        <a href="carddetails.html?sc=1"><h3>Force of Will</h3></a>
        <h3><a href="./cardpage.html?p=s&s=17"><b>Alliances</b></a></h3>
        <div class="tab-content">
          <div class="tab-pane fade show active"></div>
        </div>
      </div>
    </div></div>`
	if recs := ParseTokyoMTG(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (out of stock)", len(recs))
	}
}

func TestTokyoMTG_SkipsNonEnglishBadge(t *testing.T) {
	html := `
    <div class="pwrapper"><div class="border row m-2 py-1">
      <span class="lang-badge">Japanese Version</span>
      <div class="col mx-2">
        <a href="carddetails.html?sc=2"><h3>Force of Will</h3></a>
        <h3><a><b>Alliances</b></a></h3>
        <div class="tab-content">
          <div class="tab-pane fade show active">
            <h3 class="price-text">&yen;14,990<br />Stock: 1</h3>
          </div>
        </div>
      </div>
    </div></div>`
	if recs := ParseTokyoMTG(strings.NewReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP badge)", len(recs))
	}
}
