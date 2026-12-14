"""jsonutil keeps the wire format the app had under orjson."""

import enum
import json
import uuid
from dataclasses import dataclass
from datetime import UTC, date, datetime

import pytest

from mtgcompare import jsonutil


class Color(enum.Enum):
    BLUE = "U"


@dataclass
class Row:
    name: str
    price: float


def test_dumps_compact_and_utf8():
    assert jsonutil.dumps({"a": [1, 2], "b": "稲妻"}) == '{"a":[1,2],"b":"稲妻"}'


def test_dumps_extended_types():
    u = uuid.UUID("12345678-1234-5678-1234-567812345678")
    out = jsonutil.dumps(
        {
            "dt": datetime(2026, 12, 14, 1, 2, 3, tzinfo=UTC),
            "naive": datetime(2026, 12, 14, 1, 2, 3, 500),
            "d": date(2026, 12, 14),
            "u": u,
            "e": Color.BLUE,
            "row": Row("Bolt", 1.5),
        }
    )
    assert json.loads(out) == {
        "dt": "2026-12-14T01:02:03+00:00",
        "naive": "2026-12-14T01:02:03.000500",
        "d": "2026-12-14",
        "u": str(u),
        "e": "U",
        "row": {"name": "Bolt", "price": 1.5},
    }


def test_dumps_non_finite_floats_become_null():
    out = jsonutil.dumps({"p": float("nan"), "q": [float("inf"), 2.0], "r": Row("x", float("-inf"))})
    assert out == '{"p":null,"q":[null,2.0],"r":{"name":"x","price":null}}'


def test_dumps_unknown_type_raises_typeerror():
    with pytest.raises(TypeError):
        jsonutil.dumps({"s": {1, 2}})


def test_dumps_circular_reference_is_not_swallowed():
    a: list = []
    a.append(a)
    with pytest.raises(ValueError, match="Circular"):
        jsonutil.dumps(a)


def test_loads_bytes_and_str():
    assert jsonutil.loads(b'{"a": "\xe7\xa8\xb2"}') == {"a": "稲"}
    assert jsonutil.loads('{"a": 1}') == {"a": 1}
    assert jsonutil.loads(bytearray(b"[1]")) == [1]


@pytest.mark.parametrize("bad", [b"\xff\xfe{}", b"{", b"[NaN]", b"[Infinity]", "", b""])
def test_loads_failures_are_jsondecodeerror(bad):
    with pytest.raises(jsonutil.JSONDecodeError):
        jsonutil.loads(bad)


def test_flask_provider_uses_jsonutil():
    from mtgcompare.web import app

    with app.app_context():
        resp = app.json.response({"p": float("nan"), "n": "稲妻"})
    assert resp.get_data(as_text=True) == '{"p":null,"n":"稲妻"}'
    assert resp.mimetype == "application/json"
