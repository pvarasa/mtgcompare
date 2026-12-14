# CLAUDE.md

Repo-specific guidance for coding sessions.

## Layout

- `mtgcompare/`
  Main application package.
- `mtgcompare/web.py`
  Flask layer only: routes, middleware, SSE transport (the
  `text/event-stream` response + keepalive + per-user in-flight cap), and
  config/bootstrap. Domain logic lives in the modules below — handlers parse
  the request, call a domain/service function, then render. Keeps a few thin
  wrappers that inject web-layer state (`_get_fx`, `collect_prices`, the
  inventory map) into the otherwise Flask-free domain functions.
- `mtgcompare/decklist.py`
  Decklist pricing domain (Flask-free): parse → strip basics → consolidate
  → deduct inventory → per-card×shop fan-out → row/shop-total building. Also
  owns the SSE event production (`produce_decklist_events` + the `_emit_*` /
  `_run_fanout` helpers): the route hands it a queue + the pre-loaded row
  template + injected `collect`/`logger`, and it pushes `(event_type,
  payload)` tuples back for the route to frame.
- `mtgcompare/search.py`
  Single-card search result post-processing (Flask-free): collapse each
  marketplace shop's offers to the active sort mode's winner
  (`collapse_marketplace_offers`) and the include-shipping landed-total sort
  (`apply_shipping`).
- `mtgcompare/jobs.py`
  In-memory registry for background import/price-update jobs (`init` /
  `update` / `get` / `find_running`), guarded by a lock. Used by the
  download, sealed-refresh and cron routes; not persisted.
- `mtgcompare/pricing/`
  Market + MTGJSON price-history package. The logic is split across three
  modules sharing a small `common` core; `pricing/__init__.py` re-exports
  all of their public APIs so callers use `pricing.<name>`.
  - `common.py` — shared by both halves: card-identity helpers
    (`normalize_set_code`, `is_foil`), the MTGJSON cache dir / DuckDB path,
    the `price_store()` factory + read wrappers, and the inventory-lot →
    `mtgjson_card_map` lookups.
  - `import_service.py` — the write side: MTGJSON set-file download,
    inventory-lot→UUID mapping, the import pipeline, and the daily cron
    price update.
  - `market_service.py` — the read side: the `/market` render computation
    (`compute_market_ctx` + price/PnL projection + summary + pagination),
    its process-wide caches, and the per-card / whole-portfolio history
    series.
  - `history_store.py` — `PriceHistoryStore` with two backends
    (`PostgresPriceStore`, `DuckDbPriceStore`) and `get_store()`, the single
    place the local-DuckDB-vs-Postgres branch lives.
  - `history_import.py` — MTGJSON ETL (XZ → NDJSON → DuckDB → DuckDB file or
    PostgreSQL). Pure functions taking an engine/path.
  - `market_repo.py` — data access for `market_prices` + `mtgjson_card_map`.
  - `run_log.py` — bookkeeping for daily price-update runs (`price_update_runs`).
- `mtgcompare/scrapers/`
  Scraper stack. `base.py` (the `MtgScrapper` ABC), `html_base.py`
  (`HtmlSearchScrapper` convention base, plus the shared `make_session` /
  `raise_for_response` / `decode_json_response` helpers the JSON scrapers
  also use, and the `to_usd` / `to_jpy` FX conversion helpers every shop
  builds records with; it also follows result pages via `PAGE_PARAM` /
  `MAX_PAGES` and retries a `Front // Back` name with its front face),
  `names.py` (`matched_name`: multi-face-aware listing-name matching every
  shop parser uses — compare faces, never raw strings, because Scryfall /
  the autocomplete send `Front // Back` and each shop renders it
  differently), `ocnk.py` (listing cells of the ocnk.net shop template,
  shared by Card Rush, SingleStar and the sealed SingleStar crawl),
  `cache.py` (`CachedScrapper` DB-cache wrapper),
  `mythic.py` (The Mythic Store, Canada, CAD: Shopify Storefront GraphQL
  with the store's public page token, not HTML. Its pages / `.js` / `/search`
  429 scripts for 30+ minutes; GraphQL didn't. Concurrent lookups that arrive
  within 0.25 s are merged into one aliased request, so a decklist costs it
  a few requests, not one per card),
  `bigweb.py` (BIGWEB / BIG MAGIC, JP: the `api.bigweb.co.jp/products`
  JSON API its own app reads — the `mtg.bigweb.co.jp` storefront is behind
  a Cloudflare challenge, the API isn't, from Japan or the Helsinki
  cluster. Filters English + non-foil NM server-side; split cards are
  queried as `Fire+Ice`, as at Nukenin and Azumaya: `SPLIT_JOINER`),
  `nukenin.py` (EC-CUBE 4; condition/price/stock come from the page's
  `eccube.productsClassCategories` JSON, not the HTML. Slow: ~14 s a search
  from the cluster, so capped at 4 requests in flight and kept out of
  decklist pricing: `decklists=False` in the registry),
  `azumaya.py` (EC-CUBE 3; listings carry no set, so each English NM match
  costs one product-page fetch for its code (`DMR-0050E`) and categories,
  remembered per process by product id),
  `registry.py` (the `Shop` NamedTuple registry incl. the `marketplace`
  flag + parallel `collect_prices()` fan-out), and one module per shop.
- `mtgcompare/sealed/`
  Sealed-product (booster box / pack / precon / Secret Lair) tracking,
  Flask-free. `catalog.py` (MTGJSON `SetList.json` `sealedProduct` →
  catalog rows, deck products linked to `DeckList.json` deck files),
  `decks.py` (MTGJSON deck files → inventory card records, for opening a
  precon), `tcgplayer.py`
  (market price + history endpoints keyed by TCGPlayer product id, pure
  parsers + `TcgSealedClient`), `repo.py` (data access for the `sealed_*`
  tables), `jp_titles.py` (pure parsing of Japanese shop titles + catalog
  matching), `jp_shops.py` (Hareruya / SingleStar / Cardshop Serra sealed
  crawlers, the Hareruya buylist crawler, and cheapest-offer selection), `service.py` (catalog/price refresh, backfill,
  `/sealed` page computation, precon preview + `add_precon_cards`).
- `mtgcompare/meta.py`
  Data access for the `app_meta` key/value table (price-import and sealed
  bookkeeping).
- `mtgcompare/inventory.py`
  Inventory storage and inventory CLI. All public functions accept a `user_id` parameter.
- `mtgcompare/compare.py`
  CLI price comparison entry point.
- `mtgcompare/launcher.py`
  Packaged-app entry point: starts Flask in a daemon thread, opens the browser, runs the system-tray icon loop.
- `mtgcompare/db.py`
  SQLAlchemy engine, schema, and DB path resolution. Supports SQLite (local) and PostgreSQL (remote) via `DATABASE_URL`.
- `mtgcompare/auth.py`
  WorkOS AuthKit integration. Exposes the `auth.bp` Flask Blueprint (login/callback/logout/me + `/webhooks/workos`), the `before_app_request` auth gate, and pure helpers (`verify_access_token`, `verify_webhook`, etc.). Inert when `WORKOS_API_KEY`/`WORKOS_CLIENT_ID`/`WORKOS_REDIRECT_URI` are unset.
- `mtgcompare/templates/`, `mtgcompare/static/`
  Flask templates and browser assets. **No inline JavaScript**: the CSP is
  `script-src 'self'`, so every script is a file in `static/` (page scripts
  are `<page>-page.js` / `market-*.js`). Server values reach them through a
  non-executable `<script type="application/json" id="…-config">` block
  read with `JSON.parse`. `static/common.js` (loaded by `base.html`) wires
  `form[data-confirm]` and `[data-action=back]` instead of inline handlers;
  `static/jobs.js` (`window.mtgcompare.runJob`) starts and polls a
  background job. `tests/e2e/test_csp.py` fails on any CSP violation.
- `scripts/`
  Start/stop helpers for local development; `build.ps1` for packaging.
- `Dockerfile`, `.dockerignore`, `docker-compose.yml`
  Container build and local dev stack (app + postgres).

## Import conventions

- Use package-relative imports inside `mtgcompare/`.
- Use `mtgcompare...` imports from tests and external entry points.
- Keep parser functions pure and keep network I/O in scraper classes.

## Runtime paths

- In development: `logging.conf`, `inventory.db`, `app.log`, `app.err.log`, and `app.pid` live at repo root. Resolve them relative to repo root, not the package directory.
- When frozen (PyInstaller): `inventory.db` and `app.log` go to `%APPDATA%\mtgcompare\`; `logging.conf` is bundled alongside the exe and found via `__file__`-relative resolution as normal.
- In Docker/PostgreSQL mode: `inventory.db` is not used; `MTGJSON_CACHE_DIR` (default `/tmp/mtgjson`) holds ephemeral XZ/NDJSON/CSV scratch files during price imports.

## Environment variables

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | _(absent)_ | SQLAlchemy URL; absent → local SQLite, set → PostgreSQL |
| `SECRET_KEY` | `mtgcompare-local-dev` | Flask session secret; must be set in production |
| `WORKOS_API_KEY` | _(absent)_ | WorkOS server-side API key. Presence enables the full WorkOS auth flow. |
| `WORKOS_CLIENT_ID` | _(absent)_ | WorkOS workspace client ID; required alongside `WORKOS_API_KEY` |
| `WORKOS_REDIRECT_URI` | _(absent)_ | OAuth callback URL registered in the WorkOS dashboard, e.g. `https://mtg.vpablo.dev/auth/callback` |
| `WORKOS_WEBHOOK_SECRET` | _(absent)_ | Signing secret for `/webhooks/workos` HMAC verification |
| `USER_ID_HEADER` | `X-User-ID` | Header-trust fallback (needs `TRUST_USER_HEADER=1`): HTTP header carrying user UID when WorkOS is disabled but Postgres is enabled; a request without it gets 403 |
| `USER_DISPLAY_HEADER` | _(empty)_ | Same fallback path: header for display name; falls back to `USER_ID_HEADER` value if unset |
| `CRON_SECRET` | _(empty)_ | Bearer token protecting `/internal/cron/update-prices`; if empty, no auth check |
| `MTGJSON_CACHE_DIR` | `/tmp/mtgjson` | Scratch directory for price import temp files (PostgreSQL mode only) |
| `TRUST_USER_HEADER` | _(absent)_ | Set to `1` to opt into the `USER_ID_HEADER` fallback path (Postgres + non-WorkOS, e.g. loadtest sidecar or docker-compose dev) |
| `MARKET_CACHE_TTL` | `60` | TTL (s) for the in-memory `/market` per-request render cache; set to `0` to disable |
| `MTGCOMPARE_CACHE_ENABLED` | `1` | Toggle the shop-listings query cache (`shop_listings` table); set to `0`/`false` to disable |
| `MTGCOMPARE_CACHE_TTL_HOURS` | `24` | TTL (h) for cached shop listing rows |
| `MTGCOMPARE_DECKLIST_FAN_OUT_WORKERS` | `12` | Thread-pool size for the per-card × per-shop fan-out during decklist pricing |
| `MTGCOMPARE_SHOP_QUERY_TIMEOUT_S` | `30` | Per-shop wall-clock cap (s) for a card (single-card search and decklist pricing); shops that miss it are reported as timed out |
| `MTGCOMPARE_SEARCH_FIRST_PAINT_S` | `3` | Single-card search renders after this many seconds (or once every shop answered); slower shops stream their rows into the same response |
| `DB_POOL_SIZE` | `5` | SQLAlchemy connection pool size (PostgreSQL mode) |
| `DB_POOL_OVERFLOW` | `10` | SQLAlchemy connection pool overflow capacity (PostgreSQL mode) |

## Database backends

`db.IS_POSTGRES` is `True` when `DATABASE_URL` is set. Both backends share the same SQLAlchemy API:

- `db.get_conn()` — context manager yielding a SQLAlchemy connection (auto-commits on exit).
- `db.upsert(conn, table, conflict_cols, rows)` — dialect-aware upsert (`INSERT OR REPLACE` on SQLite, `ON CONFLICT DO UPDATE` on PostgreSQL).
- `db.init_schema()` — creates all tables if absent and runs `_migrate()` to add columns missing from older schemas.

Raw SQL is kept out of `web.py`: each table is reached through a data-access module — `inventory`, `pricing.run_log`, `pricing.market_repo` (`market_prices` + `mtgjson_card_map`), `meta` (`app_meta`) — or, for price history, through `pricing.history_store.PriceHistoryStore`. New queries belong in those modules, not inline in routes.

When adding inventory fields, update `mtgcompare/db.py` (Table definition + `_migrate`), `mtgcompare/inventory.py` (`_INSERT_SQL` and `_dict()`), together.

## Inventory invariants

- `inventory.db` is local state and must remain gitignored.
- One inventory row is one lot, not one printing.
- Every row has a `user_id` (TEXT, not a FK). In local SQLite mode `user_id` defaults to `"local"`.
- `inv.list_all(user_id)` and `inv.stats(user_id)` are scoped to the given user.
- `inv.list_all_global()` returns all users' rows; use this for shared operations like price downloads.
- CSV import is replace-by-default and scoped to the requesting user (only that user's rows are deleted).
- Single-card add and decklist add are append-only.

## User identity

Three modes, in priority order, all funnelled through `web._get_user_id()`:

1. **WorkOS active** (production). The `WORKOS_API_KEY` / `WORKOS_CLIENT_ID` / `WORKOS_REDIRECT_URI` env vars are all set. The `auth.bp` Blueprint registers a `before_app_request` gate that validates the access-token JWT cookie against WorkOS's JWKS, transparently refreshes it via the refresh-token cookie when expired, and populates `g.user_id` (= JWT `sub`) plus `g.user` (email + names sourced from the local `users` table — access-token JWTs only carry `sub`/`sid`). The `users` table is upserted on login and via `/webhooks/workos` (`user.created` / `user.updated` / `user.deleted`).
2. **PostgreSQL without WorkOS** (docker-compose dev, loadtest). Trusts `USER_ID_HEADER`, only with `TRUST_USER_HEADER=1` (boot fails otherwise); a request without the header gets 403. The `users` table exists but is unused on this path.
3. **SQLite** (desktop / local dev). Always `"local"`. No middleware, no users table use.

The `users` table is keyed on `workos_user_id`; inventory rows continue to key on the same TEXT `user_id` column they always have, so the same SQLAlchemy code works across all three modes.

## Decklist preview UI

- `Resolve & preview` must run before `Add to inventory` becomes enabled.
- Resolved preview rows default the date field to today.
- The preview `Set` field is editable as a 3-character set code only.
- Inventory filtering is server-side: name (substring), set (dropdown of sets the user owns), condition (dropdown), and `price_bought` mode + value. Filters round-trip through `paginatedtable.js` as `?partial=tbody` fetches.
- The **Precon / Secret Lair** add mode reuses the same preview (one
  `createPreview` controller per mode in `static/inventoryadd.js`): search
  openable sealed products (`GET /sealed/precons/search`), load their cards
  (`GET /sealed/precons/<uuid>/cards`, basics skipped by default, sideboard
  opt-in), commit through `/inventory/add-bulk` with a `precon` object.
  `price_bought` is prefilled with each card's latest MTGJSON price
  (blank when there's no history; editable). See "Opening precons" below.
- Decklist search on the main Search page is separate from inventory add: it prices pasted lists across shops and shows per-shop shipping-aware totals.

## Search and market behavior

- The Search page supports both single-card search and decklist search.
- Single-card search can optionally include per-shop shipping overrides in sort order.
- **Single-card search streams.** `index()` starts a `registry.PriceFanout`,
  renders the page with what answered within `SEARCH_FIRST_PAINT_S`, and if
  shops are still running returns a streamed response: the rendered page up
  to `</body>`, then one `_late_rows.html` `<template data-late>` per shop as
  it answers (its rows + the filter controls recomputed over every row), a
  `_late_done.html` with any timeouts, then `</body></html>`.
  `static/lateresults.js` moves each template's rows into the table at their
  `data-sort` position and calls `window.mtgcompare.resultFilters`. One
  response, not a follow-up request, because the fetch lives in the process
  that started it (2 replicas × 2 workers). So the index page's scripts are
  not `defer` (deferred scripts wait for the stream to end), and rows /
  controls are shared macros in `_results.html`. Tests stub shops under the
  real fan-out with the `fake_shops` fixture (`tests/conftest.py`).
- TCGPlayer appears as one shop, **TCGPlayer → JP**
  (`scrapers/tcgplayer.py`, the cheapest NM/LP English offers that ship to
  Japan via the undocumented `mp-search-api` listings endpoint — the scraper
  emits/caches up to two offers per printing, cheapest by item price and
  cheapest by landed total, and `search.collapse_marketplace_offers` renders
  only the active sort mode's winner so the shipping-off view never reflects
  shipping). `price_jpy` is the item price like every other shop; the offer's
  own seller shipping rides along as `ship_jpy` (persisted in
  `shop_listings.ship_jpy`).
  **Honesty rule:** every price row is an offer the user can find at that
  price. Until v1.22 a **TCGPlayer market** row (Scryfall's `prices.usd`,
  the average of US sales) was shown labelled "reference"; it read as
  confusing next to real offers and was removed along with the
  `reference` registry flag, so the "cheapest" badge is simply the first
  visible row (template + `static/resultfilters.js`). Don't bring back a
  price nobody sells at. TCGPlayer → JP
  rows name the seller (`seller`, persisted in `shop_listings.seller`; a
  cached offer without it is stale) and always show their shipping,
  because TCGPlayer's buy box features a different listing (cheapest
  landed, often a Direct seller) than our cheapest-item offer.
  It and the variant enrichment resolve printings through the same memoized
  Scryfall lookup (`scryfall.fetch_card_summaries`, not a shop itself; the
  canary `test_scryfall_printing_lookup` watches it) so one search costs one
  Scryfall pagination.
- The `marketplace` flag in `registry._SHOPS` (derived set: `MARKETPLACE_SHOPS`)
  marks shops whose records carry per-offer `ship_jpy`. Consequences, all
  driven from that one flag: decklist pricing skips them
  (`decklist.effective_search_shops`), `_shipping_config` never renders an
  editable shipping override for them, the include-shipping sort
  (`search.apply_shipping`) uses each row's own `ship_jpy` instead of a flat
  estimate, and the decklist form hides their shop-filter checkbox via the
  `marketplace_shops` Jinja global.
- **Printing variants.** Every shop record carries `variant` (comma-joined
  `scrapers/variants.py` tags; `""` = regular, `None` = the shop can't tell)
  and `number` (normalised collector number). Each parser maps its own
  title markers via `variants.tags_from_markers`; `scrapers/enrich.py`
  (`build_scrapers` wraps shops as `CachedScrapper(EnrichingScrapper(shop))`)
  then resolves the printing against the memoized Scryfall summaries and
  lets Scryfall's tags win, because shops label the same printing
  inconsistently. `shop_listings.variant` stores unknown as `"?"`; a NULL
  means a row written by a pre-variant release (stg and prod share the
  table) and `CachedScrapper` treats it as a miss. The search box accepts
  `set:` / `#number` / `is:<treatment>` / `(SET) number` tokens
  (`search.parse_query`) that only preselect the client-side results
  filters (`static/resultfilters.js`); decklist "(SET) number" narrowing is
  opt-in (`match_printings`).
- Market prices are cached in the `market_prices` table (global, not per-user).
- The Market page does not fetch live prices on GET. Prices are populated via **Update prices** (`POST /market/history/download`), which downloads MTGJSON history and writes the latest price per mapped lot into `market_prices` as a side effect (`pricing.populate_market_prices_from_history`).
- Manual price downloads (that route and `POST /sealed/refresh`) are
  local-app only: `web._manual_price_updates_allowed()` (also the
  `allow_price_update` template global) is false on Postgres, where the
  daily cron does it and the routes answer 403.
- Account deletion (`user.deleted` webhook → `auth.delete_user_data`) must
  purge every per-user table; each module owns a `purge_user(conn, uid)`.
  A new per-user table needs one too.
- There is no separate Scryfall refresh; prices come from MTGJSON/TCGPlayer daily data.
- Market cache keys are `(card_name, normalized set_code, is_foil)`.
- The Market page serves two price-history charts in one modal (shared SVG renderer in `static/pricechart.js`, also used by `/sealed`): **per-card** (the chart button on each row → `GET /market/history`) and **whole-portfolio** (the *Portfolio history* tile in the summary row → `GET /market/history/portfolio`). The portfolio chart values the *current* inventory at every MTGJSON-priced day via a single DB-side weighted `SUM(qty × price_usd) GROUP BY market_date` (`pricing.compute_portfolio_history` → `PriceHistoryStore.portfolio_value_series`, with lots resolved through the set-scoped `pricing.load_card_map_for_inventory`). It is a deliberate simplification: it ignores when lots were bought/sold and does **not** forward-fill MTGJSON blank days (a day with no priced holding shows blank, same as the per-card chart).

## Sealed products

- `/sealed` tracks booster boxes and packs, separately from the card
  inventory: a box has no collector number, foil or condition. Tables:
  `sealed_products` (global catalog), `sealed_lots` (per user, one row per
  lot, with language EN/JP and purchase currency JPY/USD), `sealed_watch`
  (per user), `sealed_prices` (global daily points per product × source ×
  language, stored in the source's own currency).
- **Catalog**: MTGJSON `SetList.json` (~12 MB) carries every set's
  `sealedProduct` with UUID, category/subtype and `tcgplayerProductId`.
  Kept: `booster_box` / `booster_pack`, plus fixed-content products
  (`deck`, `multiple_decks`, `deck_box`, `box_set` minus
  `mtgo_redemption`) that list `contents.deck`. Bundles and kits are left
  out: they are mostly boosters. It is reloaded when it is older than 7
  days (or when `service.CATALOG_VERSION`, bumped whenever the parser
  keeps something new, differs from the stored one), and rows are
  upserted, never deleted, because lots reference them. The same refresh stores a `{SET CODE: name}` map in `app_meta`
  (`mtgjson_set_names`) for deck cards' set names. The Japanese shop
  matching only ever sees the booster rows.
- **Prices**: MTGJSON's AllPrices feed has **no** sealed prices, so they
  come from TCGPlayer by product id. `mpapi…/pricepoints` gives today's
  market price. On first sight of a product (fewer than 2 points),
  `infinite-api…/price/history` is backfilled: `annual` gives 52 weekly
  points, then `month` gives 30 daily ones. All TCGPlayer prices are for
  the English product.
- **Japanese shops** (`sealed/jp_shops.py`): each refresh crawls Hareruya's
  whole sealed listing (two keyword searches through its unisearch JSON API)
  and SingleStar's 未開封BOX category (1427, slow: up to ~50 s per cold
  page). `jp_titles` parses each title into set / booster type / box or
  pack / language and matches the catalog by set + category + subtype.
  Untyped boosters try `draft`, `default`, `jumpstart` and `premium`. Several
  candidates resolve to the shortest name; Japan-only editions win for JP
  listings. Hareruya titles carry set codes (three codes are aliased to
  MTGJSON's). SingleStar titles don't, so they resolve through a Japanese
  set-name → code map learned from Hareruya titles and persisted in
  `app_meta` (`sealed_jp_set_names`), with the hex-encoded image path's set
  code as a fallback. MTGJSON has no Japanese set names. Only in-stock
  offers are recorded (cheapest per product × language, with url + stock),
  for every matched product, not just tracked ones.
- **Cardshop Serra** (`serra`): its Shopify collection feed
  (`collections/sidebar-cat-5/products.json`, 250/page, ~10 pages, paced
  1.5 s; one Retry-After wait on a 429, then the shop fails for the day).
  Priced at the NM variant (SP/MP are damaged boxes); the feed says
  available or not, so `stock` is NULL. Titles carry the English product
  name after ` / `, matched against catalog names with punctuation dropped
  (`jp_titles.match_english_name`); the Japanese booster-type word vetoes a
  disagreeing English match (Serra writes "コレクター・ブースターパック /
  Ikoria … Booster Pack"). Without an English half it falls back to the
  set-name route (plus English set names like "Unstable"). Anything after
  the booster word (cartons, Battle Box) is rejected.
- **Buy prices** (`hareruya_buy`, `jp_shops.BUY_SOURCES`): Hareruya's
  buylist categories 506 (BOX) / 507 (pack), same title shape as its shop,
  so it also teaches the set-name map. Stored in `sealed_prices` like a
  shop, never used for valuation: shown as the holdings **Buylist** column,
  a *Buylist value* summary tile (qty × bid) and a chart series. Hareruya
  bids per printing (WAR first print vs reprint), so the **lowest** bid per
  product × language is kept. Bids older than `SHOP_FRESH_DAYS` are ignored.
- Probed and skipped (2026-11): Card Rush (89 sealed, 0 boxes in stock),
  BLACK FROG (one FIN category, payment-restricted), TokyoMTG (no sealed).
- **Valuation**: EN lots use TCGPlayer. JP lots use the cheapest
  Japanese-language shop offer seen in the last `SHOP_FRESH_DAYS` (7);
  older points mean the product sold out. With no such offer, a JP lot
  falls back to the EN TCGPlayer price and is flagged `reference_mismatch`
  (JP* in the UI). Shop prices are asking prices, not sales.
- **Refresh**: the daily cron runs `sealed.service.run_daily_update()`
  (catalog → TCGPlayer → shops, each shop isolated) after the card update,
  in its own try/except so either can fail alone. In local (SQLite) mode
  only, the page's **Refresh prices** (`POST /sealed/refresh`; hidden and
  403 on the hosted site, where the cron covers it) runs the same thing as
  a `jobs` entry of kind `"sealed"`. `jobs.find_running(kind)` keeps it from
  coalescing with the MTGJSON import; its status is polled through the
  shared `/market/history/download/status`. Adding a lot or watch for an unpriced
  product fetches its prices synchronously (best-effort).
- **Opening precons** (`sealed/decks.py`, `service.add_precon_cards`):
  each deck product's `contents.deck` `{name, set}` refs resolve against
  `DeckList.json` (name + code → `fileName`) into the
  `sealed_products.contents` JSON `{"decks": [fileName], "cards": [bonus
  cards]}`. NULL means not openable (a boosters row, or a deck MTGJSON
  doesn't list, e.g. the Star Trek precons in 2026-11). Both files are
  fetched before anything is written, so a DeckList outage can't null last
  week's contents. Deck files (`decks/<fileName>.json`, ~500 KB) are
  fetched on demand behind an in-process 24 h cache. They are
  `commander` + `mainBoard` + `planes` / `schemes`, optionally `sideBoard`,
  never `displayCommander` (the oversized duplicate) or `tokens`.
  Etched → Foil. On commit, `mtgjson_card_map` rows are written **from the
  server's own deck data, never from the request**: the map is global, so
  a client uuid would let one user mis-price everyone's copies. Edited
  rows (other set or finish) aren't mapped and fall back to the import's
  matching. The new lots are then priced right away from price history
  (best-effort). The sealed page's **Open** link
  (`/inventory?open_lot=<id>`) preloads the precon mode; committing with
  `lot_id` consumes one unit (`repo.consume_lot`) in the same transaction
  as the inventory insert.
- The price-history chart modal is shared with `/market`:
  `templates/_price_chart_modal.html` + `_price_chart_styles.html` +
  `static/pricechart.js` (`window.mtgcompare.priceChart.show({...})`). The
  x axis is date-based so the weekly backfill and daily points plot at true
  spacing. `/sealed/history?series=<source>:<LANG>` picks the series. The
  payload's `series_options` + the caller's `seriesUrl` render a picker, and
  `currency: "JPY"` switches formatting to yen.

## MTGJSON price history

### Local mode (SQLite / DuckDB)

- Price history is stored in `mtgjson/AllPricesHistory.duckdb` (DuckDB, single file).
- Full rebuild: `history_import.rebuild_history_db()` — builds to a `.tmp` file and renames atomically. Only runs once; if the DuckDB already exists the download is skipped.
- Incremental update: `history_import.merge_today_prices()` — upserts today's prices into the existing DuckDB.
- Concurrency: all DuckDB access is serialized via a module-level lock in `pricing/history_store.py` (`DuckDbPriceStore`; reads use `read_only=True`).

### PostgreSQL mode

- Price history is stored in the `price_rows` table: `(uuid UUID, finish TEXT, market_date DATE, price_usd NUMERIC(10,4))` with PRIMARY KEY `(uuid, finish, market_date)`.
- DuckDB is used as an **ephemeral ETL engine only** — no `.duckdb` file is persisted. The pipeline is: XZ → NDJSON → in-memory DuckDB → CSV → PostgreSQL `COPY FROM STDIN`.
- Full rebuild: `history_import.rebuild_history_pg()` — detects empty table and uses direct COPY (fastest path); subsequent runs use temp-table upsert.
- Incremental update: `history_import.merge_today_prices_pg()` — always uses temp-table upsert.
- `pricing.has_price_history()` checks `price_rows` row count instead of DuckDB file existence.
- **Portfolio-query performance** depends on three things together (any one missing → the planner falls back to a seq-scan of the whole ~19M-row table, seconds per query): (1) the covering index `price_rows_covering (uuid, finish, market_date) INCLUDE (price_usd)` in `db.py` — `INCLUDE` keeps `price_usd` in the leaf so the value query is an *index-only* scan; (2) the `WHERE uuid = ANY(:uuids)` predicate in `PostgresPriceStore.portfolio_value_series` (logically redundant with the join, but it's the sargable condition the planner needs to choose the index); (3) `VACUUM (ANALYZE) price_rows` after every rebuild/merge (`_vacuum_analyze_price_rows`) so the visibility map is set — without it the index-only scan still does heap fetches. With all three, a 3000-lot portfolio is ~0.5 s instead of ~7 s.

### Shared

- Both backends are reached through `pricing.history_store.PriceHistoryStore` (`PostgresPriceStore` / `DuckDbPriceStore`), selected once by `pricing.history_store.get_store()`. The orchestration that calls them — `import_mtgjson_history`, `run_daily_price_update`, UUID mapping, `market_prices` population — lives in `pricing/import_service.py`; the price-store factory + read wrappers it shares with the `/market` read path live in `pricing/common.py`.
- Card-to-UUID mapping lives in the `mtgjson_card_map` table (data access via `market_repo`); only sets with unmapped lots are reprocessed.
- The `/market/history/download` route uses `inv.list_all_global()` so all users' cards get mapped and priced; the work runs in `pricing.import_mtgjson_history()`.

## Daily price refresh (production)

- Endpoint: `POST /internal/cron/update-prices` — protected by `Authorization: Bearer <CRON_SECRET>`.
- Downloads `AllPricesToday.json.xz`, merges into price history, refreshes `market_prices`.
- Intended caller: a K8s CronJob in the infra repo hitting the cluster-internal service URL (never exposed externally).
- Job status is trackable via `GET /market/history/download/status?job_id=<id>`.

## Docker

- `Dockerfile`: multi-stage build — `uv` installs deps in a builder stage, `python:3.14-slim` is the runtime.
- `docker-compose.yml`: local dev stack with app + `postgres:18-alpine` + an nginx proxy that injects `X-User-ID: dev` (the app runs with `TRUST_USER_HEADER=1`). Start with `docker compose up`, open http://localhost:5000.
- The app is stateless when `DATABASE_URL` is set; no volumes needed for the app container.

## Scripts

- Use `scripts/start.sh`, `scripts/stop.sh`, `scripts/start.ps1`, and `scripts/stop.ps1`.
- On Windows, the shell scripts delegate to the PowerShell scripts.
- The scripts should start the app via `python -m mtgcompare.web`.
- `scripts/dev-push.sh` is the fast-iteration path for the stg deployment
  (see below). Skips the GitHub release pipeline entirely.

## Dev / staging deployment

- **URL**: https://mtg-stg.vpablo.dev. Behind the Cloudflare Access
  admin perimeter (terraform config: `apps.mtgcompare_stg` in
  `../server_admin/terraform/cloudflare/variables.tf`) so only the
  admin-group emails reach the cluster.
- **Image**: the committed manifest pins the current prod release by
  digest; `scripts/dev-push.sh` pushes the floating `:dev` tag and
  `kubectl set image`s stg onto it (`imagePullPolicy: Always`). No GitHub
  release pipeline. Re-applying the manifest puts stg back on the release. The deployment manifest lives at
  `../server_admin/k8s/apps/mtgcompare-stg/02-deployment.yml`.
- **Database**: same Postgres as prod. Same `mtgcompare-secret` and
  `mtgcompare-workos` secrets — so the WorkOS identity (and therefore
  inventory ownership) is identical between stg and prod. Stg is
  literally "prod with your latest local code, running on a different
  hostname behind a stricter gate."
- **Workflow**:
  ```sh
  # Make local changes, then:
  ./scripts/dev-push.sh
  # → ~30 s build + ~10 s push + ~10 s rollout
  # → https://mtg-stg.vpablo.dev now runs your code
  ```
  Without a local Docker engine, build in CI instead (commit + push
  first; the ref must be a branch, tag or full SHA):
  ```sh
  gh workflow run dev-image.yml -f ref=master
  # pushes :dev and :dev-<12-char sha>; then
  kubectl -n apps set image deploy/mtgcompare-stg mtgcompare=ghcr.io/pvarasa/mtgcompare:dev-<sha>
  ```
- **First-time setup**:
  1. Docker engine reachable from this shell (`docker info` works).
  2. GHCR push login: `echo $GHCR_PAT | docker login ghcr.io -u pvarasa --password-stdin`
     (PAT needs `write:packages`).
  3. WorkOS dashboard: register `https://mtg-stg.vpablo.dev/auth/callback`
     as an allowed redirect URI alongside the prod one. One-time.
  4. From server_admin: apply the terraform + the k8s manifests
     (see `../server_admin/k8s/apps/mtgcompare-stg/`).

## Packaging (Windows desktop app)

- Entry point: `mtgcompare/launcher.py` — starts Flask in a daemon thread, opens the browser, runs a system-tray icon loop.
- Build locally: `.\scripts\build.ps1` (installs PyInstaller + desktop deps, runs tests, produces `dist/mtgcompare-windows.zip`).
- Release: push a `v*` tag; GitHub Actions builds and attaches the zip to the GitHub Release automatically.
- User data (`inventory.db`, `app.log`) goes to `%APPDATA%\mtgcompare\` when running frozen so it survives app updates.
- Desktop deps (`pystray`, `pillow`) live in the `desktop` dependency group — not installed by default with `uv sync`.

## Testing

- `uv run pytest`
  Offline tests (SQLite mode).
- `uv run pytest -m canary`
  Live smoke-tests that hit each real shop endpoint and check for HTML/API drift.
- `DATABASE_URL=postgresql+psycopg2://... uv run pytest -m pg`
  PostgreSQL-specific tests (require a real Postgres instance).
- `uv run --group e2e pytest -m e2e`
  Playwright browser tests for inventory/market UI. First-time setup:
  `uv run --group e2e playwright install chromium` plus, on Linux/WSL,
  a one-time `sudo $(which uv) run --group e2e playwright install-deps chromium`
  for the system libs (libnss3 / libnspr4 / libasound2t64 / etc.).
  macOS and Windows don't need the apt step. CI installs both with
  `playwright install --with-deps chromium` in the `e2e` job.
- Tests import the package from repo root via `tests/conftest.py`, so `uv run pytest` should work without setting `PYTHONPATH`.
- `.\.venv\Scripts\python -m pytest`
  Fallback if `uv` has cache or permission issues in this environment.
- Every unit test runs against its own SQLite file: an autouse fixture in
  `tests/conftest.py` copies a once-per-session migrated template and points
  `db.engine`/`db.DB_PATH`/`db.IS_POSTGRES` at it (e2e, pg and canary tests
  are exempt). `test_db` just hands a test the `db` module. Before this was
  automatic, tests that didn't request `test_db` wrote to the real
  `inventory.db`.
- E2E tests run the Flask app in a background thread (werkzeug) against a temp SQLite DB; fixtures live in `tests/e2e/conftest.py`. Per-test isolation comes from truncating the `inventory` table between tests.

## Git workflow

- Always ask for confirmation before running `git commit` or `git push`.
- **Always run static analysis and tests locally before every commit
  and every push** — don't rely on CI to catch what runs on this
  machine in a few seconds. CI runs four gates; mirror all of them:
  `uv run pytest -q` (must pass), `uv run ruff check` (must be clean),
  and `uv run pyright` (must be clean — the `typecheck` job; a missed
  type error here failed CI for v1.10.1). The fourth gate is `e2e`,
  which is slower; the first three are the fast pre-commit musts.
  Note: a bare `uv run pyright` locally also flags `launcher.py`'s
  `pystray`/`PIL` imports unless the `desktop` group is synced — CI
  installs it, so those two are environment noise, not real errors.
  CI is the safety net, not the first detector — a failed CI run after
  push wastes a release cycle and forces a re-tag if a tag has already
  been pushed.

## What "ship" means

When the user says "ship" (or equivalent: "ship it", "ship this", "let's ship"),
they mean run the **full release pipeline end-to-end**, in this order:

1. **Confirm tests pass** — `uv run pytest` clean.
2. **Confirm lint passes** — `uv run ruff check mtgcompare/ tests/` clean.
   **and types** — `uv run pyright` clean (CI's `typecheck` job).
3. **Bump `version` in `pyproject.toml`** to the release you're about to
   tag, then **commit** with a message that explains the *why*.
4. **Push** to `origin/master`.
5. **Tag** the next semver version (`vX.Y.Z`) and push the tag — this
   triggers the GitHub Release workflow, which builds the Windows zip,
   the macOS zip, and the GHCR Docker image.
6. **Babysit the build**: watch the CI run AND the Release workflow run
   to completion. If either fails, diagnose and fix the underlying issue
   (don't bypass) and re-tag if necessary.
7. **Update the deployment manifest in `../server_admin`** to point at
   the new image tag (`k8s/apps/mtgcompare/02-deployment.yml`),
   commit + push there.
8. **Apply the manifest** with `kubectl apply -f ...` and watch the
   rollout (`kubectl -n apps rollout status deploy/mtgcompare`).
9. **Verify in prod**: confirm the new image is live and a smoke test
   (a sample search, a healthz check, or whatever fits the change)
   succeeds.

If any step fails, fix it before moving on. Don't leave the system in
a half-deployed state.

## Generated files

These should stay ignored:

- `.venv/`
- `.pytest_cache/`
- `__pycache__/`
- `inventory.db`
- `mtgjson/`
- `app.pid`
- `app.log`
- `app.err.log`
- `.tk_home.html`
- `.tk_search.html`
- `binder.csv`
