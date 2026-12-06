# Plan: Sparkline and detail chart spread a whole series into Math.min

Source: Issue #336
Tier: standard — a behavior fix in the dashboard scripts (a temperature series above the engine's argument limit stops the history render), creating, changing or removing no security control.
Security areas touched: none
<!-- `app.js` is named under *Dashboard XSS*, but the edits add no DOM write: the detail line and the captions keep their existing `textContent` assignments. -->

## Problem / root cause

`drawSparkline` (`internal/web/assets/chart.js:129-130`) computes the y range as `Math.min(...values)` /
`Math.max(...values)` whenever `opts.min` / `opts.max` is undefined, and `renderDetailChart`
(`internal/web/assets/app.js:1176-1177`) computes the statistics line the same way. A spread passes every element
as one argument; above an engine-dependent count (Chrome 158: between 120,000 and 150,000) the call throws
`RangeError: Maximum call stack size exceeded`.

The Temperature card's sparkline is drawn with `opts` undefined over the whole held series
(`redrawSparklines`, `app.js:1483`), which holds up to the history capacity of 1,000,000 points. The throw leaves
`renderHistory` (`app.js:1500`) after `drawSparkline` cleared the canvas: the temperature line and caption, the
openHAB chart and an open detail view are not redrawn, and `pollHistory`'s `catch` (`app.js:1803-1807`) logs
`failed to fetch history` and sets `historySince = null`, so every following history poll re-fetches the whole
window and fails again. The theme and layout redraws (`app.js:929`, `:969`) throw uncaught.

Related, same pattern, bounded today below the limit: `drawTimeChart` (`chart.js:192`), `openhabChartSignature`
(`app.js:1628`), `drawOpenHABChart` (`app.js:1640-1641`) and `renderOpenHAB` (`app.js:1698`) spread the openHAB
series (at most 10,080 points each, two series).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | A series may hold up to 1,000,000 points | `docs/areas/history.md:61`, `docs/areas/configuration.md:89` (`history_window_minutes × 60 / poll_interval_seconds ≤ 1,000,000`, poll interval ≥ 1 s) | confirmed |
| 2 | The spread throws `RangeError` for large series in V8 | Measured: Node 22 ok at 125,000, `RangeError` at 200,000; headless Chrome for Testing 158.0.8127.88 ok at 120,000, `RangeError` at 150,000, 200,000 and 1,000,000 (`Math.min(...new Array(n).fill(1))`) | confirmed |
| 3 | Issue's line numbers `chart.js` 126-127, `app.js` 1125-1126 | Now `chart.js:129-130`, `app.js:1176-1177` (code moved, same expressions; the defect itself stands) | refuted |
| 4 | The sparkline caption of #222 already loops | `sparkRangeText`, `app.js:1439-1447` | confirmed |
| 5 | The Temperature card passes no `opts`, so both spreads run over the whole held series; CPU and Memory pass `min` and `max` and run neither | `app.js:1482-1483`, `DETAIL_METRICS` `app.js:1101-1125` | confirmed |
| 6 | The detail view is cut to at most 1 h by timestamp (`pointsWithinRange`, `app.js:1141-1146`), at poll ≥ 1 s about 3,600 points; more only when timestamps are denser (a backward clock step) | read | confirmed |
| 7 | A throw in `redrawSparklines` is caught by `pollHistory` and resets `historySince` | `app.js:1482-1503`, `:1782-1810` | confirmed |
| 8 | openHAB series are at most 10,080 points each | `docs/areas/history.md:63-64` | confirmed |
| 9 | History values reaching the page are finite JSON numbers, so a loop with `<` / `>` gives the same result as `Math.min` / `Math.max` | Go `float64` values; an unencodable response answers 500 ([0022](../../docs/decisions/0022-unencodable-v1-response-answers-500.md)) | confirmed |
| 10 | No other spread of a series into a call in the scripts (`replaceChildren(...)` spreads DOM node lists only) | `grep -n '\.\.\.' internal/web/assets/*.js` | confirmed |

## Acceptance criteria

N below is 250,000 (between the measured limit and the 1,000,000 capacity); every test using it first checks in the
page that `Math.min(...new Array(N).fill(0))` throws a `RangeError`, and fails with a message asking to raise N
otherwise, so the test keeps exercising the defect on the browser that runs it.

- AC1: With a temperature series of N points (all within `history_window_minutes`), the dashboard's initial load
  draws the Temperature sparkline (its canvas records at least one stroke), its caption's range part is
  `min <a> · max <b> °C` with the series' minimum and maximum, and the next history poll requests
  `/api/v1/metrics/history?since=…` (the render completed, no resync).
- AC2: With the same series within the detail range, opening the Temperature detail view draws the chart (at least
  one stroke) and the statistics line reads the series' minimum, average and maximum with `N samples`
  (`'Now … · min … · avg … · max … · 250000 samples'`, the existing format).
- AC3: No dashboard script (`app.js`, `chart.js`, `gauge.js`, `theme-init.js`) passes a spread argument or
  `.apply` to `Math.min` or `Math.max` (`Math\.(min|max)\(\s*\.\.\.` and `Math\.(min|max)\.apply\(` match nothing).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_SparkCaptionLargeSeries_AC1` | `internal/web/sparkcaption_test.go` |
| AC2 | `TestBrowser_DetailChartLargeSeries_AC2` | `internal/web/chart_test.go` |
| AC3 | `TestChartJS_NoSpreadIntoMinMax_AC3` | `internal/web/chart_test.go` |

## Approach

1. `chart.js`: add the global helper `valueRange` (below), one pass with `if (v < lo) lo = v; if (v > hi) hi = v;`
   — the comparison `sparkRangeText` uses today. It is the one shared home: `chart.js` loads before `app.js`
   (`index.html:211-213`), which already calls `drawSparkline` and `drawTimeChart` as globals.
2. `drawSparkline`: `const range = valueRange(values)`; `min`/`max` take `opts.min`/`opts.max` when not
   `undefined`, else `range.lo`/`range.hi` (flat-line padding unchanged). `drawTimeChart`: `yMax = valueRange(values).hi`.
3. `app.js`: `renderDetailChart` takes `min`/`max` from `valueRange(vals)`; `sparkRangeText` becomes
   `valueRange(points.map(p => p.v))` (same result, fact 9); `openhabChartSignature` and `renderOpenHAB` take `.hi`,
   `drawOpenHABChart` `from`/`to` from `valueRange(times)`.
4. No new user-visible output: every text keeps its format.

Test inputs (Tester): N temperature points 3 ms apart (`pointsEvery`), so all N lie within the 60-minute window of
`dashboardServer` and the 15-minute default detail range; the minimum and maximum placed away from the newest point
so a result from only the latest points fails. The N-point builder and the precondition check are shared by AC1 and
AC2 from `internal/web/testhelpers_test.go`. AC1 fires the history poll timer and asserts the `?since=` path in the
logged API calls.

Early draft PR: no

## Options considered

- **Chosen: one loop helper** used at every site — fixes the throw at any length, keeps every drawn value and
  statistic as today.
- **Downsample the series before drawing and statistics**: would also cut drawing cost, but changes what the
  statistics report (min/max of a subset) and is a larger design change; the crash needs no such change.
- **Lower the 1,000,000-point capacity below the spread limit**: changes a released configuration limit and would
  reject running configurations; the limit is engine-dependent (measured 120,000–200,000), so no safe constant exists.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/chart.js` | new `valueRange`; `drawSparkline`, `drawTimeChart` use it |
| `internal/web` | `assets/app.js` | `renderDetailChart`, `sparkRangeText`, `openhabChartSignature`, `drawOpenHABChart`, `renderOpenHAB` use it |

## Signatures (for the Dev's skeleton)

- `function valueRange(values)` in `chart.js`, with the doc comment: returns `{ lo, hi }`, the smallest and the
  largest of the numbers `values` in one pass, without spreading them into an argument list (a series may hold up to
  1,000,000 points); `{ lo: Infinity, hi: -Infinity }` for none.

No Go API changes.

## Test files

`internal/web/sparkcaption_test.go`, `internal/web/chart_test.go`, shared helpers in
`internal/web/testhelpers_test.go`.

Existing test code to adapt: `TestChartJS_TimeChart_AC7` (`chart_test.go:188-191`) requires `Math\.max\(` in
`drawTimeChart` for "a y scale ending at the largest value"; the Tester changes that pattern to `valueRange\(` with
`.hi`. Other existing scans (`jsFunctionBody` of `drawSparkline`, `renderDetailChart`, `sparkRangeText`) assert
nothing the change removes. Owner: Tester.

Files of the change no unit test can cover: none (the scripts are run by the browser tests; `COVERAGE_PATHSPECS` is
`*.go`, so no coverage exclusion applies).

## Areas

- `docs/areas/dashboard.md (+25 words)` (4,082 words now): *Limits and errors* gains that the charts, sparkline
  captions and detail statistics render a series of any length the history holds, up to its 1,000,000-point capacity.

## Documentation updates

- `docs/areas/dashboard.md` — the sentence of *Areas*, owner Dev, after the code is green.
- `docs/ARCHITECTURE.md`, `README.md`, `docs/API.md`: none (sweep: no enumeration of chart helpers or limits there
  that changes; no API, config or packaging change). No changelog file; the release-notes label is the PR's.

## Architecture check

No guarantee of `.squad/project.md` or `docs/ARCHITECTURE.md` is touched: no route, config, server or dependency
change; the dashboard still builds text with `textContent` only.

## Security considerations

- [x] no limits.
- [x] none — no exception reaches a user-visible message (the only one, the `RangeError`, is what the change removes).

## Decision records

- none: no decision beyond the obvious fix.

## Out of scope / follow-ups

- Drawing cost of very long series (one path segment per point on a ~260 px canvas): a possible downsampling issue,
  not proposed here unless the Product Manager wants it.

## Challenge notes

Devil's Advocate, plan mode: issue #336 (`/home/user/PiMonitor/specs/issue-336/plan.md`)

The plan holds up. I checked its claims in the code and found no major problem. The root cause, the affected lines, the related code paths and the choice of a loop helper over downsampling are all correct.

What I confirmed:
- **The spreads:** they are at `chart.js:129-130` and `:192`, and at `app.js:1176-1177`, `:1628`, `:1640-1641` and `:1698`. Searching the dashboard scripts for `...`, `.apply(`, `Reflect.` and `push(...` turns up nothing else that spreads a series; the only other spreads pass DOM nodes to `replaceChildren`.
- **The failure path:** `renderHistory` sets `historySince` at `app.js:1490`, before `redrawSparklines` at `:1498` throws. The `catch` in `pollHistory` (`app.js:1803-1807`) then sets it back to `null`. So AC1's check that the next poll asks for `?since=` does tell the fixed build from the broken one.
- **AC2 tells the builds apart:** the Temperature detail view has `opts: {}` (`app.js:1114-1119`), so `drawSparkline` spreads the series and throws before the statistics line is written.
- **AC1's test input:** `pointsEvery` (`testhelpers_test.go:147-154`) ends the series at `fakeTime`. N = 250,000 points 3 ms apart cover 12.5 minutes, so they fit both the 15-minute detail range and the 60-minute window that `trimHistoryWindow` cuts to (`app.js:1398-1403`).
- **The test to adapt:** `TestChartJS_TimeChart_AC7` requires the pattern `Math\.max\(` in `drawTimeChart` (`chart_test.go:188-191`), as the plan says.

Objections:

1. **minor: Verified fact 5 leaves out the Load detail view.** It says CPU and Memory pass both bounds and "run neither" spread. But Load's detail metric passes only `opts: { min: 0 }` (`app.js:1108-1113`), so today `drawSparkline` runs `Math.max(...values)` over the load1 points in range, and `renderDetailChart` runs both spreads for its statistics.
   - Why minor: step 2 of the approach already fixes this, so nothing gets built wrong.
   - Instruction (Dev): in `drawSparkline`, fall back to `valueRange` for each bound on its own (`opts.min` or `opts.max` undefined), not only when both are missing, so Load's one-sided `{ min: 0 }` is covered.

2. **minor: AC3's pattern only catches a spread in the first argument.** `Math\.(min|max)\(\s*\.\.\.` would miss a later spread such as `Math.max(0, ...vals)`.
   - Why minor: no such call exists today (checked with grep), but the test is meant to keep the defect from coming back.
   - Instruction (Tester): in `TestChartJS_NoSpreadIntoMinMax_AC3`, match a spread anywhere in the argument list, e.g. `Math\.(min|max)\([^)]*\.\.\.`, alongside the `.apply(` pattern. Also make sure every current `Math.min`/`Math.max` call in `app.js`, `chart.js`, `gauge.js` and `theme-init.js` still passes the scan.
