# Plan: Theme "Console Color" (light and dark)

Source: Issue #304 | [spec.md](spec.md)
Tier: standard — a new user-visible theme (CSS, registry entry, colour lookup of the canvas renderers) that creates, changes or removes no security control
Security areas touched: none

## Problem / root cause

See [spec.md](spec.md), *Problem*.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The canvas readers read every property from the document root | `theme-init.js:30-32` `getComputedStyle(document.documentElement)` | confirmed |
| 2 | Sparklines take `--accent` and never a level colour; gauges take `--ok-fill`/`--warn`/`--crit` | `chart.js:110`; `app.js:1380-1381` passes no colour; `gauge.js:10-14,57` | confirmed |
| 3 | The openHAB chart reads RSS `--accent`, heap `--muted`, markers `--warn`; its canvas sits in `#card-openhab`, its legend swatch `.legend-rss` uses `var(--accent)` | `app.js:1533-1551,1599-1610`; `style.css:742` | confirmed |
| 4 | Bars and per-core meters fill with `--ok-fill` in Console; tracks with `--track` | `style.css:1697-1714, 2184-2196` | confirmed |
| 5 | `.card { --card-accent: var(--accent) }` precedes the ten `.accent-*` rules, and every card in `index.html` has one `accent-*` class | `style.css:636,695-704`; `index.html:35-130` (0 cards without) | confirmed |
| 6 | Hover/focus highlight of clickable cards already uses `--card-accent` | `style.css:767-776` | confirmed |
| 7 | `.updates-button` takes `color: var(--accent)` and its border from `--accent` at `--btn-border-tint` (Console 100 %) | `style.css:950-958`; Console blocks | confirmed |
| 8 | `.card-warn` (openHAB warning state) sets only `border-color` at specificity (0,1,0) | `style.css:706-708`; `app.js:1562` | confirmed |
| 9 | Console's non-palette rules all start with `:root[data-style="console"]`; the per-core Console rules are near the end of `style.css` | `grep` 76 hits, 3 of them palette blocks; `style.css:2180-2196` | confirmed |
| 10 | The asset tests' CSS reader splits selectors on every comma, so `:is(a, b)` would break it | `palette_test.go:79` | confirmed |
| 11 | Every palette block of every theme must declare the same keys | `TestStyleCSS_ThemeTokenSets_AC10` (`theme_test.go:515`) | confirmed |
| 12 | Accent contrast: light lowest 3.68:1 on `#ffffff`, 3.49:1 on the 5 % strip (cyan); dark lowest 6.60:1 (blue on strip); header cursor cyan on light `--bg` `#f4f5f6` 3.37:1 | WCAG formula over the §2 values, sRGB `color-mix` | confirmed |
| 13 | Accent hues lie in 172°–221° (HSL) | computed for all eight values | confirmed |
| 14 | A theme switch and a mode switch already redraw gauges, sparklines, openHAB and detail chart | `TestAppJS_ThemeSwitchRedraws_AC10` | confirmed |
| 15 | `h1` holds the host-name span, so an `h1::after` follows the host name, or "PiMonitor" when it is hidden | `index.html:16`; mockup | confirmed |
| 16 | 0039, 0042 and 0043 are unreleased | `git tag --contains` of their adding commits: none | confirmed |
| 17 | Dashboard assets are excluded from the coverage measure | `docs/UNIT_TESTS.md:351` | confirmed |

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestThemeRegistry_HasConsoleColor_AC1` (fourth entry `console-color`/"Console Color"; the stored id passes the pre-paint check); adapted `TestThemeRegistry_HasBerry_AC1` (list of four) | `internal/web/theme_test.go` |
| AC2 | `TestStyleCSS_ConsoleColorPalette_AC2` (three blocks; §2 values; every other token equals Console's block of the same mode; dark blocks identical) | `internal/web/palette_test.go` |
| AC3 | `TestStyleCSS_ConsoleColorCardOverrides_AC3` (scoped `.card` sets `--accent` and `--ok-fill` to `var(--card-accent)`; root blocks keep both equal to `--text`; no Console Color rule touches `.bar-fill`, `.core-fill`, `.metric-*`; every `section.card` has exactly one `accent-*` class with a `--card-accent` rule) | `internal/web/look_test.go` |
| AC4 | `TestStyleCSS_ConsoleRulesSharedByPrefix_AC4` (no non-palette selector starts with the exact Console scope; the three Console palette blocks stay exact; every Console Color rule follows the last Console rule) | `internal/web/look_test.go` |
| AC5 | `TestStyleCSS_ConsoleColorCards_AC5` (top border `2px solid var(--card-accent)`; a later `.card-warn` rule sets `border-top-color: var(--warn)`; strip background and top radii; icon and chevron colour with the selector tails of Console's rules) | `internal/web/look_test.go` |
| AC6 | `TestStyleCSS_ConsoleColorTrack_AC6` (`.bar-track` and `.core-bar` tinted; colour stops equal to Console's track and fill) | `internal/web/look_test.go` |
| AC7 | `TestThemeInit_ColorFromElement_AC7` (`themeValue` reads `getComputedStyle(el)` with the root as default, `themeColor` passes `el`; the detail chart is in no `.card` and no Console Color rule sets `--accent` outside `.card`); adapted `checkSparklineStyle`, `checkComputedBeforeDraw`, openHAB chart check | `internal/web/theme_test.go`, `chart_test.go`, `gauge_test.go`, `openhab_test.go` |
| AC8 | `TestStyleCSS_ConsoleColorDetails_AC8` (net icon in `--card-accent`; `.updates-button` colour `var(--text)` and the block's `--btn-border-tint` 100 %; `header h1::after` content `"_" / ""`, colour `var(--accent-cpu)`, no `animation`) | `internal/web/look_test.go` |
| AC9 | `TestStyleCSS_ConsoleColorAccents_AC9` (each accent's hue in 165°–230° and saturation ≥ 50 %; ≥ 3:1 against `--card-bg` and against the strip mix, both modes; the checks report an amber fixture and a fixture below 3:1) | `internal/web/palette_test.go` |
| AC10 | existing `TestAppJS_ThemeSwitchRedraws_AC10`, unchanged; with AC2's three blocks and AC7's per-element lookup | `internal/web/theme_test.go` |
| AC11 | `TestStyleCSS_OtherThemesUnchanged_AC11` (every Console Color rule scoped to its own id; `--strip-tint`/`--track-tint` are `0%` in the nine other blocks and read by no rule outside the Console Color scope); every existing Clear, Console and Berry test passes | `internal/web/palette_test.go` |
| AC12 | existing `xss_test.go`; the adaptations under *Test files* | `internal/web/xss_test.go` |

## Approach

Layout: set by issue #304 and this plan; nothing is left to the Tester.

1. **Registry** (`theme-init.js`): append `{ id: 'console-color', name: 'Console Color' }`.
2. **Colour lookup** (§8): `themeValue(name, el = document.documentElement)` reads `getComputedStyle(el)`;
   `themeColor(name, el)` passes `el` on; `themeNumber`/`themeKeyword` keep reading the root. Callers that pass the
   canvas: `chart.js:110` (`themeColor('--accent', canvas)`), `gauge.js:57`
   (`themeColor(gaugeColorVar(colorClass), canvas)`), `app.js:1545` (`themeColor(colors[line.key], canvas)`). No
   other call changes; the gauge track, the grid and the markers stay root reads. `DRAWING_FALLBACKS` is unchanged.
3. **Palette** (`style.css`): three Console Color blocks after Berry's, copied from Console's and changed only by
   §2 (literal hex values, so the tests read them). `--strip-tint` and `--track-tint` are added to the nine other
   blocks as `0%` (fact 11); no rule outside the Console Color scope reads them.
4. **Console sharing** ([0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md)): every non-palette
   selector `:root[data-style="console"]` becomes `:root[data-style|="console"]` (same specificity); the palette
   blocks and the section comment at `style.css:1463` are kept/updated.
5. **Console Color rules**: one section at the end of `style.css`, after every Console rule, each selector
   `:root[data-style="console-color"]` plus the same tail as the Console rule it overrides, so source order decides:
   - `.card`: `--accent: var(--card-accent); --ok-fill: var(--card-accent); border-top: 2px solid var(--card-accent)`.
     No cycle: every card carries an `accent-*` class (fact 5), guarded by the AC3 test.
   - `.card-warn`: `border-top-color: var(--warn)` (after `.card`).
   - `.card h2`: `background: color-mix(in srgb, var(--card-accent) var(--strip-tint), var(--card-bg))`, top
     radii `calc(var(--radius-card) - 1px) / calc(var(--radius-card) - 2px)` (inside the 1 px sides and 2 px top).
   - `.card-icon` and `.card-header-btn .chevron`: `color: var(--card-accent)`.
   - `.bar-track` and `.core-bar`: Console's gradients with the track colour
     `color-mix(in srgb, var(--card-accent) var(--track-tint), var(--track))`, stops unchanged (6/8 px, 4/6 px).
   - `.net-rate .net-icon`: `color: var(--card-accent)`; `.updates-button`: `color: var(--text)`.
   - `header h1::after`: `content: "_" / ""` (hidden from assistive technology; a browser without the alt syntax
     shows no cursor), `color: var(--accent-cpu)`, no animation.
   Fills, gauge arcs, the legend swatch and the hover highlight need no rule: they read the overridden tokens.
6. No `!important`, no colour literal outside the palette blocks, no markup change.

Early draft PR: no

## Options considered

- Sharing Console's rules: prefix match (chosen), doubled selectors, `:is()`, a copy, a base-theme attribute — 0049.
- Per-card colour: `--accent`/`--ok-fill` on `.card` from `--card-accent` (chosen); ten per-class rules repeating the
  `.accent-*` mapping lost (the mapping twice); the colour rule itself — 0048.
- Canvas colour: the element's computed style (chosen, extends 0042); an explicit per-card colour from `app.js`
  lost (a theme-specific mapping in the script, and Clear's sparklines would change); a lookup on `closest('.card')`
  lost (the canvas inherits the same value with less code).

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| internal/web | `assets/theme-init.js` | registry entry; `themeValue`/`themeColor` element parameter |
| internal/web | `assets/chart.js`, `assets/gauge.js`, `assets/app.js` | one call each passes the canvas |
| internal/web | `assets/style.css` | three palette blocks, two tokens in nine blocks, Console prefix, Console Color section |

## Signatures (for the Dev's skeleton)

- `function themeValue(name, el = document.documentElement)`
- `function themeColor(name, el)`

The skeleton holds both for real (no caller passes `el` yet, so nothing changes); every other piece is written in
step 6.

## Test files

`internal/web/theme_test.go`, `internal/web/palette_test.go`, `internal/web/look_test.go`,
`internal/web/chart_test.go`, `internal/web/gauge_test.go`, `internal/web/openhab_test.go`.

Existing test code the change affects, adapted by the Tester in step 5:
- `theme_test.go:989-993` registry list → four entries.
- `look_test.go:443` `consoleScope` → `:root[data-style|="console"]`; add `consoleColorScope`.
- `gauge_test.go:280` `consoleGaugeBoxSelector` → `consoleScope` prefix, with its fixture `gauge_test.go:326-328`
  (rules under the prefix, the palette line exact), so the check is not vacuous.
- `chart_test.go:51` → `themeColor('--accent', canvas)`; `gauge_test.go:579` →
  `themeColor(gaugeColorVar(colorClass), canvas)`; `openhab_test.go:195` → `themeColor(colors[line.key], canvas)`.
- `palette_test.go:520` `checkCardNoTopBorder` (record 0039, Clear's look): its scan for a `border-top*` with
  `--card-accent` skips rules whose every selector starts with `consoleColorScope` (step 6 decision).
- Kept unchanged: `TestStyleCSS_ConsoleRulesScoped_AC12` (reads `consoleScope`), the palette-block tests using
  `themeSelectors("console", …)` (blocks stay exact), `TestStyleCSS_ThemeTokenSets_AC10`, `DRAWING_FALLBACKS` tests.

Files no unit test can cover: none new; the assets are already outside the coverage measure (fact 17) and are
checked by the source tests above.

## Areas

- `docs/areas/dashboard-look.md (+260 words)`: about 1,800 words now, far below `AREA_MAX_WORDS`.
- `docs/areas/dashboard.md (+30 words)`.

## Documentation updates

Dev, after the tests are green:
- `docs/areas/dashboard-look.md`, *Theme*: the registry sentence (line 27) names Console Color (`console-color`)
  fourth; the Console sentence (line 44) says its rules are scoped with `:root[data-style|="console"]` and apply to
  every theme whose id starts with `console-`; a new bullet for Console Color (Console's tokens and rules, the §2
  accents, `--accent`/`--ok-fill` per card, rules scoped to its own id after Console's); the shared-token bullet
  (line 50) adds `--strip-tint` and `--track-tint` (`0%` outside Console Color); reasons list 0048, 0049.
  *Look*: the reader bullet says `themeColor` reads the element it is given (the canvas) and the root otherwise; the
  `ok`-fill bullet adds Console Color (card accent); the card-colour bullet names Console Color's top border, strip,
  icon, chevron, network arrows, Updates border and header cursor; the Console bars and per-core meter bullets add
  the tinted track. *Related decisions*: 0048, 0049.
- `docs/areas/dashboard.md`, *Value coloring* (line 166): Console Color colours `ok` fills in the card accent and
  `ok` text in `--text`; sparklines take the card accent.
- `README.md`: a "Console Color theme, light and dark" pair of screenshots `docs/dashboard-console-color-light.png`
  and `-dark.png` after Berry's (lines 15-18), rendered from the built dashboard with headless Chrome (present in
  the session); if the Dev's sandbox cannot run it, the orchestrator takes them before step 9. Feature list
  (line 67) adds Console Color.
- `docs/ARCHITECTURE.md`: none (it names no theme). `docs/design/v1.5.0/README.md` already lists the mockups.

## Architecture check

No guarantee of `.squad/project.md` is touched: no markup, no `innerHTML`, CSP unchanged (no inline style, generated
content stays in the stylesheet), no API or data change, no dependency. Clear, Console and Berry render as before:
the prefix selector matches `console` exactly as before, the new tokens are unused outside Console Color, and a
canvas outside a per-card override computes the root's value.

## Security considerations

- [x] No limits: no input is parsed.
- [x] None: no exception reaches a user-visible message.

## Decision records

- `docs/decisions/0048-console-color-ok-in-per-card-accent.md` (Proposed)
- `docs/decisions/0049-console-rules-shared-by-id-prefix.md` (Proposed)
- `docs/decisions/0042-theme-registry-in-theme-init-js.md` extended in place (unreleased): `themeColor` reads the
  given element.
- `docs/decisions/0039-card-colour-only-on-icon-chip.md` edited in place (unreleased): the no-border rule is Clear's.

## Out of scope / follow-ups

The sparkline caption, header status dot and OK/scale markers (#222–#224) follow AC3 once they land; nothing to
split now.

## Challenge notes

Devil's Advocate, plan mode: feature #304 (Console Color), work folder /home/user/PiMonitor/specs/feature-304-console-color/

The plan holds up. I found one gap: an existing test that the Console prefix change will break, which the plan's list of test adaptations leaves out.

What I checked in the code and found correct:
- **Colour lookup:** `themeValue` and `themeColor` read only the document root today (`internal/web/assets/theme-init.js:32-40`). Only three calls read a card colour: `chart.js:110`, `gauge.js:57` and `app.js:1545`.
- **Test regexes still match:** `themeReaderRE` (`theme_test.go:25`) matches only `themeColor('--x'`, so it still finds the reads once `, canvas` is added. `TestStyleCSS_ThemeTokenSets_AC10` stays fed.
- **No custom-property cycle:** every `section.card` in `index.html:35-130` carries an `accent-*` class. Each `.accent-*` rule (`style.css:695-704`) comes after `.card { --card-accent: var(--accent) }` (`style.css:636`) at the same specificity, so it wins.
- **Detail chart:** it sits in `dialog#detail-modal` (`index.html:184`), outside any card, so it keeps the root `--accent` (the text colour).
- **`var(--accent)` inside cards:** the only uses are `.updates-button` and its hover (`style.css:955-963`), handled by the plan, and `.legend-rss` (`style.css:742`), which should take the accent.
- **Specificity:** each override is `:root[data-style="console-color"]` plus the same selector tail as the Console rule it replaces, so source order decides. That covers `.card-icon` (1577), `.card-header-btn .chevron` (1589), `.bar-track` (1694), `.core-bar` (2186) and `.updates-button` (1745). Neither `#card-system h2` nor `#card-uptime h2` (1600) sets a background, so the tinted strip is not overridden there. Console's `--card-padding: 0 14px 14px` puts the strip at the card's top edge.
- **`.card-warn`:** it sets only `border-color` at (0,1,0) (`style.css:706`), so the plan's later scoped `border-top-color` rule is needed and is enough.
- **Header cursor:** `header h1` is a flex container holding the host-name span (`style.css:512`, `index.html:16`), so `::after` follows the host name, or "PiMonitor" when it is hidden.
- **Accent values:** hues computed from the issue's values run from 172.5° to 221.2°, inside the test band of 165°–230°. Light cyan on `#ffffff` comes out at 3.68:1, as stated.
- **Extra tokens:** `tokenDiffs` (`palette_test.go:262`) tolerates extra tokens, so adding `--strip-tint` and `--track-tint` to Clear's and Berry's blocks breaks none of their exact-value tests.
- **Decision records:** 0039, 0042 and 0043 are in no tag up to v1.4.1. 0048 and 0049 already exist.
- **No script branches on the theme id:** none of `app.js`, `chart.js` or `gauge.js` tests for `console`.

Objections:

1. minor: an existing test that the prefix change breaks is missing from *Test files*. `unitRuleProblems` in `internal/web/palette_test.go:1091` treats a `.metric-unit` selector as scoped to a theme only when it starts with `` `:root[data-style=` ``. Console's unit rules at `style.css:1677` and `:1684` become `:root[data-style|="console"] .metric-unit` and `... .metric-unit::before` under step 4. That text does not start with `:root[data-style=`, so the check counts them as unscoped Clear rules. `TestStyleCSS_*` then fails with "Clear's unit takes size, weight and colour from the value". Why minor: the Tester can fix it without a plan change. Instruction for the Tester: in step 5, change that check so a selector starting with `:root[data-style|=` also counts as scoped (for example, compare against the prefix `:root[data-style`). Keep it reporting an unscoped `.metric-unit` rule. Before handing over, grep the tests for any other place that decides "scoped to a theme" by the text `data-style="`.
