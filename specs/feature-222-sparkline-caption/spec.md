# Spec: Caption under the CPU Usage and Temperature sparklines

Source: Issue #222
Status: Approved by Lead

## Problem

The sparklines of the CPU Usage and Temperature cards have no scale and no label. A viewer cannot tell whether a line
covers one minute or one hour, nor whether a bump is 2 % or 60 %: the temperature sparkline scales to its own minimum
and maximum, so a 0.5 °C wobble and a 20 °C climb look the same. Minimum and maximum exist today only in the detail
view's statistics line, after opening a dialog. The canvas carries no text alternative, so assistive technology gets
nothing from the chart.

## Scenarios

- S1: Given the CPU history holds at least two points, the oldest 4 min 55 s before the newest, with a lowest value of
  12.4 and a highest of 30.6, when the dashboard draws the CPU sparkline, then one row directly below it reads
  `Last 5 min` at its left end and `min 12 · max 31 %` at its right end (whole percent, Q3).
- S2: Given the temperature history holds at least two points spanning 4 min 55 s, lowest 46.2, highest 49.1, then the
  row below the Temperature sparkline reads `Last 5 min` and `min 46.2 · max 49.1 °C`.
- S3: Given the dashboard (or the service) was restarted shortly before, so the history spans 1 min 50 s, the caption
  reads `Last 2 min`, not the configured `history_window_minutes`; with a span of 40 s it reads `Last 40 s`.
- S4: Whenever a sparkline is redrawn — every history poll, a theme or light/dark switch, a card revealed by the
  layout dialog or its reset — its caption is rewritten from the same points in the same step, so line and caption
  never describe different data. No additional API request is made.
- S5: A screen-reader user reaches each sparkline as an image named `CPU usage history` or `Temperature history`
  whose description is the caption text, and reads the caption as plain text directly after the chart.
- S6: The caption looks as the active theme says (*Rendering per theme* in the issue): Clear 12 px, `--muted`, 6 px
  below the sparkline; Console (and its variant Console Color) monospace 11 px, uppercase by CSS, letter-spacing
  0.06em, `--muted`, reading `LAST 5 MIN` · `MIN 12 · MAX 31 %`; Berry 12 px, `--muted`, 8 px below the sparkline.
  The text content is the same in every theme.

## Errors and edge cases

- E1: A series with fewer than two points (first tick after a start without persisted history): the sparkline draws
  nothing and its caption is empty and takes no vertical space — no `min – · max –`. Each card decides on its own
  series.
- E2: No thermal zone: the Temperature card shows `n/a`, its series stays empty ([0003](../../docs/decisions/0003-failed-reading-leaves-history-gap.md)),
  so its caption is empty by E1.
- E3: Failed readings leave gaps (no point is recorded for them, [0003](../../docs/decisions/0003-failed-reading-leaves-history-gap.md)):
  the span is still measured from the earliest to the latest timestamp held, and minimum and maximum are taken over
  the points present.
- E4: Rounding of the span (Q1): the span is first rounded to whole seconds; below 60 s it reads `Last <s> s`,
  otherwise `Last <n> min` with n the seconds divided by 60, rounded half up. 4 min 29 s → `Last 4 min`, 4 min 30 s →
  `Last 5 min`, 59.6 s → 60 s → `Last 1 min`. Long windows stay in minutes (`Last 1440 min`); there is no hour unit.
- E5: A browser clock that is off by minutes or hours does not change the span; the span is measured between the
  points' own timestamps (the Pi's clock).
- E9: The Pi's clock stepped, so the series is no longer in time order (a step back) or covers more than
  `history_window_minutes` (a step forward, or late ticks: retention is by count, [History](../../docs/areas/history.md)):
  the span is the latest minus the earliest timestamp among the plotted points, never negative, and a span longer
  than the window is shown as measured. The caption never reads a negative span.
- E10: A plotted point whose timestamp does not parse: the span part is left empty, the range part is still shown;
  the caption never reads `NaN` or any other non-numeric span.
- E6: A flat series (minimum equals maximum) shows both equal values, for example `min 47.0 · max 47.0 °C`.
- E7: A caption that had text and whose series drops below two points (a full resync after a restart without
  persisted history) becomes empty and collapses on that redraw.
- E8: A card too narrow for both parts on one row wraps the right part onto a second line, in every theme; no text is
  cut off or overlaps.

## Non-functional requirements

- N1: No API or configuration change and no additional request; the caption uses only the history the browser holds.
- N2: The caption's text is inserted as text nodes only; no inline style and no non-empty `innerHTML`, so the
  dashboard keeps running under the existing Content-Security-Policy (`style-src 'self'; script-src 'self'`).
- N3: One DOM for all themes; the page script holds no per-theme branch for the caption.
- N4: Caption text reaches a contrast of at least 4.5:1 against the card background in every theme and mode.
- N5: Digits are tabular, so the caption does not jitter between polls.
- N6: The sparklines' scaling is unchanged (CPU fixed 0 … 100, temperature auto-scaled).

## Acceptance criteria

- AC1: With at least two points in the CPU series, the CPU Usage card shows a caption directly below its sparkline
  with the span at the left end and `min <a> · max <b> %` at the right end, the unit once at the end, each number
  the raw value rounded to whole percent (S1).
- AC2: With at least two points in the temperature series, the Temperature card shows a caption directly below its
  sparkline with the span at the left end and `min <a> · max <b> °C` at the right end, one decimal, the unit once at
  the end (S2, E6).
- AC3: The span is the latest minus the earliest timestamp among the points the sparkline plots (whatever their
  order in the series), shown as E4 says; it depends neither on the browser's clock nor on `history_window_minutes`,
  is never negative, and is left empty when a plotted timestamp does not parse (S3, E4, E5, E9, E10).
- AC4: Minimum and maximum are those of exactly the points the sparkline plots; a gap in the series changes neither
  span end nor adds a value (E3).
- AC5: With fewer than two points — the Temperature card without a thermal zone included — the caption is empty and
  takes no vertical space, also when it had text before (E1, E2, E7).
- AC6: Every redraw of a sparkline (history poll, theme or mode switch, layout reveal or reset) rewrites its caption
  from the same points, without an additional API request and without a change to the line's scaling (S4, N1, N6).
- AC7: For the same set of points, the number parts (without unit) of the caption's minimum and maximum match those
  of the detail view's statistics line: for temperature identical, produced by the one number formatting the detail
  view uses, with the unit appended separately; for CPU the same raw values rounded to whole percent where the detail
  view shows one decimal, the documented exception of Q3 (S1, S2).
- AC8: Each sparkline canvas is exposed to assistive technology as an image named `CPU usage history` or
  `Temperature history` and described by its caption, which follows it in the reading order (S5).
- AC9: The caption is styled per theme as S6 says, wraps as E8 says, its text is identical in every theme, its digits
  are tabular and its contrast is at least 4.5:1 in every theme and mode (S6, E8, N3, N4, N5).
- AC10: The caption's text is set as text only; no inline style and no non-empty `innerHTML` is added (N2).

## Out of scope

- Axis labels, grid values or tooltips on the sparkline.
- The average in the caption (the detail view has it).
- Captions for the detail chart or the load gauges; the detail view's statistics line is unchanged (Q3).
- Sparklines for further metrics.
- An hour unit for long spans (E4).

## Open questions

- Q1: Rounding of the span — `Last 5 min` (rounded) or `Last 4 min` (truncated) for 4 min 40 s? Answered: rounded, as
  E4 says. A full window spans up to `history_window_minutes`: the server's series hold at most
  `history_window_minutes` × 60 / `poll_interval_seconds` points ([History](../../docs/areas/history.md)), one poll
  interval short of the window (59 min 55 s at the defaults of 60 min and 5 s), while the browser's window, grown by
  deltas and trimmed by age, keeps points back to exactly the window. Truncation would show `Last 59 min` for a full
  default window most of the time; rounding shows `Last 60 min`. The seconds are rounded first so that 59.5 s and more
  never read `Last 60 s`.
- Q2: May Console drop the word `Last` visually? Answered: no, Console reads `LAST 5 MIN`. Dropping it needs the word
  in its own element hidden by a Console rule, so the visible text would differ from what assistive technology reads;
  the issue's fallback keeps both the same.
- Q3: CPU number format. The issue asks for whole percent in the caption (`min 12 · max 31 %`, and its first comment
  calls this compact format binding) and also for the very formatting function of the detail view's statistics
  line (AC7), which today formats CPU with one decimal and the unit on every value (`min 12.4 % · … · max 30.6 %`,
  shared with Memory). Both cannot hold. Answered: by the Product Manager, option (a) — the CPU caption shows the
  raw minimum and maximum rounded to whole percent, the detail view stays unchanged; AC7 holds fully for temperature
  and for CPU as the same raw values, rounded (13 in the caption beside 12.6 in the detail view).
- Q4: Which themes does section 4 of the issue cover now? Answered: from the code, Clear, Console with its variant
  Console Color, and Berry all exist on `main`, so every theme's caption styling is built in this feature; Console
  Color takes Console's.

## Area documents

- `docs/areas/dashboard.md`, *Rendering*: the caption under the CPU Usage and Temperature sparklines — its two parts
  and their formats, the span between Pi timestamps with the rounding of E4, minimum and maximum over the plotted
  points, the empty rule, redraw together with the line, and the canvas's accessible name and description.
- `docs/areas/dashboard-look.md`, *Look*: the caption's styling per theme (size, font, case, spacing, gap below the
  sparkline, wrapping, tabular digits).

## Challenge

- 1 (major) — span undefined after a clock step or with an unparsable timestamp: accepted. Confirmed in the code:
  `trimHistoryWindow` cuts by age only and `pointTime` returns `NaN` for an unparsable `t`. The span is now the latest
  minus the earliest plotted timestamp (never negative), a span beyond the window is shown as measured, and an
  unparsable timestamp leaves the span part empty: new E9 and E10, AC3 reworded, E3 aligned.
- 2 (minor) — AC7 "formatted identically" clashes with the unit once at the end: accepted. AC7 now compares the
  number parts only; for temperature the caption uses the one number formatting of the detail view with the unit
  appended separately, CPU is the documented exception of Q3. A structural check therefore covers the temperature
  path only.
- 3 (minor) — Q1's full-window reasoning was inexact: accepted. The browser keeps points back to exactly
  `history_window_minutes`, so Q1 now says a full window spans "up to" the window; the conclusion (rounded) stands,
  and no test may assume a full window spans at most one poll interval less than the window.
