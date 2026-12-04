# 0050: The dashboard scripts are tested in headless Chromium driven by chromedp

- **Status:** Accepted
- **Date:** 2026-12-04
- **Area:** —
- **Source:** Issue #313
- **Supersedes:** —

## Context

The tests of `internal/web` checked `theme-init.js`, `app.js` and `style.css` by matching their source text, because
the repository had no way to run them ([0031](0031-dashboard-loaded-hidden-defers-initial-load.md) names the gap). A
semantically equal rewrite failed those tests, a wrong implementation that kept the matched fragments passed them,
and the per-core layout of issue #221 (no clipping at any core count, column count and theme) was checked only by
hand. `go test ./...` has to keep passing on a machine without a browser, the tests may use no real network and no
wall clock, and `gopkg.in/yaml.v3` stays the only runtime dependency.

## Options considered

1. **An embedded JavaScript engine (`github.com/dop251/goja`) with a hand-written DOM** — no browser needed. Cost:
   `app.js` is one script that touches dozens of elements, dialogs, canvases, `fetch` and `matchMedia`; the DOM
   stand-in would be a large test double of a real browser that nobody can check against one, and it has no CSS
   cascade or layout, so the clipping criterion stays manual.
2. **Headless Chrome or Chromium driven from Go tests (`github.com/chromedp/chromedp`)** — the real assets in a real
   browser, served by the real HTTP server over `httptest`: script logic, computed styles and layout. Cost: a
   test-only module (with `cdproto` and `go-json-experiment/json`), a browser on the machine, slower tests.
3. **Playwright under Node in a separate CI job** — the same reach as option 2. Cost: a second toolchain and
   package manager in a Go repository, and tests outside `go test ./...`.
4. **Options 1 and 2 together** — fast logic tests plus layout tests. Cost: two tiers and a DOM stand-in to
   maintain for logic that option 2 already runs.

## Decision

Option 2. The browser tests in `internal/web` run the embedded assets in headless Chrome or Chromium through
chromedp, imported only by `_test.go` files; without a browser they skip, except when the environment variable `CI`
is set, where they fail. How they are written is in [`UNIT_TESTS.md`](../UNIT_TESTS.md).

## Consequences

- The criteria of issue #313's first batch (#218, #221, the canvas redraw of #219/#220/#304) are proven by running
  the assets; what remains of their text checks guards static properties only (no non-empty `innerHTML`, no inline
  style or script, token sets and values, contrast, load order of the scripts). Text checks of script behavior for
  other criteria remain until a later change moves them onto the browser tier.
- The CSS reader of the remaining text checks splits a selector list only on top-level commas, so it no longer
  limits a selector such as `:is(…, …)`.
- CI needs Chrome on its runner; the GitHub-hosted Ubuntu image ships it. A runner without it fails the test job.
- The GitHub-hosted runner forbids the unprivileged user namespaces Chrome's sandbox needs, so with `CI` set the
  browser starts with `--no-sandbox`; elsewhere it keeps the sandbox unless the tests run as root (chromedp's rule).
  The browser loads only the loopback test server and resolves no other host, which keeps that exposure small.
- The checks that [0031](0031-dashboard-loaded-hidden-defers-initial-load.md) left to a manual browser run can now
  be automated; that is a later change.
