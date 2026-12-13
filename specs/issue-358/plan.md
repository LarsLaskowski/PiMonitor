# Plan: Guard the alert and Pi-hole label lookups against inherited keys

Source: Issue #358
Tier: standard — the dashboard's rendering of an alerts report and a Pi-hole component list changes (a poll that threw now renders), a behavior change that creates, changes or removes no security control.
Security areas touched: none
<!-- The change alters which table entry a server string selects in `internal/web/assets/app.js`; how the dashboard builds DOM nodes (*Dashboard XSS*) is untouched, every affected text still reaches the page through `textContent`. -->

## Problem / root cause

`internal/web/assets/app.js` looks server strings up in three plain object literals with `table[key]`, which also
finds the keys every object inherits from `Object.prototype`:

- `computeAlertLevels` (line 601): `for (const id of ALERT_BADGE_IDS[st.metric] || [])`. For a `metric` such as
  `constructor`, `__proto__`, `toString` or `hasOwnProperty` the lookup yields an inherited function or
  `Object.prototype`, which is truthy and not iterable, so the `for…of` throws a `TypeError`. `pollAlerts`
  (line 1776–1779) catches it and only logs it, so `renderAlerts` never reaches the badges and the banner: they keep
  the previous poll's state.
- `renderAlertBanner` (line 699): `ALERT_METRIC_LABELS[m] || m` renders an inherited function as its source text
  (`function toString() { [native code] } warn`). Today this is masked by the throw above, which happens first; it
  surfaces as soon as the badge lookup is fixed.
- `renderPihole` (line 546): `PIHOLE_COMPONENT_LABELS[c.name] || c.name` renders `function toString() { [native
  code] } v6.1` for a component named `toString`, `[object Object] v6.1` for `__proto__`.

Related defect found while planning (same cause, same function): `metricLevels` in `computeAlertLevels` (line 593) is a
plain `{}`, so `metricLevels['__proto__'] = 'warn'` sets the object's prototype (ignored for a string) instead of
adding a key; once the throw is fixed, a `__proto__` state would silently be left out of the banner, while every other
unknown metric is listed under its raw name. It is fixed here (AC2).

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | `for…of` over `T[k] \|\| []` throws for `k` = `constructor`, `__proto__`, `toString` on a plain object literal | `node -e` probe (Node 22, V8 like Chromium): `TypeError: function is not iterable` / `object is not iterable` for all three | confirmed |
| 2 | The throw leaves badges and banner stale | `pollAlerts` `app.js:1772–1786`: `renderAlerts` in `try`, the `catch` only logs (and opens the key dialog on `401`) | confirmed |
| 3 | `(L['toString'] \|\| 'toString') + ' warn'` renders function source | probe: `function toString() { [native code] } warn` | confirmed |
| 4 | Assigning `__proto__` on a plain `{}` adds no key; on `Object.create(null)` it does | probe: `Object.keys` gives `[]` and `['__proto__']` | confirmed |
| 5 | `Object.hasOwn` is false for inherited names, true for own ones, and does not throw for a non-string key | probe: `hasOwn(L,'__proto__')` false, `hasOwn(L,'cpu')` true, `hasOwn(L,5)` false | confirmed |
| 6 | `Object.hasOwn` needs no newer browser than the dashboard already does | `app.js:1151,1183` use `Array.prototype.at` (same browser releases: Chrome 92/93, Firefox 90/92, Safari 15.4) | confirmed |
| 7 | The server only ever sends fixed metric and component names; the issue is about a malformed or foreign response, like #356 | `internal/alert/alert.go` sets `Metric` from the engine's fixed metric names; `internal/collector/pihole.go:89` sets `Name` from the fixed `piholeComponents` list | confirmed |
| 8 | No other table in the assets is looked up by a server string | grep of `[A-Z_]+\[…\]` in `internal/web/assets/*.js`: `DETAIL_METRICS` (keys from the page's own markup) and `DRAWING_FALLBACKS` (`theme-init.js`, keys from code) only | confirmed |
| 9 | No existing test checks the constructs this change introduces | `grep -n 'hasOwn\|Object.create\|ownValue' internal/web/*_test.go`: no hit; source tests that read `computeAlertLevels` need `metricLevels[st.metric] = ` and `badgeLevels[id] = ` (`alerts_test.go:138,142`) and the literal `const ALERT_BADGE_IDS = {…};` (`okmarker_test.go:493`, `alerts_test.go:237`), all of which the approach keeps | confirmed |

## Acceptance criteria

The names `constructor`, `__proto__`, `toString` and `hasOwnProperty` stand for every name `Object.prototype`
provides.

- AC1: An alerts report holding a state whose `metric` is one of these names lights no badge for it, and the poll
  still renders: every other state's badge and the banner are recomputed from that report (a badge the report no
  longer lights is cleared).
- AC2: The banner lists such a state under its raw metric name and its level (`toString warn`, `__proto__ crit`), in
  the same worst-first order as every other metric, and takes its level's color when it is the worst. The text is
  decided by `renderAlertBanner` (`ALERT_METRIC_LABELS` own entry, otherwise the raw name) over the keys of
  `metricLevels` built by `computeAlertLevels`.
- AC3: A Pi-hole component whose `name` is one of these names is listed in the versions line under its raw name
  (`toString v6.1`); the other components keep their labels.
- AC4: Known names keep their labels: `CPU`, `Temperature` in the banner, `Core`, `FTL` in the Pi-hole line.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_AlertStatesInheritedMetricNames`, subtests `AC1 <name> badges` per name | `internal/web/alerts_test.go` |
| AC2 | `TestBrowser_AlertStatesInheritedMetricNames`, subtests `AC2 <name> banner` per name | `internal/web/alerts_test.go` |
| AC3 | `TestBrowser_PiholeComponentInheritedNames`, subtests `AC3 <name>` per name | `internal/web/pihole_test.go` |
| AC4 | existing `TestBrowser_AlertStatesMalformed` (`CPU crit, Temperature warn`) and `TestBrowser_PiholeComponentsMalformed` (`Core v6.1 · FTL v6.2 → v6.3`), unchanged | `internal/web/alerts_test.go`, `internal/web/pihole_test.go` |

Test cases, for each name of the four (reuse `alertViewOf`, `requireAlertShown`, `requireAlertCleared`,
`alertsRawBody`, `alertCPUWarn`/`alertCPUCrit`, `pollPatchedMetrics`, `pageText`, `piholeFTL`):

- AC1: `p.report(alertsRawBody("[]"))`, then `[<name> warn, cpu crit]` (the inherited state first, so the throw today
  comes before `cpu`): `#badge-cpu` shows `metric-crit`/`crit`. Then `[<name> crit]` after `[cpu warn]`:
  `#badge-cpu` is cleared.
- AC2: from the same reports, the banner reads `CPU crit, <name> warn` with class `metric-crit`, and then
  `<name> crit` with class `metric-crit`.
- AC3: `components: [{name:"<name>", installed_version:"v6.1", is_update_available:false}, piholeFTL]` gives
  `#pihole-versions` = `<name> v6.1 · FTL v6.2 → v6.3`, and `checkUpdatesPollRendered` holds.

All of these fail on the unfixed head (stale badge and banner; function source or `[object Object]` in the Pi-hole
line), `__proto__` in AC2 also with only the lookups fixed.

## Approach

Layout: no new output; the banner and the versions line keep their format, only the label of an inherited name changes
to its raw name.

1. One shared helper beside `objectItems` in `app.js` (three call sites, so one home):
   `ownValue(table, key)` returns `table[key]` when `Object.hasOwn(table, key)`, otherwise `undefined`; its comment says
   a server string selects only an entry of the table itself, never an inherited `Object.prototype` member.
2. `computeAlertLevels`: `for (const id of ownValue(ALERT_BADGE_IDS, st.metric) || [])`, and
   `const metricLevels = Object.create(null);` so a `__proto__` metric becomes an ordinary key (and the read
   `metricLevels[st.metric] || 'ok'` finds no inherited value). Keep the statement `metricLevels[st.metric] = st.level;`
   as written (a source test reads it). `badgeLevels` stays `{}`: its keys are only the ids of `ALERT_BADGE_IDS`.
3. `renderAlertBanner`: `(ownValue(ALERT_METRIC_LABELS, m) || m)`.
4. `renderPihole`: `(ownValue(PIHOLE_COMPONENT_LABELS, c.name) || c.name)`.

The three tables stay plain object literals. `openhabAlertLevels` receives the null-prototype `metricLevels` and is
read only with fixed names.

Early draft PR: no

## Options considered

- Chosen: own-property lookup through `Object.hasOwn` in one helper, as the issue proposes, plus a null-prototype
  `metricLevels`; explicit at every lookup.
- Null-prototype tables (`{ __proto__: null, … }` or `Object.create(null)`) with the lookups unchanged: lost because
  the guard sits in a literal's first entry, far from the lookups, and the next table added without it reintroduces
  the defect silently; `const ALERT_BADGE_IDS = {` is also parsed by two source tests.
- `Map` tables: lost because it rewrites every table and `Object.values(ALERT_BADGE_IDS).flat()` in `renderAlerts` for
  no gain over the helper.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js` | `ownValue` helper; `computeAlertLevels`, `renderAlertBanner`, `renderPihole` lookups |
| `internal/web` | `alerts_test.go`, `pihole_test.go` | new browser tests |

## Signatures (for the Dev's skeleton)

No API member: the helper is private to `app.js`'s closure and described in *Approach*; the skeleton adds nothing, and
every test of this plan runs against the real page.

## Test files

- `internal/web/alerts_test.go` (Tester): `TestBrowser_AlertStatesInheritedMetricNames`.
- `internal/web/pihole_test.go` (Tester): `TestBrowser_PiholeComponentInheritedNames`.

Existing test code that calls a changed signature: none. `TestAppJS_RenderAlertsSkipsOKStates`,
`TestAppJS_MarkerCardsFixed_AC7` and `TestAppJS_OpenHABAlertBadge_AC10` read the source text the approach keeps (fact 9).

Files of the change no unit test can cover: none new. `internal/web/assets/app.js` is exercised by the headless-Chromium
tests ([decision 0050](../../docs/decisions/0050-dashboard-scripts-tested-in-headless-chromium.md)) and already
excluded from the coverage measure (`sonar.coverage.exclusions=internal/web/assets/**`); the Go coverage report does
not include it.

## Areas

- `docs/areas/dashboard.md` (4402 words, +45 words): *Alerts* — a state whose metric names no card lights no badge and
  is listed in the banner under its raw name, whatever the name; *Rendering*, the Pi-hole bullet — a component
  without a label of its own is listed under its raw name.

## Documentation updates

- `docs/areas/dashboard.md` (Dev): the two sentences of *Areas*, against the green code. Sweep: the banner bullet
  ("The openHAB metrics appear under their raw names") is extended rather than repeated; no other enumeration of metric
  or component names changes.
- `README.md`, `docs/API.md`, `docs/ARCHITECTURE.md`: none (no API, configuration or flow change). No changelog file
  exists; the PR carries its release-notes label (bug).

## Architecture check

No guarantee of `.squad/project.md` or `docs/ARCHITECTURE.md` is touched. The no-`.innerHTML` rule holds: the affected
texts still go through `textContent` (`setText`, `textEl.textContent`). The `v1` API is unchanged.

## Security considerations

- [x] No limits.
- [x] Exceptions reaching a user-visible message: none. The `TypeError` this fixes reached only `console.error`.

## Decision records

- none: no decision beyond the obvious fix (the issue names it; the options lost on readability, not on a lasting
  trade-off).

## Out of scope / follow-ups

- A `metric` or component `name` that is not a string (a number, an object) keeps today's rendering (`String(key)` as
  key and label); JSON cannot carry a value whose conversion throws.
