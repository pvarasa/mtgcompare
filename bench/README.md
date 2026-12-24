# bench/ — Python vs. Go performance comparison

A benchmark harness comparing the Python `/search` endpoint (the
multi-shop fan-out in `mtgcompare.shops.collect_prices`) against a
Go port of the same logic. Both servers parse the same captured HTML
fixtures from `tests/fixtures/`, so we measure framework + parser
overhead, not real-shop network variance.

This directory exists for benchmarking only — nothing here is wired
into the production app.

## Layout

```
bench/
  mock_shops.py            # Tiny HTTP server that serves tests/fixtures/* as 8 shops
  python_app.py            # Flask /search using mtgcompare's parse_* pure functions
  go_port/
    main.go                # net/http server, /search handler, env-driven config
    scrappers/
      scrappers.go         # Record type, Shop registry, Collect() fan-out, HTTP client
      singlestar.go        # \
      tokyomtg.go          #  \
      blackfrog.go         #   \  one file per shop, mirrors
      cardrush.go          #    } mtgcompare/scrappers/<shop>.py
      serra.go             #   /
      mintmall.go          #  /
      enndalgames.go       # /
      hareruya.go          # (lazy-HTML parser only — see "Two-step shops" below)
      scryfall.go          # (single-page parser only)
      *_test.go            # Per-parser tests + Collect() fan-out tests
  run_bench.sh             # hey + RSS sampling harness
  results-c10/             # snapshot: 10-concurrent run
  results-c50/             # snapshot: 50-concurrent run
```

The Go port mirrors `mtgcompare/scrappers/` exactly: one file per shop
with a pure parser plus shop config, shared infrastructure (fan-out,
HTTP client, types) in `scrappers.go`, and a thin HTTP shim in `main.go`.

## Scope

All 8 shops in `mtgcompare.shops._SHOPS` are ported, including
ENNDAL GAMES (disabled in production due to DNS but kept here so the
fan-out width matches).

| Component | Python | Go |
|---|---|---|
| HTTP server | gunicorn (`-w 4 -k gthread --threads 8`) + Flask | `net/http` |
| Fan-out | `ThreadPoolExecutor` (9 workers) | goroutine-per-shop, channel join |
| HTML parsing | BeautifulSoup with `html.parser` | `goquery` (on `golang.org/x/net/html`) |
| EUC-JP decoding | `bytes.decode('euc-jp')` | `golang.org/x/text/encoding/japanese` |
| JSON parsing (Scryfall) | `requests.Response.json()` | `encoding/json` |

JSON output of both `/search` endpoints is identical (verified — 36
records for `card=Force%20of%20Will`, every `(shop, set, price_jpy,
price_usd, condition)` tuple matches).

### Two-step shops

Production Hareruya makes two calls per query (unisearch JSON →
unisearch/lazy HTML). Production Scryfall paginates via `has_more`/
`next_page`. The bench mock collapses each into a single GET serving
the pre-rendered lazy HTML / one JSON page so the fan-out is uniform
across all 8 shops and both apps do one fetch per shop. This means the
bench under-represents Hareruya and Scryfall's real network cost — a
deliberate simplification to keep the comparison apples-to-apples on
parser + framework overhead.

## Running

Prereqs: Python deps in repo's `.venv`; Go ≥ 1.22; `hey` at
`~/go/bin/hey` (install via `go install github.com/rakyll/hey@latest`).

```bash
# Build the Go binary
(cd bench/go_port && go build -o ../goport .)

# Terminal 1 — mock shop server (port 9001)
python3 bench/mock_shops.py

# Terminal 2 — Python /search (port 8001)
PYTHONPATH=. /path/to/.venv/bin/gunicorn -w 4 -k gthread --threads 8 \
  -b 127.0.0.1:8001 bench.python_app:app

# Terminal 3 — Go /search (port 8002)
GOMAXPROCS=4 ./bench/goport

# Terminal 4 — bench (warmup + RSS sampling + hey)
CONCURRENCY=10 DURATION=20s bash bench/run_bench.sh
```

Tunables (env vars):

| Var | Default | Effect |
|---|---|---|
| `CONCURRENCY` | `50` | `hey -c` |
| `DURATION` | `30s` | `hey -z` |
| `HEY` | `~/go/bin/hey` | path to the hey binary |
| `MOCK_URL` | `http://127.0.0.1:9001` | base URL the apps point at (honored by both) |
| `FX_JPY_PER_USD` | `150.0` | hard-coded FX for price conversion |
| `LISTEN_ADDR` | `127.0.0.1:8002` | Go server bind |

## Running the Go tests

```bash
(cd bench/go_port && go test ./scrappers/...)
# coverage
(cd bench/go_port && go test -cover ./scrappers/...)
```

There are 50+ tests covering each parser (happy path against the live
fixture, case-insensitivity, non-matching cards, the key filter rules:
foil, non-English, sold-out, variants, condition grades, strike-through
prices) plus the `Collect` fan-out (success against all 8 shops, one-shop-
failure isolation, empty input). Coverage on `scrappers/` is ~87%;
uncovered lines are network-error paths inside `fetch` that aren't worth
mocking for a bench harness.

## Results (reference run)

Same-host, loopback, no artificial latency. See `results-c10/` and
`results-c50/` for the raw `hey` output and RSS samples.

### c=10 (sustained, no overload)

| Metric | Python | Go | Go advantage |
|---|---:|---:|---:|
| req/s | 1.66 | 9.43 | 5.7× |
| p50 latency | 7.09 s | 1.03 s | 6.9× |
| p95 latency | 7.82 s | 1.49 s | 5.3× |
| p99 latency | (incomplete) | 4.41 s | — |
| RSS peak | 1318 MiB | 85 MiB | 15.5× |
| RSS mean | 1234 MiB | 42 MiB | 30× |

### c=50 (overload)

| Metric | Python | Go |
|---|---:|---:|
| req/s | 2.50 | 28.76 |
| p50 latency | (97/100 requests timed out at 20s) | 1.19 s |
| p95 latency | — | 2.48 s |
| p99 latency | — | 8.37 s |
| RSS peak | 2487 MiB | 474 MiB |

At c=50 the Python server is fully saturated: 97 of 100 requests
exceed `hey`'s 20 s default timeout and only 3 successful responses
come back during the 30 s window. Go serves 28.8 req/s comfortably
on the same load.

### Where the delta comes from

1. **Parser cost dominates.** With 8 shops in the fan-out, each request
   parses ~6 MB of HTML across the fixtures (Serra alone is 2.3 MB).
   BeautifulSoup with `html.parser` is the slow path; `goquery` does
   the same work in a fraction of the time.
2. **Memory.** Each gunicorn worker loads BS4 + Flask + all 8 parser
   modules; with 4 workers this lands at >1 GiB at idle and 2.5 GiB
   under c=50 load. Go is a single process, single GC.
3. **Fan-out.** Goroutines per shop are essentially free; thread-pool
   queueing in Python compounds the per-request parser cost into much
   worse tail latencies once concurrency exceeds the thread budget.

### Caveats

- One representative card, single fixture per shop, loopback network.
- Hareruya and Scryfall mocked as single-step (see "Two-step shops").
- Most of the per-request parser cost is BeautifulSoup with
  `html.parser`. A significant fraction would likely close by swapping
  the Python side to `lxml` — worth measuring before treating these
  numbers as a case for a full Go rewrite.
- The framework gap (gunicorn vs `net/http`) is real but secondary
  given the parser cost dominates.
