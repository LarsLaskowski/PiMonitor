package web

import (
	"fmt"
	"strings"
	"testing"
)

// TestIndexHTML_HasAlertBanner guards issue #11: a header banner reflecting
// GET /api/v1/alerts must exist, hidden by default, and be announced to
// assistive tech since it can appear without any user interaction.
func TestIndexHTML_HasAlertBanner(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	html := string(data)

	if !strings.Contains(html, `id="alert-banner"`) {
		t.Error(`index.html: expected an element with id="alert-banner"`)
	}
	if !strings.Contains(html, `class="alert-banner hidden"`) {
		t.Error(`index.html: expected #alert-banner to start hidden (no active alert on first paint)`)
	}
	if !strings.Contains(html, `id="alert-banner-text"`) {
		t.Error(`index.html: expected an id="alert-banner-text" element inside the banner for its message`)
	}
	if !strings.Contains(html, `role="alert"`) || !strings.Contains(html, `aria-live="polite"`) {
		t.Error(`index.html: expected #alert-banner to be announced via role="alert" aria-live="polite"`)
	}
}

// TestIndexHTML_HasPerCardAlertBadges guards issue #11's per-card badge
// requirement: each card whose metric the alert engine evaluates (cpu,
// temperature, memory+swap, disk) needs a badge element, hidden by default.
func TestIndexHTML_HasPerCardAlertBadges(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	html := string(data)

	for _, id := range []string{"badge-cpu", "badge-temperature", "badge-memory", "badge-disks"} {
		want := `class="alert-badge hidden" id="` + id + `"`
		if !strings.Contains(html, want) {
			t.Errorf("index.html: expected %q (hidden by default)", want)
		}
	}
}

// TestAppJS_PollsAlerts guards issue #11: the dashboard must poll
// GET /api/v1/alerts on the same cadence/lifecycle as the other pollers
// (in-flight guarded, started/stopped with the rest, refreshed immediately
// on visibility return, and fetched as part of the initial load).
func TestAppJS_PollsAlerts(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	if !strings.Contains(js, "fetchJSON('/api/v1/alerts')") {
		t.Error("app.js: expected pollAlerts to fetch /api/v1/alerts via fetchJSON")
	}

	start := strings.Index(js, "async function pollAlerts(")
	if start == -1 {
		t.Fatal("app.js: expected an async function pollAlerts")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function pollAlerts")
	}
	body := js[start : start+end]
	if !strings.Contains(body, "alertsInFlight") {
		t.Error("app.js: pollAlerts should check/set an in-flight guard flag before awaiting its fetch")
	}
	if !strings.Contains(body, "finally") {
		t.Error("app.js: pollAlerts should reset its in-flight guard flag in a finally block")
	}
	if !strings.Contains(body, "renderAlerts(") {
		t.Error("app.js: pollAlerts should call renderAlerts with the fetched report")
	}

	for _, wireSite := range []string{"startPolling", "stopPolling", "wireVisibilityPolling", "reloadAll"} {
		fnStart := strings.Index(js, "function "+wireSite+"(")
		if fnStart == -1 {
			t.Fatalf("app.js: expected a function %s", wireSite)
		}
		fnEnd := strings.Index(js[fnStart:], "\n  }\n")
		if fnEnd == -1 {
			t.Fatalf("app.js: could not find end of function %s", wireSite)
		}
		body := js[fnStart : fnStart+fnEnd]
		if !strings.Contains(body, "pollAlerts") && !strings.Contains(body, "alertsTimer") {
			t.Errorf("app.js: expected %s to reference alerts polling (pollAlerts/alertsTimer)", wireSite)
		}
	}
}

// TestAppJS_RenderAlertsSkipsOKStates guards the "clearing the condition
// removes it" acceptance criterion from issue #11: computeAlertLevels (the
// level-derivation helper renderAlerts calls) must skip "ok" states when
// computing badge/banner levels, so a metric that returns to ok simply has
// nothing recorded for it and its badge/banner disappears on the very next
// render rather than needing separate clear-out logic that could fall out
// of sync. The derivation lives in its own function, split out of
// renderAlerts to keep cognitive complexity down (see
// TestAppJS_AlertsAccessibleToAssistiveTech's sibling for the split's other
// half).
func TestAppJS_RenderAlertsSkipsOKStates(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	if !strings.Contains(js, "renderAlerts(report) {") || !strings.Contains(js, "computeAlertLevels(report)") {
		t.Fatal("app.js: expected renderAlerts to delegate level computation to computeAlertLevels")
	}

	start := strings.Index(js, "function computeAlertLevels(")
	if start == -1 {
		t.Fatal("app.js: expected a function computeAlertLevels")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function computeAlertLevels")
	}
	body := js[start : start+end]

	skip := strings.Index(body, "st.level === 'ok'")
	if skip == -1 {
		t.Fatal("app.js: expected computeAlertLevels to skip states at level 'ok' for the banner's metricLevels")
	}
	// The skip guards metricLevels (banner, openHAB highlight) only: the
	// badges record ok too, for the OK marker (issue #224).
	if assign := strings.Index(body, "metricLevels[st.metric] = "); assign == -1 || assign < skip {
		t.Error("app.js: expected the 'ok' skip of computeAlertLevels to come before the metricLevels assignment")
	}
	if badge := strings.Index(body, "badgeLevels[id] = "); badge == -1 {
		t.Error("app.js: expected computeAlertLevels to record badgeLevels")
	} else if badge > skip && strings.Contains(body[skip:badge], "continue;") && !strings.Contains(body[skip:badge], "badgeLevels") {
		t.Error("app.js: expected the 'ok' skip not to prevent badgeLevels from recording ok states")
	}
	if !strings.Contains(body, "report?.enabled") && !strings.Contains(body, "report.enabled") {
		t.Error("app.js: expected computeAlertLevels to check report.enabled (alerting disabled server-side means no badges/banner)")
	}
	if !strings.Contains(js, "renderAlertBanner(") {
		t.Error("app.js: expected a renderAlertBanner helper called from renderAlerts")
	}
}

// TestAppJS_AlertsAccessibleToAssistiveTech guards two a11y defects caught in
// review: (1) a clickable card's accessible name comes entirely from its
// button's aria-label, which otherwise silently swallows the badge span's
// own text, so the alert level must be folded into that label; (2) the
// banner is a live region that must be unhidden before its text changes —
// mutating textContent while the element is still display:none is not
// announced by screen readers.
func TestAppJS_AlertsAccessibleToAssistiveTech(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	if !strings.Contains(js, "updateBadgeAccessibleLabel(") {
		t.Error("app.js: expected renderAlerts to update each badge's card button aria-label, not just the badge span's own (otherwise invisible to assistive tech) text")
	}
	if !strings.Contains(js, "closest('button[aria-label]')") {
		t.Error(`app.js: expected updateBadgeAccessibleLabel to find the badge's ancestor button via closest('button[aria-label]')`)
	}

	start := strings.Index(js, "function renderAlertBanner(")
	if start == -1 {
		t.Fatal("app.js: expected a function renderAlertBanner")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function renderAlertBanner")
	}
	body := js[start : start+end]
	// LastIndex on textIdx: the textContent assignment also appears (in the
	// same relative order) on the empty-banner early-return branch above, so
	// take the last occurrence to land on the non-empty path checked here.
	classIdx := strings.LastIndex(body, "banner.className = 'alert-banner metric-'")
	textIdx := strings.LastIndex(body, "textEl.textContent =")
	if classIdx == -1 || textIdx == -1 {
		t.Fatal("app.js: expected renderAlertBanner to both unhide the banner and set its text on the non-empty path")
	}
	if classIdx > textIdx {
		t.Error("app.js: renderAlertBanner must remove the 'hidden' class before setting textContent, or the live region's content change is not announced while still display:none")
	}
}

// TestStyleCSS_AlertStylesReuseWarnCritVariables guards the issue's stated
// reuse point: the alert banner and per-card badges must reuse the existing
// --warn/--crit custom properties rather than introducing new colors.
func TestStyleCSS_AlertStylesReuseWarnCritVariables(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/style.css")
	if err != nil {
		t.Fatalf("read style.css: %v", err)
	}
	css := string(data)

	for _, selector := range []string{".alert-banner.metric-warn", ".alert-banner.metric-crit", ".alert-badge.metric-warn", ".alert-badge.metric-crit"} {
		if !strings.Contains(css, selector) {
			t.Errorf("style.css: expected a %q rule", selector)
		}
	}
	if !strings.Contains(css, "var(--warn)") || !strings.Contains(css, "var(--crit)") {
		t.Error("style.css: expected the alert styles to reuse var(--warn)/var(--crit) rather than hardcoded colors")
	}
}

// The guards of the openHAB alert badge and highlight (issue #184, AC10)
// scan the committed assets.

func TestIndexHTML_OpenHABAlertBadge_AC10(t *testing.T) {
	html := readAsset(t, "index.html")

	start := strings.Index(html, `id="card-openhab"`)
	if start < 0 {
		t.Fatal(`index.html: expected the openHAB card id="card-openhab"`)
	}
	rest := html[start:]
	h2 := rest[strings.Index(rest, "<h2>"):strings.Index(rest, "</h2>")]
	want := `<span class="alert-badge hidden" id="badge-openhab"></span>`
	if !strings.Contains(h2, want) {
		t.Errorf("index.html: expected %q (hidden by default) in the openHAB card's h2, got %q", want, h2)
	}
}

func TestAppJS_OpenHABAlertBadge_AC10(t *testing.T) {
	js := readAsset(t, "app.js")
	start := strings.Index(js, "const ALERT_BADGE_IDS = {")
	if start < 0 {
		t.Fatal("app.js: expected ALERT_BADGE_IDS")
	}
	ids := js[start : start+strings.Index(js[start:], "};")]

	for _, metric := range []string{"openhab_down", "openhab_rss_percent", "openhab_things_offline"} {
		if !strings.Contains(ids, metric+": ['badge-openhab']") {
			t.Errorf("app.js: expected ALERT_BADGE_IDS to map %s to ['badge-openhab']", metric)
		}
	}
}

func TestAppJS_OpenHABAlertHighlight_AC10(t *testing.T) {
	js := readAsset(t, "app.js")
	apply := jsFunctionBody(js, "function applyOpenHABAlertLevels(")

	checkAssetParts(t, []assetCheck{
		{"applyOpenHABAlertLevels", apply, []string{
			"openhab_rss_percent", "openhab_things_offline", "'metric-warn'", "'metric-crit'",
			"classList.remove", "summary",
		}},
		{"renderAlerts", jsFunctionBody(js, "function renderAlerts("), []string{"applyOpenHABAlertLevels("}},
		{"renderOpenHAB", jsFunctionBody(js, "function renderOpenHAB("), []string{
			"applyOpenHABAlertLevels(",
			// The card's immediate warning stays beside the debounced badge.
			"card.classList.toggle('card-warn', warn)",
			"st.state === 'installed_not_running' || st.state === 'running_unreachable' || notOnline.length > 0",
		}},
	})
}

// Thing data is untrusted: the highlight only toggles fixed classes and never
// reads or renders a Thing string, and the alerts code adds no innerHTML.
func TestAppJS_OpenHABAlertHighlightRendersNoThingText_AC10(t *testing.T) {
	js := readAsset(t, "app.js")
	apply := jsFunctionBody(js, "function applyOpenHABAlertLevels(")
	if apply == "" {
		t.Fatal("app.js: expected a function applyOpenHABAlertLevels")
	}

	checkAssetPartsAbsent(t, []assetCheck{
		{"applyOpenHABAlertLevels", apply, []string{
			"innerHTML", "textContent", "insertAdjacentHTML", ".label", ".uid", ".things", "status_detail", "createElement",
		}},
	})
}

// alertsRawBody encodes an alerts report whose states are the given JSON.
func alertsRawBody(states string) string {
	return fmt.Sprintf(`{"enabled":true,"states":%s,"events":[]}`, states)
}

// alertState is what the page shows of one badge and the banner.
type alertState struct {
	Class, Text string
}

const alertViewJS = `(() => {
  const view = el => ({ Class: el.className, Text: el.textContent });
  return {
    cpu: view(document.getElementById('badge-cpu')),
    temperature: view(document.getElementById('badge-temperature')),
    banner: { Class: document.getElementById('alert-banner').className, Text: document.getElementById('alert-banner-text').textContent },
  };
})()`

// alertViewOf reads the badges of CPU and temperature and the banner.
func alertViewOf(t *testing.T, p *dashPage) map[string]alertState {
	t.Helper()
	return evalJS[map[string]alertState](t, p, alertViewJS)
}

const (
	alertCPUWarn = `{"metric":"cpu","level":"warn","value":80,"since":"2024-01-01T00:00:00Z"}`
	alertCPUCrit = `{"metric":"cpu","level":"crit","value":99,"since":"2024-01-01T00:00:00Z"}`
	alertTempWrn = `{"metric":"temperature","level":"warn","value":70,"since":"2024-01-01T00:00:00Z"}`
)

// requireAlertShown fails unless the element has the class and the text.
func requireAlertShown(t *testing.T, what string, got alertState, class, text string) {
	t.Helper()
	if !strings.Contains(" "+got.Class+" ", " "+class+" ") || got.Text != text {
		t.Errorf("%s = class %q text %q, want class %q and text %q", what, got.Class, got.Text, class, text)
	}
}

// requireAlertCleared fails unless the element is hidden with no text.
func requireAlertCleared(t *testing.T, what string, got alertState) {
	t.Helper()
	requireAlertShown(t, what, got, "hidden", "")
}

// TestBrowser_AlertStatesMalformed polls an alerts report whose states hold
// elements that are not objects, or are not an array (#356 AC2). The smallest
// production change: computeAlertLevels loops objectItems(report.states), a
// helper that keeps only the elements that are objects of an array and returns
// an empty list otherwise, in place of `report.states || []`.
func TestBrowser_AlertStatesMalformed(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	p.idle(t)

	t.Run("AC2 null and one state", func(t *testing.T) {
		p.report(t, alertsRawBody(`[]`))
		p.report(t, alertsRawBody(`[null, `+alertCPUWarn+`]`))
		v := alertViewOf(t, p)
		requireAlertShown(t, "#badge-cpu", v["cpu"], "metric-warn", "warn")
		requireAlertShown(t, "#alert-banner-text", v["banner"], "alert-banner", "CPU warn")
	})

	t.Run("AC2 mixed", func(t *testing.T) {
		p.report(t, alertsRawBody(`[]`))
		p.report(t, alertsRawBody(`[null, "x", 5, true, [], `+alertCPUCrit+`, `+alertTempWrn+`]`))
		v := alertViewOf(t, p)
		requireAlertShown(t, "#badge-cpu", v["cpu"], "metric-crit", "crit")
		requireAlertShown(t, "#badge-temperature", v["temperature"], "metric-warn", "warn")
		requireAlertShown(t, "#alert-banner", v["banner"], "metric-crit", "CPU crit, Temperature warn")
	})

	nonArrays := []struct{ name, states string }{
		{"object", `{}`}, {"number", `5`}, {"true", `true`},
		{"object with length", `{"length":1}`}, {"string", `"abc"`},
	}
	for _, c := range nonArrays {
		t.Run("AC2 "+c.name, func(t *testing.T) {
			p.report(t, alertsRawBody(`[`+alertCPUWarn+`]`))
			p.report(t, alertsRawBody(c.states))
			v := alertViewOf(t, p)
			requireAlertCleared(t, "#badge-cpu", v["cpu"])
			requireAlertCleared(t, "#alert-banner", v["banner"])
		})
	}
}

// inheritedNames are names Object.prototype provides to every plain object.
var inheritedNames = []string{"constructor", "__proto__", "toString", "hasOwnProperty"}

// inheritedState is an alert state of the metric name at the level.
func inheritedState(name, level string) string {
	return fmt.Sprintf(`{"metric":%q,"level":%q,"value":1,"since":"2024-01-01T00:00:00Z"}`, name, level)
}

// TestBrowser_AlertStatesInheritedMetricNames polls alert states whose metric
// is a name every object inherits (#358 AC1, AC2). The smallest production
// change: computeAlertLevels reads ALERT_BADGE_IDS and renderAlertBanner reads
// ALERT_METRIC_LABELS through an own-property lookup (Object.hasOwn), and
// computeAlertLevels builds metricLevels with Object.create(null).
func TestBrowser_AlertStatesInheritedMetricNames(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	p.idle(t)

	for _, name := range inheritedNames {
		t.Run("AC1 "+name+" badges", func(t *testing.T) {
			p.report(t, alertsRawBody(`[]`))
			p.report(t, alertsRawBody(`[`+inheritedState(name, "warn")+`, `+alertCPUCrit+`]`))
			v := alertViewOf(t, p)
			requireAlertShown(t, "#badge-cpu", v["cpu"], "metric-crit", "crit")

			p.report(t, alertsRawBody(`[`+alertCPUWarn+`]`))
			p.report(t, alertsRawBody(`[`+inheritedState(name, "crit")+`]`))
			v = alertViewOf(t, p)
			requireAlertCleared(t, "#badge-cpu", v["cpu"])
		})

		t.Run("AC2 "+name+" banner", func(t *testing.T) {
			p.report(t, alertsRawBody(`[]`))
			p.report(t, alertsRawBody(`[`+inheritedState(name, "warn")+`, `+alertCPUCrit+`]`))
			v := alertViewOf(t, p)
			requireAlertShown(t, "#alert-banner", v["banner"], "metric-crit", "CPU crit, "+name+" warn")

			p.report(t, alertsRawBody(`[`+inheritedState(name, "crit")+`]`))
			v = alertViewOf(t, p)
			requireAlertShown(t, "#alert-banner", v["banner"], "metric-crit", name+" crit")
		})
	}
}
