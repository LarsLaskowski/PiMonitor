# Plan: Theme Berry (light and dark)

Source: Issue #220 | [spec.md](spec.md)
Tier: standard — a user-visible behavior change of the embedded dashboard assets (a third theme, a ring drawing mode, a derived sparkline inset) that creates, changes or removes no security control.
Security areas touched: none

## Problem / root cause

See [spec.md](spec.md), *Problem*.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The registry holds Clear and Console only; the readers fall back to `DRAWING_FALLBACKS` | `theme-init.js:3-54` | confirmed |
| 2 | `drawGauge` draws only a half circle; it reads `--gauge-width`, `--gauge-cap`, `--track` and the level colour on every call, and the canvas size from `clientWidth`/`clientHeight` | `gauge.js:16-64` | confirmed |
| 3 | The sparkline inset is the literal `const pad = 7;`, the dot radii are literals 7 and 4 | `chart.js:94,98,133` | confirmed |
| 4 | Cards, header buttons and dialogs draw their border with `var(--border)`; no `--card-border` token exists | `style.css:373,454,793` | confirmed |
| 5 | `.gauge-value` has no `border-top` (Challenge note 1 said so); the `border-top` at line 1110 is `.pihole-section`'s | `style.css:692-701,1107-1111` | refuted |
| 6 | Clear's badge and stale-badge tint is the literal `20%`; Console overrides badges with its own rules | `style.css:1123,1143,1148,1334-1360` | confirmed |
| 7 | A theme or mode switch ends in `repaintCanvases`, which redraws gauges, sparklines, detail and openHAB charts | `app.js:111-114`; `theme_test.go` `TestAppJS_ThemeSwitchRedraws_AC10` | confirmed |
| 8 | The Updates card's count, "Checked …" line, stale badge, button and Pi-hole section are siblings without a wrapper; `.hidden` is `display: none !important` | `index.html:45-53`, `style.css:1152-1154` | confirmed |
| 9 | Download is the first `.net-rate` of a row, upload the second; the Pi-hole status is `.kv-val#pihole-status` with `metric-ok`/`metric-warn` | `app.js:447-450,731-733` | confirmed |
| 10 | `::first-letter` capitalizes an `inline-block` badge; a wrapping flex row with `order` puts the button beside the count at 400 px, below it at 200 px | headless Chrome probe (both 28.23 px wide; button y 54 vs 97) | confirmed |
| 11 | `NN.NN` at weight 750, −0.02em is 2.755 em wide (Inter; feature 217: 2.89 em at 700); the ring check uses 3.0 em | headless Chrome measurement | confirmed |
| 12 | The narrowest gauge is about 68 px (320 px viewport, Berry's paddings, two 8 px gaps) | arithmetic from #220 §3, §5, `style.css:663-667` | confirmed |
| 13 | The assets are outside the coverage measure; no Go production code changes | `squad_settings.py:30` (`*.go`), `sonar-project.properties:34` | confirmed |
| 14 | Records 0038–0043 are unreleased (latest tag v1.4.1 does not contain #297/#301) | `git tag --contains 59fbb78` (empty), `git ls-remote --tags origin` | confirmed |
| 15 | `dashboard.md` has 4,360 words (`AREA_MAX_WORDS` 5,000) | `decision-check.py`'s count (`split()`) | confirmed |

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestThemeRegistry_HasBerry_AC1` | `internal/web/theme_test.go` |
| AC2 | `TestStyleCSS_BerryPalette_AC2`, `TestStyleCSS_SharedNewTokens_AC2` | `internal/web/palette_test.go` |
| AC3 | `TestStyleCSS_BerryAccent_AC3` | `internal/web/palette_test.go` |
| AC4 | `TestStyleCSS_BerryStatusColours_AC4` | `internal/web/palette_test.go` |
| AC5 | `TestStyleCSS_BerryCards_AC5` | `internal/web/look_test.go` |
| AC6 | `TestStyleCSS_BerryHeadings_AC6` | `internal/web/look_test.go` |
| AC7 | `TestGaugeJS_Ring_AC7` | `internal/web/gauge_test.go` |
| AC8 | `TestChartJS_BerrySparkline_AC8` | `internal/web/chart_test.go` |
| AC9 | `TestStyleCSS_BerryTiles_AC9` | `internal/web/look_test.go` |
| AC10 | `TestGaugeJS_ShapePerDraw_AC10` (with the kept `TestAppJS_ThemeSwitchRedraws_AC10`) | `internal/web/gauge_test.go` |
| AC11 | `TestStyleCSS_BerryContrast_AC11` | `internal/web/palette_test.go` |
| AC12 | `TestStyleCSS_BerryRulesScoped_AC12` | `internal/web/palette_test.go` |
| AC13 | `TestAssets_NoBerryMarkup_AC13` (with the kept `TestAppJS_NoInnerHTMLInterpolation`, `TestIndexHTML_NoInlineStyle_AC11`, `TestAssets_NoOtherOrigin_AC11`) | `internal/web/look_test.go` |
| AC14 | `TestStyleCSS_BerryChrome_AC14` | `internal/web/look_test.go` |

What each test checks:

- AC1: the registry is exactly Clear, Console, Berry (`berry`, "Berry") in that order.
- AC2: `berryTokens(dark)` (the table under *Approach*) equals each Berry block exactly (values and key set), the key set equals Clear's light block's, both dark blocks are identical; Clear's and Console's six blocks hold `--card-border` equal to their `--border`, `--pill-tint` `20%`, `--gauge-shape` `half`, `--spark-dot-size` `8`; `DRAWING_FALLBACKS` holds `--gauge-shape: 'half'` and `--spark-dot-size: '8'`.
- AC3: Berry's `--accent-<card>` equal its `--accent`; the 32 px chip keeps `var(--card-accent)`; logo, updates button, primary dialog buttons and `footer a` take `var(--accent)`; no Berry rule names an `--accent-<card>` token.
- AC4: Berry's `--ok-fill` equals its `--ok` in every block (extends `TestGaugeJS_OkFill_AC3`'s theme list too); no Berry rule gives a `.metric-*`, `.bar-fill`, `.bar-pct` or `.metric-value` selector a colour or background with `--accent`.
- AC5: Berry's `--radius-card` `22px`; light `--card-border` `transparent` with a non-transparent `--shadow`, dark `--card-border` `#2c2832` with `0 0 0 transparent`; the unscoped `.card` draws `1px solid var(--card-border)` and `var(--shadow)`.
- AC6: Berry `.card h2`: `text-transform: none`, 15px, 650, `var(--text)`, min-height 48px, letter-spacing −0.01em.
- AC7: drawGaugeRing's forms and Berry's gauge box rules (*Approach*); a geometry check like `checkGaugeValueChord` for the ring at widths 60, 68, 72, 88, 100, 150, 250, 400, canvas height 88, 3.0 em (fact 11): ring and caps inside the canvas, the centred value box inside the inner chord at its top edge, 88 px outer diameter from 88 px on.
- AC8: Berry's drawing tokens (2.5, `line`, `fade`, `ring`, `none`, alpha 0.26/0.30, dot size 10); `sparkStyle` reads `themeNumber('--spark-dot-size', 2, 16)`; the inset is derived from the dot size plus the ring (7 for 8, 8 for 10), both dot radii from `style.dotSize`; the guard of fewer than two points stays first.
- AC9: the Updates row, the button pill and the two tiles as *Approach* fixes them, min-height 44px kept, no divider; `#updates-count` has no `flex-shrink: 0` (neither `flex-shrink` nor a `flex` shorthand with a second value of 0).
- AC10: `drawGauge` reads `--gauge-shape` inside its body on every call (no module-level cache), after `ctx.clearRect(` and before its first `ctx.beginPath(` or `ctx.arc(`, so the ring branch also starts from a cleared canvas, and returns after `drawGaugeRing`.
- AC11: the spec's pairs from Berry's three blocks, pill tint from `--pill-tint` and banner tint 14 % composited with `mixRGB` over `--card-bg` and `--bg`; graphic `--ok`/`--warn`/`--crit` and `--accent` at least 3:1 on `--card-bg`; a fixture pair below the floor is reported.
- AC12: every Berry selector starts with `:root[data-style="berry"]`, no `!important`; `checkWantsUnscoped` holds, plus the unscoped token reads of *Approach*.
- AC13: `index.html` and `app.js` hold no word `berry` (`(?i)\bberry\b`; "Raspberry" at `index.html:59` does not match).
- AC14: a `berryChromeWants` table of the *Approach* declarations, checked like `consoleChromeWants`; the badge capital on `.alert-badge` only; no font file (`checkNoFontFiles`).

## Approach

Early draft PR: no

**Tokens.** Every palette block of every theme gains `--card-border`, `--pill-tint`, `--gauge-shape` and `--spark-dot-size` (Clear and Console: their `--border` hex, `20%`, `half`, `8`). Berry's three blocks follow Console's, before the Console rules, comment as for Console. Berry's values, light / dark (one value: both modes):

| Token | Berry |
| ----- | ----- |
| §1 tokens | #220 §1, light `--ok-ink` `#166534` (0045), `--shadow` light `0 1px 2px rgba(40, 20, 50, 0.05), 0 10px 28px rgba(40, 20, 50, 0.07)` / dark `0 0 0 transparent`; `--card-border` `transparent` / `#2c2832` |
| `--accent-<card>` (10), `--ok-fill` | the mode's `--accent` hex; the mode's `--ok` hex |
| `--chip-tint`, `--pill-tint`, `--spark-fill-alpha` | `11%` / `15%`; `16%` / `18%`; `0.26` / `0.30` |
| `--btn-tint`, `--btn-border-tint`, `--backdrop` | Clear's (`8%` / `14%`, `30%` / `35%`, `rgba(0, 0, 0, 0.5)`) |
| `--dialog-shadow` | the mode's `--shadow` (#220 §12) |
| `--radius-card`, `--radius-control`, `--radius-button`, `--radius-chip` | `22px`, `18px`, `999px`, `50%` |
| `--card-padding`, `--gap` | `10px 22px 22px`, `20px` |
| drawing | `--spark-line-width` `2.5`, `--spark-shape` `line`, `--spark-fill` `fade`, `--spark-dot` `ring`, `--spark-grid` `none`, `--spark-dot-size` `10`, `--gauge-width` `9`, `--gauge-cap` `round`, `--gauge-shape` `ring` |

Unscoped rules read the two mode-dependent tokens (0038, option 6): `.card`, `.theme-toggle, .layout-toggle` and `dialog.modal[open]` border `1px solid var(--card-border)`; `.stale-badge`, `.alert-badge.metric-warn`/`-crit` background `color-mix(in srgb, var(--warn|crit) var(--pill-tint), transparent)`. Clear and Console look unchanged.

**theme-init.js.** Registry entry `Object.freeze({ id: 'berry', name: 'Berry' })` third; `DRAWING_FALLBACKS` gains `'--gauge-shape': 'half'` and `'--spark-dot-size': '8'`.

**gauge.js.** `drawGauge` reads `const shape = themeKeyword('--gauge-shape', ['half', 'ring']);` after `ctx.clearRect(` and the stroke reads, computes the colours and `clamped` before any drawing, and for `ring` calls drawGaugeRing and returns; the half-circle code is otherwise unchanged (its two `ctx.lineCap = ` assignments and radius bound stay). drawGaugeRing: centre `(width / 2, height / 2)`, `radius = Math.max(1, Math.min(ring.width, ring.height) / 2 - ring.lineWidth / 2)`, so the outer edge, caps included, touches the smaller canvas side; the track is a full circle `0` to `2 * Math.PI`; `if (fraction <= 0) return;` then the value arc from `-Math.PI / 2` to `-Math.PI / 2 + 2 * Math.PI * fraction`, clockwise, with `ring.lineCap` (at 1 the arc closes the ring).

**chart.js.** `sparkStyle()` adds `dotSize: themeNumber('--spark-dot-size', 2, 16)`; `drawSparkline` computes the style before the inset, `const pad = style.dotSize / 2 + SPARK_DOT_RING;` with the file constant `SPARK_DOT_RING = 3`; drawSparkDot draws the ring at `style.dotSize / 2 + SPARK_DOT_RING` in `style.cardBg` and the dot at `style.dotSize / 2`. Clear and Console keep pad 7.

**style.css, Berry rules.** After the Console rules, every selector starting with `:root[data-style="berry"]`, tokens only, no `!important`, values of #220 §2–§12 where these lines fix no other:

- Page: `body` 14px; `header` padding `22px 28px 8px`; `main` padding `12px 28px 22px`; `.alert-banner` margin `0 28px 20px`; `footer` padding `0 28px 22px`, 12px.
- Header: `.logo-tile` 48px, radius 50%, icon 24px; `header h1` 22px / 750 / −0.02em; toggles radius 50%.
- Banner: border 0, weight 650; `.alert-banner-icon` 32px circle, flex-centred, icon 17px, background `color-mix(in srgb, var(--warn|crit) 22%, transparent)` per level.
- Cards: `.card h2` as AC6; `.card-icon` 32px, `.card-icon .icon` 17px, chevron 18px; `.kv-row` 14px, padding `8px 0`.
- Values: `.metric-value` 38px / 750 / −0.035em / line-height 1; `.metric-unit` 18px / 650 / margin-left 4px; `.metric-unit::before` `content: none`; `.metric-sub` 13px, margin-top 6px.
- Bars: `.bar-track` 10px; `.bar-label` 14px, margin-bottom 8px; `.bar-pct` 650; `.bar-row` margin-bottom 16px (`:last-child` 0 repeated).
- Gauges: `.gauge canvas` height 88px; `.gauge .gauge-value` `top: 0; bottom: 0; display: flex; align-items: center; justify-content: center; font-size: clamp(12px, 21cqi, 18px); font-weight: 750; letter-spacing: -0.02em` (18 px from 86 px gauge width on, fits down to 60 px: fact 11, 12); `.gauge .gauge-label` 12px, margin-top 8px.
- Updates (layout fixed here): `#card-updates` `display: flex; flex-wrap: wrap; align-items: center; column-gap: 12px`; its `h2` `flex: 0 0 100%`; `#updates-count` `flex: 1 1 auto` (shrinkable, so "Not checked yet" wraps); `#updates-show` `order: 1`; `#updates-checked`, `#updates-stale`, `#pihole-section` `order: 2`; `#updates-checked`, `#pihole-section` `flex: 0 0 100%`. Button: `var(--accent)` background, `var(--on-accent)`, border 0, 14px / 650, padding `0 20px`, margin-top 0, hover `filter: brightness(1.08)`.
- Pi-hole tile: `var(--bg)`, radius 14px, padding `12px 14px`, margin-top 16px, `border-top: 0`; `#pihole-status` pill (12px / 650, padding `2px 10px`, radius 999px, background `color-mix(in srgb, var(--ok|warn) var(--pill-tint), transparent)` per level).
- Network: `.net-row` tile (`var(--bg)`, radius 14px, padding `11px 14px`, margin-bottom 8px, `border-bottom: 0`; `:last-child` margin 0); `.net-name` 650; first `.net-rate` icon `var(--accent)`, last `var(--muted)`; `.net-icon` `stroke-width: 2.5`.
- Badges: `.alert-badge` and `.stale-badge` 12px / 650, padding `2px 10px`; `.alert-badge` `text-transform: none; letter-spacing: 0`; `.alert-badge::first-letter` `text-transform: uppercase`.
- Dialogs: `.range-button.active`, `.apikey-submit` 650 (accent pills through the tokens); secondary `.range-button`, `.layout-move`, `.layout-reset`, `.modal-close` `background: var(--bg); border-color: transparent; border-radius: 999px`; `.apikey-input` radius 999px.

**Shared test helpers.** The Console helpers bound to `consoleScope` (`consoleScoped`, `consoleValue`, `checkWants`, `hasConsoleSelector`, `unscopedMix`, `consoleBoxProblems`) take the scope as a parameter (the Console callers pass `consoleScope`), and `consoleContrastFailures` becomes the shared base of Berry's pairs; Berry adds `berryScope` and its wants, never a copy.

## Options considered

1. Updates row as a grid, the button spanning count, "Checked …" and badge — lost: a grid wraps by the card's width only through a container query, which cannot style the container itself, and a wrapper element breaks N1; the flex row wraps by itself.
2. Berry-scoped rules for the card border and the badge tint, repeated in the light, dark and OS-dark scopes, with Clear and Console carrying unread tokens — lost (0038, option 6): three copies of each rule.
3. A fixed 8 px sparkline inset for every theme — lost: it changes Clear's and Console's plot geometry (AC12); the inset derived from `--spark-dot-size` keeps 7 px there.
4. Berry's gauge value at a fixed 18 px — lost: at the 68 px gauge of a 320 px phone `NN.NN` overflows the ring's inner chord (fact 11, 12).

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/theme-init.js`, `gauge.js`, `chart.js`, `style.css`; tests | as *Approach* |

## Signatures (for the Dev's skeleton)

No new API: the change adds or changes no Go member, and the tests read the asset texts, so step 4 builds nothing. The browser functions are described in prose: gauge.js gains drawGaugeRing taking the context, a ring object (width, height, lineWidth, lineCap, trackColor, fillColor) and the clamped fraction; chart.js's drawSparkDot takes the style object of sparkStyle as its fourth argument instead of the card colour.

## Test files

`internal/web/theme_test.go`, `internal/web/palette_test.go`, `internal/web/look_test.go`, `internal/web/gauge_test.go`, `internal/web/chart_test.go`.

Existing tests whose expectation the change alters, adapted by the Tester in step 5: `TestThemeRegistry_HasConsole_AC1` (the exact two-entry list; Console stays second), `consoleTokens` (the four new keys, Console's values), `expectedTokens` (Clear's four), `themeBlockSelectors` and `checkNumberBounds` (Berry and the new number), `newDrawingReads` (`--gauge-shape` Keyword, `--spark-dot-size` Number), `checkSparklinePad` (the derived inset, at least 7 for Clear), `sparkDotReach`, `unitRuleProblems` and `consoleBoxProblems`/`consoleGaugeBoxFindings` (a Berry-scoped selector is no Clear rule, and Berry may set the gauge box), `TestGaugeJS_OkFill_AC3` (Berry's id). Any other existing test that fails in step 5 only because it reads a Berry-scoped rule as Clear's is adapted the same way and named in the Tester's report.

Files no unit test can cover: `internal/web/assets/*` run only in a browser; they are already outside the coverage measure (fact 13, decision recorded with that exclusion), the Go tests read their text; no new exclusion.

## Areas

- `docs/areas/dashboard.md (+400 words)`, 4,360 now, at most 4,760 after: *Theme* — Berry (`berry`) third, its palette blocks and the four tokens every theme declares; *Look* — the extended list of drawing properties with `--gauge-shape` (`half`, `ring`) and `--spark-dot-size` (2 to 16), Berry's single accent and status colours, the ring (scale, thresholds, nothing at 0, closed at max, shrinks to fit), the derived sparkline inset, pills, inset tiles, the Updates row and the alert badge's capital; *Value coloring* — Berry as Clear; *Related decisions* — 0044, 0045. No split: below `AREA_MAX_WORDS`.

## Documentation updates

- `docs/areas/dashboard.md` (Dev): as *Areas*, written against the built code.
- `README.md` (Dev): "The Berry theme, light and dark:" with `docs/dashboard-berry-light.png` and `docs/dashboard-berry-dark.png` after Console's; the "Choosable themes" line names Clear, Console and Berry (soft, one accent colour).
- `docs/dashboard-berry-light.png`, `docs/dashboard-berry-dark.png` (Dev): 1600 × 820 like Console's, headless Chrome against `make run` of the built head with `hostname_enabled: false` in a scratch copy of the example config, Berry stored in the profile; the Dev looks at both for clipping of rings and dots and the Updates row, checks the Updates card in the "Not checked yet" state at a 320 px viewport for overflow, and reports what it saw.
- Sweep: `README.md:62` is the only other list of themes; `ARCHITECTURE.md`, `SECURITY.md`, `docs/API.md`, `.squad/project.md` unaffected.

## Architecture check

No guarantee of `.squad/project.md` is touched (no API, server, config or packaging change); the CSP, `innerHTML` and one-DOM rules hold (AC13).

## Security considerations

- [x] no limits: the change parses no input.
- [x] none: no exception reaches a user-visible message.

## Decision records

- `docs/decisions/0044-berry-one-accent-status-colours-for-values.md` (Proposed)
- `docs/decisions/0045-berry-light-ok-ink-darker-for-pill-contrast.md` (Proposed)
- `docs/decisions/0038-dashboard-mode-and-theme-as-token-overrides.md` (Accepted, unreleased, extended: option 6 and its decision sentence)

## Challenge

Devil's Advocate, mode `plan`:

1. Major: `flex: 1 0 auto` keeps the count at its one-line width, so "Not checked yet" at 38 px overflows a narrow card (E4, AC9). Accepted: `#updates-count` is `flex: 1 1 auto`; AC9's test forbids `flex-shrink: 0` on it; the Dev's screenshot check covers that state at 320 px.
2. Minor: AC13's case-insensitive `berry` matches "Raspberry". Accepted: the test matches the word `\bberry\b`.
3. Minor: "before any drawing" contradicts the read after `clearRect`. Accepted: the read comes after `ctx.clearRect(` and before the first `ctx.beginPath(`/`ctx.arc(`, so the ring branch draws on a cleared canvas.

## Out of scope / follow-ups

The per-core columns (#221), the sparkline caption (#222), the header status dot (#223); a Berry favicon.
