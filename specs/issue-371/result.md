# Lead result: issue #371 (mode `plan`)

## Tier

**`patch/security`**, raised from `docs` in step 7 (*Amendments*). `.squad/stack.md` changes as documentation: no command the pipeline runs changes, and *Security areas* is untouched. `internal/collector/memory.go` is reformatted with `gofmt`, which changes whitespace only. There is no `plan.md`. The diff is 30 changed lines outside `specs/` (14 in `stack.md`, 16 in `memory.go`), exactly `PATCH_MAX_LINES`.

- **Security areas touched:** *Parsing of local input* (`/proc/meminfo` in `internal/collector`), by path only: the parsing is unchanged.
- **Decision record:** none. The Node toolchain question is already answered by `docs/ARCHITECTURE.md` (*Web dashboard*: "no bundler, no npm toolchain") and by option 3 of decision 0050, which was rejected for adding "a second toolchain and package manager in a Go repository". This change applies that line and contradicts no record.

## Decision

Take the issue's fallback: document the rules in `.squad/stack.md`, *Analyzer gate*, with how to avoid them. No Stylelint or ESLint is added.

**Options considered**

1. **Stylelint and ESLint in the *Analyzer gate*.** Lost for three reasons:
   - It brings a second package manager with its own lock file and updates into a Go repository that has deliberately avoided one.
   - `eslint-plugin-sonarjs`, the plugin the issue names, covers only one of the listed rules itself (see the table). S7773 and S7778 need `eslint-plugin-unicorn` as well, and the five `Web:*` findings stay uncovered.
   - `analyzer-check.py` and `analyzer_common.py` are template-managed, so a local edit is lost on the next refresh.
2. **A Go test in `internal/web` that rejects duplicate selectors.** This needs no Node and could reuse the tests' CSS reader. It lost because it covers one rule only, whose findings the issue ties to a single pull request (#296), and it would have to copy SonarQube's matching. It is the first step to take if `css:S4666` comes back despite the note.
3. **Document the rules (chosen).** The cost is that nothing enforces the notes locally. The *Sonar gate* stays the check.

## Verified facts

The tool columns come from reading the published packages (`stylelint` 18.3.0, `eslint-plugin-sonarjs` 4.2.3, `eslint-plugin-unicorn` 81.0.2). No linter was run against the old findings.

| Rule | Local tool that has it | Evidence | In `stack.md` today |
| --- | --- | --- | --- |
| `css:S4666` | Stylelint `no-duplicate-selectors` | rule source; SonarQube's rule text; fix commit 89c586b0 (#296) merged repeated `header`, `.header-brand`, `.alert-banner-icon` and `.bar-label .bar-pct` blocks | no |
| `javascript:S7773` | `eslint-plugin-unicorn` `prefer-number-properties`; not shipped in sonarjs, whose README refers to unicorn | fixes 89c586b0 (`parseFloat`) and 19017f68 (`NaN`, #341). Unicorn's `checkNaN` is off by default, so the #341 finding would need that option | no |
| `javascript:S7778` | `eslint-plugin-unicorn` `prefer-single-call`; not shipped in sonarjs | fix b777578e (#347) merged consecutive `rows.push` calls | no |
| `javascript:S3776` | `eslint-plugin-sonarjs` | rule directory `cjs/S3776`; SonarQube's threshold is 15; fix 576b37c2 (#364) extracted `upsOkRows` | only the Go rule |
| `Web:S6843`, `Web:S6819`, `Web:S6822` | none of the named tools. The sonarjs README refers to `eslint-plugin-jsx-a11y`, which checks JSX, not a plain `index.html` | package README and contents | **yes**, with decisions 0047 and 0054 |

- **Correction to the issue:** the three `Web:*` rules are already documented, so only the four others are missing.
- `style.css` on the current head has no selector list repeated within the same at-rule context (scratch script, keyframes left out).
- **Not checked:** the issue's counts (11 of 41 pull requests, findings per rule). The change does not rest on them.

## Exact edits (owner: orchestrator)

**File `.squad/stack.md`, section *Analyzer gate*.** Insert the following directly after the line ``  cannot hold), is ignored for that file in `sonar-project.properties` (decision 0054).`` and before the blank line that precedes "Changed shell scripts". Nothing else changes.

```markdown
- `css:S4666` (duplicate selector): before adding a rule to `internal/web/assets/style.css`, search the file for its
  selector and extend the existing block instead of writing a second one in the same context (top level, or the same
  `@media` condition); do not list a selector twice in one rule either.
- `javascript:S7773` (global number function or value): write `Number.parseFloat`, `Number.parseInt`, `Number.isNaN`,
  `Number.isFinite` and `Number.NaN`, not the globals. `Number.isNaN` and `Number.isFinite` do not convert their
  argument, so convert a string first.
- `javascript:S7778` (consecutive calls that one call can replace): pass all values to one `push(…)`,
  `classList.add(…)` or `classList.remove(…)` instead of calling it several times in a row on the same object.
- `javascript:S3776` (cognitive complexity of a function above 15; `gocognit` covers Go only): move a branch of a
  render function that builds its own rows into a helper, as `upsOkRows` in `internal/web/assets/app.js` does.

The `css:*`, `javascript:*` and `Web:*` rules have no local check on purpose: Stylelint and ESLint would bring a Node
toolchain into a repository that has none (`docs/ARCHITECTURE.md`, *Web dashboard*; decision 0050, option 3), and
neither covers the `Web:*` rules for a plain HTML page.
```

**File `internal/collector/memory.go`, function `memAndSwapFromFields`.** Run `gofmt -w internal/collector/memory.go`. It removes one tab of indentation from the 8 lines after `return Memory{` (8 added, 8 removed). Nothing else changes. No new test: `TestMemAndSwapFromFields` covers the statement.

**Documentation sweep:** no other document needs an edit. `docs/UNIT_TESTS.md`, `docs/CONTRIBUTING.md` and `AGENTS.md` only point to the *Analyzer gate*, and decisions 0047 and 0054 refer to this list without enumerating it. No changelog entry, because nothing changes for users.

## Acceptance criteria

All are checked in Security's diff round, AC4 and AC5 with the commands they name.

- **AC1:** The *Analyzer gate* section of `.squad/stack.md` names `css:S4666`, `javascript:S7773`, `javascript:S7778` and `javascript:S3776`, each with what it flags and how to avoid it.
- **AC2:** Every rule in the issue's table is in that section. The existing entries for `Web:S6822`, `Web:S6843` and `Web:S6819` are unchanged.
- **AC3:** The section says why these rules have no local check, pointing to `docs/ARCHITECTURE.md` and decision 0050.
- **AC4:** Outside `specs/`, the diff changes only `.squad/stack.md` and `internal/collector/memory.go`: no Node dependency, no template-managed file. Check: `python3 .squad/tools/scope-check.py --tier patch`.
- **AC5:** `gofmt -l .` lists no file, and `git diff -w origin/main -- internal/collector/memory.go` is empty.

**Gates:** the documentation and production code rows of *Gates of a patch* (*Format check*, *Analyzer gate*, *Test with coverage*, *Coverage gate*) and `scope-check.py --tier patch`, then one round of Security in mode `diff` against `result.md`, which reads AC1 to AC5.

## Amendments

| Criterion | Change | Reason |
| --- | --- | --- |
| AC4 | allows `internal/collector/memory.go` and checks with `--tier patch` | *Format check* covers the whole repository and fails on this file, which is already unformatted on `main` |
| AC5 | added | states the reformatting and that it changes whitespace only |

**For the pull request description:** say that the issue's first proposal, the local linters, was evaluated and not adopted, and why. The user can then object before the merge. Also say that `memory.go` is reformatted, without a change in behavior.

**Follow-up issues:** one, a `gofmt` check in CI (the step 7 decision).

RESULT: DONE
