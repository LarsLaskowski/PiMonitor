# Spec: Theme Berry (light and dark)

Source: Issue #220
Status: Approved by Lead

## Problem

The dashboard offers two themes, Clear (the default) and Console ([Dashboard, Theme](../../docs/areas/dashboard.md#theme)).
A user who wants a softer, more spacious look with large numerals and one accent colour has no such choice. Issue #220
asks for a third theme, Berry, in a light and a dark mode; its *Specification* sections 1 to 12 are the binding look
(the mockups in `docs/design/v1.5.0/theme-c-berry-*.png` only illustrate it). This spec refers to those sections as
"#220 §n" instead of repeating their values.

Checked against the code (main at `a49c7df`): the registry is `PIMONITOR_THEMES` in `theme-init.js` (Clear, Console);
the canvas renderers read declared custom properties through `themeColor`/`themeNumber`/`themeKeyword`; the gauge
draws only a half circle (`gauge.js`), the sparkline end dot is fixed at 8 px with a 3 px ring (`chart.js`), Clear and
Console have no `--card-border` token (cards and header buttons use `--border`), number and unit of a metric value are
already separate elements (`.metric-number`, `.metric-unit`), and a theme switch or mode switch already redraws all
canvases (`repaintCanvases` in `app.js`).

## Scenarios

- S1: Given the Customize dialog is open, when the user picks "Berry" in the Theme group, then the page takes the Berry
  look at once in the current mode, the load gauges turn into rings and the sparklines are redrawn, with no reload; the
  dialog stays open and the choice is stored.
- S2: Given Berry is stored, when the user opens the dashboard, then the page is painted in Berry from the first paint
  (in the stored or the operating system's mode).
- S3: Given Berry is active in light mode, then cards are white, borderless with a soft shadow and 22 px corners on a
  pale page; in dark mode they have a hairline border and no shadow (#220 §1, §5).
- S4: Given Berry is active, then the logo, every card's icon chip, the sparklines and the detail chart, links, the
  updates button, the primary dialog buttons and the focus rings are raspberry (`--accent`), while values, bar fills
  and gauge arcs keep the green/amber/red of their level exactly as in Clear (#220 §1, §6, §8).
- S5: Given Berry is active, then card titles read as written ("CPU Usage", "Load Average", …), not in capitals; an
  alert badge reads "Warn" or "Crit", and a stale badge reads as written ("cache may be outdated") (#220 §5, §12).
- S6: Given Berry is active, then each load average is a full ring with its value centred inside and its label below;
  the coloured arc starts at 12 o'clock and runs clockwise to `value / cores` of a full turn (#220 §10).
- S7: Given Berry is active and updates are available, then the Updates card shows the count on the left and an accent
  pill "Show all N updates" on the right of the count's row, with the "Checked …" line and, when shown, the stale badge
  below the count on the left; the Pi-hole section below is an inset tile with its status as a pill (#220 §7).
- S8: Given Berry is active, then each network interface is an inset tile with the download arrow in the accent colour
  and the upload arrow muted (#220 §11).
- S9: Given Berry is active, when the user switches the mode, or switches to Clear or Console, then the page restyles
  and every canvas (sparklines, gauges between ring and half circle, the openHAB chart) is redrawn at once; Clear and
  Console look exactly as before this feature.

## Errors and edge cases

- E1: A load value of 0 draws the empty ring track only, no arc and no dot from the round caps; a value at or above
  the core count draws a closed ring (#220 §10).
- E2: A gauge narrower than 88 px (two columns near 721 px viewport width, one column on a phone) draws a smaller
  ring that fits its width; no part of ring or caps is clipped and the value stays centred.
- E3: With fewer than two points a sparkline or the detail chart draws nothing (as in every theme); the 10 px end dot
  with its ring is never clipped at the canvas edges.
- E4: Without the updates button (no updates, check failed, not checked yet) the count, its long text ("Not checked
  yet", "Check failed") and the "Checked …" line take the whole row; on a narrow card the button wraps below the count.
- E5: The Pi-hole section hidden (no Pi-hole) leaves no empty tile; a stale badge inside the tile stays readable.
- E6: A font without weights 650 or 750 is drawn with the nearest available weight; no font file is loaded.
- E7: A declared Berry drawing property that a browser cannot read (empty, out of range, unknown word) falls back to
  Clear's drawing for that property, as for every theme ([Dashboard, Look](../../docs/areas/dashboard.md#look)).
- E8: A stored theme value other than a registered id (`Berry`, `berry ` …) still means Clear and stays in storage.

## Non-functional requirements

- N1: No inline style or script (CSP `style-src 'self'; script-src 'self'`), no external resource or web font, no
  non-empty `innerHTML` in `app.js`, no Berry-specific markup in `index.html` and no Berry-specific branch of HTML
  rendering in `app.js`; card structure, ids, layout mechanics and breakpoints unchanged; no API change.
- N2: Berry is CSS rules scoped to `data-style="berry"` plus declared canvas drawing properties; the ring is a drawing
  mode of `gauge.js` chosen by a declared property, not a second widget.
- N3: Contrast in both modes: text at least 4.5:1 against the background it is drawn on — including `--on-accent`
  on `--accent`, `--accent` on `--card-bg` and `--bg`, and status text on its tinted pill or banner; graphical
  elements (fills, arcs, icons) at least 3:1 against `--card-bg`. Computed from the issue's values with Berry's light
  `--ok-ink` `#166534` (Q1): every pair passes; the light `ok` ink pairs are 7.13:1 on `--card-bg`, 6.36:1 on `--bg`,
  5.97:1 on its pill tint over `--card-bg`, 5.38:1 over `--bg` and 5.50:1 on its banner tint over `--bg`.
- N4: Choosing or leaving Berry changes only the appearance: no data, storage key, interval or behaviour changes.

## Acceptance criteria

- AC1: The registry holds a third theme with id `berry` and display name "Berry"; it is a radio option of the Theme
  group of the Customize dialog and a stored `berry` is applied before first paint (S1, S2, E8).
- AC2: Berry has a light block, an explicit dark block and an OS dark block that declare exactly Clear's token set,
  with the values of #220 §1 except two: the light `--ok-ink` is `#166534` (Q1) and the dark `--shadow` is
  `0 0 0 transparent` (Q2); every `--accent-<card>` equal to the mode's `--accent`,
  `--ok-fill` equal to `--ok`, and the two dark blocks identical. All nine palette blocks gain four tokens, with values
  in Clear and Console that keep their look: `--card-border` (their `--border`), `--pill-tint` (`20%`, their badge
  tint), the gauge shape word `--gauge-shape` (`half`) and the sparkline dot diameter `--spark-dot-size` (`8`); the
  last two are read through the drawing readers with Clear's value in `DRAWING_FALLBACKS` (S3, E7).
- AC3: While Berry is active the logo, all card icon chips (32 px circles, #220 §5), sparklines, links, the updates
  button and the primary dialog buttons use `--accent`; no per-card colour of Clear appears (S4).
- AC4: Values, bar fills and gauge arcs take the status colour by level exactly as in Clear; the accent is never the
  colour of a value, a bar fill or a gauge arc (S4).
- AC5: Cards have a 22 px radius; in light mode a shadow and no visible border, in dark mode a 1 px hairline border
  and no visible shadow (S3).
- AC6: Card titles are not uppercase and keep their spelling (S5).
- AC7: Each load gauge is a full ring of 88 px outer diameter (smaller only where the gauge is narrower), a 9 px
  stroke with round caps on a `--track` track, with the value centred inside it horizontally and vertically and the
  label below; the arc starts at 12 o'clock, runs clockwise in proportion to `value / max` clamped to a full turn,
  draws nothing at 0, a closed ring at or above max, and is not clipped at any column width (S6, E1, E2).
- AC8: Sparklines and the detail chart are drawn with a 2.5 px accent line with round joins, a gradient fill from the
  accent at 26 % (light) / 30 % (dark) to transparent and a 10 px end dot with a 3 px `--card-bg` ring that is not
  clipped, the plot inset being the dot's radius plus the ring (7 px in Clear and Console as today); with fewer than
  two points nothing is drawn; an unreadable Berry drawing property falls back to Clear's
  value (S1, E3, E7).
- AC9: The updates button is an accent pill at least 44 px high, on the right of the count's row on a wide card and
  below the count on a narrow one, the "Checked …" line and the stale badge below the count on the left; the Pi-hole
  section and each network interface row are inset tiles on `--bg` without divider lines (S7, S8, E4, E5).
- AC10: Switching between Berry and another theme, and between light and dark while Berry is active, restyles the page
  and redraws every canvas widget, including the change between half circle and ring, without a reload (S1, S9).
- AC11: In both modes `--text`, `--muted`, `--accent` and the three ink tokens reach 4.5:1 on `--card-bg`; `--text`,
  `--muted` and `--accent` on `--bg`; `--on-accent` on `--accent`; and each status ink on its own pill tint (16 % light,
  18 % dark) over `--card-bg` and over `--bg` and on its banner tint (14 %) over `--bg`, with the light `--ok-ink`
  `#166534` of AC2 (N3, Q1).
- AC12: With Clear or Console active the page looks and behaves exactly as before this feature (S9).
- AC13: No inline style or script is added, `app.js` assigns no non-empty `innerHTML`, there is no Berry-specific
  markup or HTML-rendering branch, and the existing tests under `internal/web` pass (N1, N2, N4).
- AC14: The rest of the Berry look is declared as #220 §2–§12 state, in rules scoped to Berry: header (logo circle,
  title, 44 px round buttons, page padding), alert banner with its icon circle, card padding, gaps and headings,
  metric value and unit sizes (unit in the value's colour, 4 px apart, no space), sub lines, key/value rows, bar
  sizes and label weights, network arrows, badges as pills — an alert badge's level with a capital first letter (Q3),
  a stale badge as written —, dialogs (22 px radius, accent primary pills, `--bg` secondary pills, round inputs) and footer; weights
  650 and 750 are requested from the system font stack and no font file is loaded (S3–S8, E6).

## Out of scope

- The per-core columns (#221), the "Last 5 min · min/max" sparkline caption (#222) and the header status dot (#223)
  visible in the mockups.
- Any new data or behaviour; a change to the openHAB memory chart's drawing (it only takes Berry's `--accent` and
  `--muted` through the tokens).
- A Berry favicon: the favicon is a fixed data URL in `index.html` and stays as it is.

## Open questions

- Q1: The Pi-hole status pill at `ok` in light mode is `--ok-ink` `#15803d` on `--ok` at 16 % inside the inset tile on
  `--bg`: 3.79:1, below the issue's 4.5:1 for text (4.20:1 even over `--card-bg`; `--ok-ink` on plain `--bg` is
  already 4.47:1, so no tint fixes it). Every other pair passes. Answered: by the Product Manager, Berry's light
  `--ok-ink` becomes `#166534`, one step darker in the same colour family, a documented departure from the #220 §1
  table for this one token (dark `--ok-ink` and every other token keep the issue's values). Re-checked with it: 7.13:1
  on `--card-bg`, 6.36:1 on `--bg`, 5.97:1 / 5.38:1 on the pill tint over `--card-bg` / `--bg`, 5.50:1 on the banner
  tint over `--bg`. Rejected: the `ok` pill's text in `--text`, and accepting 3.79:1.
- Q2: #220 §1 gives the dark `--shadow` as `none`, but `.theme-toggle:hover` and `.layout-toggle:hover` list
  `var(--shadow), <focus ring>`, which `none` makes invalid (the hover ring would vanish). Answered: from the area document and
  the Console precedent, Berry's dark `--shadow` is the invisible `0 0 0 transparent`, which looks like `none`; the
  dialog shadow token (`--dialog-shadow`) takes the mode's `--shadow` value, as #220 §12 asks.
- Q3: #220 §12 says badges are "not uppercase"; the app writes the level as `warn`/`crit` and the mockup shows "Warn".
  Answered: the issue text and mockup agree, so Berry capitalizes the first letter of an alert badge by CSS (`Warn`,
  `Crit`), no `app.js` change; a stale badge holds a sentence and stays as written.
- Q4: Which dialog buttons are "secondary" (#220 §12)? Answered: every dialog button that is not primary — the
  inactive range buttons, the move buttons, "Reset to default" and the close buttons.
- Q5: Does #220 §6's number/unit split still need doing? Answered: from the code, no; Console already split them; Berry
  only replaces Clear's space (`.metric-unit::before`) by a 4 px margin.

## Area documents

- `docs/areas/dashboard.md`, *Theme*: Berry (`berry`) third in the registry; its palette blocks; that `--card-border`
  is now a token of every theme. *Look*: Berry's single accent and status colours only for values, fills and arcs; the
  ring drawing mode of the load gauge (unchanged scale and thresholds, nothing at 0, closed ring at max, shrinks to fit);
  the sparkline dot size as a drawing property; the list of drawing properties extended by the new ones; pills, inset
  tiles and capitalized badges. *Value coloring*: Berry colours levels as Clear does. The document has about 4,350
  words against `AREA_MAX_WORDS` 5,000: if the plan's estimate passes the limit, *Theme* and *Look* move to a new area
  document `docs/areas/dashboard-themes.md`, planned in the same change.
- Decision records "Berry uses one accent colour; status colours stay reserved for values" and, as a decision of its
  own, the light `--ok-ink` `#166534` departure from #220 §1 (Q1) with its reason.
- `README.md` (not an area document): two screenshots of Berry, light and dark, beside Console's, and Berry in the
  "Choosable themes" feature line (#220 *Documentation*).

## Challenge

Devil's Advocate, mode `spec`: no major objection; six minor ones, answered here.

1. AC7 lacks the §10 geometry (88 px, 9 px stroke, round caps, track; canvas tall enough; value centred, label below).
   Accepted: AC7 states them. The claimed `border-top` chord line on `.gauge-value` does not exist
   (`style.css:692-701`; the `border-top` at line 1110 is the Pi-hole section's), but Berry still repositions the
   value box and the canvas height in scoped rules.
2. The new drawing properties must be in all nine palette blocks and in `DRAWING_FALLBACKS`. Accepted: AC2 names the
   four tokens every block gains and their Clear/Console values; the plan names the reader ranges and word lists.
3. The fixed 7 px sparkline inset clips Berry's 10 px dot. Accepted: AC8 derives the inset from the dot size, which
   keeps 7 px for Clear and Console.
4. Capitalization must not reach the stale badges. Accepted: S5, AC14 and Q3 limit it to the alert badge.
5. Where the stale badge goes in the Updates row. Accepted: S7 and AC9 keep the "Checked …" line and the stale badge
   below the count on the left. Rejected in part: the button stands beside the count's row, not beside the count and
   its "Checked …" line together, since without a wrapper element (N1) only a wrapping flex row puts the button below
   the count by the card's own width (plan, *Options considered*).
6. README screenshots and feature line missing. Accepted: listed under *Area documents*.
