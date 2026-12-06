# 0053: The CPU sparkline caption shows whole percent, the detail view keeps one decimal

- **Status:** Proposed
- **Date:** 2026-12-06
- **Area:** Dashboard
- **Source:** Issue #222
- **Supersedes:** —

## Context

Issue #222 asks for the CPU caption's minimum and maximum in whole percent (`min 12 · max 31 %`), a format its
first comment calls binding over the mockups, and also for the formatting function of the detail view's statistics
line, so the two can never disagree. That line formats CPU with one decimal and the unit on every value, shared with
Memory. Both cannot hold; the Product Manager decided.

## Options considered

1. **Whole percent in the caption, the detail view unchanged** — keeps the compact format and the unchanged detail
   view the issue states, and matches the per-core meters of the same card, which show whole percent. Cost: for CPU
   the caption and the detail view show the same raw values at different precision (13 beside 12.6).
2. **One decimal in the caption, shared with the detail view** — keeps the one formatting function, drops the
   compact format.
3. **Whole percent in the detail view's CPU statistics too** — keeps both, but changes the detail view the issue
   leaves untouched, and splits the CPU and Memory formats there.

## Decision

Option 1, chosen by the Product Manager. The temperature caption uses the detail view's number formatting with the
unit appended once; the CPU caption rounds the raw values with the per-core meters' whole-number formatting. Formats:
[Dashboard](../areas/dashboard.md#rendering).

## Consequences

- For CPU, caption and detail view agree on the raw values, not on their text; a test compares the caption with the
  rounded raw values.
- Revisit if the detail view's precision changes: then the CPU caption may share its formatting as temperature does.
