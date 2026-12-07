# Plan: Move the per-core markup and picker-clear text checks onto the browser tier

Source: Issue #334 | [spec.md](spec.md)
Tier: tests — the diff changes only `internal/web/*_test.go` and `docs/UNIT_TESTS.md`; no asset or production code.
Security areas touched: none

## Problem / root cause

See [spec.md](spec.md), *Problem*.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The second subtest of `TestIndexHTML_PerCoreList_AC8` matches three fragments of `perCoreMeter` | `internal/web/percore_test.go:269-274`; `app.js:199-221` | confirmed |
| 2 | `TestAppJS_StylePickerClear_AC1` requires `options.replaceChildren()` and no `innerHTML` | `theme_test.go:1830-1841` | confirmed |
| 3 | Without the clear, `TestBrowser_StylePickerRebuilt_AC1` fails on the second opening | `openLayoutModal` calls `buildStylePicker` on every opening (`app.js:1027-1031`); `readPicker` and `slices.Equal` (`theme_test.go:1888-1927`); also run as an AC3 broken version | confirmed |
| 4 | `Accessibility.queryAXTree` returns every node of a subtree matching a role, ignored ones included, with `Ignored` set | cdproto v0.161.0 `accessibility/accessibility.go:122-146` (protocol doc) | confirmed |
| 5 | Chrome gives the label, number and unit one `StaticText` node each, in document order, not ignored, in every theme | to verify: Tester, step 6, on the unbroken page before the assertions are fixed | unverified |
| 6 | Chrome marks `.core-bar` ignored with reason `ariaHiddenElement` and `.core-fill` with `ariaHiddenSubtree` | to verify: Tester, step 6, same probe | unverified |
| 7 | `cdproto/accessibility` is already imported by tests; no new dependency | `gaugescale_test.go:7`, `sparkcaption_test.go:14` | confirmed |
| 8 | `axIgnored` and `canvasAccessibility` fetch an element's AX node with the same code | `gaugescale_test.go:67-80`, `sparkcaption_test.go:600-614` | confirmed |

If fact 5 or 6 is refuted (an empty span ignored for another reason only, a unit split into several nodes), the
Tester stops and returns the observation; the Lead decides (mode `decide`) before the assertion is weakened.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_PerCoreAccessible_AC1` (new); second subtest of `TestIndexHTML_PerCoreList_AC8` removed | `internal/web/percore_test.go` |
| AC2 | `TestAppJS_StylePickerClear_AC1` (reduced); `TestBrowser_StylePickerRebuilt_AC1` (unchanged) | `internal/web/theme_test.go` |
| AC3 | check: Tester, step 6, runs each broken version of spec AC3 in a scratch `git worktree` (`.squad/team.md`) against `go test ./internal/web -race -run '<test>'` and reports one row per version: the edit, the catching test, failed yes/no; plus the equal rewrites (`bar.ariaHidden = 'true'`; `while (options.firstChild) options.firstChild.remove();`), which the old checks fail and the new tests pass. The orchestrator writes the table into `log.md`. | — |

## Approach

- **Shared AX lookup.** New `axNode` in `testhelpers_test.go` returns the AX node of the first element matching a
  selector (the code of fact 8); `axIgnored` and `canvasAccessibility` call it, so the lookup is not copied a third
  time.
- **AC1.** One dashboard page, `pollPerCore` with `[37.4, 85]`; for every id of `themeIDs` and `light`/`dark`,
  `setLook` as in `TestBrowser_PerCoreMarkup_AC5`, then per meter `i` (selector
  `#cpu-per-core .core-meter:nth-child(i+1)`) `meterAccessibility` reads:
  - the names of the non-ignored `StaticText` nodes of the meter's subtree (`queryAXTree`, role `StaticText`) —
    want exactly `["C<i>", "<number>", "%"]` (`"37"`, `"85"`);
  - for `.core-bar` and `.core-fill` inside the meter, `Ignored` and the names of `IgnoredReasons` — want ignored, the
    bar with `ariaHiddenElement`, the fill with `ariaHiddenElement` or `ariaHiddenSubtree`.

  The comparison lives in `checkMeterAccessible`, so the test stays under gocognit's 15. Failure messages name theme,
  mode, meter, got and want.
- **AC2.** The subtest keeps its name's criterion id, is renamed to "AC1 buildStylePicker uses no innerHTML", and
  becomes `requireAbsent(t, "buildStylePicker", requireJSBody(t, js, "function buildStylePicker("), "innerHTML")`;
  its doc comment points to `TestBrowser_StylePickerRebuilt_AC1` for the clear.
- The header comment of `percore_test.go` names the accessible text among what the browser tests check.

Early draft PR: no

## Options considered

One option: spec AC1 fixes the accessibility tree (spec *Challenge*); AC2 reuses the existing browser test.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `percore_test.go` | new browser test and helpers, AC8 subtest removed |
| `internal/web` | `theme_test.go` | `TestAppJS_StylePickerClear_AC1` reduced |
| `internal/web` | `testhelpers_test.go`, `gaugescale_test.go`, `sparkcaption_test.go` | `axNode` added and used |

## Signatures (for the Dev's skeleton)

Test code only, no skeleton (tier `tests`). The Tester adds, in package `web`:

- `func axNode(t *testing.T, ctx context.Context, selector string) *accessibility.Node`
- `type meterAX struct { Exposed []string; Bar, Fill axHidden }` and `type axHidden struct { Ignored bool; Reasons []string }`
- `func meterAccessibility(t *testing.T, p *dashPage, index int) meterAX`
- `func checkMeterAccessible(t *testing.T, where string, index int, number string, got meterAX)`
- `func TestBrowser_PerCoreAccessible_AC1(t *testing.T)`

## Test files

`internal/web/percore_test.go`, `internal/web/theme_test.go`, `internal/web/testhelpers_test.go`.

Existing test code that calls a changed signature: none (`axIgnored` and `canvasAccessibility` keep theirs; the
Tester changes their bodies).

Files no unit test can cover: none.

## Areas

none (no change in behavior; `docs/areas/dashboard.md` already states it).

## Documentation updates

- `docs/UNIT_TESTS.md` (item 3, the list of behaviors the browser tier guards): "the per-core meters'
  independence of the alerts and of the theme" gains "and their accessible text" — Tester.

## Architecture check

No guarantee of `docs/ARCHITECTURE.md` or `.squad/project.md` is touched; test-only, decision 0050 unchanged.

## Security considerations

- [x] no limits.
- [x] none.

## Decision records

- none: applies decision 0050 and `docs/UNIT_TESTS.md` item 4 as they stand.

## Out of scope / follow-ups

See spec *Out of scope*: `checkBerryUnitHidden` stays; a follow-up issue may retire it once AC1 is merged.
