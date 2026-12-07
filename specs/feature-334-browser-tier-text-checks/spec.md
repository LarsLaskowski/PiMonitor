# Spec: Move the per-core markup and picker-clear text checks onto the browser tier

Source: Issue #334
Status: Approved by Lead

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

- AC1: A browser test polls two or more per-core values and checks, in every theme and mode, what the browser's
  accessibility tree exposes of each meter: its label `C<index>`, its number and the percent sign are exposed, and
  its bar with the fill is hidden from assistive technology. It reads the tree, not the `aria-hidden` attribute or
  `textContent`. The second subtest of `TestIndexHTML_PerCoreList_AC8` is removed. (E1, E2, N1, N2)
- AC2: `TestAppJS_StylePickerClear_AC1` is reduced to the static property it guards: the body of `buildStylePicker`
  contains no `innerHTML` (and the test fails when the function is missing); it no longer requires
  `options.replaceChildren()`. The clear itself stays guarded by `TestBrowser_StylePickerRebuilt_AC1`. (E1, N1, N2)
- AC3: For AC1 and AC2 the working record lists deliberately broken versions of `app.js` (and one of `style.css`), each run against the
  tests in a scratch copy with the test that catches it: for AC1 at least the bar without `aria-hidden`, a wrong
  label, a missing percent sign, `aria-hidden` on the whole meter and (in `style.css`) Berry's `.core-unit` set to
  `display: none`; for AC2 the clear removed (caught by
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

## Challenge

- Objection 1 (minor): AC1 named no way of reading "what assistive technology gets"; an attribute and
  `textContent` check passes a label or unit hidden by `display: none`, `visibility: hidden`, the `hidden` attribute
  or Berry's `.core-unit { display: none }`. Accepted: AC1 now requires the browser's accessibility tree, not the
  attribute or `textContent`, and AC3 lists Berry's `.core-unit { display: none }` as a broken `style.css` the test
  catches. How the tree is read is in `plan.md` (*Approach*).
