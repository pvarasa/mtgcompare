# mtgcompare

[![Latest Release](https://img.shields.io/github/v/release/pvarasa/mtgcompare?label=download)](https://github.com/pvarasa/mtgcompare/releases/latest)
[![Build](https://github.com/pvarasa/mtgcompare/actions/workflows/release.yml/badge.svg)](https://github.com/pvarasa/mtgcompare/actions/workflows/release.yml)

Compare *Magic: The Gathering* card prices across Japanese and US shops, track your collection, and estimate decklist costs. Runs as a local desktop app on Windows/macOS or as a self-hosted server with PostgreSQL.

**New to the app?** Read the illustrated [user manual](docs/user-manual.md).

---

## Download & run (Windows)

1. Go to the [latest release](https://github.com/pvarasa/mtgcompare/releases/latest) and download `mtgcompare-windows.zip`.
2. Extract the zip anywhere (Desktop, Documents, etc.).
3. Double-click **`mtgcompare.exe`**.
4. Your browser opens automatically at `http://127.0.0.1:5000`.
5. A tray icon appears — right-click it to reopen the browser or quit.

Your inventory is stored in `%APPDATA%\mtgcompare\inventory.db` and survives app updates.

> **Windows SmartScreen warning:** because the exe is unsigned you may see a blue "Windows protected your PC" dialog. Click **More info → Run anyway** to proceed.

---

## Download & run (macOS)

> **Requires Apple Silicon (M1 or later).** The pre-built app is compiled for arm64 and will not run on Intel Macs.

1. Go to the [latest release](https://github.com/pvarasa/mtgcompare/releases/latest) and download `mtgcompare-macos.zip`.
2. Extract the zip — you get **`MTG Compare.app`**.
3. Drag it to `/Applications` (optional but recommended).
4. **First launch only:** because the app is unsigned, macOS will block it. Right-click (or Control-click) the app icon and choose **Open**, then click **Open** again in the dialog.
5. Your browser opens automatically at `http://127.0.0.1:5000`.
6. A menu-bar icon appears — click it to reopen the browser or quit.

Your inventory is stored in `~/Library/Application Support/mtgcompare/inventory.db` and survives app updates.

---

## Features

### Price search
- **Single card** — search by name across all shops in parallel; the cheapest result is highlighted. A cold search shows what the shops found within ~3 s, and the slower shops' rows join the table as they answer (Nukenin takes ~14 s); already-searched cards return from a 24 h DB cache in ~10–200 ms.
- **Decklist** — paste a list in `1 Sol Ring`, `4x Force of Will (ALL)`, or `1 Rhystic Study (C21) 79` format (max 100 cards per search); the app finds the best price per card and shows a per-shop spending breakdown.
- **Shipping-aware sorting** — enable per-shop shipping estimates to sort and total by true landed cost.
- **Use inventory** — check this on a decklist search and already-owned copies are deducted automatically; only the remaining quantity is priced.

### Inventory
- Add cards one at a time (Scryfall autocomplete for name and set), paste a decklist, open a Commander precon or Secret Lair (every card at its exact printing, priced at today's market price), or import a Deckbox/CardCastle CSV.
- Filter by name (substring match), set, condition or purchase price; sort by any column header; paginated for fast loads on large collections.
- Page-scoped selection for `Delete selected`, `Export decklist`, `Export CSV`; a "Select all NN matching" banner lets you bulk-delete every row matching the current filter across all pages.
- In server mode, each signed-in user (WorkOS) has their own inventory.

### Market valuation
- Click **Update prices** to download MTGJSON/TCGPlayer price history for your whole collection in one go.
- See total cost basis, total market value, and unrealized PnL per lot and in aggregate (computed across the whole filter, not just the visible page).
- Sort by any column — including derived ones like PnL or market value — and paginate at 25 / 50 / 100 / 200 rows per page.
- Price history charts show daily price movements per card.
- Prices are shared across all users; inventory is per-user.

### Sealed products
- Track booster boxes, packs, Commander precons and Secret Lairs (English or Japanese) separately from your cards, plus a watchlist.
- English lots are valued at TCGPlayer's market price; Japanese lots at the cheapest in-stock Japanese-language offer at Hareruya, SingleStar or Cardshop Serra, with Hareruya's buylist shown alongside.
- **Open** a precon or Secret Lair you hold to add its cards to your inventory.
- Prices refresh daily, with about a year of TCGPlayer history backfilled for each new product.

### Shops covered

| Shop | Market | Data |
|---|---|---|
| Hareruya | 🇯🇵 JP | Price + stock + condition |
| Cardshop Serra | 🇯🇵 JP | Price + stock |
| BLACK FROG | 🇯🇵 JP | Price |
| BIGWEB | 🇯🇵 JP | Price + stock (BIG MAGIC's web shop, via its JSON API) |
| Nukenin (抜忍) | 🇯🇵 JP | Price + stock. Single-card search only: too slow (~14 s a card) for decklists |
| Azumaya (あずまや) | 🇯🇵 JP | Price + stock |
| Card Rush | 🇯🇵 JP | Price + stock |
| MINT MALL | 🇯🇵 JP | Price + stock (multi-tenant marketplace). **Paused** since 2026-10-22 while the site is down for a security review |
| SingleStar | 🇯🇵 JP | Price + stock |
| TokyoMTG | 🇯🇵 JP | Price + stock |
| The Mythic Store | 🇨🇦 CA | Price (in stock / sold out, no count). Ships to Japan |
| TCGPlayer → JP | 🇺🇸 US | Cheapest NM/LP offers that ship to Japan, with the seller's name and their shipping shown on the row; that shipping is added to the sort when *Include shipping* is on (single-card search only) |

Prices are shown in both ¥ and $ using a live FX rate (refreshed every 6 hours). Results are scoped to English printings.

---

## For developers

### Requirements

- Python 3.14+
- [uv](https://github.com/astral-sh/uv)

### Install & run (local / SQLite)

```bash
uv sync
uv run mtgcompare-web      # starts the web UI at http://127.0.0.1:5000
```

Or use the start/stop helpers:

```bash
./scripts/start.sh
./scripts/stop.sh
```

### Run with Docker (PostgreSQL)

```bash
docker compose up
```

Starts the app at `http://localhost:5000` backed by a local PostgreSQL instance. Data is persisted in the `pgdata` Docker volume. There's no WorkOS in this stack: a small nginx proxy in front of the app injects a fixed `X-User-ID: dev` header, standing in for an auth proxy (`TRUST_USER_HEADER=1`).

### Deploy to Kubernetes

The app is a stateless container when `DATABASE_URL` is set. Point it at your PostgreSQL instance and configure the following environment variables:

| Variable | Description |
|---|---|
| `DATABASE_URL` | SQLAlchemy PostgreSQL URL, e.g. `postgresql+psycopg2://user:pass@host/db` |
| `SECRET_KEY` | Flask session secret (required in production) |
| `WORKOS_API_KEY` | WorkOS server-side API key — presence enables the full WorkOS auth flow |
| `WORKOS_CLIENT_ID` | WorkOS workspace client ID |
| `WORKOS_REDIRECT_URI` | OAuth callback URL registered in the WorkOS dashboard |
| `WORKOS_WEBHOOK_SECRET` | Signing secret for HMAC verification on `/webhooks/workos` |
| `TRUST_USER_HEADER` | Set to `1` to trust `USER_ID_HEADER` when the WorkOS env vars are unset. Without WorkOS or this opt-in, PostgreSQL mode refuses to boot |
| `USER_ID_HEADER` | With `TRUST_USER_HEADER=1`: HTTP header carrying the user identity from an upstream auth proxy (default: `X-User-ID`). Requests without it get a 403 |
| `CRON_SECRET` | Bearer token protecting the daily price-refresh endpoint |
| `MTGJSON_CACHE_DIR` | Scratch directory for price import temp files (default: `/tmp/mtgjson`) |

When the WorkOS env vars are set, the app validates a session cookie issued by AuthKit on every non-public request; `/auth/login` redirects to AuthKit, `/auth/callback` exchanges the OAuth code, and `/webhooks/workos` syncs user CRUD events. When they are unset, PostgreSQL mode trusts `USER_ID_HEADER` only with the explicit `TRUST_USER_HEADER=1` opt-in, and SQLite / desktop mode treats the user as `"local"`, so local development and the packaged Windows/macOS apps work without any auth configuration.

**Daily price refresh** is triggered by a `POST /internal/cron/update-prices` request with an `Authorization: Bearer <CRON_SECRET>` header. Wire this up as a K8s CronJob hitting the cluster-internal service URL so it is never exposed externally.

### CLI

```bash
uv run mtgcompare -c "Force of Will"
uv run python -m mtgcompare.compare -f examples/card_list.txt -e prices.json
```

```text
-c, --card CARD       name of the card to search for
-f, --file FILE       file with one card name per line
-e, --export EXPORT   export all results to JSON
```

### Inventory CLI

```bash
uv run python -m mtgcompare.inventory import binder.csv
uv run python -m mtgcompare.inventory import extras.csv --append
uv run python -m mtgcompare.inventory stats
```

### CLI output

```json
{
  "shop": "Hareruya",
  "card": "Force of Will",
  "set": "2XM",
  "number": "51",
  "variant": "",
  "price_jpy": 14800.0,
  "price_usd": 93.79,
  "stock": 3,
  "condition": "NM",
  "link": "https://www.hareruyamtg.com/en/products/detail/..."
}
```

### Testing

```bash
uv run pytest                                              # offline tests (default)
uv run pytest -m canary                                    # live scraper tests — hits real sites
DATABASE_URL=postgresql+psycopg2://... uv run pytest -m pg # PostgreSQL bulk-load tests
uv run --group e2e pytest -m e2e                           # Playwright UI tests
```

### Building the Windows app

```powershell
.\scripts\build.ps1
```

Produces `dist/mtgcompare-windows.zip`. To publish a release, push a `v*` tag:

```bash
git tag vX.Y.Z && git push --tags
```

GitHub Actions builds the Windows and macOS zips, attaches them to the GitHub Release, and publishes the Docker image to GHCR.

### Project layout

```
mtgcompare/
  web.py          Flask layer: routes, middleware, SSE transport
  decklist.py     Decklist pricing domain (parse → deduct → fan-out → totals)
  search.py       Single-card result post-processing (marketplace collapse, shipping sort)
  jobs.py         In-memory background-job registry
  meta.py         Data access for the app_meta key/value table
  jsonutil.py     JSON encode/decode (stdlib, orjson-compatible wire format)
  log_context.py  Per-request log fields (request id, user id)
  utils.py        FX rate lookup + small form-parsing helpers
  pricing/        Market + MTGJSON price-history package
    common.py         shared card-identity helpers, price-store factory, MTGJSON fetch
    import_service.py MTGJSON download, card→UUID mapping, import + daily cron update
    market_service.py the /market computation + price-history series
    history_store.py  PriceHistoryStore (DuckDB-file vs PostgreSQL backends)
    history_import.py MTGJSON price history ETL (DuckDB → DuckDB file or PostgreSQL)
    market_repo.py    data access for market_prices + mtgjson_card_map
    run_log.py        daily price-update run bookkeeping
  scrapers/       Scraper stack
    base.py           MtgScrapper ABC
    html_base.py      HtmlSearchScrapper convention base + shared session/error/JSON/FX helpers
    names.py          multi-face-aware card-name matching shared by the shop parsers
    variants.py       printing-variant tags (borderless, showcase, ...)
    enrich.py         resolves each listing's printing against Scryfall
    ocnk.py           listing parser shared by the ocnk.net shops (Card Rush, SingleStar)
    cache.py          CachedScrapper DB-cache wrapper
    registry.py       shop registry (incl. marketplace flag) + collect_prices()
    <shop>.py         per-shop implementations
  sealed/         Sealed products: MTGJSON catalog, precon decks, TCGPlayer prices,
                  Japanese shop crawlers, /sealed page computation
  inventory.py    Inventory storage + CSV import (per-user scoping)
  auth.py         WorkOS AuthKit Blueprint (auth gate + login/callback/logout/me + webhook)
  db.py           SQLAlchemy engine + schema (SQLite and PostgreSQL backends)
  compare.py      CLI entry point
  launcher.py     Packaged-app entry point (tray icon + browser open)
  templates/      Jinja2 HTML templates
  static/         CSS, JS, images
scripts/          start/stop helpers, desktop builds (build.ps1 / build.sh),
                  dev-push.sh (stg image), probe_shop_volume.py (shop survey)
tests/            Pytest suite
Dockerfile        Multi-stage container build
docker-compose.yml  Local dev stack (app + postgres + header-injecting proxy)
```

### Limitations

- FX is the ECB reference rate (Frankfurter, with open.er-api.com as
  fallback), re-fetched every 6 hours.
- Card matching is case-insensitive exact match — fuzzy matching is not supported.
- TCGPlayer's *market price* (an average of US sales) isn't shown: nobody sells at it to Japan. The **TCGPlayer → JP** shop shows real offers that ship here, but only for single-card search — marketplace per-card shipping doesn't sum into decklist totals.
- Shipping is a per-order flat estimate, not a live checkout quote.
- Tax, import duties, and cross-shop order splitting are not modeled.
- Cached prices age out after 24 h, but FX drift inside that window can introduce 1–2 % error on the USD column. The JPY column is always exactly what the shop charged at scrape time.
- Decklist search is capped at 100 cards per request (sized to fit a Commander deck).
