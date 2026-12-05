# Plan: Run the hidden-tab polling checks of #203 in the browser tier

Source: Issue #321 | [spec.md](spec.md)
Tier: tests — the diff changes only `internal/web/*_test.go` and `docs/UNIT_TESTS.md`; `app.js` stays unchanged (N3).
Security areas touched: none

## Problem / root cause

See [spec.md](spec.md), *Problem*.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `app.js` sends every API request through one `fetch` call | `app.js:327` | confirmed |
| 2 | Load order config, metrics, history, alerts, openhab, then the timers | `app.js:1729-1731, 1801-1812` | confirmed |
| 3 | The refresh's `?since=` history request merges an empty delta: no second history request | `handlers.go:87-92`; `app.js:1315-1336` | confirmed |
| 4 | Fixture timers: intervals 5000, 60000, 5000, timeout 120000 | `dashboardServer`; `app.js:1622-1627` | confirmed |
| 5 | No CDP command of cdproto v0.160.12 sets page visibility | `grep -i visibilit` finds only `Page.screencastVisibilityChanged`; `background` targets unsupported headless (`target/target.go:129`) | confirmed |
| 6 | Own getters on `document` for `hidden` and `visibilityState` override the prototype's for the page | to verify: Tester, step 6 — AC1 asserts both after a hidden load | unverified |

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_HiddenLoad_AC1` | `internal/web/polling_test.go` |
| AC2 | `TestBrowser_HideAndShow_AC2` | `internal/web/polling_test.go` |
| AC3 | `TestBrowser_HideDuringLoad_AC3` (subtests E1, E2) | `internal/web/polling_test.go` |
| AC4 | manual: Reviewer, step 8 — confirms the Tester's matrix record: each variant of *Approach*, applied in a scratch copy, fails a named AC1–AC3 test | — |
| AC5 | check: Reviewer, step 8 — the three scans and their helpers are gone, the two other scans remain | `internal/web/polling_test.go` |

## Approach

The page's visibility is a test double in `dashboardInitScript`, installed for every page: own getters for
`document.hidden` and `document.visibilityState` over a state starting as `setup.hidden`; `__pm.hide()`/`show()` set
it and dispatch a bubbling `visibilitychange` on `document`, as the HTML standard does.

Further additions to `__pm`:
- `calls()`: the URL paths (query dropped) the page passed to `fetch`, in call order, recorded synchronously.
- `armed()`: the recorded timers not cleared, `{delay, once}`.
- `idle()`: resolves when no API call is open, checked at a task boundary (a `MessageChannel` message, no timer). A
  call is open from `fetch` until its `json()` settles (or the fetch rejects or is not `ok`); `app.js` continues in
  microtasks only, so this is the end of a load.
- `loaded`: a promise of the window's `load` event.

`openDashboard` waits for `__pm.ready` as today, or with `setup.Hidden` for `__pm.loaded` and then `idle()`.

The tests (all assertions compare paths and `{delay, once}` multisets with got/want):
- AC1: hidden open; `calls()` and `armed()` empty, `document.hidden` true; `__pm.show()`, `idle()`; calls equal the
  five paths in order, armed equals fact 4.
- AC2: visible open; five calls, armed fact 4; `hide()`, `idle()`: armed empty, calls unchanged; `show()`, `idle()`:
  the four refresh paths appended (order free), armed fact 4.
- AC3: hidden open; one evaluation `show(); hide();` (E1) or `show(); hide(); show();` (E2), returning `calls()` and
  `armed()` — precondition: calls `[config]`, no interval. E1: after `idle()` five calls, armed empty; `show()`,
  `idle()`: four refresh calls, armed fact 4. E2: after `idle()` exactly one config call, armed fact 4.

AC4 variants: main loads while hidden; first show refreshes instead of loading; first show does both; `reloadAll` arms
while hidden; flag set after `reloadAll`; `stopPolling` leaves `alertsTimer`; `scheduleOpenHAB` without the hidden
check. One-off runs (see *Options considered*).

Layout: no user-visible output.

Early draft PR: no

## Options considered

- Real visibility via CDP: no command sets it (fact 5); lost.
- Counting `Network.requestWillBeSent` events: their arrival relative to an evaluation result is not guaranteed, so
  "no request" could pass early. Lost.
- Permanent mutant tests: they replace source fragments, the text dependence the issue removes. Lost.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `testhelpers_test.go` | init script, `dashSetup`, `openDashboard`, helpers |
| `internal/web` | `polling_test.go` | three browser tests; three scans and helpers removed |

## Signatures (for the Dev's skeleton)

- `dashSetup` gains the field `Hidden bool` with JSON tag `hidden` — the page starts hidden.
- `type armedTimer struct{ Delay int; Once bool }` with JSON tags `delay` and `once`
- `func (p *dashPage) apiCalls(t *testing.T) []string`
- `func (p *dashPage) armedTimers(t *testing.T) []armedTimer`
- `func (p *dashPage) idle(t *testing.T)`
- Deleted: `TestAppJS_PollingPausesWhenHidden`, `TestAppJS_InitialLoadWaitsForVisibility`,
  `TestAppJS_ReloadStartsTimersOnlyWhenVisible`, `jsFuncBody`, `firstShowBlock`, `checkFirstShow`, `checkMainGuard`,
  `checkInitialLoadFlag`, `checkHandlerFirstShow`, `checkFirstShowNegatives`.

Tier `tests`: the Tester writes all of it in step 6 (no skeleton).

## Test files

`internal/web/polling_test.go`, `internal/web/testhelpers_test.go`.

Existing call sites: none (`openDashboard` keeps its signature).

Files no unit test can cover: none.

## Areas

none (no change in behavior).

## Documentation updates

- `docs/UNIT_TESTS.md` (Tester): item 3 drops the `visibilitychange` and `document.hidden` scans (#111, #203); item 4
  adds the visibility double and `fetch` log.
- `docs/UNIT_TESTS.md (Test doubles +12 words)`: the `openDashboard` line adds "a switchable page visibility, a log
  of `fetch` calls".

## Architecture check

No guarantee touched; test code only.

## Security considerations

- [x] No limits.
- [x] None.

## Decision records

none: test-only; 0050 already names this automation as a later change.

## Out of scope / follow-ups

As spec.md, *Out of scope*.
