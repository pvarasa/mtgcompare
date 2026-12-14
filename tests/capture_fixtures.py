"""Capture live fixtures for parser tests.

Usage: uv run python tests/capture_fixtures.py

Regenerates the snapshot files under ``tests/fixtures/`` from live
sources. Re-run when scraper canaries (``pytest -m canary``) fail or
when a shop's HTML/JSON structure is suspected to have drifted.

For the convention-based shops (the ones built on ``HtmlSearchScrapper``)
we instantiate the real scraper class so the captured fixture goes
through exactly the same headers, session, and ``search_params`` the
production scraper sends. Hareruya (two-step JSON+HTML flow) and
Scryfall (JSON, pagination) have their own custom functions.
"""
from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import requests

from mtgcompare.scrapers.azumaya import DETAIL_URL as AZUMAYA_DETAIL_URL
from mtgcompare.scrapers.azumaya import AzumayaScrapper
from mtgcompare.scrapers.azumaya import parse_search_html as azumaya_listings
from mtgcompare.scrapers.bigweb import BigwebScrapper
from mtgcompare.scrapers.blackfrog import BlackFrogScrapper
from mtgcompare.scrapers.cardrush import CardRushScrapper
from mtgcompare.scrapers.hareruya import UNISEARCH_API, UNISEARCH_LAZY
from mtgcompare.scrapers.hareruya import make_session as hareruya_session
from mtgcompare.scrapers.html_base import HtmlSearchScrapper, ScraperFetchError
from mtgcompare.scrapers.mintmall import MintMallScrapper
from mtgcompare.scrapers.mythic import _search_many as mythic_search_many
from mtgcompare.scrapers.mythic import search_query as mythic_search_query
from mtgcompare.scrapers.nukenin import NukeninScrapper
from mtgcompare.scrapers.scryfall import SEARCH_URL as SCRYFALL_SEARCH_URL
from mtgcompare.scrapers.scryfall import make_session as scryfall_session
from mtgcompare.scrapers.serra import CardshopSerraScrapper
from mtgcompare.scrapers.singlestar import SingleStarScrapper
from mtgcompare.scrapers.tokyomtg import TokyoMtgScrapper

FIXTURES = Path(__file__).resolve().parent / "fixtures"
FIXTURES.mkdir(exist_ok=True)

CARD = "Force of Will"


def _capture_html_shop(scraper: HtmlSearchScrapper, fixture_name: str) -> None:
    """Re-run the scraper's own GET against the live endpoint and write
    the body to ``tests/fixtures/<fixture_name>``."""
    resp = scraper.session.get(
        scraper.SEARCH_URL,
        params=scraper.search_params(CARD),
        timeout=20,
    )
    resp.raise_for_status()
    # decode_response returns bytes by default but BLACK FROG overrides
    # it to return EUC-JP decoded str — both write fine to a text file
    # since test fixtures are read with explicit encoding by the tests.
    body: Any = scraper.decode_response(resp)
    path = FIXTURES / fixture_name
    if isinstance(body, bytes):
        path.write_bytes(body)
    else:
        path.write_text(body, encoding="utf-8")
    print(f"  {scraper.SHOP_NAME}: {len(body)} bytes -> {path.name}")


def capture_hareruya() -> None:
    session = hareruya_session()
    params = {
        "kw": CARD,
        "fq.price": "1~*",
        "fq.foil_flg": "0",
        "fq.language": "2",
        "fq.stock": "1~*",
        "rows": "60",
        "page": "1",
    }
    r = session.get(UNISEARCH_API, params=params, timeout=20)
    r.raise_for_status()
    (FIXTURES / "hareruya_force_of_will_unisearch.json").write_text(r.text, encoding="utf-8")
    docs = r.json()["response"]["docs"]
    print(f"  Hareruya unisearch_api: {len(docs)} docs")

    payload: list[tuple[str, str]] = [("css", "itemList")]
    for i, d in enumerate(docs):
        for key, val in d.items():
            payload.append((f"docs[{i}][{key}]", str(val)))
    r = session.post(UNISEARCH_LAZY, data=payload, timeout=20)
    r.raise_for_status()
    (FIXTURES / "hareruya_force_of_will_lazy.html").write_text(r.text, encoding="utf-8")
    print(f"  Hareruya unisearch/lazy: {len(r.text)} bytes")


def capture_scryfall() -> None:
    session = scryfall_session()
    r = session.get(
        SCRYFALL_SEARCH_URL,
        params={"q": f'!"{CARD}"', "unique": "prints"},
        timeout=20,
    )
    r.raise_for_status()
    (FIXTURES / "scryfall_force_of_will.json").write_text(r.text, encoding="utf-8")
    n = len(r.json().get("data", []))
    print(f"  Scryfall /cards/search: {n} printings")


def capture_mythic() -> None:
    query = mythic_search_query(CARD)
    connection = mythic_search_many([query])[query]
    path = FIXTURES / "mythic_force_of_will.json"
    path.write_text(json.dumps(connection, indent=2, ensure_ascii=False), encoding="utf-8")
    print(f"  The Mythic Store GraphQL: {len(connection.get('edges') or [])} products")


def capture_azumaya() -> None:
    """The search page, plus the product page of each English NM listing
    it yields (the set is only on those)."""
    scraper = AzumayaScrapper(fx=150.0)
    _capture_html_shop(scraper, "azumaya_force_of_will.html")
    listings = azumaya_listings((FIXTURES / "azumaya_force_of_will.html").read_bytes(), CARD)
    for listing in listings:
        resp = scraper.session.get(AZUMAYA_DETAIL_URL.format(id=listing.product_id), timeout=20)
        resp.raise_for_status()
        (FIXTURES / f"azumaya_detail_{listing.product_id}.html").write_bytes(resp.content)
    print(f"  Azumaya: {len(listings)} product pages")


def main() -> int:
    """Captures each shop and skips (with a warning) on transport failures
    — a single down shop shouldn't block the rest of the refresh."""
    convention_shops: list[tuple[type[HtmlSearchScrapper], str]] = [
        (BigwebScrapper,          "bigweb_force_of_will.json"),
        (BlackFrogScrapper,       "blackfrog_force_of_will.html"),
        (CardRushScrapper,        "cardrush_force_of_will.html"),
        (MintMallScrapper,        "mintmall_force_of_will.html"),
        (NukeninScrapper,         "nukenin_force_of_will.html"),
        (CardshopSerraScrapper,   "serra_force_of_will.html"),
        (SingleStarScrapper,      "singlestar_force_of_will.html"),
        (TokyoMtgScrapper,        "tokyomtg_force_of_will.html"),
    ]
    print("convention-based HTML shops:")
    for cls, fname in convention_shops:
        try:
            _capture_html_shop(cls(fx=150.0), fname)
        except requests.RequestException as exc:
            print(f"  {cls.SHOP_NAME}: SKIPPED — {exc}")

    print("Azumaya:")
    try:
        capture_azumaya()
    except requests.RequestException as exc:
        print(f"  Azumaya: SKIPPED — {exc}")

    print("Hareruya:")
    try:
        capture_hareruya()
    except requests.RequestException as exc:
        print(f"  Hareruya: SKIPPED — {exc}")

    print("The Mythic Store:")
    try:
        capture_mythic()
    except (requests.RequestException, ScraperFetchError) as exc:
        print(f"  The Mythic Store: SKIPPED — {exc}")

    print("Scryfall:")
    try:
        capture_scryfall()
    except requests.RequestException as exc:
        print(f"  Scryfall: SKIPPED — {exc}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
