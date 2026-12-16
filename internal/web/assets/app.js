(function () {
  let config = {
    version: 'dev',
    poll_interval_seconds: 5,
    history_window_minutes: 60,
    network_enabled: true,
    thresholds: {
      temperature_warn_c: 60,
      temperature_crit_c: 75,
      cpu_warn_percent: 80,
      cpu_crit_percent: 95,
      disk_warn_percent: 80,
      disk_crit_percent: 95,
      swap_warn_percent: 50,
      swap_crit_percent: 90,
      memory_warn_percent: 80,
      memory_crit_percent: 95,
      openhab_rss_warn_percent: 50,
      openhab_rss_crit_percent: 75,
      openhab_things_offline_warn: 1,
      openhab_things_offline_crit: 0,
    },
  };
  let lastCPUCount = 1;
  let latestPackages = [];
  // Retained so a theme toggle can immediately repaint the canvas-based
  // widgets (gauges/sparklines read their colors from CSS variables at draw
  // time, so they need an explicit redraw when the palette changes).
  let latestSnapshot = null;
  let latestHistory = null;

  // THEME_KEY stores the mode (light/dark); STYLE_KEY stores the theme (registered style id).
  const THEME_KEY = 'pimonitor-theme';
  const STYLE_KEY = 'pimonitor-style';
  const API_KEY_STORAGE = 'pimonitor-api-key';

  function storedAPIKey() {
    try {
      return localStorage.getItem(API_KEY_STORAGE) || '';
    } catch {
      // Private browsing or blocked storage: fall back to the in-memory key.
      return '';
    }
  }

  function persistAPIKey(key) {
    try {
      // Clear-text localStorage is a deliberate, documented trade-off, not an
      // oversight - see SECURITY.md for why (an attacker with browser-profile
      // access already has the key, and without TLS it's equally exposed on
      // the wire).
      // codeql[js/clear-text-storage-of-sensitive-data]
      localStorage.setItem(API_KEY_STORAGE, key);
    } catch (e) {
      // Private browsing or blocked storage: the key still works for this
      // page load via the in-memory fallback below.
      console.warn('failed to persist API key', e);
    }
  }

  // Fallback when localStorage is unavailable, so an entered key at least
  // survives until the next full page load.
  let sessionAPIKey = '';

  function storedTheme() {
    try {
      const v = localStorage.getItem(THEME_KEY);
      return v === 'light' || v === 'dark' ? v : null;
    } catch {
      // Private browsing or blocked storage: behave as if nothing was
      // stored, falling back to the OS prefers-color-scheme setting.
      return null;
    }
  }

  function effectiveTheme() {
    const stored = storedTheme();
    if (stored) return stored;
    return window.matchMedia?.('(prefers-color-scheme: dark)')?.matches
      ? 'dark' : 'light';
  }

  function updateThemeToggle() {
    const btn = document.getElementById('theme-toggle');
    if (!btn) return;
    const dark = effectiveTheme() === 'dark';
    // The icon of the mode the button switches to is shown by CSS.
    btn.setAttribute('aria-label', dark ? 'Switch to light mode' : 'Switch to dark mode');
    btn.setAttribute('aria-pressed', String(dark));
  }

  function applyTheme(theme) {
    if (theme) {
      document.documentElement.dataset.theme = theme;
    } else {
      delete document.documentElement.dataset.theme;
    }
    updateThemeToggle();
    repaintCanvases();
  }

  // activeStyle returns the id of the theme in effect: the registered
  // data-style value, else the default (first) theme.
  function activeStyle() {
    const id = document.documentElement.dataset.style;
    return PIMONITOR_THEMES.some(t => t.id === id) ? id : PIMONITOR_THEMES[0].id;
  }

  // repaintCanvases redraws the canvas widgets that cached the previous
  // palette's colors (canvases read the custom properties at draw time).
  function repaintCanvases() {
    if (latestSnapshot) renderMetrics(latestSnapshot);
    if (latestHistory) renderHistory(latestHistory);
  }

  // applyStyle shows the theme with the given id; the default theme is the
  // absence of data-style.
  function applyStyle(id) {
    if (id === PIMONITOR_THEMES[0].id) {
      delete document.documentElement.dataset.style;
    } else {
      document.documentElement.dataset.style = id;
    }
    repaintCanvases();
  }

  // selectStyle stores and applies the theme with the given id.
  function selectStyle(id) {
    if (!PIMONITOR_THEMES.some(t => t.id === id)) return;
    try {
      localStorage.setItem(STYLE_KEY, id);
    } catch (e) {
      console.warn('failed to persist theme style', e);
    }
    applyStyle(id);
  }

  // buildStylePicker fills the theme picker of the layout dialog from the
  // registry; it stays hidden while fewer than two themes exist.
  function buildStylePicker() {
    const picker = document.getElementById('style-picker');
    const options = document.getElementById('style-options');
    if (!picker || !options) return;
    picker.classList.toggle('hidden', PIMONITOR_THEMES.length < 2);
    options.replaceChildren();
    for (const theme of PIMONITOR_THEMES) {
      const label = document.createElement('label');
      label.className = 'style-option';
      const input = document.createElement('input');
      input.type = 'radio';
      input.name = 'style-choice';
      input.value = theme.id;
      input.checked = theme.id === activeStyle();
      input.addEventListener('change', () => selectStyle(theme.id));
      const text = document.createElement('span');
      text.textContent = theme.name;
      label.append(input, text);
      options.appendChild(label);
    }
  }

  function toggleTheme() {
    const next = effectiveTheme() === 'dark' ? 'light' : 'dark';
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch (e) {
      console.warn('failed to persist theme choice', e);
    }
    applyTheme(next);
  }

  function wireThemeToggle() {
    updateThemeToggle();
    const btn = document.getElementById('theme-toggle');
    if (btn) btn.addEventListener('click', toggleTheme);
    // Follow live OS changes only while the user has made no explicit choice.
    if (window.matchMedia) {
      window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
        if (!storedTheme()) applyTheme(null);
      });
    }
  }

  // Level name of a value against its thresholds: "crit" and "warn" from the
  // threshold up (>=), "ok" below. The one comparison for text and meters.
  function levelName(value, warn, crit) {
    if (!Number.isFinite(value)) return 'ok';
    if (value >= crit) return 'crit';
    if (value >= warn) return 'warn';
    return 'ok';
  }

  function levelClass(value, warn, crit) {
    return 'metric-' + levelName(value, warn, crit);
  }

  // One per-core meter: label, value (number and percent sign) and a bar
  // that is hidden from assistive technology. Text only, no markup parsing.
  function perCoreMeter(index) {
    const meter = document.createElement('li');
    meter.className = 'core-meter';
    const label = document.createElement('span');
    label.className = 'core-label';
    label.textContent = 'C' + index;
    const value = document.createElement('span');
    value.className = 'core-value';
    const number = document.createElement('span');
    number.className = 'core-number';
    const unit = document.createElement('span');
    unit.className = 'core-unit';
    unit.textContent = '%';
    value.append(number, unit);
    const bar = document.createElement('span');
    bar.className = 'core-bar';
    bar.setAttribute('aria-hidden', 'true');
    const fill = document.createElement('span');
    fill.className = 'core-fill';
    bar.appendChild(fill);
    meter.append(label, value, bar);
    return meter;
  }

  // Shows one meter per core for two or more values, nothing otherwise. The
  // meters are kept between polls and rebuilt only when the count changes.
  function renderPerCore(values, warn, crit) {
    const list = document.getElementById('cpu-per-core');
    if (!values || values.length < 2) {
      list.replaceChildren();
      list.classList.add('hidden');
      return;
    }
    list.classList.remove('hidden');
    if (list.children.length !== values.length) {
      list.replaceChildren(...values.map((_, i) => perCoreMeter(i)));
    }
    values.forEach((v, i) => {
      const meter = list.children[i];
      const ok = Number.isFinite(v);
      meter.dataset.level = ok ? levelName(v, warn, crit) : 'ok';
      meter.querySelector('.core-number').textContent = ok ? wholeNumber(v) : '\u2013';
      meter.querySelector('.core-fill').style.setProperty('--meter-fill', fillPercent(v));
    });
  }

  // Number formats shared by the detail view and the sparkline captions.
  function celsiusNumber(v) {
    return v.toFixed(1);
  }

  function wholeNumber(v) {
    return v.toFixed(0);
  }

  // numberOrDash formats a finite number with the given decimals, otherwise
  // returns the en dash placeholder.
  function numberOrDash(value, digits) {
    return Number.isFinite(value) ? value.toFixed(digits) : '\u2013';
  }

  // fillPercent returns a finite value clamped to 0..100 with one decimal,
  // otherwise '0.0'.
  function fillPercent(value) {
    if (!Number.isFinite(value)) return '0.0';
    return Math.min(Math.max(value, 0), 100).toFixed(1);
  }

  // ownValue returns table[key] only when table has that entry itself, so a
  // server string never selects an inherited Object.prototype member.
  function ownValue(table, key) {
    return Object.hasOwn(table, key) ? table[key] : undefined;
  }

  // objectItems returns the elements of list that are objects (not null, not
  // arrays), in order, when list is an array, otherwise an empty array: a
  // server list is rendered only from such elements.
  function objectItems(list) {
    return Array.isArray(list) ? list.filter(e => e !== null && typeof e === 'object' && !Array.isArray(e)) : [];
  }

  // Severity ordering for alert.Level values ("ok" < "warn" < "crit"), so
  // the worst of several states for the same card/banner can be picked with
  // a plain comparison.
  function levelRank(level) {
    if (level === 'crit') return 2;
    if (level === 'warn') return 1;
    return 0;
  }

  function setText(id, text) {
    const el = document.getElementById(id);
    if (el) el.textContent = text;
  }

  // setMetricValue shows a metric value as a number element and, only when
  // `unit` is non-empty, a unit element, so a theme can style the unit apart.
  function setMetricValue(id, number, unit) {
    const el = document.getElementById(id);
    if (!el) return;
    const num = document.createElement('span');
    num.className = 'metric-number';
    num.textContent = number;
    const nodes = [num];
    if (unit) {
      const u = document.createElement('span');
      u.className = 'metric-unit';
      u.textContent = unit;
      nodes.push(u);
    }
    el.replaceChildren(...nodes);
  }

  function fmtBytes(bytes) {
    if (!Number.isFinite(bytes)) return '\u2013';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let v = bytes;
    let i = 0;
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024;
      i++;
    }
    return v.toFixed(v >= 10 || i === 0 ? 0 : 1) + ' ' + units[i];
  }

  function fmtBytesPerSec(v) {
    return fmtBytes(v) + '/s';
  }

  function fmtUptime(seconds) {
    if (!Number.isFinite(seconds)) return '–';
    const s = Math.floor(seconds);
    const days = Math.floor(s / 86400);
    const hours = Math.floor((s % 86400) / 3600);
    const mins = Math.floor((s % 3600) / 60);
    const parts = [];
    if (days) parts.push(days + 'd');
    if (hours || days) parts.push(hours + 'h');
    parts.push(mins + 'm');
    return parts.join(' ');
  }

  // Coarse "how long ago" for ages measured in hours or days, where
  // minute precision would only be noise.
  function fmtAge(seconds) {
    const s = Math.max(0, Math.floor(seconds || 0));
    if (s < 60) return 'just now';
    if (s < 3600) return Math.floor(s / 60) + 'm ago';
    if (s < 86400) return Math.floor(s / 3600) + 'h ago';
    const days = Math.floor(s / 86400);
    const hours = Math.floor((s % 86400) / 3600);
    return days + 'd' + (hours ? ' ' + hours + 'h' : '') + ' ago';
  }

  function fmtClock(date) {
    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  }

  // Fetch a JSON API response, sending the API key (if any) as X-Api-Key.
  // `overrideKey` lets the key prompt validate a candidate key before it is
  // persisted. Non-2xx responses throw an Error carrying `status`, so
  // callers can tell "API key required" (401) apart from other failures.
  async function fetchJSON(path, overrideKey) {
    const key = overrideKey !== undefined ? overrideKey : (storedAPIKey() || sessionAPIKey);
    const res = await fetch(path, key ? { headers: { 'X-Api-Key': key } } : undefined);
    if (!res.ok) {
      const err = new Error(path + ': HTTP ' + res.status);
      err.status = res.status;
      throw err;
    }
    return res.json();
  }

  async function loadConfig() {
    try {
      config = await fetchJSON('/api/v1/config');
    } catch (e) {
      console.warn('failed to load config, using defaults', e);
    }
  }

  function renderVersion() {
    // A release is tagged "vX.Y.Z"; show it without the leading "v".
    // Unversioned local builds report "dev", which is displayed as-is.
    const raw = config?.version || 'dev';
    setText('app-version', raw.replace(/^v(?=\d)/, ''));
  }

  // The header polling state: the one place that writes the subtitle, the
  // status dot and the status region, so text and dot never disagree. Only a
  // change of state is announced (not loading -> ok, not a repeated state).
  let pollState = 'loading';
  function setPollState(state, text) {
    const announce = state !== pollState && !(pollState === 'loading' && state === 'ok');
    pollState = state;
    setText('header-subtitle', text);
    document.getElementById('header-status-dot').dataset.state = state;
    setText('header-status-live', announce ? text : '');
  }

  function renderHostname(name) {
    document.title = name ? name + ' – PiMonitor' : 'PiMonitor';
    document.getElementById('header-hostname').classList.toggle('hidden', !name);
    setText('header-hostname-name', name);
    document.getElementById('header-hostname-name').title = name;
    document.getElementById('sys-hostname-row').classList.toggle('hidden', !name);
    setText('sys-hostname', name);
  }

  function renderMetrics(snap) {
    renderUPS(snap.ups);
    latestSnapshot = snap;
    const t = config.thresholds;

    // Uptime (Pi clock comes from the snapshot timestamp, which is set on
    // the Pi at collection time, not from the viewing browser's clock).
    setText('pi-time', fmtClock(new Date(snap.timestamp)));
    setText('uptime-value', fmtUptime(snap.uptime_seconds));

    // CPU
    setMetricValue('cpu-overall', numberOrDash(snap.cpu.overall_percent, 1), '%');
    document.getElementById('cpu-overall').className =
      'metric-value ' + levelClass(snap.cpu.overall_percent, t.cpu_warn_percent, t.cpu_crit_percent);
    renderPerCore(snap.cpu.per_core_percent, t.cpu_warn_percent, t.cpu_crit_percent);
    lastCPUCount = snap.cpu_count || (snap.cpu.per_core_percent || []).length || 1;

    // CPU details: core count plus model name where the kernel exposes it.
    const cpuModel = snap.system?.cpu_model;
    setText('cpu-info', fmtCores(lastCPUCount) + (cpuModel ? ' · ' + cpuModel : ''));
    setText('load-scale', 'Scale 0 – ' + lastCPUCount + ' · ' + fmtCores(lastCPUCount));

    // Load average gauges
    redrawGauges(snap);

    // Temperature
    const tempEl = document.getElementById('temp-value');
    if (snap.temperature?.zone) {
      setMetricValue('temp-value', numberOrDash(snap.temperature.celsius, 1), '°C');
      tempEl.className = 'metric-value ' + levelClass(snap.temperature.celsius, t.temperature_warn_c, t.temperature_crit_c);
    } else {
      setMetricValue('temp-value', 'n/a', '');
      tempEl.className = 'metric-value';
    }
    // Secondary temperature readings, each present only when vcgencmd
    // answered for it: the GPU/SoC die sensor, and the Pi 4/5 PMIC.
    const tempExtras = [];
    if (snap.gpu_temperature) tempExtras.push(`GPU: ${numberOrDash(snap.gpu_temperature.celsius, 1)} °C`);
    if (snap.pmic_temperature) tempExtras.push(`PMIC: ${numberOrDash(snap.pmic_temperature.celsius, 1)} °C`);
    setText('temp-gpu', tempExtras.join(' · '));

    // Memory & swap (show absolute sizes alongside the percentage, like
    // the filesystem rows).
    const memKnown = Number.isFinite(snap.memory.total_bytes) && Number.isFinite(snap.memory.available_bytes);
    const memUsed = memKnown ? Math.max(0, snap.memory.total_bytes - snap.memory.available_bytes) : Number.NaN;
    renderBar('mem-bar', 'mem-pct', 'mem-bytes', snap.memory.used_percent, t.memory_warn_percent, t.memory_crit_percent,
      fmtBytes(memUsed) + ' / ' + fmtBytes(snap.memory.total_bytes));
    renderBar('swap-bar', 'swap-pct', 'swap-bytes', snap.swap.used_percent, t.swap_warn_percent, t.swap_crit_percent,
      fmtBytes(snap.swap.used_bytes) + ' / ' + fmtBytes(snap.swap.total_bytes));

    // Disks
    renderList('disks-list', objectItems(snap.disks), d =>
      barRow(d.mountpoint, d.used_percent, t.disk_warn_percent, t.disk_crit_percent,
        fmtBytes(d.used_bytes) + ' / ' + fmtBytes(d.total_bytes))
    );

    // Network
    applyNetworkVisibility(snap);

    // System
    renderHostname(snap.system.hostname || '');
    setText('sys-kernel', snap.system.kernel_version || 'unknown');
    setText('sys-distro', snap.system.distribution || 'unknown');
    setText('sys-model', snap.system.pi_model || 'unknown');

    renderUpdates(snap.updates);

    renderPihole(snap.pihole, snap.timestamp);
  }

  // aptCheckedLine returns the text of the Updates card's time line: empty
  // for a check that has never succeeded, "Checked <time>" after a successful
  // check, "Last successful check <time>" while the latest one failed.
  function aptCheckedLine(updates) {
    const checkedAt = Date.parse(updates.checked_at);
    if (Number.isNaN(checkedAt) || checkedAt <= 0) {
      return '';
    }
    const time = new Date(checkedAt).toLocaleTimeString();
    return (updates.check_status === 'ok' ? 'Checked ' : 'Last successful check ') + time;
  }

  // renderUpdates fills the Updates card from snap.updates. The count, the
  // stale flag and the package list are shown only while the latest apt check
  // succeeded; otherwise the card says that no check has run yet or that it
  // failed, and an open package list is closed.
  function renderUpdates(updates) {
    const ok = updates.check_status === 'ok';
    if (ok) {
      setText('updates-count', numberOrDash(updates.count, 0));
    } else {
      setText('updates-count', updates.check_status === 'not_checked' ? 'Not checked yet' : 'Check failed');
    }
    setText('updates-checked', aptCheckedLine(updates));
    document.getElementById('updates-stale').classList.toggle('hidden', !(ok && updates.stale));

    latestPackages = ok ? objectItems(updates.packages) : [];
    const showBtn = document.getElementById('updates-show');
    showBtn.classList.toggle('hidden', !ok || latestPackages.length === 0);
    showBtn.textContent = latestPackages.length === 1
      ? 'Show 1 update' : 'Show all ' + latestPackages.length + ' updates';
    const dialog = document.getElementById('updates-modal');
    if (dialog.open) {
      if (ok) {
        // Keep the open modal's contents in sync with fresh data.
        renderUpdatesTable();
      } else {
        dialog.close();
      }
    }
  }

  // How long ago Pi-hole's own update checker last ran. Pi-hole refreshes
  // its versions file only once a day, so this can lag `pihole -up` by up
  // to ~24h; showing the age makes that lag visible. cache_age_seconds is
  // the file's age as of the last slow tick (checked_at), so the time
  // elapsed since then is added. Both timestamps come from the Pi's clock,
  // so browser clock skew cannot distort the result.
  function piholeCheckAge(pihole, snapTimestamp) {
    let age = pihole.cache_age_seconds || 0;
    const checkedAt = Date.parse(pihole.checked_at);
    const now = Date.parse(snapTimestamp);
    if (!Number.isNaN(checkedAt) && !Number.isNaN(now) && now > checkedAt) {
      age += (now - checkedAt) / 1000;
    }
    return age;
  }

  const PIHOLE_COMPONENT_LABELS = { core: 'Core', web: 'Web', ftl: 'FTL' };

  // Pi-hole is not installed through apt, so it gets its own line in the
  // Updates card rather than being folded into the apt count above. The
  // whole section stays hidden on hosts without Pi-hole (and with an older
  // server that does not send the field at all).
  function renderPihole(pihole, snapTimestamp) {
    const installed = pihole?.is_installed === true;
    document.getElementById('pihole-section').classList.toggle('hidden', !installed);
    if (!installed) return;

    const status = document.getElementById('pihole-status');
    status.textContent = pihole.is_update_available ? 'Update available' : 'Up to date';
    status.classList.toggle('metric-warn', !!pihole.is_update_available);
    status.classList.toggle('metric-ok', !pihole.is_update_available);

    const parts = objectItems(pihole.components).map(c => {
      const label = (ownValue(PIHOLE_COMPONENT_LABELS, c.name) || c.name) + ' ' + c.installed_version;
      if (!c.is_update_available) return label;
      // On a non-release branch an update can be new commits under the
      // same version number, so only show an arrow to a different version.
      return c.latest_version && c.latest_version !== c.installed_version
        ? label + ' \u2192 ' + c.latest_version
        : label + ' (update)';
    });
    setText('pihole-versions', parts.join(' \u00b7 '));
    setText('pihole-checked', 'Checked ' + fmtAge(piholeCheckAge(pihole, snapTimestamp)));
    document.getElementById('pihole-stale').classList.toggle('hidden', !pihole.stale);
  }

  // Maps each alert.Report metric name to the badge element(s) it lights up.
  // "memory" and "swap" share the Memory & Swap card's badge; every "disk"
  // state (one per mountpoint) rolls up into the Filesystems card's badge,
  // matching how the issue asks for a per-card badge rather than a
  // per-mountpoint one.
  const ALERT_BADGE_IDS = {
    cpu: ['badge-cpu'],
    temperature: ['badge-temperature'],
    memory: ['badge-memory'],
    swap: ['badge-memory'],
    disk: ['badge-disks'],
    openhab_down: ['badge-openhab'],
    openhab_rss_percent: ['badge-openhab'],
    openhab_things_offline: ['badge-openhab'],
  };

  const ALERT_METRIC_LABELS = {
    cpu: 'CPU',
    temperature: 'Temperature',
    memory: 'Memory',
    swap: 'Swap',
    disk: 'Disk',
  };

  function fmtCores(n) {
    return n + (n === 1 ? ' core' : ' cores');
  }

  // Worst level per badge id and per metric name, derived from the current
  // (already debounced) states only — cleared states are simply absent from
  // `metricLevels` once their level returns to "ok". Split out of
  // renderAlerts to keep each function's cognitive complexity low.
  function computeAlertLevels(report) {
    const badgeLevels = {};
    const metricLevels = Object.create(null);
    if (!report?.enabled) return { badgeLevels, metricLevels };
    for (const st of objectItems(report.states)) {
      const known = st.level === 'ok' || st.level === 'warn' || st.level === 'crit';
      if (!known) continue;
      if (st.level !== 'ok' && levelRank(st.level) > levelRank(metricLevels[st.metric] || 'ok')) {
        metricLevels[st.metric] = st.level;
      }
      for (const id of ownValue(ALERT_BADGE_IDS, st.metric) || []) {
        if (badgeLevels[id] === undefined || levelRank(st.level) > levelRank(badgeLevels[id])) {
          badgeLevels[id] = st.level;
        }
      }
    }
    return { badgeLevels, metricLevels };
  }

  // Renders the current GET /api/v1/alerts report: a badge on each affected
  // card's header plus a header banner summarizing the worst active level.
  // Called on every alerts poll, so a cleared condition removes its
  // badge/banner on the very next poll after the server reports it ok.
  function renderAlerts(report) {
    const { badgeLevels, metricLevels } = computeAlertLevels(report);

    const badgeIds = new Set(Object.values(ALERT_BADGE_IDS).flat());
    badgeIds.forEach(id => {
      const el = document.getElementById(id);
      if (!el) return;
      renderBadge(el, badgeLevels[id]);
    });

    renderAlertBanner(metricLevels);
    openhabAlertLevels = metricLevels;
    applyOpenHABAlertLevels();
  }

  // Renders one badge: hidden without a level; the "ok" level is a marker
  // that CSS shows in Console only and that assistive technology never reads;
  // warn and crit are the badge as before.
  function renderBadge(el, level) {
    if (!level) {
      el.textContent = '';
      el.className = 'alert-badge hidden';
      el.removeAttribute('aria-hidden');
    } else if (level === 'ok') {
      el.textContent = 'OK';
      el.className = 'alert-badge metric-ok';
      el.setAttribute('aria-hidden', 'true');
    } else {
      el.textContent = level;
      el.className = 'alert-badge metric-' + level;
      el.removeAttribute('aria-hidden');
    }
    updateBadgeAccessibleLabel(el, level === 'ok' ? undefined : level);
  }

  // The latest debounced alert level per metric, kept so renderOpenHAB can
  // colour the card it rebuilds without waiting for the next alerts poll.
  let openhabAlertLevels = {};

  // Colours the openHAB card's memory row and Things toggle by the alert level
  // of openhab_rss_percent and openhab_things_offline; an "ok" metric gets no
  // class. Only fixed classes are toggled: no openHAB text is read here.
  function applyOpenHABAlertLevels() {
    const targets = [
      ['openhab_rss_percent', document.querySelector('#openhab-body [data-alert-metric="openhab_rss_percent"] .bar-pct')],
      ['openhab_things_offline', document.querySelector('#openhab-body .openhab-things summary')],
    ];
    for (const [metric, el] of targets) {
      if (!el) continue;
      const level = openhabAlertLevels[metric];
      el.classList.remove('metric-warn', 'metric-crit');
      if (level === 'warn' || level === 'crit') el.classList.add('metric-' + level);
    }
  }

  // A clickable card's accessible name comes entirely from its button's
  // aria-label (the badge span's own text isn't otherwise exposed to
  // assistive tech), so fold the alert level into that label. The base
  // label is cached on first call so repeated renders don't keep
  // re-appending to their own previous suffix.
  function updateBadgeAccessibleLabel(badgeEl, level) {
    const btn = badgeEl.closest('button[aria-label]');
    if (!btn) return;
    if (btn.dataset.baseLabel === undefined) {
      btn.dataset.baseLabel = btn.getAttribute('aria-label');
    }
    const base = btn.dataset.baseLabel;
    btn.setAttribute('aria-label', level ? base + ' — alert: ' + level : base);
  }

  function renderAlertBanner(metricLevels) {
    const banner = document.getElementById('alert-banner');
    const textEl = document.getElementById('alert-banner-text');
    const metrics = Object.keys(metricLevels);
    if (!metrics.length) {
      banner.className = 'alert-banner hidden';
      textEl.textContent = '';
      return;
    }
    metrics.sort((a, b) => levelRank(metricLevels[b]) - levelRank(metricLevels[a]));
    const worst = metricLevels[metrics[0]];
    // Unhide before updating the text: a live region's content changing
    // while it is still display:none is not announced by screen readers.
    banner.className = 'alert-banner metric-' + worst;
    textEl.textContent = metrics
      .map(m => (ownValue(ALERT_METRIC_LABELS, m) || m) + ' ' + metricLevels[m])
      .join(', ');
  }

  function renderUpdatesTable() {
    const body = document.getElementById('updates-table-body');
    body.innerHTML = '';
    latestPackages.forEach(p => {
      const tr = document.createElement('tr');
      const name = document.createElement('td');
      name.className = 'pkg-name';
      name.textContent = p.name;
      const oldV = document.createElement('td');
      oldV.className = 'pkg-old';
      oldV.textContent = p.old_version || '–';
      const newV = document.createElement('td');
      newV.className = 'pkg-new';
      newV.textContent = p.new_version || '–';
      tr.append(name, oldV, newV);
      body.appendChild(tr);
    });
  }

  // Shared modal focus handling. A native <dialog> shown via showModal()
  // handles top-layer promotion, focus trapping, the ::backdrop, and
  // Escape-to-dismiss on its own; we only need to remember and restore the
  // triggering element's focus, and route each dialog's side effects (e.g.
  // clearing the open detail metric) through its native "close" event so
  // they run no matter how it was dismissed (button, Escape, or backdrop
  // click).
  let modalReturnFocus = null;

  function openModal(dialog, initialFocus) {
    modalReturnFocus = document.activeElement;
    dialog.showModal();
    const target = initialFocus || dialog.querySelector('.modal-close');
    if (target) target.focus();
  }

  // Restore focus once a dialog actually closes, regardless of how.
  function wireModalFocusReturn(dialog) {
    dialog.addEventListener('close', () => {
      if (modalReturnFocus && typeof modalReturnFocus.focus === 'function') {
        modalReturnFocus.focus();
      }
      modalReturnFocus = null;
    });
  }

  // Close when a click lands on the dialog element itself rather than its
  // content, i.e. the ::backdrop area — a native <dialog> has no separate
  // backdrop element to attach a listener to.
  function wireBackdropDismiss(dialog) {
    dialog.addEventListener('click', e => {
      if (e.target === dialog) dialog.close();
    });
  }

  // Dashboard layout customization (issue #10): show/hide and reorder
  // cards, persisted in localStorage — no server-side state. `domId` is the
  // card's existing element id; `id` is the stable identifier stored in
  // localStorage, independent of any future DOM id changes.
  const CARD_DEFS = [
    { id: 'system', domId: 'card-system', label: 'System' },
    { id: 'updates', domId: 'card-updates', label: 'Updates' },
    { id: 'uptime', domId: 'card-uptime', label: 'Uptime' },
    { id: 'cpu', domId: 'card-cpu', label: 'CPU Usage' },
    { id: 'load', domId: 'card-load', label: 'Load Average' },
    { id: 'temperature', domId: 'card-temperature', label: 'Temperature' },
    { id: 'memory', domId: 'card-memory', label: 'Memory & Swap' },
    { id: 'disks', domId: 'card-disks', label: 'Filesystems' },
    { id: 'network', domId: 'card-network', label: 'Network' },
    { id: 'openhab', domId: 'card-openhab', label: 'openHAB' },
    { id: 'ups', domId: 'card-ups', label: 'UPS' },
  ];
  const DEFAULT_CARD_ORDER = CARD_DEFS.map(c => c.id);
  const LAYOUT_KEY = 'pimonitor-layout';

  function storedLayout() {
    try {
      const raw = localStorage.getItem(LAYOUT_KEY);
      const parsed = raw ? JSON.parse(raw) : null;
      return Array.isArray(parsed) ? parsed : null;
    } catch {
      // Private/blocked storage, or corrupt JSON: fall back to the default.
      return null;
    }
  }

  function persistLayout(l) {
    try {
      localStorage.setItem(LAYOUT_KEY, JSON.stringify(l));
    } catch (e) {
      console.warn('failed to persist layout', e);
    }
  }

  // Reconciles a stored layout against the known card ids: unknown entries
  // (a card removed in a later release) are dropped and any known card
  // missing from the stored layout (one added in a later release) is
  // appended visible, so a stale localStorage value never silently hides or
  // loses a card.
  function normalizeLayout(stored) {
    const known = new Set(DEFAULT_CARD_ORDER);
    const seen = new Set();
    const result = [];
    (stored || []).forEach(entry => {
      if (!entry || !known.has(entry.id) || seen.has(entry.id)) return;
      seen.add(entry.id);
      result.push({ id: entry.id, visible: entry.visible !== false });
    });
    DEFAULT_CARD_ORDER.forEach(id => {
      if (!seen.has(id)) result.push({ id, visible: true });
    });
    return result;
  }

  let layout = normalizeLayout(storedLayout());

  // One interface: its name on the left, then the download and upload rate,
  // each with an arrow icon cloned from a template and a screen-reader name.
  function networkRow(n) {
    const row = document.createElement('div');
    row.className = 'net-row';
    const name = document.createElement('span');
    name.className = 'net-name';
    name.title = n.name;
    name.textContent = n.name;
    const rates = document.createElement('span');
    rates.className = 'net-rates';
    const rate = (templateId, srName, bytesPerSec) => {
      const el = document.createElement('span');
      el.className = 'net-rate';
      const tpl = document.getElementById(templateId);
      if (tpl) el.appendChild(tpl.content.cloneNode(true));
      const sr = document.createElement('span');
      sr.className = 'sr-only';
      sr.textContent = srName;
      const value = document.createElement('span');
      value.textContent = fmtBytesPerSec(bytesPerSec);
      el.append(sr, value);
      return el;
    };
    rates.append(
      rate('tpl-icon-download', 'Download ', n.rx_bytes_per_sec),
      rate('tpl-icon-upload', 'Upload ', n.tx_bytes_per_sec));
    row.append(name, rates);
    return row;
  }

  // Network card visibility combines three independent things: the layout
  // preference (issue #10), the server capability flag, and whether this
  // snapshot actually has data — the server flag alone never lets a
  // disabled network card appear regardless of the stored layout. Split out
  // of renderMetrics (which calls it too) so a layout preference change can
  // re-apply just this, without re-rendering the rest of the page and its
  // "Last updated" timestamp along with it.
  function applyNetworkVisibility(snap) {
    const networkCard = document.getElementById('card-network');
    const networkPref = layout.find(e => e.id === 'network')?.visible !== false;
    const nets = objectItems(snap.network);
    if (networkPref && config.network_enabled && nets.length) {
      networkCard.classList.remove('hidden');
      renderList('network-list', nets, n => networkRow(n));
    } else {
      networkCard.classList.add('hidden');
    }
  }

  // The openHAB card (issue #181) is shown exactly while the latest
  // GET /api/v1/openhab answered 200 with a state other than not_installed or
  // pending and its layout preference is visible. Like "network", its hidden
  // class is decided only here, never by applyLayout.
  let latestOpenHAB = null;

  function applyOpenHABVisibility() {
    const state = latestOpenHAB?.state;
    applyDataCardVisibility('openhab', 'card-openhab', !!state && state !== 'not_installed' && state !== 'pending');
  }

  // Shows or hides a card whose visibility depends on its data: it is shown
  // exactly while `qualifies` holds and its layout preference is visible.
  function applyDataCardVisibility(id, domId, qualifies) {
    const card = document.getElementById(domId);
    if (!card) return;
    const pref = layout.find(e => e.id === id)?.visible !== false;
    card.classList.toggle('hidden', !(pref && qualifies));
  }

  // The UPS card is shown only while the latest snapshot holds a UPS state
  // that carries data; like "network" and "openhab", applyLayout never
  // decides its hidden class.
  let latestUPS = null;

  function applyUPSVisibility() {
    const state = latestUPS?.state;
    applyDataCardVisibility('ups', 'card-ups', state === 'ok' || state === 'unreachable' || state === 'error');
  }

  // The load-average gauges draw onto a <canvas> sized from its rendered
  // CSS box (see gauge.js); a card hidden via `display: none` reports a
  // zero-size box, so a gauge drawn while its card was hidden bakes in a
  // stale, wrong-sized bitmap that then stretches once the card is shown
  // again. Split out of renderMetrics (which calls it too) so a layout
  // change that reveals a card can redraw the gauges at their now-correct
  // size immediately, without re-rendering the rest of the page.
  function redrawGauges(snap) {
    const t = config.thresholds;
    renderGauge('gauge-load1', 'load1-value', snap.load_average.load1, t.cpu_warn_percent, t.cpu_crit_percent);
    renderGauge('gauge-load5', 'load5-value', snap.load_average.load5, t.cpu_warn_percent, t.cpu_crit_percent);
    renderGauge('gauge-load15', 'load15-value', snap.load_average.load15, t.cpu_warn_percent, t.cpu_crit_percent);
  }

  // Reorders the card elements to match `layout` and applies each card's
  // visibility preference — except "network", whose hidden state also
  // depends on the server capability flag and current data, so it is
  // decided solely in applyNetworkVisibility (issue #10's "metrics disabled
  // on the server never appear, regardless of stored layout" acceptance
  // criterion).
  function applyLayout() {
    const main = document.querySelector('main');
    if (!main) return;
    layout.forEach(entry => {
      const def = CARD_DEFS.find(c => c.id === entry.id);
      const el = def && document.getElementById(def.domId);
      if (!el) return;
      main.appendChild(el);
      if (def.id !== 'network' && def.id !== 'openhab' && def.id !== 'ups') {
        el.classList.toggle('hidden', !entry.visible);
      }
    });
  }

  function setCardVisible(id, visible) {
    const entry = layout.find(e => e.id === id);
    if (!entry) return;
    entry.visible = visible;
    persistLayout(layout);
    applyLayout();
    applyOpenHABVisibility();
    applyUPSVisibility();
    // "network" isn't toggled by applyLayout (see its comment above) — its
    // hidden class is only ever set in applyNetworkVisibility, so re-run it
    // here to reflect the preference change immediately instead of waiting
    // for the next poll. A card just revealed by applyLayout may also have
    // gone from `display: none` to visible, so its gauges (if any) need a
    // redraw at their now-correct size (see redrawGauges's comment above).
    if (latestSnapshot) {
      applyNetworkVisibility(latestSnapshot);
      redrawGauges(latestSnapshot);
    }
    // A card revealed by applyLayout may hold a sparkline (see
    // redrawSparklines's comment below) that also needs redrawing at its
    // now-correct size, not just on the next history poll.
    if (latestHistory) {
      redrawSparklines(latestHistory);
    }
  }

  function moveCard(id, delta) {
    const idx = layout.findIndex(e => e.id === id);
    const target = idx + delta;
    if (idx === -1 || target < 0 || target >= layout.length) return;
    const [entry] = layout.splice(idx, 1);
    layout.splice(target, 0, entry);
    persistLayout(layout);
    applyLayout();
    buildLayoutList();
    // Keep keyboard focus on the card the user just moved, on whichever of
    // its two move buttons is still enabled after the rebuild. The card's
    // checkbox is a last resort, not a guaranteed fallback: it is disabled
    // for "network" when the network_enabled capability is off, so fall
    // back further to the always-focusable "Reset to default" button
    // rather than leaving focus stranded on a disabled element.
    const li = document.querySelector('.layout-item[data-card-id="' + id + '"]');
    const buttons = li ? li.querySelectorAll('.layout-move') : [];
    const preferred = delta < 0 ? buttons[0] : buttons[1];
    const checkbox = li?.querySelector('input[type="checkbox"]');
    const focusTarget = (preferred && !preferred.disabled && preferred) ||
      (checkbox && !checkbox.disabled && checkbox) ||
      document.getElementById('layout-reset');
    focusTarget?.focus();
  }

  function resetLayout() {
    layout = normalizeLayout(null);
    persistLayout(layout);
    applyLayout();
    applyOpenHABVisibility();
    applyUPSVisibility();
    buildLayoutList();
    if (latestSnapshot) {
      applyNetworkVisibility(latestSnapshot);
      redrawGauges(latestSnapshot);
    }
    if (latestHistory) {
      redrawSparklines(latestHistory);
    }
  }

  // Builds the modal's card list from scratch on every open/change — the
  // list is small (one entry per card) so a full rebuild is simpler than
  // patching individual rows, and it keeps the up/down disabled state at
  // the list's ends correct without extra bookkeeping.
  function buildLayoutList() {
    const list = document.getElementById('layout-list');
    if (!list) return;
    list.innerHTML = '';
    layout.forEach((entry, idx) => {
      const def = CARD_DEFS.find(c => c.id === entry.id);
      if (!def) return;
      const li = document.createElement('li');
      li.className = 'layout-item';
      li.dataset.cardId = def.id;

      const label = document.createElement('label');
      label.className = 'layout-item-label';
      const checkbox = document.createElement('input');
      checkbox.type = 'checkbox';
      // A card the server has no data for (currently only network, via
      // network_enabled) can still be reordered, but showing it would never
      // have any effect, so its checkbox is disabled rather than silently
      // ignored.
      const capabilityDisabled = def.id === 'network' && !config.network_enabled;
      checkbox.checked = entry.visible;
      checkbox.disabled = capabilityDisabled;
      checkbox.addEventListener('change', () => setCardVisible(def.id, checkbox.checked));
      const text = document.createElement('span');
      text.textContent = def.label + (capabilityDisabled ? ' (disabled on server)' : '');
      label.append(checkbox, text);

      const controls = document.createElement('div');
      controls.className = 'layout-item-controls';
      const upBtn = document.createElement('button');
      upBtn.type = 'button';
      upBtn.className = 'layout-move';
      upBtn.textContent = '↑';
      upBtn.setAttribute('aria-label', 'Move ' + def.label + ' up');
      upBtn.disabled = idx === 0;
      upBtn.addEventListener('click', () => moveCard(def.id, -1));
      const downBtn = document.createElement('button');
      downBtn.type = 'button';
      downBtn.className = 'layout-move';
      downBtn.textContent = '↓';
      downBtn.setAttribute('aria-label', 'Move ' + def.label + ' down');
      downBtn.disabled = idx === layout.length - 1;
      downBtn.addEventListener('click', () => moveCard(def.id, 1));
      controls.append(upBtn, downBtn);

      li.append(label, controls);
      list.appendChild(li);
    });
  }

  function openLayoutModal() {
    buildStylePicker();
    buildLayoutList();
    openModal(document.getElementById('layout-modal'));
  }

  function wireLayoutModal() {
    const dialog = document.getElementById('layout-modal');
    document.getElementById('layout-toggle').addEventListener('click', openLayoutModal);
    document.getElementById('layout-modal-close').addEventListener('click', () => dialog.close());
    document.getElementById('layout-reset').addEventListener('click', resetLayout);
    wireBackdropDismiss(dialog);
    wireModalFocusReturn(dialog);
  }

  function openUpdatesModal() {
    renderUpdatesTable();
    openModal(document.getElementById('updates-modal'));
  }

  // API key prompt: shown when the server answers 401 (an api_key is
  // configured). The entered key is validated against GET /api/v1/config
  // before being persisted, then all data is reloaded with it.
  function openAPIKeyModal() {
    const modal = document.getElementById('apikey-modal');
    if (modal.open) return;
    setPollState('auth', 'API key required');
    document.getElementById('apikey-error').classList.add('hidden');
    openModal(modal, document.getElementById('apikey-input'));
  }

  async function submitAPIKey(e) {
    e.preventDefault();
    const input = document.getElementById('apikey-input');
    const errEl = document.getElementById('apikey-error');
    const key = input.value.trim();
    if (!key) return;
    try {
      await fetchJSON('/api/v1/config', key);
    } catch (err) {
      errEl.textContent = err.status === 401
        ? 'Invalid API key' : 'Could not verify the key: connection error';
      errEl.classList.remove('hidden');
      return;
    }
    persistAPIKey(key);
    sessionAPIKey = key;
    input.value = '';
    errEl.classList.add('hidden');
    document.getElementById('apikey-modal').close();
    await reloadAll();
  }

  function wireAPIKeyModal() {
    const dialog = document.getElementById('apikey-modal');
    document.getElementById('apikey-form').addEventListener('submit', submitAPIKey);
    // Deliberately not dismissible: without a valid key every card stays
    // empty, so allowing Escape to close it would just leave a
    // broken-looking page.
    dialog.addEventListener('cancel', e => e.preventDefault());
    wireModalFocusReturn(dialog);
  }

  function wireUpdatesModal() {
    const dialog = document.getElementById('updates-modal');
    document.getElementById('updates-show').addEventListener('click', openUpdatesModal);
    document.getElementById('updates-modal-close').addEventListener('click', () => dialog.close());
    wireBackdropDismiss(dialog);
    wireModalFocusReturn(dialog);
  }

  // Metric detail view: clicking a card opens a modal with a larger chart of
  // that metric's history plus range buttons. Each entry maps a card's
  // data-metric attribute to the matching History series and how to render it.
  const DETAIL_METRICS = {
    cpu: {
      title: 'CPU Usage',
      historyKey: 'cpu_percent',
      opts: { min: 0, max: 100 },
      fmt: v => `${v.toFixed(1)} %`,
    },
    load: {
      title: 'Load Average (1 min)',
      historyKey: 'load1',
      opts: { min: 0 },
      fmt: v => v.toFixed(2),
    },
    temperature: {
      title: 'Temperature',
      historyKey: 'temperature',
      fmt: v => `${celsiusNumber(v)} °C`,
      opts: {},
    },
    memory: {
      title: 'Memory Usage',
      historyKey: 'memory_used_percent',
      opts: { min: 0, max: 100 },
      fmt: v => `${v.toFixed(1)} %`,
    },
  };

  let openDetailMetric = null;
  // Default span; bounded in practice by however much history the server
  // retains (history_window_minutes), since points beyond that aren't returned.
  let detailRangeMinutes = 15;

  function detailSeries(metricKey) {
    const meta = DETAIL_METRICS[metricKey];
    if (!meta || !latestHistory) return [];
    return latestHistory[meta.historyKey] || [];
  }

  // Keep only the points within the last `minutes`, measured back from the
  // most recent sample's timestamp (the Pi clock), not the browser's clock.
  function pointsWithinRange(points, minutes) {
    if (!points?.length) return [];
    const latest = new Date(points.at(-1).t).getTime();
    const cutoff = latest - minutes * 60000;
    return points.filter(p => new Date(p.t).getTime() >= cutoff);
  }

  function updateRangeButtons() {
    document.querySelectorAll('#detail-ranges .range-button').forEach(b => {
      const active = Number(b.dataset.minutes) === detailRangeMinutes;
      b.classList.toggle('active', active);
      b.setAttribute('aria-pressed', String(active));
    });
  }

  function renderDetailChart() {
    if (!openDetailMetric) return;
    const meta = DETAIL_METRICS[openDetailMetric];
    const points = pointsWithinRange(detailSeries(openDetailMetric), detailRangeMinutes);
    drawSparkline(document.getElementById('detail-chart'), points, meta.opts);

    const stats = document.getElementById('detail-stats');
    if (!points.length) {
      stats.textContent = 'No history for the selected range yet';
      return;
    }
    // drawSparkline needs at least two points to draw a line, so with a single
    // sample the chart is intentionally blank; say so rather than showing a
    // full stats line next to an empty chart.
    if (points.length < 2) {
      stats.textContent = 'Now ' + meta.fmt(points[0].v) + ' · collecting more samples to plot…';
      return;
    }
    const vals = points.map(p => p.v);
    const cur = vals.at(-1);
    const { lo: min, hi: max } = valueRange(vals);
    const avg = vals.reduce((a, b) => a + b, 0) / vals.length;
    stats.textContent =
      'Now ' + meta.fmt(cur) + ' · min ' + meta.fmt(min) +
      ' · avg ' + meta.fmt(avg) + ' · max ' + meta.fmt(max) +
      ' · ' + vals.length + ' samples';
  }

  function openDetailModal(metricKey) {
    if (!DETAIL_METRICS[metricKey]) return;
    openDetailMetric = metricKey;
    setText('detail-modal-title', DETAIL_METRICS[metricKey].title);
    updateRangeButtons();
    openModal(document.getElementById('detail-modal'));
    // Draw after the modal is visible so the canvas has a measurable size.
    renderDetailChart();
  }

  function wireDetailModal() {
    const dialog = document.getElementById('detail-modal');
    document.querySelectorAll('[data-metric]').forEach(card => {
      card.addEventListener('click', () => openDetailModal(card.dataset.metric));
    });
    document.getElementById('detail-modal-close').addEventListener('click', () => dialog.close());
    wireBackdropDismiss(dialog);
    wireModalFocusReturn(dialog);
    // Clear the open metric whenever the dialog closes, however it was
    // dismissed, so a stale metric doesn't linger for the next open.
    dialog.addEventListener('close', () => { openDetailMetric = null; });
    document.querySelectorAll('#detail-ranges .range-button').forEach(b => {
      b.addEventListener('click', () => {
        detailRangeMinutes = Number(b.dataset.minutes);
        updateRangeButtons();
        renderDetailChart();
      });
    });
  }

  function renderGauge(canvasId, valueId, value, warnPercent, critPercent) {
    const canvas = document.getElementById(canvasId);
    const cls = levelClass(value, lastCPUCount * warnPercent / 100, lastCPUCount * critPercent / 100);
    drawGauge(canvas, Number.isFinite(value) ? value : 0, Math.max(lastCPUCount, 1), cls);
    setText(valueId, numberOrDash(value, 2));
  }

  function renderBar(barId, pctId, bytesId, value, warn, crit, bytesText) {
    const cls = levelClass(value, warn, crit);
    const bar = document.getElementById(barId);
    bar.style.width = fillPercent(value) + '%';
    bar.className = 'bar-fill ' + cls;
    const pctEl = document.getElementById(pctId);
    if (pctEl) pctEl.className = 'bar-pct' + (cls === 'metric-ok' ? '' : ' ' + cls);
    setText(pctId, numberOrDash(value, 1) + ' %');
    setText(bytesId, bytesText ? '· ' + bytesText : '');
  }

  function barRow(name, pct, warn, crit, bytesText) {
    const cls = levelClass(pct, warn, crit);
    const row = document.createElement('div');
    row.className = 'bar-row';

    const label = document.createElement('div');
    label.className = 'bar-label';
    const nameEl = document.createElement('span');
    nameEl.className = 'bar-name';
    nameEl.title = name;
    nameEl.textContent = name;
    const pctEl = document.createElement('span');
    pctEl.className = 'bar-pct' + (cls === 'metric-ok' ? '' : ' ' + cls);
    pctEl.textContent = numberOrDash(pct, 1) + '%';
    const bytesEl = document.createElement('span');
    bytesEl.className = 'bar-bytes';
    bytesEl.textContent = '· ' + bytesText;
    label.append(nameEl, pctEl, bytesEl);

    const track = document.createElement('div');
    track.className = 'bar-track';
    const fill = document.createElement('div');
    fill.className = 'bar-fill ' + cls;
    fill.style.width = fillPercent(pct) + '%';
    track.appendChild(fill);

    row.append(label, track);
    return row;
  }

  function renderList(containerId, items, renderItem) {
    const container = document.getElementById(containerId);
    container.innerHTML = '';
    if (!items.length) {
      const empty = document.createElement('div');
      empty.className = 'metric-sub';
      empty.textContent = 'No data';
      container.appendChild(empty);
      return;
    }
    items.forEach(item => container.appendChild(renderItem(item)));
  }

  // History is fetched incrementally: after an initial full-window fetch the
  // dashboard asks only for the points newer than the newest one it already
  // holds (?since=, see docs/API.md) and appends them locally. At the
  // default settings a full window is several thousand points that the Pi
  // would otherwise copy, serialise and gzip once a minute per open
  // dashboard, almost all of it data this browser already has.
  const HISTORY_SCALAR_KEYS = [
    'cpu_percent', 'load1', 'load5', 'load15',
    'temperature', 'memory_used_percent', 'swap_used_percent',
  ];
  const HISTORY_DEVICE_KEYS = [
    'disk_used_percent', 'network_rx_bytes_per_sec', 'network_tx_bytes_per_sec',
  ];
  // The openHAB series are scalar series with their own window: the server
  // keeps them for openhab.history_window_hours, which GET /api/v1/openhab
  // reports. The server omits a key without points.
  const HISTORY_OPENHAB_KEYS = ['openhab_rss_bytes', 'openhab_heap_used_bytes', 'openhab_restarts'];

  // Timestamp of the newest point held locally, in the exact string form the
  // server sent it, or null when there is nothing to append to and the next
  // poll has to ask for the whole window.
  let historySince = null;
  // A delta cannot express a history that was replaced rather than appended
  // to (a restart restoring a persisted — possibly reordered — window, a
  // clock step on the Pi), so the full window is re-fetched periodically
  // regardless. Ten polls is ten minutes at the history poll cadence: still
  // an order of magnitude fewer full windows, while any local drift the gap
  // check below fails to notice is corrected within minutes.
  const HISTORY_RESYNC_EVERY_POLLS = 10;
  let historyPollsSinceResync = 0;

  function historyPath(since) {
    return since
      ? '/api/v1/metrics/history?since=' + encodeURIComponent(since)
      : '/api/v1/metrics/history';
  }

  function pointTime(p) {
    return new Date(p?.t).getTime();
  }

  function forEachHistorySeries(hist, fn) {
    for (const key of HISTORY_SCALAR_KEYS) fn(hist?.[key] || []);
    for (const key of HISTORY_OPENHAB_KEYS) fn(hist?.[key] || []);
    for (const key of HISTORY_DEVICE_KEYS) {
      for (const series of Object.values(hist?.[key] || {})) fn(series);
    }
  }

  // Oldest and newest point across every series, how many points there are
  // in total, and whether any timestamp failed to parse. newestPoint is the
  // point itself rather than just its time: its `t` is passed back verbatim
  // as the next ?since=, since the server's timestamps carry sub-millisecond
  // precision that Date truncates — a re-formatted, truncated `since` would
  // ask for a point we already have and get it back on every poll.
  function historyBounds(hist) {
    let oldest = Infinity;
    let newest = -Infinity;
    let newestPoint = null;
    let points = 0;
    let invalid = false;
    forEachHistorySeries(hist, series => {
      for (const p of series) {
        points++;
        const t = pointTime(p);
        if (!Number.isFinite(t)) { invalid = true; continue; }
        if (t < oldest) oldest = t;
        if (t > newest) { newest = t; newestPoint = p; }
      }
    });
    return { oldest, newest, newestPoint, points, invalid };
  }

  // How large a jump between the newest point held and the oldest point in a
  // delta is still explainable by a late or skipped collector tick. Anything
  // beyond that means points were evicted from the server's window while
  // this tab wasn't looking, so appending would leave a hole in the series.
  function historyGapToleranceMs() {
    return Math.max(3 * Math.max(1, config.poll_interval_seconds) * 1000, 15000);
  }

  // Appends a ?since= delta to the history already held, trimmed back to the
  // retained window. Returns null when the delta cannot be appended safely —
  // a gap, points that are not strictly newer (a restarted server serving
  // restored, reordered history), or an unparseable timestamp — in which
  // case the caller re-fetches the full window instead of charting a series
  // that has silently lost or duplicated points.
  function mergeHistory(prev, delta) {
    const held = historyBounds(prev);
    const incoming = historyBounds(delta);
    if (held.invalid || held.points === 0 || incoming.invalid) return null;
    if (incoming.points > 0) {
      if (incoming.oldest <= held.newest) return null;
      if (incoming.oldest - held.newest > historyGapToleranceMs()) return null;
    }

    const merged = {};
    for (const key of HISTORY_SCALAR_KEYS) {
      merged[key] = (prev[key] || []).concat(delta?.[key] || []);
    }
    for (const key of HISTORY_OPENHAB_KEYS) {
      merged[key] = (prev[key] || []).concat(delta?.[key] || []);
    }
    for (const key of HISTORY_DEVICE_KEYS) {
      const devices = Object.create(null);
      for (const [name, series] of Object.entries(prev[key] || {})) devices[name] = series;
      for (const [name, series] of Object.entries(delta?.[key] || {})) {
        devices[name] = (devices[name] || []).concat(series);
      }
      merged[key] = devices;
    }
    return trimHistoryWindow(merged);
  }

  // Drops what the server would have dropped anyway: everything older than
  // history_window_minutes, measured back from the newest point held (the
  // Pi's clock, not the browser's). Without it the locally accumulated
  // window would keep growing for as long as the dashboard stays open. A
  // device left with no points is removed, matching how the server omits
  // devices it has no data for. The openHAB series are cut to the window
  // GET /api/v1/openhab reports (history_window_hours) instead, and not at
  // all while it is unknown.
  function trimHistoryWindow(hist) {
    const windowMs = Math.max(0, config.history_window_minutes || 0) * 60000;
    const { newest, points } = historyBounds(hist);
    if (!windowMs || points === 0) return hist;
    const cutoff = newest - windowMs;
    const keep = series => series.filter(p => pointTime(p) >= cutoff);
    const openhabWindowMs = Math.max(0, latestOpenHAB?.history_window_hours || 0) * 3600000;
    const keepOpenHAB = series => (openhabWindowMs ? series.filter(p => pointTime(p) >= newest - openhabWindowMs) : series);

    const out = {};
    for (const key of HISTORY_SCALAR_KEYS) out[key] = keep(hist[key] || []);
    for (const key of HISTORY_OPENHAB_KEYS) out[key] = keepOpenHAB(hist[key] || []);
    for (const key of HISTORY_DEVICE_KEYS) {
      const devices = Object.create(null);
      for (const [name, series] of Object.entries(hist[key] || {})) {
        const kept = keep(series);
        if (kept.length) devices[name] = kept;
      }
      out[key] = devices;
    }
    return out;
  }

  // Caption under a card sparkline: the span between the earliest and latest
  // plotted Pi timestamp and the minimum and maximum of the plotted values.
  const CPU_CAPTION = { num: wholeNumber, unit: '%' };
  const TEMP_CAPTION = { num: celsiusNumber, unit: '°C' };

  function sparkSpanText(points) {
    let earliest = Infinity;
    let latest = -Infinity;
    for (const p of points) {
      const t = pointTime(p);
      if (!Number.isFinite(t)) return '';
      if (t < earliest) earliest = t;
      if (t > latest) latest = t;
    }
    const s = Math.round((latest - earliest) / 1000);
    return s < 60 ? `Last ${s} s` : `Last ${Math.round(s / 60)} min`;
  }

  function sparkRangeText(points, caption) {
    const { lo, hi } = valueRange(points.map(p => p.v));
    return `min ${caption.num(lo)} · max ${caption.num(hi)} ${caption.unit}`;
  }

  function renderSparkCaption(canvas, points, caption) {
    const box = document.getElementById(canvas.getAttribute('aria-describedby'));
    const spanEl = box.querySelector('.spark-span');
    const rangeEl = box.querySelector('.spark-range');
    if (points.length < 2) {
      spanEl.textContent = '';
      rangeEl.textContent = '';
      box.replaceChildren(spanEl, rangeEl);
      box.classList.add('hidden');
      return;
    }
    spanEl.textContent = sparkSpanText(points);
    rangeEl.textContent = sparkRangeText(points, caption);
    box.replaceChildren(spanEl, ' ', rangeEl);
    box.classList.remove('hidden');
  }

  function drawCardSparkline(canvas, points, opts, caption) {
    drawSparkline(canvas, points, opts);
    renderSparkCaption(canvas, points, caption);
  }

  // The sparklines draw onto a <canvas> sized from its rendered CSS box (see
  // chart.js's drawSparkline), the same as the load-average gauges (see
  // redrawGauges's comment above) — a card hidden via `display: none`
  // reports a zero-size box, so a sparkline drawn while its card was hidden
  // bakes in a stale, wrong-sized bitmap that then stretches once the card
  // is shown again. Split out of renderHistory (which calls it too) so a
  // layout change that reveals a card can redraw its sparkline at the
  // now-correct size immediately, without waiting for the next history poll
  // (at least 60s away — 60s at the default poll interval — since
  // pollHistory runs on its own, slower timer).
  function redrawSparklines(hist) {
    if (hist.cpu_percent) drawCardSparkline(document.getElementById('cpu-sparkline'), hist.cpu_percent, { min: 0, max: 100 }, CPU_CAPTION);
    if (hist.temperature) drawCardSparkline(document.getElementById('temp-sparkline'), hist.temperature, undefined, TEMP_CAPTION);
    drawOpenHABChart(hist);
  }

  function renderHistory(hist) {
    const hadSignature = openhabChartSignature(latestHistory);
    latestHistory = hist;
    const { newestPoint } = historyBounds(hist);
    historySince = newestPoint ? newestPoint.t : null;
    // The card's chart block (label, legend) is built by renderOpenHAB, so the
    // card is rebuilt when the chart's signature changes, not only when the
    // chart appears or disappears (a rendered state only; the pending and
    // not_installed ones have no card body).
    if (hadSignature !== openhabChartSignature(hist) && latestOpenHAB
        && latestOpenHAB.state !== 'pending' && latestOpenHAB.state !== 'not_installed') {
      renderOpenHAB(latestOpenHAB);
    }
    redrawSparklines(hist);
    // Keep the open detail modal in sync with freshly polled history (and
    // repaint it after a theme change, which re-calls renderHistory).
    renderDetailChart();
  }

  // ---- openHAB card (issue #181) ----

  // What a value reads when openHAB did not report it: the hint for a source
  // it refused (401/403), otherwise n/a.
  function openhabMissing(st, source) {
    if (!(st.refused || []).includes(source)) return 'n/a';
    return openhabRefusedHint(st);
  }

  // The hint for a source openHAB refused: with a token configured the token
  // is wrong, without one it is missing.
  function openhabRefusedHint(st) {
    return st.api_token_configured ? 'api_token refused' : 'needs api_token';
  }

  function statRow(name, value, fraction) {
    const row = document.createElement('div');
    row.className = 'bar-row';
    const label = document.createElement('div');
    label.className = 'bar-label';
    const nameEl = document.createElement('span');
    nameEl.className = 'bar-name';
    nameEl.textContent = name;
    const valueEl = document.createElement('span');
    valueEl.className = 'bar-pct';
    valueEl.textContent = value;
    label.append(nameEl, valueEl);
    row.appendChild(label);
    if (fraction !== undefined) {
      const track = document.createElement('div');
      track.className = 'bar-track';
      const fill = document.createElement('div');
      fill.className = 'bar-fill';
      fill.style.width = Math.min(Math.max(fraction * 100, 0), 100).toFixed(1) + '%';
      track.appendChild(fill);
      row.appendChild(track);
    }
    return row;
  }

  function openhabStateText(st) {
    let text;
    if (st.state === 'installed_not_running') {
      text = 'Not running';
    } else if (st.state === 'running_unreachable') {
      text = 'Not reachable';
    } else if (Number.isFinite(st.start_level) && st.start_level < 100) {
      text = 'Starting (start level ' + st.start_level + ')';
    } else {
      text = 'Running · ' + (st.version || 'n/a');
    }
    // openHAB refusing the root call itself (a wrong token) says why it is
    // not reachable.
    if ((st.refused || []).includes('root')) text += ' · ' + openhabRefusedHint(st);
    return text;
  }

  // The names of the Things that are not ONLINE sit behind a toggle that is
  // closed by default; the choice is kept per browser.
  const OPENHAB_THINGS_KEY = 'pimonitor-openhab-things';
  let openhabThingsOpen = false;
  try {
    openhabThingsOpen = localStorage.getItem(OPENHAB_THINGS_KEY) === 'open';
  } catch {
    // Blocked storage: the toggle starts closed.
  }

  function openhabThingsToggle(notOnline) {
    const details = document.createElement('details');
    details.className = 'openhab-things';
    details.open = openhabThingsOpen;
    const summary = document.createElement('summary');
    summary.textContent = 'Things offline: ' + notOnline.length;
    details.appendChild(summary);
    notOnline.forEach(t => {
      const item = document.createElement('div');
      item.className = 'openhab-thing';
      item.textContent = t.label || t.uid;
      details.appendChild(item);
    });
    details.addEventListener('toggle', () => {
      openhabThingsOpen = details.open;
      try {
        if (openhabThingsOpen) {
          localStorage.setItem(OPENHAB_THINGS_KEY, 'open');
        } else {
          localStorage.removeItem(OPENHAB_THINGS_KEY);
        }
      } catch (e) {
        console.warn('failed to persist the openHAB Things toggle', e);
      }
    });
    return details;
  }

  // openhabHeapRow builds the JVM heap row; the bar fills only when both
  // sizes are finite numbers.
  function openhabHeapRow(st) {
    if (st.jvm && st.jvm.heap_total_bytes > 0) {
      const used = st.jvm.heap_used_bytes;
      const total = st.jvm.heap_total_bytes;
      const fraction = Number.isFinite(used) && Number.isFinite(total) ? used / total : 0;
      return statRow('JVM heap', fmtBytes(used) + ' / ' + fmtBytes(total), fraction);
    }
    return statRow('JVM heap', openhabMissing(st, 'systeminfo'));
  }

  function openhabThingsText(things) {
    const parts = [];
    const counts = things.by_status || {};
    const shown = k => Number.isFinite(counts[k]) && counts[k] > 0;
    if (shown('ONLINE')) parts.push(counts.ONLINE + ' ONLINE');
    Object.keys(counts).filter(k => k !== 'ONLINE' && shown(k)).sort((a, b) => a.localeCompare(b))
      .forEach(k => parts.push(counts[k] + ' ' + k));
    return parts.length ? parts.join(' · ') : '0 Things';
  }

  // The lines of the memory chart: RSS first, then heap used; a line exists
  // only with two points, so that the legend names only what is drawn.
  function openhabChartLines(hist) {
    const lines = [];
    ['openhab_rss_bytes', 'openhab_heap_used_bytes'].forEach(key => {
      const points = (hist?.[key] || [])
        .map(p => ({ t: pointTime(p), v: p.v }))
        .filter(p => Number.isFinite(p.t));
      if (points.length >= 2) lines.push({ key, points });
    });
    return lines;
  }

  // What the card's label and legend show of the chart: the line keys and the
  // largest value. Empty without a chart.
  function openhabChartSignature(hist) {
    const lines = openhabChartLines(hist);
    if (!lines.length) return '';
    const largest = valueRange(lines.flatMap(line => line.points.map(p => p.v))).hi;
    return lines.map(line => line.key).join(',') + ':' + largest;
  }

  // Draws the memory chart into the card's canvas, if the card has one: points
  // by time from the oldest to the newest, a break where two neighbors are
  // more than 1.5 poll intervals apart, a marker at each restart in range.
  function drawOpenHABChart(hist) {
    const canvas = document.querySelector('#openhab-body .openhab-chart');
    const lines = openhabChartLines(hist);
    if (!canvas || !lines.length) return;
    const times = lines.flatMap(line => line.points.map(p => p.t));
    const { lo: from, hi: to } = valueRange(times);
    const intervalSeconds = Math.max(1, latestOpenHAB?.poll_interval_seconds || 60);
    const markers = (hist?.openhab_restarts || []).map(pointTime).filter(t => t >= from && t <= to);
    const colors = { 'openhab_rss_bytes': '--accent', 'openhab_heap_used_bytes': '--muted' };
    drawTimeChart(canvas, lines.map(line => ({
      points: line.points,
      color: themeColor(colors[line.key], canvas),
    })), {
      from, to,
      gapMs: 1.5 * intervalSeconds * 1000,
      markers,
      markerColor: themeColor('--warn'),
    });
  }

  // Every openHAB-supplied text goes in through textContent.
  function renderOpenHAB(st) {
    applyOpenHABVisibility();
    if (st.state === 'not_installed' || st.state === 'pending') return;
    const card = document.getElementById('card-openhab');
    const body = document.getElementById('openhab-body');
    const notOnline = objectItems(st.things?.not_online);
    const warn = st.state === 'installed_not_running' || st.state === 'running_unreachable' || notOnline.length > 0;
    card.classList.toggle('card-warn', warn);

    const stateLine = document.createElement('div');
    stateLine.className = 'text-tile-value' + (warn ? ' metric-warn' : '');
    stateLine.textContent = openhabStateText(st);

    const rows = [];
    let memory = 'n/a';
    if (st.process) {
      memory = fmtBytes(st.process.rss_bytes);
      if (st.process.rss_percent_of_ram !== undefined) {
        memory += ' (' + numberOrDash(st.process.rss_percent_of_ram, 1) + ' % of RAM)';
      }
    }
    const memoryRow = statRow('Process memory', memory);
    memoryRow.dataset.alertMetric = 'openhab_rss_percent';
    rows.push(
      memoryRow,
      openhabHeapRow(st),
      statRow('Uptime', st.uptime_seconds !== undefined ? fmtUptime(st.uptime_seconds) : openhabMissing(st, 'systeminfo')),
      statRow('Items', st.items_count !== undefined ? numberOrDash(st.items_count, 0) : openhabMissing(st, 'items')),
      statRow('Add-ons', st.addons_installed !== undefined ? numberOrDash(st.addons_installed, 0) : openhabMissing(st, 'addons')),
      statRow('Things', st.things ? openhabThingsText(st.things) : openhabMissing(st, 'things')));

    const lines = openhabChartLines(latestHistory);
    const chart = [];
    if (lines.length) {
      // The block: the largest value shown, the canvas (drawn by
      // drawOpenHABChart below) and a legend of the lines drawn.
      const largest = valueRange(lines.flatMap(line => line.points.map(p => p.v))).hi;
      const block = document.createElement('div');
      block.className = 'openhab-history';
      const canvas = document.createElement('canvas');
      canvas.className = 'openhab-chart';
      const legend = document.createElement('div');
      legend.className = 'openhab-legend';
      lines.forEach(line => {
        const entry = document.createElement('span');
        const swatch = document.createElement('span');
        swatch.className = 'legend-swatch ' + (line.key === 'openhab_rss_bytes' ? 'legend-rss' : 'legend-heap');
        entry.append(swatch, line.key === 'openhab_rss_bytes' ? 'RSS' : 'Heap used');
        legend.appendChild(entry);
      });
      block.append(statRow('Memory history', fmtBytes(largest)), canvas, legend);
      chart.push(block);
    }
    const extra = notOnline.length ? [openhabThingsToggle(notOnline)] : [];
    body.replaceChildren(stateLine, ...rows, ...chart, ...extra);
    if (chart.length) drawOpenHABChart(latestHistory);
    applyOpenHABAlertLevels();
  }

  // fmtRuntime formats a runtime in seconds for the UPS card.
  function fmtRuntime(seconds) {
    if (!Number.isFinite(seconds) || seconds < 0) return '–';
    const s = Math.floor(seconds);
    if (s < 60) return s + ' s';
    const m = Math.floor(s / 60);
    if (m < 60) return m + ' min';
    return Math.floor(m / 60) + ' h ' + (m % 60) + ' min';
  }

  // upsStatusInfo derives the status line text and level ('ok', 'warn' or
  // 'crit') from the status flags.
  function upsStatusInfo(flagList) {
    const flags = Array.isArray(flagList) ? flagList : [];
    const has = f => flags.includes(f);
    let label = 'Unknown';
    if (has('LB') && !has('OL')) label = 'Low Battery';
    else if (has('OB')) label = 'On Battery';
    else if (has('OL')) label = 'On Line';
    let level = 'ok';
    if (label === 'Low Battery' || has('FSD')) {
      level = 'crit';
    } else if (label === 'On Battery' || label === 'Unknown' ||
        ['LB', 'RB', 'OVER', 'BYPASS', 'OFF', 'ALARM'].some(has)) {
      level = 'warn';
    }
    return { text: flags.length ? label + ' (' + flags.join(' ') + ')' : label, level };
  }

  // upsPercentText formats a whole-number percentage, or a dash when absent.
  function upsPercentText(v) {
    return Number.isFinite(v) ? Math.round(v) + ' %' : '–';
  }

  // upsAtOrBelow reports whether value is a number at or below a threshold
  // upsd reported; an absent threshold never applies.
  function upsAtOrBelow(value, threshold) {
    return Number.isFinite(value) && Number.isFinite(threshold) && value <= threshold;
  }

  function upsRow(name, text, level, fraction) {
    const row = statRow(name, text, fraction);
    if (level !== 'ok') {
      const cls = 'metric-' + level;
      row.querySelector('.bar-pct').classList.add(cls);
      row.querySelector('.bar-fill')?.classList.add(cls);
    }
    return row;
  }

  // upsOkRows builds the battery, runtime and load rows of a reachable UPS,
  // coloured by the thresholds the device reports.
  function upsOkRows(ups) {
    const charge = ups.battery_charge_percent;
    let chargeLevel = 'ok';
    if (upsAtOrBelow(charge, ups.battery_charge_low_percent)) chargeLevel = 'crit';
    else if (upsAtOrBelow(charge, ups.battery_charge_warning_percent)) chargeLevel = 'warn';
    const runtime = ups.battery_runtime_seconds;
    const runtimeLevel = upsAtOrBelow(runtime, ups.battery_runtime_low_seconds) ? 'crit' : 'ok';
    const load = ups.load_percent;
    return [
      upsRow('Battery', upsPercentText(charge), chargeLevel, Number.isFinite(charge) ? charge / 100 : 0),
      upsRow('Runtime', fmtRuntime(runtime), runtimeLevel),
      upsRow('Load', upsPercentText(load), 'ok', Number.isFinite(load) ? load / 100 : 0),
    ];
  }

  // renderUPS renders the UPS card from the "ups" object of the metrics;
  // every upsd-supplied text goes in through textContent.
  function renderUPS(ups) {
    latestUPS = ups || null;
    applyUPSVisibility();
    const state = latestUPS?.state;
    if (state !== 'ok' && state !== 'unreachable' && state !== 'error') return;
    const card = document.getElementById('card-ups');
    const body = document.getElementById('ups-body');
    if (!card || !body) return;

    let statusText;
    let level;
    const rows = [];
    if (state === 'ok') {
      const info = upsStatusInfo(latestUPS.status_flags);
      statusText = info.text;
      level = info.level;
      rows.push(...upsOkRows(latestUPS));
    } else {
      statusText = state === 'unreachable' ? 'Not reachable' : 'Error: ' + (latestUPS.error || '');
      level = 'warn';
    }
    card.classList.toggle('card-warn', level !== 'ok');
    const line = document.createElement('div');
    line.className = 'text-tile-value' + (level === 'ok' ? '' : ' metric-' + level);
    line.textContent = statusText;
    body.replaceChildren(line, ...rows);
  }

  // The openHAB poll has its own cadence: the interval the server reports
  // (at least 60 s), the metrics interval while the first poll is pending.
  function openhabIntervalMs() {
    if (latestOpenHAB?.state === 'pending') {
      return Math.max(1, config.poll_interval_seconds) * 1000;
    }
    return Math.max(60, latestOpenHAB?.poll_interval_seconds || 60) * 1000;
  }

  // In-flight guards: setInterval fires on a fixed schedule regardless of
  // whether the previous request finished. Without these, a slow response
  // (loaded Pi, flaky Wi-Fi) lets requests pile up, each adding load to an
  // already-struggling server, with no guarantee responses arrive in order.
  let metricsInFlight = false;
  let historyInFlight = false;
  let alertsInFlight = false;
  let openhabInFlight = false;
  // Set by a 404 (openhab.enabled is false): no more polls until a reload.
  let openhabDisabled = false;

  async function pollMetrics() {
    if (metricsInFlight) return;
    metricsInFlight = true;
    try {
      const snap = await fetchJSON('/api/v1/metrics');
      renderMetrics(snap);
      setPollState('ok', 'Last updated ' + new Date(snap.timestamp).toLocaleTimeString());
    } catch (e) {
      console.error('failed to fetch metrics', e);
      if (e.status === 401) {
        // An api_key is configured and we have no (valid) key: ask for one
        // instead of pretending the server is unreachable. Also covers a key
        // rotated server-side while the dashboard is open.
        openAPIKeyModal();
      } else {
        setPollState('error', 'Connection error');
      }
    } finally {
      metricsInFlight = false;
    }
  }

  async function pollAlerts() {
    if (alertsInFlight) return;
    alertsInFlight = true;
    try {
      const report = await fetchJSON('/api/v1/alerts');
      renderAlerts(report);
    } catch (e) {
      console.error('failed to fetch alerts', e);
      // Leave the existing badges/banner as they are on a transient
      // failure — a fetch error is not the same as the server reporting
      // the condition cleared, so don't guess.
      if (e.status === 401) {
        openAPIKeyModal();
      }
    } finally {
      alertsInFlight = false;
    }
  }

  async function pollHistory() {
    if (historyInFlight) return;
    historyInFlight = true;
    try {
      const incremental = historySince !== null && latestHistory !== null
        && historyPollsSinceResync < HISTORY_RESYNC_EVERY_POLLS;
      let hist = await fetchJSON(historyPath(incremental ? historySince : null));
      let resynced = !incremental;
      if (incremental) {
        const merged = mergeHistory(latestHistory, hist);
        if (merged) {
          hist = merged;
        } else {
          // The delta didn't line up with what we hold: throw the local
          // window away and start again from the server's.
          hist = await fetchJSON(historyPath(null));
          resynced = true;
        }
      }
      historyPollsSinceResync = resynced ? 0 : historyPollsSinceResync + 1;
      renderHistory(hist);
    } catch (e) {
      console.error('failed to fetch history', e);
      // Whatever failed, the local window may now be missing points (and a
      // rejected ?since= would keep failing): fetch everything next time.
      historySince = null;
    } finally {
      historyInFlight = false;
    }
  }

  async function pollOpenHAB() {
    if (openhabInFlight) return;
    if (openhabDisabled) return;
    openhabInFlight = true;
    try {
      latestOpenHAB = await fetchJSON('/api/v1/openhab');
      renderOpenHAB(latestOpenHAB);
    } catch (e) {
      if (e.status === 404) {
        openhabDisabled = true;
        latestOpenHAB = null;
        applyOpenHABVisibility();
      } else if (e.status === 401) {
        openAPIKeyModal();
      } else {
        // Leave the card as it is: a failed fetch says nothing about openHAB.
        console.error('failed to fetch openHAB status', e);
      }
    } finally {
      openhabInFlight = false;
      scheduleOpenHAB();
    }
  }

  // One timeout at a time, re-armed after every poll so the interval can
  // follow the state; nothing is armed while the tab is hidden.
  function scheduleOpenHAB() {
    if (openhabTimer) clearTimeout(openhabTimer);
    openhabTimer = null;
    if (document.hidden || openhabDisabled) return;
    openhabTimer = setTimeout(pollOpenHAB, openhabIntervalMs());
  }

  let metricsTimer = null;
  let historyTimer = null;
  let alertsTimer = null;
  let openhabTimer = null;
  let initialLoadStarted = false;

  function startPolling() {
    if (metricsTimer) clearInterval(metricsTimer);
    if (historyTimer) clearInterval(historyTimer);
    if (alertsTimer) clearInterval(alertsTimer);
    const intervalMs = Math.max(1, config.poll_interval_seconds) * 1000;
    metricsTimer = setInterval(pollMetrics, intervalMs);
    historyTimer = setInterval(pollHistory, Math.max(intervalMs, 60000));
    // Same cadence as pollMetrics: alert states should track the dashboard
    // as promptly as the metrics that drive them.
    alertsTimer = setInterval(pollAlerts, intervalMs);
  }

  // Polling is suspended while the tab is hidden: nobody is looking at the
  // data, and every poll costs the Pi a full metrics snapshot (and, once a
  // minute, a full history serialisation). Browsers only throttle background
  // timers to ~1/min rather than stopping them, so a forgotten tab would
  // otherwise poll the device indefinitely.
  function stopPolling() {
    if (metricsTimer) { clearInterval(metricsTimer); metricsTimer = null; }
    if (historyTimer) { clearInterval(historyTimer); historyTimer = null; }
    if (alertsTimer) { clearInterval(alertsTimer); alertsTimer = null; }
    if (openhabTimer) { clearTimeout(openhabTimer); openhabTimer = null; }
  }

  function wireVisibilityPolling() {
    document.addEventListener('visibilitychange', () => {
      if (document.hidden) {
        stopPolling();
        return;
      }
      // A page that was loaded hidden has not run its initial load yet: run
      // it now instead of the refresh below, never both.
      if (!initialLoadStarted) {
        initialLoad().catch((e) => console.error('failed to initialise dashboard', e));
        return;
      }
      // Refresh immediately on return so the user never looks at a stale
      // card while waiting for the first interval to elapse. The three
      // refreshes are independent and handle their own fetch errors, so they
      // are fired concurrently and deliberately not awaited.
      void pollMetrics();
      void pollHistory();
      void pollAlerts();
      void pollOpenHAB();
      startPolling();
    });
  }

  // Initial load, re-run after an API key is accepted (the first attempt may
  // have fallen back to default config values on 401, and the poll cadence
  // may change once the real config is readable).
  async function reloadAll() {
    await loadConfig();
    renderVersion();
    await pollMetrics();
    await pollHistory();
    await pollAlerts();
    openhabDisabled = false;
    await pollOpenHAB();
    // A hide during the load stopped the timers; do not re-arm them while
    // hidden (the show handler does it).
    if (!document.hidden) startPolling();
  }

  // First load of the dashboard, run once per page: from main when the page
  // loads visible, else from the first show. The flag is set before the first
  // request so a second show during the load refreshes instead of loading again.
  async function initialLoad() {
    initialLoadStarted = true;
    await reloadAll();
  }

  async function main() {
    wireThemeToggle();
    wireUpdatesModal();
    wireDetailModal();
    wireAPIKeyModal();
    wireLayoutModal();
    wireVisibilityPolling();
    applyLayout();
    if (!document.hidden) await initialLoad();
  }

  main().catch((e) => console.error('failed to initialise dashboard', e));
})();
