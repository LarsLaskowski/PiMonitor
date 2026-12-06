# 0056: The Console `OK` marker is the alert badge at level `ok`, visual only, and Load Average has none

- **Status:** Accepted
- **Date:** 2026-12-06
- **Area:** Dashboard
- **Source:** Issue #224
- **Supersedes:** —

## Context

Console colours only `warn` and `crit` ([0043](0043-console-colour-only-for-warn-and-crit.md)), so a healthy card
says nothing about its state. Issue #224 asks for an `OK` marker in the headings of the cards that can alert. The
dashboard has two notions of state: the instantaneous value colouring and the debounced alert state of
`GET /api/v1/alerts`, shown as a badge only at `warn` and `crit`. The mockup also draws the marker on Load Average,
which has no alert state. Assistive-technology output must not depend on the theme, and the badge's text is read in
the plain `<h2>` headings of Filesystems and openHAB.

## Options considered

1. **The existing badge renders the level `ok` too; theme CSS shows it only in Console and its variants; the `ok`
   badge is hidden from assistive technology** — one DOM, no theme branch in `app.js`, no second indicator; a card
   whose metrics the report does not list shows nothing. Cost: the badge element now carries a class in Clear and
   Berry that only CSS keeps invisible.
2. **A marker derived from the value colouring** — available for Load Average too. Cost: a heading would say `OK`
   for a state no one evaluated, and a value could flip it before its alert fires, blurring the two notions.
3. **A separate marker element next to the badge** — independent styling. Cost: a second element per card kept in
   step with the badge, and two indicators of one state.
4. **The `ok` marker read by assistive technology** — screen readers learn that a card is evaluated. Cost: the plain
   headings would read `OK` in Console and nothing in Clear and Berry, so the output would depend on the theme.

## Decision

Option 1: the `OK` marker is the alert badge at level `ok`, shown by Console's CSS only, hidden from assistive
technology in every theme, and Load Average, which has no alert state, gets none. The rules are in
[Dashboard](../areas/dashboard.md#alerts) and [Dashboard look](../areas/dashboard-look.md#look).

## Consequences

- Alert semantics and the banner are unchanged; only the badge's `ok` rendering is new.
- A marker on Load Average needs an alert state for the load average first (an alert engine and API change).
- A further theme shows the marker only by a rule of its own (or by its `console-` id prefix,
  [0049](0049-console-rules-shared-by-id-prefix.md)).
