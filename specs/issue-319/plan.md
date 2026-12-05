# Plan: Theme and per-core code: innerHTML clear, registry access, unguarded core values

Source: Issue #319
Tier: standard — `renderPerCore` gets a new branch for non-numeric core values (a behavior change: today a poll with one throws and shows "Connection error"), which keeps malformed input from breaking the page and creates no security control.
Security areas touched: Dashboard XSS (`internal/web/assets/app.js`: one `innerHTML` clear in `buildStylePicker` replaced by `replaceChildren()`; `xss_test.go` stays as is)

## Problem / root cause

1. `buildStylePicker` (`internal/web/assets/app.js:145`) empties `#style-options` with `options.innerHTML = ''`, the
   one clear of the theme code that still goes through `innerHTML`.
2. The default theme id is read as `PIMONITOR_THEMES[0]?.id` in `activeStyle` (`app.js:106`) and `applyStyle`
   (`app.js:119`), but as `PIMONITOR_THEMES[0].id` in `theme-init.js:86`. The registry is frozen and never empty
   (#218 AC9 test `registryProblems`), so the optional chaining only hides a broken registry as `undefined`.
3. `renderPerCore` (`app.js:224-241`) calls `v.toFixed(0)` and `Math.min(Math.max(v, 0), 100).toFixed(1)` on every
   element of `per_core_percent`. For `null` or a string this throws a `TypeError` inside `renderMetrics`
   (`app.js:375`); the rest of `renderMetrics` (load gauges, temperature, memory, disks, network, system, updates,
   Pi-hole) is skipped, and the `catch` of `pollMetrics` (`app.js:1638-1650`) overwrites the subtitle, which
   `renderMetrics` had already set to `Last updated …` (`app.js:363-364`), with `Connection error`.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `buildStylePicker` clears with `options.innerHTML = ''`; the other clears are at :646, :928, :1213 | `grep -n innerHTML app.js` → 145, 646, 928, 1213 | confirmed |
| 2 | `app.js` reads `PIMONITOR_THEMES[0]?.id` twice, `theme-init.js` reads `PIMONITOR_THEMES[0].id` once; no other asset reads index 0 | `grep -rn "PIMONITOR_THEMES\[0\]" internal/web/assets/` → app.js:106, :119, theme-init.js:86 (the issue says :85) | confirmed |
| 3 | A test already fails on an empty registry or a first id other than `clear` | `registryProblems` (`theme_test.go:382-386`), run by `TestThemeRegistry_SingleSource_AC9` "AC9 ids are unique and the default comes first" | confirmed |
| 4 | A non-number core value throws inside `renderMetrics`, and `pollMetrics` then shows `Connection error` | `app.js:236-240` (`v.toFixed`), `app.js:375` (call), `app.js:1641-1648` (`catch` → subtitle, unless 401) | confirmed |
| 5 | `levelName(null|"x", 80, 95)` already returns `ok` (`>=` on `null`/`"x"` is false); a numeric string `"97"` would give `crit` | `app.js:186-190`; JS `"97" >= 95` is true | confirmed |
| 6 | Global `isFinite("97")` is true and `"97".toFixed` is undefined, so only `Number.isFinite` (or `typeof v === 'number'` plus a finiteness test) keeps a numeric string from throwing | ECMAScript `isFinite` coerces with `ToNumber`; `Number.isFinite` does not | confirmed |
| 7 | This server never sends `null` or a string in `per_core_percent`: it is `[]float64`, and a NaN fails encoding (`500`, decision 0022), so the fix is defensive (another server version, a proxy) | `internal/collector/types.go:12`; [0022](../../docs/decisions/0022-unencodable-v1-response-answers-500.md) | confirmed |
| 8 | `fakeProvider` cannot serve `null` or `"x"` per core (typed `[]float64`), so the AC3 test needs a seam that edits the JSON the page receives | `testhelpers_test.go` (`setPerCore`), `app.js:326` calls the global `fetch` at call time | confirmed |
| 9 | The meters' CSS reads `--meter-fill` with a default of 0 | `style.css:2226`, `:2359` | confirmed |
| 10 | `renderPerCore` is guarded by text checks that forbid `innerHTML`, `clear`, `alert`, `badge`, `banner`, … in its body and want exactly one `setProperty(` | `percore_test.go:277-303` | confirmed |
| 11 | The dashboard already shows `–` (U+2013) for a missing value | `app.js:276`, `:292`, `:654` | confirmed |

## Acceptance criteria

- AC1: `buildStylePicker` empties `#style-options` without `innerHTML`. The picker lists every registered theme once,
  in registry order, with the active theme's radio checked — also when the layout dialog is opened a second time.
- AC2: `theme-init.js` and `app.js` read the default theme id in the same form, `PIMONITOR_THEMES[0].id`, without
  optional chaining; a test fails if the registry is empty or its first id is not `clear`.
- AC3: After a metrics poll whose `cpu.per_core_percent` is `[12.4, null, "x", 55]`, four meters exist; the 2nd and
  3rd show `–` (U+2013) as their number, `--meter-fill` `0.0` (an empty bar) and level `ok`; the 1st and 4th show `12`
  and `55`; everything after the meters is still rendered in the same poll (`#sys-kernel` shows the poll's kernel
  version), and `#header-subtitle` starts with `Last updated `, not `Connection error`. A numeric string (`"97"`) is
  not a number either: it shows `–` at level `ok`.
- AC4: Finite values render exactly as before (#221 AC1–AC5: label, whole number, fill clamped to 0 … 100, level,
  meter reuse).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_StylePickerRebuilt_AC1` — "AC1 opening the layout dialog twice lists each theme once in registry order with the active one checked" (stored style `ids[2]`, open, close, open; read the radios' values and the checked one each time); `TestAppJS_StylePickerClear_AC1` — "AC1 buildStylePicker clears with replaceChildren, not innerHTML" | `internal/web/theme_test.go` |
| AC2 | `TestAssets_DefaultThemeRead_AC2` — "AC2 every default-id read is PIMONITOR_THEMES[0].id" (app.js and theme-init.js each contain it, no asset contains `PIMONITOR_THEMES[0]?.`) and "AC2 the check reports an optional-chaining read" (fixture); the registry half is the existing `TestThemeRegistry_SingleSource_AC9` "AC9 ids are unique and the default comes first", unchanged | `internal/web/theme_test.go` |
| AC3 | `TestBrowser_PerCoreNonNumber_AC3` — "AC3 null and a string show a dash, an empty bar and level ok, and the poll renders on" (the AC's values, then `["97", 96]`: `–`/`0.0`/`ok` and `96`/`96.0`/`crit`), checking the meters with `meterStatesJS`, the 2nd meter's fill extent with `meterLooksJS`/`checkMeterLook(…, 0, "ok", …)` in the default theme, `#sys-kernel` and `#header-subtitle` | `internal/web/percore_test.go` |
| AC4 | existing `TestBrowser_PerCoreMeters_AC2` (subtests "AC1 AC4 …", "AC1 AC4 AC5 …", "AC3 …", "AC2 …"), unchanged, plus the 1st and 4th meters of the AC3 test | `internal/web/percore_test.go` |

## Approach

- **AC1** — `app.js:145`: `options.innerHTML = '';` becomes `options.replaceChildren();`. Nothing else in
  `buildStylePicker` changes. The pre-existing clears at :646, :928, :1213 stay (out of scope).
- **AC2** — `app.js:106` and `:119`: `PIMONITOR_THEMES[0]?.id` becomes `PIMONITOR_THEMES[0].id`. `theme-init.js`
  stays.
- **AC3** — in `renderPerCore`'s `forEach`, per value: `const ok = Number.isFinite(v);` then level
  `ok ? levelName(v, warn, crit) : 'ok'`, number `ok ? v.toFixed(0) : '–'`, and one `setProperty('--meter-fill', …)`
  call whose value is `(ok ? Math.min(Math.max(v, 0), 100) : 0).toFixed(1)` — still exactly one `setProperty(` in
  the body (fact 10). The body must not contain the words the existing guards forbid (`clear`, `alert`, `badge`,
  `banner`, `innerHTML`, …) — also not in a comment. The count check (`values.length < 2`, rebuild on a changed
  count) is unchanged; the guard is per element, so labels keep their core index. No change to DOM structure,
  classes or CSS.
- **AC3 test seam** (local to `percore_test.go`, no change of the shared doubles): a helper
  `pollPatchedMetrics(t, p, patch string)` evaluates in the page a wrapper of `window.fetch` that, for a URL ending in
  `/api/v1/metrics`, parses the real response, applies the JavaScript statement `patch` to it as `j` (e.g.
  `j.cpu.per_core_percent = [12.4, null, "x", 55]; j.system.kernel_version = "probe-319";`), and returns
  `new Response(JSON.stringify(j), {status, headers})`; then `p.fire(t, 5000)`. The test sets four finite values on
  the provider first (`setPerCore`), so the count stays four. The previous subtitle is set to a marker before the
  poll, so the check proves the poll wrote `Last updated …`.
- No new user-visible layout: the dash takes the number's place in the existing `.core-number` span.

Early draft PR: no

## Options considered

- **Per-element guard in `renderPerCore` (chosen)** — each meter shows exactly what its own value allows; labels and
  count stay aligned with the cores.
- **Drop non-numbers from the array before rendering** — lost: the following cores shift onto wrong labels (`C1`
  shows core 2's value), a misattributed reading, and the meter count changes.
- **`try`/`catch` around `renderPerCore` in `renderMetrics`** — lost: the meters keep the previous poll's numbers (a
  stale reading shown as current) and a real bug in the function would be swallowed.
- **Keep `?.` in all three places (item 2)** — lost: the issue recommends plain access, and `?.` turns a broken
  registry into a silent `undefined` that the registry test already rules out.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js` — `buildStylePicker`, `activeStyle`, `applyStyle`, `renderPerCore` | edits above |
| `internal/web` | `theme_test.go`, `percore_test.go` | new tests |
| docs | `docs/areas/dashboard.md` | one sentence |

## Signatures (for the Dev's skeleton)

None: no new or changed function signature; the four functions keep theirs. The skeleton holds nothing.

## Test files

`internal/web/theme_test.go` (AC1, AC2), `internal/web/percore_test.go` (AC3, AC4).

Existing test code that calls a changed signature: none. Existing tests kept unchanged:
`TestBrowser_PerCoreMeters_AC2`, `TestAppJS_PerCoreNoInnerHTML_AC10`, `TestAppJS_PerCoreNoAlerts_AC9`,
`TestAppJS_StylePickerFromRegistry_AC4`, `TestThemeRegistry_SingleSource_AC9`, `xss_test.go` — none has a non-numeric
core value or a second dialog opening as input.

Files no unit test can cover: none — `app.js` and `theme-init.js` run in the browser tests; `internal/web/assets/**`
stays under `sonar.coverage.exclusions` as before, so the *Coverage gate* concerns no changed Go production line.

## Areas

- `docs/areas/dashboard.md (+30 words)` — *Rendering*, per-core meters bullet: one sentence that a value that is not
  a finite number shows `–` with an empty bar at level `ok`, and the rest of the poll still renders.

## Documentation updates

- `docs/areas/dashboard.md` (Dev) — the sentence above, written against the green code.
- No `README.md`, `docs/ARCHITECTURE.md` or `docs/API.md` change (no API, configuration or flow change); the
  release-notes label is the orchestrator's (PR template).

## Architecture check

The guarantee "a missing hardware source yields an empty value, never a fabricated reading" is kept on the dashboard:
a non-numeric core value shows `–` and an empty bar, not 0 % and not a previous value. No API shape changes; the
no-non-empty-`innerHTML` rule of the Dashboard XSS area is strengthened by one clear fewer.

## Security considerations

- [x] No limits.
- [x] None: no exception text reaches the user; the non-numeric case no longer throws, so the subtitle shows
  `Last updated …`, and an unrelated failure still shows the fixed text `Connection error`.

The `innerHTML` clear becomes `replaceChildren()` (no markup parsed); theme names stay `textContent`.

## Decision records

- none: the issue fixes the behavior and the alternatives lose for the reasons above; the area document states it.

## Out of scope / follow-ups

- The clears at `app.js:646`, `:928`, `:1213` (issue).
- Related defect: `renderMetrics` calls `.toFixed` unguarded on `cpu.overall_percent` (`app.js:372`),
  `temperature.celsius` (`:388`), the GPU/PMIC temperatures (`:397-398`) and, through `renderBar`/`barRow`, memory, swap
  and disk percentages (`:1167-1204`); a `null` there fails the same way.
  Proposed issue — title "[Dashboard] Guard the remaining toFixed calls of renderMetrics against non-numbers", body:
  "renderMetrics calls toFixed on cpu.overall_percent, the temperatures and (via renderBar/barRow) the memory,
  swap and disk percentages without a type check; a null or string throws, skips the rest of the render and shows
  Connection error (as #319 fixed for per_core_percent). Show `–` for a non-number instead."

## Challenge notes

Plan challenge (mode `plan`) for issue #319. Work folder: /home/user/PiMonitor/specs/issue-319/plan.md

The plan holds up. I checked its factual claims in the code and they are correct:
- **innerHTML clear:** `options.innerHTML = ''` is at /home/user/PiMonitor/internal/web/assets/app.js:145. `buildStylePicker` runs every time the layout dialog opens (`openLayoutModal`, app.js:975-976), so the "open twice" test in AC1 exercises real behaviour. No test pins the old clear text: `look_test.go:1054` and `xss_test.go:21` only allow empty clears in general.
- **Default-theme reads:** `PIMONITOR_THEMES[0]?.id` appears at app.js:106 and :119, and `PIMONITOR_THEMES[0].id` at theme-init.js:86 (the issue says :85). No test matches the `?.id` text. The registry test the issue asks for already exists: `registryProblems` (theme_test.go:382-386) runs in `TestThemeRegistry_SingleSource_AC9` and fails on an empty registry or a first id other than `clear`. The registry has four themes (theme-init.js:4-7), so `ids[2]` is valid.
- **Per-core values:** `renderPerCore` (app.js:224-241) calls `v.toFixed` with no check. `renderMetrics` sets the subtitle at :363-364, calls `renderPerCore` at :375 and only reaches `setText('sys-kernel', …)` later, at :420. So `#sys-kernel` is a valid "the rest still rendered" probe, and the marker-subtitle check really proves the fix: without it, the `catch` at :1641-1648 overwrites "Last updated" with "Connection error".
- **Guard text checks:** `TestAppJS_PerCoreNoInnerHTML_AC10` and `TestAppJS_PerCoreNoAlerts_AC9` (percore_test.go:277-303) forbid words such as `clear`, `berry`, `alert`, `badge`, `banner` and allow exactly one `setProperty(`. The planned body (`Number.isFinite`, one ternary inside one `setProperty`) meets them.
- **Expected values in the AC3 test:** the default thresholds are 80/95 (internal/config/config.go:298-299), so 96 gives `crit` and a non-number gives `ok`. `(0).toFixed(1)` gives `"0.0"`.
- **Test timing:** `__pm.fire` waits for the promise each fired timer returns (testhelpers_test.go:283-287). The async `pollMetrics`, and with it a `fetch` wrapper that reads and rebuilds the response, finishes before `p.fire` returns.

The only gap is in the test helper:

1. **minor** (the AC3 test may give wrong results, but the Dev can fix this inside the helper without a plan change): `pollPatchedMetrics` wraps `window.fetch`, and the AC3 test calls it twice (first the AC's values, then `["97", 96]`). Build the helper so that a second call replaces the patch instead of wrapping the already-wrapped fetch again. Either keep the original `fetch` in a page global and wrap that each time, or store the current patch in a global that one installed wrapper reads. Otherwise stacked patches run in sequence on every later poll, and a later assertion can pass or fail on an earlier patch.
