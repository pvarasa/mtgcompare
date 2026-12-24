"""Minimal Flask /search app that mirrors mtgcompare's scraper fan-out.

Uses the unmodified pure parse functions from mtgcompare.scrappers and a
ThreadPoolExecutor fan-out pattern that matches mtgcompare.shops.collect_prices,
all pointed at the local mock shop server (MOCK_URL).

Hareruya and Scryfall normally make multiple HTTP calls per query
(unisearch JSON → lazy HTML; pagination via next_page). The mock collapses
each into a single GET so both Python and Go do one fetch per shop per
request — that keeps the apples-to-apples comparison meaningful at the
cost of not exercising the multi-call codepath.
"""
import os
from concurrent.futures import ThreadPoolExecutor, as_completed

import requests
from flask import Flask, jsonify, request

from mtgcompare.scrappers._base import make_session
from mtgcompare.scrappers.blackfrog import parse_search_html as parse_blackfrog
from mtgcompare.scrappers.cardrush import parse_search_html as parse_cardrush
from mtgcompare.scrappers.enndalgames import parse_search_html as parse_enndal
from mtgcompare.scrappers.hareruya import parse_lazy_html
from mtgcompare.scrappers.mintmall import parse_search_html as parse_mintmall
from mtgcompare.scrappers.scryfall import parse_search_response
from mtgcompare.scrappers.serra import parse_search_html as parse_serra
from mtgcompare.scrappers.singlestar import parse_search_html as parse_singlestar
from mtgcompare.scrappers.tokyomtg import parse_search_html as parse_tokyomtg

MOCK = os.environ.get("MOCK_URL", "http://127.0.0.1:9001")
FX = float(os.environ.get("FX_JPY_PER_USD", "150.0"))


def _parse_blackfrog_bytes(resp: requests.Response, card: str) -> list[dict]:
    # BLACK FROG is EUC-JP; the mock serves the raw bytes.
    return parse_blackfrog(resp.content.decode("euc-jp", errors="replace"), card, FX)


def _parse_scryfall_json(resp: requests.Response, card: str) -> list[dict]:
    return parse_search_response([resp.json()], card, FX)


def _parse_text(parser):
    return lambda resp, card: parser(resp.text, card, FX)


# (display_name, path, query_param, parser-from-Response) — same registry
# shape as Go's scrappers.Shops().
_SHOPS: list[tuple[str, str, str, object]] = [
    ("Hareruya",             "/hareruya",    "kw",      _parse_text(parse_lazy_html)),
    ("TCGPlayer (Scryfall)", "/scryfall",    "q",       _parse_scryfall_json),
    ("SingleStar",           "/singlestar",  "keyword", _parse_text(parse_singlestar)),
    ("TokyoMTG",             "/tokyomtg",    "query",   _parse_text(parse_tokyomtg)),
    ("Card Rush",            "/cardrush",    "keyword", _parse_text(parse_cardrush)),
    ("Cardshop Serra",       "/serra",       "name",    _parse_text(parse_serra)),
    ("BLACK FROG",           "/blackfrog",   "search",  _parse_blackfrog_bytes),
    ("MINT MALL",            "/mintmall",    "name",    _parse_text(parse_mintmall)),
    ("ENNDAL GAMES",         "/enndalgames", "name",    _parse_text(parse_enndal)),
]

# One shared Session per process so the connection pool is reused across
# requests (mirrors what production CachedScrapper instances get).
_session = make_session()

app = Flask(__name__)


def _fetch_shop(name: str, path: str, param: str, parser, card: str) -> list[dict]:
    try:
        resp = _session.get(f"{MOCK}{path}", params={param: card}, timeout=20)
    except requests.RequestException:
        return []
    if resp.status_code >= 400:
        return []
    try:
        return parser(resp, card)
    except Exception:
        return []


@app.get("/search")
def search():
    card = request.args.get("card", "Force of Will")
    results: list[dict] = []
    with ThreadPoolExecutor(max_workers=len(_SHOPS)) as ex:
        futures = [
            ex.submit(_fetch_shop, name, path, param, parser, card)
            for name, path, param, parser in _SHOPS
        ]
        for fut in as_completed(futures):
            try:
                results.extend(fut.result())
            except Exception:
                pass
    return jsonify(results)


@app.get("/healthz")
def healthz():
    return "ok"


if __name__ == "__main__":
    app.run(host="127.0.0.1", port=8001, threaded=True)
