"""Stdlib-backed JSON with the semantics the app relied on from orjson.

orjson was dropped in 1.21.5: 3.13.0, its latest release, carries four
unpatched advisories (CVE-2026-111182 key substitution on hash collisions,
CVE-2026-111186 / CVE-2026-120506 heap overflows in ``dumps``,
CVE-2026-111189 use-after-free in ``loads``), and ``dumps`` served every
JSON response and SSE event. The speed it bought is noise next to the
network-bound scrapers and the DB.

What this keeps from orjson, so callers didn't have to change:

- ``dumps`` is compact (no spaces), writes non-ASCII as UTF-8 rather than
  ``\\uXXXX`` escapes, serialises datetime/date/time (ISO 8601), UUID,
  dataclasses and Enums, and writes NaN/Infinity as ``null`` (stdlib would
  emit the invalid literals ``NaN``/``Infinity``).
- ``loads`` takes ``bytes`` or ``str``, decodes bytes as UTF-8 only, rejects
  ``NaN``/``Infinity`` literals, and raises ``JSONDecodeError`` (a
  ``ValueError``) for every malformed input, invalid UTF-8 included.
"""

from __future__ import annotations

import dataclasses
import enum
import json
import math
import uuid
from datetime import date, datetime, time
from typing import Any

JSONDecodeError = json.JSONDecodeError

_ENCODER = json.JSONEncoder(
    ensure_ascii=False,
    allow_nan=False,
    separators=(",", ":"),
    default=lambda o: _default(o),
)


def _default(o: Any) -> Any:
    if isinstance(o, (datetime, date, time)):
        return o.isoformat()
    if isinstance(o, uuid.UUID):
        return str(o)
    if isinstance(o, enum.Enum):
        return o.value
    if dataclasses.is_dataclass(o) and not isinstance(o, type):
        return {f.name: getattr(o, f.name) for f in dataclasses.fields(o)}
    raise TypeError(f"Type is not JSON serializable: {type(o).__name__}")


def _null_non_finite(o: Any) -> Any:
    if isinstance(o, float):
        return o if math.isfinite(o) else None
    if isinstance(o, dict):
        return {k: _null_non_finite(v) for k, v in o.items()}
    if isinstance(o, (list, tuple)):
        return [_null_non_finite(v) for v in o]
    if dataclasses.is_dataclass(o) and not isinstance(o, type):
        return _null_non_finite(_default(o))
    return o


def dumps(obj: Any) -> str:
    """Compact JSON text. NaN and +/-Infinity become ``null``."""
    try:
        return _ENCODER.encode(obj)
    except ValueError as e:
        # allow_nan=False tripped: a non-finite float somewhere. Rare, so
        # only then pay for the walk that nulls them. Other ValueErrors
        # (circular references) propagate.
        if "Out of range float" not in str(e):
            raise
        return _ENCODER.encode(_null_non_finite(obj))


def _reject_constant(name: str) -> Any:
    raise JSONDecodeError(f"{name} is not valid JSON", name, 0)


def loads(data: bytes | bytearray | memoryview | str) -> Any:
    """Parse JSON from UTF-8 bytes or text."""
    if not isinstance(data, str):
        try:
            data = bytes(data).decode("utf-8")
        except UnicodeDecodeError as e:
            raise JSONDecodeError(f"invalid UTF-8: {e}", "", 0) from e
    return json.loads(data, parse_constant=_reject_constant)
