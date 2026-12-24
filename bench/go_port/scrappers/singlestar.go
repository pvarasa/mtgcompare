// SingleStar (シングルスター) scraper — Go port of
// mtgcompare/scrappers/singlestar.py.
//
// Listing format on /product-list:
//
//	<JP-name>/<EN-name> 【英語版】 [SET-<color/rarity>]
//
// We accept only English-language, non-FOIL, in-stock NM rows whose
// EN-name equals the search term.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	singleStarBaseURL    = "https://www.singlestar.jp"
	singleStarEnglishTag = "【英語版】"
)

var (
	// Set code + color/rarity bracket at the end of goods_name, e.g. "[SOA-青MR]".
	singleStarSetRe = regexp.MustCompile(`\[([A-Z0-9]+)-[^\]]+\]\s*$`)
	// Price like "9,930円".
	singleStarPriceRe = regexp.MustCompile(`([\d,]+)\s*円`)
	// Stock count like "在庫数 4点".
	singleStarStockRe = regexp.MustCompile(`在庫数\s*(\d+)`)
	// Variant/language/set brackets stripped to obtain the bare English card name.
	singleStarStripRe = regexp.MustCompile(`【[^】]*】|\([^)]*\)|\[[^\]]*\]|●`)
	singleStarWSRe    = regexp.MustCompile(`\s+`)
)

// singleStarCleanEnglish extracts the bare English card name from a goods_name
// text. Returns "" if the listing is non-MTG, foil, non-English, or
// doesn't have a JP/EN split — matching the Python _clean_english_name.
func singleStarCleanEnglish(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "[FOIL]") {
		return ""
	}
	if !strings.Contains(text, singleStarEnglishTag) {
		return ""
	}
	if !singleStarSetRe.MatchString(text) {
		return ""
	}
	jpEN := strings.SplitN(text, "/", 2)
	if len(jpEN) != 2 {
		return ""
	}
	bare := singleStarStripRe.ReplaceAllString(jpEN[1], "")
	return strings.TrimSpace(singleStarWSRe.ReplaceAllString(bare, " "))
}

// ParseSingleStar extracts price records from a SingleStar /product-list response.
func ParseSingleStar(body io.Reader, cardName string, fx float64) []Record {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	doc.Find("li.list_item_cell").Each(func(_ int, cell *goquery.Selection) {
		name := cell.Find("span.goods_name").First()
		price := cell.Find("span.figure").First()
		stock := cell.Find("p.stock").First()
		link := cell.Find("a.item_data_link").First()
		if name.Length() == 0 || price.Length() == 0 || stock.Length() == 0 || link.Length() == 0 {
			return
		}

		goods := strings.TrimSpace(name.Text())
		english := singleStarCleanEnglish(goods)
		if english == "" || strings.ToLower(english) != target {
			return
		}

		setM := singleStarSetRe.FindStringSubmatch(goods)
		priceM := singleStarPriceRe.FindStringSubmatch(price.Text())
		if setM == nil || priceM == nil {
			return
		}

		if classes, _ := stock.Attr("class"); strings.Contains(classes, "soldout") {
			return
		}
		stockM := singleStarStockRe.FindStringSubmatch(stock.Text())
		if stockM == nil {
			return
		}
		stockN, _ := strconv.Atoi(stockM[1])
		if stockN <= 0 {
			return
		}

		priceJPY, _ := strconv.ParseFloat(strings.ReplaceAll(priceM[1], ",", ""), 64)

		href, _ := link.Attr("href")
		href = strings.TrimSpace(href)
		full := href
		if !strings.HasPrefix(href, "http") {
			full = singleStarBaseURL + href
		}

		out = append(out, Record{
			Shop:      "SingleStar",
			Card:      english,
			Set:       setM[1],
			PriceJPY:  priceJPY,
			PriceUSD:  round2(priceJPY / fx),
			Stock:     intPtr(stockN),
			Condition: "NM",
			Link:      full,
		})
	})
	return out
}
