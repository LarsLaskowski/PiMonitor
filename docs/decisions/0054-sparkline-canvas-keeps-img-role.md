# 0054: The sparkline canvases keep their image role despite SonarQube's role rules

- **Status:** Accepted
- **Date:** 2026-12-06
- **Area:** Dashboard
- **Source:** Issue #222 / PR #337
- **Supersedes:** —

## Context

Feature #222 exposes each sparkline canvas of the CPU Usage and Temperature cards as an image named
`CPU usage history` / `Temperature history` and described by its caption (spec AC8), written as
`<canvas role="img" aria-label="…" aria-describedby="…">` in `internal/web/assets/index.html` and pinned by
`TestBrowser_SparkCaptionAccessible_AC8` through the browser's accessibility tree. This is the pattern the HTML and
ARIA references give for a canvas that draws a picture. SonarQube Cloud reports it on both canvases with
`Web:S6843` (an interactive element given a non-interactive role: the rule counts every `canvas` as interactive,
these two take no input) and `Web:S6819` (use `<img>` or `<svg>` instead of the `img` role: the sparkline is drawn
at run time, so `<img>` cannot hold it). No local analyzer reports either rule, and the Sonar gate fails on every open
issue. The same trade-off for the per-core list is [0047](0047-per-core-list-keeps-explicit-list-role.md).

## Options considered

1. **Keep the markup and ignore `Web:S6843` and `Web:S6819` for `internal/web/assets/index.html` in
   `sonar-project.properties`** — AC8 and its test stay as they are, and the exception is in the repository, reviewed
   and applied to every analysis. A later real finding of either rule in the same page is hidden as well.
2. **Wrap the canvas in a `<div role="img">` with the name and description, the canvas `aria-hidden`** — clears
   `Web:S6843` only: `Web:S6819` reports the `img` role on any element. It still needs the ignore entry, adds markup
   and changes the AC8 test.
3. **`<figure>` with a `<figcaption>`, amend AC8** — the canvas becomes a figure, not an image: a changed
   criterion of an approved spec for the analyzer's sake, and screen readers announce the two kinds differently.
4. **Draw the sparklines as `<svg>`** — answers `Web:S6819` properly, but rewrites the sparkline drawing code of
   both cards: far outside the feature.
5. **Mark the four issues *Accepted* in SonarQube Cloud** — nothing in the repository shows it, it depends on
   the account's permissions, and a moved line can reopen it. Kept only as the fallback if option 1 does not take
   effect on the pull request analysis (as in 0047).
6. **Set the role from `app.js`** — hides the attribute from the rule instead of answering it (rejected in 0047 too).

## Decision

Both sparkline canvases keep `role="img"` with `aria-label` and `aria-describedby`; `Web:S6843` and `Web:S6819`
are ignored for `internal/web/assets/index.html` only, through two more `sonar.issue.ignore.multicriteria` entries
in `sonar-project.properties`, whose comment links this record. The behavior stays as the
[Dashboard](../areas/dashboard.md) area document states it.

## Consequences

A canvas given a non-interactive role or an `img` role added to `index.html` later is not reported; the entry for the
two rules among the Sonar rules not reported locally (*Analyzer gate* in `.squad/stack.md`) tells authors where the
exception applies. Elements built in `app.js` are still analyzed. Revisit if the sparklines move to `<svg>`: then the
role, both ignore entries and this record go.
