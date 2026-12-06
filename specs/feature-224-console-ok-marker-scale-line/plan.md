# Plan: Console theme: OK marker on alert-capable cards and a scale line under the load gauges

Source: Issue #224 | [spec.md](spec.md)
Tier: standard — a visible behavior change of the dashboard (a new badge rendering and a new line) that creates,
changes or removes no security control.
Security areas touched: Dashboard XSS (`app.js` sets new text, by `textContent` only; no `innerHTML`, no inline style)

## Problem / root cause

See [spec.md](spec.md), *Problem*.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | Badges show only `warn`/`crit`; `ok` states are skipped for badges and banner alike | `app.js` 564-580 (`computeAlertLevels`, `if (st.level === 'ok') continue`), 586-602 | confirmed |
| 2 | Five cards have a badge: CPU, Temperature, Memory & Swap, Filesystems, openHAB; Load Average has none | `ALERT_BADGE_IDS` `app.js` 541-550; `index.html` 68, 81, 99, 107, 127, 137 | confirmed |
| 3 | Filesystems and openHAB headings are plain `<h2>`; `updateBadgeAccessibleLabel` returns without a `button[aria-label]` | `index.html` 127, 137; `app.js` 634-642 | confirmed |
| 4 | A failed alerts poll leaves badges and banner untouched | `pollAlerts` `app.js` 1730-1746 | confirmed |
| 5 | Alerting disabled yields no badge levels; before the first report every badge has class `hidden` | `app.js` 567; `index.html` badge spans `class="alert-badge hidden"` | confirmed |
| 6 | Gauge maximum is `lastCPUCount` (`cpu_count`, else per-core count, else 1), initial value 1 | `app.js` 24, 395, 1182-1186 | confirmed |
| 7 | `cpu-info` already formats the singular/plural core count inline | `app.js` 399 | confirmed |
| 8 | Unknown `level` values are ignored today (`levelRank` 0, never above `ok`) | `app.js` 256-260, 570-576 | confirmed |
| 9 | Headings (`.card h2`, `.card-header-btn`) are flex rows with `gap: 0.5rem`; the chevron sits right by `margin-left: auto` | `style.css` 764-770, 1503-1504 | confirmed |
| 10 | Console rules reach Console Color by the prefix selector `:root[data-style|="console"]` | `style.css` 1582-1583; [0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md) | confirmed |
| 11 | Console badges already carry a 6 × 6 px `::before` square in `currentColor`, 11 px, uppercase | `style.css` 1643-1679 | confirmed |
| 12 | `:root[data-style|="console"] .metric-ok` sets `color: var(--text)` at specificity (0,3,0) | `style.css` 1771-1775 | confirmed |
| 13 | 0043 is unreleased (amended in place) | `git log --diff-filter=A` → 59fbb78; `git tag --contains 59fbb78` empty | confirmed |
| 14 | Browser tests can inject an alerts report, fail a path, pick a theme and read the accessibility tree | `answerAPI`, `failAPI` (`testhelpers_test.go` 665-680), `dashSetup.Entries["pimonitor-style"]`, `canvasAccessibility` (`sparkcaption_test.go` 564) | confirmed |

## Tests per criterion

Every theme loop runs `clear`, `console`, `berry`, `console-color`. Reports are injected with `answerAPI` on
`/api/v1/alerts`.

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_OKMarkerShown_AC1`: Console and Console Color, report with `ok` states for cpu, temperature, memory, swap, two disks and the three openHAB metrics (openHAB card shown via the fake provider) — each of the five badges has class `metric-ok`, text `OK`, is displayed; computed `::before` background equals `--ok` | `internal/web/okmarker_test.go` |
| AC2 | `TestBrowser_OKMarkerYieldsToBadge_AC2`: every theme; memory `ok` + swap `warn`, one disk `crit` among `ok` disks, openHAB `rss` `warn` — badges read `warn`/`crit` with that class, no `metric-ok`; a following report back to `ok` shows the marker in Console | `internal/web/okmarker_test.go` |
| AC3 | `TestBrowser_OKMarkerNeedsReport_AC3`: `enabled: false` with `ok` states → every badge `hidden`; before any alerts answer (path held failing from load) → every badge `hidden` | `internal/web/okmarker_test.go` |
| AC4 | `TestBrowser_OKMarkerAbsentMetric_AC4`: report without `temperature` and openHAB metrics, `memory` without `swap` → Temperature and openHAB badges `hidden`, Memory & Swap `metric-ok` | `internal/web/okmarker_test.go` |
| AC5 | `TestBrowser_OKMarkerKeptOnFailedPoll_AC5`: after an `ok` report, a `503` and a network-failing alerts poll leave every badge's id, class, text, `aria-hidden` and button label unchanged | `internal/web/okmarker_test.go` |
| AC6 | `TestBrowser_OKMarkerIgnoresValueColour_AC6`: snapshot CPU over `cpu_crit_percent` (value `metric-crit`) with cpu state `ok` → `#badge-cpu` stays `metric-ok`/`OK` | `internal/web/okmarker_test.go` |
| AC7 | `TestBrowser_NoMarkerOnLoad_AC7`: every theme, `ok` report — `#card-load h2` holds no `.alert-badge`; plus `TestAppJS_MarkerCardsFixed_AC7` (scan): the keys of `ALERT_BADGE_IDS` map to the five badge ids only | `internal/web/okmarker_test.go` |
| AC8 | `TestBrowser_OKMarkerHiddenPerTheme_AC8`: `ok` report, Clear and Berry, light and dark — every `metric-ok` badge has computed `display: none`; Console Color as Console | `internal/web/okmarker_test.go` |
| AC9 | `TestBrowser_OKMarkerAccessibleName_AC9`: per theme, the accessibility-tree name of the five headings (button for CPU, Temperature, Memory & Swap; `h2` for Filesystems, openHAB) for an `ok` report contains no `ok`/`OK` and is equal across all four themes apart from letter case (each theme's `text-transform`, predating #224); for a `warn` report the buttons end ` — alert: warn` and the plain headings contain `warn`, equal across themes | `internal/web/okmarker_test.go` |
| AC10 | `TestBrowser_GaugeScaleText_AC10`: Console and Console Color — 4 cores → `#load-scale` text `Scale 0 – 4 · 4 cores`, displayed; 1 core → `Scale 0 – 1 · 1 core`; a snapshot changing the count updates it | `internal/web/gaugescale_test.go` |
| AC11 | `TestBrowser_GaugeScaleHiddenPerTheme_AC11`: Clear and Berry, light and dark — computed `display: none` and no node in the accessibility tree; text still present | `internal/web/gaugescale_test.go` |
| AC12 | existing `xss_test.go`, `look_test.go` (`TestIndexHTML_NoInlineStyle_AC11`) and the rest of `internal/web` pass unchanged except the adaptation under *Test files* | existing |
| AC13 | `TestBrowser_GaugeScaleEmptyBeforeSnapshot_AC13`: `/api/v1/metrics` failing from load — `#load-scale` text empty and not displayed in Console | `internal/web/gaugescale_test.go` |

## Approach

**`app.js`**
- `computeAlertLevels`: `badgeLevels` now records the worst level of every state whose level is `ok`, `warn` or
  `crit` (other values stay ignored, fact 8); a badge with at least one such state gets a level, `ok` included.
  `metricLevels` (banner, openHAB highlight) keeps skipping `ok`, unchanged. Disabled → both empty, as today.
- New private `renderBadge(el, level)`, called from `renderAlerts` per badge id (keeps its complexity low):
  no level → text `''`, class `alert-badge hidden`, no `aria-hidden`; `ok` → text `OK`, class
  `alert-badge metric-ok`, `aria-hidden="true"`; `warn`/`crit` → text the level, class `alert-badge metric-<level>`,
  `aria-hidden` removed. It then calls `updateBadgeAccessibleLabel(el, level === 'ok' ? undefined : level)`.
  `aria-hidden` on the `ok` badge in every theme keeps the plain headings' names theme-independent (spec, MAJOR 1).
- New private `fmtCores(n)` → `n + ' core'` or `n + ' cores'`, used by `cpu-info` (replacing its inline expression)
  and by the scale line: in `renderMetrics`, right after `lastCPUCount` is set,
  `setText('load-scale', 'Scale 0 – ' + lastCPUCount + ' · ' + fmtCores(lastCPUCount))`.

**`index.html`**: `<p class="gauge-scale" id="load-scale"></p>` as the last child of `#card-load`, after
`.gauge-row`; empty until the first snapshot (AC13).

**`style.css`** (every colour a token)
- Unscoped, beside `.alert-badge`: `.alert-badge.metric-ok { display: none; }`; beside `.gauge-row`:
  `.gauge-scale { display: none; }`. Clear and Berry add nothing.
- Console block (`:root[data-style|="console"]`, after the badge rules): `.alert-badge.metric-ok` — `display:
  inline-flex; align-items: center; margin-left: auto; padding: 0; border: none; background: none; color:
  var(--muted); letter-spacing: 0.08em` (font size, uppercase, mono and the 6 px square with 6 px gap come from the
  existing rules, fact 11); `.alert-badge.metric-ok::before { background: var(--ok); }`;
  `.alert-badge.metric-ok + .chevron { margin-left: 0; }` so marker and chevron sit together at the right end with
  the heading's gap. `warn`/`crit` badges keep their position and box.
- Console block: `.gauge-scale` — `display: block; margin-top: 10px; padding-top: 8px; border-top: 1px dashed
  var(--border); text-align: center; font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color:
  var(--muted)`; `.gauge-scale:empty { display: none; }`.

Layout of the new output is fixed above (spec N5); Console Color takes it unchanged through the prefix.

Early draft PR: no

## Options considered

1. **The badge's `ok` rendering, CSS-shown in Console, `aria-hidden`** — chosen ([0056](../../docs/decisions/0056-ok-marker-renders-alert-badge-level-ok.md)).
2. **Marker from value colouring, Load Average included** (mockup) — lost: claims an evaluation that never happened.
3. **A separate marker element** — lost: two indicators of one state kept in step.
4. **`ok` read by assistive technology** — lost: plain headings would announce differently per theme.
5. **Scale line in all themes** (issue open question 2) — lost: the issue answers Console only.
6. **Scale line built by script only in Console** — lost: a theme branch in `app.js` (spec N3).

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/app.js` | `computeAlertLevels`, `renderAlerts`, new `renderBadge`, `fmtCores`, scale text in `renderMetrics` |
| `internal/web` | `assets/index.html` | `#load-scale` element |
| `internal/web` | `assets/style.css` | rules above |

## Signatures (for the Dev's skeleton)

No Go API. Private script functions only: `renderBadge(el, level)` and `fmtCores(n)` in `app.js`, described in
*Approach*; the skeleton adds the `#load-scale` element and empty function bodies.

## Test files

- `internal/web/okmarker_test.go` (new), `internal/web/gaugescale_test.go` (new). `canvasAccessibility` of
  `sparkcaption_test.go` reads any selector and is reused as is.

Existing tests: `alerts_test.go` `TestAppJS_RenderAlertsSkipsOKStates` asserts `computeAlertLevels` skips `ok` for
badges — adapted by the Tester to assert the skip for the banner's `metricLevels` only. Kept unchanged, inputs
checked: `percore_test.go` 657-680 (enabled report with no states → still all hidden), `look_test.go` Console and
Berry badge wants, `palette_test.go` badge colour rules (warn/crit only).

`palette_test.go` `TestStyleCSS_ConsoleColourRule_AC3` (990-1051) is adapted by the Tester: `greenOutsideDot` and
`checkOnlyPiholeGreen` allow `--ok`/`--ok-ink` in a rule whose every selector is the Pi-hole dot (`#pihole-status`)
or the marker square (`.alert-badge.metric-ok::before`), as amended 0043 says; the subtest name and the doc comments
say "the only green is the Pi-hole status dot and the OK marker square". The fixture subtest still reports the green
text rule, and a further fixture case reports green on another badge selector (`.alert-badge::before` background,
`.alert-badge.metric-ok` color).

Files no unit test can cover: none.

## Areas

- `docs/areas/dashboard.md` (3816 words, +150): *Alerts* — the `ok` badge, its conditions, the five cards, Load
  Average none, hidden from assistive technology; *Rendering* — the scale line, text, empty before a snapshot.
- `docs/areas/dashboard-look.md` (2655 words, +110): *Look* — marker and scale line appearance in Console and Console
  Color, hidden in Clear and Berry; the Console colour list (line 98-99) and the header-dot sentence (line 150) name
  the marker square as a green status dot.

## Documentation updates

Written once the code is green, against that code:
- Dev: `docs/areas/dashboard.md` and `docs/areas/dashboard-look.md` as in *Areas*; *Related decisions* of
  `dashboard.md` gets [0056](../../docs/decisions/0056-ok-marker-renders-alert-badge-level-ok.md).
- Dev: `README.md` feature list, line 72 — Console mentions the `OK` marker and the load scale (one clause). The
  screenshots `docs/dashboard-console*.png` are not regenerated (out of scope).
- Tester: `docs/UNIT_TESTS.md` item 3 — add the OK marker and scale line (issue #224) and `okmarker_test.go`,
  `gaugescale_test.go` to the list of browser-tier guards (+20 words).
- Release notes come from the PR label (`enhancement`); no changelog file exists.

## Architecture check

No guarantee of `.squad/project.md` or `docs/ARCHITECTURE.md` is touched: no API, configuration or request change;
one DOM; text by `textContent`; alert semantics unchanged. No `ARCHITECTURE.md` update.

## Security considerations

- [x] No limits: no parsed input is added; the alerts report is read as today.
- [x] None: no exception reaches a user-visible message; the new texts are fixed strings and a number.

## Decision records

- `docs/decisions/0056-ok-marker-renders-alert-badge-level-ok.md` (Proposed).
- `docs/decisions/0043-console-colour-only-for-warn-and-crit.md` amended in place (unreleased, fact 13): the marker
  square joins the green status dots.

## Challenge

- MAJOR (tests): `palette_test.go` `TestStyleCSS_ConsoleColourRule_AC3`, subtest "AC3 the only green is the Pi-hole
  status dot", reports every Console-scoped `var(--ok)` outside `#pihole-status`, so the planned
  `.alert-badge.metric-ok::before { background: var(--ok) }` fails it and AC12 cannot hold — accepted, checked
  (`greenOutsideDot` 1025-1040). *Test files* and task 2 now have the Tester adapt the check to allow exactly the
  Pi-hole dot and the marker square, with the subtest's name and comments, keeping the green-text fixture and adding
  one for green on another badge selector.

## Out of scope / follow-ups

- Regenerating the README screenshots of Console and Console Color.
- An alert state for the load average.
