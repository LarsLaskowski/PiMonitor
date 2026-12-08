# Plan: Guard the Updates card count against non-numbers

Source: Issue #346
Tier: standard — the dashboard's rendering of a malformed `updates.count` changes (`null`, `x`, `undefined` become `–`), a behavior change that creates, changes or removes no security control.
Security areas touched: none

## Problem / root cause

`renderUpdates` (`internal/web/assets/app.js:480`) writes the count of a successful apt check with
`setText('updates-count', String(updates.count))` (`app.js:483`). `String()` turns any value into text, so a
metrics poll whose `updates.count` is `null`, a string or absent while `check_status` is `ok` shows `null`, the
string itself or `undefined` in the card. The dashboard's display rule (`docs/areas/dashboard.md`, the
non-finite-number sentences added by #330 and #340) shows `–` for a value that is not a finite number; the Updates
count was not part of either fix.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The count is rendered with `String(updates.count)` only in the `ok` branch | `app.js:481-486` | confirmed |
| 2 | `numberOrDash(value, digits)` returns `value.toFixed(digits)` for a finite number, else `–` (U+2013) | `app.js:256-258` | confirmed |
| 3 | #340 rendered the openHAB Item and add-on counts with `numberOrDash(…, 0)` | commit 24ede9a, `app.js` openHAB rows | confirmed |
| 4 | This server always sends `count` as a JSON integer, so only a foreign or broken response carries a non-number | `internal/collector/types.go:180` (`Count int`, `json:"count"`, no `omitempty`) | confirmed |
| 5 | For every integer the server can send, `n.toFixed(0) === String(n)`, so a finite count renders as today | ECMAScript `Number.prototype.toFixed` (exact for integers below 1e21, `String(n)` at or above) | confirmed |
| 6 | The fake provider's snapshot has `check_status` `ok`, so a browser test reaches the count branch by patching `count` alone | `internal/web/testhelpers_test.go:213` | confirmed |
| 7 | Two source scans pin the literal `setText('updates-count', String(updates.count));` and fail once the line changes | `internal/web/updates_test.go:42`, `internal/web/pihole_test.go:62` | confirmed |
| 8 | The markup's initial count text is already `–` | `internal/web/assets/index.html:49` (`&ndash;`) | confirmed |

Related defect found on the way (not fixed here, follow-up below): `latestPackages = ok ? (updates.packages || []) : []`
(`app.js:490`) accepts any truthy non-array. A string `packages` shows the button as `Show all <string length>
updates` and clicking it throws in `renderUpdatesTable` (`app.js:699`, a string has no `forEach`); an object shows
`Show all undefined updates`.

## Acceptance criteria

- AC1: While `updates.check_status` is `ok`, an `updates.count` that is not a finite number — `null`, a non-numeric
  string (`"x"`), a numeric string (`"3"`), an absent key — makes `#updates-count` read `–`, and the rest of the
  poll still renders; a finite count (`0`, `7`) still reads as its number (`0`, `7`).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_UpdatesCountNonNumber`, table subtests `AC1 null`, `AC1 string`, `AC1 numeric string`, `AC1 absent`, `AC1 zero`, `AC1 finite` | `internal/web/updates_test.go` |

Each subtest patches the poll with `pollPatchedMetrics` (`j.updates.count = …` or `delete j.updates.count`), plus a
unique `j.system.kernel_version` probe as `TestBrowser_UptimeNonNumber` does, and checks `pageText(…,
"updates-count")` against `metricDash` or the number, `#sys-kernel` containing the probe and `#header-subtitle`
starting with `Last updated `. The non-number rows fail on the current code (`null`, `x`, `3`, `undefined`).

## Approach

In `renderUpdates`, replace `String(updates.count)` by `numberOrDash(updates.count, 0)`, the helper and digits the
openHAB counts use; the `not_checked`/`failed` texts, the checked line, stale marker, button and package list are
unchanged. No new output layout: the dash replaces the number in the existing element.

Early draft PR: no

## Options considered

- `numberOrDash(updates.count, 0)` — chosen: one existing helper for every dashboard count (fact 3), finite counts
  unchanged (fact 5).
- Inline `Number.isFinite(updates.count) ? String(updates.count) : '–'` — lost: a second copy of the helper's rule
  in one more place, the duplication the quality gate reports.
- Fold the `packages` guard (related defect) into this change — lost: the issue names only the count, and the
  package list has its own behavior (button text, table, open dialog) that needs its own criteria; follow-up issue.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js`, `renderUpdates` | count through `numberOrDash` (one line) |
| `internal/web` | `updates_test.go`, `pihole_test.go` | new browser test; two source pins adapted |
| docs | `docs/areas/dashboard.md` | Updates card bullet |

## Signatures (for the Dev's skeleton)

None: no new or changed API member; `renderUpdates` keeps its signature. No skeleton (step 4 skipped).

## Test files

`internal/web/updates_test.go` (new `TestBrowser_UpdatesCountNonNumber`).

Existing test code the change breaks, adapted by the Tester in step 5 together with the new test: the pinned literal
in `updates_test.go:42` (`TestAppJS_UpdatesCardFollowsCheckStatus`, `AC4 count only when ok`) and
`pihole_test.go:62` (`TestAppJS_PiholeRenderedSeparatelyFromAptCount`) becomes
`setText('updates-count', numberOrDash(updates.count, 0));` — both keep their intent (the count is set only when
`ok`, from the apt-only `updates.count`).

Files no unit test can cover: none. `app.js` is outside the Go coverage report; its changed line is exercised by
the browser test.

## Areas

`docs/areas/dashboard.md (+20 words)` (about 4,213 words now, under `AREA_MAX_WORDS`): in the Updates card bullet,
after "…while it is `ok`, the card shows the apt update count", add that a count that is not a finite number
(`null`, a string, even a numeric one, an absent key) shows `–`.

## Documentation updates

- `docs/areas/dashboard.md` — as *Areas* (Dev, after the code is green).
- Sweep: the non-finite enumerations at `dashboard.md:135` (openHAB) and `:183` (metric values) list other cards
  and stay as they are; `docs/API.md`, `README.md`, `docs/ARCHITECTURE.md` describe the server's integer count and
  need no change; no changelog file exists (release notes come from the PR label). `docs/UNIT_TESTS.md` needs no
  change.

## Architecture check

Client-side rendering only; no API, collector or guarantee of `.squad/project.md` is touched. The text still goes
through `setText` (`textContent`), so the dashboard XSS rule is untouched.

## Security considerations

- [x] No limits.
- [x] No exception reaches a user-visible message: the change removes no throw and adds none.

## Decision records

- none: no decision beyond the obvious fix — the display rule already stated in `docs/areas/dashboard.md`.

## Out of scope / follow-ups

- Proposed issue — title: `[Dashboard] Guard the Updates card package list against a non-array`; body:
  "`renderUpdates` (`internal/web/assets/app.js`) sets `latestPackages = ok ? (updates.packages || []) : []`, so a
  truthy non-array `updates.packages` from the metrics poll is used as the list: a string shows `Show all <its
  length> updates` and clicking the button throws in `renderUpdatesTable` (`forEach` is not a function); an object
  shows `Show all undefined updates`. Treat a non-array like an absent list (no button). Same failure class as #330,
  #340 and #346. Found while planning #346."
