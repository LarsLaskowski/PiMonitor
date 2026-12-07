# Plan: Scope absence assertions in asset tests

Source: Issue #309
Tier: trivial — test code and `docs/UNIT_TESTS.md` plus a note in `.squad/stack.md`, which tier `tests` does not admit; no production code changes.
Security areas touched: none

## Problem / root cause

Three asset tests still assert a construct absent from a whole file although they protect one function or element
(facts 3–5); no rule says how to scope such a check, and no planning step looks for one.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The lesson needs only this repository's files; a product PR may change `.squad/stack.md`, not the Lead charter | issue label `squad`; `.squad/routing.md` *Scope of a product PR* | confirmed |
| 2 | The #221 test still forbids `grid-template-columns` in all of `style.css` | `layout_test.go:477-541` checks only `main` rules (`mainGridSelectors`, c0f715e) | refuted |
| 3 | `TestAppJS_TemperatureNAUsesZoneNotCelsius` scans all of `app.js`; the gate is in `renderMetrics` | `temperature_test.go:21`; `app.js:395,421` | confirmed |
| 4 | `TestAppJS_NoManualModalKeyHandling` forbids `e.key === 'Enter'`/`' '` in all of `app.js`; card headers and modals are wired in `wireDetailModal`, `wireModalFocusReturn`, `wireBackdropDismiss`, `wireLayoutModal`, `wireAPIKeyModal`, `wireUpdatesModal` | `dialog_test.go:117`; `app.js:732,744,1033,1080,1090,1194` | confirmed |
| 5 | `TestIndexHTML_MainHasNoColumnWrappers` forbids `class="column"` in all of `index.html`; it protects wrappers between `<main>` and its cards | `layout_test.go:44`; `index.html:38-141` | confirmed |
| 6 | Every other whole-file absence check enforces a file-wide rule (CSP/XSS/self-containment, no fake buttons or dialogs, removed names, theme reads) | non-negated checks on whole assets: `dialog_test.go:38,41,95,113`; `look_test.go:213,216,272,645,774,832`; `palette_test.go:366`; `theme_test.go:384,389,590,593,632,675,1847`; `statusdot_test.go:100`; `xss_test.go` | confirmed |
| 7 | The Lead reads `.squad/stack.md` before every plan, `docs/UNIT_TESTS.md` only for test doubles | `.claude/agents/squad-lead.md` | confirmed |

## Acceptance criteria

- AC1: `docs/UNIT_TESTS.md`, item 3, states: an absence assertion is scoped to the function body, CSS rule or
  markup element it protects; it covers a whole file only when its rule holds for the whole file (CSP, XSS, a
  removed name), and its doc comment says so; a scoped check fails when its scope is missing. The *Checklist for
  new tests* gains a line for it.
- AC2: `.squad/stack.md`, *Writing tests*, gains the planning check of *Approach*.
- AC3: The temperature check reads only `renderMetrics`: it reports the celsius-truthiness gate there, not the same
  text in another function, and fails when `renderMetrics` is missing.
- AC4: The Enter/Space check reads only the six functions of fact 4: it reports `e.key === 'Enter'` or
  `e.key === ' '` in one of them, not in another function, and fails when one is missing. The removed helper names
  stay a whole-file check, its doc comment saying why.
- AC5: The `class="column"` check reads only `<main>` outside its card `<section>`s: it reports a wrapper there,
  not `class="column"` inside a card, and fails when `<main>` is missing.
- AC6: `internal/web` tests pass on today's assets.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | check: Reviewer reads item 3 and the checklist line | `docs/UNIT_TESTS.md` |
| AC2 | check: Reviewer reads the paragraph against *Approach* | `.squad/stack.md` |
| AC3 | `TestTemperatureGateProblems_AC3` (gate in `renderMetrics`; only elsewhere; no `renderMetrics`); asset test rescoped | `internal/web/temperature_test.go` |
| AC4 | `TestManualKeyHandlingProblems_AC4` (Enter in `wireDetailModal`; Space in `wireLayoutModal`; Enter elsewhere; one function missing); asset test rescoped | `internal/web/dialog_test.go` |
| AC5 | `TestMainColumnWrappers_AC5` (wrapper around cards; inside a card; no `<main>`); asset test rescoped | `internal/web/layout_test.go` |
| AC6 | check: `go test ./internal/web -race` passes | — |

## Approach

Each rescoped check becomes a helper returning its findings, like `mainGridSelectors`, table-tested on fixtures:
`temperatureGateProblems(js string) []string`, `manualKeyHandlingProblems(js string) []string`,
`mainColumnWrappers(html string) []string`, using `jsFunctionBody` (`""` when missing: a finding). Fact 6 stays.

Text for `.squad/stack.md`, *Writing tests*, after *Collector bugs* (Tester reports it, orchestrator writes it):

> **Absence checks in asset tests.** Before a plan states that no existing test is affected by a change to
> `internal/web/assets/`, grep `internal/web/*_test.go` for every construct the change introduces (a CSS property,
> a class or attribute, a JS idiom: `grep -n '<construct>' internal/web/*_test.go`) and read each hit inside an
> absence check (`if strings.Contains`, `requireAbsent`, a reported regexp match); a check the change trips is
> listed in the plan's *Test files* with its owner. How such a check is scoped: `docs/UNIT_TESTS.md`, item 3.

The bare construct also finds a regexp check; the Lead reads `.squad/stack.md` (fact 7).

Early draft PR: no

## Signatures (for the Dev's skeleton)

None (*Approach*).

## Test files

`internal/web/temperature_test.go`, `internal/web/dialog_test.go`, `internal/web/layout_test.go`: Tester, step 6
(mode `coverage`). Existing call sites of a changed signature: none. Files no unit test can cover: none.

## Areas

none (no change in behavior)

## Documentation updates

- `docs/UNIT_TESTS.md` — item 3 and checklist (AC1); Tester.
- `.squad/stack.md` — *Writing tests* (AC2); Tester reports, orchestrator writes.
- No changelog exists; no other document states a test convention (sweep of `docs/`).

## Architecture check

No guarantee touched; the CSP and XSS guard tests keep their whole-file scope.

## Security considerations

- [x] no limits
- [x] none

## Decision records

- none: a test convention, stated in `docs/UNIT_TESTS.md`

## Out of scope / follow-ups

- No `squad-upstream` issue: the check reaches the Lead through `.squad/stack.md`.
