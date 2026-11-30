# Spec: Theme Berry (light and dark)

Source: Issue #220
Status: Draft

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
- S5: Given Berry is active, then card titles read as written ("CPU Usage", "Load Average", …), not in capitals, and
  the alert badges and stale badges are not in capitals either (#220 §5, §12).
- S6: Given Berry is active, then each load average is a full ring with its value centred inside and its label below;
  the coloured arc starts at 12 o'clock and runs clockwise to `value / cores` of a full turn (#220 §10).
- S7: Given Berry is active and updates are available, then the Updates card shows the count with its "Checked …"
  line on the left and an accent pill "Show all N updates" on the right of the same row; the Pi-hole section below is
  an inset tile with its status as a pill (#220 §7).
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
  `--ok-fill` equal to `--ok`, and the two dark blocks identical; Clear and Console gain `--card-border` with their
  `--border` value (S3).
- AC3: While Berry is active the logo, all card icon chips (32 px circles, #220 §5), sparklines, links, the updates
  button and the primary dialog buttons use `--accent`; no per-card colour of Clear appears (S4).
- AC4: Values, bar fills and gauge arcs take the status colour by level exactly as in Clear; the accent is never the
  colour of a value, a bar fill or a gauge arc (S4).
- AC5: Cards have a 22 px radius; in light mode a shadow and no visible border, in dark mode a 1 px hairline border
  and no visible shadow (S3).
- AC6: Card titles are not uppercase and keep their spelling (S5).
- AC7: Each load gauge is a full ring with the value centred inside; the arc starts at 12 o'clock, runs clockwise in
  proportion to `value / max` clamped to a full turn, draws nothing at 0, a closed ring at or above max, and is not
  clipped at any column width (S6, E1, E2).
- AC8: Sparklines and the detail chart are drawn with a 2.5 px accent line with round joins, a gradient fill from the
  accent at 26 % (light) / 30 % (dark) to transparent and a 10 px end dot with a 3 px `--card-bg` ring that is not
  clipped; with fewer than two points nothing is drawn; an unreadable Berry drawing property falls back to Clear's
  value (S1, E3, E7).
- AC9: The updates button is an accent pill at least 44 px high, beside the count on a wide card and below it on a
  narrow one; the Pi-hole section and each network interface row are inset tiles on `--bg` without divider lines
  (S7, S8, E4, E5).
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
  sizes and label weights, network arrows, badges as pills with the level written in lower case with a capital first
  letter (Q3), dialogs (22 px radius, accent primary pills, `--bg` secondary pills, round inputs) and footer; weights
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
  Answered: the issue text and mockup agree, so Berry capitalizes the first letter by CSS (`Warn`, `Crit`), no `app.js` change.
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
- Decision record "Berry uses one accent colour; status colours stay reserved for values", with the light `--ok-ink`
  `#166534` departure from #220 §1 (Q1) and its reason.

## Challenge notes

Devil's Advocate, mode `spec`, feature #220 (Berry). I checked the spec against issue #220 (body and comments) and the code on main. Its code claims all hold:
- The registry has two entries (`theme-init.js:3-6`).
- The gauge is a half circle (`gauge.js:41-62`).
- The sparkline dot is radius 4 inside a radius-7 ring (`chart.js:94,98`).
- Clear and Console have no `--card-border` token; the cards, toggles and dialogs use `--border` (`style.css:373,454,793`).
- `.metric-unit::before` adds the space between number and unit (`style.css:630`).
- `repaintCanvases` redraws the gauges, sparklines and openHAB chart (`app.js:111-114`).
- Q2's hover shadow list is real (`style.css:380-383`).

I recomputed every contrast pair of N3/AC11 from the #220 §1 values plus `--ok-ink #166534`. The spec's numbers are exact. The weakest pairs are light `--crit-ink` on its pill tint over `--bg` at 4.54:1, and the `--warn` arc on white at 3.19:1; all pass. E2's width claim also holds: at 721 px with Berry's padding and gaps each gauge is about 87 px wide, and about 81 px on a 360 px phone.

There is nothing major: the spec would not lead to building the wrong feature. There are six minor points.

1. **minor: AC7 would pass with the wrong ring size.** No acceptance criterion states the §10 geometry. Today `.gauge canvas` is 70 px high (`style.css:680-684`, asserted in `gauge_test.go:163`). `.gauge-value` sits `bottom: 6px` with a `border-top: 1px solid var(--border)` chord line (`style.css:692-701`). A ring drawn in the unchanged 70 px canvas, with that line crossing it, passes AC7 as written.
   - Instruction: add to AC7 an 88 px outer diameter, a 9 px stroke with round caps and the `--track` track.
   - The Berry-scoped `.gauge canvas` must be tall enough for that ring.
   - `.gauge-value` must be centred vertically in the ring with no chord border; the label stays below the dial.

2. **minor: AC2 does not say the new drawing properties go into Clear's and Console's blocks.** Berry is to declare "exactly Clear's token set", and every theme's palette blocks must declare the same keys (`docs/areas/dashboard.md`, *Look*; checked by `palette_test.go`, e.g. `TestStyleCSS_ConsolePalette_AC2`). But AC2 only adds `--card-border` to Clear and Console.
   - Instruction: the gauge ring-mode keyword and the sparkline dot-size number go into all nine palette blocks, with values that keep Clear's and Console's current drawing (half circle; 8 px dot).
   - Add them to `DRAWING_FALLBACKS` (`theme-init.js:9-26`) with Clear's values and a documented range or word list, so E7's fallback applies.

3. **minor: the sparkline inset is fixed at 7 px, which clips Berry's dot.** `chart.js:131-133` uses `const pad = 7;` ("radius 4 plus a 3 px ring"). Berry's 10 px dot with a 3 px ring needs an 8 px inset, so a bigger dot alone would be clipped at the edges (E3/AC8).
   - Instruction: work the inset out from the dot-size property (dot radius + 3), so Clear's plot geometry stays identical (AC12) and Berry's dot is not clipped.

4. **minor: Q3's capitalization must not reach the stale badges.** Alert badges carry the level (`app.js:525`, `el.textContent = level`). Stale badges carry sentences: "cache may be outdated" and "version check may be outdated" (`index.html:47,53`). §12 groups both badge types in one rule, and `text-transform: capitalize` on that rule would show "Cache May Be Outdated".
   - Instruction: capitalize the first letter of `.alert-badge` only (e.g. `::first-letter` or `capitalize` scoped to `.alert-badge`). Stale badges keep their text as written, not uppercase.

5. **minor: S7/E4 do not say where the stale badge goes in the new row.** In `#card-updates`, `#updates-stale` sits between `#updates-checked` and `#updates-show` as a direct sibling (`index.html:45-48`). Count, "Checked …" line, stale badge and button are all siblings with no wrapper, so the two-column row has to be built as a Berry-scoped grid on the card. Also, `.hidden` is `display: none !important` (`style.css:1152-1154`), so a `display: grid` on the card does not override hiding it.
   - Instruction: the stale badge stays in the left column under the "Checked …" line. The button takes the right column, beside the count and its "Checked …" line, and drops below them on a narrow card.

6. **minor: the spec's documentation list leaves out `README.md`.** The issue's *Documentation* asks for a README screenshot of Berry in light and dark. The README already shows Console's (`README.md:10-13`) and its feature line names only "Clear and Console" (`README.md:62`). The spec's *Area documents* section mentions neither.
   - Instruction: add the README update (two screenshots, plus Berry in the feature line), or state in *Out of scope* that the screenshots are left out, with the Product Manager's agreement.
