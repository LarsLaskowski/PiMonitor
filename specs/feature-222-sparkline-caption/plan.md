# Plan: Caption under the CPU Usage and Temperature sparklines

Source: Issue #222 | [spec.md](spec.md)
Tier: standard — a new user-visible behavior of the dashboard script, markup and stylesheet that creates, changes or removes no security control.
Security areas touched: Dashboard XSS (`internal/web/assets/app.js` builds the caption's DOM text; `xss_test.go`, CSP)

## Problem / root cause

Feature: see [spec.md](spec.md).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The card sparklines are drawn only by `redrawSparklines(hist)`, called from `renderHistory` (every history poll; a theme or mode switch re-calls it), `applyLayout` and `resetLayout` | `app.js:1380-1384`, `:1399`, `:113`, `:877-879`, `:917-919` | confirmed |
| 2 | `drawSparkline` draws nothing below two points and plots every point it gets, by index; temperature auto-scaled, CPU `{min: 0, max: 100}` | `chart.js:110-165`, `app.js:1381-1382` | confirmed |
| 3 | The detail statistics format CPU as `v.toFixed(1) + ' %'` and temperature as `v.toFixed(1) + ' °C'`, unit on every value | `app.js:1050-1068`, `:1123-1131` | confirmed |
| 4 | The per-core meters show `v.toFixed(0)` | `app.js:239` | confirmed |
| 5 | A failed reading adds no point; the server never sends a valueless point | [0003](../../docs/decisions/0003-failed-reading-leaves-history-gap.md) | confirmed |
| 6 | A full-window response is rendered untrimmed; only a merged delta is trimmed by age; `pointTime` returns `NaN` for an unparsable `t` | `app.js:1686-1700`, `:1347-1352`, `:1261-1263` | confirmed |
| 7 | The canvases carry no role, name or description today | `index.html:72`, `:97` | confirmed |
| 8 | `--muted` on `--card-bg` reaches 4.5:1 in every theme and mode, pinned by a test | `palette_test.go:933-953` | confirmed |
| 9 | Clear, Console, Console Color (Console's rules by `data-style\|="console"`) and Berry exist; Console's monospace font is set on `body` and inherited | `style.css:173-560`, `:1549-1552` | confirmed |
| 10 | `.hidden` is `display: none !important` | `style.css:1418-1420` | confirmed |
| 11 | The assets are excluded from the coverage measure (`sonar.coverage.exclusions=internal/web/assets/**`, `COVERAGE_PATHSPECS=["*.go"]`) | `sonar-project.properties:34`, `squad_settings.py:30` | confirmed |
| 12 | The server caches the full-window history per `HistoryGeneration`; a test that changes the fake's history must bump `gen` | `internal/httpapi/handlers.go:96-113` | confirmed |
| 13 | The test browser's clock (2026-12) is about eleven months ahead of `fakeTime` (2026-01-01 12:00 UTC), so a span read from the browser clock would show in any test | `testhelpers_test.go:129` | confirmed |
| 14 | `TestAppJS_RedrawSparklinesDrawsBothSparklines` requires `document.getElementById('cpu-sparkline')` and `('temp-sparkline')` literally inside `redrawSparklines` | `layout_test.go:358-392` | confirmed |
| 15 | SonarQube Cloud reports no rule on `<canvas role="img">` with `aria-label` | to verify: orchestrator, *Sonar gate* on the draft PR (step 11); no local analyzer has the Web rules | unverified |
| 16 | Related defect: `drawSparkline` and `renderDetailChart` spread a whole series into `Math.min(...)`; a window near the allowed 1,000,000 points per series may exceed V8's argument limit | to verify: a series of 1,000,000 points through `Math.min(...)` in Chromium, owner the follow-up issue (below), not this change; code at `chart.js:126-127`, `app.js:1125-1126`, limit at `configuration.md:89` | unverified |

## Tests per criterion

All in `internal/web/sparkcaption_test.go`; `TestBrowser_` tests run in the browser tier (`docs/UNIT_TESTS.md`, item 4,
[0050](../../docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md)), scans only for static properties.

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_SparkCaptionCPU_AC1` — CPU series 12.4, 30.6, 20 over 4 min 55 s: span text `Last 5 min`, range text `min 12 · max 31 %`, caption directly after `#cpu-sparkline`, span part left of range part on one row | `internal/web/sparkcaption_test.go` |
| AC2 | `TestBrowser_SparkCaptionTemperature_AC2` — series 46.2, 49.1, 47 → `min 46.2 · max 49.1 °C`; flat 47, 47 → `min 47.0 · max 47.0 °C` (E6) | `internal/web/sparkcaption_test.go` |
| AC3 | `TestBrowser_SparkCaptionSpan_AC3`, table: 40 s → `Last 40 s`; 59.4 s → `Last 59 s`; 59.6 s → `Last 1 min`; 4 min 29 s → `Last 4 min`; 4 min 30 s → `Last 5 min`; 1 min 50 s → `Last 2 min` (window 60); 90 min with the window at 60 → `Last 90 min`; timestamps out of order (−2 min, 0, −5 min) → `Last 5 min`; one unparsable `t` in a full-window answer → span text empty, range shown, no `NaN` | `internal/web/sparkcaption_test.go` |
| AC4 | `TestBrowser_SparkCaptionRangeOverPlotted_AC4` — a series with a 3-minute gap between points: range from the points present, span from the earliest to the latest | `internal/web/sparkcaption_test.go` |
| AC5 | `TestBrowser_SparkCaptionEmpty_AC5` — one point: caption text empty and its box 0 px high; no thermal zone with an empty temperature series: same; a caption with text whose series drops to one point on a full resync: empty and 0 px | `internal/web/sparkcaption_test.go` |
| AC6 | `TestBrowser_SparkCaptionRedraw_AC6` — a history poll with changed points rewrites the caption; a caption text overwritten in the page is restored by a theme switch, a mode switch, a layout reveal and a reset, with no API call in between (`__pm.calls()`); the canvas is redrawn each time. Scaling: check — Reviewer: `chart.js` unchanged and `redrawSparklines` passes the same `opts` | `internal/web/sparkcaption_test.go` |
| AC7 | `TestBrowser_SparkCaptionMatchesDetail_AC7` — detail view opened on the same three points: temperature min and max number text identical to the detail line's; CPU caption numbers equal the raw values `toFixed(0)` while the detail shows `toFixed(1)`. `TestAppJS_SparkCaptionSharesTemperatureNumber_AC7` — scan: the temperature caption and `DETAIL_METRICS.temperature` both use `celsiusNumber`, and no caption function contains `toFixed(` | `internal/web/sparkcaption_test.go` |
| AC8 | `TestBrowser_SparkCaptionAccessible_AC8` — from the browser's accessibility tree (CDP `Accessibility` domain): each canvas has role `image`, name `CPU usage history` / `Temperature history`, description equal to its caption text; the caption is the canvas's next element sibling | `internal/web/sparkcaption_test.go` |
| AC9 | `TestBrowser_SparkCaptionThemes_AC9` — per theme id of `themeIDs` and per mode: computed `font-size`, `color` equal to the computed `--muted`, `margin-top`, `font-variant-numeric` containing `tabular-nums`; Console and Console Color also uppercase, `0.06em`, a monospace family; `textContent` identical across themes; a card narrowed to 140 px (CSSOM from the test) puts the range part on a second line, with no horizontal overflow | `internal/web/sparkcaption_test.go` |
| AC10 | `TestAppJS_SparkCaptionTextOnly_AC10` — scan of the caption functions: text set only through `textContent`, no `innerHTML`, `insertAdjacentHTML` or `.style`; the existing `TestAppJS_NoInnerHTMLInterpolation` (`xss_test.go`) and `TestIndexHTML_NoInlineStyle_AC11` (`look_test.go`) still pass | `internal/web/sparkcaption_test.go` |

## Approach

Layout (S1, S6): one `<p class="spark-caption hidden" id="cpu-sparkline-caption">` directly after `#cpu-sparkline`
in `index.html`, holding `<span class="spark-span"></span><span class="spark-range"></span>` in that order; the same
with `temp-sparkline-caption` after `#temp-sparkline`. Each canvas gets `role="img"`, `aria-label="CPU usage
history"` / `"Temperature history"` and `aria-describedby` naming its caption. No other markup changes.

`app.js`, private functions inside the IIFE:

- `celsiusNumber(v)` returns `v.toFixed(1)`; `DETAIL_METRICS.temperature.fmt` becomes `` v => `${celsiusNumber(v)} °C` ``
  (output unchanged). `wholeNumber(v)` returns `v.toFixed(0)`; the per-core meter (`app.js:239`) calls it. These two
  are the shared homes the issue's "one formatting function" asks for (0053).
- `const CPU_CAPTION = { num: wholeNumber, unit: '%' }`, `const TEMP_CAPTION = { num: celsiusNumber, unit: '°C' }`.
- `sparkSpanText(points)`: one loop over `pointTime(p)`; returns `''` at the first non-finite time, else
  `s = Math.round((latest - earliest) / 1000)` and `Last ${s} s` below 60, `Last ${Math.round(s / 60)} min` otherwise
  (0052, spec E4, E9, E10).
- `sparkRangeText(points, caption)`: minimum and maximum of `p.v` in one loop (no spread: fact 16), returns
  `'min ' + num(lo) + ' · max ' + num(hi) + ' ' + unit`.
- `renderSparkCaption(canvas, points, caption)`: the caption is `document.getElementById(canvas.getAttribute('aria-describedby'))`;
  below two points both spans get `''` and the caption the class `hidden`, otherwise both texts are set by
  `textContent` and `hidden` is removed.
- `redrawSparklines` keeps its two `if (hist.…)` lines and their literal `document.getElementById('…-sparkline')`
  (fact 14); each now calls `drawCardSparkline(canvas, points, opts, caption)`, which runs `drawSparkline` and then
  `renderSparkCaption` with the same `points`, so line and caption cannot diverge (AC6). `chart.js` is unchanged.

`style.css`: an unscoped rule after `.sparkline` (Clear): `.spark-caption` with `display: flex`, `flex-wrap: wrap`,
`justify-content: space-between`, `column-gap: 0.75rem`, `margin: 6px 0 0`, `font-size: 12px`, `color: var(--muted)`,
`font-variant-numeric: tabular-nums`. `:root[data-style|="console"] .spark-caption` in the Console *Charts and
gauges* block: `font-size: 11px`, `text-transform: uppercase`, `letter-spacing: 0.06em`. `:root[data-style="berry"]
.spark-caption`: `margin-top: 8px`. `.hidden` (`!important`) collapses an empty caption.

Test doubles (Tester, `testhelpers_test.go`): `pointsEvery` generalises `fakeSeries`, which becomes a call of it;
`setSparkSeries` replaces the CPU and temperature series and bumps `gen` (fact 12); `failAPIJS` becomes one fetch
override `apiOverrideJS` with a path → answer map, behind both `failAPI` (503, behavior unchanged) and the new
`answerAPI` (200 with a canned body, for the unparsable timestamp, which the Go server cannot produce). A full window
after a changed fake history is forced by one failed history poll (`dashboard.md`: every request after a failure
fetches the full window).

Early draft PR: no

## Options considered

- Caption built in `app.js` by `createElement` on first draw instead of static markup — loses the fixed reading order
  and the `aria-describedby` target before the first poll; static markup also keeps the ids testable from the page.
- Empty caption by clearing the text only (`:empty`) — the `p` holds two spans, so `:empty` never matches; the
  existing `.hidden` class does it in one place.
- Caption ids in a table instead of the literal `getElementById` lines — would break fact 14's scan for no gain.
- Span rounding and order, CPU precision: [0052](../../docs/decisions/0052-sparkline-caption-span-between-earliest-and-latest-pi-time.md),
  [0053](../../docs/decisions/0053-cpu-sparkline-caption-in-whole-percent.md).
- Console without the word `Last`: rejected in spec Q2.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| internal/web | `assets/index.html` | two captions, canvas role, name and description |
| internal/web | `assets/app.js` | caption functions, shared number helpers, `redrawSparklines` |
| internal/web | `assets/style.css` | caption rules: base, Console, Berry |
| internal/web | `testhelpers_test.go` | test doubles above |
| internal/web | `sparkcaption_test.go` | new |

## Signatures (for the Dev's skeleton)

None. No Go API is added or changed, so step 4 is skipped: the functions in Approach are private to the app.js IIFE
and the tests reach them only through the page. The tests rely on the markup contract of Approach (the caption ids,
the three caption classes and the canvas attributes). The test helpers are the Tester's, listed under Test files.

## Test files

`internal/web/sparkcaption_test.go` (new) and `internal/web/testhelpers_test.go` (helpers), both Tester. Helper
signatures: `pointsEvery(step time.Duration, values ...float64) []collector.HistoryPoint`,
`(*fakeProvider).setSparkSeries(cpu, temperature []collector.HistoryPoint)`,
`(*dashPage).answerAPI(t *testing.T, path, body string)`.

Existing test code: `fakeSeries` callers keep their signature; `failAPI` callers (`percore_test.go:676`,
`polling_test.go:268`, `:276`) keep theirs — the Tester adapts only the helper bodies. `layout_test.go:358`,
`percore_test.go:70` (order cores line < list < sparkline), `xss_test.go`, `look_test.go` and `palette_test.go` stay
unchanged: no input of theirs is handled differently.

Files no unit test can cover: none new; the assets are already excluded from the coverage measure (fact 11) and run
in the browser tier.

## Areas

- `docs/areas/dashboard.md (+130 words)`, *Rendering*, a bullet after the per-core one: the caption, its parts and
  formats, span between Pi timestamps (earliest to latest, rounding, empty on an unparsable time), range over the
  plotted points, empty below two points, rewritten with every redraw, canvas name and description; links 0052,
  0053. 3,418 words now.
- `docs/areas/dashboard-look.md (+70 words)`, *Look*, after the sparkline bullet: caption per theme (size, case,
  spacing, gap, wrap, tabular digits, `--muted`). 2,497 words now.

## Documentation updates

Dev, after the code is green:

- `docs/areas/dashboard.md`, `docs/areas/dashboard-look.md`: as *Areas*.
- `README.md` line 27 (*Features*): the CPU sparkline and the temperature line name the caption (span, min and max).
- `docs/ARCHITECTURE.md` line 483: `redrawSparklines` rewrites the captions with the line.

Tester:

- `docs/UNIT_TESTS.md (Test doubles +25 words)`: the `fakeProvider` line names `pointsEvery`, `setSparkSeries`,
  `answerAPI` and `apiOverrideJS`; item 3's list of behavior guarded by browser tests adds the sparkline captions and
  `sparkcaption_test.go`.

No API, configuration, packaging or changelog file changes.

## Architecture check

No guarantee of `.squad/project.md` is touched: no new request, endpoint, key or configuration; text only through
`textContent`, no inline style, so the CSP and the `innerHTML` guard hold; one DOM for every theme.

## Security considerations

- [x] No limits: the caption reads numbers and timestamps the page already holds; no parsed input is bounded.
- [x] None: no exception text reaches the caption; an unparsable time yields an empty span part.

## Decision records

- `docs/decisions/0052-sparkline-caption-span-between-earliest-and-latest-pi-time.md` (Proposed)
- `docs/decisions/0053-cpu-sparkline-caption-in-whole-percent.md` (Proposed)

## Out of scope / follow-ups

- Follow-up issue (fact 16): "Sparkline and detail chart spread a whole series into `Math.min`" — body: with
  `history_window_minutes` × 60 / `poll_interval_seconds` up to 1,000,000, `Math.min(...values)` in `chart.js:126-127`
  and `app.js:1125-1126` may throw `RangeError` in V8; measure the limit and compute minimum and maximum in a loop.
- Theme-specific captions for themes added later: their own PRs (spec Q4).

## Challenge notes

Plan challenge for feature #222, sparkline caption (mode `plan`). Work folder: /home/user/PiMonitor/specs/feature-222-sparkline-caption/

The plan holds up. I checked its facts against the code and they are accurate: `redrawSparklines` and its callers (app.js:1380-1384, :877-879, :917-919), `drawSparkline`'s fewer-than-two-points return (chart.js:124-126), the `fmt` functions of `DETAIL_METRICS` (app.js:1050-1068), `pointTime` returning NaN, `.sparkline` being `display: block` (style.css:922-927), Console's `data-style|="console"` prefix scoping, the literal-id scan in layout_test.go:358-392, and decision records 0052 and 0053 being present. `pointsWithinRange` (app.js:1090-1094) measures from the Pi's clock, so the AC7 detail-view test is not affected by the browser clock being ahead. The server always sends the seven scalar series as arrays (`make` in ringbuffer.go:62; documented in docs/API.md:462-465), so keeping the `if (hist.temperature)` guard does not leave a stale caption in production. I found no major objections and two minor ones.

**Minor 1: the two parts run together as text (AC8, S5).** Approach prescribes the markup `<span class="spark-span"></span><span class="spark-range"></span>` with nothing between the spans. The caption's `textContent`, copied text and possibly the accessible description then read `Last 5 minmin 12 · max 31 %`.
- Instruction to the Dev: put one literal space between the two spans in `index.html`. It renders nothing, because white space between flex items is not rendered.
- Instruction to the Tester: in `TestBrowser_SparkCaptionAccessible_AC8`, assert that the canvas's description is the span text and the range text joined by one space. Do not compare it with an unspecified "caption text".
- Why minor: the Dev and Tester can apply this without a plan change. As written, though, the AC8 test's expected value is ambiguous, and Chrome's accessible-name computation for flex items decides whether it passes.

**Minor 2: the AC5 "no thermal zone" case passes without the new code (`TestBrowser_SparkCaptionEmpty_AC5`).** The caption starts with class `hidden` in the static markup, so "caption empty and 0 px" holds even if `renderSparkCaption` never runs. It also holds if `setSparkSeries` gets a nil slice: that is encoded as JSON `null`, and the `if (hist.temperature)` guard at app.js:1382 then skips the temperature path entirely.
- Instruction to the Tester: pass an empty, non-nil `[]collector.HistoryPoint{}` for the series with no thermal zone, as the real collector sends.
- Also assert that the temperature path actually ran in that poll, for example that the `#temp-sparkline` draw count rose (`drawCounts`). Better still, run the case after the caption had text.
- Why minor: this is a test-strength detail and needs no plan change.
