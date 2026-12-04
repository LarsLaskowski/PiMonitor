# Plan: Run the dashboard scripts in tests instead of matching their source text

Source: Issue #313
Tier: security — the change adds a module dependency (chromedp, test-only), which `.squad/stack.md` (*Dependencies*) makes a `security`-tier change; no production code changes.
Security areas touched: dependency (`github.com/chromedp/chromedp` v0.24.3 with `github.com/chromedp/cdproto` and `github.com/go-json-experiment/json`, imported only by `_test.go` files); a browser process started by `go test` (sandbox, network isolation: *Security considerations*)

## Problem / root cause

The tests of `internal/web` read the embedded assets as strings and match code fragments, because nothing in the
repository runs `theme-init.js`, `app.js` or `style.css` (`docs/UNIT_TESTS.md`, *Test types* 3: "A JS test framework is
deliberately not part of this repository"). Examples the issue names are confirmed in *Verified facts*. No defect in
the dashboard is known; the defect is in the safety net: criteria of #218, #221, #219/#220/#304 are "covered" by
text matches, #221 AC7 only by hand, and the CSS reader `parseCSSRules` (`internal/web/palette_test.go:75`) splits
selector lists on every comma (`:79`).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The issue's examples match their source text: `percore_test.go:151` requires `children.length !== values.length`; `theme_test.go:1062` requires the two `repaintCanvases` statements; `theme_test.go:213/259/290` check the code shape of `theme-init.js`; `palette_test.go:79` splits on every comma; `percore_test.go:13` leaves the rendering to a manual run | the files at the lines named | confirmed |
| 2 | `app.js` is one IIFE that exposes nothing; a test reaches it only through the DOM, `localStorage`, `matchMedia`, timers and HTTP. `theme-init.js`, `chart.js`, `gauge.js` are classic scripts whose top-level declarations (`PIMONITOR_THEMES`, `drawSparkline`, `drawGauge`) are globals | `app.js:1,1833`; `index.html:9,204-206` | confirmed |
| 3 | `go get` reaches the module proxy here: chromedp v0.24.3 (requires `cdproto` v0.160.12 and `go-json-experiment/json`, Go ≥ 1.25) and goja both resolve | scratch module, `go get …@latest`, `go mod graph` | confirmed |
| 4 | A browser exists here: `/usr/bin/google-chrome` is a wrapper around `/opt/pw-browsers/chromium` (Chrome for Testing 158) that adds `--no-sandbox` as root; chromedp finds and drives it (navigate to an `httptest` page and read a layout width, 0.9 s) | `file /usr/bin/google-chrome`; scratch probe | confirmed |
| 5 | Under the production CSP (`script-src 'self'`, `middleware.go:51`), a script added with `Page.addScriptToEvaluateOnNewDocument` runs before the page's own scripts and can replace `setTimeout` (the page's timer never fired), and `Runtime.evaluate` works | scratch probe with that CSP header | confirmed |
| 6 | `go get github.com/chromedp/chromedp@v0.24.3` alone lets test files importing `chromedp`, `cdproto/cdp`, `cdproto/page`, `cdproto/emulation` compile (`-mod=readonly`); `go mod tidy` then makes chromedp and cdproto direct requirements, and `GOPROXY=off go test` passes | scratch module | confirmed |
| 7 | chromedp v0.24.3 has a generic API (`Run[T]`, `Evaluate[T]`, `Do`, `Func`, protocol commands through `cdp.Call(ctx, target, page.X, params)`), unlike older published examples; the Tester reads it from the module source | `chromedp@v0.24.3/action.go:32-100`, `cdproto/page/page.go:43` | confirmed |
| 8 | chromedp adds `--no-sandbox` only when the process runs as root; its default options include `--disable-background-networking` | `allocate.go:241`, `:96` | confirmed |
| 9 | `internal/httpapi` imports `internal/web` only in a test file, so `internal/web` tests can import `httpapi` without a cycle; `httpapi.New(metrics, cfg, staticHandler, log)` serves the real routes, middleware and CSP | `grep`, `server.go:148` | confirmed |
| 10 | `per_core_percent` is `omitempty`: the real API sends no `[]`, so "missing" and "empty" are the same response | `collector/types.go:12` | confirmed |
| 11 | `main` has 3 columns above 1100 px, 2 at 721–1100 px, 1 at 720 px and below; Clear's `.core-fill` has `transition: width 0.4s` | `style.css:802-818`, `:2331` | confirmed |
| 12 | A JavaScript file under `testdata/` would be analyzed by SonarQube as source and counted in coverage on new code (`sonar.exclusions` excludes only `**/*_test.go`, coverage exclusions only `assets/**`) | `sonar-project.properties:16-34` | confirmed |
| 13 | 0049 is unreleased (no tag contains it), 0031 is released (v1.4.0) | `git tag --contains` | confirmed |
| 14 | `Emulation.setEmulatedMedia` with `prefers-color-scheme` fires the page's `matchMedia(…).addEventListener('change')` listener | to verify: Tester, step 5, first case of the live-scheme subtest; if it does not fire, the Tester reports before writing more (Lead decides) | unverified |
| 15 | `document.getAnimations()` returns the running CSS transitions and `finish()` jumps each to its end, so a measured fill extent is final | to verify: Tester, step 5, in the fill-extent subtest (a measurement right after a value change equals the final one) | unverified |
| 16 | The GitHub-hosted `ubuntu-latest` runner has Chrome on `PATH` but cannot start its sandbox as its non-root user (AppArmor forbids the unprivileged user namespaces), so the decided fallback is applied (*Approach*, Browser) | measured: the first CI run of draft PR #320 (Chrome died with "No usable sandbox … AppArmor") | confirmed |
| 17 | GitHub sets `CI` in every job, so a missing browser fails and the sandbox is dropped only there | to verify: the AC4 dry run on the draft PR (orchestrator) | unverified |

## Acceptance criteria

- AC1: A documented test tier executes `theme-init.js`, `app.js`, `chart.js`, `gauge.js` and `style.css` in headless
  Chrome/Chromium; its command is listed in `.squad/stack.md` (*Test (browser)*) and the tier is described in
  `docs/UNIT_TESTS.md`.
- AC2: Every criterion of the issue's section 2 is verified by executing the assets (cases in *Approach*, Browser
  cases); each test fails on the mutants listed for it (*Approach*, Mutations), which the Tester runs and reports.
- AC3: The browser tests make no request outside the `httptest` server and assert nothing on the wall clock.
- AC4: `go test ./...` passes on a machine without a browser (the browser tests skip with the message
  `browser tests skipped: no Chrome or Chromium found (set PIMONITOR_CHROME)`); with `CI` set, a missing browser fails
  them, so CI runs the whole tier or fails.
- AC5: The text tests of the criteria in the issue's section 2 are removed or reduced as *Approach*, Removals, lists;
  what remains of them guards only static properties (issue section 3). Behavioral text tests of other criteria stay
  and are listed in a follow-up issue (*Out of scope / follow-ups*).
- AC6: `parseCSSRules` splits a selector list only on commas outside parentheses; `:is(a, b) c, d` gives the two
  selectors `:is(a, b) c` and `d`.
- AC7: The new modules are required only by test files (`go list -deps ./cmd/pimonitor` names none of them),
  `govulncheck` stays clean, and the *Analyzer* and *Coverage gates* pass.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | check: the Reviewer reads the *Test (browser)* row of `.squad/stack.md` and the browser section of `docs/UNIT_TESTS.md` against the harness; the tests of AC2 are the tier | — |
| AC2 | `TestBrowser_ThemeInit_AC2`, `TestBrowser_ThemeChoice_AC2`, `TestBrowser_StorageThrows_AC2` (theme_test.go), `TestBrowser_PerCoreMeters_AC2`, `TestBrowser_PerCoreLayout_AC2` (percore_test.go); check: the Tester's step-5 report names, per mutant of *Mutations* (run in a scratch worktree), the failing test and the passing run on the unchanged head, and the Reviewer confirms every mutant is listed and caught | `internal/web/theme_test.go`, `internal/web/percore_test.go` |
| AC3 | `TestBrowser_OnlyLoopbackRequests_AC3`; check: the Reviewer finds no sleep, no wall-clock read and no duration assertion in the browser tests | `internal/web/testhelpers_test.go` |
| AC4 | `TestMissingBrowser_SkipOrFail_AC4`, `TestWithoutSandbox_OnlyInCI_AC4`; CI: dry run on the early draft PR — the Tester's patch makes `findBrowser` report no browser, CI's test jobs must turn red, then the revert (*Dry-run artifacts*) | `internal/web/testhelpers_test.go` |
| AC5 | check: the Reviewer compares the diff of the test files with *Removals* | — |
| AC6 | `TestParseCSSRules_TopLevelCommas_AC6` | `internal/web/palette_test.go` |
| AC7 | check: the Dev runs `go list -deps ./cmd/pimonitor` (no `chromedp`, `cdproto`, `go-json-experiment`) and `go tool govulncheck -test ./...` (clean) in step 6 and reports both; CI: the `govulncheck` job; the gates of step 7 | — |

## Approach

Early draft PR: yes

**Pipeline.** Step 4 runs for the dependency alone (*Signatures*). Step 5: the browser tests pass on the unchanged
assets, which already behave; their failing run is on the mutants, so the Tester writes the harness, the tests of
AC2–AC4 and AC6 and the removals of AC5, and reports the mutant runs. Step 6: the Dev runs `go mod tidy`, the
reproduction of *Image build check* (`.squad/stack.md`) and the AC7 checks (`go list -deps`, `go tool govulncheck -test ./...`), then the documentation; the Tester's
coverage pass writes `docs/UNIT_TESTS.md` and reports the `.squad/stack.md` text.

**Browser** (`testhelpers_test.go`). `findBrowser` takes `PIMONITOR_CHROME` when set (it must name an executable),
otherwise the first of `chromium`, `chromium-browser`, `google-chrome`, `google-chrome-stable`, `headless_shell`,
`chrome` on `PATH`. `requireBrowser` skips with the AC4 message, or fails with `browser tests: no Chrome or Chromium
found and CI is set: <error>` when `CI` is non-empty — the decision is the pure `missingBrowser`. One browser per
top-level test (chromedp's default options, `ExecPath`, `no-proxy-server`, `host-resolver-rules` = `MAP * ~NOTFOUND, EXCLUDE 127.0.0.1` — measured by Security: without the `EXCLUDE` the
loopback test server is not reachable), a tab per page, both cancelled in `t.Cleanup`; each page or subtest gets its
own context timeout of 60 s, derived from the tab's context after its first run (never on the browser's first run,
chromedp's rule), which guards against a hang and is asserted on by nothing. With `CI` set, `withoutSandbox(getenv)` is true and `newBrowser` appends chromedp's `NoSandbox` option,
because the GitHub runner cannot start Chrome's sandbox (fact 16); elsewhere the sandbox stays (chromedp drops it only
as root). The browser loads nothing but the loopback test server.

**Server.** `httptest.NewServer` over `httpapi.New(provider, cfg, h, discard logger).Handler()`, `h` from `Handler()`:
the real routes, JSON encoding, headers and CSP. `cfg.Client` holds `poll_interval_seconds: 5`, the thresholds of
`config.Default()`, `network_enabled: true`; `OpenHABEnabled: true`. The fixture is `fakeProvider`, an
`httpapi.MetricsProvider` with a mutex: a baseline snapshot (4 cores, a temperature zone, load, memory, fixed
timestamps), a history with at least two points for the CPU and temperature sparklines, the detail chart and the
openHAB memory chart, and an openHAB status whose card draws that chart; setters for per-core values and the
history (the latter increments `HistoryGeneration`).

**Page instrumentation**, one init script kept as a Go raw string constant (fact 12), added with
`Page.addScriptToEvaluateOnNewDocument` before the navigation:
- timers: `setInterval`/`setTimeout` record the callback and the delay and never fire; `fire(delay)` calls the
  callbacks recorded with that delay and returns `Promise.all` of their results (the poll functions are async, so
  awaiting it awaits the render); `ready` resolves when the first interval is recorded (`startPolling` runs last in
  `reloadAll`, `app.js:1800-1811`), which ends the initial load;
- storage: optional entries written before the page's scripts, or a blocked storage (reading `localStorage` throws a
  `SecurityError`), or a storage whose `setItem` throws;
- canvases: wrappers around the 2D context's `clearRect`, `stroke`, `fill` and `arc` count the draws per canvas and
  keep the arc angles of the latest draw.

The harness evaluates with `awaitPromise`, never sleeps, finishes running transitions (`document.getAnimations()`,
fact 15) before a measurement, records every `Runtime.exceptionThrown` and fails the test on one. Viewport widths are
set with `Emulation.setDeviceMetricsOverride`, the OS colour scheme with `Emulation.setEmulatedMedia`. The registry
and token values are read from the page, never typed into the test.

**Browser cases.** Thresholds warn 80, crit 95. "Redrawn" = the canvas's draw count grew.
- `TestBrowser_ThemeInit_AC2` (#218 AC1–AC3, AC8 on load): stored `pimonitor-style` absent, the first registered id,
  each other registered id, `Berry`, ` berry`, `bogus` → `data-style` only for the other registered ids, and storage
  still holds exactly the value stored; stored `pimonitor-theme` `light`/`dark` → that `data-theme`, absent → none;
  blocked storage → no exception, neither attribute.
- `TestBrowser_ThemeChoice_AC2` (#218 AC5, AC7, AC13; #219/#220/#304 AC10): in the layout dialog, choosing each theme
  sets `data-style` (none for the first), stores its id, checks its radio, leaves the dialog open, `data-theme` and the
  stored mode unchanged, and redraws the three gauges, both sparklines and the openHAB chart; the mode button flips
  `data-theme`, stores it, updates `aria-pressed` and the label, leaves the theme alone and redraws them; with no stored
  mode, a change of the OS scheme redraws them and leaves `data-theme` unset, with a stored mode it changes nothing;
  with the detail dialog open, the OS-scheme change and a `change` event on a theme's radio redraw the detail chart;
  after a theme whose computed `--gauge-shape` is `ring`, the gauges' latest draw has an arc of 2π, after one with
  `half` none; reset of the layout keeps `data-style` and the stored id; a window marker set by `Runtime.evaluate`
  after the load is still present after every theme choice, mode toggle and OS-scheme change (no reload).
- `TestBrowser_StorageThrows_AC2` (#218 AC8): with blocked storage and with a throwing `setItem`, choosing a theme
  still sets `data-style`, the mode button still flips `data-theme`, and no exception is recorded.
- `TestBrowser_PerCoreMeters_AC2` (#221 AC1–AC5), per-core values `0, 37.4, 79.6, 80, 94.9, 95, 120, -5`: one
  `.core-meter` per value in order, labels `C0`…`C7`, numbers `0 37 80 80 95 95 120 -5`, `--meter-fill` the value
  clamped to 0–100 with one decimal; in every theme and mode the fill's rendered extent along its axis (width, Berry
  height) is that share of the bar within 1 px; levels `ok ok ok warn warn crit crit ok`; the value's computed colour
  equals that of a probe element in the same meter coloured `var(--text)`, `var(--warn-ink)`, `var(--crit-ink)` by
  level, and the computed fill paint of an ok/warn/crit meter contains the computed colour of
  `var(--ok-fill)`/`var(--warn)`/`var(--crit)` — where two of these tokens resolve to the same colour in a theme and
  mode, only the levels whose colours differ are asserted;
  absent values and a single value (also after a poll with four) leave the list without children and not rendered;
  a poll with the same count keeps the same element objects with new numbers, a poll with another count replaces
  every element.
- `TestBrowser_PerCoreLayout_AC2` (#221 AC7): 2, 4, 8, 16 cores × widths 1280, 900, 390 (first asserting
  `column-count` 3, 2, 1) × every registered theme in light and dark: no `.card` has `scrollWidth > clientWidth`, and
  no `.core-label`/`.core-value` is wider than its box or outside its card's rectangle; `.core-unit` is excluded.
- `TestBrowser_OnlyLoopbackRequests_AC3`: every URL of `Network.requestWillBeSent` during load, polls and a theme
  switch has the test server's origin (or is `data:`/`about:`).
- `TestMissingBrowser_SkipOrFail_AC4`: `CI` empty → skip with the AC4 message; `CI=true` → fail.
- `TestParseCSSRules_TopLevelCommas_AC6`: `:is(a, b) c, d` → 2; `a, b` → 2; `:where(x, y), :not(.a, .b) p,
  :has(> i, > b)` → 3; `:is(:not(a, b), c) d, e` → 2; whitespace inside the parentheses kept as written, collapsed as today.

**Mutations** (each in a scratch worktree, `.squad/team.md`): theme-init applies the first id as `data-style`;
theme-init removes an unknown stored id; theme-init matches case-insensitively; theme-init without the `try` around
the style read; `selectStyle` closes the layout dialog; `applyStyle` without `repaintCanvases`; `toggleTheme` also
writes `STYLE_KEY`; the `matchMedia` listener removed; `selectStyle`'s `setItem` outside its `try`; `resetLayout`
removes `pimonitor-style`; `renderPerCore` rebuilds on every poll; it rebuilds only an empty list; the number shown
with `toFixed(1)`; `levelName` with `>`; the level from the rounded value; the list shown for one value; the fill not
clamped; `renderHistory` without `renderDetailChart`; `redrawSparklines` without `drawOpenHABChart`;
`repaintCanvases` without `renderMetrics`; `drawGauge` reading `--gauge-shape` once at load; `style.css` colouring
the warn value `var(--text)`; `.core-meters` with `grid-template-columns: repeat(16, 64px)`.

**Removals** (AC5). `theme_test.go`: `TestThemeInit_DefaultLeavesNoAttribute_AC1`,
`TestThemeInit_UnknownValueIsKept_AC3`, `TestAppJS_SelectStyleAppliesAndStores_AC5`,
`TestAppJS_ModeAndThemeIndependent_AC7`, `TestAppJS_StyleStorageFailureIsCaught_AC8`,
`TestAppJS_ResetLayoutKeepsTheme_AC13`, `TestAppJS_ThemeSwitchRedraws_AC10` removed;
`TestThemeInit_AppliesStoredThemeBeforePaint_AC2` keeps only the load-order and registry-parser subtests.
`gauge_test.go`: `TestGaugeJS_ShapePerDraw_AC10` removed. `percore_test.go`: `TestStyleCSS_PerCoreFill_AC1`,
`TestAppJS_PerCoreReuse_AC3`, `TestAppJS_LevelName_AC4`, `TestStyleCSS_PerCoreValueColour_AC5` removed;
`TestAppJS_PerCoreMeters_AC1` and `TestAppJS_PerCoreEmpty_AC2` keep only their `index.html` subtests;
`TestStyleCSS_PerCoreLevels_AC4` keeps only "no meter rule reads --ok or --accent"; the file's header comment no longer
says the stack has no JavaScript runner. `icons_test.go`: the subtest "AC10 applyTheme still redraws charts and gauges"
of `TestModeToggle_IconByCSS_AC10` and the helper `checkApplyThemeRedraws` (its last caller) removed. Helpers left
unused go with them. Every other test stays.

**CSS reader** (AC6): `parseCSSRules` splits the selector text on commas at parenthesis depth 0, in one helper
`splitTopLevel` in `palette_test.go`.

## Options considered

The issue's options, weighed in [0050](../../docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md):
an embedded engine (goja) with a hand-written DOM lost because that DOM would be a large unverifiable double of a
browser and has no cascade or layout, so #221 AC7 stays manual; Playwright under Node lost to a second toolchain
outside `go test ./...`; goja plus chromedp lost because chromedp already runs everything goja would. Within the
chosen option: a hand-written `/api/v1` mux lost to the real `httpapi` server, which brings the real JSON shapes and
the CSP; a variable set in `ci.yml` to require the browser lost to `CI`, which GitHub sets in every job without a
workflow edit; Chrome's virtual time (`Emulation.setVirtualTimePolicy`) lost to recorded timers, since a test must
fire one poll, not advance every clock.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| module | `go.mod`, `go.sum` | chromedp v0.24.3 (direct, test-only), cdproto, go-json-experiment |
| `internal/web` | `testhelpers_test.go` (new) | browser harness, `fakeProvider`, tests of AC3/AC4 |
| `internal/web` | `theme_test.go`, `percore_test.go`, `gauge_test.go`, `palette_test.go`, `icons_test.go` | browser tests, removals, CSS reader |

## Signatures (for the Dev's skeleton)

No production API. Step 4 is due nonetheless, for the module requirement alone: the Dev runs
`go get github.com/chromedp/chromedp@v0.24.3` (fact 6) and confirms *Build*; no `go mod tidy` before the tests import it.

The test helpers in `testhelpers_test.go`, for the Tester (no skeleton): `findBrowser(getenv, lookPath)` returning
the path or an error; `missingBrowser(ci string, err error)` returning whether to fail and the message;
`requireBrowser(t)`; `newBrowser(t)` returning the browser's context; `fakeProvider` with `newFakeProvider()`,
`setPerCore` and `setHistory`; `openDashboard(t, browser, provider, setup)` returning a page with the methods to fire
the polls, read draw counts and finish transitions, and a generic `evalJS` function for typed evaluation (Go has no
generic methods). `setup` is one struct (stored entries, storage mode, width), so no helper takes more than four
parameters.

## Test files

`internal/web/testhelpers_test.go` (new), `internal/web/theme_test.go`, `internal/web/percore_test.go`,
`internal/web/gauge_test.go`, `internal/web/palette_test.go`, `internal/web/icons_test.go` (removal only).

Existing test code that calls a changed signature: none (`parseCSSRules` keeps its signature).

Files of the change no unit test can cover: none (no production code changes).

## Areas

none — no behavior changes.

## Documentation updates

- `docs/UNIT_TESTS.md` (Tester; Test doubles +50 words): *Test types* gets the browser tier (what it runs, when to
  use it instead of a text check, the API fixture through `fakeProvider` behind the real server, recorded timers, the
  skip/fail rule) and item 3 drops "A JS test framework is deliberately not part of this repository … only way";
  *Test stack* gets a row for browser tests (chromedp, Chrome/Chromium); the sentence against third-party test
  libraries names chromedp as the one browser driver ([0050](decisions/0050-dashboard-scripts-tested-in-headless-chromium.md));
  *Test doubles* gets one line for `fakeProvider` and `openDashboard` with its init script; the checklist line "No
  third-party test/assertion/mocking library introduced" names the chromedp exception.
- `.squad/stack.md` (Tester reports the text, the orchestrator writes it): *Toolchain* — Chrome or Chromium for the
  browser tests, `PIMONITOR_CHROME`; *Layout* — "no JS test framework" becomes the browser tests; *Commands* — row
  *Test (browser)*: `go test ./internal/web -race -run '^TestBrowser'`; *Known pitfalls* — the tests skip without a
  browser unless `CI` is set.
- `docs/CONTRIBUTING.md` (Dev): *Machine setup* — Chrome or Chromium is optional, needed only for the browser tests;
  *Running tests* — the browser command; *Stability policy* — chromedp is a test-only dependency beside the one
  runtime dependency.
- `docs/ARCHITECTURE.md` (Dev): the CI paragraph — the test jobs include the browser tests against the runner's
  Chrome and fail without it, linking 0050.
- `docs/decisions/0049`, `0050`, index (Lead, done in this step).
- Sweep: "only these" statements checked — `UNIT_TESTS.md` (test types, test stack, no third-party library),
  `stack.md` (*Layout*, *Writing code*: yaml the only runtime dependency, still true), `CONTRIBUTING.md` (only runtime
  dependency, still true), `.squad/project.md` (*Guarantees*: still true, no edit), `AGENTS.md` (no statement becomes
  untrue), 0031 (released, untouched). No changelog file exists; the PR template asks for *Dependencies* compliance.

## Architecture check

No guarantee of `.squad/project.md` is touched: no production code changes, and `gopkg.in/yaml.v3` stays the only
runtime dependency, checked by AC7's `go list -deps ./cmd/pimonitor`.

## Security considerations

- [x] No limits: no parsed input is added.
- [x] None: no message reaches a user.
- The browser starts with its sandbox, except as root (chromedp's rule) and with `CI` set, where it starts with
  `--no-sandbox` because the GitHub runner forbids the user namespaces the sandbox needs (fact 16);
  it loads only the loopback `httptest` server, resolves no host name other than `127.0.0.1`
  (`host-resolver-rules` = `MAP * ~NOTFOUND, EXCLUDE 127.0.0.1`) and uses no proxy. Requests of the browser process
  itself, which the tab's network events do not show, are kept off the network by chromedp's default
  `--disable-background-networking` and the resolver rule; the AC3 test covers the page's requests.
- The modules are pinned in `go.sum`, updated by Dependabot's `gomod` entry, and absent from the binary (AC7).

## Decision records

- `docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md` (Proposed)
- `docs/decisions/0049-console-rules-shared-by-id-prefix.md` (unreleased, edited in place: option 3 no longer
  cites the comma split as a present cost)

## Out of scope / follow-ups

- Proposed issue: "[Tests] Run the hidden-tab polling checks of #203 in the browser tier" — body: 0031 and
  `polling_test.go` guard the hidden-load sequence by source scans and a manual run; the browser tier of #313 can
  run them (load hidden, show, count requests).
- Proposed issue: "[Tests] Move the remaining behavioral text tests of internal/web onto the browser tier" — body:
  after #313 these text tests still check script behavior by matching source text: `theme_test.go`
  `TestAppJS_StylePickerFromRegistry_AC4` and the `buildStylePicker` subtest of `TestStylePicker_HiddenWithOneTheme_AC6`;
  `percore_test.go` `TestAppJS_PerCoreNoAlerts_AC9` and the script subtests of `TestAppJS_PerCoreNoInnerHTML_AC10`;
  `gauge_test.go` `TestAppJS_LoadGaugeUsesCPUThresholds`; the source scans of `polling_test.go`. Each is replaced by a
  browser test of its behavior or reduced to the static property it guards, with a mutant that the new test catches.
- Screenshot comparison, other criteria not in the issue's section 2, any production change.

## Challenge

- M1 (major, AC5 and 0050 claim only static text tests remain): accepted. AC5 is narrowed to the text tests of the
  section-2 criteria; 0050's consequence says the same; the remaining behavioral text tests are listed in a proposed
  follow-up issue (*Out of scope / follow-ups*).
- m1 (resolver rule): accepted, `MAP * ~NOTFOUND, EXCLUDE 127.0.0.1` in *Approach* and *Security considerations*.
- m2 (`icons_test.go` subtest and `checkApplyThemeRedraws`): accepted, added to *Removals*.
- m3 (no-reload check): accepted, a window marker asserted after every switch in `TestBrowser_ThemeChoice_AC2`.
- m4 (ok fill colour): accepted, with only differing levels asserted where tokens resolve equal.
- m5 (`UNIT_TESTS.md` checklist line): accepted, in *Documentation updates*.
- m6 (`go tool govulncheck -test ./...`): accepted, the Dev runs and reports it in step 6 (AC7 row).
- m7 (hang guard): accepted, 60 s per page or subtest.

## Security review

- BLOCKING (resolver rule cuts off the loopback server): resolved — `host-resolver-rules` = `MAP * ~NOTFOUND, EXCLUDE
  127.0.0.1` with Security's measurement in *Approach*, Browser, and in *Security considerations*.
- Non-blocking, fix now (govulncheck with tests): resolved — AC7 row and step 6 name `go tool govulncheck -test ./...`.
- Non-blocking, fix now (browser-process requests): resolved — the sentence is appended to the browser bullet of
  *Security considerations*.
