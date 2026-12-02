# Spec: Per-core CPU usage as meters

Source: Issue #221
Status: Approved by Lead

## Problem

The CPU Usage card shows the usage of each core as one muted text line (`C0: 13%  C1: 16%  C2: 30%  C3: 23%`). A
user looking at the dashboard cannot see at a glance which core is busy: a core at 100 % looks like one at 3 %, the
line wraps arbitrarily on narrow cards and with many cores, and it ignores the CPU thresholds that color every other
value of the card. The line also goes stale: it is written only while the snapshot carries per-core values, so after a
poll without them (a failed `/proc/stat` read) it keeps showing the last values instead of disappearing.

The binding specification is the issue text (sections 1 to 5, *Constraints*); this spec restates only what the
criteria need and links the rest. The mockups in `docs/design/v1.5.0/` illustrate it. Clear, Console and Berry all
exist in `style.css` today, so this feature delivers all three renderings.

## Scenarios

- S1: Given a Pi reporting four per-core values in `cpu.per_core_percent` of `GET /api/v1/metrics`, when the
  dashboard polls, then the CPU Usage card shows, below the `4 cores · <model>` line and above the sparkline, a list
  of four meters in core order, each with the label `C0` … `C3`, the value rounded to a whole number and a bar filled
  to that value.
- S2: Given the meters are shown, when the next poll reports the same number of cores, then the same meters stay in
  place and only their values, bar extents and colors change; the bars move with the same transition as the other
  bars of the page, without the list flickering.
- S3: Given CPU thresholds of 80 % (warn) and 90 % (crit), when one core reports 95 %, one 85 % and two 20 %, then
  the first meter's bar and value are in the `crit` color, the second's in the `warn` color, and the other two bars in
  the theme's `ok` fill with their values in the normal text color. No alert badge or banner appears because of it.
- S4: Given the theme Clear, Console or Berry is active, when the meters are shown, then they take that theme's
  layout — Clear a grid of label/value rows over thin rounded bars, Console one row per core with a segmented bar,
  Berry vertical bars beside the big CPU value — as specified in the issue's section 4 (sizes, gaps, column rules);
  switching the theme switches the layout at once, without a reload.
- S5: Given a screen reader user on the CPU Usage card, when they reach the meters, then they hear a list named "CPU
  usage per core" whose items read the label and the value with its percent sign (`C0 13%`) in every theme — also in
  Berry, which hides the percent sign only visually; the bars are not announced.

## Errors and edge cases

- E1: `cpu.per_core_percent` is missing (first tick after start, a failed reading) or empty: the meter container is
  empty and takes no vertical space — also when the previous poll had shown meters.
- E2: Exactly one value (Pi Zero, Pi 1): the single meter would repeat the overall value shown above it, so the
  container stays empty, as in E1.
- E3: The number of values changes between polls (a core taken offline or brought back, a reading that recovers):
  the list is rebuilt with the new count, from E1/E2 to meters and back.
- E4: A value outside 0 … 100 (not produced by today's server, which clamps): the bar is clamped to 0 … 100 %; the
  text shows the rounded value as received.
- E5: A value just below a threshold that rounds up to it (79.6 % with warn at 80 reads `80`) keeps the level of the
  unrounded value, as the overall CPU value does.
- E6: The labels are the zero-based positions in `per_core_percent`, as today; when the kernel lists no line for an
  offline core, the positions after it do not match the kernel's CPU numbers.
- E7: Many cores (8, 16 and more): the meters wrap into further rows or columns of the theme's layout (Console: two
  columns above eight cores; Berry: the block moves below the value); nothing is capped or summarised (open question 2).
- E8: `GET /api/v1/config` not answered yet: the meters are colored against the dashboard's built-in default
  thresholds, as the overall value is.

## Non-functional requirements

- N1: No API, configuration or polling change; the meters use only `cpu.per_core_percent` of the existing metrics
  poll and the existing CPU thresholds.
- N2: The page stays within the Content-Security-Policy `style-src 'self'; script-src 'self'`: no inline style or
  script in the page, bar extents set through the CSSOM, and no non-empty `innerHTML` in the page script.
- N3: The element id `cpu-per-core` stays; one DOM for all themes, the theme renderings come from the stylesheet only.
  The page script sets one fill value per meter that no theme depends on; each theme's stylesheet turns it into a
  width (Clear, Console) or a height filled from the bottom (Berry).
- N4: No horizontal scrolling and no clipped label or value at any supported card width (one-, two- and three-column
  page layout) for 2, 4, 8 and 16 cores, in every theme (the dark palettes change colors only, not sizes).
- N5: Values use tabular numerals, so the meters do not jitter between polls; the colors keep the 4.5:1 text contrast
  the palettes already guarantee.

## Acceptance criteria

- AC1: With `per_core_percent` holding two or more values, the CPU Usage card shows one meter per value in core
  order, between the cores/model line and the sparkline, each with the label `C<index>`, the value rounded to a whole
  number and a bar whose extent equals the value clamped to 0 … 100 % (S1, E4, E6).
- AC2: On every poll where `per_core_percent` is missing, empty or holds exactly one value, the per-core container is
  empty and takes no vertical space, whatever the previous poll showed (E1, E2).
- AC3: Between two polls with the same number of values the meter elements are reused and only their values, fill
  extents and levels change; when the number changes, the list is rebuilt to the new count (S2, E3).
- AC4: Each meter is colored `crit` / `warn` / `ok` by its own unrounded value against `cpu_crit_percent` /
  `cpu_warn_percent`, with "greater than or equal" as for the overall CPU value; the bar fill is `--ok-fill`, `--warn`
  or `--crit` of the active theme (S3, E5, E8).
- AC5: The value text of a meter at `ok` uses the primary text color; at `warn` / `crit` it uses the ink color of the
  level, in every theme (S3).
- AC6: In Clear the meters form a grid of label/value rows with a 4 px bar, in Console one row per core with a
  segmented bar, in Berry vertical bars beside the CPU value, each as the issue's section 4 specifies; each rendering
  applies only while its theme is active (S4).
- AC7: For 2, 4, 8 and 16 cores, at one-, two- and three-column page layouts, no meter label or value is clipped and
  the card does not scroll horizontally, in every theme; the sparkline keeps its full width below the meters
  (E7, N4).
- AC8: The per-core container is a list with an explicit list role and the accessible name "CPU usage per core";
  the label and the value with its percent sign are text in the DOM of every theme, hidden from view only visually
  where a theme does not show them; the bars are hidden from assistive technology (S5, N5).
- AC9: Per-core values never create or change an alert badge or the alert banner (S3).
- AC10: The meters are built without `innerHTML`, the page gains no inline style, the id `cpu-per-core` stays, the
  page script sets one theme-independent fill value per meter and has no theme-specific branch for the meters (N1,
  N2, N3).

Tests over the embedded assets check the markup, the page script and the stylesheet rules (AC1 to AC6, AC8 to AC10);
the rendering itself (AC6 visually, AC7, the reading of S5) is checked by the Reviewer in the running dashboard at
2, 4, 8 and 16 simulated cores, as the plan says.

## Out of scope

- Per-core history, per-core sparklines or a per-core detail view.
- Per-core alerts.
- Core frequency, temperature per core or other new metrics.
- Labels that follow the kernel's CPU numbers instead of positions (E6 keeps today's labels).

## Open questions

- Open question 1 of the issue — one core: hide the meter or show a single meter? Answered: hide it (the issue's
  proposal, already in its AC2). With one core the aggregate `cpu` line of `/proc/stat` and `cpu0` count the same
  time, so the meter would only repeat the overall value directly above it, at lower precision.
- Open question 2 of the issue — cap or summarise a very large core count (more than 32)? Answered: wrapping is
  enough, no cap. Every Raspberry Pi has at most four cores, so a large count only occurs off the target hardware; a
  cap or summary would hide the one busy core the feature is meant to show; the layouts of section 4 already wrap
  (Clear's auto-fill grid, Console's two columns, Berry's wrapping rows), and the list is rebuilt only when the count
  changes, so a large count costs no work per poll beyond updating its values. The card grows taller, which is
  accepted; AC7 verifies up to 16 cores. The Product Manager may still choose a cap at spec approval.

## Area documents

- `docs/areas/dashboard.md`, *Rendering*: the CPU Usage card shows a list of per-core meters (label `C<index>`,
  whole-number value, bar clamped to 0 … 100 %) for two or more values, nothing for none or one; the list is kept
  between polls and rebuilt only when the count changes; its accessible name and the hidden bars.
- `docs/areas/dashboard.md`, *Value coloring*: each core is colored against the CPU thresholds like the overall value;
  the value text is colored only at `warn` / `crit`; independent of alerts.
- `docs/areas/dashboard.md`, *Look*: the three theme renderings of the meters (grid, segmented rows, vertical bars)
  and their wrapping rules.
- Outside `docs/areas/`: the README screenshots that show the CPU Usage card (`docs/dashboard.png`,
  `docs/dashboard-console-*.png`, `docs/dashboard-berry-*.png`) are refreshed, as the issue's *Documentation* asks.

## Challenge

Devil's Advocate, spec challenge: no major objection, seven minor ones, all accepted.

1. One fill mechanism for horizontal and vertical bars — accepted: N3 and AC10 require one theme-independent fill value;
   the plan sets it as a custom property ([0046](../../docs/decisions/0046-meter-fill-as-custom-property.md)).
2. `--ok-fill` for the `ok` fill — accepted: AC4 names `--ok-fill`, `--warn` and `--crit` (Clear's and Berry's
   `--ok-fill` equal their `--ok`, Console's is its `--text`, `style.css` lines 42, 206, 366).
3. Same accessible text in every theme — accepted: S5 and AC8 require `C0 13%` in every theme, Berry hiding the percent
   sign only visually.
4. Explicit list role — accepted in AC8.
5. README screenshots — accepted under *Area documents*.
6. Testing notes — accepted as the paragraph after the criteria; the tests themselves are named in the plan.
7. "and mode" in AC7/N4 — accepted: dropped; the dark palette blocks change color tokens only, and the colors are
   covered by AC4/AC5 and the existing contrast test.
