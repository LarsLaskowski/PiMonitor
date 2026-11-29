# Plan: Theme Console (light and dark)

Source: Issue #219 | [spec.md](spec.md)
Tier: standard — a new user-visible theme that changes dashboard rendering and creates, changes or removes no
security control.
Security areas touched: Dashboard XSS (`app.js` builds the metric value's number and unit as new DOM nodes)

## Problem / root cause

The feature of [spec.md](spec.md) (AC1–AC15).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The registry holds only Clear; the Theme group is hidden below two themes | `theme-init.js:3-5`; `app.js:144` | confirmed |
| 2 | Number and unit are one string | `app.js:301` (`+ ' %'`), `app.js:319` (`+ ' °C'`); `n/a` at `:322` | confirmed |
| 3 | The canvas readers read eight properties; `TestThemeInit_DrawingFallbacks_AC17` ties `DRAWING_FALLBACKS` keys to the reads found by `themeReaderRE` (`theme(?:Color\|Number)`) | `theme-init.js:8-17`; `theme_test.go:25,714` | confirmed |
| 4 | `drawSparkline` draws the sparklines and the detail chart; the openHAB chart is `drawTimeChart` | `app.js:1039,1311-1312,1474` | confirmed |
| 5 | The gauge draws a 9 px arc with round caps; `gaugeColorVar` returns `--ok` for `ok`; the gauge value is HTML (`.gauge-value`, `clamp(12px, 19cqi, 18px)`) with no level class | `gauge.js`; `style.css:514-522`; `app.js:1093-1098` | confirmed |
| 6 | Tests pin Clear's drawing literals: `ctx.lineWidth = 2;` and `const lineWidth = 9;` | `chart_test.go:46`, `gauge_test.go:96,115` | confirmed |
| 7 | `colourLiterals` and `checkNoBaseTokenText` skip only Clear's blocks (`isPaletteRule`), so Console's blocks would be reported | `palette_test.go:102,308,425` | confirmed |
| 8 | `contrastFailures` parses hex only and checks `--on-accent` on `--accent` and the button tint: Console's `--accent`/`--on-accent` must be hex literals, not `var(--text)` | `palette_test.go:593-640` | confirmed |
| 9 | `registryCopyProblems` fails on a `'console'` literal in `app.js`, `chart.js`, `gauge.js`; none holds one today | `theme_test.go:444`; grep | confirmed |
| 10 | `.theme-toggle:hover` lists `var(--shadow)` in a `box-shadow` list, so a `--shadow: none` makes the declaration invalid | `style.css:208-211` | confirmed |
| 11 | Cards have no body wrapper: the `h2` is the first child, clickable cards carry `.card-clickable` and a `.card-header-btn` | `index.html:35-127` | confirmed |
| 12 | Mode and theme switches call `repaintCanvases` (metrics and history redraw) | `app.js:92-135` | confirmed |
| 13 | The assets are outside the coverage measure but Sonar analyses the JS (cognitive complexity) | `sonar-project.properties:18,34`; `COVERAGE_PATHSPECS` | confirmed |
| 14 | At 72 px with a 5 px arc and `clamp(12px, 19cqi, 18px)`, `NN.NN` at 3.1 em (0.62 em per glyph) is 42.4 px against an inner chord of 47.1 px; the narrowest margin of all widths is at 72 px | computed with the formula of `checkGaugeValueChord` | confirmed |
| 15 | `88.88` at weight 600 in the §2 stack measures at most 3.1 em; the 72 px chord allows 3.44 em | headless Chrome `measureText` in the session: Liberation Mono 3.000 em, DejaVu Sans Mono 3.010 em; the stack's other fonts are not installed here, and Menlo is DejaVu's metric twin | confirmed |
| 16 | The §1 values meet AC11 (lowest text 4.59:1, lowest fill 3.19:1) | spec, *Open questions* | confirmed |
| 17 | Records 0038 and 0042 are unreleased | `git ls-remote --tags origin` (latest v1.4.1 = `8f1a81f`), `git tag --contains b4a3c35` empty | confirmed |

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestThemeRegistry_HasConsole_AC1` (entry `console`/"Console" second; existing stored-theme and picker tests run over the registry) | `internal/web/theme_test.go` |
| AC2 | `TestStyleCSS_ConsolePalette_AC2` (three blocks, §1 values, dark blocks identical, key set equal to Clear's) | `internal/web/palette_test.go` |
| AC3 | `TestStyleCSS_ConsoleColourRule_AC3`; `TestGaugeJS_OkFill_AC3` | `internal/web/palette_test.go`; `internal/web/gauge_test.go` |
| AC4 | `TestStyleCSS_ConsoleMonospace_AC4` (the stack in one rule covering the §2 elements; no `@font-face`, no font file in `assets/`) | `internal/web/look_test.go` |
| AC5 | `TestStyleCSS_ConsoleCards_AC5` | `internal/web/look_test.go` |
| AC6 | `TestStyleCSS_ConsoleSegmentedBars_AC6` | `internal/web/look_test.go` |
| AC7 | `TestChartJS_ConsoleSparkline_AC7`; adapted `TestChartJS_Sparkline_AC7` | `internal/web/chart_test.go` |
| AC8 | `TestGaugeJS_ConsoleArc_AC8`; adapted `TestGaugeJS_ArcNeverClipped_AC8` | `internal/web/gauge_test.go` |
| AC9 | `TestAppJS_MetricValueUnit_AC9` | `internal/web/look_test.go` |
| AC10 | `TestAppJS_ThemeSwitchRedraws_AC10` | `internal/web/theme_test.go` |
| AC11 | `TestStyleCSS_ThemeContrast_AC11` | `internal/web/palette_test.go` |
| AC12 | `TestStyleCSS_ConsoleRulesScoped_AC12`; the existing Clear tests with `expectedTokens` extended; manual: orchestrator, step 9, Clear light and dark on the branch build beside `main` | `internal/web/palette_test.go` |
| AC13 | existing `xss_test.go`, `TestIndexHTML_NoInlineStyle_AC11`, the whole `internal/web` suite | `internal/web/xss_test.go`, `internal/web/look_test.go` |
| AC14 | `TestThemeInit_KeywordReader_AC14`; adapted `TestThemeInit_DrawingFallbacks_AC17` | `internal/web/theme_test.go` |
| AC15 | `TestStyleCSS_ConsoleChrome_AC15`; manual: orchestrator, step 9, Console light and dark against §4–§14 | `internal/web/look_test.go` |

## Approach

**Registry and readers (`theme-init.js`).** Add `Object.freeze({ id: 'console', name: 'Console' })` after Clear.
Add `themeKeyword(name, allowed)`: the trimmed computed value when `allowed` holds it, else
`DRAWING_FALLBACKS[name]` (no `||` default). `DRAWING_FALLBACKS` gains Clear's light value of every new read:
`--border`, `--ok-fill`, `--spark-line-width`, `--spark-shape`, `--spark-fill`, `--spark-dot`, `--spark-grid`,
`--gauge-width`, `--gauge-cap`.

**Tokens (`style.css`).** Clear's three blocks gain: `--ok-fill` (= its `--ok`), `--spark-line-width: 2`,
`--spark-shape: line`, `--spark-fill: fade`, `--spark-dot: ring`, `--spark-grid: none`, `--gauge-width: 9`,
`--gauge-cap: round`. Console's three blocks follow Clear's palette blocks, with the §1 values and, all as literals:
`--accent` and every `--accent-<card>` = the mode's `--text` hex, `--on-accent` = `--card-bg` hex, `--ok-fill` = `--text`
hex; `--shadow` and `--dialog-shadow`: `0 0 0 transparent` (fact 10); `--chip-tint: 0%`, `--btn-tint: 0%`,
`--btn-border-tint: 100%` (outlined buttons through the existing rules); `--spark-fill-alpha` 0.07 / 0.09;
`--radius-card`, `--radius-control`, `--radius-button: 6px`, `--radius-chip: 0`; `--card-padding: 0 14px 14px`;
`--gap: 12px`; `--backdrop` as Clear; `--spark-line-width: 1.5`, `--spark-shape: step`, `--spark-fill: flat`,
`--spark-dot: none`, `--spark-grid: lines`, `--gauge-width: 5`, `--gauge-cap: butt`.

**Scoped rules.** After Console's blocks, rules whose every selector starts with `:root[data-style="console"]`,
using tokens only ([0038](../../docs/decisions/0038-dashboard-mode-and-theme-as-token-overrides.md)); no unscoped rule
changes except the unit rule below. The monospace stack of §2 is written once, in one rule whose selector list names
the §2 elements. Per issue section:
- §3/AC3: `.metric-ok`, `.kv-val.metric-ok`, `.updates-table td.pkg-new` → `var(--text)`; the Pi-hole dot is
  `#pihole-status::before` (6 × 6, `var(--ok)` with `.metric-ok`, `var(--warn)` with `.metric-warn`), the only
  `--ok` in Console's rules ([0043](../../docs/decisions/0043-console-colour-only-for-warn-and-crit.md)).
- §4: `.logo-tile` hidden; title 18 px/700, subtitle 12 px muted; header buttons radius from the token, icon
  `stroke-width: 1.75`; header and `main` padding 16 px / 20 px; `body` 13 px.
- §5, §14: banner and badges — 1 px solid base colour, `color-mix(in srgb, var(--<level>) 10%, transparent)`
  background, ink text, square `::before` dot for badges and the stale badge, badge radius 0, uppercase 11 px.
- §6: the `h2` is the strip — `margin: 0 -14px 12px`, `padding: 0 14px`, 44 px min height, bottom border, text
  12 px/600/uppercase/0.08em `--text`; in `.card-clickable` the `h2` has no padding and `.card-header-btn` takes
  `padding: 0 14px`, so the whole strip is the button; `.card-icon` 14 px, no chip, `--muted`; chevron 14 px muted;
  `#card-system`, `#card-uptime` body 8 px 14px 10 px (h2 margin 8 px, padding-bottom 10 px).
- §7: `.kv-row` 13 px, 6 px padding, dashed bottom border; `.kv-val` regular weight.
- §8: `.metric-value` 30 px/600/−0.03em/1.1; `.metric-unit` 15 px/500 muted, `margin-left: 4px`,
  `::before` `content: none`; `.metric-sub` 12 px.
- §9: updates button outlined by the tokens, 13 px/600, 44 px; Pi-hole section dashed top border, sub lines 12 px.
- §10: `.bar-track` and `.bar-fill` 12 px high, radius 0, each `background: repeating-linear-gradient(90deg,
  <colour> 0 6px, transparent 6px 8px)` — track `--track`, fill `--ok-fill`, `.metric-warn` `--warn`,
  `.metric-crit` `--crit`; the track has no padding or border, so both patterns start at the track's left edge and
  stay aligned at every width; bar rows 12 px apart; label 12 px.
- §11, §12: `.sparkline` 48 px; gauge value 600, label 11 px uppercase 0.06em muted; the value keeps Clear's
  `clamp(12px, 19cqi, 18px)` (spec E11, facts 14–15).
- §13, §14: network rows dashed, name 600, arrows 13 px muted; dialogs radius from the token, mono headings; range
  buttons, layout buttons and the API key submit outlined (the active range button filled by the existing
  `--accent`/`--on-accent` rule); footer 12 px muted, link `--text` underlined.

Values the issue does not fix (an offset, a gap of a strip) are the Dev's, approved in step 9 against the mockups.

**Canvas (`chart.js`, `gauge.js`).** `drawSparkline` keeps its signature and its `< 2` guard before any drawing; it
reads its style through `sparkStyle()` and draws in this order: grid (`--spark-grid: lines` → a solid 1 px baseline
at the bottom and dashed `[2, 4]` lines at 25 % and 62.5 % of the height, in `--border`), fill (`flat`: the fill
alpha only; `fade`: today's `destination-out` gradient), line (`--spark-line-width`; `step`: each point held
horizontally to the next x, then vertical), dot (`ring`: today's dot; `none`: no dot). The padding of 7 px stays.
`drawGauge` takes `lineWidth` from `themeNumber('--gauge-width', 1, 12)` and `lineCap` from
`themeKeyword('--gauge-cap', ['round', 'butt'])`; the radius bound is unchanged. `gaugeColorVar` returns `--ok-fill`
for `ok`. The helpers keep each function within Sonar's cognitive complexity (fact 13). `drawTimeChart` is unchanged.

**Number and unit (`app.js`).** A private `setMetricValue(id, number, unit)` rebuilds the element's children with
`replaceChildren`: a `span.metric-number` and, only when `unit` is non-empty, a `span.metric-unit`, both by
`createElement` + `textContent`. CPU (`'%'`) and temperature (`'°C'`) use it; `n/a` passes an empty unit. Clear: one
unscoped rule `.metric-unit::before { content: " "; }` and no size, weight or colour, so Clear renders `20.5 %` as
before (spec E4).

Early draft PR: no

## Options considered

- **Console's look as scoped rules plus tokens** (chosen) against **every differing property as a token** (about
  thirty more tokens in all six blocks, most unused by Clear) and one stylesheet per theme (rejected in 0038) —
  recorded in [0038](../../docs/decisions/0038-dashboard-mode-and-theme-as-token-overrides.md).
- **Keyword reader** (chosen) against **shapes as numbers through `themeNumber`** (spec challenge 3) — recorded in
  [0042](../../docs/decisions/0042-theme-registry-in-theme-init-js.md).
- **`ok` in `--text`** against a muted green or `--muted` — [0043](../../docs/decisions/0043-console-colour-only-for-warn-and-crit.md).
- **Clear's unit gap as `::before { content: " " }`** against a text-node space (Console's gap would be the space
  plus 4 px, spec E4) and a leading space in the unit's text (same defect).
- **Restart markers in `--warn`** against `--muted` (spec challenge 4): a restart is an event needing attention.
- **Gauge value keeps Clear's width-scaled size** against §12's fixed 18 px, which overflows at 72 px (spec E11).

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/theme-init.js` | registry entry, `themeKeyword`, fallbacks |
| `internal/web` | `assets/style.css` | Clear's new tokens, `.metric-unit`, Console's blocks and scoped rules |
| `internal/web` | `assets/chart.js` | `drawSparkline` styles and helpers |
| `internal/web` | `assets/gauge.js` | arc width, caps, `--ok-fill` |
| `internal/web` | `assets/app.js` | `setMetricValue` and its two callers |

## Signatures (for the Dev's skeleton)

- `function themeKeyword(name, allowed)` (theme-init.js)
- `function sparkStyle()` (chart.js): returns an object with shape, lineWidth, fill, fillAlpha, dot, grid, cardBg
  and border
- `function drawSparkGrid(ctx, width, height, color)` (chart.js)
- `function traceSparkline(ctx, xy, stepped)` (chart.js): xy is an array of points with x and y
- `function fillSparkline(ctx, xy, height, color, style)` (chart.js)
- `function drawSparkDot(ctx, last, color, cardBg)` (chart.js): last is the newest point with x and y

drawSparkline, drawGauge and gaugeColorVar keep their signatures. The skeleton holds the registry entry and both
palettes for real (the token tests of AC2 and AC11 then pass at once).

## Test files

`internal/web/theme_test.go`, `internal/web/palette_test.go`, `internal/web/look_test.go`,
`internal/web/chart_test.go`, `internal/web/gauge_test.go` (the asset tests are grouped by topic, as today).

Existing test code to adapt, all by the Tester: `checkSparklineStyle` (`chart_test.go`: the line width through the
token, Clear's value asserted from its block); `checkGaugeStroke` and the `lineWidth` regex (`gauge_test.go`: the
token, arc and chord checks run for Clear at 2.89 em and Console at 3.1 em at 72, 100, 150, 250, 400 px);
`isPaletteRule` (`palette_test.go`: every registered theme's three selectors); `expectedTokens` (Clear's new
tokens); `themeReaderRE` (`theme_test.go`: `Keyword` added; a fixture case in `checkReadExtractors`).

Files no unit test can cover: the five assets have no JS test runner; they are outside the coverage measure already
(fact 13) and are checked by the Go text tests above. No new exclusion.

## Areas

- `docs/areas/dashboard.md` (+300 words): *Theme* (Clear and Console registered), *Value coloring* (the colour of
  `ok` per theme, link to 0043), *Look* (the properties read and `themeKeyword`; per theme the sparkline, gauge arc
  and bars; the metric value's number and unit; Console's scoped rules). About 4,250 words afterwards, below
  `AREA_MAX_WORDS`.

## Documentation updates

- `docs/areas/dashboard.md`: as *Areas*, by the Dev.
- `README.md` lines 57–58: "Choosable themes" names Clear and Console; two screenshots beside `docs/dashboard.png`
  (`docs/dashboard-console-light.png`, `docs/dashboard-console-dark.png`), by the Dev; the image files come from the
  Product Manager, taken on a Pi from the branch build (the session runs on no Pi, so its page would show no model or
  temperature), requested by the orchestrator before step 9.
- `docs/ARCHITECTURE.md`: none (line 25 already names theme and look).

## Architecture check

One DOM for every theme, no new asset, no request to another origin, no API, storage or configuration change; the
Content-Security-Policy is untouched (no inline style; generated content comes from `style.css`). The XSS guarantee
holds: the new nodes take `textContent` only.

## Security considerations

- [x] no limits.
- [x] none: no exception reaches a user-visible message.

## Decision records

- `docs/decisions/0043-console-colour-only-for-warn-and-crit.md` (Proposed)
- `docs/decisions/0038-dashboard-mode-and-theme-as-token-overrides.md` (extended in place: scoped rules, option 5)
- `docs/decisions/0042-theme-registry-in-theme-init-js.md` (extended in place: `themeKeyword`, option 5)

## Out of scope / follow-ups

The elements of #221–#224; a stepped openHAB chart (spec *Out of scope*).

## Challenge notes

Devil's Advocate, mode plan: specs/feature-219-theme-console/plan.md (and spec.md, tasks.md)

I found no major objection. I checked the plan's facts against the code and they hold: the registry (theme-init.js:3-5), the single string for number and unit (app.js:301, 319, 322), `repaintCanvases`, which redraws the detail chart and the openHAB chart through `renderHistory` → `redrawSparklines`/`renderDetailChart` (app.js:111-114, 1310-1333), the `box-shadow` list at style.css:210, the hex-only contrast check (palette_test.go:593-637), and the chord numbers of fact 14 (5 px arc at 72 px: inner radius 27, chord 47.1 against 42.4). The openHAB heap bar has no level class (app.js:1367), so the plan's Console `.bar-fill` → `--ok-fill` rule covers it. All three green text rules (style.css:463, 474, 695) are covered. With `--btn-tint: 0%`, the button label check reduces to `--text` on `--card-bg`, so it passes.

Three minor objections, written as instructions:

1. **minor: `DRAWING_FALLBACKS` must also lose `--ok`, and Clear's `--ok-fill` must be a hex literal.** Why: as planned, the existing `TestThemeInit_DrawingFallbacks_AC17` fails.
   - The test requires the fallback keys to equal the properties read exactly (`slices.Equal`, internal/web/theme_test.go:719-724).
   - `gaugeColorVar` (internal/web/assets/gauge.js:13) is the only place `--ok` is read. Once it returns `--ok-fill`, `--ok` is no longer read, but the plan only adds keys ("gains").
   - The same test compares each fallback with Clear's light block value (theme_test.go:727-733). Clear's three blocks must therefore write `--ok-fill` as the mode's `--ok` hex (`#16a34a` light, `#22c55e` in both dark blocks), not as `var(--ok)`.

2. **minor: the AC2 test checks Console's `--shadow` as `0 0 0 transparent`, not §1's `none`.** Why: the plan deliberately departs from §1 (fact 10, style.css:210), but spec AC2 asks for "the values of §1 for the tokens §1 lists". A Tester who follows AC2 literally would write a test the planned CSS cannot pass. Assert `0 0 0 transparent` for `--shadow` as the rendering equivalent of `none`. Name this exception in the test's comment and in `docs/areas/dashboard.md` (*Look*).

3. **minor: the Console value-chord check must pin that Console does not change the gauge value's box.** Why: `checkGaugeValueChord` reads only the unscoped `.gauge .gauge-value` declarations (`gaugeValueDecls`, internal/web/gauge_test.go:159-175). A Console-scoped rule that changes `font-size`, `bottom` or `line-height` would slip past the AC8/E11 check. Have `TestGaugeJS_ConsoleArc_AC8` (or the scoped-rules test) assert that no `:root[data-style="console"]` rule sets those three properties on `.gauge-value`.
