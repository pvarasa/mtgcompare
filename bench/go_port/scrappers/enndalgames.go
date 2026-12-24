// ENNDAL GAMES (enndalgames.com) scraper — Go port of
// mtgcompare/scrappers/enndalgames.py.
//
// Each product card is a div.product_detail_wrapper with:
//   - a.product_name carrying "(<SET>-<RARITY>)<EN>/<JP>[【No.<num>】]"
//   - table.item_stock_table with one row per (language, condition):
//     "English NM" / "English EX" / "Japanese NM" / etc.
//
// We accept only the plain English-NM rows (no leading 【…】 variant prefix,
// no multi-segment set codes) so records match unembellished printings
// from other shops.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const enndalBaseURL = "https://www.enndalgames.com"

var (
	// "(<SET>-<RARITY>)<EN>/<JP>[【No.x-y-z】]"
	// Set is plain uppercase ASCII — by deliberately not matching set codes
	// with extra dashes we skip box toppers / sub-variants.
	enndalTitleRe = regexp.MustCompile(`^\((?P<set>[A-Z0-9]+)-[A-Z]+\)(?P<en>[^/]+?)/(?P<jp>[^【]+?)(?:【No\.[\w\-]+】)?\s*$`)
	enndalPriceRe = regexp.MustCompile(`([\d,]+)\s*yen`)
	enndalQtyRe   = regexp.MustCompile(`\((\d+)\)`)

	enndalSetIdx = enndalTitleRe.SubexpIndex("set")
	enndalENIdx  = enndalTitleRe.SubexpIndex("en")
)

// ParseEnndal extracts English-NM in-stock rows from an ENNDAL GAMES list response.
func ParseEnndal(body io.Reader, cardName string, fx float64) []Record {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	doc.Find("div.product_detail_wrapper").Each(func(_ int, wrap *goquery.Selection) {
		nameEl := wrap.Find("a.product_name").First()
		if nameEl.Length() == 0 {
			return
		}
		title := strings.TrimSpace(nameEl.Text())
		// Variant prefixes (Foil, 日本画, 旧枠, PSA10, …) — skip.
		if strings.HasPrefix(title, "【") {
			return
		}
		m := enndalTitleRe.FindStringSubmatch(title)
		if m == nil {
			return
		}
		english := strings.TrimSpace(m[enndalENIdx])
		if strings.ToLower(english) != target {
			return
		}

		href, _ := nameEl.Attr("href")
		href = strings.TrimSpace(href)
		link := href
		if href != "" && !strings.HasPrefix(href, "http") {
			link = enndalBaseURL + href
		}

		table := wrap.Find("table.item_stock_table").First()
		if table.Length() == 0 {
			return
		}
		table.Find("tr").Each(func(_ int, row *goquery.Selection) {
			th := row.Find("th").First()
			td := row.Find("td").First()
			if th.Length() == 0 || td.Length() == 0 {
				return
			}
			if strings.TrimSpace(th.Text()) != "English NM" {
				return
			}
			priceEl := td.Find("span.price").First()
			qtyEl := td.Find("span.quantity").First()
			if priceEl.Length() == 0 || qtyEl.Length() == 0 {
				return
			}
			qtyM := enndalQtyRe.FindStringSubmatch(qtyEl.Text())
			if qtyM == nil {
				return
			}
			stockN, _ := strconv.Atoi(qtyM[1])
			if stockN <= 0 {
				return
			}
			priceM := enndalPriceRe.FindStringSubmatch(priceEl.Text())
			if priceM == nil {
				return
			}
			priceJPY, _ := strconv.ParseFloat(strings.ReplaceAll(priceM[1], ",", ""), 64)
			if priceJPY <= 0 {
				return
			}

			out = append(out, Record{
				Shop:      "ENNDAL GAMES",
				Card:      english,
				Set:       m[enndalSetIdx],
				PriceJPY:  priceJPY,
				PriceUSD:  round2(priceJPY / fx),
				Stock:     intPtr(stockN),
				Condition: "NM",
				Link:      link,
			})
		})
	})
	return out
}
