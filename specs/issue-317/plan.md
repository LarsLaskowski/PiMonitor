# Plan: Console Color header cursor placement and fallback

Source: Issue #317
Tier: standard — the fallback changes what engines without the alternative-text syntax of `content` render (a cursor
where today there is none), and the placement and the fallback trade-off are a decision with a record (0051).
Security areas touched: none

## Problem / root cause

`internal/web/assets/style.css:2403-2406` draws the cursor as `:root[data-style="console-color"] header h1::after`
with only `content: "_" / ""`. The host name span sits inside the `<h1>` (`internal/web/assets/index.html:16`), so the
`::after` follows it; no document said whether that was intended. An engine that does not parse the alternative-text
syntax drops the only `content` declaration and draws nothing. Decision (record 0051): placement **(b)**, the end of
the heading line, kept as it is; fallback **drawn**, by a plain `content: "_"` declared before the alt-text one.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The host name span is a child of the `<h1>`, after the text node `PiMonitor` (no whitespace between), and is hidden with the class `hidden` (`display: none !important`) when the API reports no host name | `index.html:16`; `style.css:1409-1411`; `app.js:352` | confirmed |
| 2 | `header h1` is a flex container (`display: flex; align-items: baseline; white-space: nowrap`), so its `::after` is the last flex item, after the host name span; no rule sets `order` on either | `style.css:585-594`, `596-602`; `grep order` in the header rules | confirmed |
| 3 | The cursor rule is the only Console Color rule on `h1::after`, with `content: "_" / ""` and `color: var(--accent-cpu)`, no animation | `style.css:2402-2406`; `look_test.go:1639-1653` | confirmed |
| 4 | With the host name hidden today the cursor directly follows `PiMonitor` | follows from 1 and 2 | confirmed |
| 5 | The CSS test parser keeps every declaration of a rule in order (`cssRule.decls` is a slice), while `declsFor`/`scopedValue` return the last value of a property | `palette_test.go:66-113`, `175-185`; `look_test.go:465-482` | confirmed |
| 6 | With the added plain declaration first, the existing #304 test (`TestStyleCSS_ConsoleColorDetails_AC8`, `content` = `"_" / ""`) still passes, since the last value wins | 5 | confirmed |
| 7 | An engine that cannot parse `content: "_" / ""` ignores that declaration and keeps an earlier valid `content` in the same block (CSS error handling) | CSS Syntax, invalid declarations are dropped individually | confirmed |
| 8 | The fixture `fakeProvider` reports the host name `pi`; a test can clear it (`f.snap.System.Hostname = ""`) before `openDashboard` | `testhelpers_test.go:149-166`, `391` | confirmed |
| 9 | SonarQube Cloud's CSS rule on duplicated properties (S4656) does not flag two consecutive `content` declarations with different values | to verify: Code Officer, step 7, `sonar-check.py` on the draft PR's analysis (no block of `style.css` repeats a property today); if it is flagged, *Approach* 2 applies | unverified |
| 10 | The browser tests run in this session | `/usr/bin/google-chrome` on `PATH` | confirmed |

## Acceptance criteria

- AC1: With Console Color active and the host name shown, the cursor is at the end of the heading line, after the
  host name's `)`, with nothing between `PiMonitor` and the host name but the host name's left margin; with the host
  name hidden, the cursor directly follows `PiMonitor`.
- AC2: In both cases exactly one `_` is rendered in the header (generated content of every header element's
  `::before`/`::after` and the header's text, the fixture's host names holding none).
- AC3: The cursor rule declares `content: "_"` and then `content: "_" / ""`, in that order and with no other
  `content` declaration in the rule, so engines without the alt-text syntax draw the plain `_`; the area document
  states this and its screen-reader cost.
- AC4: No other theme shows a cursor: in Clear, Console and Berry the `<h1>`'s `::after` and the host name's
  `::before`/`::after` compute `content: none`; every rule styling the cursor is scoped to
  `:root[data-style="console-color"]`; the cursor stays static and in `--accent-cpu`.
- AC5: A test pins the cursor's selector (`header h1::after`, Console Color scope, exactly one rule) and both
  `content` declarations.

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestBrowser_HeaderCursor_AC1` (subtests `AC1 AC2 host name shown`, `AC1 AC2 host name hidden`) | `internal/web/look_test.go` |
| AC2 | `TestBrowser_HeaderCursor_AC1` (same subtests, the count) | `internal/web/look_test.go` |
| AC3 | `TestStyleCSS_HeaderCursor_AC3` (subtest `AC3 AC5 the plain content precedes the alt-text content`), plus a fixture subtest that the order check rejects the swapped order and a rule with only the alt-text declaration | `internal/web/look_test.go` |
| AC4 | `TestBrowser_HeaderCursor_AC1` (subtest `AC4 <theme> shows no cursor` for clear, console, berry); `TestStyleCSS_HeaderCursor_AC3` (subtest `AC4 every cursor rule is scoped to Console Color`); the existing `TestStyleCSS_ConsoleColorDetails_AC8` keeps colour and the static check | `internal/web/look_test.go` |
| AC5 | `TestStyleCSS_HeaderCursor_AC3` (subtest `AC3 AC5 …`, `countHeaderCursors(rules) == 1`) | `internal/web/look_test.go` |

How the browser test measures (Tester's, in step 5; a stronger method is welcome): open the dashboard with
`pimonitor-style: console-color` (and each other theme for AC4); read `getComputedStyle(h1, '::after').content` and
require it to contain `_` (do not compare its exact serialization); measure the text node `PiMonitor` with a `Range`
and the host name span with `getBoundingClientRect()`: the text starts at the `<h1>`'s content-box left, and the
span's left minus the text's right equals the span's computed `margin-left` within 1 px (no cursor between). Hidden
case: the provider's host name is `""`, the span computes `display: none`, the text starts at the `<h1>`'s left and
the `::after` holds the `_`. Light mode is enough: the rule has no mode variant.

## Approach

1. `internal/web/assets/style.css`, the cursor rule (Dev):
   ```css
   /* Header cursor: a static underscore at the end of the heading line, after the host name when it is shown.
      The plain content is the fallback for engines without the alternative-text syntax, which hides it from
      assistive technology (decision 0051). */
   :root[data-style="console-color"] header h1::after {
     content: "_";
     content: "_" / "";
     color: var(--accent-cpu);
   }
   ```
   No other CSS, no markup, no `app.js` change; Clear, Console and Berry rules untouched.
2. Pre-decided fallback for fact 9 only: if SonarQube reports the duplicated `content`, the rule keeps only
   `content: "_" / ""` and a following `@supports not (content: "_" / "") { :root[data-style="console-color"] header
   h1::after { content: "_"; } }` gives old engines the plain `_` — same behavior; the Tester then adapts the AC3 test
   to require that `@supports` rule instead of the declaration order. The Code Officer reports it; the Dev makes it
   (production code), and the Lead amends AC3.
3. Layout: no new output beyond the existing cursor; its position is AC1.

Early draft PR: no

## Options considered

- Placement (a), right after `PiMonitor`: lost — a cursor mid-line is not where a terminal draws one, and it needs a
  second rule (flex `order` on the host name — simpler than the issue's `:has()` route — or `:has()` with
  `.header-hostname::before`) for no gain the issue names. Record 0051, option 2.
- No fallback (cursor absent in old engines): lost — the theme's look would differ by engine without a visible
  reason; the screen-reader cost of the fallback is limited to those engines. Option 4.
- A drawn cursor (`content: ""` with a bottom border): lost — not the `_` glyph #304 and the issue specify, and its
  size and baseline would need tuning per font of the stack. Option 5.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/web` | `assets/style.css` | fallback declaration and comment in the cursor rule |
| `internal/web` | `look_test.go` | new `TestStyleCSS_HeaderCursor_AC3`, `TestBrowser_HeaderCursor_AC1` |

## Signatures (for the Dev's skeleton)

None: the change is one CSS rule; no Go API changes. The skeleton holds nothing; every test of this plan fails or
passes against the unfixed `style.css` as follows — the AC3 tests fail before the edit, the browser tests of AC1,
AC2 and AC4 pass already (placement (b) is today's behavior) and stand as regression tests.

## Test files

`internal/web/look_test.go` (beside the #304 cursor tests; helpers `countHeaderCursors`/`hasHeaderCursor` reused).
Existing test call sites of a changed signature: none. `TestStyleCSS_ConsoleColorDetails_AC8` stays unchanged
(fact 6). Files no unit test can cover: none (the stylesheet is run by the browser tests).

## Areas

- `docs/areas/dashboard-look.md` (+40 words): in the Console Color bullet of *Look*, the sentence "and the header
  title ends with a static `_` in the CPU accent, hidden from assistive technology" becomes: the heading line ends
  with the static `_` — after the host name's `)` when the host name is shown, directly after `PiMonitor` otherwise —
  in the CPU accent, hidden from assistive technology where the engine supports the alternative text of `content`;
  an engine without it draws a plain `_`, which a screen reader may announce; link [0051].

## Documentation updates

- `docs/areas/dashboard-look.md` — as *Areas* (Dev, after the code is green).
- `docs/decisions/0051-console-color-cursor-ends-heading-line-with-fallback.md` and its index row — written (Lead).
- `README.md`, `docs/ARCHITECTURE.md`, `docs/API.md`: none (sweep for "cursor" found no mention outside the area
  document). No changelog file exists; the PR carries its release-notes label.

## Architecture check

No guarantee touched: no markup or script change, `app.js` keeps building nodes without `.innerHTML`, no theme
branch in `app.js`, the CSP is unaffected (no inline style).

## Security considerations

- [x] no limits.
- [x] none (no message or exception path changes).

## Decision records

- `docs/decisions/0051-console-color-cursor-ends-heading-line-with-fallback.md` (Proposed)

## Out of scope / follow-ups

- Blinking or other cursor animation (#304 keeps it static).

## Challenge notes

Devil's Advocate, mode plan: issue #317, /home/user/PiMonitor/specs/issue-317/plan.md

I checked the plan's facts and found them correct.
- **Markup and layout:** the host name span sits inside the `<h1>` (`internal/web/assets/index.html:16`). `header h1` is a flex container and no rule sets `order` (`internal/web/assets/style.css:585-602`).
- **Hidden host name:** `.hidden` is `display: none !important` (`style.css:1409-1411`), and `renderHostname` toggles it when the name is empty (`internal/web/assets/app.js:348-355`).
- **The cursor rule today:** it is the only `h1::after` rule and declares only `content: "_" / ""` (`style.css:2402-2406`).
- **Test parser:** it keeps declarations in a slice in source order (`internal/web/palette_test.go:66-113`). `declValue`/`declsFor` take the last value, so `TestStyleCSS_ConsoleColorDetails_AC8` (`internal/web/look_test.go:1639-1645`) still passes once the plain declaration is added first.
- **Fixture:** it has host name `pi`, kernel `6.6.31` and no `_` anywhere in the header text (`internal/web/testhelpers_test.go:149-166`), so the AC2 count of exactly one `_` holds.
- **Need and scope:** the issue explicitly asks for a decision plus a fallback, so this is not a NO CHANGE case. Placement (b) needs only the fallback and the documentation. The scope (one CSS rule, tests, `docs/areas/dashboard-look.md:106-109`, decision 0051 with its index row) fits; `decision-check.py` passes.

Minor objections:

1. **minor — fact 9 names a step that cannot check it.** Fact 9 and *Approach* 2 say the Code Officer checks Sonar S4656 in step 7 "on the draft PR's analysis". But the plan says `Early draft PR: no`, and the *Sonar gate* only runs in step 11 on the draft PR (`.squad/routing.md:246`, `.squad/stack.md:44`). No Sonar result exists at step 7.
   - Instruction: treat fact 9 as checked by the step-11 *Sonar gate*. If that gate reports S4656 on the cursor rule, *Approach* 2 applies then, and the Lead amends AC3 and the AC5 count, which becomes 2 rules with the `@supports` block.
   - Note: as far as I remember, Sonar's CSS rule S4656 has an `ignoreFallbacks` option that is on by default and exempts consecutive duplicates with different values. I have not verified this, so the switch to *Approach* 2 is probably not needed.

2. **minor — AC4 depends on a browser's exact output.** The browser part of AC4 requires that the `::after` of the `<h1>` and the `::before`/`::after` of the host name compute `content: none` in Clear, Console and Berry. I have not checked how headless Chrome writes that value for a pseudo-element with no rule. The plan already tells the Tester not to compare exact output for the Console Color case.
   - Instruction for the Tester: in the AC4 subtests, assert that none of those pseudo-elements' computed `content` contains `_`, or accept both `none` and `normal`, instead of requiring the exact string `none`.
