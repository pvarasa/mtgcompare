// Hareruya scraper — Go port of mtgcompare/scrappers/hareruya.py.
//
// Production Hareruya is two-step: GET /unisearch_api (JSON) → POST
// /unisearch/lazy with the docs (HTML). For the benchmark harness the
// mock collapses both into a single GET that serves the already-rendered
// lazy HTML — ParseHareruya is just the parse half of the Python
// `parse_lazy_html`, suitable for both modes.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const hareruyaBaseURL = "https://www.hareruyamtg.com"

var (
	// "《<card>》...[<set>]"
	hareruyaNameSetRe = regexp.MustCompile(`《(.+?)》.*?\[(.+?)\]`)
	// "【<condition> Stock:<n>】"
	hareruyaStockRe = regexp.MustCompile(`【(.+?) Stock:(\d+)】`)
	// First integer group in the price text after the ¥ is stripped.
	hareruyaPriceRe = regexp.MustCompile(`(\d[\d,]*)`)
)

// ParseHareruya extracts price records from the HTML returned by
// Hareruya's /unisearch/lazy endpoint.
func ParseHareruya(body io.Reader, cardName string, fx float64) []Record {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	doc.Find("div.itemData").Each(func(_ int, item *goquery.Selection) {
		nameEl := item.Find(".itemName").First()
		priceEl := item.Find(".itemDetail__price").First()
		stockEl := item.Find(".itemDetail__stock").First()
		if nameEl.Length() == 0 || priceEl.Length() == 0 || stockEl.Length() == 0 {
			return
		}

		nameM := hareruyaNameSetRe.FindStringSubmatch(nameEl.Text())
		stockM := hareruyaStockRe.FindStringSubmatch(stockEl.Text())
		priceText := strings.ReplaceAll(priceEl.Text(), "¥", "")
		priceM := hareruyaPriceRe.FindStringSubmatch(priceText)
		if nameM == nil || stockM == nil || priceM == nil {
			return
		}

		card, mtgSet := nameM[1], nameM[2]
		if strings.ToLower(card) != target {
			return
		}

		condition := stockM[1]
		stockN, _ := strconv.Atoi(stockM[2])
		if stockN <= 0 {
			return
		}

		priceJPY, _ := strconv.ParseFloat(strings.ReplaceAll(priceM[1], ",", ""), 64)

		href, _ := nameEl.Attr("href")
		href = strings.TrimSpace(href)
		link := href
		if strings.HasPrefix(href, "/") {
			link = hareruyaBaseURL + href
		}

		out = append(out, Record{
			Shop:      "Hareruya",
			Card:      card,
			Set:       mtgSet,
			PriceJPY:  priceJPY,
			PriceUSD:  round2(priceJPY / fx),
			Stock:     intPtr(stockN),
			Condition: condition,
			Link:      link,
		})
	})
	return out
}
