import json
from pathlib import Path

import pytest

from mtgcompare.scrapers import scryfall
from mtgcompare.scrapers.scryfall import summarize_page

FIXTURES = Path(__file__).resolve().parent / "fixtures"


@pytest.fixture
def fow_page() -> dict:
    return json.loads(
        (FIXTURES / "scryfall_force_of_will.json").read_text(encoding="utf-8")
    )


def test_summaries_include_unpriced_printings_and_product_ids(fow_page):
    # The ships-to-JP scraper consumes summaries directly and needs every
    # printing (priced or not) with its tcgplayer_id surfaced.
    summaries = summarize_page(fow_page, "force of will")
    all_printings = [c for c in fow_page["data"] if c["name"].lower() == "force of will"]
    assert len(summaries) == len(all_printings)
    for s in summaries:
        assert set(s) == {
            "name", "set", "set_name", "number", "variant", "usd", "tcgplayer_id", "link",
        }
        assert s["name"] == "Force of Will" and s["set"] == s["set"].upper()


def test_summaries_match_case_insensitively(fow_page, monkeypatch):
    monkeypatch.setattr(scryfall, "iter_search_pages", lambda name, session: iter([fow_page]))
    upper = scryfall._walk_summaries("FORCE OF WILL", object())
    assert upper and upper == scryfall._walk_summaries("Force of Will", object())


def test_summaries_ignore_non_matching_cards(fow_page):
    assert summarize_page(fow_page, "some other card") == []


def test_summary_fields_from_a_handcrafted_card():
    page = {"data": [{
        "name": "Foo", "set": "bar", "set_name": "Bar Set", "collector_number": "12",
        "prices": {"usd": "50.00", "usd_foil": "100.00"}, "tcgplayer_id": 552336,
        "purchase_uris": {"tcgplayer": "https://tcgplayer.example/foo"},
        "scryfall_uri": "https://scryfall.com/card/bar/12",
    }, {
        "name": "Foo", "set": "baz", "prices": {"usd": None},
        "scryfall_uri": "https://scryfall.com/card/baz/1",
    }]}
    priced, unpriced = summarize_page(page, "foo")
    assert priced == {
        "name": "Foo", "set": "BAR", "set_name": "Bar Set", "number": "12",
        "variant": "", "usd": 50.0, "tcgplayer_id": 552336,
        "link": "https://tcgplayer.example/foo",
    }
    assert unpriced["usd"] is None and unpriced["tcgplayer_id"] is None
    assert unpriced["link"] == "https://scryfall.com/card/baz/1"


def test_walk_concatenates_multiple_pages(monkeypatch):
    pages = [
        {"data": [{"name": "Foo", "set": "a", "prices": {"usd": "1.00"}}], "has_more": True},
        {"data": [{"name": "Foo", "set": "b", "prices": {"usd": "2.00"}}], "has_more": False},
    ]
    monkeypatch.setattr(scryfall, "iter_search_pages", lambda name, session: iter(pages))
    assert [s["set"] for s in scryfall._walk_summaries("Foo", object())] == ["A", "B"]


@pytest.fixture
def clean_memo():
    scryfall._summaries_cache.clear()
    scryfall._summaries_locks.clear()
    yield
    scryfall._summaries_cache.clear()
    scryfall._summaries_locks.clear()


def test_fetch_card_summaries_memoizes_shared_session(monkeypatch, clean_memo):
    """Every shop's enrichment and TCGPlayer → JP resolve the same card per
    search; the memo must collapse that into one Scryfall walk (keyed on
    the normalized name)."""
    calls: list[str] = []
    monkeypatch.setattr(
        scryfall, "_walk_summaries",
        lambda name, session: calls.append(name) or [{"name": name}],
    )
    first = scryfall.fetch_card_summaries("Foo Bar")
    second = scryfall.fetch_card_summaries("  foo   bar ")
    assert first == second == [{"name": "Foo Bar"}]
    assert calls == ["Foo Bar"]


def test_fetch_card_summaries_custom_session_bypasses_memo(monkeypatch, clean_memo):
    """Injected sessions (tests, error-path probes) must never read or
    populate the shared memo."""
    calls: list[str] = []
    monkeypatch.setattr(
        scryfall, "_walk_summaries",
        lambda name, session: calls.append(name) or [],
    )
    sentinel_session = object()
    scryfall.fetch_card_summaries("Foo", sentinel_session)
    scryfall.fetch_card_summaries("Foo", sentinel_session)
    assert calls == ["Foo", "Foo"]
    assert scryfall._summaries_cache == {}


def test_summaries_match_a_single_face_of_multi_face_cards():
    # Scryfall names DFC/MDFC/split/adventure cards "Front // Back", and
    # `!"Front"` returns them; a decklist line naming one face must match.
    page = {"data": [
        {"name": "Bonecrusher Giant // Stomp", "set": "eld",
         "prices": {"usd": "0.50"}, "tcgplayer_id": 1},
        {"name": "Bonecrusher Giantess", "set": "xxx",
         "prices": {"usd": "9.00"}, "tcgplayer_id": 2},
    ]}
    for target in ("bonecrusher giant", "stomp", "bonecrusher giant // stomp"):
        names = [s["name"] for s in summarize_page(page, target)]
        assert names == ["Bonecrusher Giant // Stomp"], target
