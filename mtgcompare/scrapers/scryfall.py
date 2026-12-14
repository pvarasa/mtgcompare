"""Scryfall printing lookup.

Uses Scryfall's public REST API (https://scryfall.com/docs/api) to list a
card's printings: set, collector number, version tags, TCGPlayer product
id. Not a shop of its own: the variant enrichment (``enrich.py``) and the
TCGPlayer ships-to-JP scraper resolve printings through it.

No auth. Respects Scryfall's rate-limit guidance (50-100 ms between calls).

Pages are stream-processed: each page is reduced to compact per-printing
summaries and dropped before the next fetch — popular cards with many
printings produce multi-MB JSON bodies and were the largest single
contributor to /decklist's peak RSS.

The single-card fan-out runs every shop concurrently, and each shop's
enrichment plus the ships-to-JP scraper want the same card's printings.
``fetch_card_summaries`` memoizes the summary list briefly (with a
per-card lock so concurrent callers coalesce) so one search costs one
Scryfall pagination.
"""
import threading
import time
from collections.abc import Iterator
from time import monotonic

import requests

from .html_base import (
    ScraperFetchError,
    decode_json_response,
    raise_for_response,
)
from .html_base import make_session as _make_session
from .variants import (
    BORDERLESS,
    EXTENDED,
    FULL_ART,
    OLD_FRAME,
    SHOWCASE,
    encode,
    normalize_number,
)

SEARCH_URL = "https://api.scryfall.com/cards/search"

# TCGPlayer product page, used by the ships-to-JP scraper. The bare
# page mixes finishes (cheap foils float to the top), so links built
# from it should append Printing/Language/Condition filters.
TCGPLAYER_PRODUCT_URL = "https://www.tcgplayer.com/product/{product_id}"

# Scryfall asks clients to identify themselves.
USER_AGENT = "mtgcompare/0.1 (+https://github.com/pvarasa/mtgcompare)"

_SLEEP_BETWEEN_PAGES_S = 0.1


def make_session() -> requests.Session:
    return _make_session({
        "User-Agent": USER_AGENT,
        "Accept": "application/json",
    })


# Module-level Session shared by every caller of fetch_card_summaries.
_SHARED_SESSION = make_session()


def _name_matches(name: str, target_lower: str) -> bool:
    """Exact match on the full name or on any face of a multi-face card.

    Scryfall names double-faced, MDFC, split and adventure cards
    ``Front // Back``, and its ``!"Front"`` search returns them — so a
    decklist line naming one face must match that face too.
    """
    name = name.lower()
    return name == target_lower or target_lower in (
        face.strip() for face in name.split(" // ")
    )


# Retro frames on modern reprints (Dominaria Remastered's old-border
# cards, Time Spiral's timeshifted) carry the old frame *codes*; cards
# that were simply printed before the modern frame do too, and those are
# the regular printing. Eighth Edition introduced the modern frame.
_MODERN_FRAME_SINCE = "2003-07-28"


def variant_tags(card: dict) -> set[str]:
    """Treatment tags (``variants`` vocabulary) for one Scryfall card."""
    tags: set[str] = set()
    effects = card.get("frame_effects") or ()
    if card.get("full_art"):
        tags.add(FULL_ART)
    if card.get("border_color") == "borderless":
        tags.add(BORDERLESS)
    if "showcase" in effects:
        tags.add(SHOWCASE)
    if "extendedart" in effects:
        tags.add(EXTENDED)
    if (card.get("frame") in ("1993", "1997")
            and (card.get("released_at") or "") >= _MODERN_FRAME_SINCE):
        tags.add(OLD_FRAME)
    return tags


def summarize_page(page: dict, target_lower: str) -> list[dict]:
    """Compact per-printing summaries for exact-name matches on one page.

    One dict per printing: ``name`` (canonical casing), ``set``,
    ``set_name``, ``number`` (normalised collector number), ``variant``
    (``variants`` tags), ``usd`` (TCGPlayer market price, float | None:
    the ships-to-JP scraper tries priced printings first), ``tcgplayer_id``
    (int | None) and ``link``. Everything the ships-to-JP scraper and the
    variant enrichment need, nothing else — summaries for a
    whole walk stay small enough to memoize while the raw pages are
    dropped one at a time.
    """
    summaries: list[dict] = []
    for card in page.get("data") or ():
        if not _name_matches(card.get("name") or "", target_lower):
            continue
        usd_raw = (card.get("prices") or {}).get("usd")
        try:
            usd = float(usd_raw) if usd_raw else None
        except (TypeError, ValueError):
            usd = None
        purchase_uris = card.get("purchase_uris") or {}
        summaries.append({
            "name": card["name"],
            "set": (card.get("set") or "").upper(),
            "set_name": card.get("set_name") or "",
            "number": normalize_number(card.get("collector_number")),
            "variant": encode(variant_tags(card)),
            "usd": usd,
            "tcgplayer_id": card.get("tcgplayer_id"),
            "link": purchase_uris.get("tcgplayer") or card.get("scryfall_uri") or "",
        })
    return summaries


def iter_search_pages(
    card_name: str,
    session: requests.Session | None = None,
) -> Iterator[dict]:
    """Yield Scryfall ``/cards/search`` pages for an exact-name query."""
    if session is None:
        session = _SHARED_SESSION
    url = SEARCH_URL
    params: dict | None = {
        "q": f'!"{card_name}"',
        "unique": "prints",
    }
    while True:
        try:
            resp = session.get(url, params=params, timeout=20)
        except requests.RequestException as e:
            raise ScraperFetchError(f"Scryfall fetch failed: {e}") from e

        if resp.status_code == 404:
            # No cards match — Scryfall returns 404, not empty data.
            # This is the legitimate "no such card" path; don't raise.
            return
        raise_for_response(resp, "Scryfall")
        data = decode_json_response(resp, "Scryfall")

        yield data
        if not data.get("has_more"):
            return
        url = data["next_page"]
        params = None
        time.sleep(_SLEEP_BETWEEN_PAGES_S)


def _walk_summaries(card_name: str, session: requests.Session) -> list[dict]:
    target = card_name.strip().lower()
    summaries: list[dict] = []
    for page in iter_search_pages(card_name, session):
        summaries.extend(summarize_page(page, target))
    return summaries


# Memo for fetch_card_summaries. TTL is short — it only needs to span one
# fan-out so every caller in one search shares a single pagination. The
# per-card lock doubles as a singleflight: a second caller's thread blocks
# on the first walk and then reads the fresh memo entry. Errors are never
# cached. Custom sessions (tests) bypass the memo entirely.
_SUMMARIES_TTL_S = 60.0
_SUMMARIES_MAX = 64
_summaries_cache: dict[str, tuple[float, list[dict]]] = {}
_summaries_locks: dict[str, threading.Lock] = {}
_summaries_guard = threading.Lock()


def _evict_summaries_locked() -> None:
    """Bound both memo dicts; caller holds _summaries_guard.

    Dropping an unheld lock can race a thread that already grabbed the
    lock object — the worst case is two threads walking the same card
    once, which is benign.
    """
    now = monotonic()
    for key in [k for k, (t, _) in _summaries_cache.items()
                if now - t >= _SUMMARIES_TTL_S]:
        del _summaries_cache[key]
    while len(_summaries_cache) > _SUMMARIES_MAX:
        oldest = min(_summaries_cache, key=lambda k: _summaries_cache[k][0])
        del _summaries_cache[oldest]
    for key in [k for k, lock in _summaries_locks.items()
                if k not in _summaries_cache and not lock.locked()]:
        del _summaries_locks[key]


def fetch_card_summaries(
    card_name: str,
    session: requests.Session | None = None,
) -> list[dict]:
    """Per-printing summaries for an exact card name, briefly memoized.

    Consumed by the variant enrichment (printing resolution) and the
    TCGPlayer ships-to-JP scraper (product-id resolution).
    """
    if session is not None and session is not _SHARED_SESSION:
        return _walk_summaries(card_name, session)

    key = " ".join(card_name.strip().lower().split())
    with _summaries_guard:
        lock = _summaries_locks.setdefault(key, threading.Lock())
    with lock:
        cached = _summaries_cache.get(key)
        if cached is not None and monotonic() - cached[0] < _SUMMARIES_TTL_S:
            return cached[1]
        summaries = _walk_summaries(card_name, _SHARED_SESSION)
        with _summaries_guard:
            _summaries_cache[key] = (monotonic(), summaries)
            _evict_summaries_locked()
        return summaries
