# Plan: Polling state as a status dot next to "Last updated"

Source: Issue #223 | [spec.md](spec.md)
Tier: standard — a behavior change of the dashboard (a new state indicator, a live region, a repaint that stops rewriting the subtitle) that creates, changes or removes no security control
Security areas touched: Dashboard XSS (`internal/web/assets/app.js` writes new DOM text; no `innerHTML`, CSP unchanged)

## Problem / root cause

Feature: see [spec.md](spec.md). It also fixes the defect behind E6: `repaintCanvases` (`app.js:110-113`) calls
`renderMetrics(latestSnapshot)`, whose first statement (`app.js:373-374`) rewrites the subtitle, so a theme, mode or
OS colour-scheme change replaces `Connection error` or `API key required` by a stale `Last updated`.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | Three places write the subtitle: `renderMetrics`, `openAPIKeyModal`, the non-`401` catch of `pollMetrics` | `app.js:373`, `app.js:1011`, `app.js:1713`; grep for `header-subtitle` | confirmed |
| 2 | `openAPIKeyModal` runs on a `401` of the metrics, alerts and openHAB polls and returns early while the dialog is open | `app.js:1008-1011`, `1711`, `1732`, `1783` | confirmed |
| 3 | History and non-`401` alerts failures do not touch the subtitle | `pollAlerts` and `pollHistory` catch blocks, `app.js:1722-1770` | confirmed |
| 4 | A theme, mode or OS-scheme change re-runs `renderMetrics` through `repaintCanvases` | `applyTheme` `app.js:99`, `applyStyle` `app.js:124`, OS listener `app.js:177-180` | confirmed |
| 5 | The subtitle has no `aria-live` or `role`; the alert banner is the only live region | `index.html:17`, `index.html:26` | confirmed |
| 6 | Base `--warn` and `--ok` miss 3:1 against `--bg` in light mode; `--muted` and the `-ink` tokens reach at least 4.56 in every theme and mode | WCAG ratio computed from every palette block of `style.css` (spec, Open question 1) | confirmed |
| 7 | Console Color sets no `--bg`, `--muted` or `-ink` token, and Console's rules match it by `data-style|="console"` | `style.css:516-564`; [0049](../../docs/decisions/0049-console-rules-shared-by-id-prefix.md) | confirmed |
| 8 | Console's `--ok-ink` is green (`#15803d` light, `#4ade80` dark) | `style.css:188`, `243` | confirmed |
| 9 | `index.html` holds no `style=` attribute; `app.js` sets `.style` only for meter and bar widths | grep of both assets | confirmed |
| 10 | The browser tier can answer a path with any status (`overrideAPI`), emulate the OS scheme (`setScheme`) and open a hidden page (`dashSetup.Hidden`) | `testhelpers_test.go:584`, `654`, `389` | confirmed |
| 11 | A text written into a `role="status"` region is announced politely; emptying it is not (default `aria-relevant` "additions text") | WAI-ARIA 1.2, `status` role and `aria-relevant` | confirmed |

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestIndexHTML_StatusDotMarkup` ("AC1 the dot starts in loading before Loading…"); `TestBrowser_StatusDotPollOutcomes` ("AC1 a page loaded hidden stays loading") | `internal/web/statusdot_test.go` |
| AC2 | `TestBrowser_StatusDotPollOutcomes` ("AC2 …") | `internal/web/statusdot_test.go` |
| AC3 | `TestBrowser_StatusDotPollOutcomes` ("AC3 a 503 shows error, the next success ok") | `internal/web/statusdot_test.go` |
| AC4 | `TestBrowser_StatusDotPollOutcomes` ("AC4 …" for a metrics, an alerts and an openHAB `401`, then an accepted key) | `internal/web/statusdot_test.go` |
| AC5 | `TestBrowser_StatusDotPollOutcomes` ("AC5 …": failing history and alerts with the state `ok` and with `error`) | `internal/web/statusdot_test.go` |
| AC6 | `TestAppJS_PollStateSetter` ("AC6 …") | `internal/web/statusdot_test.go` |
| AC7 | `TestIndexHTML_StatusDotMarkup` ("AC7 …"); `TestBrowser_StatusDotPollOutcomes` ("AC7 the dot stays after ok and after error") | `internal/web/statusdot_test.go` |
| AC8 | `TestStyleCSS_StatusDotColours` ("AC8 …"); `TestBrowser_StatusDotLook` ("AC8 …") | `internal/web/statusdot_test.go` |
| AC9 | `TestBrowser_StatusDotLook` ("AC9 …") | `internal/web/statusdot_test.go` |
| AC10 | `TestIndexHTML_StatusDotMarkup` ("AC10 …"); `TestBrowser_StatusAnnouncements` ("AC10 …") | `internal/web/statusdot_test.go` |
| AC11 | `TestAppJS_PollStateSetter` ("AC11 …"); `TestAppJS_NoInnerHTMLInterpolation` (existing) | `internal/web/statusdot_test.go`, `internal/web/xss_test.go` |
| AC12 | `TestBrowser_StatusDotSurvivesRepaint` ("AC12 …") | `internal/web/statusdot_test.go` |

Cases:

- AC1 static: `#header-status-dot` has `data-state="loading"` and precedes `#header-subtitle`, which holds `Loading…`.
  Browser: a hidden page (`Hidden: true`) shows `loading` and `Loading…` after its idle point.
- AC2: after the initial load `data-state` is `ok` and the subtitle starts with `Last updated `.
- AC3: `failAPI("/api/v1/metrics")`, fire the metrics timer: `error`, `Connection error`, the cards unchanged;
  `failAPI()` and fire again: `ok`.
- AC4: `overrideAPI` with status 401 on each of `/api/v1/metrics`, `/api/v1/alerts`, `/api/v1/openhab` (a fresh page each; for openHAB the fake provider serves an enabled openHAB, so its timer is armed):
  `auth`, `API key required`, the dialog open. Then `overrideAPI` with an empty map and submit a key: `ok`.
- AC5: with `ok`, `failAPI` on history and alerts and fire their timers: dot and subtitle text unchanged; the same
  from `error`.
- AC6 (scan of `app.js`): the ids `header-subtitle`, `header-status-dot` and `header-status-live` occur only inside
  `function setPollState(`; `setPollState(` is called from `pollMetrics` (twice) and `openAPIKeyModal` and from no
  other function.
- AC7 static: the dot has `aria-hidden="true"`, no `aria-label`, `aria-labelledby`, `title` or `role`, and is not
  inside `#header-subtitle`. Browser: the element exists after an `ok` and after an `error` poll.
- AC8: rules `.status-dot` → `var(--muted)`, `[data-state="ok"]` → `var(--ok-ink)`, `error` → `var(--crit-ink)`,
  `auth` → `var(--warn-ink)` as `background`; each of the four tokens reaches 3:1 against `--bg` in the light, dark
  and OS-dark palettes of Clear, Console, Berry and Console Color (Console's blocks overlaid). Browser: per theme and
  mode, the computed `background-color` of the dot in each state equals the computed value of its token.
- AC9: computed size and `border-radius`: 8 × 8 px and round in Clear and Berry, 7 × 7 px and `0px` in Console and
  Console Color.
- AC10 static: `#header-status-live` has `role="status"` and the class `sr-only`; `#header-subtitle` has no
  `aria-live` and no `role`. Browser, region text after each step: initial load `""`; second `ok` poll `""`; failed
  poll `Connection error`; second failed poll `""`; success `Last updated …`; then a `401`: `API key required`.
- AC11 (scan): the body of `setPollState` holds no `.style` and no `innerHTML`; `index.html` holds no `style=`.
- AC12: after a failed metrics poll, a click on `#theme-toggle`, a theme chosen in the Customize dialog's Theme group
  and `setScheme("dark")` with no stored mode each leave `error`, `Connection error` and an empty status region;
  the same from `auth`.

## Approach

**Markup** (`index.html`, inside `.header-title`, replacing the subtitle line):

```html
<div class="header-status">
  <span class="status-dot" id="header-status-dot" data-state="loading" aria-hidden="true"></span>
  <div class="subtitle" id="header-subtitle">Loading&hellip;</div>
</div>
<span class="sr-only" id="header-status-live" role="status"></span>
```

The dot is a sibling of the subtitle, so no subtitle write touches it.

**Setter** (`app.js`, private in the IIFE, beside `renderHostname`): a module variable `pollState` (initially
`'loading'`) and `setPollState(state, text)`. It works out `announce = state !== pollState && !(pollState ===
'loading' && state === 'ok')`, stores `state`, writes `text` to `#header-subtitle` (`setText`), sets
`dataset.state` of `#header-status-dot`, and writes `announce ? text : ''` to `#header-status-live` (`setText`). The
only callers:

- `pollMetrics`, after `renderMetrics(snap)` returns: `setPollState('ok', 'Last updated ' + new Date(snap.timestamp).toLocaleTimeString())`;
- `pollMetrics`, non-`401` catch: `setPollState('error', 'Connection error')`;
- `openAPIKeyModal`: `setPollState('auth', 'API key required')` in place of its `setText`.

`renderMetrics` loses its subtitle statement, so `repaintCanvases` stops rewriting it (AC12). A render that throws
still ends in `error`, as today. No `paused` state, no change to polling, requests or timers.

**CSS** (`style.css`, beside `header .subtitle`): `.header-status` a flex row, `align-items: center`, `gap: 8px`,
taking the subtitle's `margin-top: 0.25rem` (the subtitle's own margin moves there). `.status-dot`: `flex: none`,
8 × 8 px, `border-radius: 50%`, `background: var(--muted)`; `.status-dot[data-state="ok"]` `var(--ok-ink)`,
`[data-state="error"]` `var(--crit-ink)`, `[data-state="auth"]` `var(--warn-ink)`.
`:root[data-style|="console"] .status-dot`: 7 × 7 px, `border-radius: 0` (Console and Console Color). Berry keeps
the default circle. No transition, so N4 needs no reduced-motion rule. No colour literal, no new token.

Layout is fixed by the issue (8 px gap, centred, sizes); no other new visible output.

Early draft PR: no

## Options considered

- Live region: `aria-live` on the subtitle (every poll announced), `aria-live` switched per write (unreliable), no
  announcement (the issue's fallback) — lost to a separate status region: [0055](../../docs/decisions/0055-header-polling-state-announced-on-change-only.md).
- Dot colours: base tokens with the 3:1 rule waived, darker base tokens, an outline ring — lost to the ink tokens by
  the Product Manager's answer ([0039](../../docs/decisions/0039-card-colour-only-on-icon-chip.md), Consequences).
- Repaint: keep `renderMetrics` writing the subtitle and have the setter ignore an unchanged snapshot — lost: it
  keeps a render function deciding the state; only a poll outcome knows it (spec, *Challenge* 1).
- State on the subtitle element or a wrapper instead of the dot — lost: the issue asks for the state on a static
  element; the dot alone carries the colour, so its own attribute keeps each CSS rule one selector.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/index.html` | header status row, dot, status region |
| `internal/web` | `assets/app.js` | `pollState`, `setPollState`, three call sites, subtitle line out of `renderMetrics` |
| `internal/web` | `assets/style.css` | `.header-status`, `.status-dot` and its states, Console shape |

## Signatures (for the Dev's skeleton)

No new API: the setter is private to the `app.js` IIFE (*Approach*); no Go code changes. The skeleton adds the
markup of *Approach* to `index.html` and an empty `setPollState(state, text)` that the three call sites already call.

## Test files

`internal/web/statusdot_test.go` (new), using the helpers of `testhelpers_test.go` and the contrast and palette
helpers of `palette_test.go` (`contrastRatio`, `hexRGB`, the palette block readers).

Existing test code that calls a changed signature: none. Kept unchanged, checked: `percore_test.go`
(`pollPatchedMetrics` writes a marker and still sees `Last updated` after the poll), `hostname_test.go` (the
header-title still starts with the `h1`), `look_test.go` (checks only the subtitle's `font-size` and `color`),
`layout_test.go` (its comment on masking `Connection error` stays true).

Files no unit test can cover: none (the assets run in the browser tier).

## Areas

- `docs/areas/dashboard.md (+110 words)`: *Failures*: the dot is `error` beside `Connection error`, a theme, mode
  or OS colour-scheme change clears neither; *API key*: the dot is `auth` beside `API key required`; *Data sources
  and polling*: a hidden page keeps its last state; *Rendering*: the dot's four states and what the status region
  announces (0055).
- `docs/areas/dashboard-look.md (+90 words)`: *Look*: the header status dot — tokens per state (ink, 0039), sizes
  and shape per theme, the 8 px gap, green `ok` in Console and Console Color, 3:1 against `--bg`, `aria-hidden`.

## Documentation updates

- `docs/areas/dashboard.md`, `docs/areas/dashboard-look.md`: as *Areas* (Dev, against the green code); link
  0055 from *Related decisions* of `dashboard.md`.
- `docs/UNIT_TESTS.md`: add the header status dot and `statusdot_test.go` to the list of behaviors the
  `TestBrowser_` tests guard (*Test types in this repository*, item 3) (Tester).
- `README.md`: none — its feature list names no header detail. `docs/ARCHITECTURE.md`, `docs/API.md`: none. The PR
  carries a release-notes label for a user-visible dashboard change.

## Architecture check

No guarantee of `.squad/project.md` or `docs/ARCHITECTURE.md` is touched: no request, endpoint, polling or API key
handling changes; the dashboard still builds DOM with `textContent` only, and the CSP needs no relaxation (no inline
style, the state is a data attribute, colours from `style.css`).

## Security considerations

- [x] No limits: the change parses no input.
- [x] None: the texts written are four fixed strings and a time from `toLocaleTimeString`; no exception text reaches
  the page.

## Decision records

- `docs/decisions/0055-header-polling-state-announced-on-change-only.md` (Proposed)
- `docs/decisions/0039-card-colour-only-on-icon-chip.md` (unreleased, extended: the dot as a fill in ink tokens)

## Out of scope / follow-ups

The spec's *Out of scope*. No follow-up issue.
