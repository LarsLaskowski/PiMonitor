# Plan: Guard the Updates package table against non-object entries

Source: Issue #354
Tier: standard — the dashboard's handling of a malformed `updates.packages` element changes (a throwing click and poll become a list without that element), a behavior change that creates, changes or removes no security control.
Security areas touched: none

## Problem / root cause

`renderUpdatesTable` (`internal/web/assets/app.js:696-713`) builds one row per element of `latestPackages` and reads
`p.name`, `p.old_version` and `p.new_version` (`app.js:703-709`) without checking that `p` is an object. Since #348,
`renderUpdates` stores `updates.packages` as it arrives whenever it is an array (`app.js:490`), elements unchecked. A
`null` element throws `TypeError` at `p.name`: clicking `#updates-show` throws in `openUpdatesModal`
(`app.js:1042-1043`) before `openModal` runs, so the list does not open; with the list open, `renderUpdates` calls
`renderUpdatesTable` (`app.js:495-499`), the throw aborts `renderMetrics` before `renderPihole` (`app.js:459-461`) and
`pollMetrics` shows `Connection error` (`app.js:1757`). A primitive element (`"x"`, `5`, `true`) does not throw but
is counted by the button (`app.js:492-494`) and listed as a row with an empty name and `–` twice.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `latestPackages` has one writer, `latestPackages = ok && Array.isArray(updates.packages) ? updates.packages : [];` | `app.js:490`; `grep -n latestPackages app.js`: lines 25, 490, 492-494, 699 | confirmed |
| 2 | `renderUpdatesTable` reads `p.name` of every element; a `null` element throws | `app.js:699-703` | confirmed |
| 3 | The click and the open-list poll reach the throw, the latter ending in `Connection error` with `renderPihole` skipped | `app.js:1042-1043`, `app.js:495-499`, `app.js:459-461`, `app.js:1757` | confirmed |
| 4 | A JSON element can be `null` but never `undefined`; `textContent = undefined` on a primitive's missing `name` sets the empty string, so primitives render a blank row instead of throwing | WHATWG DOM: `textContent` is `DOMString?`, `undefined` converts to `null` → `""` | confirmed |
| 5 | The button's visibility and label count `latestPackages.length`, so a non-object element is counted today | `app.js:492-494` | confirmed |
| 6 | The server sends only `PackageUpdate` objects, so only a foreign or broken response carries such an element | `internal/collector/types.go:169-181` | confirmed |
| 7 | The fake provider's snapshot has `check_status` `ok`, so a browser test reaches the list by patching `packages` alone | `internal/web/testhelpers_test.go:213` | confirmed |
| 8 | A source scan pins the literal of `app.js:490` and fails once the line changes; a doc comment quotes it | `internal/web/updates_test.go:72`, `:131` | confirmed |

Related defects found on the way (not fixed here, follow-up below): `renderPihole` maps `pihole.components` with
`c.name` (`app.js:538-539`, throws on a `null` element and on a truthy non-array), `computeAlertLevels` reads
`st.level` of every `report.states` element (`app.js:588-589`) and `openhabThingsToggle` reads `t.label` of every
`things.not_online` element (`app.js:1574-1577`, `1668`).

## Acceptance criteria

- AC1: While `updates.check_status` is `ok`, an element of an `updates.packages` array that is not an object — `null`,
  a string, a number, `true` — is not counted: `[null]` hides `#updates-show` as an empty list does,
  `[null, {name:"a",new_version:"2"}]` shows `Show 1 update`, and
  `[null, "x", 5, true, [], {name:"a",new_version:"2"}, {name:"b",new_version:"3"}]` shows `Show all 2 updates`; an
  object element without keys (`[{}]`) still counts (`Show 1 update`); the rest of the poll renders (`#sys-kernel`
  shows the poll's probe, `#header-subtitle` starts with `Last updated `).
- AC2: Clicking `#updates-show` for the mixed list of AC1 opens `#updates-modal` with exactly two rows in
  `#updates-table-body`, whose `.pkg-name` cells read `a` and `b` in that order.
- AC3: While the package list is open, a poll whose `updates.packages` is `[null, {name:"c",new_version:"4"}]` leaves
  the dialog open with exactly one row, whose `.pkg-name` reads `c`, and the rest of the poll renders (probe and
  subtitle as in AC1).

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_UpdatesPackagesNonObjectEntries`, table subtests `AC1 null only`, `AC1 null and one package`, `AC1 mixed`, `AC1 empty object` | `internal/web/updates_test.go` |
| AC2 | `TestBrowser_UpdatesPackagesNonObjectEntries`, subtest `AC2 click mixed` | `internal/web/updates_test.go` |
| AC3 | `TestBrowser_UpdatesPackagesNonObjectEntries`, subtest `AC3 open list null` | `internal/web/updates_test.go` |

Each subtest patches the poll with `pollPatchedMetrics` plus a unique `j.system.kernel_version` probe and reuses
`updatesShowState`, `checkUpdatesPollRendered` and `twoPackagesPatch` as `TestBrowser_UpdatesPackagesNonArray` does.
AC2 and AC3 close the dialog at the end. On the current code AC1 `null only`, `null and one package` and `mixed`
fail (the `null` is counted), AC2 fails (the dialog stays closed) and AC3 fails (`Connection error`); `empty object`
passes before and after and guards against an over-eager filter.

## Approach

`app.js:490` becomes, the one production change:

```js
    latestPackages = ok && Array.isArray(updates.packages)
      ? updates.packages.filter(p => p !== null && typeof p === 'object' && !Array.isArray(p)) : [];
```

Lines 491-503 and `renderUpdatesTable` stay as they are: the button count, the label and the table all read the
filtered list, so they agree, and a list of only non-object elements behaves exactly like an empty one. An array element is not an object either and is dropped.
No new output, no
layout.

Early draft PR: no

## Options considered

- Filter at the single writer (`app.js:490`) — chosen: count, button and rows stay consistent, one guard.
- Skip the element in `renderUpdatesTable` (the issue's "skip"): lost because the button would still count it
  (`Show all 2 updates` over one row) and a list of only `null` would show a button that opens an empty table.
- Render a blank row (the issue's "blank"): lost because a row with no name and no versions describes no package;
  it keeps the count consistent but shows meaningless content.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js`, `renderUpdates` | line 490 as in *Approach* |
| `internal/web` | `updates_test.go` | new browser test; source scan at line 72 and comment at line 131 adapted |

## Signatures (for the Dev's skeleton)

None: the change rewrites one statement inside the private `renderUpdates`; no API member is added or changed.

## Test files

`internal/web/updates_test.go`.

Existing test code: `TestAppJS_UpdatesCardFollowsCheckStatus`, subtest `AC4 open list closes outside ok`
(`updates_test.go:72`), pins the old one-line literal; the Tester replaces it in step 5 by two `requireAll` strings,
`Array.isArray(updates.packages)` and `updates.packages.filter(p => p !== null && typeof p === 'object' && !Array.isArray(p))`, since the
new statement spans two lines. The doc comment of `TestBrowser_UpdatesPackagesNonArray` (`updates_test.go:128-131`)
quotes the old line; the Tester rewords it to name the `Array.isArray` guard without quoting the statement. Its cases
stay as they are: no non-array input is handled differently.

Files no unit test can cover: none.

## Areas

`docs/areas/dashboard.md` (+12 words): 4248 words now (`AREA_MAX_WORDS` 5000), so no split. The Updates card
parenthesis "(no button when `packages` is not an array; an open list then shows no rows)" gains that an element
that is not an object (`null`, a scalar, an array) is neither counted nor listed.

## Documentation updates

- `docs/areas/dashboard.md` (Dev): the Updates card bullet (line 159-162), as *Areas* says.
- Sweep: `packages` in `docs/areas/`, `docs/ARCHITECTURE.md`, `README.md` and `docs/API.md` hits only
  `dashboard.md:162` (above), `metrics.md:169-176` (the collector's source, unchanged) and `API.md:194` (the response
  example, unchanged). No changelog file exists; the PR template asks for none.

## Architecture check

No guarantee of `docs/ARCHITECTURE.md` or `.squad/project.md` is touched: the dashboard still renders server text
only through `textContent`, and the API is unchanged.

## Security considerations

- [x] No limits.
- [x] None: no exception reaches a user-visible message; the fix removes a `TypeError` that surfaced as
  `Connection error`.

## Decision records

- none: no decision beyond the obvious fix; the choice between skip, blank and filter is a local rendering detail
  stated in `dashboard.md`.

## Out of scope / follow-ups

- A `name`, `old_version` or `new_version` that is not a string (`5`, `{}`) renders as its string form; no throw, not
  this issue.
- Follow-up issue: "[Dashboard] Guard the Pi-hole components, alert states and openHAB Things lists against
  malformed entries" — body: three renderers of `internal/web/assets/app.js` read fields of every element of a
  server list without checking it: `renderPihole` maps `pihole.components` with `c.name` (a `null` element or a
  truthy non-array throws), `computeAlertLevels` reads `st.level` of every element of the alert report's `states`, and
  `openhabThingsToggle` reads `t.label` of every `things.not_online` element. A throw there aborts the poll's
  rendering and shows `Connection error`. Guard each list as #348 and #354 did. Found while planning #354.

## Challenge notes

Devil's Advocate, mode plan, issue #354 (`/home/user/PiMonitor/specs/issue-354/plan.md`).

I checked the plan's verified facts against the code and they hold:
- `/home/user/PiMonitor/internal/web/assets/app.js:490` is the only line that writes `latestPackages`. Line 25 declares it, lines 492-494 count it and line 699 renders it.
- `renderUpdatesTable` (`app.js:699-703`) reads `p.name` without checking `p`.
- `openUpdatesModal` (`app.js:1042-1043`) calls `renderUpdatesTable` before `openModal`, so a `null` element stops the list from opening.
- While the list is open, `renderUpdates` calls `renderUpdatesTable` again (`app.js:495-499`).
- The source scan at `/home/user/PiMonitor/internal/web/updates_test.go:72` contains the exact old literal, and the doc comment at lines 128-131 quotes it.
- No other `internal/web/*_test.go` file mentions `updates.packages` or `latestPackages`, so no other scan breaks.
- `twoPackagesPatch` (line 108), `checkUpdatesPollRendered` (line 111) and `updatesShowState` (line 122) all exist for the new test to reuse.

Filtering at the single writer is the smallest change that keeps the button count, its label and the table rows in agreement. The scope is right, and the follow-up issue for the sibling renderers (`renderPihole`, `computeAlertLevels`, `openhabThingsToggle`) is the right place for those.

Objections:

1. minor: Treat an array element as a non-object and drop it, instead of keeping it as a blank row. Why: the issue asks to skip an element "that is not an object". In JSON an array is not an object, but the planned filter `p !== null && typeof p === 'object'` keeps it, so `[[], {name:"a",new_version:"2"}]` would show `Show all 2 updates` over one blank row and one real row. That is the meaningless row the plan rejects under *Options considered*.
   - What to do: in `app.js:490`, use `updates.packages.filter(p => p !== null && typeof p === 'object' && !Array.isArray(p))`.
   - Tests: add `[]` to the AC1 mixed list, which should still show `Show all 2 updates`, and to the AC2 click list, which should still give exactly the rows `a` and `b`.
   - Update the `requireAll` string replacing the scan at `updates_test.go:72` to the new filter expression.
   - Change the plan sentence "An array element is an object and renders like an object without keys" and the `dashboard.md` wording to match.
