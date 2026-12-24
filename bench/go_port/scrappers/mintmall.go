// MINT MALL (mint-mall.net) scraper — Go port of
// mtgcompare/scrappers/mintmall.py.
//
// ec-cube marketplace. Per-spec stock and price live in a JS const at
// the top of the page (specificationTreeSearchProductsTree); we extract
// it and join against each list card's <select name="specification">
// options. Title format:
//
//	【<SET>】【<LANG>】[【Foil…】]〈<num-rarity>〉《<JP>/<EN>》[<variant suffix>]
package scrappers

import (
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	mintMallBaseURL = "https://www.mint-mall.net"
	// MINT MALL prices are tax-exclusive in the JSON; the page displays
	// the 10%-tax-included figure.
	mintMallTaxMultiplier = 1.10
)

var (
	mintMallStockJSONRe = regexp.MustCompile(`(?s)specificationTreeSearchProductsTree\s*=\s*(\{.*?\});`)
	// 【<SET>】【<LANG>】(optional 〈num-rarity〉)《<JP>/<EN>》<suffix>
	mintMallTitleRe = regexp.MustCompile(
		`^【(?P<set>[A-Z0-9]+)】【(?P<lang>[^】]+)】(?:〈[^〉]+〉)?《(?P<jp>[^/]+?)/(?P<en>[^》]+?)》(?P<suffix>.*)$`,
	)
	mintMallWSRe = regexp.MustCompile(`\s+`)

	mintMallSetIdx    = mintMallTitleRe.SubexpIndex("set")
	mintMallLangIdx   = mintMallTitleRe.SubexpIndex("lang")
	mintMallENIdx     = mintMallTitleRe.SubexpIndex("en")
	mintMallSuffixIdx = mintMallTitleRe.SubexpIndex("suffix")
)

// mintMallVariants are suffix tags after 》 that mark non-canonical printings.
var mintMallVariants = []string{
	"ショーケース版",
	"ボーダーレス版",
	"日本画版",
	"拡張枠版",
	"フレームレス版",
	"旧枠版",
}

// mintMallNMConditions are option-label texts the shop uses for the NM bucket.
var mintMallNMConditions = map[string]bool{
	"NM":     true,
	"NM〜NM-": true,
}

type mintMallStockEntry struct {
	stock    int
	priceJPY float64
}

// mintMallStockMap parses the embedded JS const into a spec_id → stock+price map.
// The JSON values are [stock_str, reserve, publish, base_price_str].
func mintMallStockMap(html string) map[string]mintMallStockEntry {
	m := mintMallStockJSONRe.FindStringSubmatch(html)
	if m == nil {
		return nil
	}
	var raw map[string][]any
	if err := json.Unmarshal([]byte(m[1]), &raw); err != nil {
		return nil
	}
	out := make(map[string]mintMallStockEntry, len(raw))
	for specID, vals := range raw {
		if len(vals) < 4 {
			continue
		}
		stockStr, ok1 := vals[0].(string)
		basePriceStr, ok2 := vals[3].(string)
		if !ok1 || !ok2 {
			continue
		}
		stockN, err1 := strconv.Atoi(stockStr)
		basePrice, err2 := strconv.ParseFloat(basePriceStr, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out[specID] = mintMallStockEntry{
			stock:    stockN,
			priceJPY: round2(basePrice * mintMallTaxMultiplier),
		}
	}
	return out
}

// mintMallFirstBracketHasFoil mirrors the Python guard:
//
//	"Foil】" in title.split("》", 1)[0] + "》"
func mintMallFirstBracketHasFoil(title string) bool {
	head, _, _ := strings.Cut(title, "》")
	return strings.Contains(head+"》", "Foil】")
}

// ParseMintMall extracts NM English non-foil non-variant in-stock rows
// for cardName from a MINT MALL /products/list.php response.
func ParseMintMall(body io.Reader, cardName string, fx float64) []Record {
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil
	}
	stock := mintMallStockMap(string(raw))

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(raw)))
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	doc.Find("div.list_area").Each(func(_ int, area *goquery.Selection) {
		titleEl := area.Find("h4.recommend-title").First()
		linkEl := area.Find("a.thumbnail").First()
		selectEl := area.Find(`select[name="specification"]`).First()
		if titleEl.Length() == 0 || selectEl.Length() == 0 {
			return
		}

		title := strings.TrimSpace(mintMallWSRe.ReplaceAllString(titleEl.Text(), " "))

		if strings.Contains(title, "【Foil】") || mintMallFirstBracketHasFoil(title) {
			return
		}
		m := mintMallTitleRe.FindStringSubmatch(title)
		if m == nil || m[mintMallLangIdx] != "ENG" {
			return
		}
		english := strings.TrimSpace(m[mintMallENIdx])
		if strings.ToLower(english) != target {
			return
		}
		suffix := strings.TrimSpace(m[mintMallSuffixIdx])
		for _, v := range mintMallVariants {
			if strings.Contains(suffix, v) {
				return
			}
		}

		href := ""
		if linkEl.Length() > 0 {
			href, _ = linkEl.Attr("href")
			href = strings.TrimSpace(href)
		}
		fullLink := href
		if href != "" && !strings.HasPrefix(href, "http") {
			fullLink = mintMallBaseURL + href
		}

		selectEl.Find("option").Each(func(_ int, opt *goquery.Selection) {
			specID, _ := opt.Attr("value")
			specID = strings.TrimSpace(specID)
			if specID == "" {
				return
			}
			condText := strings.TrimSpace(mintMallWSRe.ReplaceAllString(opt.Text(), " "))
			if !mintMallNMConditions[condText] {
				return
			}
			entry, ok := stock[specID]
			if !ok || entry.stock <= 0 {
				return
			}
			out = append(out, Record{
				Shop:      "MINT MALL",
				Card:      english,
				Set:       m[mintMallSetIdx],
				PriceJPY:  entry.priceJPY,
				PriceUSD:  round2(entry.priceJPY / fx),
				Stock:     intPtr(entry.stock),
				Condition: "NM",
				Link:      fullLink,
			})
		})
	})
	return out
}
