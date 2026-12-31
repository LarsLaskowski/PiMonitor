# Stack: Go

The toolchain and the exact commands of this repository. Every squad member, skill and instruction file
refers to the entries below by their *italic name*. Seeded from the Squad-Spec-Repository-Template `go`
profile and owned by this repository: keep it true when the build changes.

## Toolchain

- Go `1.27.5` (module `github.com/larslaskowski/pimonitor`); the `go` directive tracks a supported Go release
  (`docs/CONTRIBUTING.md`, *Machine setup*).
- `gofmt` as the formatter, `go vet` and **golangci-lint** `v2.15.0` (configured in `.golangci.yml`) as the
  analyzers, `govulncheck` (a `tool` dependency in `go.mod`) for known vulnerabilities.
- The SessionStart hook `.claude/hooks/session-start.sh` runs `go mod download` in remote sessions.
- Chrome or Chromium for the browser tests of `internal/web` (`TestBrowser_`, decision 0050), driven by `github.com/chromedp/chromedp`, a test-only dependency; `PIMONITOR_CHROME` names the browser executable, else the first of `chromium`, `chromium-browser`, `google-chrome`, `google-chrome-stable`, `headless_shell`, `chrome` on `PATH` is used.

## Layout

- Production code: `cmd/pimonitor` (the binary), `internal/collector`, `internal/alert`, `internal/httpapi`,
  `internal/web` (with the embedded dashboard assets under `internal/web/assets/`: vanilla HTML/CSS/JS, no build
  step; the scripts and the stylesheet are run by the browser tests of `internal/web` (`TestBrowser_`, headless Chrome or Chromium through chromedp)) and `internal/config`.
- Packaging: `packaging/` (`install.sh`, `download-latest.sh`, the systemd units, `pimonitor.example.yaml`); releases
  are built by GoReleaser (`.goreleaser.yaml`, `.github/workflows/release.yml`).
- `Makefile`: `make build` (native, `bin/pimonitor`), `make build-arm64`, `make build-arm` (`GOARM=6`), `make run`
  (against `packaging/pimonitor.example.yaml`), `make test`, `make lint`.
- Tests: colocated `_test.go` files next to the code they cover, one per source file under test
  (`foo.go` → `foo_test.go`); the exception is the files under `packaging/`, which ship in the release archive:
  their tests live in the test-only package `internal/packaging/` (decision 0033).

## Commands

| Name | Command |
| ---- | ------- |
| *Restore* | `go mod download` |
| *Format* (in the squad: by the member that changed the files, `.squad/team.md`) | `gofmt -w .` |
| *Format check* | `test -z "$(gofmt -l .)"` |
| *Build* | `go build ./...` |
| *Test* | `go test ./... -race` |
| *Single test* | `go test ./<package> -run '^TestName$'` |
| *Test (browser)* | `go test ./internal/web -race -run '^TestBrowser'` |
| *Test (project)* | `go test ./<package>/... -race` (the package of the changed code; a `patch` that changes only test code, `.squad/routing.md` *Gates of a patch* — it writes no coverage report, so a `patch` that changes production code runs *Test with coverage* instead) |
| *Test with coverage* | `go test ./... -race -coverprofile=coverage.out` (overwrites `coverage.out`) |
| *Coverage gate* | `python3 .squad/tools/coverage-check.py` |
| *Analyzer gate* | `python3 .squad/tools/analyzer-check.py` |
| *Sonar gate* | `python3 .squad/tools/sonar-check.py pr <number>` (step 11, on the draft pull request once its CI has finished; see *Sonar gate* below) |
| *Image build check* | none (the repository builds no image); a change to `go.mod`, `go.sum` or an embedded file still runs the reproduction under *Image build check* below, which checks the same module pinning for the GoReleaser build |

## Analyzer gate

`analyzer-check.py` runs `go vet ./...` (must pass for the whole module) and
`golangci-lint run --new-from-merge-base=origin/main --whole-files ./...`, which reports every issue
anywhere in a file changed since the merge base with `origin/main`. Fixable style findings are the Code Officer's; findings that need a
code change go to the Dev or Tester. `.golangci.yml` seeds `gocognit` with `min-complexity: 15` as a stand-in
for SonarQube `go:S3776` (cognitive complexity above 15), test files included — SonarQube analyzes `_test.go`
files as tests (`sonar.test.inclusions`) and reports the rule on them — so those findings surface here instead of
after the PR is open. `gocognit` also counts the bare `if err != nil` check, which SonarQube ignores: where that alone puts an
existing function over the limit, add a named exclusion in `.golangci.yml` and note it in `.squad/project.md`.
Other SonarQube Cloud findings (and hotspots, duplication) have no local Go equivalent: the *Sonar gate* below reports their issues and hotspots and the quality gate, duplication
included, on the draft pull request.
Sonar rules not reported locally, with how to avoid them while writing code:
- `go:S8193` (unnecessary variable declaration): a variable declared in an `if` init statement that is used only in the
  condition. Write the expression directly in the condition, e.g. `if normCSS(v) != "inherit" {`.
- `go:S978` (identifier shadows a predeclared identifier): do not name a parameter or variable `min`, `max`, `len`,
  `cap`, `new`, `copy`, `string`, `error` and the like; use a qualified name such as `minCount`.
- `Web:S6822` (explicit ARIA role equal to the element's implicit one, e.g. `role="list"` on `ul`): leave the role out.
  The one deliberate exception, `role="list"` on the per-core list in `internal/web/assets/index.html` (WebKit drops
  the list semantics of a list styled `list-style: none`), is ignored for that file in `sonar-project.properties`
  (decision 0047).
- `Web:S6843` (non-interactive role on an interactive element) and `Web:S6819` (`role="img"` instead of
  `<img>`/`<svg>`): give an element a role only where no native element fits. The deliberate exception,
  `role="img"` on the two sparkline canvases in `internal/web/assets/index.html` (a run-time drawing that `<img>`
  cannot hold), is ignored for that file in `sonar-project.properties` (decision 0054).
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
of the `Web:*` rules an ESLint plugin for plain HTML pages is known to cover only `Web:S6822`.

Changed shell scripts (`*.sh`), GitHub workflows (`.github/workflows/*.yml`) and Dockerfiles are checked with
`shellcheck`, `actionlint` and `hadolint`; the SessionStart hook installs the three as pinned, checksum-verified
binaries (`.claude/hooks/install-linters.sh`), and the gate reports NOT RUN for one that is missing (a refused
download, for example). The gate itself checks two SonarQube Cloud shell rules shellcheck does not report:
`shelldre:S7679` (a positional parameter `$1`…`$9` used as a word of its own inside a function — assign it to a
local variable first) and `shelldre:S7688` (`[ … ]` instead of `[[ … ]]`). Other `shelldre:*` findings are first
reported by the *Sonar gate* below.

*Sonar gate* reads the CI code analysis of the draft pull request (squad step 11, *Draft until green* in
`.squad/orchestration.md`): `sonar-check.py pr <number>` checks that the analysis belongs to the pushed head and
fails on a failed quality gate, on every open issue and on every security hotspot to review. The work branch is
not scanned before the pull request: SonarQube Cloud does not let every organization read the data of non-main
branches through its API. A private project needs a SonarQube credential: a network secret of the cloud
environment for `sonarcloud.io` and `*.sonarcloud.io` (the agent proxy attaches the token to those requests, so no
session or member sees it), or else `SONAR_TOKEN` in the environment, which every process of the session can
read. A finding of a rule no local analyzer reports is noted in this section, in the same change, instead of a
squad lesson.

## Image build check

PiMonitor builds no container image (no Dockerfile); the release binaries are built by GoReleaser from the
module as committed, so the reproduction below still applies to a change of `go.mod`, `go.sum` or an embedded file
(`internal/web/assets/`, `//go:embed`).

Reproduce the release build's module pinning without network: `go mod download`, then
`GOFLAGS=-mod=readonly GOPROXY=off go build ./...` — a module the build needs that `go.sum` does not pin fails here
as it would in the GoReleaser build. Every change to `go.mod`, `go.sum` or an embedded file runs it before the
review, and an embedded file it needs must be committed (GoReleaser builds from the tagged commit); a build from the
full working tree with network does not replace it.

## Coverage exclusions

Two places compute coverage and must agree (`.squad/routing.md`, *Code a unit test cannot cover*): the
*Coverage gate* reads `COVERAGE_PATHSPECS` and `COVERAGE_EXCLUDES` in `.squad/tools/squad_settings.py`, and
SonarQube Cloud reads `sonar.coverage.exclusions` in `sonar-project.properties`. A file no unit test can cover
(a generated file, `main.go` startup glue) is added to both with a decision record — never to
`sonar.exclusions`, which would drop it from the analysis too.

## Writing code

- `gofmt` formatting; package names short and lower-case; exported identifiers documented with a comment
  that starts with the identifier's name.
- Errors are returned and wrapped with context (`fmt.Errorf("…: %w", err)`), never ignored; no `panic` in
  library code.
- `context.Context` is the first parameter of anything that does I/O or can block, and is honored.
- Opened files and readers are closed; goroutines and tickers a component starts stop on shutdown (context
  cancellation), as `cmd/pimonitor/main.go` wires them.
- Prefer the standard library; `gopkg.in/yaml.v3` is the only accepted runtime dependency (`AGENTS.md`, *Code
  style*).
- A collector takes its source path (`/proc`, `/sys`, a command's output) as a field or parameter so tests can point
  it at a fixture; a missing source yields an empty/zero value and a logged warning, never a crash.
- `exec.Command` with fixed argument lists only.
- Cross-compilation: CI builds `./cmd/pimonitor` for `linux/arm64`, `linux/arm` (`GOARM=6`), `darwin/arm64` and
  `windows/amd64` with `CGO_ENABLED=0`; platform-specific code is split into `_linux.go`/`_other.go` files
  (`kernel_*.go`, `statfs_*.go`) so every target builds.

## Logger arguments

CodeQL's *Clear-text logging of sensitive information* (`go/clear-text-logging`) judges a value by its
**name**: a variable, field or call whose name contains `secret` (not `issecret`), `trusted` (not `untrusted`,
`istrusted`), `puid`, `username`, `userid`, `password`, `passwd`, `passcode`, `passphrase` (unless followed by
`question`) or `authkey`, `authenticationkey`, `authorizationkey`, `apikey`, `secretkey` counts as sensitive,
unless the name also contains `test`, `redact`, `censor`, `obfuscate`, `hash`, `md5`, `mask`, `sha`, `crypt` or
`code` (`go/ql/lib/semmle/go/security/SensitiveActions.qll` in `github/codeql`, `HeuristicNames`). Such a name
passed to a log call fails the PR in CI, also when it holds only a label, and no local gate reports it. The
remedy is a neutral name for the value whose text a test pins, never a suppression.

## Writing tests

**Scripts only CI can run.** A script that needs systemd, root or a service the session lacks (an
end-to-end install check, for example) has a local smoke substitute, which the Tester runs before handing back:
`bash -n` and `shellcheck` on the script, and a mode of the script (or a test) that runs the documented lines
against a scratch directory with stub commands, without systemd. The plan lists the rows that can only run in
CI (`.squad/routing.md`, *Operator environments and documented procedures*).

**Collector bugs.** A bug in a collector is reproduced with a fixture that captures the reported input (the issue's
`/proc/meminfo`, `apt-cache dumpavail` output and the dpkg status file, …); the plan notes the reported environment (Pi model,
distribution, kernel, PiMonitor version), since collector bugs are often hardware- or OS-specific, and says what
only real Pi hardware can verify.

**Absence checks in asset tests.** Before a plan states that no existing test is affected by a change to
`internal/web/assets/`, grep `internal/web/*_test.go` for every construct the change introduces (a CSS property,
a class or attribute, a JS idiom: `grep -n '<construct>' internal/web/*_test.go`) and read each hit inside an
absence check (`if strings.Contains`, `requireAbsent`, a reported regexp match); a check the change trips is
listed in the plan's *Test files* with its owner. How such a check is scoped: `docs/UNIT_TESTS.md`, item 3.

See `docs/UNIT_TESTS.md`: the standard `testing` package, table-driven tests with `t.Run`, `t.Helper()` in
helpers, `t.TempDir()` for files, failure messages that state got and want.

Pitfalls of leak and error-text tests: never put a leak sentinel into a subtest name or any other name that
becomes a path (a `t.TempDir()` directory) when the error under test prints that path — strip the path from
the error text before the leak check. Where the plan fixes the error format, compare the exact text instead
of forbidding substrings, so a forbidden substring never overlaps required text (`yaml:` against the
required prefix `config: test.yaml:`). A claim of bounded memory gets a heap-bound test (`runtime.MemStats`
or `testing.AllocsPerRun`) with the smallest input that still detects the failure.

## Skeleton

New functions and methods with their full signature and doc comment, bodies
return a zero value or an error (`errors.New("not implemented")`) where the signature allows it, and
`panic("not implemented")` only where it does not (a `panic` aborts the whole test binary), so the module
builds and the tests compile and fail.
A constructor (`New…`) only stores its arguments and returns the value without an error or a panic, so a test
harness that builds the type does not fail before its assertion.
The `Skeleton` body above is the default. A zero-value stub is allowed only where it would break a test that
exists and passes today: the new tests must still fail on the stub, and the Dev reports it as a deviation.

## Dependencies

`go get <module>@<version>`, then `go mod tidy`; commit `go.mod` and `go.sum` together. A new dependency is
a `security`-tier change.

## Concurrency

Builds and test runs share the Go build cache safely, but run one squad member that builds or tests at a
time so results are attributable.

## Known pitfalls

- The browser tests (`TestBrowser_` in `internal/web`) skip with `browser tests skipped: no Chrome or Chromium found (set PIMONITOR_CHROME)` when no browser is found, so a green local run without a browser has not run them; with `CI` set (GitHub sets it in every job) they fail instead. Set `PIMONITOR_CHROME` for a browser that is not on `PATH` under one of the searched names. With `CI` set the browser also starts with `--no-sandbox` (the GitHub-hosted runner cannot provide Chrome's sandbox); locally the sandbox stays on unless the tests run as root.
- `make test` runs `go test ./...` without `-race`; the squad's *Test* and *Test with coverage* add it, and CI runs
  with it.
- `golangci-lint` must be on the PATH; the version in CI (`.github/workflows/ci.yml`) is the reference.
  It refuses to run ("the Go language version used to build golangci-lint is lower than the targeted Go
  version") when it was built with an older Go than `go.mod` targets — install a release built with a
  matching Go version (`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@<version>` with
  `GOTOOLCHAIN` set to the toolchain `go.mod` targets). The session-start hook does this for remote
  sessions, using the version pinned in `.github/workflows/ci.yml`.
