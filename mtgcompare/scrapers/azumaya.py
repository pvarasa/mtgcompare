"""Azumaya (カードショップあずまや, azumayamtg.com) MTG scraper.

An EC-CUBE shop. Search is ``/products/list?name=<card>&disp_number=120``
(pages are ``pageno``), and it lists only in-stock products. Each product
is one (printing × language × finish), rendered as an ``a.az-card``::

    <a class="az-card" href=".../products/detail/233164">
      <div class="az-tags"><span class="az-tag az-tag--lang">ENG</span></div>
      <div class="az-card__name">意志の力/Force of Will</div>
      <div class="az-card__code">DMR-0050E</div>
      <ul class="az-rows">
        <li><span class="az-st">NM</span> <b class="az-rows__p">15,990<small>円</small></b>
            <span class="az-rows__s">残り2</span></li>          (or "在庫 4")
        <li class="is-out">... 在庫 0</li>

Foils carry ``is-foil`` on the card and a ``Foil`` / ``サージ`` tag.

The product code is the printing: set, collector number, then the language
(``E``/``J``) and an ``F`` for foil. Most sets use their real code
(``DMR``, ``a25``); pre-Eighth-Edition sets use the old two-letter codes
(``Al-0042E`` for Alliances), which ``_OLD_SET_CODES`` maps. Old sets are
also numbered the shop's own way (Alliances Force of Will is "42",
Scryfall's 28): the Scryfall enrichment drops a number the set doesn't
have and matches the printing without it.

The site was redesigned on or before 2026-12-14. Until then listings had no
set at all and each English NM match cost one product-page fetch for its
code; the product pages no longer carry the code in a parseable place, but
the listing now does.

Split cards are listed as ``Fire+Ice`` (``SPLIT_JOINER``).

``parse_search_html`` is pure and is what the tests exercise.
"""
import re

from selectolax.lexbor import LexborHTMLParser as HTMLParser

from .html_base import HtmlSearchScrapper, node_text_ws, to_usd
from .names import matched_name
from .variants import normalize_number

SHOP_NAME = "Azumaya"
BASE_URL = "https://azumayamtg.com"
SEARCH_URL = f"{BASE_URL}/products/list"

_FOIL_TAG_RE = re.compile(r"foil|エッチング|サージ", re.IGNORECASE)
_PRICE_RE = re.compile(r"([\d,]+)\s*円")
_STOCK_RE = re.compile(r"(?:在庫|残り)[:：]?\s*(\d+)")
_CODE_RE = re.compile(r"^([A-Za-z0-9]+)-(\d+)")

# Pre-Eighth-Edition sets under Wizards' original codes, as Azumaya still
# uses them → Scryfall's codes. A wrong or missing entry is harmless: the
# enrichment only keeps a set code that one of the card's printings has.
_OLD_SET_CODES = {
    "BE": "LEB", "AN": "ARN", "AQ": "ATQ", "RV": "3ED", "LG": "LEG",
    "DK": "DRK", "FE": "FEM", "4E": "4ED", "4FBB": "4BB", "IA": "ICE",
    "CH": "CHR", "HL": "HML", "AL": "ALL", "MI": "MIR", "VI": "VIS",
    "5E": "5ED", "WL": "WTH", "TP": "TMP", "ST": "STH", "EX": "EXO",
    "UZ": "USG", "UL": "ULG", "6E": "6ED", "UD": "UDS", "MM": "MMQ",
    "NE": "NEM", "PR": "PCY", "IN": "INV", "PS": "PLS", "7E": "7ED",
    "AP": "APC", "OD": "ODY", "TO": "TOR", "JU": "JUD", "ON": "ONS",
    "LE": "LGN", "SC": "SCG", "8E": "8ED", "9E": "9ED",
    # Masterpiece Series, by the block they shipped in.
    "MPSKLD": "MPS", "MPSAKH": "MP2",
}


def _printing(code: str) -> tuple[str, str] | None:
    """``DMR-0050E`` → ("DMR", "50"); None for promos without a code."""
    m = _CODE_RE.match(code)
    if m is None:
        return None
    prefix = m.group(1).upper()
    return _OLD_SET_CODES.get(prefix, prefix), normalize_number(m.group(2)) or m.group(2)


def parse_search_html(html: str | bytes, card_name: str, fx: float) -> list[dict]:
    """English non-foil NM in-stock listings of ``card_name`` on one page."""
    tree = HTMLParser(html)
    records: list[dict] = []
    for item in tree.css("a.az-card"):
        href = (item.attributes.get("href") or "").strip()
        name_el = item.css_first(".az-card__name")
        code_el = item.css_first(".az-card__code")
        if not href or name_el is None or code_el is None:
            continue
        tags = [t.text(strip=True) for t in item.css(".az-tags span")]
        if "ENG" not in tags:
            continue
        foil = "is-foil" in (item.attributes.get("class") or "").split()
        if foil or any(_FOIL_TAG_RE.search(t) and t.lower() != "non-foil" for t in tags):
            continue
        card = matched_name(node_text_ws(name_el), card_name)
        printing = _printing(code_el.text(strip=True))
        if card is None or printing is None:
            continue
        for row in item.css("ul.az-rows > li"):
            if "is-out" in (row.attributes.get("class") or "").split():
                continue
            cond = row.css_first(".az-st")
            price_el = row.css_first(".az-rows__p")
            stock_el = row.css_first(".az-rows__s")
            if cond is None or cond.text(strip=True) != "NM" or price_el is None or stock_el is None:
                continue
            price = _PRICE_RE.search(node_text_ws(price_el))
            stock = _STOCK_RE.search(node_text_ws(stock_el))
            if price is None or stock is None or int(stock.group(1)) <= 0:
                continue
            price_jpy = float(price.group(1).replace(",", ""))
            records.append({
                "shop": SHOP_NAME,
                "card": card,
                "set": printing[0],
                "number": printing[1],
                # The listing names no treatment; enrichment settles it from
                # the collector number.
                "variant": None,
                "price_jpy": price_jpy,
                "price_usd": to_usd(price_jpy, fx),
                "stock": int(stock.group(1)),
                "condition": "NM",
                "link": href if href.startswith("http") else f"{BASE_URL}{href}",
            })
    return records


class AzumayaScrapper(HtmlSearchScrapper):
    SHOP_NAME = SHOP_NAME
    SEARCH_URL = SEARCH_URL
    LOGGER_NAME = "mtgcompare.scrapers.azumaya"
    SEARCH_PARAM_NAME = "name"
    PAGE_PARAM = "pageno"
    MAX_PAGES = 2
    SPLIT_JOINER = "+"
    MAX_CONCURRENT = 4

    def search_params(self, card_name: str) -> dict:
        # 120 a page: the site offers 12–240 and ignores anything else
        # (the old 128 silently fell back to 24).
        return {"name": card_name, "disp_number": 120}

    def parse_html(self, html: str | bytes, card_name: str) -> list[dict]:
        return parse_search_html(html, card_name, self.fx)
