# Plan: Console Color detail chart keeps Console's fill alpha

Source: Issue #318
Tier: standard — a rendering behavior change in the dashboard scripts and stylesheet (a new parameter of `themeNumber`, a new palette token), no security control.
Security areas touched: none

## Problem / root cause

`sparkStyle()` (`internal/web/assets/chart.js:10-22`) reads `fillAlpha: themeNumber('--spark-fill-alpha', 0, 1)`, and
`themeNumber` (`internal/web/assets/theme-init.js:49-53`) calls `themeValue(name)` without an element, so it always
reads the document root. Console Color's own palette blocks (`style.css:518`, `:534`, `:551`) set the root
`--spark-fill-alpha` to the card sparkline value 0.12 / 0.14, so the detail chart (`#detail-chart`, in
`dialog#detail-modal`, outside every card) is filled at that alpha instead of Console's 0.07 / 0.09
(`style.css:205`, `:259`, `:314`). Its colour is right because `drawSparkline` reads `themeColor('--accent', canvas)`
(`chart.js:110`).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `themeNumber` and `themeKeyword` read only the root; `themeColor` takes an element | `theme-init.js:34-60` | confirmed |
| 2 | `drawSparkline` calls `sparkStyle()` without the canvas; `fillSparkline` applies `style.fillAlpha` as `globalAlpha` before `ctx.fill()` | `chart.js:138`, `chart.js:77-78` | confirmed |
| 3 | The only callers of `drawSparkline` are `#detail-chart`, `#cpu-sparkline`, `#temp-sparkline`; no other renderer uses a fill alpha | `app.js:1108`, `:1380-1381`; `globalAlpha` only at `chart.js:77` | confirmed |
| 4 | `#detail-chart` sits in `dialog#detail-modal`, outside every `section.card`; the two sparklines sit in `#card-cpu` and `#card-temperature` | `index.html:184-196`, `:63-72`, `:93-97` | confirmed |
| 5 | The issue's line references in `style.css` (`:536`, `:590`, `:645`) predate #327 (issue #316): Console Color's three blocks now hold only its 13 overrides, Console's tokens come from the `data-style\|="console"` blocks | `style.css:174`, `:228`, `:283`, `:500-555`; `TestStyleCSS_ConsolePaletteWrittenOnce_AC2`; the issue's cause holds | confirmed |
| 6 | A token declared in both Console's and Console Color's block that is not in `consoleColorOverrides` fails `tokensDeclaredOnceProblems`, so the issue's step 2 (Console Color's blocks set `--spark-fill-alpha` to Console's values) would break the #316 layout | `palette_test.go:2010-2021`, `:1791-1795` | confirmed |
| 7 | Inside a Console Color card `--accent` and `--ok-fill` already come from `var(--card-accent)` and the canvas computes them | `style.css:2359-2363`; `themeColor('--accent', canvas)` | confirmed |
| 8 | A theme or mode change redraws the open detail chart: `applyStyle` and the mode paths call `repaintCanvases` → `renderHistory` → `renderDetailChart` | `app.js:111-124`, `:1398-1401`; `themeChoiceDetailChart` (`theme_test.go:1355-1370`) | confirmed |
| 9 | Every palette block of Clear, Console and Berry holds Clear's light key set (51 tokens); tokens read only by Console Color are declared with a neutral value elsewhere (`--strip-tint`, `--track-tint` 0 %) | `palette_test.go:227-290`, `:916`, `:1307`; `checkTintsZero` (`:2290`) | confirmed |
| 10 | Decisions 0048 and 0049 are unreleased (added after `v1.4.1`) | `git merge-base --is-ancestor` of their adding commits against `v1.4.1` (`8f1a81f`): not contained | confirmed |
| 11 | The Go coverage gate measures only `*.go` lines; the scripts are run by the `TestBrowser_` tests | `squad_settings.py:30-31`; `.squad/stack.md`, *Layout* | confirmed |

## Acceptance criteria

- AC1: With Console Color active, the detail chart's area fill is drawn with alpha 0.07 (light) / 0.09 (dark, explicit
  and OS) in the colour of the root `--text`; with Console active it is drawn the same way.
- AC2: With Console Color active, the CPU and temperature sparklines inside their cards keep fill alpha 0.12 (light) /
  0.14 (dark) in their card accent (`--accent-cpu`, `--accent-temperature`).
- AC3: In Clear (0.28 / 0.30), Console (0.07 / 0.09) and Berry (0.26 / 0.30) both sparklines and the detail chart use
  the same fill alpha as before; outside Console Color `--card-spark-fill-alpha` equals the block's
  `--spark-fill-alpha`, and only the Console Color card rule reads it.
- AC4: Every palette block of Clear, Console and Berry declares Clear's light key set including
  `--card-spark-fill-alpha`; Console Color's three blocks hold exactly its 13 overrides, `--card-spark-fill-alpha`
  in place of `--spark-fill-alpha`.
- AC5: `themeNumber(name, min, max, el)` returns the number of `el`'s computed value; without `el` the root's; an
  empty, unparseable or out-of-range value yields `DRAWING_FALLBACKS[name]` (Clear's value), `0` within range is used.
- AC6: Switching theme or mode while the detail dialog is open redraws the detail chart with the new theme's alpha.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_DetailChartFillAlpha_AC1`: for `console-color` and `console`, each of the four `paletteStates`, CPU detail opened (`#card-cpu` click), the first recorded fill of `#detail-chart`'s latest draw has alpha 0.07 / 0.09 (±1e-6) and fill style equal to the root's computed `--text` | `internal/web/chart_test.go` |
| AC2 | `TestBrowser_CardSparklineFillAlpha_AC2`: `console-color`, four `paletteStates`: first fill of `#cpu-sparkline` and `#temp-sparkline` at 0.12 / 0.14 and in the computed `--accent-cpu` / `--accent-temperature` | `internal/web/chart_test.go` |
| AC3 | `TestBrowser_SparklineFillAlphaOtherThemes_AC3` (Clear, Console, Berry × four states: the three canvases at the table values of AC3); `TestStyleCSS_CardSparkFillAlpha_AC3` (nine blocks: `--card-spark-fill-alpha` = `--spark-fill-alpha`; the only rule whose value reads `var(--card-spark-fill-alpha)` is `:root[data-style="console-color"] .card`, declaring `--spark-fill-alpha` with it; plus a fixture case that the check reports an unscoped read) | `internal/web/chart_test.go`, `internal/web/palette_test.go` |
| AC4 | adapted: `TestStyleCSS_PaletteBlocks_AC2`, `TestStyleCSS_ConsolePalette_AC2`, `TestStyleCSS_BerryPalette_AC2`, `TestStyleCSS_ConsoleColorPalette_AC2`, `TestStyleCSS_ConsoleVariantEffectivePalette_AC1`, `TestStyleCSS_ConsolePaletteWrittenOnce_AC2` through their fixtures (below); `TestStyleCSS_ThemeTokenSets_AC10` and `TestBrowser_PaletteTokens_AC1` unchanged, they read Clear's key set | `internal/web/palette_test.go` |
| AC5 | `TestBrowser_ThemeNumber_AC5`: page with `console` stored (root 0.07); a probe element appended to `body` with inline `--spark-fill-alpha` of `0.5` → 0.5, `0` → 0, `abc` → 0.28, `2` → 0.28, empty (`--spark-fill-alpha: ;`) → 0.28; no element → 0.07 | `internal/web/theme_test.go` |
| AC6 | `TestBrowser_DetailChartAlphaOnSwitch_AC6`: Clear, no stored mode, OS light; CPU detail opened → 0.28; theme radio `console-color` (as `themeChoiceDetailChart`) → 0.07; `setScheme("dark")` → 0.09; radio `clear` → 0.30; each value from the latest draw of `#detail-chart` | `internal/web/chart_test.go` |

Each browser test fails, rather than passes vacuously, when the canvas recorded no fill in its latest draw.

## Approach

1. `theme-init.js`: `themeNumber(name, min, max, el)` passes `el` to `themeValue(name, el)`; `themeValue`'s default
   parameter keeps the root when `el` is `undefined`, so `gauge.js:53` and the other callers stay root reads. Doc
   comment as `themeColor`'s. `themeKeyword` and `DRAWING_FALLBACKS` are unchanged.
2. `chart.js`: `sparkStyle(canvas)` reads `fillAlpha: themeNumber('--spark-fill-alpha', 0, 1, canvas)`; every other
   number, keyword and colour of `sparkStyle` stays a root read (no theme sets them per card). `drawSparkline` calls
   `sparkStyle(canvas)`. Doc comment names the canvas read.
3. `style.css`, the nine blocks of Clear, Console and Berry: `--card-spark-fill-alpha` next to `--spark-fill-alpha`,
   with the same value (Clear 0.28 / 0.30, Console 0.07 / 0.09, Berry 0.26 / 0.30).
4. `style.css`, Console Color's three blocks: `--spark-fill-alpha` is replaced by `--card-spark-fill-alpha: 0.12`
   (light) / `0.14` (both dark blocks). The root `--spark-fill-alpha` then comes from Console's blocks through the
   prefix match — the issue's step 2 in effect, without writing a Console token twice (fact 6). The block's comment
   (`style.css:500-502`) names the card fill alpha.
5. `style.css`, `:root[data-style="console-color"] .card` (`:2359`): add `--spark-fill-alpha: var(--card-spark-fill-alpha);`
   beside `--accent`/`--ok-fill`; the section comment (`:2355-2358`) names it.
6. No script branches on a theme; `index.html`, `app.js` and `gauge.js` are unchanged.

Seam of the drawn alpha (Tester, `testhelpers_test.go`): `dashboardInitScript`'s `wrap` passes the context to its
note, a `fill` wrapper records `{ alpha: ctx.globalAlpha, style: ctx.fillStyle }` per call, `clearRect` resets the
list with the arcs, and `canvasDraws` gains `Fills []canvasFill` (`canvasFill{Alpha float64; Style string}`, JSON
`fills`, `alpha`, `style`). The area fill is the first `fill()` of a draw (`fillSparkline` runs before the dot).
Colours compare with `normCSS` against the computed token (Chrome serialises an opaque `fillStyle` as `#rrggbb`).

No new user-visible text.

Early draft PR: no — the browser tests run locally; nothing needs a CI run before review.

## Options considered

1. **The issue's preferred fix, with the override swapped instead of duplicated (chosen)** — §6 holds, no script knows
   a theme, the #316 layout stays one declaration per token and mode.
2. **The issue's step 2 literally: Console Color's blocks set `--spark-fill-alpha` to 0.07 / 0.09** — lost: the same
   values written twice, which `TestStyleCSS_ConsolePaletteWrittenOnce_AC2` forbids by design (0049).
3. **Keep the code, document the heavier fill in `dashboard-look.md`** (the issue's alternative) — lost: #304 §6 asks
   for the Console look on the detail chart; recorded in 0048.
4. **Per-mode literals in three `.card` rules (light, dark, OS dark) instead of a token** — lost: repeats the mode
   selectors outside the palette blocks, which alone carry per-mode values.
5. **Pass the canvas to every number and keyword of `sparkStyle` (and a `themeKeyword` element parameter)** — lost:
   no theme varies them per card, so it widens the change and the tests with no visible effect; the generic
   parameter of option 1 allows it later.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/theme-init.js` | `themeNumber` element parameter |
| `internal/web` | `assets/chart.js` | `sparkStyle(canvas)`, call site in `drawSparkline` |
| `internal/web` | `assets/style.css` | new token in 12 blocks (3 replacing), `.card` override, two comments |
| `internal/web` | `testhelpers_test.go`, `chart_test.go`, `palette_test.go`, `theme_test.go` | tests (Tester) |

## Signatures (for the Dev's skeleton)

- `function themeNumber(name, min, max, el)` (`theme-init.js`)
- `function sparkStyle(canvas)` (`chart.js`)

No other member changes; `DRAWING_FALLBACKS` gets no entry (the new token is read by CSS only).

## Test files

`internal/web/chart_test.go`, `internal/web/palette_test.go`, `internal/web/theme_test.go`, with the double in
`internal/web/testhelpers_test.go`.

Existing test code the change affects, adapted by the Tester in step 5:
- `checkSparklinePad` (`chart_test.go:153`) looks for `const style = sparkStyle();` → `sparkStyle(canvas);`.
- `checkSparklineStyle` (`chart_test.go:57-59`): its substring `themeNumber('--spark-fill-alpha'` still matches; add
  `, canvas)` to that part so the canvas read is pinned.
- `expectedTokens`, `consoleTokens`, `berryTokens` gain `--card-spark-fill-alpha` (values of step 3);
  `consoleColorOverrides` swaps `--spark-fill-alpha` for `--card-spark-fill-alpha`; `consoleColorTokens` sets
  `--card-spark-fill-alpha` to 0.12 / 0.14 and leaves `--spark-fill-alpha` at Console's; doc comments naming the
  overrides follow. The fixture of "the override check reports an extra token and a missing one" keeps working.
- `canvasDraws` and the `__pm.draws` result gain `fills` (above); existing users read only `Draws`/`Arcs`.
- `checkThemeReadersKeepRoot` (`theme_test.go:1042`, in `TestThemeInit_ColorFromElement_AC7`) pins
  `themeNumber` to `themeValue(name)`: it now requires `function themeNumber(name, min, max, el)` and
  `themeValue(name, el)` in its body, `themeKeyword` still `themeValue(name)` only (added in step 6, decide).
- `checkTintsZero`, `gauge_test.go:145`, `:320` and `drawingReads` are unaffected (`themeReaderRE` matches a fourth
  argument).

Files of the change no unit test can cover: none (the scripts and the stylesheet are run by the browser tests;
the Go coverage gate does not measure them, fact 11).

## Areas

- `docs/areas/dashboard-look.md` (2428 words, +50 words): *Look* — Console Color's blocks hold
  `--card-spark-fill-alpha` 0.12 / 0.14 instead of `--spark-fill-alpha`; the "Every theme's palette also declares"
  bullet adds `--card-spark-fill-alpha` (equal to the theme's `--spark-fill-alpha`, read by Console Color's card rule
  only); the renderer bullet (`:79-81`): `themeNumber` also reads a given element, `--spark-fill-alpha` is read from
  the sparkline's canvas, the other numbers and keywords from the root; the Console Color paragraph (`:101-103`):
  inside a card `--spark-fill-alpha` is the card value too, the detail chart keeps `--text` and Console's fill alpha.

## Documentation updates

- `docs/areas/dashboard-look.md` — Dev, as *Areas*.
- `internal/web/assets/style.css` comments (`:500-502`, `:2355-2358`) — Dev, with the code.
- `docs/UNIT_TESTS.md` (Test doubles +6 words) — Tester: the `openDashboard` line says "counted canvas draws and the
  alpha and colour of each fill"; the browser-test paragraph (`:63-64`) likewise ("counts the draws of each canvas and
  records each fill's alpha and colour").
- Decisions 0048 (decision and a consequence) and 0049 (context: the override is `--card-spark-fill-alpha`, 52
  tokens) — edited in place by the Lead in this step.
- `README.md`, `docs/ARCHITECTURE.md`, `docs/API.md`: none (sweep for `spark-fill-alpha`, `strip-tint`, "detail
  chart": no hits outside the area document and the records). No changelog file; the PR's release-notes label is
  the orchestrator's.

## Architecture check

No guarantee of `.squad/project.md` is touched: no API, configuration, collector or privilege change; `app.js` keeps
building nodes without `.innerHTML`; the CSP is unchanged (no inline style or script). "No theme-specific branch in
a script" (#304) holds: the change to `themeNumber` is generic.

## Security considerations

- [x] Byte or length limits on parsed input: no limits.
- [x] Exceptions reaching a user-visible message: none.

## Decision records

- `docs/decisions/0048-console-color-ok-in-per-card-accent.md` (Accepted, unreleased) — extended in place: the
  sparkline fill alpha is a card value, the root keeps Console's; the rejected documentation-only alternative.
- `docs/decisions/0049-console-rules-shared-by-id-prefix.md` (Accepted, unreleased) — context updated to the new
  override name and token count.

## Out of scope / follow-ups

- `themeKeyword` element reads and the per-card reading of other sparkline numbers (option 5).

## Challenge notes

The plan holds up. I checked its factual claims against the code and all of them are true: `themeNumber` only reads the root (`internal/web/assets/theme-init.js:49-53`), `sparkStyle()` is called without the canvas (`chart.js:10-22`, `:138`), and the fill alpha is applied only at `chart.js:77`. `#detail-chart` sits in `dialog#detail-modal` (`index.html:184-196`), outside every `section.card`. Console Color's three blocks declare `--spark-fill-alpha` 0.12 / 0.14 (`style.css:518`, `:534`, `:551`) and Console's declare 0.07 / 0.09 through `data-style|="console"` (`:205`, `:259`, `:314`). The card rule is at `style.css:2359-2363`, and `tokensDeclaredOnceProblems` is at `palette_test.go:2010`.

Swapping the override for `--card-spark-fill-alpha` instead of writing it twice fits the #316 layout and needs no theme branch in a script. The tier, the scope and the options are sound. I found no major objections and two minor ones, written as instructions for the Tester and Dev:

1. **minor — keep the bounds check working after the 4th argument is added.** The plan says the existing readers are unaffected because `themeReaderRE` accepts a fourth argument. That holds for `themeReaderRE` (`theme_test.go:30`), but `numberReads` uses `themeNumberReadRE` (`theme_test.go:700`): `themeNumber\(\s*'(--[a-z-]+)'\s*,\s*(-?[0-9.]+)\s*,\s*(-?[0-9.]+)\s*\)`. It requires `)` right after the max, so it will stop matching `themeNumber('--spark-fill-alpha', 0, 1, canvas)`. No current test fails, because `--spark-fill-alpha` is not in `newDrawingReads` (`theme_test.go:705-712`) or in `checkNumberBounds`' list (`:838-840`). The [0, 1] bounds would just drop out of `numberReads` without any test failing. Tester: let `themeNumberReadRE` accept an optional `\s*,\s*[A-Za-z_]+` before the closing `)`. Then add a case asserting that `numberReads(t)["--spark-fill-alpha"]` is [0 1].

2. **minor — set up the empty case of `TestBrowser_ThemeNumber_AC5` so it really is empty.** The plan sets the empty case as `--spark-fill-alpha: ;` on a probe inside a `console` page (root 0.07). If the probe is set with `style.setProperty('--spark-fill-alpha', '')`, the browser removes the declaration instead. The probe then inherits the root's 0.07, and the expected 0.28 fallback would fail for the wrong reason. Set the empty value with a declaration that keeps it, such as `probe.style.cssText = '--spark-fill-alpha: ;'`. Before checking the fallback, assert that the probe's own computed value is the empty string. I have not run this in the browser, so the requirement is that the test proves an empty value reached the probe, not that a particular API is used.
