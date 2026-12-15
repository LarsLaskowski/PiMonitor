# Plan: NUT UPS status (battery charge, load, runtime, status)

Source: Issue #306 | [spec.md](spec.md)
Tier: security — the service gains a second outbound network client whose host is operator-chosen (0057), with a guard
on what reaches the protocol (validated UPS names, fixed commands) and new server text on the dashboard.
Security areas touched: Outbound calls (new NUT client, `internal/collector/ups.go`); Parsing of local input (upsd
answers; the YAML config gains the `ups` block); HTTP surface (new route `/api/v1/metrics/ups`); Dashboard XSS (UPS
card text from upsd); Logging (new failure lines naming the upsd address); Privilege separation (comment of `packaging/pimonitor.service` only, no directive)

## Problem / root cause

See [spec.md](spec.md), *Problem*.

## Verified facts

| # | Claim | Evidence | Status |
| - | ----- | -------- | ------ |
| 1 | Nothing reads a UPS today | `grep -rli "upsd\|\bups\b\|nut\b" internal cmd docs README.md`: one PNG only | confirmed |
| 2 | NUT answers `LIST UPS` with `BEGIN LIST UPS` / `UPS <name> "<desc>"` / `END LIST UPS`, `LIST VAR <ups>` with `BEGIN LIST VAR <ups>` / `VAR <ups> <var> "<value>"` / `END LIST VAR <ups>`, errors as `ERR <message> [<extra>…]` (message one element); lines end in `\n`; quoted elements, backslash escapes inside and outside quotes, `#` outside quotes starts a comment | NUT `docs/net-protocol.txt` (master), lines 63–85, 296–343, 700–790 (a real upsd: fact 13, 0058) | confirmed |
| 3 | `ERR` codes include `ACCESS-DENIED`, `UNKNOWN-UPS`, `DRIVER-NOT-CONNECTED`, `DATA-STALE` | same, *Error responses* | confirmed |
| 4 | `ups.realpower.nominal` is watts (VA is `ups.power.nominal`) | NUT variable naming; spec Q4 | confirmed |
| 5 | Sub-resources are registered unconditionally from `metricsSubResources` and serve the identically named snapshot field | `internal/httpapi/routes.go:88-146` | confirmed |
| 6 | `collector` imports `config` (so a shared name rule lives in `config`) | `internal/collector/collector.go:12` | confirmed |
| 7 | openHAB polls on its own goroutine started in `Collector.Run` and joined before it returns; its status has its own lock | `collector.go:365-390`, `openhab.go:232-280` | confirmed |
| 8 | `failureLog` warns on a first or changed failure text, debugs repeats, logs info on recovery | `internal/collector/failurelog.go:28-52` | confirmed |
| 9 | The unit allows `AF_INET AF_INET6 AF_UNIX`, no `IPAddressDeny` | `packaging/pimonitor.service` | confirmed |
| 10 | Statements that the only outbound request is loopback openHAB: `docs/ARCHITECTURE.md:140-141` and `:533`, `SECURITY.md:52-59`, unit comment lines 38-46, `README.md:110-118` | read | confirmed |
| 11 | Fractional integer options are rejected through `integerOptionNames`/`checkIntegerOptions` | `internal/config/config.go:763-800` | confirmed |
| 12 | Card ids are pinned in tests: `internal/web/layout_test.go:98-101`, `palette_test.go` lines 252-261, 602, 873, 1299, 1713, 1808-1815 | grep | confirmed |
| 13 | A real upsd behaves as fact 2 for a CyberPower CP1000PFCLCDa | to verify: the issue's author on a build after merge (not a criterion, N9) | unverified |

## Tests per criterion

| AC | Test(s) | Test file |
| -- | ------- | --------- |
| AC1 | `TestUPSCollector_Poll_OK_AC1` (all N5 keys from a full fixture, `name`, `checked_at` from the injected clock, address from `UPSConfig.Address` of the fake); `TestMetricsSubResources_UPS_AC1` (sub-resource bytes equal the `ups` key of the full snapshot); `TestCollector_Snapshot_UPSStatus_AC1` | `internal/collector/ups_test.go`, `internal/httpapi/routes_test.go`, `internal/collector/collector_test.go` |
| AC2 | `TestUPSCollector_Poll_OptionalVariables_AC2` (table: each variable missing, `n/a`, `NaN`, empty, `0x1p4`, `1e3`, `Inf`, `150`, `-5`); `TestSplitNUTLine_AC2` (escapes `\"` `\\`, `#` inside quotes, comment outside, unterminated quote); `TestParseUPSStatusFlags_AC2` (17 words, 17-char word, lower case, control char → nil) | `internal/collector/ups_test.go` |
| AC3 | `TestUPSCollector_Poll_Discovery_AC3` (fake records the exact command lines: empty name → `LIST UPS`, `LIST VAR x`, `LOGOUT`; set name → `LIST VAR myups`, `LOGOUT`; zero/two UPS; listed name `a b`/`x;y` → `INVALID-RESPONSE`, no `LIST VAR` received) | `internal/collector/ups_test.go` |
| AC4 | `TestUPSCollector_Poll_Failures_AC4` (refused port, silent peer with `Timeout` 50 ms, close mid-list, `ERR DATA-STALE`, `ERR bad!code`, HTTP answer, `VAR` for another UPS, 64 KiB + 1 bytes, ok after `END` with no/garbage `LOGOUT` reply; each after an ok poll: values gone) | `internal/collector/ups_test.go` |
| AC5 | `TestUPSCollector_Status_PendingBeforeFirstPoll_AC5`; `TestCollector_Snapshot_UPSDisabled_AC5` (listener sees no connection); `TestCollectorConfig_UPS_AC5` | `internal/collector/ups_test.go`, `internal/collector/collector_test.go`, `cmd/pimonitor/main_test.go` |
| AC6 | `TestUPSCollector_Status_NotBlockedByPoll_AC6` (a poll held by a hung fake; `Status` returns); `TestUPSCollector_Run_NoOverlap_AC6` (fake counts concurrent connections with a 1 ms interval and a slow answer: max 1); `TestCollector_Run_UPSDoesNotDelayTicks_AC6` (hung fake, first snapshot timestamp set while UPS still `pending`) | `internal/collector/ups_test.go`, `internal/collector/collector_test.go` |
| AC7 | `TestUPSCollector_Poll_Logging_AC7` (capturing `slog` handler: refused → WARN; same again → DEBUG; `ERR DATA-STALE` → WARN; ok → INFO `recovered`; each text names the address; no line holds the local port) | `internal/collector/ups_test.go` |
| AC8 | `TestDefault_UPS_AC8`; `TestValidate_UPS_AC8` (table of E10 texts, exact; `::1`, `fd00::10`, `nut.lan` accepted; `[::1]`, `fe80::1%eth0`, `tcp://x`, `x:3493`, `x/y`, `""`, port 0/65536, name 65 chars, `a b`; checked with `enabled: false`); `TestLoad_UPSPortFractional_AC8` | `internal/config/config_test.go` |
| AC9 | `TestAppJS_UPSCardVisibility_AC9` (states × preference, `disabled`/`pending` hidden); `cardDomIDs` gains `card-ups` (`TestAppJS_CardDefsCoverAllCards`) | `internal/web/ups_test.go`, `internal/web/layout_test.go` |
| AC10 | `TestAppJS_UPSStatusLine_AC10` (table: `OL CHRG` ok, `OB DISCHRG` warn, `OB LB` crit, `OL LB` warn, `OL FSD` crit, `OL RB` warn, `CAL` Unknown warn, no flags `Unknown` warn); `TestAppJS_UPSValueLevels_AC10` (charge vs warning/low, absent thresholds, runtime vs low, `–`); `TestAppJS_UPSFailureTexts_AC10`; `TestAppJS_UPSTextOnlyViaTextContent_AC10` (flags `<img>` rendered as text) | `internal/web/ups_test.go` |
| AC11 | `TestAppJS_UPSRuntimeFormat_AC11` (0, 59, 60, 3599, 3600, 3661, 59.9, −1 → `–`; charge 150 → `150 %`) | `internal/web/ups_test.go` |
| AC12 | check: Reviewer — `git diff` of `go.mod`/`go.sum` empty, no `exec.` in `ups.go`, no directive line in the unit's diff; the command set is pinned by AC3's recorded lines | — |
| AC13 | check: Reviewer — each file of *Documentation updates* marked AC13 names the UPS client, remote hosts and the spoofing limit | — |

## Approach

**Config (`internal/config/config.go`).** New `UPS` block, `Config.UPS`, defaults `false`/`localhost`/`3493`/`""`.
`UPS.validate()` (private, called from `Validate` always) checks host, port and name with the E10 texts. Host
accepted: `netip.ParseAddr` succeeds without a zone, or a host name of 1–253 characters whose dot-separated labels
are 1–63 of `A-Za-z0-9-`, not starting or ending with `-`; everything else (brackets, `:`, `/`, `@`, scheme, space,
empty) is rejected. `ValidUPSName` is the one name rule, used by `validate` and by the collector for names upsd
lists. `ups.port` joins `integerOptionNames` and the shadow struct. `Address()` is `net.JoinHostPort(host, port)`.

**Client (`internal/collector/ups.go`).** `UPSCollector` mirrors `OpenHABCollector`: `Run` polls at once and then on
a ticker of `Interval` (main maps `cfg.FastInterval()`); polls run on that one goroutine, so they never overlap.
`Status` returns the stored status under an `RWMutex`, `pending` before the first poll; the poll holds no lock while
it does I/O. One poll:
1. Dial `Address` with a `net.Dialer` under `context.WithTimeout(ctx, Timeout)` (zero → 5 s); set the connection
   deadline to the same instant; `context.AfterFunc` on the per-poll timeout context (whose `cancel` is deferred) closes the connection on shutdown or at the deadline; nothing is registered on `Run`'s context. No proxy.
2. Name: the configured one, or `LIST UPS` → exactly one `UPS` line whose name passes `config.ValidUPSName`.
3. `LIST VAR <name>`, read to `END LIST VAR <name>`; then write `LOGOUT\n` without reading a reply, close. The
   result is fixed once `END` is read.
4. All reads go through one `bufio.Reader` over an `io.LimitedReader` of 64 KiB + 1 raw bytes for the whole poll;
   EOF with the limit spent is `RESPONSE-TOO-LARGE`.

Private helpers the tests call: `splitNUTLine(line string) ([]string, bool)` (the protocol's tokenizer: unescaped
space/tab separate; `"` opens a quoted element only at its start; `\` takes the next character literally, also in
quotes; `#` outside quotes ends the line; an unterminated quote or a trailing `\` → false; `=` is an ordinary
character, fail-closed by the token counts below); `readNUTList(r *bufio.Reader, kind, name string) ([][]string,
error)` (first line `ERR <code> …` → error; else exactly `BEGIN LIST <kind> [name]`, item lines of 3 (`UPS`) or 4
(`VAR <name> <var> <value>`) tokens with the right first token and UPS name, then the matching `END`; anything else
→ `INVALID-RESPONSE`); `parseNUTNumber(s string) (float64, bool)` (regexp `^-?[0-9]+(\.[0-9]+)?$`, then
`strconv.ParseFloat`, finite only); `parseUPSStatusFlags(s string) []string` (fields by spaces, each
`^[A-Z0-9]{1,16}$`, at most 16, else nil). A later duplicate `VAR` overwrites an earlier one; unknown variables are
skipped. `ERR` codes must match `^[A-Z0-9-]{1,32}$`, else `INVALID-RESPONSE`.

Failures are one private error type carrying state, code and a fixed log text (never upsd's own bytes, never the
local port): dial errors as `net` returns them (they name only the remote address); a deadline →
`upsd <addr>: no complete answer within <timeout>`; EOF → `upsd <addr>: connection closed before the answer ended`;
any other I/O error → `upsd <addr>: connection failed`; `upsd <addr>: ERR <code>`, `… invalid response`,
`… response larger than 64 KiB`, `… no UPS listed`, `… several UPS listed, set ups.name`. One `failureLog`
`observe(log, "UPS poll failed", err)` per poll (0001). A failed poll stores `state`, `error` (for `error`), `name`
if known and `checked_at`, no values.

**Collector wiring.** `Config.UPS`; `New` builds the `UPSCollector` when enabled; `Run` starts its loop beside the
openHAB loop and joins it. `Snapshot()` copies `latest` under its lock, then sets `UPS` from the UPS collector (or
`{state: disabled}`) after unlocking; `UPSStatus` values are replaced per poll, never mutated, so the copy shares
no mutable state. `Snapshot.UPS` is `json:"ups"`. Not persisted, not in alerts or Prometheus.

**Route.** One entry `{name: "ups", …}` in `metricsSubResources`; the skeleton holds it for real.

**Dashboard** (layout fixed here; finer look free for the Tester, approved in step 9):
- `index.html`: `<section class="card accent-ups hidden" id="card-ups">` after `card-openhab`, `h2` with an inline
  battery SVG (`aria-hidden`, as 0040) and `UPS`, body `<div id="ups-body">`; no alert badge.
- `app.js`: `CARD_DEFS` gains `{ id: 'ups', domId: 'card-ups', label: 'UPS' }` last; `applyLayout` skips `ups` as
  it skips `network`/`openhab`; one shared `applyDataCardVisibility(id, domId, qualifies)` replaces the body of
  `applyOpenHABVisibility` and serves the UPS card. `renderMetrics` calls `renderUPS(snap.ups)`.
- Body, in order: the status line (`text-tile-value`, class `metric-warn`/`metric-crit` at those levels) reading
  `<Label> (<flags joined by one space>)`, or `Unknown` without flags; rows `Battery` (`<whole number> %`, bar),
  `Runtime` (`fmtRuntime`), `Load` (`<whole number> %`, bar), built with the openHAB row helper renamed
  `statRow` (all its call sites). Charge and runtime value text and the charge bar fill take their S4 level as the
  memory bar does; load has none. `unreachable`/`error`: the status line `Not reachable` / `Error: <code>` at
  `warn`, no rows. The card has `card-warn` at status level `warn`/`crit` or in those two states. Text only via
  `textContent`.
- `style.css`: `--accent-ups` in every palette block that declares `--accent-openhab` (12 today) and the `.accent-ups`
  rule: Clear `#4d7c0f`/`#84cc16` (the palette tests' contrast rules decide; the Dev may adjust and reports it),
  Console and Berry by their rules, Console Color sky `#0284c7`/`#38bdf8`.

Early draft PR: no

## Options considered

1. **Poll inside the fast tick** — a 5 s upsd timeout would delay every metric (N2) and raise the `/healthz`
   staleness bound; lost to an own loop as for openHAB (0014).
2. **Own route `/api/v1/ups` like openHAB** — the issue asks for the per-metric pattern; a sub-resource keeps one
   representation and lets the dashboard read it from the metrics poll it already makes.
3. **Shell out to `upsc`** — needs `nut-client` on the Pi, a subprocess and a parser of its output; the TCP
   protocol is small and stdlib-only.
4. **One persistent connection** — saves a handshake every 5 s but needs reconnect logic and a liveness check; one
   connection per poll is simpler and bounded (N3).
5. **Loopback only / STARTTLS and login** — 0057.
6. **A bad status word fails the poll (`INVALID-RESPONSE`)** — would blank the numeric values of a real UPS for one
   odd flag; spec challenge M2 settled on dropping only `status_flags`.
7. **A fixed default name `ups`, an `auto` mode** — spec Q1, Q2.

## Affected projects and types

| Project | Type / file | Change |
| ------- | ----------- | ------ |
| `internal/config` | `config.go` | `UPS`, `Config.UPS`, defaults, validation, `ValidUPSName`, `ups.port` integer check |
| `internal/collector` | `ups.go` (new) | `UPSCollector`, `UPSConfig`, `UPSStatus`, states, codes, protocol helpers |
| `internal/collector` | `collector.go`, `types.go` | `Config.UPS`, loop start/join, `Snapshot()` overlay, `Snapshot.UPS` |
| `internal/httpapi` | `routes.go` | `ups` sub-resource |
| `cmd/pimonitor` | `main.go` | `collectorConfig` maps `cfg.UPS` |
| `internal/web/assets` | `index.html`, `app.js`, `style.css` | UPS card, layout entry, shared visibility and row helpers, accent tokens |

## Signatures (for the Dev's skeleton)

`internal/config`:
- `type UPS struct` with the fields `Enabled bool`, `Host string`, `Port int`, `Name string` (YAML keys enabled,
  host, port, name)
- `Config.UPS UPS` (YAML key ups)
- `func (u UPS) Address() string`
- `func ValidUPSName(name string) bool`

`internal/collector`:
- `const UPSStateDisabled = "disabled"`, `const UPSStatePending = "pending"`, `const UPSStateOK = "ok"`,
  `const UPSStateUnreachable = "unreachable"`, `const UPSStateError = "error"` (one `const` block)
- `const UPSErrorNoUPS = "NO-UPS"`, `const UPSErrorSeveralUPS = "SEVERAL-UPS"`,
  `const UPSErrorInvalidResponse = "INVALID-RESPONSE"`, `const UPSErrorResponseTooLarge = "RESPONSE-TOO-LARGE"`
- `type UPSConfig struct` with the fields `Enabled bool`, `Address string`, `Name string`,
  `Interval time.Duration`, `Timeout time.Duration` and `Now` (a function returning the current time, nil meaning the wall clock)
- `type UPSStatus struct` with the fields `State string`, `Error string`, `Name string`, `CheckedAt *time.Time`,
  `StatusFlags []string`, `BatteryChargePercent *float64`, `BatteryChargeLowPercent *float64`,
  `BatteryChargeWarningPercent *float64`, `BatteryRuntimeSeconds *float64`, `BatteryRuntimeLowSeconds *float64`,
  `LoadPercent *float64`, `InputVoltageVolts *float64`, `OutputVoltageVolts *float64`,
  `BatteryVoltageVolts *float64`, `RealpowerNominalWatts *float64`; each JSON key is the spec's N5 key (the field
  name in snake case, realpower_nominal_watts for the last), every one but state with omitempty
- `type UPSCollector struct` (unexported fields)
- `func NewUPSCollector(cfg UPSConfig, log *slog.Logger) *UPSCollector`
- `func (c *UPSCollector) Run(ctx context.Context)`
- `func (c *UPSCollector) Poll(ctx context.Context)`
- `func (c *UPSCollector) Status() UPSStatus`
- `Config.UPS UPSConfig`; `Snapshot.UPS UPSStatus` (JSON key ups)

The skeleton holds for real: the route entry, the `collectorConfig` mapping, `Config.UPS` defaults, the card markup
and `CARD_DEFS` entry. The protocol helpers of *Approach* are private: the skeleton adds them as stubs so the tests
compile.

## Test files

`internal/collector/ups_test.go` (new, with the double `fakeUPSD`: a `net.Listen("tcp", "127.0.0.1:0")` server that
records each command line and answers from a script per command, with switches for silence, early close and
slow answers), `internal/collector/collector_test.go`, `internal/config/config_test.go`,
`internal/httpapi/routes_test.go`, `cmd/pimonitor/main_test.go`, `internal/web/ups_test.go` (new),
`internal/web/layout_test.go`.

Existing test code to adapt (Tester): `layout_test.go` `cardDomIDs` (+`card-ups`); `palette_test.go` card lists at
lines 252-261 (Clear tokens), 602, 873, 1299, 1713 (`berryCards`, comment "ten" → "eleven") and 1808-1815 (Console
Color tokens), each gaining `ups`. A grep of `internal/web/*_test.go` for `accent-ups`, `card-ups`, `ups-body`,
`statRow`, `openhabRow` and `applyDataCardVisibility` finds no absence check; `openhabRow` is named by no test.

Files no unit test can cover: none.

## Areas

- New area **UPS**, `docs/areas/ups.md` (+~900 words; index row: scope "The NUT UPS read: enabling, host, port and
  name, discovery, states and error codes, variables and their presence, limits, logging, remote hosts, the UPS
  card"; not here: config rows ([Configuration](configuration.md)), JSON shape ([`API.md`](../API.md))). It holds the
  card's rules too, so `dashboard.md` only links.
- `docs/areas/configuration.md` (2971 words, +~170): the `ups` table with validation texts.
- `docs/areas/dashboard.md` (4441 words, +~60): card list and layout ids gain UPS/`ups`; the "shown only when its
  data allows it" sentence names the UPS card with a link to `ups.md`.
- `docs/areas/dashboard-look.md` (2763 words, +~20): Console Color's "ten per-card accents" → eleven, UPS in sky.
- `docs/areas/http-api.md` (2565 words, +~5): route-table row gains `/ups`.
- `docs/areas/metrics.md` (3405 words, +~25): cadence note that the UPS poll runs on its own loop, link.

## Documentation updates

All Dev, written once the code is green, except where noted. The `docs/areas/README.md` index row and a stub
`docs/areas/ups.md` (heading and scope) come with the G1 skeleton, so `decision-check.py` accepts `Area: UPS` of
0057/0058 from step 4 on.
- The area documents above.
- `docs/API.md`: the `ups` object in `GET /api/v1/metrics` with every key's presence rule (N5), the sub-resource row,
  `/api/v1/metrics/ups` in the `by_route` key list and example.
- `docs/ARCHITECTURE.md` (AC13): lines 140-141 and 533 — the NUT client as a second network client, to an
  operator-chosen host, linking 0057.
- `SECURITY.md` (AC13): threat model entry for the NUT client (plain TCP, anonymous, fixed commands, limits, values
  spoofable and display-only).
- `README.md` (AC13): feature list entry; lines 110-118 (what the service reads/contacts); Configuration mention.
- `packaging/pimonitor.example.yaml`: commented `ups` block with defaults.
- `packaging/pimonitor.service` (AC13): comment lines 38-46 name the NUT client; no directive.
- `.squad/project.md` (+~45 words; Dev reports the text, orchestrator writes it): *Outbound calls* gains the NUT
  client (`internal/collector/ups.go`, operator-chosen host, plain TCP, 5 s, 64 KiB, 0057); *Parsing of local input*
  gains upsd answers; *Integration surface* unchanged.
- `docs/UNIT_TESTS.md` (Test doubles +~35 words, Tester): `fakeUPSD` (`internal/collector/ups_test.go`).
- Release-notes label `feature` on the PR (orchestrator).

## Architecture check

- Main service never needs root: unchanged, no new privilege or directive.
- v1 shapes: a new key `ups` and a new sub-resource — additive (0018).
- Missing source: upsd absent → `unreachable` and a logged warning, never a crash or invented value.
- `gopkg.in/yaml.v3` only dependency: the client is stdlib `net`.
- Collection never stalled: own loop, 5 s bound (as 0014).
- History, webhooks, `install.sh`: untouched.
- 0013 stays in force for openHAB; 0057 records the new client's different rule.

## Security considerations

- [x] The 64 KiB bound counts raw bytes read from the socket, before unescaping; unescaping only shrinks.
- [x] Texts that reach users: the `error` codes (from the fixed set or a validated `ERR` code), the logged texts of
  *Approach* (fixed, with the configured address and a validated code), config errors of E10. No upsd byte other
  than a validated code, name or flag, or a parsed number, reaches a response, the page or a log.
- Commands: only `LIST UPS`, `LIST VAR <name>`, `LOGOUT`; `<name>` passes `ValidUPSName` whether from the config or
  from upsd, so no space, quote, newline or backslash can enter a command.
- Resource bounds: one connection and one goroutine, 5 s per poll; the test seam is `UPSConfig.Timeout` and the
  fake's concurrent-connection count (AC6).
- Accepted forms of the host guard (E10): IPv4 and IPv6 literals without zone, RFC 1123 host names; the dialer
  resolves names, so `localhost` follows `/etc/hosts` — intended, any host is allowed (0057).

## Decision records

- `docs/decisions/0057-ups-client-may-reach-a-configured-lan-host.md` (Proposed)
- `docs/decisions/0058-nut-client-built-from-protocol-document.md` (Proposed)

## Out of scope / follow-ups

The spec's *Out of scope*. Proposed follow-up issues, created once real users report values: "UPS alerts and
webhooks", "UPS history and Prometheus export". After release the orchestrator asks the issue's author on #306 to
test the build (fact 13, 0058).

## Challenge notes

### Plan challenge: feature 306 (NUT UPS collector)

The plan holds up. I checked facts 1, 5–12 against the code and they are correct, with one miscount noted below:
- `routes.go:88-146` registers the sub-resources from `metricsSubResources`.
- `collector.go:12` imports `config`.
- `collector.go:365-390` starts and joins the openHAB loop, and `openhab.go:232-280` is that loop.
- `failurelog.go:28-52` has the warn, debug and info rules.
- The unit has `RestrictAddressFamilies` at line 60 and no `IPAddress*` directive.
- The "only outbound request" statements are at `ARCHITECTURE.md:140-141` and `:533`, `SECURITY.md:52-59`, unit comment lines 38-46, and `README.md:110-118`.
- `integerOptionNames` and its shadow struct are at `config.go:763-800`.
- The card lists are pinned at `layout_test.go:98-101` and `palette_test.go:252-261`, 602, 873, 1299, 1713 and 1808-1815.

Fact 1 also holds: the only UPS/NUT hits outside `specs/` are a PNG and records 0057/0058. Facts 2–3 and the protocol line numbers cannot be checked from here; fact 13 is correctly marked unverified.

The scope fits the issue. No-change is not an option, because nothing reads a UPS today. The tier (security) is right. I found no simpler option the plan missed. The missing-sample rule (`routing.md:374-377`) is met: the Product Manager chose option (b), and 0058 records the residual risk.

#### Objections (all minor)

1. **minor: the palette block count is wrong.** `style.css` declares `--accent-openhab` in 12 blocks (lines 28, 87, 143, 203, 258, 314, 372, 427, 483, 526, 542, 559), not 13. Instruction: add `--accent-ups` to every block that declares `--accent-openhab` (12 today), and do not hunt for a 13th.

2. **minor: some dial errors would not name host and port, so E9/AC7 would not hold.** The plan logs dial errors "as `net` returns them". A failed name lookup gives `dial tcp: lookup nut.lan …: no such host`, which has neither the configured host:port nor the port. For `localhost`, the error names the resolved IP, not `localhost:3493`. AC7 passes anyway, because the fake is on `127.0.0.1`. Instruction: wrap every dial error as `upsd <addr>: %w`, with `<addr>` = `UPSConfig.Address`, so every failure text starts with the configured address. AC7 should assert that prefix on the refused case.

3. **minor: an empty quoted element must still count as a token.** E6 says an empty value drops only its key. That only works if `VAR u ups.status ""` splits into 4 tokens; a tokenizer that drops empty elements gives 3 tokens, and the whole poll fails as `INVALID-RESPONSE`. Instruction: `TestSplitNUTLine_AC2` includes `VAR u x ""`, expecting 4 tokens with the last one empty. `TestUPSCollector_Poll_OptionalVariables_AC2` sends the "empty" case as a quoted `""` on the wire.

4. **minor: the UPS card misses two layout code paths.** `applyLayout` skips `ups` (plan), so only the visibility helper decides whether the card is shown. `setCardVisible` (`app.js:925-938`) and `resetLayout` (`app.js:972-980`) call only `applyOpenHABVisibility` and `applyNetworkVisibility`. Without a change there, toggling or resetting the UPS card in the layout dialog takes effect only at the next metrics poll. Instruction: call the UPS card's `applyDataCardVisibility` (from `latestSnapshot.ups`) in both functions, and cover "preference toggled with no new poll" in `TestAppJS_UPSCardVisibility_AC9`.

5. **minor: two parts of `ARCHITECTURE.md` are missing from the documentation list.** The plan names only lines 140-141 and 533. The area list (`ARCHITECTURE.md:15-33`) needs an entry for the new area `ups.md`. The mermaid diagram (`:44`) shows only "openHAB REST API (loopback only)" feeding the collector. Instruction: add a UPS entry to the area list and a `upsd (NUT, configured host)` node to the diagram.

6. **minor: a real sample of the issue's UPS model exists and is not used.** NUT's Device Dump Library (`networkupstools/nut-ddl`) has real `upsc` dumps of the exact model in the issue, `Cyber_Power_Systems/Cyber_Power_Systems__CP1000PFCLCD__usbhid-ups__2.6.3__01.dev` and `…__2.6.0__01.dev`. GitHub code search found both paths; I could not read their contents from this session (no repository access). Instruction: the Tester builds the variable values of the full `LIST VAR` fixture from one of these dumps (anonymize the serial; wrap each value in the documented `VAR <ups> <var> "<value>"` framing), and the Lead names the file in 0058 as the source of the value formats. This lowers the residual risk without asking the issue's author for anything, so it fits the Product Manager's answer to Q6.

7. **minor: the full-snapshot byte test would pass with nothing in `ups`.** `TestMetricsSubResources_MatchFullSnapshot` compares bytes over `fullSubResourceSnapshot()` (`routes_test.go:122`). Without UPS values in it, the `ups` sub-test compares only the zero value. Instruction: give `fullSubResourceSnapshot()` an `ok` `UPSStatus` with flags, `checked_at` and several values, so `TestMetricsSubResources_UPS_AC1` and the existing byte test compare a populated object.

## Security notes

Security review, mode `plan`: specs/feature-306-nut-ups/ (spec.md, plan.md, decisions 0057 and 0058)

I found no blocking issues and three non-blocking ones. Tier `security` is the right tier. Decision 0057 holds: allowing any operator-configured host is acceptable because no secret is sent, only `root` writes the config file, the values are display-only, and spoofing is documented as a known limit (N6, AC13). The command guard is sound. Only `LIST UPS`, `LIST VAR <name>` and `LOGOUT` are sent, and `ValidUPSName` checks the name whether it comes from the config or from `LIST UPS`, so no space, quote, CR/LF or backslash can get into a command. All other text from upsd is checked against anchored patterns before it reaches the API, the page (`textContent` only) or the log. Logging uses fixed texts plus the validated address.

**What I read**
- `.squad/project.md`, `SECURITY.md`
- `internal/httpapi/routes.go:80-150`: sub-resources go through `apiRoute`, so `api_key`, in-flight limit, gzip and no-store all apply to `/api/v1/metrics/ups`.
- `internal/collector/failurelog.go`
- The openHAB dial pattern in `internal/collector/openhab.go:709-750`
- `packaging/pimonitor.service` (the comment block at lines 30-46)

**Measurements**

Go 1.27, scratch module `/tmp/claude-0/-home-user-PiMonitor/f41a5071-3707-5014-a613-5e25703789dc/scratchpad/m1/main.go`, run with `go run .`:
```
refused: dial tcp 127.0.0.1:37583: connect: connection refused
dns: dial tcp: lookup nonexistent.invalid on 203.0.113.53:53: no such host
read deadline: read tcp 127.0.0.1:37668->127.0.0.1:41661: i/o timeout
overflow: +Inf strconv.ParseFloat: parsing "1000…0": value out of range inf=true
json inf: json: unsupported value: +Inf
regexp trailing newline: false
```
- Dial errors name only the remote address (and the DNS server). Read errors include the local port, which confirms the plan's choice of fixed texts for post-dial I/O errors.
- Go's `$` does not match before a trailing `\n`, so the anchored flag, code and name patterns hold.
- The dial-timeout case could not be observed: the sandbox refused 10.255.255.1 at once. AC4's silent-peer test covers that path.

Scratch module `/tmp/claude-0/-home-user-PiMonitor/f41a5071-3707-5014-a613-5e25703789dc/scratchpad/m2/main.go`, `go run .`, 100,000 `context.AfterFunc` registrations:
```
no stop, run ctx: +23725 KiB
per-poll ctx cancelled: +211 KiB
```

**Findings**

1. [NON-BLOCKING] **`context.AfterFunc` may be registered on the wrong context** (plan.md, *Approach*, step 1). The plan says "`context.AfterFunc` closes the connection on shutdown" but does not say which context it is registered on. If it goes on `Run`'s long-lived context and its `stop` is never called, every poll leaves one registration (and the closed `net.Conn` it captures) behind for the life of the process. The m2 measurement shows about 240 bytes retained per registration without the closed connection; that is about 17,000 registrations a day at 5 s. That breaks the claim under *Security considerations* that resources are bounded to "one connection and one goroutine".
   Smallest fix, replacing the step-1 sentence verbatim with: "`context.AfterFunc` on the per-poll timeout context (whose `cancel` is deferred) closes the connection on shutdown or at the deadline; nothing is registered on `Run`'s context." The Tester may pin this with a test that runs many `Poll` calls and checks that the run context's registrations do not grow, or the Reviewer checks it in the diff.
   Recommendation: fix now

2. [NON-BLOCKING] **No test for decimal overflow to infinity** (plan.md, *Tests per criterion*, AC2; *Approach*, `parseNUTNumber`). The regex `^-?[0-9]+(\.[0-9]+)?$` accepts a value like `1` followed by 400 zeros. `strconv.ParseFloat` turns that into `+Inf` with an error, and m1 shows `encoding/json` refuses `+Inf`. Because `Snapshot.UPS` is part of `GET /api/v1/metrics`, one such value from a spoofed upsd, or from a local user holding port 3493, would make the whole metrics response fail (decision 0022's `500`), and the dashboard with it, not just the UPS card. "Finite only" in the plan covers this, but AC2's table has `Inf`, `0x1p4` and `1e3` and no case that overflows.
   Smallest fix: add `1` + 400 × `0` and `-1` + 400 × `0` to the `TestUPSCollector_Poll_OptionalVariables_AC2` table (key absent), plus one assertion that the full snapshot with those inputs still JSON-encodes.
   Recommendation: fix now

3. [NON-BLOCKING] **Privilege separation is missing from *Security areas touched*** (plan.md header; *Documentation updates* edits `packaging/pimonitor.service`). The `.squad/project.md` entry *Privilege separation* covers the `packaging/` units, and the plan changes that unit's hardening comment. The change is a comment only (N8, AC12: no directive), so the risk is nil, but the area should be listed.
   Smallest fix, appended verbatim to the *Security areas touched* line: "; Privilege separation (comment of `packaging/pimonitor.service` only, no directive)".
   Recommendation: fix now

**Not a finding, noted**
- Fact 13 (no real upsd answer) is a functional risk. The Product Manager accepted it in 0058, and no security property depends on it: the parser fails closed on anything off the documented framing, and the 64 KiB raw-byte bound plus the 5 s deadline do not depend on upsd's format.
- What memory a poll keeps is bounded by the 64 KiB read limit: the `[][]string` from `readNUTList` and the tokens of one long line are transient and stay in the hundreds of KiB at most.
- A host name made only of digits (e.g. `127.1`) passes the host-name rule. That has no security effect because 0057 allows any host.
