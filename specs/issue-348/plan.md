# Plan: Guard the Updates card package list against a non-array

Source: Issue #348
Tier: standard — the dashboard's handling of a malformed `updates.packages` changes (a wrong or broken button becomes no button, a throwing poll renders on), a behavior change that creates, changes or removes no security control.
Security areas touched: none

## Problem / root cause

`renderUpdates` (`internal/web/assets/app.js:480`) stores the package list of a successful apt check with
`latestPackages = ok ? (updates.packages || []) : [];` (`app.js:490`). `||` only replaces a falsy value, so any
truthy non-array (`"abc"`, `{}`, `5`, `true`) becomes the list. The button is then shown whenever
`latestPackages.length === 0` is false (`app.js:492`) — also for `undefined` — and labelled from `.length`
(`app.js:493-494`): `Show all 3 updates` for `"abc"`, `Show 1 update` for `"x"`, `Show all undefined updates` for an
object, a number or `true`. `renderUpdatesTable` (`app.js:696-713`) calls `latestPackages.forEach`, which none of
those values has: clicking the button throws in `openUpdatesModal` (`app.js:1042-1043`) before the dialog opens, and
while the list is open, `renderUpdates` itself calls `renderUpdatesTable` (`app.js:497-499`), so the throw aborts
`renderMetrics` (`renderPihole`, `app.js:461`, is skipped) and `pollMetrics` (`app.js:1742-1760`) shows
`Connection error` instead of `Last updated …`. The issue names only the button and the click; the open-list case is
the same defect reached from the poll, and is covered here (AC2).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The list is set by `latestPackages = ok ? (updates.packages \|\| []) : [];`, the only reader of `updates.packages` | `app.js:490`; `grep -n "updates.packages" app.js` has one hit | confirmed |
| 2 | Button visibility and label come from `latestPackages.length` | `app.js:491-494` | confirmed |
| 3 | A string shows `Show all <its length> updates` (one character: `Show 1 update`), an object `Show all undefined updates` | `app.js:492-494`: `undefined === 0` is false, `'Show all ' + undefined` | confirmed |
| 4 | Clicking then throws in `renderUpdatesTable` (`forEach` is not a function), for a string and an object alike | `app.js:699`, `app.js:1042-1043` | confirmed |
| 5 | With the list open, a non-array poll throws inside `renderUpdates`, skips `renderPihole` and sets `Connection error` | `app.js:459-461`, `app.js:495-499`, `app.js:1745-1756` | confirmed |
| 6 | The server sends `packages` only as an array or omits it when empty, so only a foreign or broken response carries a non-array; an absent list is the normal zero-update case | `internal/collector/types.go:181` (`[]PackageUpdate`, `omitempty`) | confirmed |
| 7 | The fake provider's snapshot has `check_status` `ok` and no packages, so a browser test reaches the list by patching `packages` alone | `internal/web/testhelpers_test.go:212` | confirmed |
| 8 | One source scan pins the literal `latestPackages = ok ? (updates.packages \|\| []) : [];` and fails once the line changes | `internal/web/updates_test.go:72` | confirmed |
| 9 | Treating a non-array as absent keeps an open list open with an empty table, as an absent list does today | `app.js:495-499` (only `!ok` closes the dialog) | confirmed |

Related defect found on the way (not fixed here, follow-up below): an array element that is `null` throws in
`renderUpdatesTable` at `p.name` (`app.js:703`), with the same click and open-list effects.

## Acceptance criteria

- AC1: While `updates.check_status` is `ok`, an `updates.packages` that is not an array — a string (`"abc"`), a
  one-character string (`"x"`), an object (`{}`), a number (`5`), `true` — hides `#updates-show`, as an absent key
  does, and the rest of the poll still renders; an array of one package still shows the button as `Show 1 update`,
  an array of two as `Show all 2 updates`.
- AC2: While the package list is open, a poll whose `updates.packages` is a string or an object leaves
  `#updates-table-body` without rows and the dialog open (as an absent list does), and the rest of the poll still
  renders (`#header-subtitle` starts with `Last updated `).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_UpdatesPackagesNonArray`, table subtests `AC1 string`, `AC1 one-character string`, `AC1 object`, `AC1 number`, `AC1 true`, `AC1 absent`, `AC1 one package`, `AC1 two packages` | `internal/web/updates_test.go` |
| AC2 | `TestBrowser_UpdatesPackagesNonArray`, subtests `AC2 open list string`, `AC2 open list object` | `internal/web/updates_test.go` |

AC1: each subtest patches the poll with `pollPatchedMetrics` (`j.updates.packages = …` or `delete
j.updates.packages`) plus a unique `j.system.kernel_version` probe, as `TestBrowser_UpdatesCountNonNumber` does,
then checks `#updates-show` for the class `hidden` (and, where shown, its `textContent`), `#sys-kernel` containing
the probe and `#header-subtitle` starting with `Last updated `. AC2: each subtest first polls two packages
(`[{name:"a",new_version:"2"},{name:"b",new_version:"3"}]`), clicks `#updates-show` and checks the dialog
`#updates-modal` is open with two rows, then polls the non-array with a probe and checks zero rows in
`#updates-table-body`, `#updates-modal` still open, the probe and the subtitle; it closes the dialog at the end.
The non-array rows of AC1 (button visible) and both AC2 rows (`Connection error`) fail on the current code.

## Approach

`app.js:490` becomes `latestPackages = ok && Array.isArray(updates.packages) ? updates.packages : [];` — the one
production change; lines 491-503 stay as they are, so a non-array behaves exactly like an absent list. No new
output, no layout.

Early draft PR: no

## Options considered

One option: `latestPackages` has this single writer, so guarding it there fixes the button, the click and the open
list at once; a second guard in `renderUpdatesTable` would repeat it for a value that can no longer reach it.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js`, `renderUpdates` | line 490 as in *Approach* |
| `internal/web` | `updates_test.go` | new browser test; source scan at line 72 adapted |

## Signatures (for the Dev's skeleton)

None: the change rewrites one line inside the private `renderUpdates`; no API member is added or changed.

## Test files

`internal/web/updates_test.go`.

Existing test code: the source scan in `TestAppJS_UpdatesCardFollowsCheckStatus`, subtest `AC4 open list closes
outside ok` (`internal/web/updates_test.go:72`), pins the old line; the Tester adapts its literal to the new line in
step 5.

Files no unit test can cover: none.

## Areas

`docs/areas/dashboard.md` (+9 words): 4244 words now (`plan-check.py`'s count, `AREA_MAX_WORDS` 5000), so no
split. The Updates card sentence ("a button that opens a list of the upgradable
packages …") adds that there is no button when `packages` is not an array.

## Documentation updates

- `docs/areas/dashboard.md` (Dev): the Updates card bullet, as *Areas* says.
- No `README.md`, `docs/API.md` or `docs/ARCHITECTURE.md` change: the sweep for `packages` in the area documents
  and `ARCHITECTURE.md` finds only `dashboard.md:111` (escaping of server text, unchanged) and the bullet above. The
  PR's Reviewer Notes say no route, config key, collector or packaging file changes and no smoke test on a Pi is
  needed.

## Architecture check

No guarantee of `docs/ARCHITECTURE.md` or `.squad/project.md` is touched: the dashboard still renders server text
only through `textContent`, and the API is unchanged.

## Security considerations

- [x] No limits.
- [x] None: no exception reaches a user-visible message; the fix removes a `TypeError` that surfaced as
  `Connection error`.

## Decision records

- none: no decision beyond the obvious fix.

## Out of scope / follow-ups

- Follow-up issue: "[Dashboard] Guard the Updates package table against non-object entries" — body: `renderUpdatesTable`
  (`internal/web/assets/app.js`) reads `p.name` of every element of `latestPackages`, so a `null` element in
  `updates.packages` from the metrics poll throws: clicking `Show all … updates` does not open the list, and with
  the list open the poll aborts and shows `Connection error`. Skip or blank an element that is not an object. Same
  failure class as #330, #340, #346 and #348. Found while planning #348.
