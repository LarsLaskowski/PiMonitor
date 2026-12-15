# Spec: NUT UPS status (battery charge, load, runtime, status)

Source: Issue #306
Status: Approved by Product Manager

## Problem

An operator whose Pi is protected by a UPS managed by Network UPS Tools (NUT) cannot see the UPS in PiMonitor: no
collector, route or card reads a UPS today (no `ups`, `nut` or `upsd` in `internal/`, `cmd/` or `docs/`). Whether
the Pi runs on mains or battery, how much charge and runtime are left and how loaded the UPS is must be read with
`upsc` on a shell. The issue's author runs two Pis, one with the UPS on USB (`upsd` local) and one that reaches
that `upsd` over the LAN, and wants both dashboards to show it. The variables wanted are listed in the issue;
NUT names `ups.realpower.nominal` in watts, not VA as the issue's table says.

## Scenarios

- S1: Given `ups.enabled: true`, `upsd` on `localhost:3493` and one UPS on it whose `ups.status` is `OL CHRG`, when
  the poll after startup has finished, then `GET /api/v1/metrics/ups` returns `state: "ok"`, the UPS `name`,
  `status_flags: ["OL", "CHRG"]` and every variable of the issue's table upsd reported, under the keys of N5, and
  `GET /api/v1/metrics` carries the same object under `ups`.
- S2: Given S1, when the operator opens the dashboard, then a card "UPS" shows the status line `On Line (OL CHRG)`,
  the battery charge in %, the estimated runtime and the load in %.
- S3: Given the UPS switches to battery (`OB DISCHRG`), when the next poll has finished, then the API reports the new
  flags and the card's status line reads `On Battery (OB DISCHRG)`. The label comes from `OL`, `OB` and `LB` only:
  `Low Battery` with `LB` and without `OL`, else `On Battery` with `OB`, else `On Line` with `OL`, else `Unknown`;
  all flags follow in parentheses as received. The level: `crit` with `Low Battery` or `FSD`; otherwise `warn` with
  `On Battery`, `Unknown`, or any of `LB` (on line, recharging after an outage), `RB`, `OVER`, `BYPASS`, `OFF`,
  `ALARM`; otherwise `ok`.
- S4: Given upsd reports `battery.charge.warning` and `battery.charge.low`, when the charge is at or below the low
  value the charge is colored `crit`, otherwise at or below the warning value `warn`, otherwise `ok`. A threshold
  upsd does not report is not applied. The runtime is colored `crit` at or below `battery.runtime.low`, else `ok`.
- S5: Given `ups.name` is empty (the default), when PiMonitor polls, then it asks upsd for its UPS list and uses the
  only UPS on it. Given `ups.name: myups`, it asks for exactly that UPS.
- S6: Given `ups.host: 192.168.1.10` (the second Pi of the issue), when PiMonitor polls, then it reads the UPS from
  that host exactly as from a local upsd.
- S7: Given `ups.enabled: false` (the default), then PiMonitor opens no connection, `ups` is `{"state": "disabled"}`
  in both responses and the dashboard shows no UPS card.
- S8: Given a UPS model that lacks some variables (no `input.voltage`, no `battery.charge.warning`), then their keys
  are absent from `ups`, the card shows `–` for a displayed value that is absent, and nothing else changes.

## Errors and edge cases

- E1: upsd is not running, refuses the connection, does not answer within the timeout of N3 or closes the
  connection early: `state: "unreachable"`, no values; the card shows `Not reachable` in its warning state.
- E2: upsd answers `ERR <code>` (e.g. `UNKNOWN-UPS` for a wrong `ups.name`, `DATA-STALE`, `DRIVER-NOT-CONNECTED`,
  `ACCESS-DENIED`): `state: "error"`, `error: "<code>"`, no values; the card shows `Error: <code>` in its warning
  state. A code that is not 1–32 characters of `A-Z`, `0-9` and `-` is reported as `INVALID-RESPONSE`.
- E3: `ups.name` is empty and upsd lists no UPS: `error: "NO-UPS"`; it lists several: `error: "SEVERAL-UPS"` (the
  operator must set `ups.name`). A listed name that breaks the rule of N4 is never sent back: `INVALID-RESPONSE`.
- E4: The peer is not upsd (an HTTP server on the port, garbage, a line without the expected `BEGIN`/`VAR`/`END`
  framing, a `VAR` line for another UPS): `error: "INVALID-RESPONSE"`, no values.
- E5: The answer of one poll exceeds the size limit of N3: `error: "RESPONSE-TOO-LARGE"`, no values.
- E6: A known variable whose value is not a finite number (`"n/a"`, `"NaN"`, empty), or an empty `ups.status`: that
  key is absent; the other values are reported. Unknown variables are ignored. Values are reported as upsd sends
  them, never clamped or derived (a charge of `150` is `150`). A number is decimal only: an optional `-`, digits and
  an optional `.` fraction; hex floats, exponents, `Inf` and `NaN` are not numbers.
- E12: A `ups.status` word that is not 1–16 characters of `A-Z` and `0-9`, or more than 16 words: `status_flags` is
  absent (the card reads `Unknown` at `warn`); the other values are reported.
- E7: Quoted values with escapes (`\"`, `\\`) are decoded as the NUT protocol defines; a value with a `#` inside
  quotes is literal.
- E8: A poll fails after a successful one: the old values are dropped, not kept (a stale `On Line` would mislead).
- E9: Failures are logged as [decision 0001](../../docs/decisions/0001-optional-sources-log-failures-once.md) says
  for optional sources: a warning on the first failure and on every change of its text, at debug while the same
  failure repeats, one info line on recovery. The text names host and port and the connection error (`unreachable`)
  or the code (`error`).
- E10: Invalid configuration fails startup with one of these texts, also while `ups.enabled` is `false`:
  `ups.host must be a host name or an IP address without scheme, port or path (got "<value>")` (a bare IPv6 literal
  such as `::1` or `fd00::10` is allowed; a bracketed or zoned form is rejected),
  `ups.port must be between 1 and 65535 (got <value>)`,
  `ups.name must be empty or 1 to 64 characters from A-Z, a-z, 0-9, '.', '_' and '-' (got "<value>")`; a fractional
  port is rejected as for the other integer options.
- E11: Before the first poll has finished: `state: "pending"`, no values; the card stays hidden.

## Non-functional requirements

- N1: Opt-in: new block `ups` with `enabled` (default `false`), `host` (default `localhost`), `port` (default
  `3493`) and `name` (default empty). The UPS is polled every `poll_interval_seconds`; no option of its own.
- N2: The UPS poll never delays or fails the other metrics, a slow upsd included; at most one poll runs at a time.
- N3: One TCP connection per poll, closed after it; the whole poll is abandoned after 5 s; at most 64 KiB are read
  per poll. Once `END LIST VAR` is read the poll's result is final: the reply to `LOGOUT`, or a close before it,
  changes nothing.
- N4: Only fixed commands are sent (`LIST UPS`, `LIST VAR <name>`, `LOGOUT`); the only interpolated value is a UPS
  name of 1–64 characters from `A-Z`, `a-z`, `0-9`, `.`, `_`, `-`, from the configuration or the list upsd returned.
  Read-only and anonymous: no `USERNAME`, `PASSWORD`, `SET` or `INSTCMD`, no credentials in the configuration.
- N5: Response keys of `ups`: `state` (`disabled`, `pending`, `ok`, `unreachable`, `error`; always present),
  `error` (only with `error`), `name` (when known), `checked_at` (time the last poll finished; absent while
  `disabled` or `pending`), and with `ok` each of `status_flags` (array of the `ups.status` words in upsd's order),
  `battery_charge_percent`, `battery_charge_low_percent`, `battery_charge_warning_percent`,
  `battery_runtime_seconds`, `battery_runtime_low_seconds`, `load_percent`, `input_voltage_volts`,
  `output_voltage_volts`, `battery_voltage_volts`, `realpower_nominal_watts` only when upsd reported the variable
  with a valid value. A new key in `GET /api/v1/metrics` and a new sub-resource: additive to v1
  ([0018](../../docs/decisions/0018-new-key-in-v1-response-is-no-shape-change.md)).
- N6: Remote hosts: any host the operator configures is allowed (the issue's second Pi); the default stays loopback.
  No secret is sent, so the reason for openHAB's loopback-only rule
  ([0013](../../docs/decisions/0013-openhab-requests-only-to-loopback-http.md)) does not apply. Plain TCP, no
  STARTTLS: the UPS values cross the LAN unencrypted, and can be spoofed by anyone on the path or by a local user
  who binds the port while upsd is down. They are display-only, so this is a documented known limit
  (`docs/areas/ups.md`, `SECURITY.md`), not guarded. This extends the outbound stance of 0013: a new record says so,
  and the statements that the service's only network client is loopback openHAB are updated (*Area documents*).
- N7: Text from upsd (flags, error codes, name) reaches the page only through `textContent`; the card adds no
  endpoint to the dashboard (it reads `ups` from `GET /api/v1/metrics`).
- N8: No new dependency, no subprocess, no privilege: the service unit gets no new directive (it already allows
  `AF_INET`/`AF_INET6`); only its comment on outbound requests is updated.
- N9: Testable without a UPS: every criterion is verified against a fake upsd on a local test listener and
  fixtures; the issue's author tests a build on real hardware (the Product Manager has none).

## Acceptance criteria

- AC1: With `ups.enabled: true` and a fake upsd serving one UPS, `GET /api/v1/metrics/ups` and the `ups` key of
  `GET /api/v1/metrics` return `state: "ok"`, `name`, `checked_at` and every key of N5 from the variables served, by
  the same bytes; the fake upsd is a local test listener reached through `ups.host`/`ups.port`, as a remote one
  would be (S1, S6, N5, N6, N9).
- AC2: Every variable of N5 is optional: a fixture without it, or with a non-finite, non-numeric or empty value,
  lacks just that key; unknown variables are ignored; values are passed through unclamped; escaped quoted values
  decode as in E7; a hex float or exponent is no number; a status word or count breaking E12 drops only
  `status_flags` (S8, E6, E7, E12).
- AC3: With `ups.name` empty the poll sends `LIST UPS` then `LIST VAR <listed name>`; with a name set only
  `LIST VAR <name>`; no UPS gives `NO-UPS`, several give `SEVERAL-UPS`, a listed name that breaks N4 gives
  `INVALID-RESPONSE` and is not sent (S5, E3, N4).
- AC4: Connection refused, a peer that never answers (abandoned at the 5 s bound) and an early close give
  `unreachable`; `ERR <code>` gives `error` with that code or `INVALID-RESPONSE` for a malformed one; a non-NUT
  answer gives `INVALID-RESPONSE`; more than 64 KiB gives `RESPONSE-TOO-LARGE`; in each case no values are kept from
  an earlier poll; after `END LIST VAR` a bad or missing `LOGOUT` reply keeps `ok`. The 5 s bound is a field a
  test shortens (or asserted as a ratio of durations, `docs/UNIT_TESTS.md`); no test waits 5 s (E1, E2, E4, E5, E8,
  N3).
- AC5: Before the first poll `state` is `pending`; with `ups.enabled: false` it is `disabled` and the fake upsd sees
  no connection (S7, E11, N1).
- AC6: A hung fake upsd does not delay the fast or slow tick, and polls never overlap (N2).
- AC7: Failures log as E9: a warning on the first failure and on each change of its text, debug on repeats, one
  info line on recovery, each naming host, port and the error text or code (E9).
- AC8: Defaults and validation of `ups.enabled`, `ups.host`, `ups.port`, `ups.name`, with the texts of E10, also
  while disabled; `::1` and `fd00::10` accepted, `[::1]` and `fe80::1%eth0` rejected (E10, N1).
- AC9: The UPS card is shown exactly while `ups.state` is `ok`, `unreachable` or `error` and its layout preference
  is visible; it is listed in the layout dialog as `ups` after openHAB (S2, S7, E11).
- AC10: The card's status line follows S3 with its label and level for each flag it names; charge and runtime are colored as S4, with no color from
  an absent threshold; an absent displayed value shows `–`; `unreachable` and `error` show the texts of E1/E2 in the
  warning state; all text set through `textContent` (S2–S4, S8, E1, E2, N7).
- AC11: The runtime reads `<s> s` below 60 s, `<m> min` below one hour and `<h> h <m> min` from one hour on,
  minutes rounded down; a fractional runtime is rounded down, a negative one shows `–`; a charge above 100 shows
  its number (S2, E6).
- AC12: The change adds no module to `go.mod`, no subprocess and no directive to `packaging/pimonitor.service`, and
  the UPS client sends no command outside N4 (N4, N8).
- AC13: The documents of *Area documents* that state the service's network access (`docs/ARCHITECTURE.md`,
  `SECURITY.md`, `README.md`, the unit's comment) name the UPS client, its remote hosts and the known limit of N6
  (N6).

## Out of scope

- Alerts and webhooks on UPS values, the UPS in `GET /api/v1/metrics/history` or `history.bin`, and the
  Prometheus export: proposed as follow-up issues once real users report values.
- Authenticated access (`USERNAME`/`PASSWORD`), STARTTLS, instant commands and settings; several UPS at once.
- Automatic detection of a local NUT install (an `auto` mode as for openHAB).
- Displaying the voltages and the nominal power on the card (they are in the API only), the UPS model and serial.

## Open questions

- Q1: UPS name — Answered: (Lead) `ups.name`, empty by default, with discovery through `LIST UPS` when exactly one
  UPS is served (S5, E3); NUT names are chosen by the operator, so a fixed default like `ups` would often be wrong.
- Q2: Opt-in — Answered: (Lead) `ups.enabled: false` by default (N1); a probe of port 3493 on every Pi without NUT
  would only add noise.
- Q3: Remote upsd — Answered: (Lead) allowed when configured (N6); recorded as a decision record in the plan,
  reviewed by Security; the record (0057) states it extends the stance of 0013. Approved by the Product Manager at spec approval.
- Q4: Missing variables, several status flags, watts — Answered: (Lead) N5, E6, S3; `realpower_nominal_watts`.
- Q5: Alerts and history — Answered: (Lead) out of scope (the issue asks for neither).
- Q6: The NUT protocol is an external format and no real sample is in the repository or on the issue (the issue
  shows values, not upsd's answers) — Answered: (Product Manager) build from NUT's protocol document
  (`docs/net-protocol.txt`) and the issue's table; no sample is requested from the issue's author. The residual risk
  (no real upsd answer behind the fixtures) is recorded in the plan's decision record, and the author's test of a
  build is the check on real hardware.

## Area documents

- New `docs/areas/ups.md`: enabling, host/port/name and discovery, states and error codes, the variables and their
  presence rule, limits (5 s, 64 KiB, one connection per poll), logging, remote hosts in plain TCP.
- `docs/areas/configuration.md`: the `ups` block's rows and its validation texts.
- `docs/areas/http-api.md`: `/api/v1/metrics/ups` in the route table; `docs/API.md`: the `ups` object and the
  sub-resource row.
- `docs/areas/metrics.md`: the cadence note that the UPS poll runs outside the ticks, with a link to `ups.md`.
- `docs/areas/dashboard.md`: the UPS card, its visibility, levels and runtime format; the card id `ups` in the layout.
- Outside `docs/areas/`: `docs/ARCHITECTURE.md` (the "one deviation from no network access" paragraph and the
  "only outbound request" sentence), `SECURITY.md` (threat model: the UPS client, plain TCP, the spoofing limit),
  `README.md` (feature list, configuration), `packaging/pimonitor.example.yaml` (the `ups` block) and the hardening
  comment of `packaging/pimonitor.service`.

## Challenge

- M1 (remote host makes documented statements false): accepted. *Area documents* now names `docs/ARCHITECTURE.md`,
  `SECURITY.md`, `README.md`, `packaging/pimonitor.example.yaml` and the unit's comment; N6 states the extension of
  0013's stance, which the plan's record repeats; N8 and AC12 narrowed to "no new directive", AC13 added.
- M2 (unbounded `status_flags`): accepted. E12 bounds each word (1–16 of `A-Z0-9`) and the count (16); a violation
  drops only `status_flags`, since the numeric values are validated on their own and a real UPS keeps its readings;
  covered by AC2.
- Minor 1 (logging vs. 0001): accepted; E9 and AC7 follow 0001 and name the error text.
- Minor 2 (levels of real flag combinations): accepted; S3 states the label rule (`OL`/`OB`/`LB` only) and a level
  for `OL LB`, `FSD`, `RB`, `OVER`, `BYPASS`, `OFF`, `ALARM` and `Unknown`.
- Minor 3 (IPv6 forms): accepted; E10 and AC8 allow bare literals and reject bracketed and zoned forms.
- Minor 4 (`LOGOUT` reply): accepted; N3 and AC4.
- Minor 5 (decimal numbers, odd values on the card): accepted; E6, AC2 and AC11.
- Minor 6 (spoofing): accepted as a documented known limit, not guarded: the values are display-only and no secret
  is sent (N6, AC13).
- Minor 7 (no 5 s wait in tests): accepted; AC4.
