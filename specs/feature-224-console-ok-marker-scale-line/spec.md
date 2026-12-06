# Spec: Console theme: OK marker on alert-capable cards and a scale line under the load gauges

Source: Issue #224
Status: Approved by Lead

## Problem

The Console theme draws every value in the normal range in the text colour and uses colour only for `warn` and `crit`
([0043](../../docs/decisions/0043-console-colour-only-for-warn-and-crit.md)). A Console user therefore cannot tell
from a card heading whether its alert state is evaluated and fine or simply not shown, and the uncoloured load gauges
give no hint what a full gauge means. Issue #224 (binding text, parts A and B) asks for an "OK" marker in the heading
of alert-capable cards and a scale line under the load gauges, both visible in Console only.

Checked against `main` (59be4dd): the badges `#badge-cpu`, `#badge-temperature`, `#badge-memory`, `#badge-disks`
exist and `renderAlerts` in `app.js` lights them only for `warn`/`crit`; the gauges use `lastCPUCount` as their
maximum; a failed alerts poll leaves badges as they were. Two points differ from the issue's text:

- The issue says the four cards above are "the cards that have alert states today". The openHAB card also has one:
  `#badge-openhab` shows the worst of `openhab_down`, `openhab_rss_percent` and `openhab_things_offline`
  (`ALERT_BADGE_IDS` in `app.js`; `docs/areas/dashboard.md`, *Alerts*). It gets the marker too (open question 3).
- Since the issue was written the theme Console Color (`console-color`) was added; it takes every Console rule
  through the id prefix ([0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md)). Its mockup
  (`docs/design/v1.5.0/theme-d-console-color-*.png`) shows neither marker nor scale line; it gets both, as Console
  does (open question 4).

## Scenarios

"Console" below means the Console theme and its variant Console Color (open question 4); "the marker cards" are
CPU Usage, Temperature, Memory & Swap, Filesystems and openHAB (open question 3).

- S1: Given Console, alerting enabled and an alerts report in which every state of a marker card is `ok`, when the
  report is rendered, then that card's heading shows a small green square and `OK` at its right end (before the
  chevron of a clickable card).
- S2: Given any theme and a report in which a marker card has a `warn` or `crit` state, then the card shows the
  existing badge with its worst level and no `OK` marker, as today; when the state returns to `ok`, the badge gives
  way to the marker in Console on that poll.
- S3: Given Console and a card whose value is coloured `warn` or `crit` while its alert has not fired (debounce),
  then the marker still reads `OK`.
- S4: Given Clear or Berry, then no card shows an `OK` marker, whatever the report says.
- S5: Given Console and a snapshot, then one line below the three load gauges reads `SCALE 0 – 4 · 4 CORES`
  (uppercase by CSS; text `Scale 0 – 4 · 4 cores`) for four cores, `Scale 0 – 1 · 1 core` for one; a later snapshot
  with another core count updates it.
- S6: Given Clear or Berry, then no scale line is displayed or announced.
- S7: In every theme, a screen reader announces a marker card's heading with its alert level for `warn` and `crit`
  only, as today (the ` — alert: <level>` suffix of a heading button; the badge text in the plain headings of
  Filesystems and openHAB), and never with `ok` or `OK`: the marker is visual only.

## Errors and edge cases

- E1: Alerting disabled (`enabled: false`) — no marker, no badge, no banner.
- E2: Before the first alerts report has arrived — no marker.
- E3: A marker card none of whose metrics is in the report (no thermal zone, so no `temperature` state; openHAB not
  detected) — no marker on that card. A card with some of its metrics present (Memory & Swap without a `swap` state)
  takes the level of the states present.
- E4: An alerts poll fails (network error, `401`, `5xx`) — markers and badges stay exactly as before the poll.
- E5: The Load Average card never shows a marker, in any theme and with any report (open question 1).
- E6: Before the first snapshot the core count is unknown — the scale line is empty, not `Scale 0 – 1 · 1 core`,
  since a missing source never yields a fabricated reading (`AGENTS.md`, *Code style*).
- E7: Theme switched at runtime — marker and scale line appear or disappear with the theme without waiting for a
  poll (CSS only).

## Non-functional requirements

- N1: No API, configuration or request change; no new poll.
- N2: CSP `style-src 'self'; script-src 'self'` holds: no inline style, no non-empty `innerHTML`; text via
  `textContent`.
- N3: One DOM for all themes; per-theme visibility from CSS only, no theme branch in `app.js`; hidden means
  `display: none`.
- N4: Alert semantics unchanged: when an alert fires or clears, the banner, and the `warn`/`crit` badges behave as
  before in every theme.
- N5: Console appearance as issue #224 states it: marker — 6 × 6 px square in `--ok`, 6 px gap, `OK` mono 11 px
  uppercase, letter-spacing 0.08em, `--muted`, no border or background; scale line — centred, mono 11 px uppercase,
  letter-spacing 0.06em, `--muted`, 10 px below the gauges, 1 px dashed `--border` line above with 8 px padding.

## Acceptance criteria

The issue's AC1–AC12; AC1 and AC8 extended by the answers to open questions 3 and 4, AC13 added for E6.

- AC1: In Console and Console Color, with alerting enabled and an alerts report received, each of the cards CPU
  Usage, Temperature, Memory & Swap, Filesystems and openHAB whose alert level is `ok` shows the `OK` marker in its
  heading (S1, N5).
- AC2: A card whose alert level is `warn` or `crit` shows the existing badge with that level and no `OK` marker, in
  every theme (S2, N4).
- AC3: With alerting disabled, or before the first alerts report, no card shows a marker (E1, E2).
- AC4: A card none of whose metrics is in the alerts report shows no marker (E3).
- AC5: After a failed alerts poll, markers and badges are exactly as before the poll (E4).
- AC6: The marker follows the alert state only: a value coloured `warn` or `crit` whose alert has not fired does not
  remove or change the `OK` marker (S3).
- AC7: The Load Average card never shows a marker (E5).
- AC8: In Clear and Berry no `OK` marker is visible under any condition; in Console Color it is shown as in Console
  (S4, E7).
- AC9: The accessible name of every marker card's heading — the button's `aria-label`, or the plain `<h2>` of
  Filesystems and openHAB — contains no `ok`/`OK` text and is identical in all themes for the same report apart from
  letter case, which each theme's `text-transform` sets as before this feature; `warn`
  and `crit` are announced as today (S7).
- AC10: Below the load gauges Console and Console Color show `Scale 0 – <n> · <n> cores` with the core count the gauges use as their
  maximum, singular `1 core`; the line is updated when the count changes (S5, N5).
- AC11: In Clear and Berry the scale line is not displayed and not exposed to assistive technology (S6, N3, E7).
- AC12: No inline style and no non-empty `innerHTML` is added; the existing tests under `internal/web`, among them
  `alerts_test.go`, pass (N1, N2, N3).
- AC13: Before the first snapshot the scale line holds no text (E6).

## Out of scope

- An alert state for the load average (an alert engine and API change).
- The marker or scale line in Clear or Berry.
- Any change to the banner.

## Open questions

1. Load Average: no marker, or one derived from value colouring? Answered: no marker (issue #224, part A section 2):
   load has no alert state, so a marker would claim an evaluation that never happened.
2. Scale line in Console only, or in all themes? Answered: Console only (issue #224, part B section 2), Console Color included (question 4).
3. Does the openHAB card, which has an alert badge (`#badge-openhab`) the issue does not mention, also get the `OK`
   marker? Answered: yes, under the same rules as the other alert-capable cards (Product Manager); its states are
   absent while no openHAB is detected (`docs/API.md`, `GET /api/v1/alerts`), so E3 covers an openHAB-less Pi.
4. Console Color: both additions as in Console, or neither? Answered: both, as in Console (Product Manager), in line
   with [0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md); its mockup, which shows neither, is
   not followed here.

## Area documents

- `docs/areas/dashboard.md`, *Alerts*: in Console and Console Color an alert-capable card with level
  `ok` shows the `OK` marker; the conditions of AC1, AC3–AC7; the marker cards; no accessible-name suffix for `ok`.
  *Rendering*: the scale line under the load gauges, its text, the empty state before a snapshot, shown only in
  Console and Console Color.
- `docs/areas/dashboard-look.md`, *Look*: the Console and Console Color appearance of marker and scale line (N5) and that Clear and
  Berry hide both.
- `docs/areas/dashboard-look.md`, Console colour rule (today: green only as the Pi-hole and header status dots) and
  the line on `ok` staying green: the `OK` marker's square is added as a third green status dot.
- [0043](../../docs/decisions/0043-console-colour-only-for-warn-and-crit.md) (unreleased: in no tag of `origin`),
  amended in place by the Lead at plan: its decision lists the marker's square among the green dots.
- Decision record (Lead, at plan): the `OK` marker is the `ok` rendering of the alert badge, not of value colouring;
  Load Average gets none.

## Challenge

- MAJOR 1 (AC9/S7 cover heading buttons only; Filesystems and openHAB have plain `<h2>` headings whose badge text is
  read, so a shown `OK` would be read in Console and not in Clear) — accepted, checked: `index.html` lines 127 and
  137 have no heading button, and `updateBadgeAccessibleLabel` returns without a `button[aria-label]`. S7 and AC9
  now cover every marker card's heading: the `ok` marker is kept out of the accessibility tree in every theme, so no
  heading's accessible name carries `ok`/`OK` and none depends on the theme; `warn`/`crit` are read as today. How it
  is kept out is the plan's.
- MINOR 2 (0043 and `dashboard-look.md` allow green only for the Pi-hole and header status dots) — accepted: 0043 is
  unreleased, so the Lead amends it in place at plan, and `dashboard-look.md` is updated in the same pull request;
  both are listed under *Area documents*.

## Amendments

| Criterion | Change | Reason | Step | Decided by |
|---|---|---|---|---|
| AC9 | "identical in all themes" now allows a difference in letter case only | Chromium puts each theme's `text-transform` into the accessible name (Clear and Console uppercase the plain headings, Berry does not); this predates #224 and is not caused by the marker, which the criterion is about | 8 (review round 1) | Lead |
