# 0052: The sparkline caption's span runs from the earliest to the latest Pi timestamp, rounded

- **Status:** Proposed
- **Date:** 2026-12-06
- **Area:** Dashboard
- **Source:** Issue #222
- **Supersedes:** —

## Context

Issue #222 adds a caption under the CPU Usage and Temperature sparklines whose left part names the time the line
covers (`Last 5 min`). The issue leaves open whether the span is rounded or truncated to whole minutes. A full
window spans up to `history_window_minutes`: the server's series hold one poll interval less (59 min 55 s at the
defaults), the browser's window, grown by deltas and trimmed by age, up to exactly the window. The browser trims by
age only, so after a step of the Pi's clock a series need not be in time order, and a full window as received is
not trimmed at all, so a timestamp that does not parse can reach the plotted points.

## Options considered

1. **Latest minus earliest timestamp of the plotted points, rounded to whole seconds, then to whole minutes half
   up; empty when a timestamp does not parse** — a full window reads as configured (`Last 60 min`), a stepped clock
   never yields a negative span, a bad timestamp never yields `NaN`.
2. **Truncate to whole minutes** — a full default window would read `Last 59 min` most of the time.
3. **Last minus first point of the series** — simple, but a clock stepped back makes it negative (`Last -3 min`).
4. **The configured `history_window_minutes`** — the issue rules it out: shortly after a restart the line covers
   less.

## Decision

Option 1. The formats and the boundary cases are in [Dashboard](../areas/dashboard.md#rendering).

## Consequences

- A span longer than the window (a forward clock step, late ticks) is shown as measured; there is no hour unit, so a
  long window reads `Last 1440 min`.
- The span part can be empty while the range part is shown; a dashboard that receives only valid timestamps from
  PiMonitor's own server never shows that.
