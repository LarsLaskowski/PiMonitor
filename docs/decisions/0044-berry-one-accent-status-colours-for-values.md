# 0044: Berry uses one accent colour; status colours stay reserved for values

- **Status:** Accepted
- **Date:** 2026-11-30
- **Area:** Dashboard look
- **Source:** Issue #220
- **Supersedes:** —

## Context

The theme Berry (issue #220) is a soft look built around one raspberry accent. Clear gives every card a colour of its
own on its icon chip ([0039](0039-card-colour-only-on-icon-chip.md)), and Console draws the `ok` level in the text
colour ([0043](0043-console-colour-only-for-warn-and-crit.md)). Berry's accent is a red, and so is `crit`: if the
accent also coloured values, bars or gauge arcs, a reader could not tell a healthy value from a critical one by colour.
The levels and thresholds are shared by every theme and must not change.

## Options considered

1. **One accent for every piece of chrome, the status colours only for values, fills and arcs, as in Clear** — the
   logo, the icon chips, the sparklines, links, the primary buttons and the focus rings take `--accent`; every
   `--accent-<card>` token equals it; values, bars and gauge arcs keep Clear's green, amber and red. Cost: the cards
   lose the colour cue that tells them apart in Clear.
2. **Clear's per-card colours with Berry's shapes** — keeps the cue. Cost: ten hues beside the accent, the opposite of
   the single-accent look the issue asks for.
3. **The accent also for values in the `ok` level, as Console uses its text colour** — the calmest page. Cost: a
   raspberry `ok` value beside a red `crit` value differ by hue alone, which the issue forbids.

## Decision

Option 1. While Berry is active every chrome element that is coloured takes `--accent`, and values, bar fills and gauge
arcs take the status colour of their level exactly as in Clear; the accent is never the colour of a value, a fill or
an arc. The rules are in [Dashboard look](../areas/dashboard-look.md#look).

## Consequences

- The icon-chip rule of 0039 still holds: the chip shows the card's colour token, which in Berry is the accent.
- Wherever `crit` appears in Berry it is carried by text as well (a value, a badge, the banner), so the two reds never
  stand alone.
- The sparklines and the openHAB memory chart are drawn in the accent: they show a trend, not a level.
