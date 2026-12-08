# Plan: Guard the openHAB card and uptime formatting against non-numbers

Source: Issue #340
Tier: standard — the dashboard's rendering of malformed `/api/v1/openhab` and `/api/v1/metrics` values changes (a throw and `NaN`/`null` texts become `–`), a behavior change that creates, changes or removes no security control.
Security areas touched: none

## Problem / root cause

`renderOpenHAB` (`internal/web/assets/app.js:1650`) formats the openHAB answer without type checks, unlike
`renderMetrics` since #330 (`numberOrDash`, `fillPercent`, `app.js:254-265`):

- `app.js:1668` calls `st.process.rss_percent_of_ram.toFixed(1)` whenever the key is not `undefined`; `null` or a
  string throws a `TypeError`. `renderOpenHAB` runs outside `renderMetrics`, from `pollOpenHAB` (`app.js:1812`) and
  `renderHistory` (`app.js:1492`). In `pollOpenHAB` the throw lands in the catch (`app.js:1822`, logged as "failed to
  fetch openHAB status"), leaving the previous card body under a warning class already toggled for the new answer
  (`app.js:1658`). In `renderHistory` it aborts before `redrawSparklines` and `renderDetailChart`, and `pollHistory`'s
  catch sets `historySince = null` (`app.js:1800`), so every following history poll re-fetches the full window while
  the bad answer is the latest.
- `fmtUptime` (`app.js:315-326`) only checks `undefined`/`null`; a non-numeric string gives `Math.floor` `NaN`, and
  the function returns `NaNm`. It formats both the Uptime card (`app.js:402`, `snap.uptime_seconds`) and the openHAB
  card's Uptime row (`app.js:1681`).
- Related defects of the same class in the same card, found while checking: `String(st.items_count)` and
  `String(st.addons_installed)` (`app.js:1682-1683`) render `null` for a `null`; the start level test
  `st.start_level !== undefined && st.start_level < 100` (`app.js:1546`) renders `Starting (start level null)` for
  `null` (`null < 100` is true); the JVM heap fraction (`app.js:1676`) is `NaN` for a non-number heap size, so
  `openhabRow` writes `width: NaN%`, which the browser drops, and a numeric-string total is coerced into a full bar;
  `openhabThingsText` (`app.js:1595-1602`) prints a string count verbatim (`if (counts.ONLINE)` passes `"x"`).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `rss_percent_of_ram.toFixed(1)` throws on a non-number, outside `renderMetrics` | `app.js:1667-1668`; callers `app.js:1492`, `:1812` (grep `renderOpenHAB(`) | confirmed |
| 2 | `fmtUptime` renders `NaNm` for a string | `app.js:315-326`: only `undefined`/`null` guarded. Refinement: a non-numeric string gives `NaNm`; a numeric string (`"3600"`) is coerced and renders `1h 0m`; `""` renders `0m` | confirmed |
| 3 | The throw in `renderHistory` resets `historySince` and skips the sparkline redraw | `app.js:1481-1497`, `pollHistory` catch `app.js:1796-1801` | confirmed |
| 4 | The server never sends these non-numbers: the guard is defensive, like #330 | `internal/collector/openhab.go:82-110`: `*int`/`*uint64`/`*float64` with `omitempty`, `uint64` sizes, `map[string]int` counts | confirmed |
| 5 | `numberOrDash(n, 0)` equals `String(n)` for every integer count the server sends | `app.js:256-258`; `toFixed(0)` of an integer below 1e21 is its decimal form; `ItemsCount`/`AddonsInstalled` are `*int` | confirmed |
| 6 | No existing test pins the code this plan rewrites | grep of `internal/web/*_test.go` for `% of RAM`, `items_count`, `start_level`, `fmtUptime`, `by_status`, `heap_total_bytes`: only `"% of RAM"`/`"JVM heap"` anywhere in app.js (`openhab_test.go:138`), `"fmtBytes("`/`"textContent"` in `renderOpenHAB` (`openhab_test.go:191`), the warn toggle and `applyOpenHABAlertLevels(` (`alerts_test.go:259-263`) — all kept | confirmed |
| 7 | Browser tests can answer `/api/v1/openhab` with an arbitrary body and fire its timer | `answerAPI` (`testhelpers_test.go:717`), `fire` (`:637`); the fake's `PollIntervalSeconds: 120` gives a 120000 ms timer (`app.js:1716-1721`) | confirmed |
| 8 | Today a heap row with a non-number size draws a filled bar, so AC4 fails before the fix | to verify: the Tester's red run in step 5, the AC4 rows failing on the unfixed head (reasoning: `width: NaN%` is dropped, and an unset width leaves the block `.bar-fill`, `style.css:1050`, at the track's width) | unverified |

## Acceptance criteria

"Not a finite number" below means `null`, a non-numeric string (`"x"`) and a numeric string (`"97"`), each tested;
"absent" means the key is missing. In every case the openHAB poll renders the whole card: its state line shows the
answer's `version`, which the test sets to a fresh marker.

- AC1: openHAB card, `process.rss_percent_of_ram` not a finite number: the Process memory row reads
  `<rss> (– % of RAM)` (with the fake's RSS: `420 MB (– % of RAM)`); absent: `420 MB` (unchanged); `12.5`:
  `420 MB (12.5 % of RAM)` (unchanged).
- AC2: openHAB card, `uptime_seconds` not a finite number: the Uptime row reads `–`; absent: `n/a` (unchanged);
  `3600`: `1h 0m` (unchanged).
- AC3: openHAB card, `items_count` or `addons_installed` not a finite number: its row reads `–`; absent: `n/a`
  (unchanged); `42`: `42` (unchanged).
- AC4: openHAB card, `jvm.heap_total_bytes` = `536870912`: a `jvm.heap_used_bytes` that is not a finite number reads
  `– / 512 MB` with the row's fill at rendered width 0; `heap_used_bytes` = `220200960` with `heap_total_bytes`
  `"97"` reads `210 MB / –` with rendered width 0; both finite: `210 MB / 512 MB` with a nonzero fill (unchanged).
  A `heap_total_bytes` of `null` or `"x"` keeps today's `n/a` row (the `> 0` test is unchanged).
- AC5: openHAB card, `start_level` not a finite number with state `ok`: the state line reads
  `Running · <version>`; `80`: `Starting (start level 80)` (unchanged).
- AC6: openHAB card, a count in `things.by_status` that is not a finite number is left out of the Things row like a
  zero count: `{"ONLINE": 5, "OFFLINE": <non-number>}` reads `5 ONLINE`, `{"ONLINE": <non-number>}` reads `0 Things`;
  `{"ONLINE": 5, "OFFLINE": 2}` reads `5 ONLINE · 2 OFFLINE` (unchanged).
- AC7: Uptime card, `uptime_seconds` of the metrics poll not a finite number or absent: `#uptime-value` reads `–`
  and the rest of the poll renders (`#sys-kernel`, a `Last updated ` subtitle); `3600`: `1h 0m` (unchanged).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_OpenHABNonNumber`, subtests `AC1 …` per value | `internal/web/openhab_test.go` |
| AC2 | `TestBrowser_OpenHABNonNumber`, subtests `AC2 …` | `internal/web/openhab_test.go` |
| AC3 | `TestBrowser_OpenHABNonNumber`, subtests `AC3 …` (items and add-ons) | `internal/web/openhab_test.go` |
| AC4 | `TestBrowser_OpenHABNonNumber`, subtests `AC4 …` | `internal/web/openhab_test.go` |
| AC5 | `TestBrowser_OpenHABNonNumber`, subtests `AC5 …` | `internal/web/openhab_test.go` |
| AC6 | `TestBrowser_OpenHABNonNumber`, subtests `AC6 …` | `internal/web/openhab_test.go` |
| AC7 | `TestBrowser_UptimeNonNumber`, subtests `AC7 …` | `internal/web/metricvalues_test.go` |

One browser and one dashboard page per test function, the subtests reusing it: each subtest calls `answerAPI` with
a full openHAB body (the fake's status as JSON, the field under test edited, `version` a fresh marker) and fires the
120000 ms openHAB timer; AC7 uses `pollPatchedMetrics` (`percore_test.go:588`) as #330's tests do. Rendered widths
are read with `getBoundingClientRect().width` as `metricsViewJS` does.

## Approach

All edits in `internal/web/assets/app.js`; the shared helper is #330's `numberOrDash` (no second copy):

1. `fmtUptime`: the first line becomes `if (!Number.isFinite(seconds)) return '–';` (the same U+2013 as today).
2. `openhabStateText`: `st.start_level !== undefined &&` becomes `Number.isFinite(st.start_level) &&`.
3. `openhabThingsText`: a local predicate `const shown = k => Number.isFinite(counts[k]) && counts[k] > 0;` decides
   both the ONLINE part (`if (shown('ONLINE'))`) and the filter (`k !== 'ONLINE' && shown(k)`).
4. `renderOpenHAB`: `st.process.rss_percent_of_ram.toFixed(1)` becomes `numberOrDash(st.process.rss_percent_of_ram, 1)`
   (the `!== undefined` test stays, so absent still drops the suffix); `String(st.items_count)` and
   `String(st.addons_installed)` become `numberOrDash(…, 0)`; the JVM heap `if`/`else` moves into a new private
   `openhabHeapRow(st)` called as `rows.push(openhabHeapRow(st))`, which keeps the condition
   `st.jvm?.heap_total_bytes > 0` (missing row: `openhabRow('JVM heap', openhabMissing(st, 'systeminfo'))`) and
   passes the fraction `used / total` only when both sizes are `Number.isFinite`, else `0`. The extraction keeps
   `renderOpenHAB`'s cognitive complexity (SonarQube `javascript:S3776`, reported only by the *Sonar gate*) from
   growing with the new condition; written in the positive form (no `!(a > b)`).

`openhabRow`, `fmtBytes` and the Uptime/Items/Add-ons ternaries are unchanged. No new layout: the texts are today's
with `–` in place of a number.

Early draft PR: no

## Options considered

- Fix only the two sites the issue names: lost — the same card keeps rendering `null`, `Starting (start level null)`
  and a full heap bar for the same malformed answer, which would need another issue.
- Normalize the openHAB answer once in `pollOpenHAB` (drop non-finite keys before rendering): lost — a dropped key
  reads `n/a` or, for a refused source, a misleading `needs api_token`; it keeps a second copy of the schema, and #330
  settled formatting at the point of display.
- A `try`/`catch` around `renderOpenHAB`: lost — the card stays stale and `NaNm`/`null` texts remain.
- Show `n/a` (the card's absent-value text) instead of `–` for a present non-number: lost — `n/a` can turn into the
  refused hint, and `–` is #330's text for a value that is not a finite number, which the issue asks for.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js` | `fmtUptime`, `openhabStateText`, `openhabThingsText`, `renderOpenHAB`, new `openhabHeapRow` |
| `internal/web` | `openhab_test.go`, `metricvalues_test.go` | new browser tests |
| docs | `docs/areas/dashboard.md` | two sentences |

## Signatures (for the Dev's skeleton)

No API member: `app.js` exports nothing. The one new function is private, `openhabHeapRow(st)`, described in
*Approach* step 4; the Dev writes it with the fix (no skeleton step: `app.js` has nothing a Go test calls).

## Test files

`internal/web/openhab_test.go` (AC1–AC6), `internal/web/metricvalues_test.go` (AC7).

Existing test code that calls a changed signature: none (verified fact 6).

Files of the change no unit test can cover: none — `app.js` is run by the browser tests; it is outside the Go
coverage report by `sonar.coverage.exclusions` (`internal/web/assets/**`), unchanged.

## Areas

`docs/areas/dashboard.md (+90 words)` (4106 words now): the openHAB card bullet and the per-core/non-number bullet.

## Documentation updates

Dev, once the tests are green:

- `docs/areas/dashboard.md`, openHAB card bullet (line 131), after "with `n/a` for an absent value.": a sentence
  that a present value that is not a finite number (`null`, a string, even a numeric one) shows `–` in place of its
  number — the percentage of RAM (`(– % of RAM)`), the uptime, the Item and add-on counts and either heap size, whose
  bar is then empty — that a start level that is not a finite number counts as absent, and that a Thing count that is
  not a finite number is left out like a zero count (+78 words).
- `docs/areas/dashboard.md`, the bullet that ends #330's non-number sentence (line 182-183): append "The Uptime card
  shows `–` when `uptime_seconds` is not a finite number." (+12 words).

Sweep: the dashboard area's enumerations of non-number handling are the two bullets above (grep `finite`,
`n/a`, `–` in `docs/areas/`); `docs/API.md`, `README.md`, `docs/ARCHITECTURE.md` and `packaging/` state no display
rule for these values — no change. No changelog file exists; the PR's release-notes label is the orchestrator's.

## Architecture check

No guarantee of `.squad/project.md` or `docs/ARCHITECTURE.md` is touched: no API, route, config or server change;
the dashboard stays a client of `/api/v1/openhab` and `/api/v1/metrics` only.

## Security considerations

- [x] No limits.
- [x] Exceptions reaching a user-visible message: none — the change removes the `TypeError` that reached the
  console; no text of an exception is shown.
- Dashboard XSS: every changed value still reaches the DOM through `openhabRow`'s and `setText`'s `textContent`; no
  DOM-building or insertion path changes, so the area is not listed (`xss_test.go` keeps guarding `.innerHTML`).

## Decision records

- none: the fix applies #330's display rule (`–` for a value that is not a finite number) to the openHAB card and
  the uptime; no choice of lasting weight beyond it.

## Out of scope / follow-ups

- A non-array `things.not_online` or a non-object `things.by_status`, and a negative uptime: not a number formatting
  case; the server's types exclude them.
- `updates.count` (`app.js:483`) renders a non-number verbatim; follow-up issue.

## Challenge notes

Plan challenge for issue #340 (`/home/user/PiMonitor/specs/issue-340/plan.md`).

I checked the plan's claims in the code and they hold:
- **Line references are right.** `fmtUptime` (`internal/web/assets/app.js:315-326`) guards only `undefined`/`null`. `rss_percent_of_ram.toFixed(1)` is at `app.js:1668`. `String(items_count/addons_installed)` is at `:1682-1683`. The start-level test `st.start_level !== undefined && st.start_level < 100` is at `:1546`. `openhabThingsText` uses `if (counts.ONLINE)` and `counts[k] > 0` (`:1595-1602`).
- **The bar fraction becomes `NaN%`.** `openhabRow` turns a NaN fraction into `"NaN%"` through `Math.min/Math.max(...).toFixed(1)` (`:1533`).
- **`pollOpenHAB` handles the throw as the plan says.** The catch only logs (`:1822`).
- **`numberOrDash` exists and fits.** It is at `:256-258`.
- **The AC4 values match the fake.** In `internal/web/testhelpers_test.go:229-230` the fake has RSS `420<<20`, heap `210<<20 / 512<<20` and `PollIntervalSeconds: 120`, so `220200960`, `536870912`, `420 MB` and the 120000 ms timer (`app.js:1716-1721`) are right.
- **AC4's `"97"` case works as written.** `"97" > 0` is true, so the row is drawn and `fmtBytes("97")` gives `–`. Today the coerced fraction clamps to a full bar, so this case fails before the fix.

The approach, the scope (the whole openHAB card plus both `fmtUptime` callers, `:402` and `:1681`) and the tier are sound.

Objections:

1. **minor:** The Uptime card's sibling, the Updates card, is not mentioned. `renderUpdates` (`app.js:483`) does `setText('updates-count', String(updates.count))`, so a `null` or string count from the metrics poll shows `null`/`x`. That is the same class of defect in the same metrics poll that AC7 covers, and #330's list in `docs/areas/dashboard.md` (lines 182-183) does not include it. The fix is outside the issue's two named sites. The Dev should add one line under *Out of scope / follow-ups*: "`updates.count` (`app.js:483`) renders a non-number verbatim; follow-up issue", so the orchestrator files it. Do not widen this change.

2. **minor:** Some AC subtests already pass on the unfixed head, so their red run will not fail. I traced each value through today's code:
   - AC2 openHAB uptime `null`: `null !== undefined`, then `fmtUptime(null)` gives `–`.
   - AC7 `null` and absent: `fmtUptime` already gives `–`.
   - AC6 `{"ONLINE": 5, "OFFLINE": null}`: `null > 0` is false, so it already reads `5 ONLINE`.
   - AC4 `heap_total_bytes` `null`/`"x"`: already `n/a`, as the plan says.

   The Tester should expect red only for the string values (`"x"`, `"97"`) of AC2, AC6 and AC7, and for every value of AC1, AC3, AC4 (used non-number, total `"97"`) and AC5 (`null`, `"x"`, `"97"`). The green subtests guard against regressions; they are not evidence of the defect. Each subtest's body must keep `poll_interval_seconds: 120` so the next fire still hits the 120000 ms timer (`openhabIntervalMs`, `app.js:1716-1721`).
