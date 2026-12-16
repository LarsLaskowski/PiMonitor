# Dashboard

## Scope

The web UI served at `/`: how its assets are delivered, which API endpoints it reads and how often, how it handles
a configured API key, failures and hidden tabs, how it renders server data, colors values and shows alerts, and the
card layout it keeps per browser; mode, theme and look are [Dashboard look](dashboard-look.md). The user viewing
the Pi in a browser relies on it; it is a client of the [HTTP API](http-api.md) like any third-party integration and
has no server-side state of its own.

## Behavior

### Asset serving

- The dashboard is a fixed set of static files (one HTML page, its scripts and one stylesheet) embedded in the
  binary; it changes only with the binary. There is no build step and no file is fetched from another origin.
- `GET /` serves the page; every asset is served at `/<file name>`. `/index.html` redirects to `./`, and a trailing
  slash after a file name redirects to the file. Any other path answers `404`.
- Every asset response carries `Cache-Control: no-cache`, so the browser revalidates on every load.
- An asset served with `200`, `206` or `304` carries a strong `ETag`: the first 16 bytes of the SHA-256 of that
  file's contents, hex-encoded, in double quotes. Each file has its own value, it changes exactly when the file's
  bytes change, and a matching `If-None-Match` gets `304`. Redirects, `404`s and other statuses carry no `ETag`.
- The assets are never API-key gated and never subject to the API's concurrency limit, so the page loads even when
  the API refuses it; the security headers of the [HTTP API](http-api.md#security-headers) apply to them.
  Implemented in `internal/web/embed.go`.

### Data sources and polling

- The dashboard reads five endpoints: `GET /api/v1/config`, `GET /api/v1/metrics`, `GET /api/v1/alerts`,
  `GET /api/v1/metrics/history` and `GET /api/v1/openhab`. It uses no other endpoint, and the browser never contacts
  openHAB itself.
- On page load it reads `/api/v1/config` once, then fetches metrics, history, alerts and openHAB once each in that
  order, and then starts the timers. This initial load runs only while the page is visible: a page loaded hidden
  sends no request until it is first shown, and then runs the initial load instead of the refresh described below
  ([decision 0031](../decisions/0031-dashboard-loaded-hidden-defers-initial-load.md)). `/api/v1/config` is read again only after an API key has been accepted; a
  server-side configuration change reaches an open page on the next reload.
- Metrics and alerts are polled every `poll_interval_seconds` (as reported by `/api/v1/config`), but never more
  often than once per second. History is polled every `poll_interval_seconds` or every 60 s, whichever is longer.
- Until `/api/v1/config` has answered, and whenever it fails, the dashboard uses built-in fallback values for every
  field of that response. The fallback holds the same threshold keys the server serves; a test keeps the two key
  sets identical, and another keeps the values (every threshold, `poll_interval_seconds`, `history_window_minutes`
  and `network_enabled`) equal to the server defaults.
- The openHAB poll is its own timer: it runs every `poll_interval_seconds` of the `/api/v1/openhab` response (at
  least 60 s), and at the metrics interval while the response's state is `pending`, so the card appears within
  seconds of the server's first finished poll. After an answer of `404` (`openhab.enabled: false`) it stops until the
  page is reloaded. An answer of `401` shows the "API key required" dialog; any other failure leaves the card as it
  was.
- A page loaded hidden sends no request until first shown and stays in the `loading` state of the header status dot; a
  page hidden later keeps its last state until the immediate poll on return.
- Each of the four polls has at most one request outstanding: a timer tick that fires while the previous request
  of the same kind is still open is skipped, not queued.
- When the page becomes hidden, all timers stop and no further polls are sent. When it becomes visible
  again, metrics, history, alerts and openHAB are fetched immediately and the timers restart. A load that a hide
  interrupts runs to its end but starts no timer while the page is hidden.

### History in the browser

- The first history request, and every request after a failure, fetches the full window. After that the dashboard
  asks only for newer points with `?since=`, passing back the `t` of the newest point it holds exactly as the
  server sent it (never re-formatted, which would lose sub-millisecond precision). A delta is merged per device
  (filesystem or network interface) whatever the device's name, `toString` and `__proto__` included.
- A delta is appended only when every one of its points is strictly newer than the newest point held and its
  oldest point follows that newest point by no more than three poll intervals or 15 s, whichever is longer. A delta
  that fails either check, a timestamp that does not parse, or an empty local window makes the dashboard discard
  its window and fetch the full one instead.
- After 10 consecutive incremental history polls the next poll fetches the full window regardless, so a history
  that the server replaced rather than extended (a restart restoring a persisted window, a clock step) is picked up
  within eleven history polls.
- The local window is trimmed to `history_window_minutes`, measured back from the newest point held (the Pi's
  clock); a device left with no points is dropped. The three openHAB series (`openhab_rss_bytes`,
  `openhab_heap_used_bytes`, `openhab_restarts`) are merged, re-synced and counted for the newest point like the
  scalar ones, but trimmed to `history_window_hours` of the latest `GET /api/v1/openhab` answer instead, and not at
  all while that is unknown.

### API key

- When a metrics, alerts or openHAB poll answers `401`, the dashboard shows the "API key required" dialog and the header
  shows "API key required" with the status dot in the `auth` state. The dialog cannot be dismissed with Escape or by clicking outside it and has no close
  button.
- The entered key is trimmed of surrounding whitespace; an empty entry does nothing. The key is verified with
  `GET /api/v1/config` before it is kept: a `401` shows "Invalid API key", any other failure shows "Could not verify
  the key: connection error", and in both cases nothing is stored.
- An accepted key is stored in clear text in the browser's `localStorage` under `pimonitor-api-key` and also kept in
  memory, so it works for the current page even when storage is unavailable. The dashboard then reloads
  `/api/v1/config`, fetches all data again and restarts the timers with the reported interval, the latter only while the page is visible.
- Every API request carries the key as `X-Api-Key` when one is known; the stored key takes precedence over the
  in-memory one. The dashboard never sends the key in another header or in a URL.
- The dashboard has no control to remove a stored key. A key that stops working (rotated on the server) leads to a
  `401` and the dialog, and the newly accepted key replaces it. Why clear-text browser storage is accepted is in
  [`SECURITY.md`](../../SECURITY.md#threat-model--design-notes).

### Failures

- A failed metrics poll (other than `401`) shows "Connection error" in the header, with the status dot in the `error`
  state, and leaves every card showing its last values; the next scheduled poll tries again. A theme, mode or OS
  colour-scheme change repaints the cards but leaves "Connection error" and "API key required" and the dot as they
  were: only the outcome of a metrics poll (or a `401`) sets them. A `503` from the API's concurrency limit is handled the same
  way; `Retry-After` is not read.
- A failed metrics poll and a `401` leave the host name and the tab title as they were.
- A failed alerts poll leaves the badges and the banner as they were: a failed request is not taken as "cleared".
- A failed history poll (including a `401`) leaves the charts as they were and makes the next poll fetch the full
  window.

### Rendering

- The header status dot has four states, `loading` (page load until the first metrics poll answers), `ok` (the
  subtitle reads "Last updated" and the time), `error` and `auth`; one function sets the subtitle text, the dot and
  a visually hidden `role="status"` region together. The region receives the new subtitle text only when the state
  changes into `error` or `auth`, or from one of them back to `ok`: not at the first `loading` to `ok`, not for a
  new time and not for a repeated state, so a screen reader hears a change once
  ([0055](../decisions/0055-header-polling-state-announced-on-change-only.md)).
- Text that comes from the server (mountpoints, interface names, package names and versions, Pi-hole versions,
  host name, kernel, distribution, model, openHAB's version and its Thing labels, UIDs and status texts, the UPS status flags and error code) is inserted only as text nodes; the host name also goes to `document.title`
  and the `title` property of its header element. The page script never assigns non-empty content to `innerHTML`;
  clearing a container with an empty string is the only allowed use. `internal/web/xss_test.go` fails the build
  otherwise.
- The host name, when the snapshot carries `system.hostname`, is shown in parentheses after the brand in the header,
  muted and in normal weight, in its original case; a long name is cut with an ellipsis and the full name is its
  tooltip, while the closing parenthesis stays visible.
- The tab title is `<host name> – PiMonitor`, or `PiMonitor` without a host name.
- `Hostname` is the first row of the System card and is hidden without a host name. Header, title and row are
  evaluated on every snapshot.
- The page uses no inline script or style, so it runs under the strict Content-Security-Policy of the
  [HTTP API](http-api.md#security-headers).
- Times shown on the page ("Last updated", "Raspberry Pi time", "Checked …") are instants taken from the Pi
  (snapshot and check timestamps), displayed in the browser's locale and time zone; ages and history ranges are
  computed between Pi timestamps, so a skewed browser clock does not change them.
- The footer shows the version string from `/api/v1/config`; a leading `v` directly followed by a digit is dropped,
  any other value (such as `dev`) is shown as-is. The footer also links to `/api/v1/metrics`.
- The temperature card shows `n/a` when the snapshot names no thermal zone, instead of a `0` reading. GPU and PMIC
  temperatures are shown only when the snapshot carries them.
- The openHAB card is shown exactly while the latest `GET /api/v1/openhab` answered `200` with a state other than
  `not_installed` or `pending` and its layout preference is visible; it is hidden after a `404`. It shows the
  process memory (absolute and as a percentage of RAM), the JVM heap used and total with a bar, the uptime, the
  number of Items and of add-ons, the Things by status (ONLINE first, the others by name) and the version, with
  `n/a` for an absent value. A present value that is not a finite number (`null`, a string, even a numeric one) shows `–` in place of its number: the percentage of RAM (`(– % of RAM)`), the uptime, the Item and add-on counts, the heap used and a numeric-string heap total, whose bar is then empty; a heap total of `null` or a non-numeric string reads `n/a` like an absent one, a start level that is not a finite number counts as absent, and a Thing count that is not a finite number is left out like a zero count. A value of a source the server lists as refused reads `needs api_token` (no token
  configured) or `api_token refused`. The state line reads `Running · <version>`, `Starting (start level N)` while
  the start level is below 100, `Not running` or `Not reachable`; when the server lists the root call as refused
  (a token openHAB rejects makes it refuse the root call too) the hint is appended, for example
  `Not reachable · api_token refused`. The card is in its warning state (warning border, state line colored `warn`)
  when the state is `installed_not_running` or `running_unreachable` or a Thing is listed as not ONLINE. The Things
  the server lists as not ONLINE (at most 10, disabled ones left out) are counted in a toggle,
  `Things offline: <n>`, that is closed by default and holds only their labels (the UID when a Thing has no
  label); no status, status detail or description is shown. The toggle's state is kept per browser and survives
  the card's refreshes. Only the elements of `not_online` that are objects are counted and listed, and a
  `not_online` that is not an array counts as empty; the warning state follows that count. The card's warning state and the toggle's count are immediate and are not changed by the
  alerts, which are debounced and add a badge and the colors described under *Alerts*. Values of [openHAB](openhab.md).
- While the RSS or the heap series of the history holds at least two points, the openHAB card also shows a
  `Memory history` row, labelled with the largest value shown in the card's byte format (`812 MB`, `1.2 GB`), and a
  64 px chart: RSS as the primary line (accent color) and heap used as a second line (muted color), placed by time from
  the oldest to the newest point, with a y scale from 0 to the largest value. The line is broken where two
  neighboring points are more than 1.5 × `poll_interval_seconds` of the openHAB answer apart (so a skipped poll breaks
  it and a poll that only ran a few seconds late does not), and a dashed vertical marker in the warning color stands at
  each restart point in range. A legend names only the lines drawn (`RSS`, `Heap used`): without an `api_token` openHAB
  refuses systeminfo, so only RSS is drawn. With fewer than two points in both series no chart is drawn. The history
  poll redraws the chart, and rebuilds the card when the chart appears or disappears.
- The network card is shown only when its layout preference is visible, `network_enabled` is true in
  `/api/v1/config` and the snapshot holds at least one interface; all three must hold. Only the elements of the interface list that are
  objects count and are listed.
- The Pi-hole section of the Updates card is shown only when the snapshot reports Pi-hole as installed. A Pi-hole
  update is shown separately from the apt update count, never added to it. The versions line lists only the
  elements of `components` that are objects; when `components` is not an array the line is empty and the rest of
  the poll renders. A component without a label of its own is listed under its raw name, whatever that name is.
- The Updates card follows `updates.check_status`. While it is `ok`, the card shows the apt update count (`–` when the count
  is not a finite number: `null`, a string, even a numeric one, or an absent key), `Checked
  <time>`, a stale marker when the server reports the cache as stale, and a button that opens a list of the
  upgradable packages with current and new version, kept up to date while open (no button when `packages` is not an
  array; an open list then shows no rows; an element of `packages` that is not an object — `null`, a string, a number,
  a boolean, an array — is neither counted nor listed). While it is `not_checked`, the card
  shows `Not checked yet` and no time, stale marker or button. While it is `failed` (or any other value), it shows
  `Check failed` and, when a check succeeded before, `Last successful check <time>`, without stale marker or
  button. An open package list is closed when the status leaves `ok`; keyboard focus then falls back to the page,
  because the button that opened the list is hidden.
- An empty filesystem list shows "No data". Only the elements of the filesystem list that are objects are listed,
  and a list that is not an array shows "No data".
- The CPU Usage card shows, below the `<n> cores` line and above the sparkline, a list named "CPU usage per core" with
  one meter per value of `cpu.per_core_percent`, in order: the label `C<index>`, the value rounded to a whole number
  with its percent sign, and a bar filled to the value clamped to 0 … 100 %. With fewer than two values the list is
  empty and takes no space, on every poll. The meters are kept between polls and rebuilt only when the count changes. The bars are hidden from assistive technology; label and value are read in every theme.

### Value coloring

- CPU usage, temperature, memory, swap and each filesystem are colored `crit` when the value is greater than or
  equal to the matching `*_crit` threshold from `/api/v1/config`, otherwise `warn` when greater than or equal to the
  `*_warn` threshold, otherwise `ok` — the same comparison the alert engine uses. The levels are the same in every theme; only the color of `ok` differs: green in Clear, `--text` in Console, where color marks only `warn` and `crit` ([Look](dashboard-look.md#look), [0043](../decisions/0043-console-colour-only-for-warn-and-crit.md)); Console Color draws `ok` text in `--text` and `ok` fills in the card's accent, and its sparklines take the card accent ([0048](../decisions/0048-console-color-ok-in-per-card-accent.md)); Berry is colored as Clear.
- A line below the load-average gauges (`#load-scale`) reads `Scale 0 – <n> · <n> cores` (`1 core` for one) with the
  core count the gauges use as their maximum; it is set with each snapshot and empty before the first one. CSS
  displays it in Console and Console Color only.
- The load-average gauges (1, 5 and 15 min) run from 0 to the CPU core count and are colored against the CPU
  thresholds scaled to the core count (`cores × cpu_warn_percent / 100`, `cores × cpu_crit_percent / 100`).
- Each per-core meter is colored against the CPU thresholds by its unrounded value: the bar `--ok-fill`, `--warn` or
  `--crit`, the value text in the primary color at `ok` and the `*-ink` color otherwise; no alert is affected. A value that is not a finite number (`null`, a string, even a numeric one, an absent key) in the overall CPU percentage, a load average, a temperature (main, GPU, PMIC), the memory, swap or disk percentage, or a per-core value shows `–` in place of its number (the unit stays) at level `ok` with an empty bar or gauge, and the rest of the poll still renders. A byte size that is not a finite number shows `–` in place of the size, and a negative percentage keeps its number and draws an empty bar. The Uptime card shows `–` when `uptime_seconds` is not a finite number.
- The CPU Usage and Temperature cards show a caption (`.spark-caption`) directly below their sparkline: a span part at the left end and a range part at the right end. The span is the latest minus the earliest timestamp among the plotted points (the Pi's timestamps, in any order, never the browser's clock or `history_window_minutes`), rounded to whole seconds: below 60 s `Last <s> s`, otherwise `Last <n> min` with n the seconds divided by 60 rounded half up, with no hour unit (`Last 90 min`); a plotted timestamp that does not parse leaves the span part empty ([0052](../decisions/0052-sparkline-caption-span-between-earliest-and-latest-pi-time.md)). The range part is `min <a> · max <b> <unit>` over exactly the plotted points, the unit once at the end: temperature with one decimal and `°C`, CPU in whole percent (the detail view keeps one decimal, [0053](../decisions/0053-cpu-sparkline-caption-in-whole-percent.md)); the temperature number is the one the detail view's statistics line uses. With fewer than two points (also the Temperature card without a thermal zone) the caption is empty and collapses. Every redraw of a sparkline rewrites its caption from the same points, with no extra request. The canvas is an image named `CPU usage history` or `Temperature history`, described by its caption. Text only through `textContent`.
- Coloring follows the raw value of every poll and is independent of alert state: a value can be colored `crit`
  before its alert fires, because alerts are debounced ([Alerts](alerts.md)).

### Alerts

- When `GET /api/v1/alerts` reports alerting as disabled, no badge and no banner is shown.
- Otherwise every state whose level is not `ok` lights a badge with its level on the card it belongs to: `cpu` on
  CPU Usage, `temperature` on Temperature, `memory` and `swap` on Memory & Swap, every `disk` state on Filesystems,
  and `openhab_down`, `openhab_rss_percent` and `openhab_things_offline` on the openHAB card (one badge, the worst of
  the three).
  A card shows the worst level of its states, and a `warn` or `crit` level is also added to the card button's accessible name.
- A state at `ok` gives its card the same badge at level `ok`, rendered as the text `OK` (class `metric-ok`) and
  hidden from assistive technology (`aria-hidden`), so no heading's accessible name carries `ok` in any theme. A card
  with at least one `warn` or `crit` state shows that badge instead. CSS shows the `ok` badge in Console and Console
  Color only (see [Look](dashboard-look.md)). A card none of whose metrics is in the report (no `temperature` state
  without a thermal zone, no openHAB states while none is detected) has no badge; Memory & Swap without a `swap` state takes the
  level of the states present. Load Average has no badge. The badge follows the debounced alert state only, never the
  value color. Alerting disabled, no report yet, or a failed poll: no `ok` badge appears or changes.
  ([0056](../decisions/0056-ok-marker-renders-alert-badge-level-ok.md))
- A banner lists every metric with a non-`ok` state and its worst level, worst first, and takes the color of the
  worst level. With no such metric the banner is hidden. The openHAB metrics appear under their raw names, as does
  every metric without a card, whatever its name; such a state lights no badge.
- While `openhab_rss_percent` is at `warn` or `crit`, the openHAB card's process-memory value takes that level's color;
  likewise the `Things offline: <n>` toggle for `openhab_things_offline`. At `ok` or without a state neither is
  colored. The card only follows the debounced alert here, never the raw thresholds.
- Badges and banner are recomputed from the latest report on every alerts poll, so a cleared condition disappears
  on the first poll that reports it `ok` or no longer reports it. An element of `states` that is not an object is
  ignored, and a `states` that is not an array counts as no states.

### Detail view

- Clicking the header of the CPU Usage, Load Average, Temperature or Memory & Swap card opens a larger chart of the
  CPU usage, 1-minute load, temperature or memory-used history.
- The range is 5 min, 15 min or 1 h, 15 min when first opened, measured back from the newest point (the Pi's clock)
  and limited to what the browser holds. Below the chart the current, minimum, average and maximum value and the
  sample count are shown; with fewer than two points no line is drawn and the view says so.
- An open detail view updates with every history poll.
- All dialogs (detail, updates list, layout, API key) are modal; focus moves into the dialog on open and back to the
  element that opened it on close. Except for the API key dialog, Escape, a click outside the dialog or its close
  button closes it.

### Card layout

- The cards are System, Updates, Uptime, CPU Usage, Load Average, Temperature, Memory & Swap, Filesystems,
  Network, openHAB and UPS, in that default order. The layout dialog lets the user hide, show and move each card one place up or
  down, and reset to the default. Changes take effect immediately; a card that becomes visible has its charts and
  gauges redrawn at their new size at once.
- The layout is stored per browser in `localStorage` under `pimonitor-layout` as a JSON array of
  `{ "id": <card id>, "visible": <bool> }` in display order, with the card ids `system`, `updates`, `uptime`, `cpu`,
  `load`, `temperature`, `memory`, `disks`, `network`, `openhab`, `ups`. There is no server-side layout.
- A stored layout is reconciled on every load: unknown ids and duplicates are dropped, and a known card missing from
  it is appended, visible. A missing or unreadable value means the default layout.
- Like the Network card, the openHAB card and the UPS card (rules in [UPS](ups.md#the-ups-card)) are shown only when
  their data allows it as well as their layout preference: a hidden preference keeps them hidden in every state.
- With `network_enabled` false the Network card's visibility checkbox is disabled and labelled "(disabled on
  server)"; the card can still be moved.
- The dialog's first section is the Theme group of [Theme](dashboard-look.md#theme); the layout reset leaves it unchanged.
- Cards flow in three columns, two at a viewport width of 1100 px or less and one at 720 px or less.

### Browser storage

- The dashboard stores exactly five `localStorage` entries: `pimonitor-api-key`, `pimonitor-theme`,
  `pimonitor-style`, `pimonitor-layout` and `pimonitor-openhab-things` (the value `open` while the openHAB card's list of not-online
  Things is expanded; the entry is absent otherwise). When storage is unavailable (private browsing, blocked storage) every feature keeps working
  for the current page with defaults, and nothing is stored.

## Limits and errors

- The dashboard needs JavaScript; without it the page shows only its static placeholders and no data.
- The dashboard shows at most `history_window_minutes` of history and at most 1 h in the detail view; the openHAB
  memory chart shows up to `openhab.history_window_hours`.
- The charts, the sparkline captions and the detail statistics render a series of any length the history holds, up to
  its 1,000,000-point capacity.
- After a server restart or configuration change, values from `/api/v1/config` (interval, thresholds,
  `network_enabled`, window) in an open page stay those of the page load until it is reloaded or a key is accepted.
- A stored API key is readable by anyone with access to the browser profile, and without TLS it travels in clear
  text with every request.

## Related decisions

- [0043](../decisions/0043-console-colour-only-for-warn-and-crit.md): in Console, colour only for `warn` and `crit`
- [0056](../decisions/0056-ok-marker-renders-alert-badge-level-ok.md): the `OK` marker is the `ok` rendering of the alert badge
- [0055](../decisions/0055-header-polling-state-announced-on-change-only.md): the header polling state is announced on change only
- [0047](../decisions/0047-per-core-list-keeps-explicit-list-role.md): the per-core list keeps its explicit list role
- [0054](../decisions/0054-sparkline-canvas-keeps-img-role.md): the sparkline canvases keep their image role

## Not here

- Mode, themes, palette tokens and the look of values, bars, gauges, cards and icons: [Dashboard look](dashboard-look.md).
- The API endpoints, their JSON shapes and the `?since=` rules: [`API.md`](../API.md) and
  [HTTP API](http-api.md).
- Authentication, security headers and CSP on the server side: [HTTP API](http-api.md).
- Defaults and valid ranges of `poll_interval_seconds`, `history_window_minutes`, `network_enabled`, `api_key`,
  the thresholds and the `openhab` options: [Configuration](configuration.md).
- When an alert fires or clears: [Alerts](alerts.md).
- What each metric means and when it is empty: [Metrics](metrics.md).
- What the server's history window holds: [History](history.md).
- Why the API key may be kept in browser storage: [`SECURITY.md`](../../SECURITY.md).

## Open questions

None.
