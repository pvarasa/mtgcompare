// TokyoMTG (tokyomtg.com) scraper — Go port of
// mtgcompare/scrappers/tokyomtg.py.
//
// Each printing is wrapped in a div.pwrapper with Bootstrap nav-tabs for
// Regular/Played/Foil/PlayedFoil. We only pull the Regular (NM) tab
// (the first .tab-pane.show.active) of English-version entries that
// have stock.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	tokyoMTGBaseURL      = "https://tokyomtg.com"
	tokyoMTGEnglishBadge = "English Version"
)

var (
	// "¥14,990" — goquery decodes the `&yen;` entity to `¥`.
	tokyoMTGPriceRe = regexp.MustCompile(`¥\s*([\d,]+)`)
	// "Stock: 3".
	tokyoMTGStockRe = regexp.MustCompile(`Stock:\s*(\d+)`)
)

// ParseTokyoMTG extracts price records from a TokyoMTG /cardpage.html response.
func ParseTokyoMTG(body io.Reader, cardName string, fx float64) []Record {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	doc.Find("div.pwrapper").Each(func(_ int, wrap *goquery.Selection) {
		badge := wrap.Find("span.lang-badge").First()
		if badge.Length() == 0 || strings.TrimSpace(badge.Text()) != tokyoMTGEnglishBadge {
			return
		}

		info := wrap.Find("div.col.mx-2").First()
		if info.Length() == 0 {
			return
		}
		nameEl := info.Find("a > h3").First()
		setEl := info.Find("h3 > a > b").First()
		detail := info.Find("a[href*='carddetails.html']").First()
		if nameEl.Length() == 0 || setEl.Length() == 0 || detail.Length() == 0 {
			return
		}

		card := strings.TrimSpace(nameEl.Text())
		if strings.ToLower(card) != target {
			return
		}

		// First (active) tab-pane is Regular/NM non-foil.
		regPane := wrap.Find("div.tab-pane.show.active").First()
		if regPane.Length() == 0 {
			return
		}
		priceEl := regPane.Find("h3.price-text").First()
		if priceEl.Length() == 0 {
			return // out of stock — no price-text node
		}

		text := priceEl.Text()
		priceM := tokyoMTGPriceRe.FindStringSubmatch(text)
		stockM := tokyoMTGStockRe.FindStringSubmatch(text)
		if priceM == nil || stockM == nil {
			return
		}
		stockN, _ := strconv.Atoi(stockM[1])
		if stockN <= 0 {
			return
		}
		priceJPY, _ := strconv.ParseFloat(strings.ReplaceAll(priceM[1], ",", ""), 64)

		href, _ := detail.Attr("href")
		href = strings.TrimSpace(href)
		full := href
		if !strings.HasPrefix(href, "http") {
			full = tokyoMTGBaseURL + "/" + strings.TrimLeft(href, "/")
		}

		out = append(out, Record{
			Shop:      "TokyoMTG",
			Card:      card,
			Set:       strings.TrimSpace(setEl.Text()),
			PriceJPY:  priceJPY,
			PriceUSD:  round2(priceJPY / fx),
			Stock:     intPtr(stockN),
			Condition: "NM",
			Link:      full,
		})
	})
	return out
}
