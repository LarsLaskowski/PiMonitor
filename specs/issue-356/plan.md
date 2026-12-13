# Plan: Guard the Pi-hole components, alert states and openHAB Things lists against malformed entries

Source: Issue #356
Tier: standard — five dashboard renderers change how a malformed server list renders (a throw becomes a list without
the malformed elements), a behavior change that creates, changes or removes no security control.
Security areas touched: none

## Problem / root cause

Three renderers of `internal/web/assets/app.js` read a field of every element of a server list without checking
the list or the element:

- `renderPihole` maps `(pihole.components || [])` and reads `c.name` (`app.js:539-540`). A `null` element throws at
  `c.name`. A truthy non-array (`"abc"`, `{}`, `5`, `true`) has no `map` and throws. The throw aborts `renderMetrics`
  (`app.js:461`), and `pollMetrics` shows `Connection error` (`app.js:1758`).
- `computeAlertLevels` loops `for (const st of report.states || [])` and reads `st.level` (`app.js:589-590`). A `null`
  element throws there. A truthy non-iterable (`{}`, `5`, `true`, `{"length":1}`) throws at the `for…of`.
  `pollAlerts` catches the error and leaves the badges and banner as they were (`app.js:1771-1778`), so a stale level
  stays on screen.
- `renderOpenHAB` takes `st.things?.not_online || []` (`app.js:1669`) and toggles `card-warn` from its `length`
  (`app.js:1670-1671`). It then calls `openhabThingsToggle`, which reads `t.label` of every element (`app.js:1574-1578`).
  A `null` element throws at `t.label`. A string, or an object with a `length` key, has a length but no `forEach`,
  so it throws too. `pollOpenHAB` catches the error and leaves the card body as it was (`app.js:1829-1832`), but
  `card-warn` was already set. `renderHistory` also calls `renderOpenHAB` when the chart's signature changes
  (`app.js:1491-1494`). A throw there skips `redrawSparklines` and `renderDetailChart`, and `pollHistory`'s catch
  resets `historySince`, so the next history poll fetches the full window (`app.js:1805-1809`).

The same metrics poll has two more such lists (Devil's Advocate, folded in, see *Challenge*):

- Filesystems: `renderMetrics` passes `(snap.disks || [])` to `renderList`, and its callback reads `d.mountpoint`
  (`app.js:445-447`).
- Network: `applyNetworkVisibility` shows the card on `snap.network?.length` and passes `snap.network` to `renderList`,
  where `networkRow` reads `n.name` (`app.js:852-854`, `813-818`).
- `renderList` checks only `items.length` and then calls `items.forEach` (`app.js:1263-1273`). So a `null` element
  throws in the callback, and a string (`"abc"`) throws at `forEach`. Either way the result is `Connection error`.
- `applyNetworkVisibility` also runs on a layout change (`app.js:923`, `966`), where the same throw breaks the
  layout action.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `renderPihole` reads `c.name` of every `components` element, and a truthy non-array has no `map` | `app.js:539-540` | confirmed |
| 2 | `computeAlertLevels` reads `st.level` of every `states` element, and `for…of` throws on a non-iterable | `app.js:589-590` | confirmed |
| 3 | `openhabThingsToggle` reads `t.label` of every `not_online` element | `app.js:1574-1578`, called at `app.js:1717` | confirmed |
| 4 | Issue: "a throw there … shows `Connection error`". This holds only for the Pi-hole throw. An alerts throw leaves the badges and banner stale. An openHAB throw leaves the card body stale with `card-warn` already toggled. | `app.js:1747-1758` (metrics), `1771-1778` (alerts), `1829-1832` and `1671` (openHAB) | refuted |
| 5 | In a metrics poll, `#sys-kernel` is written before `renderPihole`, so for the Pi-hole only the subtitle shows whether the poll finished | `app.js:455` vs. `461` | confirmed |
| 6 | A primitive element does not throw. It renders: Pi-hole `undefined undefined`, an empty Things line. A string `states` iterates its characters, and each one is skipped as an unknown level. | `app.js:540`, `1577`, `590-591` | confirmed |
| 7 | The server sends only objects in arrays (`[]PiholeComponent`, `[]State`, `[]OpenHABThing`), so only a foreign or broken response carries such entries. A nil slice encodes as `null`, which `|| []` already handles. | `internal/collector/types.go:219`, `internal/alert/alert.go:126`, `internal/collector/openhab.go:110` | confirmed |
| 8 | #354 filters `updates.packages` with the same predicate inline. A source scan pins that literal, and a doc comment quotes it. | `app.js:490-491`; `updates_test.go:73-74`, `:210-214` | confirmed |
| 9 | No existing test pins `pihole.components`, `report.states` or `st.things?.not_online`. `alerts_test.go:263` pins `notOnline.length > 0`, and `openhab_test.go:171` pins `t.label \|\| t.uid`; both lines stay. | `grep` over `internal/web/*_test.go` | confirmed |
| 10 | The browser tests can answer each list: `pollPatchedMetrics` for the metrics, `p.report` for the alerts (`okmarker_test.go:121`), `answerAPI(pathOpenHAB, openhabBody(…))` with `fire(120000)` for openHAB (`openhab_test.go:253`, `314`) | the helpers named | confirmed |
| 11 | `snap.disks` and `snap.network` reach `renderList` with only a length check, so a `null` element or a string throws | `app.js:445-447`, `852-854`, `1263-1273` | confirmed |
| 12 | `layout_test.go:347` pins `networkPref && config.network_enabled && snap.network?.length`; the browser tests' config has `network_enabled` true | `layout_test.go:347`, `testhelpers_test.go:517` | confirmed |

Related defect found on the way (not fixed here, follow-up below): the lookups `ALERT_BADGE_IDS[st.metric]`,
`ALERT_METRIC_LABELS[m]` and `PIHOLE_COMPONENT_LABELS[c.name]` (`app.js:595`, `693`, `540`) also read inherited keys.
A state whose `metric` is `constructor` or `__proto__` makes the `for…of` at `app.js:595` throw. A component named
`toString` renders function source text.

## Acceptance criteria

"The element filter" below means: of a list that is an array, only the elements that are objects (not `null`, not an
array) are kept, in order. A list that is not an array (a string, an object, an object with a `length` key, a number,
`true`) counts as an empty list.

- AC1: The Pi-hole versions line follows the element filter on `pihole.components`, with `is_installed` true.
  - `[null, {name:"core",installed_version:"v6.1",is_update_available:false}]` shows `Core v6.1` in
    `#pihole-versions`.
  - The mixed list `[null, "x", 5, true, [], core as above, {name:"ftl",installed_version:"v6.2",is_update_available:true,latest_version:"v6.3"}]`
    shows `Core v6.1 · FTL v6.2 → v6.3`.
  - `"abc"`, `{}`, `5` and `true` show an empty `#pihole-versions`.
  - In every case `#pihole-status` reads `Up to date`, `#sys-kernel` shows the poll's probe, and `#header-subtitle`
    starts with `Last updated `.
- AC2: With `enabled` true, the badges and the banner follow the element filter on the alert report's `states`. Each
  case first polls a baseline report, then the case's report.
  - Baseline with no states, then `[null, {metric:"cpu",level:"warn"}]`: `#badge-cpu` has class `metric-warn` and the
    text `warn`. `#alert-banner-text` reads `CPU warn`.
  - Baseline with no states, then the mixed list `[null, "x", 5, true, [], {metric:"cpu",level:"crit"}, {metric:"temperature",level:"warn"}]`:
    `#badge-cpu` reads `crit` and `#badge-temperature` reads `warn`. The banner reads `CPU crit, Temperature warn`
    and has class `metric-crit`.
  - Baseline with a `cpu` `warn` state, then `states` of `{}`, `5`, `true`, `{"length":1}` or `"abc"`: `#badge-cpu`
    is hidden with no text, and `#alert-banner` has class `hidden` with no text.
- AC3: The openHAB card's Things toggle and its warning state follow the element filter on `things.not_online`, with
  state `ok`. In every case the state line reads `Running · <the case's marker>`.
  - `[null]`: no `.openhab-things` toggle, and `#card-openhab` lacks `card-warn`.
  - The mixed list `[null, "x", 5, true, [], {uid:"zwave:a",label:"Lamp"}, {uid:"zwave:b",label:""}]`: the summary
    reads `Things offline: 2`, the `.openhab-thing` lines read `Lamp` and `zwave:b` in that order, and the card has
    `card-warn`.
  - `"abc"`, `{"length":2}`, `{}`, `5` and `true`: no toggle, and no `card-warn`.
- AC5: The Filesystems and Network lists follow the element filter on `snap.disks` and `snap.network`.
  - `disks` `[null, {mountpoint:"/probe",used_percent:10,used_bytes:1,total_bytes:10}]` shows exactly one
    `#disks-list .bar-row`, and its `.bar-name` reads `/probe`.
  - `disks` `"abc"` shows `No data` in `#disks-list`.
  - `network` `[null, {name:"probe0",rx_bytes_per_sec:1,tx_bytes_per_sec:1}]` shows `#card-network` with exactly one
    `.net-row`, whose `.net-name` reads `probe0`.
  - `network` `"abc"` hides `#card-network`.
  - In every case `#header-subtitle` starts with `Last updated `, and `#sys-kernel` shows the poll's probe.
- AC4: The Updates package list keeps the behavior of #348 and #354 through the shared filter. The existing
  `TestBrowser_UpdatesPackagesNonArray` and `TestBrowser_UpdatesPackagesNonObjectEntries` pass unchanged in their
  cases.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_PiholeComponentsMalformed`, subtests `AC1 null and one component`, `AC1 mixed`, `AC1 string`, `AC1 object`, `AC1 number`, `AC1 true` | `internal/web/pihole_test.go` |
| AC2 | `TestBrowser_AlertStatesMalformed`, subtests `AC2 null and one state`, `AC2 mixed`, `AC2 object`, `AC2 number`, `AC2 true`, `AC2 object with length`, `AC2 string` | `internal/web/alerts_test.go` |
| AC3 | `TestBrowser_OpenHABThingsNotOnlineMalformed`, subtests `AC3 null only`, `AC3 mixed`, `AC3 string`, `AC3 object with length`, `AC3 object`, `AC3 number`, `AC3 true` | `internal/web/openhab_test.go` |
| AC5 | `TestBrowser_ListsMalformed`, subtests `AC5 disks null and one disk`, `AC5 disks string`, `AC5 network null and one interface`, `AC5 network string` | `internal/web/layout_test.go` |
| AC4 | `TestBrowser_UpdatesPackagesNonArray`, `TestBrowser_UpdatesPackagesNonObjectEntries` (existing), `TestAppJS_UpdatesCardFollowsCheckStatus` subtest `AC4 open list closes outside ok` (adapted) | `internal/web/updates_test.go` |

Each new subtest carries a unique probe, a kernel probe or an openHAB `version` marker, the way
`TestBrowser_UpdatesPackagesNonObjectEntries` and `runOpenHABCase` do. A Pi-hole subtest sets `j.pihole` whole, with
`is_installed: true`, `is_update_available: false` and `checked_at: j.timestamp`. An alerts subtest builds its
reports with `metric`, `level`, `value` and `since` per state, and checks after each `p.report`.

On the current code these fail:

- AC1: every case, because the subtitle reads `Connection error`.
- AC2: `null and one state` and `mixed`, because the badges stay hidden; `object`, `number`, `true` and
  `object with length`, because the `warn` stays.
- AC3: `null only`, `mixed`, `string` and `object with length`, because the state line keeps the previous marker.
- AC5: every case, because the subtitle reads `Connection error`.

These pass before and after, and guard against a filter that drops too much: AC2 `string`, and AC3 `object`, `number`
and `true`.

## Approach

One shared helper in `app.js`, placed after `fillPercent` (`app.js:262-266`):

```js
  // objectItems returns the elements of list that are objects (not null, not
  // arrays), in order, when list is an array, otherwise an empty array: a
  // server list is rendered only from such elements.
  function objectItems(list) {
    return Array.isArray(list) ? list.filter(e => e !== null && typeof e === 'object' && !Array.isArray(e)) : [];
  }
```

The four call sites:

- `renderUpdates` (`app.js:490-491`) becomes the single line `latestPackages = ok ? objectItems(updates.packages) : [];`.
  The behavior is unchanged.
- `renderPihole` (`app.js:539`): `const parts = objectItems(pihole.components).map(c => {`
- `computeAlertLevels` (`app.js:589`): `for (const st of objectItems(report.states)) {`
- `renderOpenHAB` (`app.js:1669`): `const notOnline = objectItems(st.things?.not_online);`. The warning state, the
  toggle's count and its lines all read this filtered list, so they agree. `openhabThingsToggle` stays as it is.
- `renderMetrics` (`app.js:445`): `renderList('disks-list', objectItems(snap.disks), d =>`.
- `applyNetworkVisibility` (`app.js:852-854`): `const nets = objectItems(snap.network);` before the `if`. The condition
  becomes `networkPref && config.network_enabled && nets.length`, and the list call becomes
  `renderList('network-list', nets, n => networkRow(n));`. The layout callers at `app.js:923` and `966` are covered by
  the same change.
- `renderList` stays as it is.

There is no new output and no new layout. Text still goes in through `textContent`.

Early draft PR: no

## Options considered

- One shared `objectItems` used at all four sites. Chosen: one definition of a usable list element, and the count,
  the warning state and the rows of each renderer read the same filtered list.
- Copy #354's inline filter into the three new sites. Lost: the same predicate four times, which is the duplication
  the quality gate flags and four places to keep in step.
- Skip a malformed element inside each consumer (the loop or the `map`). Lost: the openHAB toggle's count and
  `card-warn` would still count the skipped element, as the #354 plan found for the package button.
- A `try`/`catch` around each renderer. Lost: it hides every other defect in those renderers, and it still leaves a
  half-rendered card.
- Leave `renderUpdates` on its inline filter. Lost: that keeps two definitions of the same rule.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js` | new private `objectItems`; the four call sites in *Approach* |
| `internal/web` | `pihole_test.go`, `alerts_test.go`, `openhab_test.go` | one new browser test each |
| `internal/web` | `layout_test.go` | new browser test for AC5; the scan at line 347 adapted |
| `internal/web` | `updates_test.go` | the source scan at lines 73-74 and the doc comment at lines 210-214 adapted |

## Signatures (for the Dev's skeleton)

No API member is added or changed. `objectItems` is private to the dashboard script's closure; *Approach* gives it in
full. The skeleton holds nothing the tests could defer to.

## Test files

`internal/web/pihole_test.go`, `internal/web/alerts_test.go`, `internal/web/openhab_test.go`,
`internal/web/layout_test.go`, `internal/web/updates_test.go`.

`layout_test.go` holds the AC5 test because it already tests `applyNetworkVisibility`. Disks and network share
`renderList` and the same poll, so one test covers both.

Existing test code (Tester, step 5):

- `TestAppJS_UpdatesCardFollowsCheckStatus`, subtest `AC4 open list closes outside ok` (`updates_test.go:73-74`),
  pins `Array.isArray(updates.packages)` and #354's filter literal. Replace both strings with
  `latestPackages = ok ? objectItems(updates.packages) : [];`.
- The doc comment of `TestBrowser_UpdatesPackagesNonObjectEntries` (`updates_test.go:210-214`) quotes the inline
  filter. Reword it to name `objectItems`.
- The cases of the two Updates browser tests stay as they are, because no input is handled differently.
- `layout_test.go:347` pins `networkPref && config.network_enabled && snap.network?.length`. Replace it with
  `networkPref && config.network_enabled && nets.length` and add a `requireAll`-style check for
  `objectItems(snap.network)` in the same block.
- The scans at `alerts_test.go:263` and `openhab_test.go:171` stay valid.

Files no unit test can cover: none. `internal/web/assets/**` is outside the coverage measurement
(`sonar-project.properties`), and the browser tests cover it.

## Areas

`docs/areas/dashboard.md` (+85 words) is about 4,260 words now (`AREA_MAX_WORDS` 5000), so no split.

- In the openHAB card bullet, the Things sentence (lines 140-143) gains that only elements of `not_online` that are
  objects are counted and listed, and that a `not_online` that is not an array counts as empty. The warning state
  follows that count.
- In the Pi-hole bullet (lines 157-158), the versions line lists only the elements of `components` that are objects.
  When `components` is not an array the line is empty, and the rest of the poll renders.
- The network card bullet (line 155) gains that only the elements of the interface list that are objects count and are
  listed. The filesystem bullet (line 169) gains the same for the filesystem list, and that a list that is not an
  array shows `No data`.
- *Alerts* gains, in the recompute bullet (line 212), that an element of `states` that is not an object is ignored
  and that a `states` that is not an array counts as no states.

## Documentation updates

- `docs/areas/dashboard.md` (Dev): the five places of *Areas*, written against the built code.
- The sweep looked for `components`, `states` and `not_online` in `docs/areas/`, `docs/ARCHITECTURE.md`, `README.md`
  and `docs/API.md`. The hits outside `dashboard.md` are `metrics.md:212`, which describes the server's source and
  stays unchanged, and the API contract, which is unchanged.
- No changelog file exists, and the PR template asks for none.

## Architecture check

This touches no guarantee of `docs/ARCHITECTURE.md` or `.squad/project.md`. Server text is still inserted only
through `textContent`, nothing is assigned to `innerHTML`, and the API is unchanged.

## Security considerations

- [x] No limits.
- [x] None: no exception reaches a user-visible message. The fix removes `TypeError`s that surfaced as
  `Connection error` or as stale cards.

## Decision records

- none: no decision beyond the obvious fix, which extends #354's rule to the other server lists. `dashboard.md`
  states the rule.

## Challenge

- Devil's Advocate, major: the Filesystems and Network lists of the same metrics poll have the same defect
  (`app.js:445-447`, `852-854`, `1263-1273`). Accepted. Both lists now go through `objectItems` (*Approach*), with AC5,
  `TestBrowser_ListsMalformed`, the scan adaptation at `layout_test.go:347` and two more `dashboard.md` places. A
  follow-up was rejected: the fix is one call per list with the same helper in the same poll, and a separate issue would
  leave `Connection error` reachable through a sibling list of this change.

## Out of scope / follow-ups

- An object element with missing or non-string fields keeps rendering its string form, for example Pi-hole `{}` as
  `undefined undefined`. This does not throw and is not this issue.
- Follow-up issue. Title: "[Dashboard] Guard the alert and Pi-hole label lookups against inherited keys". Body:
  `computeAlertLevels` iterates `ALERT_BADGE_IDS[st.metric] || []` (`internal/web/assets/app.js`). A state whose
  `metric` is `constructor` or `__proto__` resolves to an inherited, non-iterable value, and the `for…of` throws,
  so the alerts poll leaves stale badges and banner. `ALERT_METRIC_LABELS[m]` and `PIHOLE_COMPONENT_LABELS[c.name]`
  read inherited keys the same way and render function source text, for example for `toString`. Look the keys up as
  own properties only (`Object.hasOwn`). Found while planning #356.
