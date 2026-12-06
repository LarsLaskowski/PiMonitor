# 0043: In Console, colour is reserved for `warn` and `crit`

- **Status:** Accepted
- **Date:** 2026-11-29
- **Area:** Dashboard look
- **Source:** Issue #219
- **Supersedes:** —

## Context

The theme Console (issue #219) is a dense, instrument-panel look. In Clear a value in the normal range is green
(`--ok-ink` for text, `--ok` for fills), and every card has its own colour on its icon chip
([0039](0039-card-colour-only-on-icon-chip.md)), so a page in good health is full of colour, and a `warn` stands out
less than it could. The levels and thresholds are shared by every theme and must not change.

## Options considered

1. **`ok` in the text colour, colour only for `warn` and `crit`** — text and fills of the `ok` level take `--text`,
   `warn` and `crit` keep their ink and base colours; green remains only as small status dots: the Pi-hole status dot, the header status dot of the polling state (issue #223), as the header is no card, and the square of the `OK` marker in the heading of an alert-capable card (issue #224, [0056](0056-ok-marker-renders-alert-badge-level-ok.md)), whose text stays `--muted`. Anything
   coloured needs attention. Cost: a healthy value no longer says "healthy" by colour, and a fill token of its own
   (`--ok-fill`) is needed, because `--ok` stays green for the dot.
2. **`ok` in a muted green, as a quieter Clear** — keeps the colour cue. Cost: three hues still compete on every card,
   which is the opposite of the look the issue asks for.
3. **`ok` in `--muted`** — even calmer. Cost: values and bars, the content of the page, would be drawn in the
   secondary text colour and lose contrast against the labels around them.

## Decision

Option 1. In Console the `ok` level is drawn in `--text` for text and in `--ok-fill` (equal to `--text`) for bars and
gauge arcs; `warn` and `crit` are unchanged. The rules are in [Dashboard](../areas/dashboard.md#value-coloring).

## Consequences

- The level of every value is still computed as in Clear; only the colour of `ok` differs per theme, so the alert
  engine and the dashboard keep agreeing.
- Console sets every per-card accent token to its `--text` value and its chip tint to `0%`: the icon-chip rule of
  0039 still holds, but shows no colour.
- Colour that marks an event keeps its level colour: the restart markers of the openHAB memory chart stay `--warn`.
  Text that had no level colour before (the gauge value) gets none; the new-version column of the updates list,
  green in Clear, is `--text`.
- A later theme picks its own `ok` colour through `--ok-fill` (the gauge arc), a scoped `.bar-fill` rule and its scoped text rules; Clear's `--ok-fill` equals its `--ok`, which Clear's bars keep.
