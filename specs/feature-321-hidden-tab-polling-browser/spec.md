# Spec: Run the hidden-tab polling checks of #203 in the browser tier

Source: Issue #321
Status: Draft

## Problem

The rules of issue #203 and [decision 0031](../../docs/decisions/0031-dashboard-loaded-hidden-defers-initial-load.md)
(a page loaded hidden sends no `/api/v1/...` request until it is first shown, and that first show runs the initial
load instead of the refresh) and the pause on hide of issue #111 are guarded today only by source scans in
`internal/web/polling_test.go` (`TestAppJS_PollingPausesWhenHidden`, `TestAppJS_InitialLoadWaitsForVisibility`,
`TestAppJS_ReloadStartsTimersOnlyWhenVisible`) and by a manual browser run once per change (0031, *Consequences*).
The scans check where `app.js` tests `document.hidden`, not what the page requests: an equivalent rewrite fails them,
and a wrong one that keeps the matched fragments passes. The browser tier of
[decision 0050](../../docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md) can now run the sequence
and count the requests, so the developer no longer has to check it by hand. The dashboard's behavior stays as
[Dashboard, *Data sources and polling*](../../docs/areas/dashboard.md#data-sources-and-polling) states it.

## Scenarios

"API requests" are the requests to `/api/v1/...` the page sends, as the browser test records them; "the timers"
are the metrics, history and alerts intervals and the openHAB timeout.

- S1: Given the dashboard is loaded while the page is hidden, when it has finished loading, then it has sent no API
  request and armed no timer.
- S2: Given S1, when the page is first shown, then it requests `/api/v1/config`, `/api/v1/metrics`,
  `/api/v1/metrics/history`, `/api/v1/alerts` and `/api/v1/openhab` once each, in this order, and nothing else, and
  then arms the timers.
- S3: Given a dashboard loaded visible (the initial load done), when the page is hidden, then all timers are cleared
  and no API request follows; when it is shown again, then metrics, history, alerts and openHAB are requested once
  each (no `/api/v1/config`) and the timers are armed again.
- S4: Given a dashboard loaded visible, then the initial load runs at once: the same five requests as in S2, in that
  order, then the timers.
- S5: A developer runs the browser tests against an `app.js` broken in one of the ways the source scans guarded
  against; a browser test of this feature fails.

## Errors and edge cases

- E1: The page is hidden again while the initial load of its first show is still running: the load finishes its
  requests but arms no timer; the next show refreshes (four requests, no `/api/v1/config`) and arms the timers.
- E2: The page is shown a second time while the initial load is still running (hide and show in quick succession):
  `/api/v1/config` is requested once in total; the second show refreshes instead of starting a second initial load.
- E3: No Chrome or Chromium on the machine: the new tests skip, or fail when `CI` is set, like every browser test
  (decision 0050).

## Non-functional requirements

- N1: The tests follow the browser tier's rules in [`UNIT_TESTS.md`](../../docs/UNIT_TESTS.md) (item 4): the real
  `httpapi` server over `fakeProvider` on a loopback `httptest` server, recorded timers fired by the test, no wall
  clock in an assertion, no new dependency.
- N2: The page is hidden from the start of the document, before any dashboard script runs, and the show and hide are
  `visibilitychange` events the page's own listener receives.
- N3: No production file changes: `app.js` and the dashboard's behavior stay as they are.

## Acceptance criteria

- AC1: A `TestBrowser_` test loads the dashboard hidden and finds no API request and no armed timer; after the first
  show it finds exactly the five requests of S2 in that order, then the timers armed (S1, S2, N1, N2, N3).
- AC2: A `TestBrowser_` test of a dashboard loaded visible finds the five requests of S4 and the timers; after a hide
  no timer is left and no request follows; after the next show it finds exactly the four refresh requests of S3 and
  the timers armed (S3, S4).
- AC3: A `TestBrowser_` test finds, for a hide during the first show's initial load, the load's requests completed
  and no timer armed until the next show (E1), and for a second show during that load a single `/api/v1/config`
  request in total (E2).
- AC4: Each of these broken variants of `app.js` makes at least one test of AC1–AC3 fail: `main` runs the initial
  load while hidden; the first show runs the refresh instead of, or as well as, the initial load; `reloadAll` arms the
  timers while hidden; the initial load marks itself started only after its requests; the hide handler leaves a
  timer armed (S5).
- AC5: `TestAppJS_PollingPausesWhenHidden`, `TestAppJS_InitialLoadWaitsForVisibility` and
  `TestAppJS_ReloadStartsTimersOnlyWhenVisible` and the helpers only they use (`firstShowBlock`, `checkFirstShow`,
  `checkMainGuard`, `checkInitialLoadFlag`, `checkHandlerFirstShow`, `checkFirstShowNegatives`, and `jsFuncBody` if
  nothing else calls it) are removed; `TestAppJS_PollFunctionsGuardInFlightRequests` and
  `TestAppJS_AsyncCallsAreNotFloating` stay, and `docs/UNIT_TESTS.md` names the browser tests, not a scan, as the
  guard of the #111 and #203 sequence.

## Out of scope

- Moving the in-flight guard of #111 (`TestAppJS_PollFunctionsGuardInFlightRequests`) onto the browser tier: it
  needs a slow response, which this feature does not add; it stays a scan.
- The reload after an accepted API key (it runs `reloadAll` too, but is not part of #203's sequence).
- Any change to `app.js` or to the polling rules.
- E3 needs no criterion: the browser tier's existing skip rule covers it.

## Open questions

- Is the broken-variant check of AC4 a permanent test or a one-off verification? Answered: the issue asks only that a
  broken script "makes it fail"; the plan chooses, and either way the result is recorded for each variant of AC4.
- Is there a static property left in the three scans to keep? Answered: no; each asserts where `app.js` checks
  `document.hidden` or calls a function, which is behavior the browser tests run (the issue's third acceptance item
  allows removal). The floating-call and in-flight scans are not part of #203's sequence and stay.
- Does decision 0031 change? Answered: no; it is released (v1.4.0) and its decision stands. Only its *Consequences*
  about the guard are outdated, which [0050](../../docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md)
  already names as "a later change"; the plan decides whether that needs a record.

## Area documents

- [Dashboard](../../docs/areas/dashboard.md): unchanged; its *Data sources and polling* rules are what the tests
  prove.
- [`docs/UNIT_TESTS.md`](../../docs/UNIT_TESTS.md) (not an area document): item 3 no longer lists the `document.hidden`
  scans of `polling_test.go`; the hidden-load and hide/show sequence is named among the behavior the browser tier
  (item 4) runs.

## Challenge notes

Devil's Advocate, mode spec. Spec challenged: /home/user/PiMonitor/specs/feature-321-hidden-tab-polling-browser/spec.md. Issue #321 was read through the REST API.

The spec holds up on need, scope and its claims. The polling code is at /home/user/PiMonitor/internal/web/assets/app.js:1736-1834:
- `main` only awaits `initialLoad` when the page is visible (1830).
- `initialLoad` sets its flag before `reloadAll` (1818).
- The first show runs `initialLoad` and returns (1782-1785).
- `reloadAll` arms the timers only when visible (1811).
- `stopPolling` clears all four timers (1767-1772).

The only API paths the page requests are config, metrics, history, alerts and openhab. The only other config request is the API-key check (app.js:1014), which the spec puts out of scope. `reloadAll` awaits each request in turn, so the S2/S4 order is fixed.

`jsFuncBody` is only called by the tests AC5 removes (polling_test.go:175,185,194,238), so removing it is right. 0031 is released (v1.4.0). 0050 is in no tag yet, so the plan can still edit it in place.

There are no major objections. Four minor ones, each written as an instruction for the spec's *Challenge notes*:

1. **minor — S1 and AC1–AC3 need a positive "load finished" point, not a wait.**
   - `openDashboard` returns only after `__pm.ready` resolves, and that happens at the first `setInterval` (/home/user/PiMonitor/internal/web/testhelpers_test.go:229, 243-246, 424). A page loaded hidden never arms one, so a test using `openDashboard` as it is would hang until `pageTimeout` (60 s, line 48).
   - Instruction: the hidden-load test syncs on something positive, such as the document's load event having fired. Never wait on the clock (N1).
   - "No request follows" a hide (AC2, E1) is shown this way: every recorded timer is cleared, and firing each delay finds none due. Use `__pm.fire` directly; `p.fire` fails the test on zero due timers (line 473-475).
   - The refresh's own requests are not awaited (app.js:1790-1794). Wait for something it does, such as the openHAB `setTimeout` re-armed by `scheduleOpenHAB`, before counting.
   - Why minor: the Dev can follow this without changing the spec, but a negative assertion with no sync point would pass on a broken build.

2. **minor — E1 and E2 must guarantee the initial load is still running.**
   - The spec rules out slow responses (*Out of scope*). Five loopback requests can finish between two separate CDP calls.
   - Instruction: dispatch the hide (E1), or the hide and second show (E2), in the same page evaluation as the first show, synchronously after it. Assert the precondition: the config request has started and no `setInterval` has been recorded yet.
   - Otherwise the AC4 variant "the initial load marks itself started only after its requests" passes. The second show then lands after `reloadAll` and runs the refresh, not a second `initialLoad`.
   - Why minor: E2 already says "while the initial load is still running"; this says how to make sure of it.

3. **minor — match requests by path, not by full URL.**
   - The recorder stores full URLs (`e.Request.URL`, testhelpers_test.go:339).
   - The refresh's history request carries a query: `/api/v1/metrics/history?since=…` (app.js:1256-1259, 1390, 1686).
   - Instruction: count S2–S4 requests by URL path under the test server's origin, ignoring the query string. An exact-URL match would see no history request in the S3 refresh.
   - Why minor: it is a detail of the assertion.

4. **minor — add one broken variant to AC4.**
   - `scheduleOpenHAB` drops its `document.hidden` check (app.js:1740). Then a poll that finishes after a hide re-arms the openHAB timeout, the case of E1.
   - Instruction: add this variant to AC4's list. E1's "no timer armed until the next show" must include the openHAB timeout, and the record of variants must show that a test fails on it.
   - The fake serves openHAB as enabled with state OK (testhelpers_test.go:176-177, 377), so the poll returns 200 and the timeout path is taken.
   - Why minor: the spec's "timers" already include the openHAB timeout; this only adds the variant that proves it.
