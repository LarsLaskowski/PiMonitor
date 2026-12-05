I picked tier `patch` for issue #315, so I wrote no `plan.md`. My role rules say tiers `docs` and `patch` get no `plan.md`; this result is the content to write verbatim to `specs/issue-315/result.md` with `squad-notes.py`. That overrides the "write plan.md" in my task. I edited nothing in the repository.

**Tier: `patch`.** The change is three small edits: one literal in a CSS declaration, a tighter assertion plus subtest names in one test, and two lines in an area document. That is about 10 changed lines outside `specs/`, well under `PATCH_MAX_LINES` = 30. No logic or control flow changes and no dependency, permission or schema changes.

**Security areas touched: none.** The stack names system fonts only, adds no URL, `@font-face` or font file, and leaves the CSP and every other area in `.squad/project.md` alone. So the tier is not `patch/security`.

**Stack chosen:** the issue's recommended one. It contains every family of #219 §2 and of today's value, in order, with the generic `monospace` last. It differs from #219 §2 only by adding `"DejaVu Sans Mono"` before `monospace`. That family is the one installed by default on Raspberry Pi OS / Debian, which is where the dashboard runs. Because I am adopting the issue's own recommendation, no decision record is needed (the issue asks for one only for a different stack, and README *Rules* needs no record for a routine change). Decision records: none.

**Facts I checked**
- `internal/web/assets/style.css:1651-1655` is the only Console `font-family` rule. Its selectors are `:root[data-style|="console"] body, button, input` and its value is `ui-monospace, "SF Mono", Menlo, Consolas, "DejaVu Sans Mono", monospace`. The prefix match covers Console and Console Color (record 0049). The issue's claim is confirmed.
- The only other `font-family` in the assets is Clear's body stack at `style.css:675`. Berry declares no font of its own and inherits Clear's, so a change confined to the Console-scoped declaration leaves Clear and Berry unchanged.
- `checkMonoStack` (`internal/web/look_test.go:598-612`) only checks `ui-monospace` contained, a `monospace` suffix and no `system-ui`. The issue's claim is confirmed.
- Declaration values are whitespace-normalized by `parseCSSRules` (`internal/web/palette_test.go:106`), so an exact string comparison is reliable.
- `checkNoFontFiles` (`look_test.go:636`) already guards `@font-face`, font URLs and font files.
- No other document names the stack (grep for `SF Mono|DejaVu|ui-monospace|Cascadia` outside `specs/`). `docs/areas/dashboard-look.md` does not state it today.

**Acceptance criteria**
- **AC1** — The single Console `font-family` declaration in `style.css` is exactly `ui-monospace, "SF Mono", "Cascadia Mono", "Segoe UI Mono", Menlo, Consolas, "Liberation Mono", "DejaVu Sans Mono", monospace`. It stays on `:root[data-style|="console"] body, button, input`, so it applies to Console and Console Color.
- **AC2** — `TestStyleCSS_ConsoleMonospace_AC4` compares the whole declaration value against that exact stack, in order, not only its first and last entry.
- **AC3** — No font file, `@font-face` or font URL is added.
- **AC4** — Clear and Berry are unchanged: Clear's body stack at `style.css:675` is untouched and no rule outside the Console scope changes.

**Exact edits**
1. **Tester (written first, on the unfixed head; the orchestrator confirms it fails):** in `internal/web/look_test.go`:
   - Add a constant `consoleMonoStack` holding the AC1 stack as a raw string literal.
   - In `checkMonoStack`, replace the three-part condition at line 608 with `d.value != consoleMonoStack`. The error message should state got and want, e.g. `"style.css: Console font-family = %q, want %q"`.
   - Rename subtest "AC4 the stack is declared once, in one Console rule" to "AC1 AC2 AC4 the full stack is declared once, in order, in one Console rule".
   - Rename subtest "AC4 no font file, @font-face or font url" to "AC3 AC4 no font file, @font-face or font url".
   - Keep the function name, as the issue's AC2 names it.
   - It fails before edit 2 because the current value lacks `"Cascadia Mono"`, `"Segoe UI Mono"` and `"Liberation Mono"`.
2. **Orchestrator:** `internal/web/assets/style.css:1654` becomes
   `  font-family: ui-monospace, "SF Mono", "Cascadia Mono", "Segoe UI Mono", Menlo, Consolas, "Liberation Mono", "DejaVu Sans Mono", monospace;`
3. **Orchestrator:** `docs/areas/dashboard-look.md`, in the Console bullet (*Theme*), after the sentence ending "Only the unit gap `.metric-unit::before` is an unscoped rule." (line 46), append on new lines of the same bullet, about +55 words:
   `Its typeface is one system monospace stack, declared once for` `body`, `button` and `input`: `ui-monospace, "SF Mono", "Cascadia Mono", "Segoe UI Mono", Menlo, Consolas, "Liberation Mono", "DejaVu Sans Mono", monospace` `— SF Mono and Menlo for macOS, Cascadia Mono, Segoe UI Mono and Consolas for Windows, Liberation Mono for Linux desktops, DejaVu Sans Mono for Raspberry Pi OS; no font file is shipped.`
   (The literal stack goes in backticks as one code span; the area document is far below `AREA_MAX_WORDS` = 5000.)

**Test or check per edit**
- Edit 1 is the test itself (AC2).
- Edit 2 is covered by `TestStyleCSS_ConsoleMonospace_AC4`: subtest "AC1 AC2 AC4 …" for AC1, "AC3 AC4 no font file …" for AC3, and the existing "AC4 Clear keeps the sans stack" for AC4. Run as *Test (project)* `go test ./internal/web/ -run TestStyleCSS_ConsoleMonospace_AC4`.
- AC4 is also a check for the Reviewer: the `style.css` diff is the one line 1654, inside the Console scope.
- Edit 3: *Format check*; the Reviewer confirms the stack in the text equals the CSS.
- `style.css` is an embedded file, so the orchestrator also runs the *Image build check* reproduction before the review: `go mod download`, then `GOFLAGS=-mod=readonly GOPROXY=off go build ./...`.
- Step 7, *Gates of a patch*, production-code row: *Format check*, *Analyzer gate*, *Test with coverage*, *Coverage gate*.

**Documentation updates:** only `docs/areas/dashboard-look.md` (edit 3). No changelog file exists in the repository, and the PR template has no changelog item.

**Out of scope:** Clear's and Berry's sans stack, font sizes and weights.

**Related defect:** none found.

RESULT: DONE
