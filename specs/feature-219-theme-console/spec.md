# Spec: Theme Console (light and dark)

Source: Issue #219
Status: Approved by Lead

## Problem

Since #217 and #218 the dashboard has a theme selection, but only one theme, Clear, so the Theme group of the
Customize dialog stays hidden. A user who wants a dense, technical look in which colour only marks what needs
attention has no choice: in Clear every normal value is green and every card carries its own colour. The issue's
*Summary* and *Specification* (sections 1–14) describe the theme Console the user can choose instead; they are the
binding look and are referred to here by section number (`§n`), not restated. The mockups in `docs/design/v1.5.0/`
only illustrate it.

## Scenarios

- S1: Given the dashboard with no stored theme, when the user opens "Customize dashboard", then a Theme group lists
  "Clear" (checked) and "Console" in that order; when the user picks "Console", the page takes the Console look at
  once, without a reload, the dialog stays open, and every chart and gauge is redrawn in it.
- S2: Given Console was chosen earlier in this browser, when the page loads, then it paints in Console from the
  first frame, in the stored mode (or the operating system's mode when none is stored).
- S3: Given Console is active, when the user presses the mode button (or, with no stored mode, the operating system
  switches), then the page switches between Console light and Console dark and redraws every chart and gauge; the
  theme stays Console.
- S4: Given Console is active and every value is in the normal range, then values, percentages, bars, gauge arcs,
  sparklines and card icons are drawn in the text or muted colour only; the only colour on the page is the small
  green square in front of the Pi-hole status "Up to date" (§3, §9) and, in the openHAB memory chart, the amber
  marker of a restart, which is an event that needs attention.
- S5: Given Console is active and a value reaches its `warn` or `crit` threshold (for example a filesystem at 89.3 %),
  then that value's text takes the level's ink colour and its bar or gauge arc the level's base colour (§3); the
  thresholds and levels are those of [Value coloring](../../docs/areas/dashboard.md#value-coloring).
- S6: Given Console is active and an alert fires, then the card badge and the banner show it in the Console form
  (§5, §14), with the same content and visibility as in Clear.
- S7: Given Console is active, then the cards show a heading strip, metric values in monospace with the unit set
  apart, segmented bars, stepped sparklines, thin butt-capped gauge arcs, dashed key/value dividers, an outlined
  updates button and the header, network card, dialogs and footer of §4–§14.
- S8: Given Console is active, when the user opens the detail view of CPU, load, temperature or memory, then the
  chart is drawn stepped like the sparklines (§11), with range buttons outlined and the active one filled (§14).
- S9: Given Console is active, when the user picks "Clear", then the page returns to the Clear look without a
  reload and looks exactly as it did before this feature.

## Errors and edge cases

- E1: The stored theme is `console` but storage is blocked, or the stored value is `Console`, ` console` or an id no
  longer registered (downgrade to a version without Console): the page shows Clear and the stored value is kept, as
  [Theme](../../docs/areas/dashboard.md#theme) states today.
- E2: A canvas property Console declares is missing, empty or out of range (a browser that does not compute it, a
  later palette edit): the widget draws with Clear's value of that property instead of failing or drawing nothing.
- E3: A sparkline or detail chart with fewer than two points: nothing is drawn, and the detail view says so, as
  today; a flat series is drawn as a horizontal stepped line at mid-height.
- E4: A metric value without a unit — the temperature `n/a`, the placeholder `–` before the first poll, the
  updates count, `Not checked yet`, `Check failed` — shows no unit element and no trailing space, in every theme.
  A value with a unit reads exactly `20.5 %` / `45.2 °C` in Clear, as today; in Console the gap between number and
  unit is the unit's 4 px margin only, with no space character added.
- E5: A bar at 0 %, at 100 % and at a fill width that ends inside a segment: the fill's segments lie exactly on the
  track's segments; a fill ending inside a segment shows that segment cut, never shifted.
- E6: The gauge arc at every column width (three columns above 1100 px, two up to 1100 px, one up to 720 px, and a
  narrow phone): the arc and its butt ends are never clipped.
- E11: The gauge value at its widest form `NN.NN` in the monospace face at the narrowest gauge (72 px, the width the
  existing gauge test checks): it fits inside the inner arc; a fixed 18 px monospace value (about 54 px wide) would
  not, so 18 px is the upper bound of a size that scales with the gauge width, as in Clear.
- E7: Long text in a monospace face (a long host name, kernel, mountpoint, interface name, package version): the
  existing ellipsis and wrapping rules still hold; key/value values wrap anywhere (§7).
- E8: A Pi-hole update is available: an amber square dot and the text "Update available" in `--warn-ink`; "Up to
  date": a green dot and the text in `--text` (§9). Without Pi-hole the section stays hidden.
- E9: Alerting disabled on the server: no badge and no banner in Console either.
- E10: With Clear active, the Customize dialog now shows the Theme group, because two themes are registered
  (`picker.classList.toggle('hidden', PIMONITOR_THEMES.length < 2)` in `app.js`): this is the one visible change in
  Clear and intended by #218.

## Non-functional requirements

- N1: No font file, `@font-face` or request to another origin; the monospace face is the system stack of §2. No new
  asset file: Console lives in `style.css` and the existing scripts ([0038](../../docs/decisions/0038-dashboard-mode-and-theme-as-token-overrides.md)).
- N2: The strict Content-Security-Policy holds: no inline style or script; `app.js` assigns no non-empty
  `innerHTML` (security area *Dashboard XSS*); the split of number and unit (§8) inserts both through `textContent`.
- N3: Contrast in both modes: text at least 4.5:1 and graphical elements (fills, arcs, icons, dots) at least 3:1
  against their background; the segmented track is decorative (issue *Constraints*).
- N4: Choosing or leaving Console changes only the appearance: polling, alerts, layout, detail view, API key
  handling, storage entries (still exactly five), the API and the configuration are unchanged.
- N5: One DOM for every theme: no Console-specific markup in `index.html` and no Console-specific branch of HTML
  rendering in `app.js`; Console's differences are CSS and declared canvas drawing properties
  ([0042](../../docs/decisions/0042-theme-registry-in-theme-init-js.md)).

## Acceptance criteria

- AC1: The registry holds a theme with the id `console` and the display name "Console" after Clear; it can be chosen
  in the "Customize dashboard" dialog and, when stored, is applied before the first paint (S1, S2, E1).
- AC2: Console declares every palette token in its light block and in both dark blocks, with the values of §1 for
  the tokens §1 lists; the two dark blocks are identical and all three hold the same token keys as Clear's (S3).
- AC3: In Console a value in the `ok` level is drawn in `--text`, text and fill; `warn` and `crit` use their ink
  colour for text and their base colour for fills. This holds for CPU usage, temperature, RAM, swap, every
  filesystem, the openHAB heap bar and the load-gauge arcs; the new-version column of the updates list is in
  `--text`; the only `--ok` on the page is the Pi-hole status dot (S4, S5, E8).
- AC4: Values, card titles, header, banner, buttons, captions and footer use the monospace stack of §2; no font file
  is requested from the network or added to the embedded assets (S7, N1).
- AC5: Console cards have a 6 px radius, no shadow and a heading strip with a bottom border; card icons are drawn in
  `--muted`, without a chip and without the per-card colours of Clear (S4, S7).
- AC6: Every bar in Console (Memory & Swap, Filesystems, the openHAB heap) is segmented — 6 px segments, 2 px gaps,
  12 px high — and fill and track segments are aligned at every fill width (S7, E5).
- AC7: In Console, sparklines and the detail chart are drawn as a stepped line in `--text` with a flat low-opacity
  fill, a solid baseline and two dashed grid lines, without an end dot; with fewer than two points nothing is drawn
  (S7, S8, E3).
- AC8: In Console the load gauges are drawn with a 5 px arc and butt caps; the arc is not clipped at any column width;
  the value, sized with the gauge width up to 18 px, fits as `NN.NN` inside the inner arc at every gauge width from
  72 px up, checked with the glyph width of a monospace face, not of the sans face (S7, E6, E11).
- AC9: The number and the unit of the CPU usage and temperature values are separate elements, both set through
  `textContent`; in Clear the visible text stays exactly `20.5 %` / `45.2 °C`, in Console the unit is smaller and
  muted (§8) and set apart by its 4 px margin only; a value without a unit shows no unit element and no trailing
  space in either theme (S7, E4, N2).
- AC10: Switching between Clear and Console, and between light and dark while Console is active, restyles the page
  and redraws every canvas widget without a reload (S1, S3, S9).
- AC11: In both Console modes the contrast is at least 4.5:1 for `--text`, `--muted` and the three ink tokens against
  `--card-bg`, and for `--text` and `--muted` against `--bg`; at least 3:1 for `--ok`, `--warn` and `--crit` against
  `--card-bg` (N3).
- AC12: With Clear active, the page looks and behaves exactly as before this feature, except for the Theme group
  that now appears in the Customize dialog (S9, E10).
- AC13: No inline style or script is added; `app.js` assigns no non-empty `innerHTML`; the existing tests under
  `internal/web` pass. A test may be adapted only where it pins a drawing literal that becomes a declared property
  (the sparkline's 2 px line, gradient fade and end dot, the gauge's 9 px arc); the adapted test still asserts
  Clear's values, and the arc-inside-canvas and value-chord checks run for Clear's and Console's arc width (N2, N5).
- AC14: Every canvas property Console declares is read through the readers of `theme-init.js` with Clear's value as
  fallback, so a missing or invalid value draws the widget as in Clear; each new property is a token in all three of
  Clear's palette blocks too, with Clear's current drawing value, and its fallback equals Clear's light value (E2).
- AC15: In Console the header, the alert banner and badges, the key/value rows, the Updates card, the network card,
  the dialogs and the footer take the look of §4, §5, §7, §9, §13 and §14 (S6, S7, S8, E7, E9).

## Out of scope

- The per-core meter rows (#221), the sparkline caption (#222), the header status dot (#223), the "OK" markers and
  the gauge scale line (#224), all visible in the mockups.
- Any new data, behaviour, storage entry, configuration option or API change (N4).
- A stepped style for the openHAB memory chart: §11 names only the sparklines and the detail chart.

## Open questions

- Does #217 already split the number and the unit of a metric value (§8)? Answered: no — `app.js` sets
  `'… .toFixed(1) + ' %'` and `' °C'` as one string on `#cpu-overall` and `#temp-value`, so this feature splits them,
  for every theme (N5); in Clear the unit inherits size, weight and colour so the look is unchanged (AC12).
- Is the openHAB card, missing from §10, §11 and the mockups, styled by Console? Answered: from the issue — it shares
  the bar markup and §3 must hold everywhere, so its heap bar is segmented and text-coloured at `ok`; its memory
  chart keeps its time-scaled line shape and takes Console's tokens (RSS in `--accent` = `--text`, heap `--muted`,
  restart markers `--warn`, the exception S4 names).
- Is the gauge's value text coloured by level? Answered: no (code) — `renderGauge` sets no level class on
  `.gauge-value`, and the issue keeps "the level of each value exactly those of today"; it stays `--text`, only the
  arc follows §3.
- The new-version column of the updates list is `--ok-ink` in Clear; in Console? Answered: `--text`, from §3 ("must hold
  everywhere", green only as a status dot).
- Do the §1 values meet the contrast of AC11? Answered: yes, by the WCAG ratios computed from the §1 values — lowest text
  ratio 4.59:1 (`--ok-ink` light on `--bg`), lowest graphic ratio 3.19:1 (`--warn` light on `--card-bg`); ink on a
  10 % tint at least 5.09:1. All pass.
- What does the README show? Answered: a real screenshot of the built dashboard in Console light and dark beside
  `docs/dashboard.png`, not the mockups, which show elements this feature does not build; who takes it is the plan's.
- Which canvas properties does Console need? Answered: today the readers serve exactly eight
  ([Look](../../docs/areas/dashboard.md#look)); the plan adds `--border`, `--ok-fill`, two numbers (line and arc
  width) and five keywords (line shape, fill, end dot, grid, arc caps) read by a new `themeKeyword` from a fixed
  list ([plan.md](plan.md), [0042](../../docs/decisions/0042-theme-registry-in-theme-init-js.md)); AC14 fixes
  their fallback.

## Area documents

- `docs/areas/dashboard.md`, *Theme*: the registered themes are Clear (default) and Console.
- *Value coloring*: the colour rule of Console (`ok` in `--text`, `warn`/`crit` in ink and base colour), levels
  unchanged; decision record "In Console, colour is reserved for `warn` and `crit`".
- *Look*: the canvas properties the renderers read (the new ones with their Clear fallback), and per theme the
  sparkline (smooth or stepped), the gauge arc (width, caps) and the bar (rounded or segmented); a metric value's
  number and unit are separate elements. The document is long; the plan checks its size against `AREA_MAX_WORDS`
  and plans a split (a theme-look area document) if needed.
- `README.md`: the theme list ("only Clear today" at line 57) names Console; screenshots of Console light and dark.

## Challenge

- 1 (major) No requirement that the gauge value fits inside the 5 px arc; §12's fixed 18 px monospace breaks it at
  72 px. Accepted: verified in `style.css` (`clamp(12px, 19cqi, 18px)`) and `checkGaugeValueChord` of
  `internal/web/gauge_test.go`; E11 added and AC8 extended — 18 px is the upper bound of a width-scaled size, and the
  fit of `NN.NN` is checked with monospace glyph width at every gauge width from 72 px.
- 2 (minor) AC13 cannot hold unchanged: `chart_test.go` and `gauge_test.go` pin `ctx.lineWidth = 2`, the gradient,
  the end-dot arcs and `const lineWidth = 9`. Accepted: AC13 now allows adapting exactly those pins, the adapted
  tests still assert Clear's values, and the arc and chord checks run for both arc widths.
- 3 (minor) AC14 must fit the readers and `TestThemeInit_DrawingFallbacks_AC17`, which ties fallback keys to the
  properties read. Accepted: AC14 now requires each new property as a token in Clear's three blocks with Clear's
  current value and a fallback equal to Clear's light value; the reader form (bounded number or a keyword reader
  with the extractor extended) is left to the plan, noted under *Open questions*.
- 4 (minor) The openHAB restart markers in `--warn` contradict S4. Accepted: the marker stays `--warn` — a restart
  is an event that needs attention, which is §3's reason for colour — and S4 and the openHAB answer now name it as
  the exception.
- 5 (minor) Number/unit spacing undefined. Accepted: E4 and AC9 now fix the visible text in Clear (`20.5 %`,
  `45.2 °C`), the 4 px margin as the only gap in Console and no trailing space without a unit in either theme.
