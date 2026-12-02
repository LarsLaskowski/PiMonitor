# Plan: Split docs/areas/dashboard.md before its next extension

Source: Issue #307
Tier: trivial — documentation only, but it changes area documents, which tier `docs` excludes (`.squad/routing.md`, *Tiers*); no behavior changes.
Security areas touched: none

## Problem / root cause

`docs/areas/dashboard.md` holds 4999 words (`AREA_MAX_WORDS` 5000); its *Mode*, *Theme* and *Look* subsections
(lines 201–308, 1593 words) become the area *Dashboard look*. Every other link to `dashboard.md` targets content that stays.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | The document is at 4994 words (issue) | 4999 at `c0f715e` (#308 added words); `squad_settings.py:38` | refuted |
| 2 | *Mode* (201–211), *Theme* (213–246), *Look* (248–308) are contiguous | headings of `dashboard.md` | confirmed |
| 3 | Links into them: `dashboard.md:211,325` (`#theme`), `:165` (*Look*, plain text), records 0038, 0039, 0040, 0044, 0046 (`#look`), 0041, 0042, 0045, 0046 (`#theme`); none to `#mode`; no code or tool names the file | `grep -rn "dashboard\.md"` outside `specs/` | confirmed |
| 4 | Records 0038–0047 are unreleased; 0031 is released and links `#data-sources-and-polling`, which stays | `git tag --contains`, `git ls-remote --tags origin` | confirmed |

## Acceptance criteria

- AC1: `docs/areas/dashboard-look.md` exists with the template's sections plus *Open questions*; its *Behavior* holds
  lines 201–308 of `dashboard.md` at `c0f715e` byte for byte, and `dashboard.md` no longer holds them.
- AC2: Otherwise `dashboard.md` changes only by the edits under *Documentation updates*.
- AC3: No link to `dashboard.md#mode`, `#theme` or `#look` remains; each former link of fact 3 points to the same
  heading in `dashboard-look.md`.
- AC4: `docs/areas/README.md` and `docs/ARCHITECTURE.md` name *Dashboard look*; `decision-check.py` passes without an
  area-size warning.

## Verification without tests

Steps 4, 5 and the *Coverage gate* are not applicable: no production or test code changes.

- AC1: check: `diff` of `git show c0f715e:docs/areas/dashboard.md | sed -n 201,308p` against `dashboard-look.md` from
  `### Mode` up to the line before the blank line ahead of `## Limits and errors` is empty; no `### Mode|Theme|Look`
  heading is left in `dashboard.md` — orchestrator step 7, Reviewer step 8.
- AC2: check: `git diff c0f715e -- docs/areas/dashboard.md` — Reviewer step 8.
- AC3: check: `grep -rnE "dashboard\.md#(mode|theme|look)" --include=*.md .` is empty; fact 3's links resolve —
  Reviewer step 8.
- AC4: check: `python3 .squad/tools/decision-check.py` PASS, no warning — orchestrator step 7, Reviewer step 8.

## Approach

Split along the existing headings as the issue proposes. No stub headings for old anchors: every link into the moved
sections is in an unreleased record or in `dashboard.md` and is updated. The Lead has already edited records
0038–0046: `Area:` is `Dashboard look`, the fact-3 links point to `../areas/dashboard-look.md#look`/`#theme` with link
text `Dashboard look`; 0043 keeps its `#value-coloring` link. `decision-check.py` reports the area unlisted until the
Dev adds the index row; that is expected.

Early draft PR: no

## Options considered

1. Data flow (*Asset serving* to *Failures*) against everything visible (*Rendering* to *Card layout*): lost — the
   visible half would hold about 3600 words and take most coming growth, so it would need the next split soon.
2. Chosen: *Mode*/*Theme*/*Look* out, leaving about 3360 and 1810 words.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| docs | `docs/areas/`, `docs/ARCHITECTURE.md`, records 0038–0046 | see below |

## Signatures (for the Dev's skeleton)

None: the change has no API.

## Test files

None. Existing test call sites: none. Files no unit test can cover: none.

## Areas

- New area **Dashboard look**, `docs/areas/dashboard-look.md` (+1810 words): mode, the registered themes and their
  choice per browser, palette tokens, the look of values, bars, gauges, sparklines, meters, cards and icons, target
  sizes and contrast.
- `docs/areas/dashboard.md` (-1640 words, to about 3360).

## Documentation updates

All by the Dev; moved text byte for byte, new text in the area documents' style.

1. `docs/areas/dashboard-look.md` (new): *Scope* (the area above; who relies on it; link to [Dashboard](dashboard.md)
   for what is shown and when); *Behavior* = lines 201–308 unchanged; *Limits and errors*: none of its own, link to
   `dashboard.md#limits-and-errors`; *Related decisions*: the 0038–0046 lines from `dashboard.md`, unchanged; *Not
   here*: shown cards and value levels (`dashboard.md`), card layout (`#card-layout`), `localStorage` entries
   (`#browser-storage`), CSP (`http-api.md#security-headers`); *Open questions*: None.
2. `docs/areas/dashboard.md`: delete lines 201–308; *Scope*: "the per-browser preferences (mode, theme, card layout)
   it keeps" → the card layout it keeps per browser, linking *Dashboard look* for mode, theme and look; line 165
   "(*Look*," → "([Look](dashboard-look.md#look),"; line 325 `[Theme](#theme)` → `[Theme](dashboard-look.md#theme)`;
   *Related decisions*: keep 0043 and 0047 only; *Not here*: a first bullet linking *Dashboard look*.
3. `docs/areas/README.md` index: Dashboard row drops "mode and look" from its scope and links *Dashboard look* in its
   *Not here* cell; a new row after it with the scope of *Areas* and *Not here* "value levels and thresholds, card
   layout, browser storage ([Dashboard](dashboard.md))".
4. `docs/ARCHITECTURE.md`: line 26 drops "mode, theme and look"; a new area bullet after it for *Dashboard look*;
   line 405 "Behavior:" names both documents.

No changelog file exists.

## Architecture check

No guarantee changes.

## Security considerations

- [x] No limits.
- [x] None: no code.

## Decision records

None new: a new area is a Lead decision made in the plan (`docs/areas/README.md`, *Rules*).

## Out of scope / follow-ups

Rewording or shortening moved text.
