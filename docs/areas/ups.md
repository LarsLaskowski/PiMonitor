# UPS

## Scope

The read-only status of a UPS from a NUT `upsd`: enabling, host, port and name, discovery, states and error codes,
the variables and their presence, limits, logging, remote hosts and the UPS card. It is for operators who run NUT and
for clients that read the `ups` object. Option rows and validation texts are in [Configuration](configuration.md#ups),
the JSON shape in [`API.md`](../API.md#get-apiv1metrics).

## Behavior

### Enabling and cadence

- The read is opt-in: `ups.enabled` is `false` by default. While it is `false` no connection is ever opened and `ups`
  is `{"state": "disabled"}` in both `GET /api/v1/metrics` and `GET /api/v1/metrics/ups`.
- With `ups.enabled: true` the service polls at once and then every `poll_interval_seconds`; the option has no
  interval of its own. The poll runs on a loop of its own, one poll at a time, so a slow or hung `upsd` never delays
  the fast or slow tick or `/healthz` ([Metrics](metrics.md)). Before the first poll has finished `state` is `pending`
  and carries no values.
- The latest finished poll is served; a request never triggers a poll. The values are not kept in history and no
  alert, webhook or Prometheus family uses them.

### The conversation with `upsd`

- One TCP connection per poll, closed after it, to `ups.host:ups.port` (default `localhost:3493`), in plain text,
  anonymous and read-only. The only commands sent are `LIST UPS` (only while `ups.name` is empty), `LIST VAR <name>`
  and `LOGOUT`; no `USERNAME`, `PASSWORD`, `SET` or `INSTCMD` is ever sent and no credential is configurable.
- The UPS name sent is `ups.name`, or, when that is empty, the only UPS in the `LIST UPS` answer. A name must be 1 to
  64 characters from `A-Z`, `a-z`, `0-9`, `.`, `_` and `-`; a listed name that breaks this is
  `INVALID-RESPONSE` and is not sent.
- Answers follow NUT's `net-protocol.txt`: lines ending in `\n`, `BEGIN LIST …` / `END LIST …` framing, `UPS <name>
  "<description>"` and `VAR <name> <variable> "<value>"` items, `ERR <code>` for errors. Quoted elements decode their
  backslash escapes; a `#` outside quotes starts a comment, inside quotes it is part of the value. The framing is
  taken from the protocol document, not from a sample of a real `upsd`
  ([0058](../decisions/0058-nut-client-built-from-protocol-document.md)): anything off it is `INVALID-RESPONSE`.
- A poll is abandoned after 5 s and reads at most 64 KiB; more is `RESPONSE-TOO-LARGE`. Once `END LIST VAR` has been
  read the result is final: the reply to `LOGOUT`, a bad one or none, changes nothing.

### States and error codes

- `state` is `disabled`, `pending`, `ok`, `unreachable` or `error`.
- `unreachable`: the connection was refused or failed, nothing answered within 5 s, or the connection closed before
  the answer ended. It carries no `error`.
- `error` with `error` set to one of: `ERR` code of `upsd` (1 to 32 characters from `A-Z`, `0-9` and `-`, for example
  `ACCESS-DENIED`, `UNKNOWN-UPS`, `DATA-STALE`, `DRIVER-NOT-CONNECTED`), `NO-UPS` (empty name and no UPS listed),
  `SEVERAL-UPS` (empty name and several listed: set `ups.name`), `INVALID-RESPONSE` (not NUT, a malformed line, a
  malformed `ERR`, a `VAR` of another UPS, an invalid listed name) or `RESPONSE-TOO-LARGE`.
- A failed poll drops every value of the earlier ones: only `state`, `error`, `name` (the configured one, or the
  discovered one) and `checked_at` remain.

### Variables and their presence

- With `ok`, the `ups` object carries `status_flags` (the words of `ups.status` in upsd's order) and the numbers of
  `battery.charge`, `battery.charge.low`, `battery.charge.warning`, `battery.runtime`, `battery.runtime.low`,
  `ups.load`, `input.voltage`, `output.voltage`, `battery.voltage` and `ups.realpower.nominal` (watts), each under the
  key named in [`API.md`](../API.md#get-apiv1metrics), and only when `upsd` reported it validly.
- A number is a plain decimal (`-?digits[.digits]`); `n/a`, `NaN`, `Inf`, an empty value, a hex float or an exponent
  is no number and leaves just that key out. Values are passed through unclamped. Other variables are ignored.
- `status_flags` is absent when `ups.status` is empty, holds more than 16 words or a word that is not 1 to 16
  characters of `A-Z` and `0-9`; the numeric keys stay.

### Remote hosts

- `ups.host` may be any host name or IP address, not only loopback, so a second Pi can show the UPS that a first one
  serves ([0057](../decisions/0057-ups-client-may-reach-a-configured-lan-host.md)). The default stays `localhost`.
- The conversation is not encrypted and not authenticated: the values can be read and spoofed by anyone on the path,
  or by a local user who binds the port while `upsd` is down. They are display-only, so this is a known limit and is
  not guarded; nothing secret is sent. Adding alerts, actions or a NUT login would reopen it
  ([`SECURITY.md`](../../SECURITY.md)).

### Logging

- Failures are logged as [0001](../decisions/0001-optional-sources-log-failures-once.md) says: a warning on the first
  failure and on each change of its text, debug while the same failure repeats, one info line on recovery. Each text
  starts with `upsd <host>:<port>: ` (an IPv6 host in brackets, such as `upsd [fd00::10]:3493: `) and gives the cause
  or the error code, never bytes `upsd` sent beyond a validated code.

### The UPS card

- The card "UPS" is shown exactly while `ups.state` of the latest metrics is `ok`, `unreachable` or `error` and its
  layout preference is visible; it is hidden for `disabled` and `pending`. It is listed as `ups`, last, in the layout
  dialog and reads `ups` from `GET /api/v1/metrics`; it needs no endpoint and has no alert badge.
- The status line reads `<label> (<flags>)`, the flags as received joined by a space, or only the label without flags.
  The label is `Low Battery` with `LB` and without `OL`, else `On Battery` with `OB`, else `On Line` with `OL`, else
  `Unknown`. Its level is `crit` with `Low Battery` or `FSD`; otherwise `warn` with `On Battery`, `Unknown` or any of
  `LB`, `RB`, `OVER`, `BYPASS`, `OFF`, `ALARM`; otherwise `ok`.
- Rows follow: Battery (whole-number `%` with a bar), Runtime (the duration format below, no bar) and Load (whole-number `%` with a bar). The charge text and bar are
  `crit` at or below `battery.charge.low`, else `warn` at or below `battery.charge.warning`; the runtime is `crit` at or
  below `battery.runtime.low`; a threshold `upsd` did not report is not applied; the load has no level. An absent
  value reads `–`.
- Runtime reads `<s> s` below 60 s, `<m> min` below an hour and `<h> h <m> min` from an hour on, rounded down; a negative or
  non-finite value reads `–`.
- `unreachable` reads `Not reachable` and `error` reads `Error: <code>`, both at `warn` with no rows. The card shows its
  warning state at a `warn` or `crit` status line. All text from `upsd` is inserted as text nodes only.

## Limits and errors

- Invalid `ups.*` options end startup, also while `ups.enabled` is `false` ([Configuration](configuration.md#ups)).
- Bounds: 5 s per poll, 64 KiB per poll, one connection and one poll at a time, at most 16 status words of 16
  characters.
- A real `upsd` that frames differently from the protocol document shows as `error` with `INVALID-RESPONSE`, never as
  guessed values.

## Related decisions

- [0057](../decisions/0057-ups-client-may-reach-a-configured-lan-host.md) — the client may connect to any host the
  operator configures, anonymously and in plain text.
- [0058](../decisions/0058-nut-client-built-from-protocol-document.md) — the parser follows NUT's protocol document,
  not a sample of a real `upsd`.
- [0001](../decisions/0001-optional-sources-log-failures-once.md) — how failures are logged.

## Not here

- Option rows and validation texts: [Configuration](configuration.md).
- The JSON shape: [`API.md`](../API.md). The card's layout and look: [Dashboard](dashboard.md),
  [Dashboard look](dashboard-look.md).
