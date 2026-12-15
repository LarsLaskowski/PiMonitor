# 0057: The NUT UPS client may connect to any host the operator configures

- **Status:** Proposed
- **Date:** 2026-12-15
- **Area:** UPS
- **Source:** Issue #306
- **Supersedes:** —

## Context

Issue #306 adds a read of a UPS from NUT's `upsd` over its TCP protocol. Its author runs two Pis: one has the UPS on
USB and runs `upsd`, the other reaches that `upsd` over the LAN (NUT's `netclient` setup), and both dashboards
should show the UPS. Until now the service's only network client of its own machine was openHAB, held to loopback by
[0013](0013-openhab-requests-only-to-loopback-http.md) because an API token travels with each request; webhooks
already go to any URL the operator configures. The NUT read is anonymous and read-only: nothing secret is sent, and
the configuration file is written by root. NUT offers STARTTLS and logins, but an anonymous `LIST VAR` needs
neither.

## Options considered

1. **Loopback only, as for openHAB** — the issue's second Pi could not show its UPS; the reason behind 0013 (a
   token that could leak) does not exist here.
2. **Any configured host, plain TCP, anonymous** — chosen.
3. **Any configured host, with STARTTLS and a NUT login** — protects values that are display-only, at the cost of
   certificates and a credential in the configuration; nothing in the issue asks for it.

## Decision

`ups.host` may name any host or IP address; the default is `localhost`. The client sends only fixed read-only
commands with a validated UPS name, over plain TCP and without credentials. This extends the outbound stance of
0013 to a second, secret-free client; 0013 itself stays unchanged for openHAB. The rules are in
[UPS](../areas/ups.md).

## Consequences

- The UPS values cross the LAN unencrypted and can be spoofed by anyone on the path, or by a local user who binds
  the port while `upsd` is down. They are display-only (no alert, no action), so this is a documented limit, not
  guarded ([`SECURITY.md`](../../SECURITY.md)).
- The service now opens TCP connections to an operator-chosen host every poll interval; the systemd unit already
  allows `AF_INET`/`AF_INET6` and needs no new directive.
- Adding alerts or actions on UPS values, or a NUT login, reopens this record: spoofed values would then matter.
