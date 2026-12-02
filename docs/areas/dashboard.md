# Dashboard

## Scope

The web UI served at `/`: how its assets are delivered, which API endpoints it reads and how often, how it handles
a configured API key, failures and hidden tabs, how it renders server data, colors values and shows alerts, and the
per-browser preferences (mode, theme, card layout) it keeps. The user viewing the Pi in a browser relies on it; it is a
client of the [HTTP API](http-api.md) like any third-party integration and has no server-side state of its own.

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
- Each of the four polls has at most one request outstanding: a timer tick that fires while the previous request
  of the same kind is still open is skipped, not queued.
- When the page becomes hidden, all timers stop and no further polls are sent. When it becomes visible
  again, metrics, history, alerts and openHAB are fetched immediately and the timers restart. A load that a hide
  interrupts runs to its end but starts no timer while the page is hidden.

### History in the browser

- The first history request, and every request after a failure, fetches the full window. After that the dashboard
  asks only for newer points with `?since=`, passing back the `t` of the newest point it holds exactly as the
  server sent it (never re-formatted, which would lose sub-millisecond precision).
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
  shows "API key required". The dialog cannot be dismissed with Escape or by clicking outside it and has no close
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

- A failed metrics poll (other than `401`) shows "Connection error" in the header and leaves every card showing its
  last values; the next scheduled poll tries again. A `503` from the API's concurrency limit is handled the same
  way; `Retry-After` is not read.
- A failed metrics poll and a `401` leave the host name and the tab title as they were.
- A failed alerts poll leaves the badges and the banner as they were: a failed request is not taken as "cleared".
- A failed history poll (including a `401`) leaves the charts as they were and makes the next poll fetch the full
  window.

### Rendering

- Text that comes from the server (mountpoints, interface names, package names and versions, Pi-hole versions,
  host name, kernel, distribution, model, openHAB's version and its Thing labels, UIDs and status texts) is inserted only as text nodes; the host name also goes to `document.title`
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
  `n/a` for an absent value. A value of a source the server lists as refused reads `needs api_token` (no token
  configured) or `api_token refused`. The state line reads `Running · <version>`, `Starting (start level N)` while
  the start level is below 100, `Not running` or `Not reachable`; when the server lists the root call as refused
  (a token openHAB rejects makes it refuse the root call too) the hint is appended, for example
  `Not reachable · api_token refused`. The card is in its warning state (warning border, state line colored `warn`)
  when the state is `installed_not_running` or `running_unreachable` or a Thing is listed as not ONLINE. The Things
  the server lists as not ONLINE (at most 10, disabled ones left out) are counted in a toggle,
  `Things offline: <n>`, that is closed by default and holds only their labels (the UID when a Thing has no
  label); no status, status detail or description is shown. The toggle's state is kept per browser and survives
  the card's refreshes. The card's warning state and the toggle's count are immediate and are not changed by the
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
  `/api/v1/config` and the snapshot holds at least one interface; all three must hold.
- The Pi-hole section of the Updates card is shown only when the snapshot reports Pi-hole as installed. A Pi-hole
  update is shown separately from the apt update count, never added to it.
- The Updates card follows `updates.check_status`. While it is `ok`, the card shows the apt update count, `Checked
  <time>`, a stale marker when the server reports the cache as stale, and a button that opens a list of the
  upgradable packages with current and new version, kept up to date while open. While it is `not_checked`, the card
  shows `Not checked yet` and no time, stale marker or button. While it is `failed` (or any other value), it shows
  `Check failed` and, when a check succeeded before, `Last successful check <time>`, without stale marker or
  button. An open package list is closed when the status leaves `ok`; keyboard focus then falls back to the page,
  because the button that opened the list is hidden.
- An empty filesystem list shows "No data".
- The CPU Usage card shows, below the `<n> cores` line and above the sparkline, a list named "CPU usage per core" with
  one meter per value of `cpu.per_core_percent`, in order: the label `C<index>`, the value rounded to a whole number
  with its percent sign, and a bar filled to the value clamped to 0 … 100 %. With fewer than two values the list is
  empty and takes no space, on every poll. The meters are kept between polls and rebuilt only when the count changes. The bars are hidden from assistive technology; label and value are read in every theme.

### Value coloring

- CPU usage, temperature, memory, swap and each filesystem are colored `crit` when the value is greater than or
  equal to the matching `*_crit` threshold from `/api/v1/config`, otherwise `warn` when greater than or equal to the
  `*_warn` threshold, otherwise `ok` — the same comparison the alert engine uses. The levels are the same in every theme; only the color of `ok` differs: green in Clear, `--text` in Console, where color marks only `warn` and `crit` (*Look*, [0043](../decisions/0043-console-colour-only-for-warn-and-crit.md)); Berry is colored as Clear.
- The load-average gauges (1, 5 and 15 min) run from 0 to the CPU core count and are colored against the CPU
  thresholds scaled to the core count (`cores × cpu_warn_percent / 100`, `cores × cpu_crit_percent / 100`).
- Each per-core meter is colored against the CPU thresholds by its unrounded value: the bar `--ok-fill`, `--warn` or
  `--crit`, the value text in the primary color at `ok` and the `*-ink` color otherwise; no alert is affected.
- Coloring follows the raw value of every poll and is independent of alert state: a value can be colored `crit`
  before its alert fires, because alerts are debounced ([Alerts](alerts.md)).

### Alerts

- When `GET /api/v1/alerts` reports alerting as disabled, no badge and no banner is shown.
- Otherwise every state whose level is not `ok` lights a badge with its level on the card it belongs to: `cpu` on
  CPU Usage, `temperature` on Temperature, `memory` and `swap` on Memory & Swap, every `disk` state on Filesystems,
  and `openhab_down`, `openhab_rss_percent` and `openhab_things_offline` on the openHAB card (one badge, the worst of
  the three).
  A card shows the worst level of its states, and the level is also added to the card button's accessible name.
- A banner lists every metric with a non-`ok` state and its worst level, worst first, and takes the color of the
  worst level. With no such metric the banner is hidden. The openHAB metrics appear under their raw names.
- While `openhab_rss_percent` is at `warn` or `crit`, the openHAB card's process-memory value takes that level's color;
  likewise the `Things offline: <n>` toggle for `openhab_things_offline`. At `ok` or without a state neither is
  colored. The card only follows the debounced alert here, never the raw thresholds.
- Badges and banner are recomputed from the latest report on every alerts poll, so a cleared condition disappears
  on the first poll that reports it `ok` or no longer reports it.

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

### Mode

- The page has a light and a dark palette (the two modes). With no stored choice it follows the operating system's
  `prefers-color-scheme` and follows live changes of it.
- The mode button switches to the other palette and stores the choice under `pimonitor-theme` (`light` or `dark`)
  in `localStorage`; from then on the stored choice wins over the operating system setting. The page offers no
  control to return to following the operating system.
- A stored choice is applied before the first paint, so the page never flashes the other palette. Charts and gauges
  are redrawn in the new palette immediately on a switch.
- The button's accessible name is "Switch to dark mode" in light mode and "Switch to light mode" in dark mode; the
  word "theme" names the choice of [Theme](#theme), never the mode.

### Theme

- A theme is a named set of palette tokens, chosen independently of the mode. The registered themes are listed once,
  in `PIMONITOR_THEMES` of `theme-init.js`: Clear, the default (the first entry), Console (`console`), second, and Berry (`berry`), third.
- The default is the absence of the `data-style` attribute on `<html>`; any other theme sets `data-style` to its id.
- The choice is stored in `localStorage` under `pimonitor-style` (the theme's id). A stored value that is no
  registered id (unknown, differently cased, unreadable) means Clear; it is kept in storage unchanged, never
  rewritten or removed.
- A stored theme is applied before the first paint by the synchronous `theme-init.js`, together with the mode, and
  is independent of it: switching the mode keeps the theme and choosing a theme keeps the mode.
- The Customize dialog starts with a Theme group of radio buttons, one per registered theme in registry order, the
  active one checked. Choosing one applies and stores it at once, redraws charts and gauges and leaves the dialog
  open. With fewer than two registered themes the group is hidden. "Reset to default" does not touch the theme.
- All themes are in the one `style.css`, one DOM. A theme other than Clear has three palette blocks
  (`:root[data-style="<id>"]`, with `[data-theme="dark"]`, and inside `prefers-color-scheme: dark` with
  `:not([data-theme])`), each with the same token set as Clear's.
- Console follows the Clear blocks with its own palette (monospace look, outlined buttons, no shadows). Its
  `--accent` and every `--accent-<card>` are the mode's `--text` hex, `--on-accent` the `--card-bg` hex, and
  `--shadow` and `--dialog-shadow` are `0 0 0 transparent` instead of `none`, which would make the
  `box-shadow` list of `.theme-toggle:hover` invalid. Its look beyond tokens is rules in `style.css` whose every
  selector starts with `:root[data-style="console"]`; only the unit gap `.metric-unit::before` is an unscoped rule.
- Berry (soft, rounded, one accent) has the same three blocks, with a raspberry `--accent` and every `--accent-<card>`
  equal to it, and its look beyond tokens is rules whose every selector starts with `:root[data-style="berry"]`,
  without `!important`. Its light `--ok-ink` is `#166534`, darker than Clear's, so the Pi-hole pill reaches 4.5:1
  ([0045](../decisions/0045-berry-light-ok-ink-darker-for-pill-contrast.md)); its dark `--shadow` is
  `0 0 0 transparent`, like Console's.
- Every palette block of every theme also declares `--card-border` (Clear's and Console's equal their `--border`;
  Berry's is transparent in light and `#2c2832` in dark), `--pill-tint` (20 % in Clear and Console), `--gauge-shape`
  (`half`) and `--spark-dot-size` (8); the unscoped card, header-button and dialog borders and the badge tints read
  them, so Clear and Console look as before.
- Reasons: [0038](../decisions/0038-dashboard-mode-and-theme-as-token-overrides.md),
  [0041](../decisions/0041-theme-choice-per-browser-as-pimonitor-style.md),
  [0042](../decisions/0042-theme-registry-in-theme-init-js.md),
  [0044](../decisions/0044-berry-one-accent-status-colours-for-values.md).

### Look

- The canvas renderers read exactly these custom properties through `themeColor`, `themeNumber` and `themeKeyword`
  of `theme-init.js`: the colors `--accent`, `--muted`, `--card-bg`, `--track`, `--border`, `--ok-fill`, `--warn` and
  `--crit`; the numbers `--spark-fill-alpha` (0 to 1), `--spark-line-width` (0.5 to 6), `--gauge-width` (1 to
  12) and `--spark-dot-size` (2 to 16); the keywords `--spark-shape` (`line`, `step`), `--spark-fill` (`fade`, `flat`), `--spark-dot` (`ring`,
  `none`), `--spark-grid` (`none`, `lines`), `--gauge-cap` (`round`, `butt`) and `--gauge-shape` (`half`, `ring`). An empty or unparseable value, a
  number outside its range or a word outside its list is replaced by Clear's light value; any valid value, `0`
  included, is used as is.
- Every color comes from a token of the palette blocks of `style.css` (light, explicit dark and OS dark, the two
  dark blocks identical); every palette block of every theme, Clear's three included, declares the same token keys,
  and no rule outside them holds a color literal. Both the text and the fills of the page use
  these tokens, so a mode switch changes tokens only.
- Status text (values, percentages, badges, the alert banner, the API-key error) uses the `*-ink` variant of
  `ok`/`warn`/`crit`; bar fills and the card border of an alerting card use the base color (for `ok`: `--ok` on Clear's bars, `--ok-fill` on the gauge arc and on Console's bars). Text on an accent fill
  uses `--on-accent`.
- Berry colors status as Clear does (`ok` green, `warn` amber, `crit` red) and only the accent is one color: its
  `--ok-fill` equals `--ok`, and no status value, bar or percentage takes `--accent`
  ([0044](../decisions/0044-berry-one-accent-status-colours-for-values.md)).
- Console colors `ok` text with `--text` (`.metric-ok` and the new-version column of the update list); color
  appears only for `warn` and `crit`, plus the Pi-hole status dot (green when up to date, amber with an update).
  The ok fill of the gauge arc and of Console's bars is `--ok-fill`: Clear's green (equal to its `--ok`, which Clear's bars use), Console's `--text`
  ([0043](../decisions/0043-console-colour-only-for-warn-and-crit.md)).
- A bar label shows the percentage emphasised, colored only at `warn` and `crit`, and the byte sizes muted beside it.
- The load gauge draws an arc of `--gauge-width` (Clear 9 px with round caps, Console 5 px with butt caps) on the
  `--track` color and shows its value inside the arc; the value's font size scales with the gauge width in Clear
  and Console.
  Berry draws the load gauge as a ring (`--gauge-shape: ring`, read at every draw): a full-circle track of the
  smaller canvas side with the same 9 px width and round caps, a value arc clockwise from 12 o'clock over the same
  0 to core-count scale and the same thresholds, nothing drawn at 0 and a closed ring at the maximum; its canvas is
  88 px high, the value is centred in it, and its font (12 to 18 px) shrinks with the gauge so it fits the ring down to
  the narrowest gauge.
- A sparkline (and the detail chart) is a line of `--spark-line-width` with a fill and, as the theme says, a dot
  with a ring at the newest point, inset so the dot is never clipped. Clear: a 2 px line, a fill fading towards the
  bottom and the dot. Console: a 1.5 px stepped line (each point held to the next x), a flat low-opacity fill, a
  solid baseline with two dashed lines at 25 % and 62.5 % of the height, and no dot. Berry: a 2.5 px line, a fade fill
  and a 10 px dot (`--spark-dot-size`; 8 px in Clear and Console). The plot is inset by the dot's radius plus its 3 px
  ring: 7 px in Clear and Console, 8 px in Berry.
- A metric value of CPU usage and temperature is a number element (`.metric-number`) and, when there is a unit, a
  unit element (`.metric-unit`), built by `createElement` and `textContent`. Clear separates them by a space
  (`.metric-unit::before`); Console sets the unit 15 px, muted, 4 px apart without the space.
- Berry's cards are 22 px round with no border in light (a soft shadow) and a 1 px border without shadow in dark;
  card headings are sentence case, 15 px; values are 38 px; badges and the Pi-hole status are pills tinted with
  `--pill-tint`, and the alert badge capitalizes its first letter. The Updates card is a wrapping row with the
  button beside the count, and the Pi-hole section and the network rows are inset tiles on `--bg`.
- Console's bars are 12 px high and square, drawn as a repeating gradient of 6 px segments with 2 px gaps on the
  track and on the fill, both from the track's left edge; its card heading is a 44 px strip with a bottom border
  across the card, and in a clickable card the whole strip is the button.
- The per-core meters take their layout from the stylesheet alone, from one fill value (`--meter-fill`,
  [0046](../decisions/0046-meter-fill-as-custom-property.md)). Clear: an auto-fill grid of label/value rows over a
  4 px rounded bar. Console: one row per core (label, segmented bar, value), two columns above eight.
  Berry: vertical bars beside the CPU value (value above, label below, percent sign visually hidden); above four
  cores, or when the card is too narrow, the block moves below the value.
- A card's own color appears only on its icon chip (28 px in Clear; Console draws a 14 px icon in `--muted` without a chip and sets every card color to `--text`) and on the hover/focus highlight of a clickable card; cards
  have no colored top border. Clickable cards end their heading with a chevron.
- Icons are inline SVG drawn in `currentColor`, hidden from assistive technology; the page uses no emoji. The mode
  button shows the moon in light mode and the sun in dark mode, chosen by CSS. The network card names its rates
  Download and Upload for screen readers next to the arrow icons.
- The header buttons, the heading buttons of clickable cards, the updates button and the dialog buttons (close,
  range, move, reset, unlock) are at least 44 px high, and 44 px wide where icon-only. The text and status colors
  reach a contrast of 4.5:1 on their backgrounds in both modes, guarded by a test (`palette_test.go`).

### Card layout

- The cards are System, Updates, Uptime, CPU Usage, Load Average, Temperature, Memory & Swap, Filesystems,
  Network and openHAB, in that default order. The layout dialog lets the user hide, show and move each card one place up or
  down, and reset to the default. Changes take effect immediately; a card that becomes visible has its charts and
  gauges redrawn at their new size at once.
- The layout is stored per browser in `localStorage` under `pimonitor-layout` as a JSON array of
  `{ "id": <card id>, "visible": <bool> }` in display order, with the card ids `system`, `updates`, `uptime`, `cpu`,
  `load`, `temperature`, `memory`, `disks`, `network`, `openhab`. There is no server-side layout.
- A stored layout is reconciled on every load: unknown ids and duplicates are dropped, and a known card missing from
  it is appended, visible. A missing or unreadable value means the default layout.
- Like the Network card, the openHAB card is shown only when its data allows it as well as its layout preference: a
  hidden preference keeps it hidden in every state.
- With `network_enabled` false the Network card's visibility checkbox is disabled and labelled "(disabled on
  server)"; the card can still be moved.
- The dialog's first section is the Theme group of [Theme](#theme); the layout reset leaves it unchanged.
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
- After a server restart or configuration change, values from `/api/v1/config` (interval, thresholds,
  `network_enabled`, window) in an open page stay those of the page load until it is reloaded or a key is accepted.
- A stored API key is readable by anyone with access to the browser profile, and without TLS it travels in clear
  text with every request.

## Related decisions

- [0038](../decisions/0038-dashboard-mode-and-theme-as-token-overrides.md): mode and theme as token overrides
- [0039](../decisions/0039-card-colour-only-on-icon-chip.md): card colour only on the icon chip
- [0040](../decisions/0040-dashboard-icons-inline-svg.md): inline SVG icons
- [0041](../decisions/0041-theme-choice-per-browser-as-pimonitor-style.md): theme choice per browser
- [0042](../decisions/0042-theme-registry-in-theme-init-js.md): theme registry in `theme-init.js`
- [0043](../decisions/0043-console-colour-only-for-warn-and-crit.md): in Console, colour only for `warn` and `crit`
- [0044](../decisions/0044-berry-one-accent-status-colours-for-values.md): Berry has one accent, status colours stay for values
- [0045](../decisions/0045-berry-light-ok-ink-darker-for-pill-contrast.md): Berry's light `--ok-ink` is darker for pill contrast
- [0046](../decisions/0046-meter-fill-as-custom-property.md): a per-core meter's fill is one custom property
- [0047](../decisions/0047-per-core-list-keeps-explicit-list-role.md): the per-core list keeps its explicit list role

## Not here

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
