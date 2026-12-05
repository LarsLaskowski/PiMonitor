# 0038: Dashboard "mode" is light or dark, a "theme" is a set of custom-property overrides

- **Status:** Accepted
- **Date:** 2026-11-28
- **Area:** Dashboard look
- **Source:** Issue #217, issue #218, issue #219, issue #220
- **Supersedes:** —

## Context

Until v1.4 the dashboard called its light/dark palette switch the "theme" (`pimonitor-theme`, `data-theme`, the
header button). Issue #217 introduces the visual design Clear, and later issues of the v1.5.0 milestone add the
designs Console and Berry and a selection between them, each in a light and a dark variant. Two concepts now need two
names, and each design has to be swappable without touching the markup or the scripts. The page runs under
`style-src 'self'`, so no style can be injected at run time.

## Options considered

1. **"Mode" for light/dark, "theme" for the design; every colour, radius, shadow, padding and gap a custom property
   on `:root`, defined in a light block and two identical dark blocks** — a theme becomes a set of overrides of
   these properties; canvas widgets read the same properties when they draw. Cost: more tokens, and the two dark
   blocks must be kept identical (guarded by a test).
2. **Keep "theme" for light/dark and call the designs "skins"** — no rename in the documentation. Cost: the stored
   key and the attribute keep a name that no longer matches the user-facing concept of the milestone's issues.
3. **One stylesheet per design** — each design free in its rules. Cost: three copies of every layout rule to keep in
   step, more embedded bytes on a Pi Zero, and a design switch that reloads a stylesheet.
4. **Each further theme's override blocks in a file of its own, linked statically after `style.css`** (issue #218)
   — a theme is reviewed in one file. Cost: one more request revalidated on every load per theme, a link and asset
   tests per file, and the token key set test reads several files; the blocks are short, so `style.css` keeps them
   after Clear's palette.
5. **Everything a theme changes as a token, so a theme is palette blocks only** (considered for Console, issue #219)
   — no theme ever adds a rule. Cost: Console changes fonts, border styles, bar patterns, heading layout and hidden
   elements; about thirty more tokens would enter all three blocks of every theme, Clear's included, where most
   name a property Clear does not use.
6. **A value that differs between a theme's modes as a new token read by the unscoped rule** (considered for Berry,
   issue #220, whose card border is invisible in light and a hairline in dark mode, and whose badge tint is 16 % in
   light and 18 % in dark mode) — Clear and Console get the token with the value their rule had, so their look stays.
   The alternative, a scoped rule per mode, repeats each rule three times (light, explicit dark, OS dark).

## Decision

Option 1. Light/dark is the *mode*; its storage key `pimonitor-theme` and attribute `data-theme` keep their names,
since renaming them would reset every stored choice. The look is described in
[Dashboard look](../areas/dashboard-look.md#look); the per-card colours are tokens of the palette blocks like every other
colour. What a theme changes beyond a token value (a font family, a dashed border, a segmented bar, a hidden element)
is a rule scoped to `:root[data-style="<id>"]` that uses only tokens (issue #219); a value that differs between a
theme's modes is a token, which an unscoped rule may read when every other theme's blocks give it that rule's former
value (option 6, issue #220).

## Consequences

- A later theme adds override blocks — light, explicit dark and OS dark under its `data-style` value
  ([0041](0041-theme-choice-per-browser-as-pimonitor-style.md)) — to `style.css`, after Clear's palette, and its
  scoped rules after those; `style.css` holds no colour literal outside the palette blocks, and no unscoped rule
  changes for a theme other than Clear, so a mode switch still changes tokens only. The page has one DOM for every theme: no per-theme markup and
  no per-theme HTML rendering in `app.js`.
- Canvas widgets take a theme's differences only from custom properties; every one they read is a palette token of
  every theme in every mode, so every theme's effective palette holds one shared token key set — for a Console variant,
  Console's block of the mode overlaid by the variant's own, which holds only the tokens that differ (issue #218,
  [0042](0042-theme-registry-in-theme-init-js.md), [0049](0049-console-rules-shared-by-id-prefix.md)).
- The stored key keeps the old word: code and documentation say "mode" and name the key as it is.
