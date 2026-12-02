# 0046: A per-core meter's fill is one custom property that each theme maps to its geometry

- **Status:** Accepted
- **Date:** 2026-12-02
- **Area:** Dashboard look
- **Source:** Issue #221
- **Supersedes:** —

## Context

Issue #221 replaces the per-core text line of the CPU Usage card with one meter per core, drawn by every theme
from one DOM and with no theme branch in the page script. Clear and Console fill a horizontal bar, Berry a vertical
bar from the bottom. The existing bars set their extent as `style.width` from the script; the Content-Security-Policy
allows that (CSSOM) but no inline `style` attribute in markup. An inline `width` overrides any stylesheet rule that is
not `!important`, and Berry's rules use no `!important` ([Dashboard look](../areas/dashboard-look.md#theme)). Two Console and
Berry layout rules also depend on the number of cores (two columns above eight cores; Berry's block moves below the
value above four).

## Options considered

1. **The script sets one custom property with the clamped percentage, each theme turns it into a width or a
   height** — one script path for every theme; the transition applies to the computed width or height. Cost: the
   fill rule of every theme must read the property, which a stylesheet test can check.
2. **The script sets `style.width` as the existing bars do** — no new mechanism. Cost: Berry cannot turn it into a
   height without `!important` or a theme branch in the script, both excluded.
3. **The script sets a `transform: scaleX/scaleY` factor** — cheap to animate. Cost: scaling distorts Console's
   segments and the rounded ends of Clear's and Berry's bars, and the axis still differs per theme.
4. **Core-count layout rules by a count attribute or class the script sets** (for example a "many cores" class) —
   instead of selectors on the number of list items. Cost: puts theme layout thresholds (four, eight) into the script.

## Decision

Option 1: the script writes the value clamped to 0 … 100 as the custom property `--meter-fill` on each meter's fill
element, and the stylesheet of each theme maps it to the fill's width or height. Layout rules that depend on the core
count select on the number of list items in the stylesheet (`:has()` with `:nth-child`), not on anything the
script sets. The rules are in [Dashboard look](../areas/dashboard-look.md#look).

## Consequences

- A future theme draws the meters without touching the script; a new orientation is one fill rule.
- The existing bars keep `style.width`; moving them to the same property is possible later but not part of #221.
- The count-dependent layouts need a browser with `:has()` support. Without it Console keeps one column and Berry
  keeps the block beside the value, where it still wraps when it does not fit, so a browser without `:has()` loses
  only the denser Console layout and Berry's move below the value.
