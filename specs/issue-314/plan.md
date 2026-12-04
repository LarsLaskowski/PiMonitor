# Plan: Enforce the console- theme id prefix convention with a test

Source: Issue #314
Tier: trivial — test code plus a sentence in a decision record and an area document, which tier `tests` does not admit.
Security areas touched: none

## Problem / root cause

Decision 0049 reserves the `console-` id prefix, but no test checks the registry ids against it, nor that `|=` on
`data-style` stays Console's (facts 2-3).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `style.css:1648-1649` states the reservation | the comment only explains the prefix match | refuted |
| 1a | `dashboard-look.md:44-45` and 0049 *Consequences* state it | read | confirmed |
| 2 | No test enforces the reservation | grep of `internal/web/*_test.go` | confirmed |
| 3 | A registered variant without its palette blocks goes unnoticed | `TestStyleCSS_ThemeTokenSets_AC10` (`theme_test.go:378-394`) checks every registered id's blocks (`themeBlockProblemsFor`, 162-189) | refuted |
| 4 | The registry reader silently skips any entry not written `Object.freeze({ id: '…', name: '…' })` | `theme_test.go:26, 48-58` | confirmed |
| 5 | Registered ids: `clear`, `console`, `berry`, `console-color` | `theme-init.js:3-8` | confirmed |
| 6 | All 74 `|=` in `style.css` are `data-style|="console"` (one inside a comment) | `grep -o` counts: 74 and 74 | confirmed |
| 7 | Decision 0049 is unreleased | `git tag --contains ef734ec` (its commit) empty | confirmed |

## Acceptance criteria

- AC1: A registry fixture read by `parseThemeRegistry` with an unlisted id `console-x` yields a problem containing `console-x` and `0049`; the shipped registry yields none.
- AC2: A listed variant that is not registered yields a problem naming it.
- AC3: A registered Console variant lacking any one of its three palette blocks fails the palette check; with all three it passes.
- AC4: A stylesheet fixture with `[data-style|="berry"]` fails the prefix-match check, naming the value; the shipped `style.css` passes.
- AC5: Each check runs against a passing and a failing fixture.
- AC6: A registry entry the reader does not parse makes the registry check fail, quoting the unread text; the shipped registry passes (fact 4).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestThemeRegistry_ConsolePrefixReserved` subtests "AC1 …" | `internal/web/theme_test.go` |
| AC2 | `TestThemeRegistry_ConsolePrefixReserved` subtests "AC2 …" | `internal/web/theme_test.go` |
| AC3 | `TestStyleCSS_ConsoleVariantPaletteBlocks` subtests "AC3 …" | `internal/web/theme_test.go` |
| AC4 | `TestStyleCSS_PrefixMatchOnlyForConsole` subtests "AC4 …" | `internal/web/theme_test.go` |
| AC5 | the three tests above, each with a passing and a failing case | `internal/web/theme_test.go` |
| AC6 | `TestThemeRegistry_ConsolePrefixReserved` subtests "AC6 …" | `internal/web/theme_test.go` |

## Approach

All in `theme_test.go`, by the Tester in step 6 (mode `coverage`). Each helper is pure (text in, `[]string`
problems out), so fixtures and shipped assets share it.

- `consoleVariants = []string{"console-color"}`, commented as decision 0049's list.
- `consolePrefixProblems(ids, variants []string) []string`: per id with `strings.HasPrefix(id, "console-")` not in `variants`: `theme-init.js: theme id "<id>" starts with "console-" but
  is not in consoleVariants; Console's rules reach it by prefix match (decision 0049)`; per variant not in `ids`:
  `consoleVariants: "<v>" is not a registered theme id`.
- `registryReadProblems(src string) []string` (AC6): no `PIMONITOR_THEMES` array → a problem; else remove every
  `themeEntryRE` match and comments (`jsCommentRE`) from the array body, and any text left besides whitespace and
  commas is a problem quoting it. Failing cases: double-quoted id, backtick id, no `Object.freeze`,
  `name` before `id`, a spread `...MORE`.
- AC3 reuses `themeBlockProblems`: the passing fixture is `themeFixtureCSS("", tokens,
  []string{"console-x"})` with ids `clear, console-x`; three failing cases each delete one of `console-x`'s blocks
  and expect `console-x: 0 rules for <that selector>, want exactly 1`. The live check stays AC10's (fact 3; AC2 keeps
  every variant registered).
- `prefixMatchProblems(css string) []string` (AC4): strip comments with `cssCommentRE`, scan the whole text (so
  `@scope` preludes and `:is()` count), value compared case-sensitively with `console`. Accepted forms, each a case: double, single or no quotes; whitespace inside the brackets; attribute name in any case;
  namespace prefix (`*|data-style`); `i`/`s` modifier; inside `:is()`. Pass: `|="console"`, `|=console`,
  `[data-style="berry"]`, `[data-theme|="berry"]`, a commented-out `|="berry"`. Fail: each form with `berry`, plus
  `|="console-color"` and `|="Console"`. Not handled: CSS escapes (a lint, not an adversarial filter).

Early draft PR: no

## Affected projects and types

`internal/web/theme_test.go`; the two documents below.

## Signatures (for the Dev's skeleton)

None: test helpers only, named in *Approach*; no skeleton.

## Test files

`internal/web/theme_test.go`; affected call sites: none; uncoverable files: none.

## Areas

`docs/areas/dashboard-look.md (+22 words)` (2252 words now): after "(a new theme id must not start with `console-`
unless it is a Console variant)" (line 45), that a test (`theme_test.go`) guards it against its list of Console
variants and rejects the prefix match on `data-style` for any other value.

## Documentation updates

- `docs/areas/dashboard-look.md` — the sentence of *Areas*, Dev, step 6.
- Decision 0049 *Consequences* — done by the Lead in step 2.

No README, API or changelog change.

## Architecture check

None touched.

## Security considerations

- [x] no limits.
- [x] none.

## Decision records

- 0049 — unreleased (fact 7), extended in place.

## Out of scope / follow-ups

- `^=`, `*=`, `$=` on `data-style`: unused; the issue names `|=` only.
- Changing 0049's scoping; the CSS reader's comma handling (#313).
