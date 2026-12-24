// BLACK FROG (blackfrog.jp) scraper — Go port of
// mtgcompare/scrappers/blackfrog.py.
//
// Listing-name format:
//
//	[<sale-or-condition prefix>][<【FOIL】>]【<lang>】<JP>/<EN>[<rarity>]【<SET>】[<variant…>]
//
// We accept only English-language, non-foil, NM, non-variant listings
// that are in stock (i.e. expose a basket.html link). The page is
// EUC-JP encoded; we transcode on the way in.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

const blackFrogBaseURL = "https://blackfrog.jp"

var (
	blackFrogPriceRe = regexp.MustCompile(`([\d,]+)\s*円`)
	// 【lang】<jp>/<en>[<rarity?>]【<SET>】
	// Pin the set code to uppercase ASCII so we don't accidentally match
	// a Japanese label like 【FOIL】 or 【シルバースクロールFOIL】.
	blackFrogNameRe = regexp.MustCompile(
		`【(?P<lang>[^】]+)】(?P<jp>[^/]+?)/(?P<en>[^\[【]+?)(?:\[[^\]]+\])?\s*【(?P<set>[A-Z0-9]+)】`,
	)
	blackFrogWSRe = regexp.MustCompile(`\s+`)

	blackFrogLangIdx = blackFrogNameRe.SubexpIndex("lang")
	blackFrogENIdx   = blackFrogNameRe.SubexpIndex("en")
	blackFrogSetIdx  = blackFrogNameRe.SubexpIndex("set")
)

// blackFrogVariants are bracket tags identifying alt-art / borderless /
// old-frame printings that should not be matched as the base card.
var blackFrogVariants = []string{
	"[ボーダーレス]",
	"[旧枠]",
	"[日本画]",
	"[拡張枠]",
	"[フレームレス]",
}

// blackFrogFirstBracketHasFoil returns true if the first 【…】 bracket
// in name contains "FOIL". Mirrors Python:
//
//	"FOIL】" in name.split("】", 1)[0] + "】"
func blackFrogFirstBracketHasFoil(name string) bool {
	head, _, _ := strings.Cut(name, "】")
	return strings.Contains(head+"】", "FOIL】")
}

// ParseBlackFrog extracts NM English non-foil non-variant rows for cardName
// from a BLACK FROG /shop/shopbrand.html page. The body must be the raw
// EUC-JP bytes; we transcode internally.
func ParseBlackFrog(body io.Reader, cardName string, fx float64) []Record {
	decoded := transform.NewReader(body, japanese.EUCJP.NewDecoder())
	doc, err := goquery.NewDocumentFromReader(decoded)
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	root := doc.Find("ul.innerList").First()
	if root.Length() == 0 {
		return out
	}

	root.Children().Filter("li").Each(func(_ int, li *goquery.Selection) {
		nameEl := li.Find("p.name a").First()
		priceEl := li.Find("p.price").First()
		if nameEl.Length() == 0 || priceEl.Length() == 0 {
			return
		}

		// In stock = a "basket.html" link is rendered. Out-of-stock items
		// render only the detail link with no add-to-cart button.
		inStock := false
		li.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
			if h, ok := a.Attr("href"); ok && strings.Contains(h, "basket.html") {
				inStock = true
				return false
			}
			return true
		})
		if !inStock {
			return
		}

		name := strings.TrimSpace(blackFrogWSRe.ReplaceAllString(nameEl.Text(), " "))

		// Condition is stamped as 状態XX in a leading ★...★ flag.
		// NM listings have no such flag.
		if strings.Contains(name, "状態") {
			return
		}
		if strings.Contains(name, "【FOIL】") || blackFrogFirstBracketHasFoil(name) {
			return
		}
		for _, v := range blackFrogVariants {
			if strings.Contains(name, v) {
				return
			}
		}

		m := blackFrogNameRe.FindStringSubmatch(name)
		if m == nil || m[blackFrogLangIdx] != "英" {
			return
		}
		english := strings.TrimSpace(m[blackFrogENIdx])
		if strings.ToLower(english) != target {
			return
		}

		priceM := blackFrogPriceRe.FindStringSubmatch(priceEl.Text())
		if priceM == nil {
			return
		}
		priceJPY, _ := strconv.ParseFloat(strings.ReplaceAll(priceM[1], ",", ""), 64)
		if priceJPY <= 0 {
			return
		}

		href, _ := nameEl.Attr("href")
		href = strings.TrimSpace(href)
		full := href
		if !strings.HasPrefix(href, "http") {
			full = blackFrogBaseURL + href
		}

		out = append(out, Record{
			Shop:      "BLACK FROG",
			Card:      english,
			Set:       m[blackFrogSetIdx],
			PriceJPY:  priceJPY,
			PriceUSD:  round2(priceJPY / fx),
			Stock:     nil, // list view doesn't expose stock counts
			Condition: "NM",
			Link:      full,
		})
	})
	return out
}
