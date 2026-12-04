# Spec: Theme "Console Color" (light and dark)

Source: Issue #304
Status: Approved by Lead

## Problem

A dashboard user who likes the dense Console look (#219, [0043](../../docs/decisions/0043-console-colour-only-for-warn-and-crit.md))
gets a page in black and white until something needs attention: every card looks the same, so finding a card at a
glance takes reading its heading. Clear tells cards apart by colour but colours healthy values green, which Console
deliberately gave up. The user wants Console with a per-card colour that can never be mistaken for a level colour.
The binding look (tokens, rules per element) is the *Specification* of issue #304; the mockups
`docs/design/v1.5.0/theme-d-console-color-{light,dark}.png` only illustrate it.

## Scenarios

- S1: Given the "Customize dashboard" dialog is open, when the user chooses "Console Color" (fourth in the Theme
  group, after Clear, Console and Berry), then the page restyles at once, every chart and gauge is redrawn, the
  dialog stays open, and the choice is stored; on the next load the theme is applied before the first paint.
- S2: Given Console Color is active and every value is `ok`, then the page looks like Console (monospace values,
  heading strips, segmented bars, stepped sparklines, tight corners, no shadows) except that each card has a 2 px
  top border in its accent, a heading strip tinted with that accent, its icon and chevron in the accent, and its
  bars, gauge arcs, per-core meters and sparklines filled in the accent; values and percentages stay in the text
  colour. The accents are those of issue #304 §2 (blue, sky, cyan, teal only).
- S3: Given Console Color is active and a value (CPU usage, temperature, RAM, swap, a filesystem, a load gauge, a
  per-core meter) is `warn` or `crit`, then its text takes the `warn`/`crit` ink colour and its bar, meter or gauge
  arc fill the `warn`/`crit` base colour, exactly as in Console; the card's accent shows nowhere on that value. A
  sparkline has no level in any theme and stays in the card accent (the Temperature card at `crit`: red value, accent
  sparkline).
- S4: Given Console Color is active, then the empty part of every segmented bar (RAM, swap, filesystems) and of
  every per-core meter is the track colour tinted with the card accent, and fill and empty segments stay aligned at
  every fill width.
- S5: Given Console Color is active, when the user opens the detail view of a clickable card, then the detail chart
  is drawn as in Console (line in the text colour); the openHAB memory chart draws its RSS line and its legend
  swatch in the openHAB accent, the heap line muted and restart markers in `warn`.
- S6: Given Console Color is active, then the network arrows are in the Network accent, the "Show all updates"
  button has a border in the Updates accent and a label in the text colour, and the header title ends with a
  non-animated `_` in the CPU accent. Header buttons, dialogs, the alert banner, badges, key/value rows, units and
  the footer look as in Console.
- S7: Given Console Color is active, when the user switches between light and dark mode, or switches to another
  theme and back, then the page restyles and every chart and gauge is redrawn in the new palette without a reload.
- S8: Given Clear, Console or Berry is active, then the page looks and behaves exactly as before this feature.

## Errors and edge cases

- E1: A stored `pimonitor-style` that is not exactly `console-color` (for example `Console-Color`) means Clear and
  stays in storage unchanged, as for every theme today.
- E2: The openHAB card in its warning state shows its warning border on all four sides in Console Color too: the
  `warn` colour replaces the accent of the 2 px top border. Only the border changes; icon, heading strip, RSS line
  and legend keep the openHAB accent.
- E3: With the host name hidden, the header cursor follows "PiMonitor"; with it shown, it follows the closing
  parenthesis of the host name, as in the mockup.
- E4: With cards hidden or moved in the layout dialog, two cards of the same accent can end up next to each other
  in a column; the accents keep neighbours apart only in the default order.
- E5: A drawing colour the browser cannot resolve on a chart or gauge falls back to Clear's value, as today; no
  chart or gauge is left undrawn.
- E6: A card that appears later (Network, openHAB, a new filesystem row, the per-core meters) takes its accent as
  soon as it is shown.

## Non-functional requirements

- N1: Everything in *Constraints* of #217 holds: no inline styles or scripts (CSP), no external resources or web
  fonts, no non-empty `innerHTML`, unchanged card structure, ids, layout mechanics, breakpoints and API.
- N2: No markup specific to the theme and no theme-specific branch in any script; the charts and gauges take their
  drawing colours from the element they draw on, so a card's colour reaches its canvas, with Clear's value as the
  fallback (#304 §8).
- N3: Contrast in both modes: text at least 4.5:1 (Console's text tokens); every accent at least 3:1 against
  the card background and against its tinted heading strip. With the values of #304 §2 the lowest are 3.68:1 (light
  cyan on the card) and 3.49:1 (light cyan on its strip), checked for this spec; the tinted track is decorative.
- N4: No accent is amber, orange, red or green, nor violet, indigo or magenta.
- N5: Choosing or leaving the theme changes only the appearance: polling, alerts, value levels and thresholds,
  layout, detail view and API-key handling behave identically in every theme.

## Acceptance criteria

The ids follow issue #304.

- AC1: The registry holds the theme `console-color` named "Console Color", fourth; it can be chosen in the
  "Customize dashboard" dialog and a stored choice is applied before the first paint (S1, E1).
- AC2: The theme has a light block and two identical dark blocks declaring every palette token; the tokens of
  #304 §2 have the values given there, every other token has its Console value (S2).
- AC3: In the `ok` level the fills of bars (RAM, swap, every filesystem), per-core meters and load gauge arcs are
  the card's accent and values stay in the text colour; at `warn` and `crit` text takes the ink colour and these
  fills the base colour. The CPU and temperature sparklines are in the card's accent at every level (S2, S3).
- AC4: Every Console rule of #219 (fonts, heading strips, radius, no shadows, dashed rows, segmented bars, stepped
  sparklines, gauge arc, badges, dialogs, footer) also applies to Console Color (S2, S6).
- AC5: Each card has a 2 px top border in its accent (the `warn` colour on the openHAB card in its warning state)
  and a heading strip tinted with its accent at `--strip-tint`; card icon and chevron are in the accent, and the
  hover/focus highlight of clickable cards uses it (S2, E2).
- AC6: Empty segments of the bars and of the per-core meters (`.core-bar`) are the track colour mixed with the card
  accent at `--track-tint`; fill and track segments stay aligned at every fill width (S4).
- AC7: Charts and gauges inside a card draw in that card's colours, with Clear's value as the fallback; the detail
  chart keeps the Console look and the openHAB chart draws RSS in the openHAB accent, heap muted, restarts in
  `warn` (S5, E5, N2).
- AC8: Network arrows, the Updates button border (label in the text colour) and the header cursor use the accents
  of #304 §9 (S6, E3).
- AC9: No accent is in the excluded hue ranges, and every accent reaches 3:1 against the card background and its
  tinted heading strip in both modes (N3, N4).
- AC10: Switching between Console Color and any other theme, and between light and dark while it is active,
  restyles the page and redraws every chart and gauge without a reload; a card shown later takes its accent at once
  (S7, E6).
- AC11: With Clear, Console or Berry active, the page looks and behaves exactly as before (S8, N5).
- AC12: No inline style or script is added and `app.js` assigns no non-empty `innerHTML` (N1). The existing tests
  under `internal/web` pass unchanged, except those that pin what this feature deliberately changes, which the
  Tester updates to the new state without weakening what they guard: the exact registry list (`theme_test.go`), the
  Console-scoping test and its documented rule (`palette_test.go`, `look_test.go`, `dashboard-look.md`: Console's
  rules may also be shared with Console Color, every selector of them still scoped to Console and its variants,
  [0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md)), and the
  source-text checks of the colour lookup in `chart.js` and `gauge.js` (`chart_test.go`, `gauge_test.go`).

## Out of scope

- Any change to the look of Clear, Console or Berry (S8).
- The sparkline caption, the header status dot and the OK/scale markers (#222–#224); once they land, their fills
  follow AC3.
- A colour assignment that keeps neighbours apart in a user-changed layout (E4); an animated cursor.
- Any new data or behaviour.

## Open questions

- The issue says the per-core meters follow the accent "when #221 lands". Answered: #221 landed (#308); the meters
  are part of AC3.
- Does a sparkline turn `warn`/`crit` (#304 §3 lists sparklines under fills)? Answered from the code: no theme
  colours a sparkline by level today (it always takes `--accent`), and #304 keeps levels as they are. Answered: sparklines
  are always in the card accent (§6).
- Where does the header `_` go when the host name is shown? Answered: after the whole title including the host
  name, as the mockup shows and as the title element contains it (E3).
- Does the openHAB warning border override the 2 px accent border? Answered: yes, from #304 §3 ("`warn` and `crit` still
  override the accent") (E2).
- The accented top border departs from [0039](../../docs/decisions/0039-card-colour-only-on-icon-chip.md) ("no
  coloured card border"), which was decided for Clear's default look. Answered: 0039 is unreleased (after `v1.4.1`)
  and 0043 already lets a theme choose its `ok` colour; the plan records the theme's decision in a new record and
  adjusts 0039's wording to Clear, without contradicting it.
- Do the issue's claims about today's code hold? Answered: yes — the renderers read `--accent`/`--ok-fill` from the document root
  today; `--card-accent` per card, the per-core meter fill and the openHAB legend already read the tokens a card
  override changes; in the default order consecutive cards never share an accent; the contrast values of N3 hold.

## Area documents

- `docs/areas/dashboard-look.md`: *Theme* lists Console Color as the fourth registered theme with its three blocks,
  its scoped rules and what it shares with Console; *Look* states its colour rule (ok fills in the card accent, ok
  text in `--text`), the accent top border, tinted strip and track, the accented icon, chevron, arrows, Updates
  border and header cursor, and that the canvas renderers take their colours from the element they draw on; the new
  decision record under *Related decisions*.
- `docs/areas/dashboard.md`, *Value coloring*: the `ok` colour in Console Color (fills in the card accent, text in
  `--text`); levels unchanged.
- `README.md`: light and dark screenshots of the theme beside the others, and Console Color in the feature list.

## Challenge

- MAJOR 1 (AC12 cannot hold with AC1, AC4, AC7, since tests pin the registry, the Console scoping and the colour
  lookup): accepted. Checked: `theme_test.go` pins the exact three-theme registry, `TestStyleCSS_ConsoleRulesScoped_AC12`
  (`palette_test.go`) fails a Console rule with another selector, `look_test.go` looks rules up by the Console scope,
  `chart_test.go` and `gauge_test.go` pin the current `themeColor` calls, and `dashboard-look.md` states that every
  Console selector starts with the Console scope. AC12 now names these as the tests the feature updates, and how the
  scoping rule changes; every other existing test passes unchanged.
- MINOR 1 (S3 contradicts the sparkline answer): accepted. S3 and AC3 now give `warn`/`crit` fills only to bars,
  meters and gauge arcs; sparklines stay in the card accent at every level.
- MINOR 2 (E2: what turns `warn`, and the specificity trap): accepted. E2 states that only the border changes. The
  plan names the theme-scoped rule that sets the top border of `.card-warn` to `--warn`, and the Tester asserts it,
  because the unscoped `.card-warn` loses to the scoped top-border rule.
- MINOR 3 (AC6 silent on `.core-bar`): accepted. The per-core meter track is tinted like the bar tracks (issue §5
  puts the per-core meters under *Bars*); S4 and AC6 name it.
- MINOR 4 (the Updates label turns the accent through `color: var(--accent)`): accepted. S6 and AC8 already demand
  the label in the text colour; the plan names the scoped rule and the AC8 test asserts it.
- MINOR 5 (a custom-property cycle between `.card`'s `--card-accent: var(--accent)` and a per-card `--accent:
  var(--card-accent)`): accepted as a plan requirement. The plan derives the per-card `--accent`/`--ok-fill` from the
  `.accent-*` tokens without a cycle, or adds a test that every `.card` has an `accent-*` class; no scenario changes,
  since every card has its own accent today.
