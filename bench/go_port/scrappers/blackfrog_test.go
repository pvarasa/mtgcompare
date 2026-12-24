package scrappers

import (
	"io"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

// eucjpReader encodes a UTF-8 string to EUC-JP for handcrafted HTML inputs —
// the BLACK FROG parser expects EUC-JP bytes on the way in.
func eucjpReader(s string) io.Reader {
	return transform.NewReader(strings.NewReader(s), japanese.EUCJP.NewEncoder())
}

func TestBlackFrog_ParseReturnsRecordsForMatchingCard(t *testing.T) {
	f := openFixture(t, "blackfrog_force_of_will.html")
	defer f.Close()

	records := ParseBlackFrog(f, "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected at least one in-stock NM English Force of Will record")
	}
	for _, r := range records {
		if r.Shop != "BLACK FROG" {
			t.Errorf("shop = %q, want BLACK FROG", r.Shop)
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
		if r.Condition != "NM" {
			t.Errorf("condition = %q, want NM", r.Condition)
		}
		if r.Stock != nil {
			t.Errorf("stock = %v, want nil (list view has no counts)", r.Stock)
		}
		if !strings.HasPrefix(r.Link, "https://blackfrog.jp/") {
			t.Errorf("link = %q, want blackfrog.jp prefix", r.Link)
		}
	}
}

func TestBlackFrog_ParseIgnoresNonMatchingCard(t *testing.T) {
	f := openFixture(t, "blackfrog_force_of_will.html")
	defer f.Close()
	if recs := ParseBlackFrog(f, "Some Other Card", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0", len(recs))
	}
}

func TestBlackFrog_SkipsJapaneseListings(t *testing.T) {
	html := `
    <ul class="innerList clear"><li>
      <p class="name"><a href="/shop/shopdetail.html?brandcode=000000218390">【日】意志の力/Force of Will[青MR]【SOA】</a></p>
      <p class="price">15,000円</p>
      <a href="basket.html?brandcode=000000218390&amount=1">cart</a>
    </li></ul>`
	if recs := ParseBlackFrog(eucjpReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (JP)", len(recs))
	}
}

func TestBlackFrog_SkipsFoilListings(t *testing.T) {
	html := `
    <ul class="innerList clear"><li>
      <p class="name"><a href="/shop/shopdetail.html?brandcode=1">【FOIL】【英】意志の力/Force of Will[青MR]【SOA】</a></p>
      <p class="price">32,000円</p>
      <a href="basket.html?brandcode=1&amount=1">cart</a>
    </li></ul>`
	if recs := ParseBlackFrog(eucjpReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (foil)", len(recs))
	}
}

func TestBlackFrog_SkipsBelowNMListings(t *testing.T) {
	html := `
    <ul class="innerList clear"><li>
      <p class="name"><a href="/shop/shopdetail.html?brandcode=2">★特価品　状態EX★【英】意志の力/Force of Will[青MR]【SOA】</a></p>
      <p class="price">14,500円</p>
      <a href="basket.html?brandcode=2&amount=1">cart</a>
    </li></ul>`
	if recs := ParseBlackFrog(eucjpReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (EX condition)", len(recs))
	}
}

func TestBlackFrog_SkipsVariantListings(t *testing.T) {
	html := `
    <ul class="innerList clear">
      <li>
        <p class="name"><a href="/p/3">【英】意志の力/Force of Will[青MR]【DMR】[ボーダーレス]</a></p>
        <p class="price">22,000円</p>
        <a href="basket.html?brandcode=3&amount=1">cart</a>
      </li>
      <li>
        <p class="name"><a href="/p/4">【英】意志の力/Force of Will[青MR]【DMR】[旧枠]</a></p>
        <p class="price">25,000円</p>
        <a href="basket.html?brandcode=4&amount=1">cart</a>
      </li>
    </ul>`
	if recs := ParseBlackFrog(eucjpReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (variants)", len(recs))
	}
}

func TestBlackFrog_SkipsOutOfStockListings(t *testing.T) {
	html := `
    <ul class="innerList clear"><li>
      <p class="name"><a href="/p/5">【英】意志の力/Force of Will[青MR]【SOA】</a></p>
      <p class="price">15,800円</p>
    </li></ul>`
	if recs := ParseBlackFrog(eucjpReader(html), "Force of Will", 150.0); len(recs) != 0 {
		t.Fatalf("got %d records, want 0 (no basket link)", len(recs))
	}
}

func TestBlackFrog_PriceMath(t *testing.T) {
	html := `
    <ul class="innerList clear"><li>
      <p class="name"><a href="/p/7">【英】意志の力/Force of Will[青MR]【SOA】</a></p>
      <p class="price">15,000円</p>
      <a href="basket.html?brandcode=7&amount=1">cart</a>
    </li></ul>`
	recs := ParseBlackFrog(eucjpReader(html), "Force of Will", 150.0)
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	if recs[0].PriceJPY != 15000 {
		t.Errorf("price_jpy = %v, want 15000", recs[0].PriceJPY)
	}
	if recs[0].PriceUSD != 100.0 {
		t.Errorf("price_usd = %v, want 100.0", recs[0].PriceUSD)
	}
	if recs[0].Set != "SOA" {
		t.Errorf("set = %q, want SOA", recs[0].Set)
	}
}
