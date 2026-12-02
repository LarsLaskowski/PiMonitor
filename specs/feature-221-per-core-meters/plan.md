# Plan: Per-core CPU usage as meters

Source: Issue #221 | [spec.md](spec.md)
Tier: standard — a new dashboard rendering (behavior change in `app.js`, `index.html`, `style.css`) that creates, changes or removes no security control.
Security areas touched: Dashboard XSS (`internal/web/assets/app.js` builds the new DOM nodes; CSP of `internal/httpapi` unchanged)

## Problem / root cause

See [spec.md](spec.md), *Problem*. The stale line it names comes from `app.js:322-324`: the text is written only
inside `if (snap.cpu.per_core_percent?.length)`, so a poll without values leaves the previous text in place.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The per-core line is a `div.metric-sub#cpu-per-core` between `#cpu-info` and `#cpu-sparkline`, filled only when values exist | `index.html:65-68`, `app.js:322-324` | confirmed |
| 2 | Levels use `>=`, crit before warn, in `levelClass` | `app.js:184-188`; `docs/ARCHITECTURE.md:240` names `levelClass` | confirmed |
| 3 | `per_core_percent` is 0–100 (clamped by the collector), omitted on the first tick and after a failed read, ordered by `cpuN` lines | `cpu.go:72-86, 135-149`; `docs/areas/metrics.md:41-52` | confirmed |
| 4 | The existing bars set `style.width` through the CSSOM under `style-src 'self'`; CSP governs style elements and attributes, not CSSOM writes, so `style.setProperty` of a custom property is allowed alike | `app.js:1122, 1153, 1386`; working dashboard | confirmed |
| 5 | `.hidden` is `display: none !important`, so it beats every theme's `display` rule | `style.css:1336-1338` | confirmed |
| 6 | `--ok-fill` is Clear `#16a34a` (= `--ok`), Console its `--text`, Berry `#16a34a` (= `--ok`), in each palette block | `style.css:42, 98, 151, 206, 258, 311, 366, 418, 471` | confirmed |
| 7 | `.sr-only` (visually hidden, still read) exists | `style.css:1075-1085` | confirmed |
| 8 | Cards flow in CSS columns: 3, 2 at ≤ 1100 px, 1 at ≤ 720 px viewport | `style.css:617-633` | confirmed |
| 9 | No rule or test depends on the CPU card's child structure, so wrapping `#cpu-overall`/`#cpu-info` is safe | `grep "> .metric\|card-cpu\|cpu-overall\|cpu-info"` over `style.css` and `internal/web/*_test.go`: only ids and the card list | confirmed |
| 10 | Console declares `font-family` in exactly one rule (`checkMonoStack`), so the meters must inherit it | `look_test.go:592-628` | confirmed |
| 11 | `app.js` is outside both coverage measures: the gate measures `*.go`, Sonar excludes `internal/web/assets/**` from coverage | `squad_settings.py:30`, `sonar-project.properties:34` | confirmed |
| 12 | `docs/areas/dashboard.md` has 4765 words (decision-check's split count) | `len(read().split())` | confirmed |
| 13 | Headless Chrome and Node 22 are in the session for the AC7 run | `/usr/bin/google-chrome`, `/opt/node22/bin/node` | confirmed |
| 14 | `:has()` with `:nth-child` and the flex wrap render as planned in Chrome | to verify: the AC7 run (Dev step 6, Reviewer step 8) | unverified |
| 15 | Label and value, as grid/flex items, are read in every theme, Berry's `%` included | AC7 run's accessibility tree: three text nodes (`C0`, `13`, `%`) per item in every theme, from the `.core-number`/`.core-unit` split; meets S5 and AC8 (step 9) | confirmed |

## Tests per criterion

All in `internal/web/percore_test.go`, static scans of the embedded assets as the package's existing tests do
(`readAsset`, `jsFunctionBody`, `parseCSSRules`, `checkWants`); the stack has no JavaScript runner, so behavior the scan
cannot reach is in the manual run below.

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestAppJS_PerCoreMeters_AC1` (`perCoreMeter` builds `li.core-meter` with label `'C' + index`, `.core-number` + `.core-unit` `%`, `.core-bar > .core-fill` by `createElement`; `renderPerCore` writes `toFixed(0)` and sets `--meter-fill` to `Math.min(Math.max(v, 0), 100)`); `TestStyleCSS_PerCoreFill_AC1` (each theme's fill reads `var(--meter-fill`: width in Clear and Console, height in Berry); manual: Reviewer, AC7 run | `internal/web/percore_test.go` |
| AC2 | `TestAppJS_PerCoreEmpty_AC2` (`renderMetrics` calls `renderPerCore` outside any `per_core_percent` condition; fewer than two values → `replaceChildren()` and class `hidden`; `index.html` container starts with `hidden`) | same |
| AC3 | `TestAppJS_PerCoreReuse_AC3` (rebuild only under `children.length !== values.length`, the update loop outside it); manual: element identity across polls in the AC7 run | same |
| AC4 | `TestAppJS_LevelName_AC4` (`levelName` order and `>=`; `levelClass` returns `'metric-' + levelName(…)`; `dataset.level` from the raw value; thresholds `cpu_warn_percent`/`cpu_crit_percent`); `TestStyleCSS_PerCoreLevels_AC4` (fills `--ok-fill`/`--warn`/`--crit`, Console's segmented with the same tokens, no meter rule reads `--ok` or `--accent`) | same |
| AC5 | `TestStyleCSS_PerCoreValueColour_AC5` (`.core-value` `--text`; `warn`/`crit` `--warn-ink`/`--crit-ink`; no theme rule colors the `ok` value otherwise) | same |
| AC6 | `TestStyleCSS_PerCoreClear_AC6`, `TestStyleCSS_PerCoreConsole_AC6`, `TestStyleCSS_PerCoreBerry_AC6` (the values of *Approach*, Berry's `%` visually hidden, not `display: none`); manual: screenshots of the AC7 run, Reviewer | same |
| AC7 | manual: Reviewer, step 8, AC7 run on the branch head (`make run`) | — |
| AC8 | `TestIndexHTML_PerCoreList_AC8` (`ul#cpu-per-core` with `role="list"` and `aria-label="CPU usage per core"`; bar `aria-hidden="true"`; label and value by `textContent`); manual: accessibility tree in the AC7 run | same |
| AC9 | `TestAppJS_PerCoreNoAlerts_AC9` (`renderPerCore`/`perCoreMeter` reference no `badge-`, `alert-banner` or alert renderer) | same |
| AC10 | `TestAppJS_PerCoreNoInnerHTML_AC10` (no `innerHTML`, `style.width`/`height`, `setAttribute('style'`, `data-style` or theme id in either function; id `cpu-per-core` kept); existing `TestAppJS_NoInnerHTMLInterpolation`, `TestIndexHTML_NoInlineStyle_AC11` | same, `xss_test.go`, `look_test.go` |

**AC7 run (how the core count is simulated).** A Node 22 script in the session scratchpad (never committed) starts
headless Chrome with `--remote-debugging-port` against `make run` (`:8080`, `packaging/pimonitor.example.yaml`) and
uses the DevTools protocol: `Fetch.enable` on `*/api/v1/metrics` at the response stage, `Fetch.getResponseBody`,
then `Fetch.fulfillRequest` with `cpu.per_core_percent` replaced by N values and `cpu_count` set to N, N ∈ {1, 2, 4,
8, 16}; values cycle 0, 100, 85, 95, 12.4, 79.6 so every level, both clamps and E5 appear. Per theme (`localStorage`
`pimonitor-style` set, reload) and viewport width 360, 720, 721, 1100, 1101, 1440 px (one-, two-, three-column
edges) it asserts: page and card `scrollWidth` ≤ `clientWidth`; every `.core-label` and `.core-value` lies inside the
card's box and has `scrollWidth` ≤ `clientWidth`; the sparkline's width equals the card's content width; no CSP
violation in the console. It saves one screenshot per case for AC6, compares the first `li` across two polls
(`isConnected`) for AC3 and dumps `Accessibility.getFullAXTree` of the list for AC8/S5. The Dev runs it before
handing back in step 6; the Reviewer reruns it in step 8 and reads the screenshots.

## Approach

Layout is fixed by the issue's section 4; spacing it leaves open (Console's column gap, Clear's label-to-bar gap,
Berry's top margin) is free for the Dev, approved in step 9 against the mockups.

**Markup** (`index.html`): the `#cpu-overall` and `#cpu-info` divs move into `<div class="cpu-main">`, which with the
list forms `<div class="cpu-head">`; the list replaces line 67:
`<ul class="core-meters hidden" id="cpu-per-core" role="list" aria-label="CPU usage per core"></ul>`. The sparkline
stays after `.cpu-head`. In Clear and Console both wrappers are plain blocks, so the order is unchanged.

**Script** (`app.js`), private functions of the IIFE:
- `function levelName(value, warn, crit)` returns `'crit'`, `'warn'` or `'ok'` (`>=`, crit first); `levelClass`
  becomes `return 'metric-' + levelName(value, warn, crit);` — one comparison for both.
- `function perCoreMeter(index)` returns `<li class="core-meter">` holding `span.core-label` (`'C' + index`),
  `span.core-value` with `span.core-number` and `span.core-unit` (`%`), and `span.core-bar` with
  `aria-hidden="true"` holding `span.core-fill`.
- `function renderPerCore(values, warn, crit)`: fewer than two values (missing, empty, one) → `replaceChildren()` and
  add `hidden`; else remove `hidden`, rebuild with `perCoreMeter` only when `children.length !== values.length`, then
  per meter set `dataset.level = levelName(v, warn, crit)` on the `li`, `textContent = v.toFixed(0)` on the number and
  `style.setProperty('--meter-fill', Math.min(Math.max(v, 0), 100).toFixed(1))` on the fill
  ([0046](../../docs/decisions/0046-meter-fill-as-custom-property.md)).
- `renderMetrics` replaces lines 322-324 by an unconditional
  `renderPerCore(snap.cpu.per_core_percent, t.cpu_warn_percent, t.cpu_crit_percent)`.

**Stylesheet** (`style.css`), unscoped rules = Clear:
- `.core-meters`: no list style, padding 0, margin-top 12px, `display: grid`,
  `grid-template-columns: repeat(auto-fill, minmax(64px, 1fr))`, gap 12px.
- `.core-meter`: grid, areas `"label value" "bar bar"`, `min-width: 0`. `.core-label` 12px `--muted`; `.core-value`
  12px weight 600 `--text`, `tabular-nums`; `.core-meter[data-level="warn"|"crit"] .core-value` `--warn-ink`/`--crit-ink`.
- `.core-bar` 4px high, radius 999px, `--track`, `overflow: hidden`; `.core-fill` block, full height,
  `width: calc(var(--meter-fill, 0) * 1%)`, `--ok-fill`, `transition: width 0.4s ease`; `warn`/`crit` fills `--warn`/`--crit`.

Console (`:root[data-style="console"]`, no `font-family`: the one mono rule is inherited, fact 10):
- `.core-meters` one column, row gap 6px, margin-top 10px; `.core-meters:has(> .core-meter:nth-child(9))` two columns.
- `.core-meter` columns `24px 1fr 40px`, areas `"label bar value"`, centred; label and value 12px, value right-aligned.
- `.core-bar` 8px high, radius 0, `repeating-linear-gradient(90deg, var(--track) 0 4px, transparent 4px 6px)`; the
  fill the same pattern in `--ok-fill`/`--warn`/`--crit`, radius 0, both from the bar's left edge.

Berry (`:root[data-style="berry"]`, no `!important`):
- `.cpu-head` flex, wrap, centred, column gap free; `.cpu-main` `flex: 1 0 auto`, `max-width: 100%` (a long `cpu_model` line overflowed at 360/721 px; step 9); the list a wrapping flex row with
  gap 12px and margin-top 0 beside the value; `.core-meters:has(> .core-meter:nth-child(5))` takes `flex-basis: 100%`
  (below the value and its sub line). A narrow card wraps by the flex wrap alone; without `:has()` support the block
  still wraps when it does not fit.
- `.core-meter` grid, areas `"value" "bar" "label"`, centred; value 11px weight 650; label 11px `--muted`;
  `.core-unit` takes the `.sr-only` declarations (read, not shown).
- `.core-bar` 10px wide, 44px high, radius 999px, `position: relative`; `.core-fill` absolute at the bottom, full
  width, `height: calc(var(--meter-fill, 0) * 1%)`, `transition: height 0.4s ease`.

Early draft PR: no

## Options considered

- Fill as `style.width`, `transform` scale, or one custom property: custom property chosen; the others lose as
  [0046](../../docs/decisions/0046-meter-fill-as-custom-property.md) says.
- Core-count layouts by a class the script sets: loses, it puts theme thresholds into the script (0046).
- Berry's beside/below switch by a grid on the card with media-query breakpoints: loses — the card width follows the
  column count and the viewport, so each breakpoint would have to guess the fit; the wrapper with flex wrap wraps
  exactly when it does not fit and needs no breakpoint.
- Level as the existing `metric-*` class on the `li`: loses — `.metric-ok` colors the whole meter `--ok-ink` in Clear
  and has Console overrides, which AC5 would have to undo; a `data-level` attribute collides with nothing.
- Rebuild the list every poll: excluded by the issue (flicker, no transition).

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/index.html` | `.cpu-head`/`.cpu-main` wrappers, list container |
| `internal/web` | `assets/app.js` | `levelName`, `perCoreMeter`, `renderPerCore`; `levelClass`, `renderMetrics` |
| `internal/web` | `assets/style.css` | meter rules: unscoped, Console, Berry |
| `internal/web` | `percore_test.go` (new) | the tests above |

## Signatures (for the Dev's skeleton)

None: no Go API changes; the page-script functions are private to the IIFE and described in *Approach*. Step 4 has
nothing to build; the tests fail on today's assets because the functions, classes and rules do not exist yet.

## Test files

`internal/web/percore_test.go`, a topic file beside the package's other asset tests (`look_test.go`,
`thresholds_test.go`): the assets have no Go source file of their own.

Existing test code that calls a changed signature: none (no test reads `levelClass` or `cpu-per-core`).

Existing test adapted (decided in step 6, owner Tester): `TestStyleCSS_MainUsesFlatMultiColumnLayout`
(`layout_test.go:495`) forbade `grid-template-columns` anywhere in `style.css`, which the per-core lists need. It is
narrowed to what it guards — `main`'s layout: no rule whose selector is `main` (or ends in ` main`, a theme override),
in the base sheet or any `@media` block, sets `grid-template-columns` or `display: grid`; its other checks stay.

Files no unit test can cover: `app.js`, `style.css`, `index.html` behavior beyond the static scans — already outside
both coverage measures (fact 11); no new exclusion or record.

## Areas

`docs/areas/dashboard.md (+190 words)`: 4765 now, 4955 after — under `AREA_MAX_WORDS` (5000), so no split now; the
Dev keeps to the budget (Rendering ≈ +80, Value coloring ≈ +40, Look ≈ +60, Related decisions +10). The next
dashboard change will need the split (Mode, Theme and Look into an area of their own).

## Documentation updates

All Dev, written against the code once green:
- `docs/areas/dashboard.md`: *Rendering* — the per-core list (two or more values, label, whole-number value, bar
  clamped, empty and hidden otherwise, reused until the count changes, list name, bars hidden); *Value coloring* —
  each core against the CPU thresholds, value text colored only at `warn`/`crit`, independent of alerts; *Look* — the
  three renderings and their wrap rules (Console two columns above eight, Berry below the value above four or when
  narrow); *Related decisions* — 0046.
- `docs/ARCHITECTURE.md:240-241`: the comparison now lives in `levelName`, which `levelClass` and the meters use.
- `README.md:22`: "overall usage and per-core meters"; regenerate `docs/dashboard.png`,
  `docs/dashboard-console-light.png`, `docs/dashboard-console-dark.png`, `docs/dashboard-berry-light.png`,
  `docs/dashboard-berry-dark.png` at their current pixel sizes with headless Chrome against `make run`.
- No changelog file exists; the PR template asks for nothing else here.
- *Image build check* (embedded files change): Dev runs `GOFLAGS=-mod=readonly GOPROXY=off go build ./...` after
  `go mod download`, before the review.

## Architecture check

No guarantee of `.squad/project.md` is touched: no API, config or server change; the dashboard stays a client of
`/api/v1/metrics` and `/api/v1/config`; CSP unchanged and respected (CSSOM only, fact 4); no `innerHTML`.
`docs/ARCHITECTURE.md` changes only the function name at line 240.

## Security considerations

- [x] No limits: no parsed input gains a limit; values are numbers from the existing JSON, written as `textContent`.
- [x] Exceptions: none new. A non-number value would throw in `toFixed` as today's line already does; the server
  sends only numbers (`[]float64`).

## Decision records

- `docs/decisions/0046-meter-fill-as-custom-property.md` (Proposed)

## Out of scope / follow-ups

- Moving the existing bars to `--meter-fill` (0046, *Consequences*).
- Splitting `docs/areas/dashboard.md` (see *Areas*).

## Challenge notes

Devil's Advocate, plan challenge, feature 221 (per-core meters). Work folder: /home/user/PiMonitor/specs/feature-221-per-core-meters/

The plan holds up on substance. I checked these claims in the code and found them correct:
- The stale line comes from the guarded `setText` at `internal/web/assets/app.js:322-324`.
- `levelClass` (`app.js:184-188`) can become `'metric-' + levelName(...)` safely. Its callers at 321, 338, 1114, 1120 and 1131 only compare the result to `'metric-ok'`, and no test reads `levelClass` or `cpu-per-core`.
- No test or CSS rule depends on the CPU card's child structure. `.metric-value` and `.metric-sub` are styled by class only (`style.css:805, 818, 1670, 1688, 1888, 1905`). The test references are ids only (`look_test.go:810, 818`; `layout_test.go:52, 375`).
- `transition: width 0.4s ease` matches the existing bars (`style.css:931`).
- `AREA_MAX_WORDS` is 5000 (`squad_settings.py:38`), and `dashboard.md` has 4765 words today.
- `app.js` is outside the coverage gate (`COVERAGE_PATHSPECS = ["*.go"]`).
- Writing a custom property through the CSSOM is not governed by `style-src`.

All four objections are minor and need no change to the plan.

1. minor — Decision record 0046 contradicts the plan about Berry without `:has()` support. Why it matters: the record would state a fallback the code does not have.
   - `docs/decisions/0046-meter-fill-as-custom-property.md`, *Consequences*: "The rule without `:has()` is the one that always fits (Console one column, Berry's block below the value)".
   - The plan (*Approach*, Berry) keeps the list beside the value by default (`margin-top 0`, flex wrap). It moves the list below only through `.core-meters:has(> .core-meter:nth-child(5))`, so without `:has()` the block stays beside the value and wraps only when it does not fit.
   - Instruction (Dev): reword the record's sentence to that behavior, or make the default rule "below" and the `:has()` rule "beside". Keep the record and `docs/areas/dashboard.md` *Look* in agreement.

2. minor — The AC7 run's values do not exercise the clamp (E4). Why it matters: the run would not show the clamp working.
   - The plan says the values "cycle 0, 100, 85, 95, 12.4, 79.6 so every level, both clamps and E5 appear". All of them lie inside 0 … 100, so no value is clamped.
   - Instruction (Dev, Reviewer): add one value above 100 (e.g. 104.2) and one below 0 (e.g. -2) to the cycle. Check that each bar shows the clamped extent, the text shows the rounded value as received, and the label and value are not clipped.

3. minor — The AC7 run would break the metrics response. Why it matters: as written it would make the page fail its poll in a way unrelated to the feature.
   - `internal/httpapi/middleware.go:136-160` gzips responses for clients that accept gzip, and headless Chrome does. `Fetch.getResponseBody` returns the decoded body.
   - Instruction (Dev): when calling `Fetch.fulfillRequest` with the rewritten JSON, drop `Content-Encoding` and `Content-Length` from the copied response headers.

4. minor — The AC7 run would only test the long CPU-model sub line from this session. Why it matters: on a real Pi the sub line is often much shorter, which changes where Berry places the meters.
   - Berry's beside/below placement depends on the width of `.cpu-main`, whose `flex: 1 0 auto` basis is the max-content of `#cpu-info`.
   - That line holds `system.cpu_model` (`app.js:327-329`). In this session it is "Intel(R) Xeon(R) Processor @ 2.10GHz". On a Pi it is "ARMv8 Processor rev 1 (v8l)" or empty, because some Pi kernels omit `model name` (`collector/sysinfo.go:89-104`; `sysinfo_test.go:81, 90`).
   - Instruction (Dev): in the interception, also run each Berry case once with `system.cpu_model` set to "" and once with "ARMv8 Processor rev 1 (v8l)". This tests the four-core beside layout with the short sub line real Pis show.
