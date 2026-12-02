# 0047: The per-core list keeps its explicit list role despite SonarQube's redundancy rule

- **Status:** Accepted
- **Date:** 2026-12-02
- **Area:** Dashboard
- **Source:** Issue #221 / PR #308
- **Supersedes:** —

## Context

The per-core meters of the CPU Usage card are a `ul` named "CPU usage per core" whose bullets the stylesheet removes
with `list-style: none`. WebKit (Safari with VoiceOver) stops exposing such a list as a list, and an element without a
role that takes a name drops the `aria-label` with it, so the feature's spec requires an explicit `role="list"`
(AC8, challenge note 4), pinned by `TestIndexHTML_PerCoreList_AC8`. SonarQube Cloud's `Web:S6822` reports every
explicit role that equals the element's implicit one as redundant; no local analyzer reports the rule, and the
Sonar gate fails on every open issue.

## Options considered

1. **Keep the attribute and ignore `Web:S6822` for `internal/web/assets/index.html` in `sonar-project.properties`**
   — the exception is in the repository, reviewed with the change and applied to every analysis, the main branch
   included; it also hides a future redundant role elsewhere in the same page.
2. **Keep the attribute and mark the issue *Accepted* in SonarQube Cloud** — nothing in the repository shows the
   exception, it depends on the account's permissions, and a moved line can reopen it. Kept only as the fallback if
   option 1 does not take effect on the pull request analysis.
3. **Drop the attribute and amend AC8** — clears the finding, but Safari/VoiceOver users lose the list and its name.
4. **Set the role from `app.js`** — hides the attribute from the rule instead of answering it.

## Decision

`ul#cpu-per-core` keeps `role="list"`; `Web:S6822` is ignored for `internal/web/assets/index.html` only, through
`sonar.issue.ignore.multicriteria` in `sonar-project.properties`, whose comment links this record.

## Consequences

A redundant role added to `index.html` later is not reported; the `Web:S6822` entry among the Sonar
rules not reported locally (*Analyzer gate* in `.squad/stack.md`) tells authors not to write one. Revisit once WebKit exposes lists styled `list-style: none` as
lists: then the attribute, the ignore entry and this record go.
