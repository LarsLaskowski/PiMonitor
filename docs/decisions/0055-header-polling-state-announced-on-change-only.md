# 0055: A change of the polling state is announced through a separate status region, once per change

- **Status:** Proposed
- **Date:** 2026-12-06
- **Area:** Dashboard
- **Source:** Issue #223
- **Supersedes:** —

## Context

The header subtitle says whether the dashboard's data is current (`Last updated <time>`, `Connection error`,
`API key required`), but it is no live region, so a screen reader user is not told when the connection drops. The
issue asks for a polite announcement of a change of state only: the subtitle's text changes on every successful
poll (the time), and announcing it every few seconds would drown everything else. Each failing poll also rewrites
`Connection error`.

## Options considered

1. **`aria-live="polite"` on the subtitle** — no new element. Cost: every new time is announced.
2. **Set `aria-live` on the subtitle only for the write that changes the state** — no new element. Cost: screen
   readers track live regions that exist before the change; switching the attribute and the text in one step is
   announced unreliably.
3. **A separate visually hidden `role="status"` element that the state setter writes only when the state
   changes, and empties when it does not** — announces exactly the changes. Cost: one hidden element; right after a
   change a screen reader that reads the page linearly meets the text twice until the next poll empties it.
4. **No announcement, the rejection recorded** — what the issue allows when no way is found. Cost: the drop of the
   connection stays silent.

## Decision

Option 3. The setter of the polling state writes the subtitle text into the status region when the state changes,
except the first `loading` to `ok` at page load, and writes an empty text otherwise; what is announced is in
[Dashboard](../areas/dashboard.md#rendering).

## Consequences

- Only a metrics poll outcome and the `401` path set the state; the repaint after a theme or mode change no longer
  rewrites the subtitle, which before silently replaced `Connection error` by a stale `Last updated` and would now
  announce a recovery that never happened.
- Emptying the region is not announced (the default `aria-relevant` covers additions and text).
- A time-based `stale` state would be one more state of the same setter and is announced the same way.
