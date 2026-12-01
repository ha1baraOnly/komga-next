# Frontend E2E & Performance Harness

Run from `webui/react/` with Node `24.22.2` / npm `12.2.1`. The harness requires Go, Docker, Python 3 with Pillow, and Playwright Chromium. It always starts an isolated loopback Go server and a labeled temporary PostgreSQL container, and never attaches to an existing instance.

## Validation commands

| Purpose | Command | What it covers |
| --- | --- | --- |
| Unit & compression tests | `npm run test` | Query/SSE matching, bounded pagination refresh, compression round-trip, stale-sidecar cleanup |
| Dev E2E smoke | `task webui:e2e` (from repo root) | Login, navigation, settings, and reader progress through Vite + Go |
| Production delivery E2E | `npm run build && npm run e2e:production` | Compression/ETag/deep routes, lazy-chunk recovery, and core user flow through Go |
| Bundle boundary check | `npm run analyze -- --out ../../temp/frontend-perf/bundle-current.json --check` | Startup/route chunk closure; no form/EPUB chunks in startup and no initial chunk cycle |
| Performance profiling | See commands below | Default 20-card and 100-card navigation, actions, reader/outbox/memory, live scan/SSE |
| Empty dashboard regression | See focused check below | Empty reading shelves do not cause layout shift on populated shelves |

To verify an embedded Go binary instead of `STATIC_PATH`, set `KOMGA_E2E_BINARY=<absolute-path>` and `KOMGA_E2E_STATIC_PATH=''` when running `npm run e2e:production`.

## Running performance profiles

Build production assets first and write each comparison into a fresh output directory:

```sh
npm run build
KOMGA_PERF_PROFILE=native KOMGA_PERF_OUTPUT=../../temp/frontend-perf/candidate-native npm run perf
KOMGA_PERF_PROFILE=controlled KOMGA_PERF_OUTPUT=../../temp/frontend-perf/candidate-controlled npm run perf
```

- Default backend port is `25613` (override via `KOMGA_E2E_BACKEND_PORT`).
- Run profiles sequentially without concurrent builds. Set `PLAYWRIGHT_BROWSERS_PATH` if reusing a shared Chromium cache.
- Timing values are reported for comparison rather than hard machine-independent CI thresholds; correctness and resource-boundary assertions remain strict.

## Profiles & metrics

- `native`: CPU throttling 1x, no network emulation (measures loopback host performance).
- `controlled`: CDP CPU 4x throttling, 40 ms latency, 1,250,000 B/s symmetric bandwidth (controlled simulation, not a real mobile benchmark).
- Fixtures are generated deterministically under the gitignored `temp/frontend-perf/fixtures` directory (303 books, ~304 MB: 100 two-book CBZ series, one 100-book series, a 120-page paged comic, a 160-page Webtoon, and a 24-chapter EPUB with a custom WOFF2 font).
- Navigation stops at semantic readiness (expected content, exact IDs/order, decoded visible images, and two animation frames). Report medians and ranges rather than population p95 across small sample counts.
- `NetworkRecorder.wireStatus` reads CDP `responseReceivedExtraInfo` so 304 revalidation is distinguished from browser-cached 200 responses.

## Comparing against a baseline

Build the baseline revision in an isolated checkout and run the harness against its binary and static output:

```sh
KOMGA_PERF_VARIANT=baseline \
KOMGA_PERF_REVISION=<full-baseline-commit> \
KOMGA_E2E_BINARY=<absolute-baseline-binary> \
KOMGA_E2E_STATIC_PATH=<absolute-baseline-dist> \
KOMGA_PERF_PROFILE=native \
KOMGA_PERF_OUTPUT=../../temp/frontend-perf/baseline-native \
npm run perf
```

Repeat with `controlled`, using matching `KOMGA_PERF_SAMPLES` and fixture hashes. Any revision-specific baseline exceptions are declared by full commit SHA in `perf-baselines.json`.

Summarize a complete four-run comparison:

```sh
node scripts/perf-report.mjs ../../temp/frontend-perf ../../temp/frontend-perf/summary.json
```

For startup-only navigation comparisons, run `npm run perf -- --grep 'cold and warm navigation'` across all four runs and pass `--navigation-only` to `perf-report.mjs`.

## Focused regression checks

### Empty dashboard shelves

```sh
KOMGA_PERF_PROFILE=native \
KOMGA_PERF_EMPTY_SHELVES=1 \
KOMGA_PERF_OUTPUT=../../temp/frontend-perf/empty-shelf-check \
npm run perf -- --grep 'empty reading shelves'
```

Verifies unread dashboard reveal does not display empty Keep Reading / On Deck rows and stays within the fixture CLS budget (`< 0.05`).

### Protected page image cache revalidation

```sh
KOMGA_PERF_PROFILE=native \
KOMGA_PERF_OUTPUT=../../temp/frontend-perf/page-cache-native \
npm run perf -- --grep 'page images revalidate'
```

Verifies private revalidation, unchanged ETag, actual wire `304`, zero current-page body transfer on repeat entry, and `401` on unauthenticated requests.
