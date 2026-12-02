# Spec: Per-core CPU usage as meters

Source: Issue #221
Status: Draft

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
  usage per core" whose items read the label and the value; the bars are not announced.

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
- N4: No horizontal scrolling and no clipped label or value at any supported card width (one-, two- and three-column
  page layout) for 2, 4, 8 and 16 cores, in light and dark mode of every theme.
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
  `cpu_warn_percent`, with "greater than or equal" as for the overall CPU value; the bar fill takes the level's fill
  color of the active theme (S3, E5, E8).
- AC5: The value text of a meter at `ok` uses the primary text color; at `warn` / `crit` it uses the ink color of the
  level, in every theme (S3).
- AC6: In Clear the meters form a grid of label/value rows with a 4 px bar, in Console one row per core with a
  segmented bar, in Berry vertical bars beside the CPU value, each as the issue's section 4 specifies; each rendering
  applies only while its theme is active (S4).
- AC7: For 2, 4, 8 and 16 cores, at one-, two- and three-column page layouts, no meter label or value is clipped and
  the card does not scroll horizontally, in every theme and mode; the sparkline keeps its full width below the meters
  (E7, N4).
- AC8: The per-core container is a list with the accessible name "CPU usage per core"; the label and value of each
  meter are text; the bars are hidden from assistive technology (S5, N5).
- AC9: Per-core values never create or change an alert badge or the alert banner (S3).
- AC10: The meters are built without `innerHTML`, the page gains no inline style, the id `cpu-per-core` stays and the
  page script has no theme-specific branch for the meters (N1, N2, N3).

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

## Challenge notes

Devil's Advocate, mode `spec`: specs/feature-221-per-core-meters/spec.md (issue #221)

I found no major objections. The spec matches the issue, and I checked its factual claims against the code:
- **Stale line:** the text is written only when `per_core_percent?.length` is non-zero (`/home/user/PiMonitor/internal/web/assets/app.js:322-324`), so it does go stale.
- **E1:** a missing value on the first tick and on an unparsable read is documented in `/home/user/PiMonitor/docs/areas/metrics.md:45-52`.
- **E4:** the server clamps to 0–100, in the same document at line 42.
- **E5:** the overall value is levelled on the unrounded value (`app.js:320-321`).
- **E6:** a line without a previous sample is dropped (`/home/user/PiMonitor/internal/collector/cpu.go:135-149`).
- **E8:** the built-in default thresholds exist (`app.js:10`).
- **Themes:** all three exist in `/home/user/PiMonitor/internal/web/assets/style.css`.
- **References:** `cpu-per-core` is used only in `app.js` and `index.html:67`.

Minor objections, each written as an instruction for the Lead:

1. **minor — one fill mechanism for horizontal and vertical bars.** Add to N3/AC10 that the page script sets one fill value that no theme depends on, for example a CSS custom property set with `style.setProperty`. Each theme's stylesheet then turns it into a width (Clear, Console) or a height filling from the bottom (Berry). Why: the existing bars set `style.width` (`app.js:1122`, `1153`, `1386`). Copying that would leave Berry's vertical bars impossible without a theme branch in `app.js`, which AC10 forbids.

2. **minor — use the `--ok-fill` token.** State in AC4 that the `ok` fill of a meter is `--ok-fill`, not `--ok`. Why: `--ok` is green in Console too (`style.css:176`). Only `--ok-fill` carries Console's text colour (`style.css:206` vs Clear `:42`, Berry `:366`). The generic `.bar-fill` uses `var(--ok)` (`style.css:930`), and Console overrides that only for `.bar-fill` (`style.css:1700-1704`). A meter fill that copies the `.bar-fill` rule would be green in Console, against issue section 2.

3. **minor — same accessible text in every theme.** Add to S5/AC8 that each item reads the same in every theme, for example "C0 13%". Berry shows the value without a percent sign (issue section 4), so the percent sign may only be hidden visually there. Why: if Berry hides it with `display:none`, or Clear adds it through CSS `content`, screen-reader output differs between themes. The spec's single list name and one DOM imply it should not.

4. **minor — explicit `role="list"`.** If the container is a `<ul>` styled with `list-style: none`, AC8 should require `role="list"` on it as well. Why: Safari/VoiceOver drops list semantics from unstyled lists, so S5 would fail in Safari.

5. **minor — README screenshots.** Add the README screenshots to the spec's documentation list (*Area documents*). Why: the issue's *Documentation* section asks for a screenshot refresh, and the spec leaves it out. `/home/user/PiMonitor/README.md:8,12,13,17,18` show the dashboard in all three themes (`docs/dashboard.png`, `docs/dashboard-console-*.png`, `docs/dashboard-berry-*.png`).

6. **minor — carry over the issue's testing notes.** Copy them into the spec:
   - Static Go tests over the assets cover AC8 and AC10, plus the level and empty/one-core logic (AC2, AC4).
   - The Reviewer checks AC7 in the running dashboard.
   - The plan names how 2, 4, 8 and 16 cores are simulated.

   Why: `internal/web` tests scan the embedded files and run no JavaScript (e.g. `/home/user/PiMonitor/internal/web/thresholds_test.go:22-57`). AC1's clamping and AC3's reuse can only be checked by reading the source or in the browser, and the spec should say which.

7. **minor — trim AC7/N4.** Drop "and mode" from AC7/N4, or limit the light/dark check to colour (AC4/AC5). Why: the dark-mode blocks change only colour tokens (`style.css:58-151`, `218-311`, `378-471`), not sizes. Including mode doubles the Reviewer's manual matrix to 72 combinations with no layout difference to find.
