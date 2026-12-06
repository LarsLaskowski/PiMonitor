# Plan: Move the remaining behavioral text tests of internal/web onto the browser tier

Source: Issue #322
Tier: tests — only `internal/web/*_test.go` and `docs/UNIT_TESTS.md` change; no asset, no production code.
Security areas touched: none
Plan size: six criteria in four test files, each with the mutations the issue's acceptance asks to list.

## Problem / root cause

The tests the issue names prove script behavior by matching `app.js` text, so a wrong implementation keeping the
fragments passes and an equivalent rewrite fails. Each is replaced by a `TestBrowser_` test or reduced to a static
property.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The named tests match source text | `theme_test.go:342-379`, `percore_test.go:277-309`, `gauge_test.go:18-40`, `polling_test.go:18-71` | confirmed |
| 2 | After #332 `polling_test.go` has two scans left: the in-flight guard (`:18`) and floating calls (`:53`) | `polling_test.go` | confirmed |
| 3 | `TestBrowser_StylePickerRebuilt_AC1` already proves registry order, the stored theme checked and the default fallback; not label names, not rebuild on open (a picker built once at load passes), not visibility | `theme_test.go:1916`, `app.js:140-160,976` | confirmed |
| 4 | `PIMONITOR_THEMES` is a frozen top-level `const`: an init script cannot replace it, a one-theme registry needs a different served `theme-init.js` | `theme-init.js:3` | confirmed |
| 5 | CSP is `script-src 'self'`, no `integrity`: a substituted same-origin `theme-init.js` runs | `middleware.go:51`, `index.html:9` | confirmed |
| 6 | The gauge's level is visible only as the value arc's `strokeStyle` (the last `stroke()` of a draw); the instrumentation records arcs and fills, no strokes | `gauge.js` `drawGauge`, `app.js:1164-1168`, `testhelpers_test.go:285-287` | confirmed |
| 7 | Default CPU thresholds 80/95, `fakeProvider` has 4 cores: load bounds 3.2 (warn) and 3.8 (crit) | `config.go:298-299`, `testhelpers_test.go:158` | confirmed |
| 8 | Each poll function calls `fetch` before its first `await`; a `visibilitychange` to visible after the load refreshes all four, so two `__pm.show()` in one evaluation overlap every poll | `app.js:325-334,1640-1733,1774-1795` | confirmed |
| 9 | A failed alerts poll leaves badges and banner as they are | `app.js:1661-1678` | confirmed |
| 10 | `renderPerCore` keeps meters for an equal count: a theme branch at creation shows only after a rebuild | `app.js:232` | confirmed |
| 11 | Chrome is on this session's `PATH` | `which google-chrome` | confirmed |

## Acceptance criteria

- AC1: While a metrics, history, alerts or openHAB poll is outstanding, a second trigger requests none of them again;
  after a round answered `503`, the next trigger requests all four again.
- AC2: Each load gauge's value arc takes the colour of `--ok-fill`, `--warn` or `--crit` by the load against
  `cpu_warn_percent`/`cpu_crit_percent` times the core count.
- AC3: Each style-picker radio is labelled with its theme's name; every opening of the layout dialog checks the theme
  in effect (the first one for an unregistered `data-style`); the picker shows with the real registry and is hidden
  with a one-theme registry.
- AC4: A poll with every core above crit leaves every alert badge, its button's label and the banner unchanged.
- AC5: The per-core list's markup is identical in every theme and mode, and its only inline style is `--meter-fill` on
  each `.core-fill`.
- AC6: The text tests left guard only static properties, and each mutation below fails its new test.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_PollInFlight_AC1` | `internal/web/polling_test.go` |
| AC2 | `TestBrowser_LoadGaugeLevels_AC2` | `internal/web/gauge_test.go` |
| AC3 | `TestBrowser_StylePicker_AC3` | `internal/web/theme_test.go` |
| AC4 | `TestBrowser_PerCoreNoAlerts_AC4` | `internal/web/percore_test.go` |
| AC5 | `TestBrowser_PerCoreMarkup_AC5` | `internal/web/percore_test.go` |
| AC6 | the five tests above, `TestIndexHTML_StylePickerBeforeHint_AC4`, `TestIndexHTML_StylePickerHidden_AC6`, `TestAppJS_PerCoreNoInnerHTML_AC10`, `TestAppJS_AsyncCallsAreNotFloating`; mutation runs as *Approach* says | `internal/web/theme_test.go`, `internal/web/percore_test.go`, `internal/web/polling_test.go` |

## Approach

Tests:

- **AC1** — precondition: one `__pm.show()` requests the four refresh paths. Act: `__pm.show(); __pm.show()` in one
  evaluation, then `idle`: the new calls are the four paths, once each. Then `failAPI` on the four, `show`, `idle`,
  `failAPI()` with none, `show`, `idle`: the four again.
- **AC2** — `provider.snap.Load` = 3.0 / 3.5 / 3.9 before `openDashboard` (fatal unless the defaults are 80/95). Want
  per gauge: the last stroke of its latest draw equals `--ok-fill`, `--warn`, `--crit`, each read by a probe span in
  the canvas's parent and normalised through a scratch 2D context's `strokeStyle`; fatal unless the three differ.
- **AC3** — labels: span texts in order equal `PIMONITOR_THEMES.map(t => t.name)`. Rebuild: open, close, set
  `dataset.style = ids[1]`, open → `ids[1]` checked; close, set `'unregistered'`, open → `ids[0]` checked.
  Visibility: open; `#style-picker` has client rects; a page with `ThemeInit: oneThemeInit(t)` (precondition
  `PIMONITOR_THEMES.length === 1`) has none.
- **AC4** — baseline: banner hidden, every badge hidden. `failAPI(pathAlerts)`, `pollPerCore` with 96–99
  (precondition: every meter `crit`). Want a JSON snapshot (banner class and text, each `.alert-badge` id, class and
  text, each `.card-header-btn` `aria-label`) equal before and after.
- **AC5** — for each theme × light/dark (`setLook`): `pollPerCore(nil)`, then `[10, 85, 97, 50]`; read
  `#cpu-per-core`'s `outerHTML`, equal for all; in each, only `.core-fill` has a `style` attribute, holding exactly
  `--meter-fill`.

Helpers (`testhelpers_test.go`):

- `dashboardInitScript` also records each `stroke()`'s `String(ctx.strokeStyle)` in `strokes` (reset by `clearRect`,
  returned by `__pm.draws`); `canvasDraws` gains `Strokes []string \`json:"strokes"\``.
- `func (p *dashPage) failAPI(t *testing.T, paths ...string)`: wraps the page's `fetch` once (over `__pm`'s, so calls
  are still logged); a call to a listed path awaits the real response's `json()` (closing `__pm`'s open call) and
  returns `new Response('', {status: 503})`; a later call replaces the list, none ends it.
- `dashSetup.ThemeInit string \`json:"-"\``: served as `/theme-init.js` (`text/javascript; charset=utf-8`) instead of
  the asset; `dashboardServer(t *testing.T, provider *fakeProvider, themeInit string)` wraps the asset handler.
- `oneThemeInit(t *testing.T) string` (`theme_test.go`): `theme-init.js` with the `themeRegistryRE` array cut to its
  first `themeEntryRE` entry; fatal without either.

Removed or reduced:

- `TestAppJS_PollFunctionsGuardInFlightRequests`, `TestAppJS_LoadGaugeUsesCPUThresholds`,
  `TestAppJS_PerCoreNoAlerts_AC9`: deleted.
- `TestAppJS_StylePickerFromRegistry_AC4` → `TestIndexHTML_StylePickerBeforeHint_AC4`, only its picker-before-hint
  subtest (markup order).
- `TestStylePicker_HiddenWithOneTheme_AC6` → `TestIndexHTML_StylePickerHidden_AC6`, only the static `hidden` class.
- `TestAppJS_PerCoreNoInnerHTML_AC10`: one subtest left, "AC10 renderPerCore and perCoreMeter parse no markup"
  (`innerHTML`, `outerHTML`, `insertAdjacentHTML` absent). The id subtest goes: a renamed id makes `renderPerCore`
  throw, failing `TestBrowser_PerCoreMeters_AC2`.
- `TestAppJS_AsyncCallsAreNotFloating` stays unchanged: it guards Sonar rule S9383, a property of the source text.

Mutations (AC6), each must fail its test; in step 6 the Tester runs each in a scratch copy of the repository (never
the working tree) and reports the failing test and message per mutation, which the Reviewer checks:

- AC1: delete `if (metricsInFlight) return;` (likewise once for alerts, history, openHAB); move
  `historyInFlight = false;` from `finally` to the end of `try`.
- AC2: `lastCPUCount * 0.7` / `lastCPUCount * 1.0` (#67); pass `warnPercent, critPercent` unscaled; swap them.
- AC3: `text.textContent = theme.id`; `buildStylePicker()` called once at start-up instead of in `openLayoutModal`;
  `activeStyle` returning `id || PIMONITOR_THEMES[0].id`; `toggle('hidden', PIMONITOR_THEMES.length < 1)`; the toggle
  line deleted.
- AC4: `renderPerCore` writing `crit` into `#badge-cpu` for a crit core; removing `hidden` from `#alert-banner` there.
- AC5: `perCoreMeter` adding a class when `dataset.style === 'berry'`; `fill.style.width = … + '%'`; the `cpu-per-core`
  id renamed in `app.js` (fails `TestBrowser_PerCoreMeters_AC2`).

Early draft PR: no

## Options considered

One-theme registry: a test server substituting `theme-init.js` won over intercepting it with the CDP `Fetch` domain,
a second interception path in the helpers for one test.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `testhelpers_test.go`, `polling_test.go`, `gauge_test.go`, `theme_test.go`, `percore_test.go` | new browser tests and helpers, text tests removed or reduced |

## Signatures (for the Dev's skeleton)

None: no production API changes; the test helpers are in *Approach*.

## Test files

`internal/web/polling_test.go`, `internal/web/gauge_test.go`, `internal/web/theme_test.go`,
`internal/web/percore_test.go`, `internal/web/testhelpers_test.go`.

Existing test code that calls a changed signature: `dashboardServer` in `openDashboard` (`testhelpers_test.go:455`),
adapted by the Tester. Imports or helpers left unused by the deletions go too.

Files no unit test can cover: none.

## Areas

none (no change in behavior).

## Documentation updates

Tester:

- `docs/UNIT_TESTS.md` item 3: the in-flight guard leaves the `polling_test.go` scan sentence (the floating-call scan
  stays) and joins the behaviors guarded by its `TestBrowser_` tests.
- `docs/UNIT_TESTS.md (Test doubles +12 words)`: the `openDashboard` entry adds the colour of each stroke, failing
  API responses on demand and a substituted `theme-init.js`.

No changelog entry: test-only change.

## Architecture check

No guarantee touched; no asset or production code changes.

## Security considerations

- [x] no limits.
- [x] none.

## Decision records

- none: decision 0050 already expects these moves.

## Out of scope / follow-ups

Related finding, proposed issue "[Tests] Move the per-core markup and picker-clear text checks onto the browser tier":
`TestIndexHTML_PerCoreList_AC8` (second subtest) matches `perCoreMeter` text for `aria-hidden` and the label and unit
text, and `TestAppJS_StylePickerClear_AC1` requires the literal `options.replaceChildren()`; both are behavior the
browser tier can prove. Follow-up of #322.
