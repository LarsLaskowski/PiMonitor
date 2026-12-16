# Dashboard look

## Scope

The look of the web UI served at `/`: the light and dark mode, the registered themes and how a browser chooses one, the
palette tokens, and how values, bars, gauges, sparklines, per-core meters, cards and icons are drawn, with their target
sizes and contrast. The user viewing the Pi in a browser relies on it. What the page shows and when is the
[Dashboard](dashboard.md) area.

## Behavior

### Mode

- The page has a light and a dark palette (the two modes). With no stored choice it follows the operating system's
  `prefers-color-scheme` and follows live changes of it.
- The mode button switches to the other palette and stores the choice under `pimonitor-theme` (`light` or `dark`)
  in `localStorage`; from then on the stored choice wins over the operating system setting. The page offers no
  control to return to following the operating system.
- A stored choice is applied before the first paint, so the page never flashes the other palette. Charts and gauges
  are redrawn in the new palette immediately on a switch.
- The button's accessible name is "Switch to dark mode" in light mode and "Switch to light mode" in dark mode; the
  word "theme" names the choice of [Theme](#theme), never the mode.

### Theme

- A theme is a named set of palette tokens, chosen independently of the mode. The registered themes are listed once,
  in `PIMONITOR_THEMES` of `theme-init.js`: Clear, the default (the first entry), Console (`console`), second, Berry (`berry`), third, and Console Color (`console-color`), fourth.
- The default is the absence of the `data-style` attribute on `<html>`; any other theme sets `data-style` to its id.
- The choice is stored in `localStorage` under `pimonitor-style` (the theme's id). A stored value that is no
  registered id (unknown, differently cased, unreadable) means Clear; it is kept in storage unchanged, never
  rewritten or removed.
- A stored theme is applied before the first paint by the synchronous `theme-init.js`, together with the mode, and
  is independent of it: switching the mode keeps the theme and choosing a theme keeps the mode.
- The Customize dialog starts with a Theme group of radio buttons, one per registered theme in registry order, the
  active one checked. Choosing one applies and stores it at once, redraws charts and gauges and leaves the dialog
  open. With fewer than two registered themes the group is hidden. "Reset to default" does not touch the theme.
- All themes are in the one `style.css`, one DOM. A theme other than Clear has three palette blocks
  (`:root[data-style="<id>"]`, with `[data-theme="dark"]`, and inside `prefers-color-scheme: dark` with
  `:not([data-theme])`; Console's use `:root[data-style|="console"]`), each with the same token set as Clear's,
  except a Console variant's: its blocks hold only the tokens that differ from Console's and come after them, so its effective set (Console's blocks overlaid by its own) is
  Clear's.
- Console follows the Clear blocks with its own palette (monospace look, outlined buttons, no shadows). Its
  `--accent` and every `--accent-<card>` are the mode's `--text` hex, `--on-accent` the `--card-bg` hex, and
  `--shadow` and `--dialog-shadow` are `0 0 0 transparent` instead of `none`, which would make the
  `box-shadow` list of `.theme-toggle:hover` invalid. Its look beyond tokens is rules in `style.css` whose every
  selector starts with `:root[data-style|="console"]`, the prefix match that applies to the id `console` and to every id
  starting with `console-` (a new theme id must not start with `console-` unless it is a Console variant); a test (`theme_test.go`) guards this against its list of Console variants and rejects the prefix match on `data-style` for any other value; Console's three palette
  blocks use it too, so they also apply to every Console variant. Only the unit gap `.metric-unit::before` is an unscoped rule.
  Its typeface is one system monospace stack, declared once for `body`, `button` and `input`:
  `ui-monospace, "SF Mono", "Cascadia Mono", "Segoe UI Mono", Menlo, Consolas, "Liberation Mono", "DejaVu Sans Mono", monospace`
  — SF Mono and Menlo for macOS, Cascadia Mono, Segoe UI Mono and Consolas for Windows, Liberation Mono for Linux
  desktops, DejaVu Sans Mono for Raspberry Pi OS; no font file is shipped.
- Berry (soft, rounded, one accent) has the same three blocks, with a raspberry `--accent` and every `--accent-<card>`
  equal to it, and its look beyond tokens is rules whose every selector starts with `:root[data-style="berry"]`,
  without `!important`. Its light `--ok-ink` is `#166534`, darker than Clear's, so the Pi-hole pill reaches 4.5:1
  ([0045](../decisions/0045-berry-light-ok-ink-darker-for-pill-contrast.md)); its dark `--shadow` is
  `0 0 0 transparent`, like Console's.
- Console Color has three blocks that hold only what differs from Console's: eleven per-card accents from blue, sky, cyan and teal
  only (light, then dark: system and load and memory `#2563eb`/`#60a5fa`, updates, network and UPS `#0284c7`/`#38bdf8`,
  uptime and temperature and disks `#0d9488`/`#2dd4bf`, CPU and openHAB `#0891b2`/`#22d3ee`), `--card-spark-fill-alpha` 0.12
  (light) or 0.14 (dark), `--strip-tint` 5 % (light) or 7 % (dark) and `--track-tint` 14 % (the rest comes from Console's blocks); the two dark blocks are
  identical, and `--accent` and `--ok-fill` stay the mode's `--text` hex on the root. It takes every Console rule
  through the prefix match; its own rules start with `:root[data-style="console-color"]`, come after every Console
  rule at the end of `style.css` and repeat the tail of the Console rule they override, so source order decides.
- Every theme's palette also declares `--card-border` (Clear's and Console's equal their `--border`;
  Berry's is transparent in light and `#2c2832` in dark), `--pill-tint` (20 % in Clear and Console), `--gauge-shape`
  (`half`) and `--spark-dot-size` (8), and `--strip-tint` and `--track-tint` (`0%` outside Console Color, which alone
  reads them); the unscoped card, header-button and dialog borders and the badge tints read the others, so Clear and
  Console look as before. Every palette block of Clear, Console and Berry also declares `--card-spark-fill-alpha`, equal to its
  `--spark-fill-alpha`; Console Color's blocks override it (above), and only Console Color's card rule reads it.
- Reasons: [0038](../decisions/0038-dashboard-mode-and-theme-as-token-overrides.md),
  [0041](../decisions/0041-theme-choice-per-browser-as-pimonitor-style.md),
  [0042](../decisions/0042-theme-registry-in-theme-init-js.md),
  [0044](../decisions/0044-berry-one-accent-status-colours-for-values.md),
  [0048](../decisions/0048-console-color-ok-in-per-card-accent.md),
  [0049](../decisions/0049-console-rules-shared-by-id-prefix.md).

### Look

- The canvas renderers read exactly these custom properties through `themeColor`, `themeNumber` and `themeKeyword`
  of `theme-init.js` (`themeColor` reads the computed style of the element it is given, the canvas a sparkline, gauge
  or openHAB chart draws on, and the document root when none is given; `themeNumber` reads the element it is given too and the root when none is given; `--spark-fill-alpha` is read from the sparkline's canvas, the other numbers and the keywords from the root): the colors `--accent`, `--muted`, `--card-bg`, `--track`, `--border`, `--ok-fill`, `--warn` and
  `--crit`; the numbers `--spark-fill-alpha` (0 to 1), `--spark-line-width` (0.5 to 6), `--gauge-width` (1 to
  12) and `--spark-dot-size` (2 to 16); the keywords `--spark-shape` (`line`, `step`), `--spark-fill` (`fade`, `flat`), `--spark-dot` (`ring`,
  `none`), `--spark-grid` (`none`, `lines`), `--gauge-cap` (`round`, `butt`) and `--gauge-shape` (`half`, `ring`). An empty or unparseable value, a
  number outside its range or a word outside its list is replaced by Clear's light value; any valid value, `0`
  included, is used as is.
- Every color comes from a token of the palette blocks of `style.css` (light, explicit dark and OS dark, the two
  dark blocks identical); every theme's effective palette (for a Console variant, Console's blocks overlaid by its own) has the same token keys,
  and no rule outside them holds a color literal. Both the text and the fills of the page use
  these tokens, so a mode switch changes tokens only.
- Status text (values, percentages, badges, the alert banner, the API-key error) uses the `*-ink` variant of
  `ok`/`warn`/`crit`; bar fills and the card border of an alerting card use the base color (for `ok`: `--ok` on Clear's bars, `--ok-fill` on the gauge arc and on Console's and Console Color's bars). Text on an accent fill
  uses `--on-accent`.
- Berry colors status as Clear does (`ok` green, `warn` amber, `crit` red) and only the accent is one color: its
  `--ok-fill` equals `--ok`, and no status value, bar or percentage takes `--accent`
  ([0044](../decisions/0044-berry-one-accent-status-colours-for-values.md)).
- Console colors `ok` text with `--text` (`.metric-ok` and the new-version column of the update list; the text of
  the `OK` marker is `--muted`); color appears only for `warn` and `crit`, plus the Pi-hole status dot (green when
  up to date, amber with an update), the header status dot (green when `ok`) and the square of the `OK` marker.
  The ok fill of the gauge arc and of Console's bars is `--ok-fill`: Clear's green (equal to its `--ok`, which Clear's bars use), Console's `--text`
  ([0043](../decisions/0043-console-colour-only-for-warn-and-crit.md)).
- Console Color draws `ok` text in `--text` like Console and the `ok` fill, the sparklines and the openHAB RSS line in
  the card's accent: inside a card `--accent` and `--ok-fill` are `var(--card-accent)`, so the canvas of that card
  computes them, and `--spark-fill-alpha` is `var(--card-spark-fill-alpha)` (0.12 light, 0.14 dark); the detail chart is in no card and keeps `--text` and Console's fill alpha (0.07 light, 0.09 dark). `warn` and `crit` text and fills are Console's.
  Each card has a 2 px top border in its accent, which the openHAB warning state replaces with `--warn` on the top
  side too, and a heading strip tinted with the accent at `--strip-tint`, its top corners inside the sides and the top
  border. The card icon, the chevron and the network arrows are in the accent, the Updates button has a `--text`
  label on an accent border, and the heading line ends with a static `_` (after the host name's `)` when the host
  name is shown, directly after `PiMonitor` otherwise) in the CPU accent, hidden from assistive technology where the
  engine supports the alternative text of `content`; an engine without it draws a plain `_`, which a screen reader
  may announce ([0051](../decisions/0051-console-color-cursor-ends-heading-line-with-fallback.md)). The accents keep
  neighbouring cards apart only in the default card order
  ([0048](../decisions/0048-console-color-ok-in-per-card-accent.md)).
- A bar label shows the percentage emphasised, colored only at `warn` and `crit`, and the byte sizes muted beside it.
- The load gauge draws an arc of `--gauge-width` (Clear 9 px with round caps, Console 5 px with butt caps) on the
  `--track` color and shows its value inside the arc; the value's font size scales with the gauge width in Clear
  and Console.
  Berry draws the load gauge as a ring (`--gauge-shape: ring`, read at every draw): a full-circle track of the
  smaller canvas side with the same 9 px width and round caps, a value arc clockwise from 12 o'clock over the same
  0 to core-count scale and the same thresholds, nothing drawn at 0 and a closed ring at the maximum; its canvas is
  88 px high, the value is centred in it, and its font (12 to 18 px) shrinks with the gauge so it fits the ring down to
  the narrowest gauge.
- A sparkline (and the detail chart) is a line of `--spark-line-width` with a fill and, as the theme says, a dot
  with a ring at the newest point, inset so the dot is never clipped. Clear: a 2 px line, a fill fading towards the
  bottom and the dot. Console: a 1.5 px stepped line (each point held to the next x), a flat low-opacity fill, a
  solid baseline with two dashed lines at 25 % and 62.5 % of the height, and no dot. Berry: a 2.5 px line, a fade fill
  and a 10 px dot (`--spark-dot-size`; 8 px in Clear and Console). The plot is inset by the dot's radius plus its 3 px
  ring: 7 px in Clear and Console, 8 px in Berry.
- The caption under a card sparkline is a flex row (span part left, range part right, wrapping the range part onto a second line in a narrow card), `--muted`, tabular digits, 6 px below the sparkline. Clear 12 px; Console and Console Color 11 px, uppercase by CSS with 0.06em letter spacing (`LAST 5 MIN`); Berry 12 px, 8 px below. The text is the same in every theme.
- A metric value of CPU usage and temperature is a number element (`.metric-number`) and, when there is a unit, a
  unit element (`.metric-unit`), built by `createElement` and `textContent`. Clear separates them by a space
  (`.metric-unit::before`); Console sets the unit 15 px, muted, 4 px apart without the space.
- Berry's cards are 22 px round with no border in light (a soft shadow) and a 1 px border without shadow in dark;
  card headings are sentence case, 15 px; values are 38 px; badges and the Pi-hole status are pills tinted with
  `--pill-tint`, and the alert badge capitalizes its first letter. The Updates card is a wrapping row with the
  button beside the count, and the Pi-hole section and the network rows are inset tiles on `--bg`.
- Console's bars are 12 px high and square, drawn as a repeating gradient of 6 px segments with 2 px gaps on the
  track and on the fill, both from the track's left edge (in Console Color the track colour is mixed with the card
  accent at `--track-tint`, the stops are the same); its card heading is a 44 px strip with a bottom border
  across the card, and in a clickable card the whole strip is the button.
- The per-core meters take their layout from the stylesheet alone, from one fill value (`--meter-fill`,
  [0046](../decisions/0046-meter-fill-as-custom-property.md)). Clear: an auto-fill grid of label/value rows over a
  4 px rounded bar. Console: one row per core (label, segmented bar of 4 px segments with 2 px gaps, value), two columns above eight; Console Color tints the empty segments like the bars.
  Berry: vertical bars beside the CPU value (value above, label below, percent sign visually hidden); above four
  cores, or when the card is too narrow, the block moves below the value.
- In Clear, Console and Berry a card's own color appears only on its icon chip (28 px in Clear; Console draws a 14 px icon in `--muted` without a chip and sets every card color to `--text`) and on the hover/focus highlight of a clickable card, and cards
  have no colored top border; in Console Color it also appears on the top border, heading strip, icon, chevron, fills, sparklines, tracks, network arrows and Updates border ([0048](../decisions/0048-console-color-ok-in-per-card-accent.md)). Clickable cards end their heading with a chevron.
- In Console and Console Color a card heading whose alert level is `ok` ends with the `OK` marker (before the chevron):
  a 6 px `--ok` square, a 6 px gap and `OK` in 11 px mono uppercase, letter-spacing 0.08em, `--muted`, without border
  or background; `warn` and `crit` keep their badge. Below the load gauges Console and Console Color show the scale
  line: centred, 11 px uppercase, letter-spacing 0.06em, `--muted`, 10 px below the gauges with a 1 px dashed
  `--border` line above and 8 px padding. Clear and Berry display neither (`display: none`).
- The header status dot stands 8 px before the subtitle text, vertically centred on it, and is hidden from assistive
  technology. Its fill is `--muted` (`loading`), `--ok-ink` (`ok`), `--crit-ink` (`error`) or `--warn-ink` (`auth`),
  each at least 3:1 against `--bg` in both modes of every theme; in Console and Console Color `ok` stays green, as
  the header is no card ([0043](../decisions/0043-console-colour-only-for-warn-and-crit.md)). It is an 8 px circle in
  Clear and Berry and a 7 px square in Console and Console Color.
- Icons are inline SVG drawn in `currentColor`, hidden from assistive technology; the page uses no emoji. The mode
  button shows the moon in light mode and the sun in dark mode, chosen by CSS. The network card names its rates
  Download and Upload for screen readers next to the arrow icons.
- The header buttons, the heading buttons of clickable cards, the updates button and the dialog buttons (close,
  range, move, reset, unlock) are at least 44 px high, and 44 px wide where icon-only. The text and status colors
  reach a contrast of 4.5:1 on their backgrounds in both modes, guarded by a test (`palette_test.go`).

## Limits and errors

None of its own; the limits of the page are in [Dashboard](dashboard.md#limits-and-errors).

## Related decisions

- [0038](../decisions/0038-dashboard-mode-and-theme-as-token-overrides.md): mode and theme as token overrides
- [0039](../decisions/0039-card-colour-only-on-icon-chip.md): card colour only on the icon chip
- [0040](../decisions/0040-dashboard-icons-inline-svg.md): inline SVG icons
- [0041](../decisions/0041-theme-choice-per-browser-as-pimonitor-style.md): theme choice per browser
- [0042](../decisions/0042-theme-registry-in-theme-init-js.md): theme registry in `theme-init.js`
- [0043](../decisions/0043-console-colour-only-for-warn-and-crit.md): in Console, colour only for `warn` and `crit`
- [0044](../decisions/0044-berry-one-accent-status-colours-for-values.md): Berry has one accent, status colours stay for values
- [0045](../decisions/0045-berry-light-ok-ink-darker-for-pill-contrast.md): Berry's light `--ok-ink` is darker for pill contrast
- [0046](../decisions/0046-meter-fill-as-custom-property.md): a per-core meter's fill is one custom property
- [0048](../decisions/0048-console-color-ok-in-per-card-accent.md): Console Color draws `ok` in a per-card accent
- [0049](../decisions/0049-console-rules-shared-by-id-prefix.md): Console's rules apply to every theme id starting with `console-`

## Not here

- The cards shown and the value levels (`ok`, `warn`, `crit`): [Dashboard](dashboard.md).
- The card layout: [Dashboard](dashboard.md#card-layout).
- The `localStorage` entries: [Dashboard](dashboard.md#browser-storage).
- The Content-Security-Policy: [HTTP API](http-api.md#security-headers).

## Open questions

None.
