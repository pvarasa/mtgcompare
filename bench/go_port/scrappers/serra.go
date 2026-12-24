// Cardshop Serra (cardshop-serra.com) scraper — Go port of
// mtgcompare/scrappers/serra.py.
//
// ec-cube. Each card produces one product-list block per (language ×
// printing); conditions (NM, NM-, EX, EX-, GD) are rendered as sub-rows
// of an inner price table inside each block. Title format:
//
//	(<lang_jp>)<JP> / <EN>[ <flavor>] 【<SET>】[ No.<num>]
//
// We filter to (英) (English), NM-condition, in-stock rows.
package scrappers

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const serraBaseURL = "https://cardshop-serra.com"

var (
	serraPriceRe = regexp.MustCompile(`([\d,]+)\s*円`)
	// Stock is "/N" next to the quantity input.
	serraStockRe = regexp.MustCompile(`/\s*(\d+)`)
	// (lang)jp / en 【set】 [ No.num ]
	serraTitleRe = regexp.MustCompile(
		`^\((?P<lang>[^)]+)\)(?P<jp>[^/]+?)\s*/\s*(?P<en>.+?)\s*【(?P<set>[^】]+)】(?:\s*No\.[\w\-]+)?\s*$`,
	)
	// Decorations sometimes appended to the EN name flagging printing variants.
	serraFlavorRe = regexp.MustCompile(`\s*[★●■▼◆☆][^★●■▼◆☆]*[★●■▼◆☆]\s*$`)
	serraWSRe     = regexp.MustCompile(`\s+`)

	serraLangIdx = serraTitleRe.SubexpIndex("lang")
	serraENIdx   = serraTitleRe.SubexpIndex("en")
	serraSetIdx  = serraTitleRe.SubexpIndex("set")
)

// serraRowPriceJPY extracts the active price from a row's price cell,
// dropping any strike-through retail span first.
func serraRowPriceJPY(priceTD *goquery.Selection) float64 {
	// .product-list__item__table--price-original is the struck-through retail price;
	// remove it so it doesn't shadow the active price.
	priceTD.Find(".product-list__item__table--price-original").Remove()
	m := serraPriceRe.FindStringSubmatch(priceTD.Text())
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	return v
}

// serraRowStock returns 0 if the count cell shows the "none" placeholder,
// otherwise the integer after the leading "/".
func serraRowStock(countTD *goquery.Selection) int {
	if countTD.Find(".product-list__item__table--none").Length() > 0 {
		return 0
	}
	m := serraStockRe.FindStringSubmatch(countTD.Text())
	if m == nil {
		return 0
	}
	v, _ := strconv.Atoi(m[1])
	return v
}

// ParseSerra extracts NM English in-stock rows for cardName from a Serra
// /mtg/products/list response.
func ParseSerra(body io.Reader, cardName string, fx float64) []Record {
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil
	}
	target := strings.ToLower(strings.TrimSpace(cardName))
	out := []Record{}

	doc.Find("div.product-list__item").Each(func(_ int, item *goquery.Selection) {
		titleEl := item.Find("a.product-list__item__title--name").First()
		if titleEl.Length() == 0 {
			return
		}
		title := strings.TrimSpace(serraWSRe.ReplaceAllString(titleEl.Text(), " "))
		m := serraTitleRe.FindStringSubmatch(title)
		if m == nil || m[serraLangIdx] != "英" {
			return
		}
		english := strings.TrimSpace(serraFlavorRe.ReplaceAllString(m[serraENIdx], ""))
		if strings.ToLower(english) != target {
			return
		}

		href, _ := titleEl.Attr("href")
		href = strings.TrimSpace(href)
		link := href
		if href != "" && !strings.HasPrefix(href, "http") {
			link = serraBaseURL + href
		}

		item.Find("table.product-list__item__table tr").Each(func(_ int, row *goquery.Selection) {
			typeTH := row.Find("th.product-list__item__table--type").First()
			priceTD := row.Find("td.product-list__item__table--price").First()
			countTD := row.Find("td.product-list__item__table--count").First()
			if typeTH.Length() == 0 || priceTD.Length() == 0 || countTD.Length() == 0 {
				return
			}
			if strings.TrimSpace(typeTH.Text()) != "NM" {
				return
			}
			stockN := serraRowStock(countTD)
			if stockN <= 0 {
				return
			}
			priceJPY := serraRowPriceJPY(priceTD)
			if priceJPY <= 0 {
				return
			}
			out = append(out, Record{
				Shop:      "Cardshop Serra",
				Card:      english,
				Set:       strings.TrimSpace(m[serraSetIdx]),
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
