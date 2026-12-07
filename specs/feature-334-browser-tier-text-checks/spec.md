# Spec: Move the per-core markup and picker-clear text checks onto the browser tier

Source: Issue #334
Status: Draft

## Problem

The maintainers of `internal/web` rely on the browser tier of [decision 0050](../../docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md)
to prove what the dashboard scripts do; `docs/UNIT_TESTS.md` (item 4) asks for a browser test instead of a text check
whenever the criterion is behavior. Two tests still check `app.js` behavior by matching its source text (verified in
the code):

- the second subtest of `TestIndexHTML_PerCoreList_AC8` (`internal/web/percore_test.go`) requires, inside
  `perCoreMeter`, the fragments `setAttribute('aria-hidden', 'true')`, `.textContent = 'C' + index` and
  `.textContent = '%'`;
- `TestAppJS_StylePickerClear_AC1` (`internal/web/theme_test.go`) requires the literal `options.replaceChildren()`
  inside `buildStylePicker` and no `innerHTML` there.

A semantically equal rewrite (`bar.ariaHidden = 'true'`, a label built as `` `C${index}` ``, the picker emptied by a
loop) fails them, and a wrong script that keeps the fragments (the bar hidden but the label hidden too, a clear that
runs on the wrong element) passes them. The per-core meters' accessible text is checked by no browser test today:
`TestBrowser_PerCoreMeters_AC2` reads the label's `textContent` but neither the unit nor `aria-hidden`, and
`TestBrowser_PerCoreMarkup_AC5` only compares the markup between themes. The picker's clear is already run in the
browser: `TestBrowser_StylePickerRebuilt_AC1` opens the layout dialog twice and requires each theme once.

## Scenarios

none

## Errors and edge cases

- E1: A semantically equal rewrite of `perCoreMeter` or of the picker's clear passes every test of this feature;
  only a change of what the page exposes or shows fails one.
- E2: Without Chrome or Chromium the new browser test skips like the rest of the tier, and fails when `CI` is set
  (`docs/UNIT_TESTS.md`, item 4).

## Non-functional requirements

- N1: No change to `app.js`, `index.html` or `style.css`; the change is to tests and test documentation only, and
  adds no dependency (chromedp and its `cdproto` packages are in `go.mod` already).
- N2: The tests that guard static properties stay: the first subtest of `TestIndexHTML_PerCoreList_AC8` (the `ul`
  with `role="list"` and its `aria-label`), `TestAppJS_PerCoreNoInnerHTML_AC10` and `xss_test.go`.

## Acceptance criteria

- AC1: A browser test polls two or more per-core values and checks, in every theme and mode, what assistive
  technology gets from each meter: its label `C<index>` and its value with the percent sign are exposed, and its
  bar with the fill is not. The second subtest of `TestIndexHTML_PerCoreList_AC8` is removed. (E1, E2, N1, N2)
- AC2: `TestAppJS_StylePickerClear_AC1` is reduced to the static property it guards: the body of `buildStylePicker`
  contains no `innerHTML` (and the test fails when the function is missing); it no longer requires
  `options.replaceChildren()`. The clear itself stays guarded by `TestBrowser_StylePickerRebuilt_AC1`. (E1, N1, N2)
- AC3: For AC1 and AC2 the working record lists deliberately broken versions of `app.js`, each run against the
  tests in a scratch copy with the test that catches it: for AC1 at least the bar without `aria-hidden`, a wrong
  label, a missing percent sign and `aria-hidden` on the whole meter; for AC2 the clear removed (caught by
  `TestBrowser_StylePickerRebuilt_AC1`) and the clear written as `options.innerHTML = ''` (caught by the reduced
  check). It also lists one semantically equal rewrite per function that the old text check failed and the new
  tests pass. (E1)

## Out of scope

- The other source-text checks of `internal/web`, among them `checkBerryUnitHidden` (Berry's `.core-unit` CSS),
  which the issue does not name; a follow-up may retire it once AC1 covers every theme.
- The pre-existing `innerHTML = ''` clears elsewhere in `app.js` (#319 left them out of scope).

## Open questions

- Is the picker's clear already exercised in a browser? Answered: yes, `TestBrowser_StylePickerRebuilt_AC1` opens
  the dialog twice and requires each theme exactly once; without the clear the second opening lists every theme
  twice (from the code of `buildStylePicker` and `openLayoutModal`). AC2 therefore reduces rather than adds.
- Must the meters' accessible text hold in every theme? Answered: yes, `docs/areas/dashboard.md` (*Rendering*)
  states "label and value are read in every theme"; a theme that fails AC1 is a defect the plan names.

## Area documents

- `docs/areas/dashboard.md`: no change; it already states that the bars are hidden from assistive technology and
  label and value are read in every theme.
- `docs/UNIT_TESTS.md` (item 3/4, test documentation, not an area document): the per-core meters' accessible text is
  named among the behaviors the browser tier guards.

## Challenge notes

Spec challenge (mode spec) of `/home/user/PiMonitor/specs/feature-334-browser-tier-text-checks/spec.md`, issue #334.

**The spec holds up. I found no major objections.** I checked its factual claims against the code:
- **The two text checks:** they are as the spec describes. The second subtest of `TestIndexHTML_PerCoreList_AC8` is at `/home/user/PiMonitor/internal/web/percore_test.go:269-274`, and `TestAppJS_StylePickerClear_AC1` is at `/home/user/PiMonitor/internal/web/theme_test.go:1830-1841`. The function bodies they match are `perCoreMeter` at `internal/web/assets/app.js:199-221` and `buildStylePicker` at `app.js:140-160`.
- **No browser test reads the unit or `aria-hidden` today:** `TestBrowser_PerCoreMeters_AC2` reads only label, number, fill and level (`meterStatesJS`, `percore_test.go:301-306`).
- **The picker's clear is already covered in the browser:**
  - `openLayoutModal` (`app.js:1027-1031`) calls `buildStylePicker` on every opening.
  - `readPicker` (`theme_test.go:1888-1895`) collects every radio.
  - `TestBrowser_StylePickerRebuilt_AC1` (`theme_test.go:1900-1927`) compares the radios with the theme ids using `slices.Equal`.
  - So with the clear removed, the second opening lists every theme twice and the test fails. Reducing AC2 rather than adding a test is right.
- **Berry's percent sign is still read:** Berry hides it with `.sr-only` declarations, not `display: none` (`checkBerryUnitHidden`, `percore_test.go:236-249`). That matches the "exposed in every theme" claim and `docs/areas/dashboard.md:170`.
- **N1 (no new dependency) holds:** chromedp and cdproto are in `go.mod` (lines 6-7), and `cdproto/accessibility` is already used in two test files.

**Objection 1 (minor):** AC1 says "what assistive technology gets" but does not name how the test reads it. A test that checks the `aria-hidden` attribute and `textContent` would pass a wrong build where the label or unit is hidden another way: `display: none`, `visibility: hidden`, the `hidden` attribute, or a Berry `.core-unit { display: none }` in `style.css`.

Evidence: the repository already reads the real accessibility tree in two helpers:
- `axIgnored` in `/home/user/PiMonitor/internal/web/gaugescale_test.go:68-76`
- `axString` / `canvasAccessibility` in `/home/user/PiMonitor/internal/web/sparkcaption_test.go:588-609`

Both use `accessibility.GetPartialAXTree`.

Instruction for the plan and the Tester:
- For AC1, read each meter through the CDP accessibility tree, reusing or generalising `axIgnored`. Require the label `C<index>` and the number and `%` to be present and not ignored, and the `.core-bar` and `.core-fill` to be ignored. Do not test the `aria-hidden` attribute.
- In AC3, add one broken `style.css` to the AC1 list: Berry's `.core-unit` set to `display: none`. It shows that AC1 covers what the out-of-scope follow-up would retire from `checkBerryUnitHidden`.
