// Card Rush (カードラッシュ) scraper — Go port of
// mtgcompare/scrappers/cardrush.py.
//
// Same ocnk.net template as SingleStar but with explicit condition
// grading. Listing names follow:
//
//	[<COND>]<JP-name>/<EN-name>《<LANG>》【<SET>】
//
// where the condition bracket is omitted for NM and we filter to
// English-language NM rows.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const cardRushBaseURL = "https://www.cardrush-mtg.jp"

var (
	cardRushPriceRe = regexp.MustCompile(`([\d,]+)\s*円`)
	cardRushStockRe = regexp.MustCompile(`在庫数\s*(\d+)`)
	cardRushWSRe    = regexp.MustCompile(`\s+`)
	// ^[<cond>]?(<flavor>)?<jp>/<en>《<lang>》【<set>】$
	cardRushListingRe = regexp.MustCompile(
		`^(?:\[(?P<cond>[A-Z+\-]+)\])?(?:\([^)]*\))?(?P<jp>[^/]+?)/(?P<en>.+?)《(?P<lang>[^》]+)》【(?P<set>[^】]+)】\s*$`,
	)

	cardRushCondIdx = cardRushListingRe.SubexpIndex("cond")
	cardRushENIdx   = cardRushListingRe.SubexpIndex("en")
	cardRushLangIdx = cardRushListingRe.SubexpIndex("lang")
	cardRushSetIdx  = cardRushListingRe.SubexpIndex("set")
)

// cardRushNMConditions are the grades that count as "near mint": missing
// condition prefix (the shop's NM default), explicit NM, and NM- (light
// handling) which the shop itself groups with NM.
var cardRushNMConditions = map[string]bool{"": true, "NM": true, "NM-": true}

// ParseCardRush extracts NM English price records from a Card Rush /product-list response.
func ParseCardRush(body io.Reader, cardName string, fx float64) []Record {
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

		text := strings.TrimSpace(cardRushWSRe.ReplaceAllString(name.Text(), " "))
		m := cardRushListingRe.FindStringSubmatch(text)
		if m == nil {
			return
		}

		if !cardRushNMConditions[m[cardRushCondIdx]] {
			return
		}
		if m[cardRushLangIdx] != "英語" {
			return
		}
		english := strings.TrimSpace(m[cardRushENIdx])
		if strings.ToLower(english) != target {
			return
		}

		if classes, _ := stock.Attr("class"); strings.Contains(classes, "soldout") {
			return
		}
		stockM := cardRushStockRe.FindStringSubmatch(stock.Text())
		if stockM == nil {
			return
		}
		stockN, _ := strconv.Atoi(stockM[1])
		if stockN <= 0 {
			return
		}

		priceM := cardRushPriceRe.FindStringSubmatch(price.Text())
		if priceM == nil {
			return
		}
		priceJPY, _ := strconv.ParseFloat(strings.ReplaceAll(priceM[1], ",", ""), 64)

		href, _ := link.Attr("href")
		href = strings.TrimSpace(href)
		full := href
		if !strings.HasPrefix(href, "http") {
			full = cardRushBaseURL + href
		}

		out = append(out, Record{
			Shop:      "Card Rush",
			Card:      english,
			Set:       strings.TrimSpace(m[cardRushSetIdx]),
			PriceJPY:  priceJPY,
			PriceUSD:  round2(priceJPY / fx),
			Stock:     intPtr(stockN),
			Condition: "NM",
			Link:      full,
		})
	})
	return out
}
