# Decision records

Why the code is the way it is. Each file records one decision — its context, the options considered, what
was chosen and the consequences — so that months later the reasoning is still available without the
pull request, the issue thread or the session that produced it.

A record explains the *why*. What holds today — formats, limits, error behavior, guarantees — is written down
once in the [area document](../areas/README.md) of the record's area, and the record links to it.
`docs/ARCHITECTURE.md` describes how the parts fit together. When a decision changes the architecture,
`ARCHITECTURE.md` is updated as well and links the record.

## Rules

- One decision per file: `NNNN-short-title.md` (four digits, next free number), created from
  [`_template.md`](_template.md). In the index row and in a `Superseded by NNNN` status the number may be
  written as a link, `[NNNN](NNNN-short-title.md)`.
- **The record states the decision in one to three sentences and does not restate behavior.** Context,
  *Options considered* and *Consequences* carry the reasoning; the rules of the resulting behavior (values,
  formats, limits, error texts) belong in the area document and are linked from the record.
- The `Area:` field names the record's area as listed in [`docs/areas/README.md`](../areas/README.md), or `—`
  for a record about the process or about no area. Once areas are defined, every record needs the field. For a
  released record it is part of the content: it changes only through a new record. A released record without
  the field gets its area from an `## Area assignment` table (`| Record | Area |`) in a new record; the
  released record itself stays unedited.
- Written by the squad Lead (see [`.claude/agents/squad-lead.md`](../../.claude/agents/squad-lead.md));
  anyone may add one for a change made outside the squad.
- The squad's own process decisions are no records: they stand in [`process.md`](process.md), whose introduction
  says how they change.
- Committed together with the change it explains.
- **Released or not decides how a record changes.** A record is *released* once the commit that added it is
  contained in a release tag (`v*`; check with `git tag --contains <commit>`, the commit is
  `git log --diff-filter=A --format=%H -- <file>`). Until the first release nothing is released.
- A record that is **not yet released** is edited in place, in the pull request that changes the decision
  (status stays `Proposed` or `Accepted`). Its history is Git and the pull request; there is no
  `Superseded by` chain for it. A record that no longer applies is deleted (numbers are never reused, gaps are
  fine) together with its index row and every link to it.
- A **released** record is **append-only**: it is never rewritten. A changed decision gets a new record that
  names the old one under *Supersedes*, and the old record's status becomes `Superseded by NNNN` (the only
  edit allowed). `Superseded by` is therefore only ever set on a released record.
- A **wording-only edit** of a released record (an internal host name or path taken out) needs the Product
  Manager's approval and changes words inside lines only, no line added or removed; every commit that makes it
  carries a `Wording-only edit: <reason>` line in its message, and so does the pull request's description, which
  becomes the squash commit on `main` (without it every later check of the record fails there); `decision-check.py`
  reports it.
- A new record that **amends** a released record without superseding it names the older one under
  *Supersedes* and says there, in one sentence, what it amends. The older record is **not edited** — not even
  with a pointer; a reader of the older record finds the amendment through the index and the new record.
- **One record per decision that has lasting weight — not one per pull request, and not one per topic.** Not for
  routine changes: a record is needed when a choice between real alternatives was made that shapes the
  architecture or behavior, a trade-off or limitation was accepted, or a documented guarantee was touched.
  Before adding a record, look for an unreleased record of the same decision and extend it instead (a changed
  option, a new consequence); another decision on a topic that already has a record gets a record of its own,
  which links the other. A review finding that was deliberately not fixed, a follow-up split, or a dependency
  change gets its own record only if it touches a guarantee or the architecture; otherwise it belongs in the pull
  request description or the follow-up issue, or as a sentence in the record of the decision it concerns.
- **Size.** A record that an extension would take past `RECORD_MAX_WORDS` words or `RECORD_MAX_OPTIONS` options
  (`.squad/tools/squad_settings.py`) holds more than one decision and is split instead: one record per decision,
  each with its own context, options and consequences. An unreleased record keeps its number for one of them, the
  others take the next free numbers with their index rows, and every link to it points at the record of its
  decision; a released record is never split.
- `.squad/tools/decision-check.py` (also run by `config-check.py` and the CI job `decision-records`) checks the
  index, the links between records and that no released record was changed, and warns about an unreleased record past
  the size limits and an area document past `AREA_MAX_WORDS`, naming the split.

## Index

<!-- project:begin index -->
| #    | Title | Status | Date |
| ---- | ----- | ------ | ---- |
| [0001](0001-optional-sources-log-failures-once.md) | Optional metric sources log their failures once | Accepted | 2026-11-12 |
| [0002](0002-bound-vcgencmd-output-in-errors.md) | Bound vcgencmd output in error texts, not the read | Accepted | 2026-11-12 |
| [0003](0003-failed-reading-leaves-history-gap.md) | A failed reading leaves a gap in the history | Accepted | 2026-11-12 |
| [0004](0004-final-history-write-waits.md) | The final history write waits for the running one | Accepted | 2026-11-12 |
| [0005](0005-cleared-event-ends-rate-limit-window.md) | A cleared event ends the webhook rate-limit window | Accepted | 2026-11-12 |
| [0006](0006-publish-host-name-by-default.md) | Publish the host name by default, read once and omitted when unknown | Accepted | 2026-11-13 |
| [0007](0007-log-webhook-by-index-and-host.md) | Log a webhook by its index and its scheme and host only | Accepted | 2026-11-13 |
| [0008](0008-reject-non-finite-and-fractional-config-numbers.md) | Reject non-finite numbers, and fractional values of integer options while reading the file | Accepted | 2026-11-13 |
| [0009](0009-first-cpu-tick-is-no-reading.md) | The first CPU tick after start counts as no reading | Accepted | 2026-11-13 |
| [0010](0010-missing-reading-left-out-of-prometheus.md) | A missing CPU or memory reading is left out of Prometheus, the v1 snapshot keeps its 0 | Accepted | 2026-11-14 |
| [0011](0011-incomplete-meminfo-is-failed-reading.md) | Incomplete /proc/meminfo content is a failed memory reading | Accepted | 2026-11-14 |
| [0012](0012-out-of-range-meminfo-is-failed-reading.md) | Out-of-range /proc/meminfo content is a failed memory reading | Accepted | 2026-11-14 |
| [0013](0013-openhab-requests-only-to-loopback-http.md) | openHAB requests go only to a loopback address over plain HTTP | Accepted | 2026-11-14 |
| [0014](0014-openhab-poll-runs-on-its-own-loop.md) | The openHAB poll runs on its own loop and serves its last finished result | Accepted | 2026-11-14 |
| [0015](0015-openhab-values-from-real-5x-responses.md) | openHAB values are built from real openHAB 5.2.4 responses; uptime from the process | Accepted | 2026-11-14 |
| [0016](0016-refused-openhab-call-without-token-logs-info.md) | A refused openHAB call without a configured token is logged at info | Accepted | 2026-11-14 |
| [0017](0017-openhab-thing-statuses-exported-as-fixed-set.md) | openHAB Thing counts are exported to Prometheus as the fixed set of seven statuses | Accepted | 2026-11-16 |
| [0018](0018-new-key-in-v1-response-is-no-shape-change.md) | Adding a key to a v1 response is no shape change | Accepted | 2026-11-17 |
| [0019](0019-openhab-history-has-its-own-window.md) | openHAB memory history has its own window and capacity | Accepted | 2026-11-17 |
| [0020](0020-openhab-points-recorded-by-next-fast-tick.md) | openHAB history points are recorded by the next fast tick | Accepted | 2026-11-17 |
| [0021](0021-non-finite-history-point-dropped-on-restore.md) | An unencodable point in history.bin is dropped on restore | Accepted | 2026-11-17 |
| [0022](0022-unencodable-v1-response-answers-500.md) | A v1 response that cannot be encoded answers 500 in v1 | Accepted | 2026-11-17 |
| [0023](0023-openhab-alert-thresholds-zero-is-off.md) | A zero openHAB alert threshold turns its cutoff off | Accepted | 2026-11-18 |
| [0024](0024-openhab-alerts-evaluated-per-poll.md) | openHAB alert rules are evaluated once per finished poll, with their own window | Accepted | 2026-11-18 |
| [0025](0025-new-metric-in-v1-alert-lists-is-no-shape-change.md) | A new metric in the v1 alert lists is no shape change | Accepted | 2026-11-18 |
| [0026](0026-openhab-things-alert-is-one-count.md) | The openHAB Things alert is one count with a capped list | Accepted | 2026-11-18 |
| [0027](0027-filesystem-identified-by-device-id.md) | A filesystem is identified by the device ID of its mountpoint and reported once | Accepted | 2026-11-25 |
| [0028](0028-apt-updates-from-dumpavail-and-dpkg-status.md) | Available apt updates come from `apt-cache dumpavail` and the dpkg status file | Accepted | 2026-11-26 |
| [0029](0029-apt-check-status-key-and-prometheus-gap.md) | The apt check's state is a v1 key, and `/metrics` leaves the count out until a check succeeds | Accepted | 2026-11-27 |
| [0030](0030-wrong-method-answers-405-in-v1.md) | A wrong method on a registered route answers 405 in v1 | Accepted | 2026-11-27 |
| [0031](0031-dashboard-loaded-hidden-defers-initial-load.md) | A dashboard loaded hidden defers its whole initial load until it is first shown | Accepted | 2026-11-27 |
| [0032](0032-download-checked-against-release-checksums.md) | download-latest.sh checks the archive against the release's checksums.txt before extracting it | Accepted | 2026-11-28 |
| [0033](0033-packaging-script-tests-in-internal-packaging.md) | Tests of the packaging scripts live in a test-only package internal/packaging | Accepted | 2026-11-28 |
| [0034](0034-alert-debounce-windows-capped-at-seven-days.md) | Both alert debounce windows are capped at seven days | Accepted | 2026-11-28 |
| [0035](0035-float-duration-options-capped-at-seven-or-365-days.md) | The other float seconds and minutes options are capped at seven or 365 days | Accepted | 2026-11-28 |
| [0036](0036-poll-and-updates-intervals-at-least-one-unit.md) | The fast and slow collection intervals are at least one second and one minute | Accepted | 2026-11-28 |
| [0037](0037-apt-state-change-repeats-check-once.md) | install.sh refreshes apt before it starts the service, and a changed apt state repeats the check once | Accepted | 2026-11-28 |
| [0038](0038-dashboard-mode-and-theme-as-token-overrides.md) | Dashboard "mode" is light or dark, a "theme" is a set of custom-property overrides | Accepted | 2026-11-28 |
| [0039](0039-card-colour-only-on-icon-chip.md) | The per-card colour appears only on the icon chip; status colours have a fill and an ink variant | Accepted | 2026-11-28 |
| [0040](0040-dashboard-icons-inline-svg.md) | Dashboard icons are inline stroke SVG in the page, not emoji | Accepted | 2026-11-28 |
| [0041](0041-theme-choice-per-browser-as-pimonitor-style.md) | The theme choice is a per-browser preference, stored as `pimonitor-style` and applied as `data-style` | Accepted | 2026-11-28 |
| [0042](0042-theme-registry-in-theme-init-js.md) | The theme registry and the canvas token readers live once in `theme-init.js` | Accepted | 2026-11-28 |
| [0043](0043-console-colour-only-for-warn-and-crit.md) | In Console, colour is reserved for `warn` and `crit` | Accepted | 2026-11-29 |
| [0044](0044-berry-one-accent-status-colours-for-values.md) | Berry uses one accent colour; status colours stay reserved for values | Accepted | 2026-11-30 |
| [0045](0045-berry-light-ok-ink-darker-for-pill-contrast.md) | Berry's light `ok` ink is one step darker than the issue's palette | Accepted | 2026-11-30 |
| [0046](0046-meter-fill-as-custom-property.md) | A per-core meter's fill is one custom property that each theme maps to its geometry | Accepted | 2026-12-02 |
| [0047](0047-per-core-list-keeps-explicit-list-role.md) | The per-core list keeps its explicit list role despite SonarQube's redundancy rule | Accepted | 2026-12-02 |
| [0048](0048-console-color-ok-in-per-card-accent.md) | Console Color draws the `ok` level in a per-card accent from a cool palette | Accepted | 2026-12-04 |
| [0049](0049-console-rules-shared-by-id-prefix.md) | Console's rules apply to every theme whose id is `console` or starts with `console-` | Accepted | 2026-12-04 |
| [0050](0050-dashboard-scripts-tested-in-headless-chromium.md) | The dashboard scripts are tested in headless Chromium driven by chromedp | Accepted | 2026-12-04 |
| [0051](0051-console-color-cursor-ends-heading-line-with-fallback.md) | Console Color's header cursor ends the heading line and has a plain-text fallback | Accepted | 2026-12-05 |
| [0052](0052-sparkline-caption-span-between-earliest-and-latest-pi-time.md) | The sparkline caption's span runs from the earliest to the latest Pi timestamp, rounded | Accepted | 2026-12-06 |
| [0053](0053-cpu-sparkline-caption-in-whole-percent.md) | The CPU sparkline caption shows whole percent, the detail view keeps one decimal | Accepted | 2026-12-06 |
| [0054](0054-sparkline-canvas-keeps-img-role.md) | The sparkline canvases keep their image role despite SonarQube's role rules | Accepted | 2026-12-06 |
| [0055](0055-header-polling-state-announced-on-change-only.md) | A change of the polling state is announced through a separate status region, once per change | Accepted | 2026-12-06 |
| [0056](0056-ok-marker-renders-alert-badge-level-ok.md) | The Console `OK` marker is the alert badge at level `ok`, visual only, and Load Average has none | Accepted | 2026-12-06 |
| [0057](0057-ups-client-may-reach-a-configured-lan-host.md) | The NUT UPS client may connect to any host the operator configures | Accepted | 2026-12-15 |
| [0058](0058-nut-client-built-from-protocol-document.md) | The NUT client is built from NUT's protocol document, without a real upsd sample | Accepted | 2026-12-15 |
<!-- project:end index -->
