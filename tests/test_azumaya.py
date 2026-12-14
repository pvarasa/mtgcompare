from pathlib import Path

import pytest

from mtgcompare.scrapers.azumaya import AzumayaScrapper, parse_search_html

FIXTURES = Path(__file__).resolve().parent / "fixtures"
FX = 150.0


def _card(pid: str, name: str, code: str, *rows: tuple[str, str, str],
          tags: tuple[str, ...] = ("ENG",), foil: bool = False) -> str:
    """One listing as the site renders it; rows are (condition, price, stock)
    texts, and a stock of "在庫 0" marks the row sold out."""
    spans = "".join(
        f'<span class="az-tag {"az-tag--lang" if t in ("ENG", "JPN") else "az-tag--foil"}">{t}</span>'
        for t in tags
    )
    out = ' class="is-out"'
    lis = "".join(
        f'<li{out if s.endswith(" 0") else ""}>'
        f'<span class="az-st">{c}</span> <b class="az-rows__p">{p}<small>円</small></b> '
        f'<span class="az-rows__s">{s}</span></li>'
        for c, p, s in rows
    )
    return f"""
    <a class="az-card{' is-foil' if foil else ''}" href="https://azumayamtg.com/products/detail/{pid}">
      <div class="az-card__img"><img src="/x.webp"></div>
      <div class="az-card__body">
        <div class="az-tags">{spans}</div>
        <div class="az-card__name">{name}</div>
        <div class="az-card__code">{code}</div>
        <ul class="az-rows">{lis}</ul>
      </div>
    </a>"""


NM = ("NM", "15,990", "残り2")
FOW = "意志の力/Force of Will"


def test_fixture_listings():
    html = (FIXTURES / "azumaya_force_of_will.html").read_bytes()
    records = parse_search_html(html, "Force of Will", FX)
    assert records, "expected English NM Force of Will listings in the fixture"
    for r in records:
        assert r["card"] == "Force of Will"
        assert r["set"] and r["number"]
        assert r["price_jpy"] > 0 and r["stock"] > 0
        assert r["link"].startswith("https://azumayamtg.com/products/detail/")
    assert parse_search_html(html, "Some Other Card", FX) == []


def test_record_shape():
    (r,) = parse_search_html(_card("233164", FOW, "DMR-0050E", NM), "Force of Will", FX)
    assert r == {
        "shop": "Azumaya", "card": "Force of Will", "set": "DMR", "number": "50",
        "variant": None, "price_jpy": 15990.0, "price_usd": round(15990 / FX, 2),
        "stock": 2, "condition": "NM",
        "link": "https://azumayamtg.com/products/detail/233164",
    }


@pytest.mark.parametrize("code,expected", [
    ("a25-0141E", ("A25", "141")),
    ("SOA-019E", ("SOA", "19")),
    # Wizards' original codes for the old sets.
    ("Al-0042E", ("ALL", "42")),
    ("RV-0161E", ("3ED", "161")),
    ("4FBB-0238E", ("4BB", "238")),
    ("MPSAKH-010E", ("MP2", "10")),
    # Unknown prefixes pass through for the enrichment to judge.
    ("FtV-0042", ("FTV", "42")),
])
def test_set_and_number_from_the_product_code(code, expected):
    (r,) = parse_search_html(_card("1", FOW, code, NM), "Force of Will", FX)
    assert (r["set"], r["number"]) == expected


@pytest.mark.parametrize("kwargs", [
    {"tags": ("JPN",)},
    {"tags": ()},
    {"tags": ("Foil", "ENG"), "foil": True},
    {"tags": ("サージ", "ENG")},
    {"tags": ("エッチング", "ENG")},
])
def test_skips_other_languages_and_foils(kwargs):
    assert parse_search_html(_card("1", FOW, "DMR-0050E", NM, **kwargs), "Force of Will", FX) == []


def test_non_foil_tag_is_kept():
    html = _card("1", FOW, "DMR-0050E", NM, tags=("Non-Foil", "ENG"))
    assert parse_search_html(html, "Force of Will", FX)


def test_skips_other_cards_and_listings_without_a_code():
    assert parse_search_html(_card("1", "意志の力/Force of Wills", "DMR-0050E", NM), "Force of Will", FX) == []
    assert parse_search_html(_card("1", FOW, "", NM), "Force of Will", FX) == []


def test_only_nm_in_stock_rows():
    html = _card("1", FOW, "DMR-0050E",
                 ("NM-", "14,990", "残り1"), ("SP", "12,990", "在庫 3"), ("NM", "15,990", "在庫 0"))
    assert parse_search_html(html, "Force of Will", FX) == []
    html = _card("1", FOW, "DMR-0050E", ("SP", "12,990", "在庫 3"), ("NM", "15,990", "在庫 4"))
    (r,) = parse_search_html(html, "Force of Will", FX)
    assert (r["price_jpy"], r["stock"]) == (15990.0, 4)


def test_double_faced_names_match_the_front_or_both_faces():
    name = "秘密を掘り下げる者/Delver of Secrets // 昆虫の逸脱者/Insectile Aberration"
    (r,) = parse_search_html(_card("1", name, "ISD-0051E", NM), "Delver of Secrets // Insectile Aberration", FX)
    assert r["card"] == "Delver of Secrets // Insectile Aberration"


def test_scraper_requests_a_supported_page_size():
    # The site only honours its own page sizes (12–240); anything else
    # silently falls back to 24.
    assert AzumayaScrapper(fx=FX).search_params("Force of Will") == {"name": "Force of Will", "disp_number": 120}
