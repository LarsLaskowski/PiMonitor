# Plan: Guard the remaining toFixed calls of renderMetrics against non-numbers

Source: Issue #330
Tier: standard — the render changes control flow (a non-number takes a new branch instead of throwing), and it creates, changes or removes no security control.
Security areas touched: none

The values still reach the page only through the existing `setText`/`textContent` writes and `setMetricValue`; no
DOM construction, `innerHTML` use or CSP-relevant code changes, so *Dashboard XSS* is not touched.

## Problem / root cause

`renderMetrics` (`internal/web/assets/app.js`, from line 381) formats numbers of the `/api/v1/metrics` snapshot
with `toFixed`, which exists only on numbers: `null.toFixed` and `"x".toFixed` throw a `TypeError`. The throw
leaves `renderMetrics` before the cards after it are written, and `pollMetrics` (line 1726) catches it and calls
`setPollState('error', 'Connection error')` — the branch that decides the error subtitle is "`renderMetrics(snap)`
threw", not a failed request. The issue's line numbers are those of `ca09c4b`; on `6303d9c` the calls are:

- line 391 `snap.cpu.overall_percent.toFixed(1)`;
- line 408 `snap.temperature.celsius.toFixed(1)` (only with a thermal zone);
- lines 417–418 `gpu_temperature.celsius`, `pmic_temperature.celsius`;
- line 1204 `renderGauge`: `value.toFixed(2)` for `load_average.load1/5/15` — the issue's range `:1167-1204` starts
  here although its text names only the bars (reached from `redrawGauges`, also on layout changes, lines 906, 951);
- lines 1210, 1214 `renderBar` (memory, swap): `value.toFixed(1)`;
- lines 1231, 1241 `barRow` (each disk): `pct.toFixed(1)`.

Related defect on the same path: `fmtBytes` (line 285) guards only `undefined`/`null`; a string byte value (memory,
swap, disk sizes, network rates) reaches `v.toFixed` at line 294 and throws the same way. It is fixed here: same
cause, same render, one line.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `toFixed` on `null` or a string throws `TypeError` | ECMAScript: `toFixed` is `Number.prototype` only; `null` has no properties | confirmed |
| 2 | A throw in `renderMetrics` shows "Connection error" and skips the rest of the render | `pollMetrics` lines 1730–1742: `renderMetrics(snap)` precedes `setPollState('ok', …)` inside one `try` | confirmed |
| 3 | The calls named by the issue exist without a type check | lines 391, 408, 417, 418, 1210, 1214, 1231, 1241 | confirmed |
| 4 | `renderGauge` has the same unguarded call | line 1204 `setText(valueId, value.toFixed(2))` | confirmed |
| 5 | `fmtBytes` throws on a string | line 286 checks only `undefined`/`null`; `"x" >= 1024` is false, then `"x".toFixed` | confirmed |
| 6 | A correct server never sends a non-number in these fields | Go `float64`/`uint64` fields; a non-finite value fails encoding and answers `500` ([0022](../../docs/decisions/0022-unencodable-v1-response-answers-500.md)) — the fix is robustness against a malformed or proxied response | confirmed |
| 7 | `levelName` gives a numeric string a level by coercion (`"97" >= 90`) | line 187 | confirmed |
| 8 | #319 fixed only `renderPerCore`, with `–` at level `ok` and an empty bar, a numeric string counted as no number | `ccb5ec8` diff, `docs/areas/dashboard.md` *Value coloring* | confirmed |
| 9 | `renderMetrics` also re-runs from `repaintCanvases` (theme change, line 112), so a throw there also breaks the theme switch | line 112 | confirmed |
| 10 | The text tests in `look_test.go` require the literal `value.toFixed(1) + ' %'` and `pct.toFixed(1) + '%'` | `internal/web/look_test.go` lines 70, 93 | confirmed |
| 11 | `renderBar`/`barRow` widths are not clamped at 0: a negative value gives an invalid width and the bar keeps its previous one | lines 1210, 1241 `Math.min(value, 100)` | confirmed |

## Acceptance criteria

The *covered fields*: `cpu.overall_percent`, `load_average.load1`, `load5`, `load15`, `temperature.celsius`
(thermal zone set), `gpu_temperature.celsius`, `pmic_temperature.celsius`, `memory.used_percent`,
`swap.used_percent` and each `disks[i].used_percent`. A *non-number* is any value for which `Number.isFinite` is
false: `null`, a string (a numeric one such as `"97"` included) or an absent key.

- AC1: A metrics poll whose covered field is a non-number completes: the subtitle starts with `Last updated `, the
  status dot is `ok`, and the cards rendered after that field show the poll's values (`#sys-kernel` shows the
  probe value). The text "Connection error" comes only from the `catch` of `pollMetrics`, so this criterion holds
  when `renderMetrics` does not throw.
- AC2: A covered field that is a non-number shows `–` (U+2013) in place of its number, its unit unchanged:
  `#cpu-overall` number `–`, unit `%`; `#temp-value` number `–`, unit `°C`; `#temp-gpu` `GPU: – °C · PMIC: – °C`;
  `#load1-value`, `#load5-value`, `#load15-value` `–`; `#mem-pct`, `#swap-pct` `– %`; the disk row's `.bar-pct`
  `–%`. Each other covered field of the same poll keeps its formatted number.
- AC3: A covered field that is a non-number is at level `ok`, also a numeric string at or above its `crit`
  threshold: `#cpu-overall` and `#temp-value` have class `metric-value metric-ok`; `#mem-bar`, `#swap-bar` and the
  disk row's `.bar-fill` have class `bar-fill metric-ok` and a rendered width of 0; their `.bar-pct` has class
  `bar-pct` alone; a load gauge's canvas holds the same pixels as after a poll with that load at `0`.
- AC4: A byte value that is not a finite number (`memory.total_bytes`, `swap.used_bytes`, a disk's `used_bytes`,
  a string or `null`) shows `–` in place of its size, the other size of the pair unchanged (`#swap-bytes`
  `· – / 1.0 GB` for the test provider's swap), and the poll completes as in AC1.
- AC5: A finite number renders as before: `#cpu-overall` `25.0`, `#load1-value` `0.50`, `#mem-pct` `50.0 %`, the
  disk `.bar-pct` `25.0%`, each with its level and bar width as today; a negative percentage keeps its number
  (`-5.0 %`) and draws an empty bar instead of keeping the previous width.

The `–` is written as the escape `'–'` in the script; a lost backslash renders `u2013`, which the AC2 test's
comparison with `–` fails on.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_MetricValueNonNumber` subtests `AC1 …` for `null`, `"x"`, `"97"` and an absent key, each patching every covered field at once and a second poll patching one field per card | `internal/web/metricvalues_test.go` |
| AC2 | `TestBrowser_MetricValueNonNumber` subtests `AC2 …` (texts above, with one finite field left in the same poll) | `internal/web/metricvalues_test.go` |
| AC3 | `TestBrowser_MetricValueNonNumber` subtests `AC3 …` (classes, `getBoundingClientRect().width` 0, gauge `toDataURL()` equal to the one after a poll with that load at `0`; `"97"` against the default thresholds) | `internal/web/metricvalues_test.go` |
| AC4 | `TestBrowser_MetricBytesNonNumber_AC4` | `internal/web/metricvalues_test.go` |
| AC5 | `TestBrowser_MetricValueFinite_AC5` | `internal/web/metricvalues_test.go` |

The tests reuse `pollPatchedMetrics`, `pageText` and `newFakeProvider` (`percore_test.go`, `testhelpers_test.go`);
the patch creates `gpu_temperature`/`pmic_temperature` objects, which the fake provider leaves out.

## Approach

1. In the *Number formats* block of `app.js` (beside `celsiusNumber` and `wholeNumber`) add two shared helpers:
   `numberOrDash(value, digits)` and `fillPercent(value)` (*Signatures*). They are the one home of the guard: no
   call site repeats `Number.isFinite`.
2. `levelName` returns `'ok'` first for a non-finite value, so `levelClass` and every caller get AC3's level
   without a guard of their own.
3. Replace the number formatting at each call site of *Problem / root cause*: `numberOrDash(x, 1)` for CPU,
   temperatures, memory, swap and disk percentages, `numberOrDash(value, 2)` in `renderGauge`; units and the
   `setMetricValue('cpu-overall', …, '%')` / `setMetricValue('temp-value', …, '°C')` call shapes stay. The GPU and
   PMIC `if (snap.…_temperature)` presence checks stay (tested by `temperature_test.go`).
4. Bar widths: `renderBar` and `barRow` use `fillPercent(x) + '%'`; `renderPerCore`'s `--meter-fill` uses
   `fillPercent(v)` instead of its inline clamp (same output, so #319's tests hold).
5. `renderGauge` passes `Number.isFinite(value) ? value : 0` to `drawGauge` (an empty gauge); `gauge.js` is
   unchanged.
6. `fmtBytes` returns `'–'` for every non-finite `bytes` (replacing its `undefined`/`null` check).

Layout: no new elements; the `–` replaces only the number text, as AC2 fixes.

Early draft PR: no

## Options considered

- Shared helpers plus the guard inside `levelName` (chosen): one home for the rule #319 set, every call site stays
  one expression.
- Inline guards at each site as #319 did in `renderPerCore`: lost — seven more copies of the same ternary (the
  quality gate's duplication condition).
- Normalize the snapshot once at the top of `renderMetrics` (non-numbers to `null`): lost — each site would still
  need the `null` display rule, and `redrawGauges` and `repaintCanvases` reach the values without that step.
- A `try`/`catch` per card: lost — a broken card would keep stale values with no sign, and real script errors
  would be hidden.
- Convert numeric strings with `Number()`: lost — the dashboard area document (#319) counts a numeric string as no
  number; a second rule for other fields would contradict it.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js` | helpers, `levelName`, `fmtBytes`, `renderMetrics`, `renderGauge`, `renderBar`, `barRow`, `renderPerCore` |
| `internal/web` | `metricvalues_test.go` (new), `look_test.go` | tests |
| docs | `docs/areas/dashboard.md` | rule extended |

## Signatures (for the Dev's skeleton)

- `function numberOrDash(value, digits)` — `value.toFixed(digits)` for a finite number, otherwise `'–'`.
- `function fillPercent(value)` — a finite value clamped to 0 … 100 with one decimal (`'12.4'`), otherwise `'0.0'`.
- Changed body, same signature: `function levelName(value, warn, crit)`, `function fmtBytes(bytes)`,
  `function renderGauge(canvasId, valueId, value, warnPercent, critPercent)`,
  `function renderBar(barId, pctId, bytesId, value, warn, crit, bytesText)`,
  `function barRow(name, pct, warn, crit, bytesText)`, `function renderPerCore(values, warn, crit)`.

The skeleton holds nothing real yet: every test of this plan fails on it except AC5's finite-value checks.

## Test files

- `internal/web/metricvalues_test.go` (new).

Existing test code that the change affects: `internal/web/look_test.go` `checkRenderBar` (line 70) and
`checkBarRow` (line 93) require the old `toFixed` literals; the Tester adapts them to
`setText(pctId, numberOrDash(value, 1) + ' %')` and `numberOrDash(pct, 1) + '%'`. Kept unchanged, checked against
the new criteria: `percore_test.go` (`TestBrowser_PerCoreNonNumber_AC3`: same output through `fillPercent`),
`temperature_test.go` (presence checks stay), `look_test.go` line 823 (call shape stays), `statusdot_test.go`
(a failed request still shows "Connection error").

Files of the change no unit test can cover: none — `app.js` runs in the browser tests and is excluded from the
coverage measure already (`sonar.coverage.exclusions`, `COVERAGE_PATHSPECS` is `*.go`).

## Areas

- `docs/areas/dashboard.md` (+45 words; 4030 words now, within `AREA_MAX_WORDS`): in *Value coloring*, the per-core sentence on non-numbers becomes one rule
  for all covered fields (number `–` with unit, level `ok`, empty bar or gauge, the rest of the poll renders), plus
  a sentence that a byte size that is not a finite number shows `–` and an empty bar for a negative percentage.

## Documentation updates

- `docs/areas/dashboard.md` (Dev): as *Areas*, written against the green code.
- No `README.md`, `docs/API.md` or `docs/ARCHITECTURE.md` change: the API contract and the architecture are
  unchanged; the repository has no changelog. Sweep: `grep -n "–\|finite\|n/a"` over `docs/areas/dashboard*.md`
  and `docs/ARCHITECTURE.md` found only the per-core sentence and the temperature `n/a` rule (unchanged: it keys on
  the zone).

## Architecture check

No guarantee of `.squad/project.md` is touched: no API key, route or header change; text still goes only through
`textContent` (`xss_test.go` keeps passing). The no-fabricated-reading rule holds — a non-number shows `–`, never a
`0` value text.

## Security considerations

- [x] No limits.
- [x] No exception reaches a user-visible message; the change removes the path by which a `TypeError` turned into
  "Connection error".

## Decision records

- none: no decision beyond the obvious fix — it applies the rule #319 documented to the remaining fields.

## Out of scope / follow-ups

- Proposed issue "[Dashboard] Guard the openHAB card and uptime formatting against non-numbers": the openHAB card's
  `st.process.rss_percent_of_ram.toFixed(1)` (line 1660) throws on a non-number outside `renderMetrics`, and
  `fmtUptime` renders `NaNm` for a string. Body: same failure class as #330 on `/api/v1/openhab` and
  `uptime_seconds`; show `–` / `n/a` as the card's rules say.
- The detail chart's `fmt` functions (lines 1091–1109) read `/api/v1/history` points, not the snapshot; they stay
  out of this issue's scope (`renderMetrics`) and belong in the follow-up above if the Product Manager wants them.

## Challenge notes

Devil's Advocate, plan mode: challenge of /home/user/PiMonitor/specs/issue-330/plan.md

I checked the plan's claims in /home/user/PiMonitor/internal/web/assets/app.js and they hold:
- **Unguarded `toFixed` calls:** lines 391, 408, 417, 418, 1204, 1210, 1214, 1231 and 1241.
- **`fmtBytes`:** at lines 285–294 it only checks for `undefined`/`null`, so a string byte value reaches `v.toFixed` and throws.
- **Why the page shows "Connection error":** in `pollMetrics` (lines 1730–1742) `renderMetrics` and `setPollState('ok', …)` sit inside one `try`, so a throw lands in the `catch`.
- **Theme switch:** line 112 re-runs `renderMetrics` on a theme change.
- **Old text literals:** `look_test.go` lines 70 and 93 require the old `toFixed` texts, and the plan already has the Tester adapt them.
- **AC4 and AC5 values match the test fixture:** /home/user/PiMonitor/internal/web/testhelpers_test.go lines 163–170 give CPU 25, load1 0.5, memory 50 %, disk 25 % and swap 256 MB of 1 GB. So `· – / 1.0 GB` for swap is correct.
- **`levelName` callers:** guarding inside `levelName` changes nothing for other callers. Its only callers are `levelClass`, the per-core meter (which already guards) and the five metric sites (lines 238, 393, 409, 1202, 1208, 1219).
- **Spark-caption test:** `sparkcaption_test.go` lines 509–521 forbid `toFixed(` only inside the caption functions. A `numberOrDash` helper in the *Number formats* block does not trip it.

On the plan's choices:
- **Need:** a change is warranted.
- **Scope:** `renderGauge` and `fmtBytes` are sibling paths with the same defect and belong in this change. Leaving the openHAB card and the detail chart to a follow-up is reasonable.
- **Tier:** standard fits.
- **Approach:** a shared helper plus the guard inside `levelName` is the simplest option that keeps #319's rule. #319's rule is that a numeric string counts as no number.

Objections:

1. **minor: AC4 is wrong for the memory pair, and step 6 alone still shows a fabricated "0 B".** Line 423 derives the used memory as `Math.max(0, (snap.memory.total_bytes || 0) - (snap.memory.available_bytes || 0))`, so the used size depends on the total:
   - With `total_bytes: null` the used value becomes `max(0, 0 - 2 GiB) = 0`, and the card shows `· 0 B / –`. That breaks the project rule against fabricated readings.
   - With `"x"` it becomes `NaN`, so the used size also shows `–`, and AC4's "the other size of the pair unchanged" fails.
   - With `"97"` it is coerced to a negative number and gives `0 B`.

   Instruction for the Dev: compute the used memory only when `memory.total_bytes` and `memory.available_bytes` are both finite numbers. Otherwise pass a non-finite value to `fmtBytes`, so the used size shows `–`.

   Instruction for the Tester: assert "the other size of the pair unchanged" only for the swap and disk pairs. When `memory.total_bytes` or `memory.available_bytes` is a non-number, assert that `#mem-bytes` shows `· – / –` or `· – / 4.0 GB` respectively.

   This is minor because it is a one-line guard at line 423 plus a narrower assertion, not a change to the plan's approach.
