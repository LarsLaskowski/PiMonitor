# 0058: The NUT client is built from NUT's protocol document, without a real upsd sample

- **Status:** Proposed
- **Date:** 2026-12-15
- **Area:** UPS
- **Source:** Issue #306
- **Supersedes:** —

## Context

The NUT network protocol is an external format. The issue shows the values of a CyberPower CP1000PFCLCDa
(driver `usbhid-ups`) as a table, not `upsd`'s answers, and neither the Product Manager nor the session has a UPS.
NUT documents the protocol in `docs/net-protocol.txt` of its repository: line-oriented ASCII ending in `\n`,
`BEGIN LIST …`/`END LIST …` framing, `VAR <ups> <var> "<value>"` lines, `ERR <code>` answers, quoted elements with
backslash escapes. NUT's Device Dump Library holds a real `upsc` dump of the issue's model family,
`Cyber_Power_Systems/Cyber_Power_Systems__CP1000PFCLCD__usbhid-ups__2.6.3__01.dev` in `networkupstools/nut-ddl`: it
shows the variables' values (integers, voltages with one decimal, `ups.status: OL`), not the wire framing. The issue's
author offered to test a build.

## Options considered

1. **Ask the issue's author for `upsc` output and a raw session first** — delays the work on an outside reply.
2. **Build from the protocol document and the issue's table, record the residual risk** — chosen by the Product
   Manager.

## Decision

The parser and the framing of the fixtures follow `docs/net-protocol.txt`; the variables and value formats of the
full fixture come from the nut-ddl dump named above; no sample is requested from the issue's author. The issue's author's test of a build is the check on real hardware. The format rules are in
[UPS](../areas/ups.md).

## Consequences

- Residual risk: a real `upsd`'s framing may differ from the document in details no fixture shows (spacing, the
  order of lines); the value formats are taken from a real dump. The parser fails closed: anything off the documented framing is
  `INVALID-RESPONSE`, a value that is no plain decimal number is absent, never guessed.
- A report from real hardware that shows a difference reopens this record and becomes a fixture, anonymized
  (serial numbers replaced).
