# 0048: Console Color draws the `ok` level in a per-card accent from a cool palette

- **Status:** Accepted
- **Date:** 2026-12-04
- **Area:** Dashboard look
- **Source:** Issues #304, #318
- **Supersedes:** —

## Context

Console ([0043](0043-console-colour-only-for-warn-and-crit.md)) draws the `ok` level in the text colour, so every
card looks the same until a value needs attention. Issue #304 asks for a fourth theme, Console Color, that keeps
Console and tells the cards apart by colour, without a card colour that could be read as a level colour. Clear
dropped the coloured card border ([0039](0039-card-colour-only-on-icon-chip.md)) because ten strong hues competed
with `ok`, `warn` and `crit`; the levels and thresholds are shared by every theme.

## Options considered

1. **`ok` fills in the card's accent, accents only from blue, sky, cyan and teal; a 2 px top border, a tinted
   heading strip and a tinted track in that accent; `ok` text stays `--text`** — a card is recognisable by its hue,
   and no accent is near amber, red or green, so a `warn` or `crit` fill still stands out; Console's text rule is
   kept. Cost: fills of a healthy page are coloured again, and the coloured top border is the one 0039 removed
   from Clear.
2. **The accent only on icon and heading, `ok` fills in `--text` as in Console** — calmer. Cost: the issue asks for
   the fills in the accent; icon and heading alone carry too little colour to tell cards apart at a glance.
3. **Clear's per-card hues (violet, amber, green, pink …) on Console** — no new tokens. Cost: amber and green read as
   levels, and the page loses its one family of colours.

## Decision

Option 1. Within a card `--accent`, `--ok-fill` and the sparkline fill alpha are the card's, on `:root` they stay
Console's, so the detail chart, which is in no card, keeps the Console look; the accent values, the tints and the
rules per element are in [Dashboard look](../areas/dashboard-look.md#look).

## Consequences

- 0039's "no coloured card border" stays Clear's rule; Console Color is the one theme with one, and the openHAB
  card's warning border overrides it on all four sides.
- Neighbouring cards in a column differ in accent only in the default card order; a user-changed layout can put two
  cards of one accent next to each other.
- The lowest accent contrast is light cyan on its heading strip (3.49:1); a palette edit is held at 3:1 by a test.
- The card's fill alpha differs per mode, so it is a palette token of its own that every theme declares and only
  Console Color's card rule reads, and `themeNumber` reads it from the canvas like the colours (issue #318). Keeping
  Console Color's alpha on the root and documenting the detail chart's heavier fill was rejected: the issue asks
  for the Console look there, and the fill was the one part of that chart that missed it.
