# 0051: Console Color's header cursor ends the heading line and has a plain-text fallback

- **Status:** Accepted
- **Date:** 2026-12-05
- **Area:** Dashboard look
- **Source:** Issue #317
- **Supersedes:** —

## Context

Console Color ([0048](0048-console-color-ok-in-per-card-accent.md), issue #304) draws a static `_` "after the title"
with `header h1::after`. The host name is rendered inside the `<h1>`, so the cursor follows the host name
(`PiMonitor (pi)_`), and nothing said whether that was meant. The rule uses the alternative-text syntax of `content`
(`"_" / ""`) to keep the glyph from assistive technology; an engine without that syntax drops the whole declaration
and draws no cursor. The theme may add no markup and no branch in `app.js`.

## Options considered

1. **Placement: at the end of the heading line, after the host name** — reads like a shell prompt, where the cursor
   stands where input would continue; the rule stays one `h1::after`, and the area document's "the header title ends
   with a static `_`" already describes it. Cost: the cursor moves with the length of the host name.
2. **Placement: right after "PiMonitor", before the host name** — a fixed product mark. Cost: a cursor in the middle
   of a line is not where a terminal draws one, and it needs a second rule (a flex `order` on the host name, or
   `:has()` with `.header-hostname::before`) for no gain the issue names.
3. **Fallback: a plain `content: "_"` before the alt-text declaration** — engines without the syntax keep the first
   declaration and draw the cursor, so the theme looks the same everywhere it renders. Cost: there a screen reader
   may read the `_` as part of the heading.
4. **No fallback, the cursor is absent in those engines** — no stray character for screen readers. Cost: the
   theme's look differs by engine without a visible reason.
5. **A drawn cursor (`content: ""` with a bottom border)** — never announced, drawn by every engine. Cost: not the
   `_` glyph that #304 and the issue specify; its width and baseline must be tuned to each font of the monospace
   stack instead of following the font.

## Decision

Options 1 and 3: the cursor stays the heading's `::after`, after the host name when it is shown and directly after
"PiMonitor" otherwise, and the rule declares `content: "_"` before `content: "_" / ""`. Placement and fallback are
stated in [Dashboard look](../areas/dashboard-look.md#look).

## Consequences

- In engines without the alternative-text syntax the `_` is drawn and may be announced; current Chrome, Firefox
  and Safari hide it.
- A later change that puts more text into the `<h1>` moves the cursor behind it; placing it elsewhere needs a new
  decision.
