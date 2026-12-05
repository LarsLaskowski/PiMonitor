# Plan: Console Color inherits Console's palette instead of repeating it

Source: Issue #316
Tier: standard — the stylesheet's cascade for two themes is restructured (production asset, no intended visual change) and a dozen asset tests change how they read the palette; not a wording or default change, and no security control.
Security areas touched: none

## Problem / root cause

Console Color's three palette blocks (`internal/web/assets/style.css:505`, `:559`, `:614`) are full copies of
Console's (`:172`, `:226`, `:281`) with 13 tokens changed, because decision 0049 kept Console's palette blocks on the
exact attribute `="console"`, which does not reach `console-color`. A Console token change therefore touches six
blocks plus the test fixture. Option 1 of the issue is taken (*Options considered*); its AC4 (option 2) is dropped.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | Console and Console Color each declare 51 tokens per block, the same key set, and differ in exactly the 13 tokens the issue names — in all three modes. Both themes' explicit-dark and OS-dark blocks are identical. | Script over `style.css` lines 172–334 and 505–667 (Lead, step 2) | confirmed |
| 2 | Only Console Color's 13 tokens differ in every mode (no override equals Console's value in some mode), so each of Console Color's three blocks needs all 13. | Same script | confirmed |
| 3 | 0049 is unreleased (added in ef734ec, contained in no `v*` tag). | `git tag --contains ef734ec` empty; `git ls-remote --tags origin` | confirmed |
| 4 | Specificity: `:root[data-style\|="console"]` (0,2,0); with `[data-theme="dark"]` or `:not([data-theme])` (0,3,0); `:root[data-style="console-color"]` (0,2,0). In dark mode Console's dark blocks therefore outrank Console Color's light block, so its dark blocks must restate the 13 tokens; in light mode Console Color's light block wins over Console's by source order. | Selectors Level 4 specificity, issue text; AC1's browser test proves the resulting values | confirmed |
| 5 | Chrome returns an unregistered custom property's specified text, trimmed (`#F3f4f7`, `0.30`, `rgba(16,24,40,.05)` kept as written), and applies `[data-style\|="console"]` to `data-style="console-color"`. | Probe in Chrome for Testing 158 (`--headless=new --dump-dom`, scratchpad page, Lead, step 2) | confirmed |
| 6 | `data-theme` is absent, `"dark"` or `"light"` (stored mode); with `"light"` neither dark block matches, also under an OS dark scheme. | `theme-init.js:63–76`, `TestBrowser_ThemeChoice_AC2` (light and dark states) | confirmed |
| 7 | `themeSelectors` (`theme_test.go:104`) is the single source of the palette selectors for `isPaletteRule`, `scopedRules`, `blockTokens` callers and the token-set checker; with the Console Color blocks partial, every caller that reads a Console Color block for a token outside the 13 breaks — and `checkOkFillBlocks` (`gauge_test.go:248`) would pass vacuously (`"" == ""`). | Reading the call sites listed under *Test files* | confirmed |
| 8 | The existing fixtures `consoleTokens(dark)` and `consoleColorTokens(dark)` (`palette_test.go:814`, `:1800`) equal today's blocks exactly (51 keys, values): `TestStyleCSS_ConsolePalette_AC2` and `TestStyleCSS_ConsoleColorPalette_AC2` check "exactly the tokens expected" and pass on `origin/main`. They are the "before" values of AC1. | Reading the tests; CI green on af0fe59 | confirmed |
| 9 | Chrome is installed in the session (`/usr/bin/google-chrome`), so the browser tier runs locally as well as in CI. | `which google-chrome` | confirmed |

## Acceptance criteria

- AC1: For each registered theme (Clear, Console, Berry, Console Color) and each mode state — no `data-theme` under an
  OS light scheme, no `data-theme` under an OS dark scheme, `data-theme="dark"`, `data-theme="light"` under an OS dark
  scheme — the computed value on `<html>` of every token of Clear's light block equals (compared with `normCSS`) the
  theme's effective palette for that mode as the test resolver reads it from `style.css`; and the effective palettes
  of Console and Console Color equal `consoleTokens(dark)` and `consoleColorTokens(dark)` key for key (the values before
  the change).
- AC2: Console's three palette blocks use `:root[data-style|="console"]` (light), with `[data-theme="dark"]`, and with
  `:not([data-theme])` inside `@media (prefers-color-scheme: dark)`, one rule each, with Clear's key set. Console
  Color's three blocks hold exactly the 13 tokens of `consoleColorOverrides` with the values of `consoleColorTokens`.
  Per mode, every other Console token is declared in exactly one palette block of Console and its variants. Console
  Color's three blocks come after Console's three in the source. No selector of `style.css` starts with
  `:root[data-style="console"]`.
- AC3: The token-set checker of `TestStyleCSS_ThemeTokenSets_AC10` (`themeBlockProblems`) checks a Console variant
  against its effective key set per mode (Console's block overlaid by the variant's) and reports, each naming the
  theme: a token removed from any one of Console's three blocks (for `console` and for the variant), a canvas read
  missing from the effective light set, a variant block declaring a token Console's blocks lack, a variant whose three
  blocks differ in key set, and a missing Console or variant block; a complete fixture of Console plus a partial
  variant passes.
- AC4: No other file of the dashboard changes: `theme-init.js`, `app.js`, `chart.js`, `gauge.js`, `index.html` and the
  Clear and Berry blocks are untouched, and no colour literal appears outside palette blocks
  (`TestStyleCSS_NoColourLiteralOutsidePalette_AC2` keeps passing unchanged).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestStyleCSS_ConsoleVariantEffectivePalette_AC1` (text: effective palettes equal the fixtures, three modes); `TestBrowser_PaletteTokens_AC1` (4 themes × 4 mode states, every token) | `internal/web/palette_test.go` |
| AC2 | `TestStyleCSS_ConsolePaletteWrittenOnce_AC2` (selectors, rule counts, Console Color's key set and values, one declaration per shared token and mode, order, no exact selector); `TestStyleCSS_ConsoleColorPalette_AC2` rewritten (own key set = the 13, values) | `internal/web/palette_test.go` |
| AC3 | `TestStyleCSS_ThemeTokenSets_AC10` and `TestStyleCSS_ConsoleVariantPaletteBlocks` with new "AC3 …" fixture subtests for each case of AC3 | `internal/web/theme_test.go` |
| AC4 | check: the Reviewer confirms `git diff origin/main...HEAD -- internal/web/assets` touches only `style.css`, and there only Console's three selectors, Console Color's three blocks and the two block comments; `TestStyleCSS_NoColourLiteralOutsidePalette_AC2` unchanged and green | — |

## Approach

**Stylesheet (Dev, `internal/web/assets/style.css`).**
- Console's three blocks: only the selectors change, to `:root[data-style|="console"]`,
  `:root[data-style|="console"][data-theme="dark"]` and (inside the existing media query)
  `:root[data-style|="console"]:not([data-theme])`. Values and order unchanged.
- Console Color's three blocks: same selectors, reduced to the 13 tokens (ten accents, `--spark-fill-alpha`,
  `--strip-tint`, `--track-tint`) with today's values, in today's order. They stay where they are, after Berry.
- Resulting source order: Clear ×3 → Console light → Console dark → Console OS-dark → Berry ×3 → Console Color light →
  Console Color dark → Console Color OS-dark. Effective value for `console-color`: light (no `data-theme` with OS light,
  or `data-theme="light"`) — Console light, overridden by Console Color light (equal specificity, later); dark
  (explicit or OS) — Console's dark block of that state (0,3,0) beats both light blocks, and Console Color's dark block
  of that state (0,3,0, later) overrides it for the 13. Console's light block still beats Clear's dark blocks by source
  order at equal specificity, as today.
- The two block comments (`:170`, `:502`) say this: Console's blocks also apply to every Console variant; a variant's
  blocks hold only what differs, come after Console's and restate each token in all three modes.

**Tests (Tester).** One shared home for palette resolution, `internal/web/theme_test.go` beside `themeSelectors` and
`blockTokens`:
- `themeSelectors(id, isDefault)` returns the prefix base `:root[data-style|="console"]` for `console` (signature
  unchanged); every caller then follows, including `paletteSelectors`/`isPaletteRule` and so `scopedRules`.
- New helper `effectivePalette(rules []cssRule, id string, isDefault bool) [3]map[string]string` (a Console variant
  is an id starting with `console-`, decision 0049) returns the light, explicit-dark and OS-dark token maps: for a Console variant, Console's block of each mode
  overlaid by the variant's block of the same mode; otherwise the theme's own blocks. Every check of a theme's
  palette values uses it; checks of what a block itself declares keep `blockTokens`. Three parameters, no nested types.
- The browser test opens the dashboard once per theme and mode state with `pimonitor-style` / `pimonitor-theme` seeded
  through `dashSetup.Entries` and the scheme through `dashSetup.Scheme`, reads all tokens in one `evalJS` call
  (`getComputedStyle(document.documentElement).getPropertyValue(k).trim()` over the key list) and compares each with
  `normCSS`. Expected map per mode: `effectivePalette` (light, explicit dark, OS dark: the OS-dark map; light under OS
  dark: the light map).

Early draft PR: no

## Options considered

1. **Option 2 of the issue: keep the full copies and record why** — lost: the issue prefers option 1 when the
   effective values can be checked automatically, and the browser tier of 0050 reads computed custom properties
   (fact 5); the copies keep six edits per Console token.
2. **A selector list per Console palette block (`:root[data-style="console"], :root[data-style="console-color"]`)
   with partial variant blocks** — lost: every further variant extends three selector lists, the reason 0049 rejected
   per-rule lists for the rules; the prefix match is already the convention and is test-enforced.
3. **Raise Console Color's light block to (0,3,0) (e.g. `:not([data-theme="dark"])`) so it need not restate tokens in
   dark** — lost: all 13 tokens differ in dark anyway (fact 2), and the extra selector shape would break the uniform
   three-block layout the token-set checker relies on.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/style.css` | Console's three palette selectors to the prefix match; Console Color's blocks reduced to 13 tokens; two comments |
| `internal/web` | `palette_test.go`, `theme_test.go`, `look_test.go`, `gauge_test.go`, `chart_test.go` | tests (below) |

## Signatures (for the Dev's skeleton)

None: no production API changes. The test helpers are named in *Approach*; no skeleton (step 4 skipped).

## Test files

- `internal/web/palette_test.go`, `internal/web/theme_test.go` (new tests, *Tests per criterion*).

Existing test code affected — all adapted by the **Tester** in step 5 (no signature changes; the inputs change):
- `theme_test.go`: `themeSelectors` (console → prefix); `themeBlockProblemsFor` and `themeFixtureCSS` (effective sets;
  a `console-` fixture id gets Console's prefix blocks plus partial own blocks); `checkKeywordLists`,
  `checkNumberBounds` and `themeBlockSelectors` (iterate effective palettes); the AC3 fixture regexes and expected
  selectors of `TestStyleCSS_ConsoleVariantPaletteBlocks`.
- `palette_test.go`: `TestStyleCSS_ConsoleColorPalette_AC2` (own key set = `consoleColorOverrides`; effective =
  `consoleColorTokens`; `checkAccentIsText` on effective maps; `consoleColorDerivedProblems` and its fixture subtest
  replaced by a check that a variant block holds only the overrides, with a fixture with an extra `--muted` and a
  missing `--strip-tint`); `checkBlockAccents` (effective, it needs `--card-bg`).
- `gauge_test.go`: `checkOkFillBlocks` (effective — else a vacuous pass); `gaugeThemes` Console selector (`:87`) from
  `themeSelectors("console", false)`.
- `chart_test.go:316`: the Console selector likewise.
- `look_test.go`: `checkRootAccentIsText`, `checkButtonBorderTint` (effective); `TestStyleCSS_ConsoleRulesSharedByPrefix_AC4`:
  the subtest "palette blocks keep the exact attribute" becomes "use the prefix match" (`checkConsolePaletteExact`
  renamed), `exactConsoleSelectors` reports every selector with the exact attribute, palette blocks included, and its
  fixture's expected count follows; the `consoleExactScope` comment.
- Unchanged and still valid (they follow `themeSelectors`): `TestStyleCSS_ConsolePalette_AC2`, `_ThemeContrast_AC11`,
  `_SharedNewTokens_AC2`, `TestGaugeJS_ConsoleArc_AC8`, `checkTintsZero`, `tintReadProblems`, `scopedRules` users.

Files of the change no unit test can cover: none (`style.css` is run by the browser tier).

## Areas

`docs/areas/dashboard-look.md (+55 words)` — *Theme*: palette blocks of a Console variant.

## Documentation updates

- `docs/areas/dashboard-look.md` (Dev), *Theme*: the bullet "A theme other than Clear has three palette blocks …
  each with the same token set as Clear's" (`:37–39`) says Console's blocks use the prefix match and a Console variant's
  blocks hold only the tokens that differ, after Console's, so its effective set is Clear's; drop "the palette blocks
  stay exact (`="console"`)" (`:45–46`); the Console Color bullet (`:56–62`) says its three blocks hold only the ten
  accents, the fill alpha and the two tints, the rest coming from Console's blocks; "Every palette block of every theme
  also declares" (`:63`) becomes every theme's palette; "every palette block of every theme, Clear's three included,
  declares the same token keys" (`:86`) becomes "every theme's effective palette (for a Console variant, Console's
  blocks overlaid by its own) has the same token keys".
- Swept without a hit needing change: `docs/ARCHITECTURE.md` (index line only), `README.md` (theme list, no structure),
  `docs/UNIT_TESTS.md` (`palette_test.go` described generically), `docs/API.md`.
- No changelog file exists; the release-notes label is the orchestrator's (no user-visible change).
- `docs/decisions/0049-…`, `0038-…`, `0042-…` — done by the Lead in step 2.
- *Image build check* (`.squad/stack.md`, an embedded file changes): run by the Dev before the review.

## Architecture check

No guarantee of `.squad/project.md` is touched: no script, CSP, inline style or API change; the dashboard stays one
`style.css` with token overrides (0038). Decision 0049's prefix convention now also covers the palette blocks.

## Security considerations

- [x] No limits.
- [x] No exception reaches a user — none.

## Decision records

- `docs/decisions/0049-console-rules-shared-by-id-prefix.md` (Accepted, unreleased) — edited in place: context of
  #316, option 6 (copies), decision extended to the palette blocks, consequences (cascade requirement, effective-set
  tests, browser check).
- `docs/decisions/0038-dashboard-mode-and-theme-as-token-overrides.md` (Accepted, unreleased) — edited in place: the
  shared key set holds for every theme's effective palette (a Console variant: Console's block overlaid by its own).
- `docs/decisions/0042-theme-registry-in-theme-init-js.md` (Accepted, unreleased) — edited in place: a new token goes
  into every theme's blocks, a Console variant's only where its value differs.

## Out of scope / follow-ups

- Issue AC4 (option 2) — not taken.
- Berry and Clear keep full blocks; no shared base beyond Console's variants.

## Challenge

- **1 (major) — 0038 and 0042 state a key set in every block, false after the change.** Accepted: both are unreleased
  (d05bb19, b4a3c35 in no tag) and edited in place to the effective-palette wording; both listed under *Decision records*.
- **2 (minor) — `dashboard-look.md:86` states the same key set per block.** Accepted: added to *Documentation updates*;
  *Areas* estimate raised to +55 words.
