# 0045: Berry's light `ok` ink is one step darker than the issue's palette

- **Status:** Accepted
- **Date:** 2026-11-30
- **Area:** Dashboard look
- **Source:** Issue #220
- **Supersedes:** —

## Context

Issue #220 gives Berry's light `--ok-ink` as `#15803d`, Clear's value, and asks for text contrast of at least 4.5:1.
Berry draws the Pi-hole status as a pill: `ok` ink on `--ok` at 16 % inside an inset tile on `--bg`. With `#15803d`
that pair reaches only 3.79:1 (4.20:1 over `--card-bg`), and since `--ok-ink` on plain `--bg` is already 4.47:1, no
lighter tint can fix it. Every other pair of the issue's palette passes.

## Options considered

1. **A darker ink, `#166534`, in Berry's light blocks only** — the next darker green of the same family; every `ok`
   text pair passes (5.38:1 on the pill tint over `--bg`). Cost: a documented departure from the issue's table for one
   token.
2. **The `ok` pill's text in `--text`** — no new value. Cost: the pill's text loses its level colour, unlike the
   `warn` pill beside it.
3. **Accept 3.79:1** — the issue's value. Cost: text below the contrast the issue itself requires.

## Decision

Option 1, chosen by the Product Manager: Berry's light `--ok-ink` is `#166534`; its dark `--ok-ink` and every other
token keep the issue's values. The palette is in [Dashboard look](../areas/dashboard-look.md#theme).

## Consequences

- Clear and Console keep `#15803d`; the contrast test computes Berry's pairs from its own blocks, pill and banner
  tints included, so a later palette edit cannot drop below 4.5:1 unnoticed.
