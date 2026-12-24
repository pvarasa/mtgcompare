package scrappers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// startFixtureServer stands up an httptest.Server that serves the shop
// fixtures at the same paths Shops() expects. The returned URL is the
// base to pass to Shops().
func startFixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	files := map[string]string{
		"/hareruya":    "../../../tests/fixtures/hareruya_force_of_will_lazy.html",
		"/scryfall":    "../../../tests/fixtures/scryfall_force_of_will.json",
		"/singlestar":  "../../../tests/fixtures/singlestar_force_of_will.html",
		"/tokyomtg":    "../../../tests/fixtures/tokyomtg_force_of_will.html",
		"/cardrush":    "../../../tests/fixtures/cardrush_force_of_will.html",
		"/serra":       "../../../tests/fixtures/serra_force_of_will.html",
		"/blackfrog":   "../../../tests/fixtures/blackfrog_force_of_will.html",
		"/mintmall":    "../../../tests/fixtures/mintmall_force_of_will.html",
		"/enndalgames": "../../../tests/fixtures/enndalgames_force_of_will.html",
	}
	mux := http.NewServeMux()
	for path, file := range files {
		path, file := path, file
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			f, err := os.Open(file)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			defer f.Close()
			_, _ = io.Copy(w, f)
		})
	}
	return httptest.NewServer(mux)
}

func TestCollect_FanOutHitsAllShops(t *testing.T) {
	srv := startFixtureServer(t)
	defer srv.Close()

	records := Collect(Shops(srv.URL), "Force of Will", 150.0)
	if len(records) == 0 {
		t.Fatal("expected records from at least one shop")
	}
	seen := map[string]int{}
	for _, r := range records {
		seen[r.Shop]++
	}
	// Shops that the fixtures are guaranteed to produce records for.
	// MINT MALL and ENNDAL GAMES fixtures legitimately have zero in-stock
	// English-NM rows for Force of Will, so we don't assert on them.
	for _, shop := range []string{
		"Hareruya", "TCGPlayer (Scryfall)", "SingleStar", "TokyoMTG",
		"Card Rush", "Cardshop Serra", "BLACK FROG",
	} {
		if seen[shop] == 0 {
			t.Errorf("no records from %s (got: %v)", shop, seen)
		}
	}
}

func TestCollect_OneShopFailureDoesNotPoisonRest(t *testing.T) {
	// All three configured shops point at a single mux. Singlestar 500s;
	// the other two serve normal fixtures.
	mux := http.NewServeMux()
	mux.HandleFunc("/singlestar", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	mux.HandleFunc("/tokyomtg", func(w http.ResponseWriter, _ *http.Request) {
		f, _ := os.Open("../../../tests/fixtures/tokyomtg_force_of_will.html")
		defer f.Close()
		_, _ = io.Copy(w, f)
	})
	mux.HandleFunc("/blackfrog", func(w http.ResponseWriter, _ *http.Request) {
		f, _ := os.Open("../../../tests/fixtures/blackfrog_force_of_will.html")
		defer f.Close()
		_, _ = io.Copy(w, f)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	records := Collect(Shops(srv.URL), "Force of Will", 150.0)
	seen := map[string]int{}
	for _, r := range records {
		seen[r.Shop]++
	}
	if seen["SingleStar"] != 0 {
		t.Errorf("SingleStar should have failed, got %d records", seen["SingleStar"])
	}
	if seen["TokyoMTG"] == 0 || seen["BLACK FROG"] == 0 {
		t.Errorf("expected records from surviving shops, got %v", seen)
	}
}

func TestCollect_EmptyShopsListReturnsNil(t *testing.T) {
	if got := Collect(nil, "Force of Will", 150.0); got != nil {
		t.Errorf("got %v, want nil", got)
	}
}

func TestRound2(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{15000.0 / 150.0, 100.00},
		{14990.0 / 150.0, 99.93},
		{0.0, 0.00},
	}
	for _, c := range cases {
		if got := round2(c.in); got != c.want {
			t.Errorf("round2(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
