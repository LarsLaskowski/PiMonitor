# 0049: Console's rules apply to every theme whose id is `console` or starts with `console-`

- **Status:** Accepted
- **Date:** 2026-12-04
- **Area:** Dashboard look
- **Source:** Issue #304
- **Supersedes:** —

## Context

Console Color (issue #304, [0048](0048-console-color-ok-in-per-card-accent.md)) takes every rule of Console unchanged
and adds a few of its own. Console's look is rules with about 70 selectors, each of which starts with
`:root[data-style="console"]` ([0038](0038-dashboard-mode-and-theme-as-token-overrides.md)). The issue leaves the
scoping to the plan and requires that Console looks exactly as before, with no theme-specific branch in a script.

## Options considered

1. **The attribute's prefix match `:root[data-style|="console"]` on Console's rules** — matches `console` and every id
   that starts with `console-`; one selector per rule, the specificity of an exact match, no comma in any selector.
   Cost: a future theme id starting with `console-` inherits Console's rules, so the convention is documented.
2. **A second selector per rule (`…="console"] X, …="console-color"] X`)** — explicit. Cost: about 70 selectors
   doubled, and every later Console rule has to remember the second one.
3. **`:root:is([data-style="console"], [data-style="console-color"])`** — one prefix. Cost: a longer prefix on
   every rule and a list to extend for each further variant (when this was decided, the CSS reader of the asset
   tests also split on the comma inside `:is()`; [0050](0050-dashboard-scripts-tested-in-headless-chromium.md)
   removed that limit).
4. **A copy of every Console rule under the Console Color scope** — independent themes. Cost: about 300 duplicated
   lines that drift apart.
5. **A base-theme field in the registry that `theme-init.js` writes to a second attribute** — general. Cost: a
   script change beyond the colour lookup the issue allows, and a new attribute to apply before the first paint.

## Decision

Option 1. Console's non-palette rules are scoped with `:root[data-style|="console"]`, its palette blocks stay exact
(`="console"`), and Console Color's own palette blocks and rules use `:root[data-style="console-color"]`, placed after
Console's rules. The rules are in [Dashboard look](../areas/dashboard-look.md#theme).

## Consequences

- A theme id that starts with `console-` is a Console variant; any other new theme id must not. A test enforces it
  (issue #314, `internal/web/theme_test.go`): a registered id starting with `console-` must be on the test's list of
  Console variants, every listed variant must be registered, and no selector of `style.css` uses the prefix match on
  `data-style` with a value other than `console`. A new variant is added to that list on purpose.
- The asset tests' Console scope is the prefix selector; Console Color's rules are checked under their own scope.
