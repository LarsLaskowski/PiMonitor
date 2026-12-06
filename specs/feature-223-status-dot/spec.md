# Spec: Polling state as a status dot next to "Last updated"

Source: Issue #223
Status: Approved by Lead

## Problem

The header subtitle (`#header-subtitle`) is the dashboard's only sign of whether its numbers are current. It reads
`Loading…`, `Last updated <time>`, `Connection error` or `API key required`, always in the same small `--muted`
text. After a failed metrics poll every card keeps its last values ([Failures](../../docs/areas/dashboard.md#failures)),
so a stale page looks like a healthy one, especially from a distance (a wall display, a phone at arm's length). The
subtitle is no live region today (`index.html`), so a screen reader user is not told when the connection drops.
The binding specification is the issue text; the mockups in `docs/design/v1.5.0/` only illustrate it.

## Scenarios

- S1: Given the page has just loaded, when no metrics poll has answered yet, then a grey (`--muted`) dot in the `loading`
  state stands before `Loading…`.
- S2: Given any state, when a metrics poll succeeds, then the dot is `ok` (green) and the subtitle reads
  `Last updated <time>`; at each further successful poll only the time changes.
- S3: Given the dot is `ok`, when a metrics poll fails for a reason other than `401` (network error, `5xx`, the
  `503` of the concurrency limit, an answer the page cannot render), then the dot is `error` (red) and the subtitle
  reads `Connection error`; the cards keep their values. The next successful metrics poll returns both to `ok`.
- S4: Given the server requires an API key the browser does not have, when a metrics or alerts poll answers `401`,
  then the dot is `auth` (amber), the subtitle reads `API key required` and the key dialog opens. After a key is
  accepted and the reload's metrics poll succeeds, the dot is `ok`.
- S5: Given a screen reader, when the state changes into `error` or `auth`, or from one of them back to `ok`, then
  the new subtitle text is announced once, politely; while the state stays `ok`, the new time of each poll is not
  announced, and neither is the same state again (each failing poll rewrites `Connection error`). If the plan finds
  no way to achieve this, nothing is announced and the reason is recorded (AC10).
- S6: Given any of the four themes and either mode, the dot looks as its theme says (N2) and tells the same state as
  the text beside it; assistive technology does not see it.

## Errors and edge cases

- E1: A failed history poll (including `401`) and a failed alerts poll other than `401` change neither dot nor
  subtitle, as they do not change the subtitle today.
- E2: A `401` from the openHAB poll already sets the subtitle to `API key required` today (`pollOpenHAB` calls
  `openAPIKeyModal`); because the dot follows the subtitle, it shows `auth` there too. The issue's table names only
  metrics and alerts; this is today's behavior, not a new rule.
- E3: While the key dialog is open, a further `401` changes nothing (`openAPIKeyModal` returns early); a metrics poll
  failing for another reason sets `Connection error` and `error`, as the subtitle does today.
- E4: A page loaded hidden sends no request until first shown ([decision 0031](../../docs/decisions/0031-dashboard-loaded-hidden-defers-initial-load.md)),
  so it stays `loading` until then. A page hidden later keeps its last state; on return the immediate metrics poll
  updates it. No `paused` state exists.
- E5: Without JavaScript the page shows the static `Loading…` with the dot in `loading` (the dot's initial state is
  in `index.html`).
- E6: A theme change, a mode change or a change of the OS colour scheme (with no stored mode) repaints the cards
  from the last snapshot. Today that repaint also rewrites the subtitle to `Last updated <time of that snapshot>`
  (`repaintCanvases` → `renderMetrics`), so a `Connection error` or `API key required` silently turns into a stale
  "Last updated". From now on a repaint changes neither the dot nor the subtitle: only a metrics poll outcome (and a
  `401`, E2) sets them, so the page keeps showing `error` or `auth` until a poll succeeds.

## Non-functional requirements

- N1: No API, configuration, request or polling change; the subtitle texts and when they appear are unchanged, except
  that a repaint no longer overwrites `Connection error` or `API key required` (E6).
- N2: Appearance by theme CSS only, one DOM, no per-theme branch in `app.js`: Clear and Berry an 8 px circle,
  Console and Console Color (a Console variant, [0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md))
  a 7 px square; 8 px before the subtitle text, vertically centred on it. Colours per AC8. In Console the `ok` dot stays green (`--ok-ink`)
  (the status-dot exception of [0043](../../docs/decisions/0043-console-colour-only-for-warn-and-crit.md)), and in
  Console Color too: the header is no card, so its per-card accents do not apply.
- N3: CSP `style-src 'self'; script-src 'self'`: no inline style, no non-empty `innerHTML`; the state is a class or
  data attribute on a static element of `index.html`.
- N4: No animation required; a colour transition, if any, is off under `prefers-reduced-motion: reduce`.

## Acceptance criteria

- AC1: From page load until the first metrics poll answers, the dot is in the `loading` state and the subtitle reads
  `Loading…` (S1, E4, E5).
- AC2: After a successful metrics poll the dot is in the `ok` state and the subtitle reads `Last updated <time>` (S2).
- AC3: After a metrics poll that fails for a reason other than `401`, the dot is in the `error` state and the subtitle
  reads `Connection error`; the next successful metrics poll returns it to `ok` (S3, E3).
- AC4: After a `401` from a metrics or alerts poll (and, as the subtitle already does, an openHAB poll) the dot is in
  the `auth` state and the subtitle reads `API key required`; after a key has been accepted and data has loaded it
  is `ok` (S4, E2, E3).
- AC5: A failed history poll, and a failed alerts poll other than `401`, change neither the dot nor the subtitle (E1, N1).
- AC6: Subtitle text and dot state are set by one function; no code path changes one without the other (S2–S4).
- AC7: The dot is `aria-hidden` and has no accessible name, and it is still in the page after a successful and after
  a failed metrics poll: no subtitle write removes it (S6).
- AC8: The four states `loading`, `ok`, `error` and `auth` map to `--muted`, `--ok-ink`, `--crit-ink` and
  `--warn-ink`, and each reaches at least 3:1 against `--bg` in both modes of every existing theme (S6; amended from
  the issue's `--ok`, `--crit`, `--warn` by the Product Manager, Open question 1).
- AC9: The dot is a circle in Clear and Berry and a square in Console and Console Color (S6, N2, N4).
- AC10: The outcome of the live-region check is implemented or its rejection is recorded; in either case the
  "Last updated" time is not announced on every poll, and an unchanged state (`ok` → `ok`, `error` → `error`,
  `auth` → `auth`) is not announced again (S5).
- AC11: No inline style and no non-empty `innerHTML` is added (N3).
- AC12: After a metrics poll failed (`error`) or answered `401` (`auth`), a theme change, a mode change and an OS
  colour-scheme change each leave the dot state and the subtitle text as they were (E6, N1).

## Out of scope

- A time-based `stale` state (for example "no data for 60 s"); a `paused` state while hidden.
- The polling state in the tab title or the favicon.
- Retry controls or a manual refresh button.
- Any change to the base tokens `--ok`, `--warn`, `--crit` (they colour bars, gauges and badges everywhere).

## Open questions

1. **Contrast of `--ok` and `--warn` in light mode (AC8).** Measured from `style.css` (WCAG ratio against `--bg`):
   `--warn` is 2.90 (Clear), 2.92 (Console), 2.84 (Berry) and `--ok` 3.00 rounded but 2.997 (Clear) and 2.94 (Berry)
   — below 3:1; `--muted` and `--crit` pass everywhere (≥ 4.31), and every dark-mode value passes (≥ 4.90). The
   `-ink` tokens reach at least 4.56 everywhere (`--ok-ink` 4.56, `--warn-ink` 6.33, `--crit-ink` 5.77 at their
   lowest). AC8 cannot hold with the tokens it names. Answered: (Product Manager, option A) the dot uses `--muted` for
   `loading` and `--ok-ink`, `--crit-ink`, `--warn-ink` for `ok`, `error`, `auth`; AC8 names these tokens. Rejected:
   keeping the base tokens and waiving 3:1, darkening the base tokens (changes every bar and badge), an outline ring.
2. Which themes exist (the issue's *Depends on*)? Answered: Clear, Console, Berry and Console Color are all
   registered (`PIMONITOR_THEMES`, [Theme](../../docs/areas/dashboard-look.md#theme)), so AC8 and AC9 apply to all
   four in this change; Console Color takes Console's square by 0049.
3. Is a change to `Connection error` or `API key required` announced today? Answered: no — `#header-subtitle` has no
   `aria-live` or `role` (`index.html`); only the alert banner is a live region. Hence AC10 applies.
4. What is announced on a state change? Answered: (Lead) the subtitle text, once, when the state enters `error` or
   `auth` or returns from them to `ok`; not the first `loading` → `ok` at page load (the page has just been opened)
   and never a time-only change.

## Area documents

- `docs/areas/dashboard.md`: *Failures* and *API key* name the dot state beside each subtitle text (`error`,
  `auth`), *Failures* that a theme or mode change does not clear `Connection error` or `API key required`, *Data sources and polling* that a hidden page keeps the last state; a sentence on what the subtitle
  announces to assistive technology (or that it announces nothing, with the reason's record).
- `docs/areas/dashboard-look.md`: under *Look*, the header status dot — the four states and their tokens, shape and
  size per theme, spacing, the Console exception, its contrast rule and `aria-hidden`.

## Challenge

1. MAJOR — a theme, mode or OS colour-scheme change turns the dot green while the connection is down. Accepted;
   confirmed in `app.js`: `applyTheme` and `applyStyle` call `repaintCanvases`, which runs
   `renderMetrics(latestSnapshot)`, and that writes `Last updated <cached time>`; the OS listener reaches
   `applyTheme` with no user action. Added E6, the exception in N1, AC12 and the *Failures* line under *Area
   documents*; the plan lets only a metrics poll outcome (and the `401` path) call the setter, never a re-render of
   a snapshot. No escalation: the overwrite is undocumented today (*Failures* says a failed poll shows
   `Connection error`), and keeping it would make the dot show exactly the stale-looks-healthy state the issue's
   *Problem* sets out to end; the subtitle texts themselves are unchanged.
2. MINOR — the dot must survive every write of `#header-subtitle`. Accepted: AC7 now requires the dot to be in the
   page after a successful and after a failed metrics poll; where it sits (a sibling outside the subtitle, or a child
   the setter keeps) is the plan's.
3. MINOR — a repeated `error` or `auth` must not be announced again. Accepted: S5 and AC10 now say an unchanged
   state is not announced again, only a change of state is.
