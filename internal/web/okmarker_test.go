package web

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The tests of the OK marker on the alert-capable cards (issue #224,
// specs/feature-224-console-ok-marker-scale-line). The marker is the "ok"
// rendering of the card's alert badge: class metric-ok, text OK,
// aria-hidden="true", shown by CSS in Console and Console Color only.

const (
	themeClear   = "clear"
	themeConsole = "console"
	themeBerry   = "berry"
	themeColor   = "console-color"

	alertsPollDelay = 5000
)

var (
	markerThemes   = []string{themeClear, themeConsole, themeBerry, themeColor}
	consoleThemes  = []string{themeConsole, themeColor}
	markerBadgeIDs = []string{"badge-cpu", "badge-temperature", "badge-memory", "badge-disks", "badge-openhab"}
	// markerHeadings are the selectors of the five marker cards' headings: a
	// button for the clickable cards, the plain h2 for Filesystems and openHAB.
	markerHeadings = []string{"#card-cpu .card-header-btn", "#card-temperature .card-header-btn", "#card-memory .card-header-btn", "#card-disks h2", "#card-openhab h2"}
	okWordRE       = regexp.MustCompile(`(?i)\bok\b`)
)

// alertSt is one state of an alerts report.
type alertSt struct {
	Metric   string  `json:"metric"`
	Resource string  `json:"resource,omitempty"`
	Level    string  `json:"level"`
	Value    float64 `json:"value"`
	Since    string  `json:"since"`
}

// alertsBody encodes an alerts report.
func alertsBody(t *testing.T, enabled bool, states ...alertSt) string {
	t.Helper()
	if states == nil {
		states = []alertSt{}
	}
	for i := range states {
		states[i].Since = "2024-01-01T00:00:00Z"
	}
	data, err := json.Marshal(map[string]any{"enabled": enabled, "states": states, "events": []any{}})
	if err != nil {
		t.Fatalf("encode report: %v", err)
	}
	return string(data)
}

// allOKStates is a report with every state of the five marker cards at ok.
func allOKStates() []alertSt {
	return []alertSt{
		{Metric: "cpu", Level: "ok"}, {Metric: "temperature", Level: "ok"},
		{Metric: "memory", Level: "ok"}, {Metric: "swap", Level: "ok"},
		{Metric: "disk", Resource: "/", Level: "ok"}, {Metric: "disk", Resource: "/mnt", Level: "ok"},
		{Metric: "openhab_down", Level: "ok"}, {Metric: "openhab_rss_percent", Level: "ok"},
		{Metric: "openhab_things_offline", Level: "ok"},
	}
}

// blockFetchJS is a theme-init.js prefix answering 503 with an empty JSON
// object body for the API paths of the JSON list (%s) from the page's first
// call on, before any poll.
const blockFetchJS = `(() => {
  const blocked = %s;
  const inner = window.fetch;
  window.fetch = (input, init) => {
    const path = new URL(typeof input === 'string' ? input : input.url, location.href).pathname;
    if (blocked.includes(path)) return Promise.resolve(new Response('{}', { status: 503, headers: { 'Content-Type': 'application/json' } }));
    return inner(input, init);
  };
})();
`

// markerOpts is how a marker test opens the dashboard.
type markerOpts struct {
	theme, mode string
	blocked     []string
	provider    *fakeProvider
}

// openMarkerPage opens the dashboard in a theme and mode (light when empty)
// with the paths of blocked failing from load.
func openMarkerPage(t *testing.T, browser context.Context, o markerOpts) *dashPage {
	t.Helper()
	entries := map[string]string{}
	if o.mode != "" {
		entries["pimonitor-theme"] = o.mode
	}
	if o.theme != themeClear {
		entries["pimonitor-style"] = o.theme
	}
	setup := dashSetup{Entries: entries}
	if len(o.blocked) > 0 {
		paths, err := json.Marshal(o.blocked)
		if err != nil {
			t.Fatalf("encode paths: %v", err)
		}
		setup.ThemeInit = fmt.Sprintf(blockFetchJS, paths) + readAsset(t, "theme-init.js")
	}
	provider := o.provider
	if provider == nil {
		provider = newFakeProvider()
	}
	return openDashboard(t, browser, provider, setup)
}

// report makes the next alerts poll answer body and runs the poll.
func (p *dashPage) report(t *testing.T, body string) {
	t.Helper()
	p.answerAPI(t, pathAlerts, body)
	p.fire(t, alertsPollDelay)
}

// badgeView is what the page shows of one alert badge.
type badgeView struct {
	Exists     bool    `json:"exists"`
	Class      string  `json:"cls"`
	Text       string  `json:"text"`
	Display    string  `json:"display"`
	AriaHidden *string `json:"ariaHidden"`
	Before     string  `json:"before"`
	Label      *string `json:"label"`
}

func (b badgeView) has(class string) bool {
	return strings.Contains(" "+b.Class+" ", " "+class+" ")
}

// markerState is the badges (by id) and the colour of --ok.
type markerState struct {
	OK     string               `json:"ok"`
	Badges map[string]badgeView `json:"badges"`
}

const markerStateJS = `((ids) => {
  const probe = document.createElement('span');
  probe.style.backgroundColor = 'var(--ok)';
  document.body.appendChild(probe);
  const ok = getComputedStyle(probe).backgroundColor;
  probe.remove();
  const badges = {};
  ids.forEach(id => {
    const el = document.getElementById(id);
    if (!el) { badges[id] = { exists: false }; return; }
    const btn = el.closest('button[aria-label]');
    badges[id] = {
      exists: true, cls: el.className, text: el.textContent,
      display: getComputedStyle(el).display, ariaHidden: el.getAttribute('aria-hidden'),
      before: getComputedStyle(el, '::before').backgroundColor,
      label: btn ? btn.getAttribute('aria-label') : null,
    };
  });
  return { ok, badges };
})(%s)`

func (p *dashPage) markers(t *testing.T) markerState {
	t.Helper()
	ids, err := json.Marshal(markerBadgeIDs)
	if err != nil {
		t.Fatalf("encode ids: %v", err)
	}
	return evalJS[markerState](t, p, fmt.Sprintf(markerStateJS, ids))
}

// requireMarker fails unless the badge is the ok marker: class, text and aria-hidden.
func requireMarker(t *testing.T, what, id string, b badgeView) {
	t.Helper()
	if !b.Exists || !b.has("metric-ok") || b.has("hidden") || b.Text != "OK" {
		t.Errorf("%s: #%s = %+v, want class metric-ok (not hidden) and text OK", what, id, b)
	}
	if b.AriaHidden == nil || *b.AriaHidden != "true" {
		t.Errorf("%s: #%s aria-hidden = %v, want \"true\" (the marker is visual only)", what, id, b.AriaHidden)
	}
}

// requireNoBadge fails unless the badge is hidden and empty.
func requireNoBadge(t *testing.T, what, id string, b badgeView) {
	t.Helper()
	if !b.Exists || !b.has("hidden") || b.Text != "" || b.has("metric-ok") {
		t.Errorf("%s: #%s = %+v, want class hidden, no text and no metric-ok", what, id, b)
	}
}

// requireLevelBadge fails unless the badge shows level (warn or crit) and no marker.
func requireLevelBadge(t *testing.T, what, id, level string, b badgeView) {
	t.Helper()
	if !b.Exists || !b.has("metric-"+level) || b.has("metric-ok") || b.has("hidden") || b.Text != level {
		t.Errorf("%s: #%s = %+v, want class metric-%s and text %s, no metric-ok", what, id, b, level, level)
	}
	if b.AriaHidden != nil {
		t.Errorf("%s: #%s aria-hidden = %q, want none on a %s badge", what, id, *b.AriaHidden, level)
	}
}

// TestBrowser_OKMarkerShown_AC1: Console and Console Color show the OK marker
// on each of the five cards whose alert level is ok.
func TestBrowser_OKMarkerShown_AC1(t *testing.T) {
	browser := newBrowser(t)
	for _, theme := range consoleThemes {
		t.Run("AC1 "+theme+" shows the marker on the five cards", func(t *testing.T) {
			p := openMarkerPage(t, browser, markerOpts{theme: theme})
			p.report(t, alertsBody(t, true, allOKStates()...))

			got := p.markers(t)

			for _, id := range markerBadgeIDs {
				b := got.Badges[id]
				requireMarker(t, theme, id, b)
				if b.Display == "none" {
					t.Errorf("%s: #%s display = none, want the marker shown", theme, id)
				}
				if b.Before != got.OK {
					t.Errorf("%s: #%s ::before background = %q, want --ok %q", theme, id, b.Before, got.OK)
				}
			}
		})
	}
}

// TestBrowser_OKMarkerYieldsToBadge_AC2: a warn or crit state shows the badge
// with its level and no marker in every theme; back at ok the marker returns.
func TestBrowser_OKMarkerYieldsToBadge_AC2(t *testing.T) {
	browser := newBrowser(t)
	mixed := []alertSt{
		{Metric: "cpu", Level: "ok"}, {Metric: "temperature", Level: "ok"},
		{Metric: "memory", Level: "ok"}, {Metric: "swap", Level: "warn"},
		{Metric: "disk", Resource: "/", Level: "ok"}, {Metric: "disk", Resource: "/mnt", Level: "crit"},
		{Metric: "openhab_down", Level: "ok"}, {Metric: "openhab_rss_percent", Level: "warn"},
		{Metric: "openhab_things_offline", Level: "ok"},
	}
	for _, theme := range markerThemes {
		t.Run("AC2 "+theme+" shows the level badge, not the marker", func(t *testing.T) {
			p := openMarkerPage(t, browser, markerOpts{theme: theme})
			p.report(t, alertsBody(t, true, mixed...))

			got := p.markers(t)

			requireLevelBadge(t, theme, "badge-memory", "warn", got.Badges["badge-memory"])
			requireLevelBadge(t, theme, "badge-disks", "crit", got.Badges["badge-disks"])
			requireLevelBadge(t, theme, "badge-openhab", "warn", got.Badges["badge-openhab"])
			for _, id := range []string{"badge-cpu", "badge-temperature"} {
				if b := got.Badges[id]; !b.has("metric-ok") || b.Text != "OK" {
					t.Errorf("%s: #%s = %+v, want the ok badge next to the warn ones", theme, id, b)
				}
			}
		})
	}
	for _, theme := range consoleThemes {
		t.Run("AC2 "+theme+" gives the badge way to the marker when the state returns to ok", func(t *testing.T) {
			p := openMarkerPage(t, browser, markerOpts{theme: theme})
			p.report(t, alertsBody(t, true, mixed...))
			p.report(t, alertsBody(t, true, allOKStates()...))

			got := p.markers(t)

			for _, id := range markerBadgeIDs {
				requireMarker(t, theme, id, got.Badges[id])
			}
		})
	}
}

// TestBrowser_OKMarkerNeedsReport_AC3: no marker with alerting disabled or
// before the first report, and the marker appears once an enabled report comes.
func TestBrowser_OKMarkerNeedsReport_AC3(t *testing.T) {
	browser := newBrowser(t)
	t.Run("AC3 alerting disabled shows no badge", func(t *testing.T) {
		p := openMarkerPage(t, browser, markerOpts{theme: themeConsole})
		p.report(t, alertsBody(t, false, allOKStates()...))

		for id, b := range p.markers(t).Badges {
			requireNoBadge(t, "disabled", id, b)
		}
		p.report(t, alertsBody(t, true, allOKStates()...))
		for id, b := range p.markers(t).Badges {
			requireMarker(t, "enabled afterwards", id, b)
		}
	})
	t.Run("AC3 before the first alerts report no badge is shown", func(t *testing.T) {
		p := openMarkerPage(t, browser, markerOpts{theme: themeConsole, blocked: []string{pathAlerts}})

		for id, b := range p.markers(t).Badges {
			requireNoBadge(t, "before the first report", id, b)
		}
		p.report(t, alertsBody(t, true, allOKStates()...))
		for id, b := range p.markers(t).Badges {
			requireMarker(t, "after the first report", id, b)
		}
	})
}

// TestBrowser_OKMarkerAbsentMetric_AC4: a card none of whose metrics is in the
// report shows nothing; a card with some of its metrics takes their level.
func TestBrowser_OKMarkerAbsentMetric_AC4(t *testing.T) {
	browser := newBrowser(t)
	p := openMarkerPage(t, browser, markerOpts{theme: themeConsole})
	p.report(t, alertsBody(t, true,
		alertSt{Metric: "cpu", Level: "ok"}, alertSt{Metric: "memory", Level: "ok"},
		alertSt{Metric: "disk", Resource: "/", Level: "ok"}))

	got := p.markers(t)

	for _, id := range []string{"badge-temperature", "badge-openhab"} {
		requireNoBadge(t, "metric absent", id, got.Badges[id])
	}
	for _, id := range []string{"badge-cpu", "badge-memory", "badge-disks"} {
		requireMarker(t, "metric present", id, got.Badges[id])
	}
}

// failNetworkJS makes the alerts call fail with a network error.
const failNetworkJS = `(() => {
  const inner = window.fetch;
  window.fetch = (input, init) => {
    const path = new URL(typeof input === 'string' ? input : input.url, location.href).pathname;
    if (path === '/api/v1/alerts') return Promise.reject(new TypeError('network down'));
    return inner(input, init);
  };
})()`

// markersJSON renders a marker snapshot as JSON for a failure message.
func markersJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode markers: %v", err)
	}
	return string(data)
}

// TestBrowser_OKMarkerKeptOnFailedPoll_AC5: a failed alerts poll changes
// neither markers nor badges.
func TestBrowser_OKMarkerKeptOnFailedPoll_AC5(t *testing.T) {
	browser := newBrowser(t)
	p := openMarkerPage(t, browser, markerOpts{theme: themeConsole})
	p.report(t, alertsBody(t, true, append(allOKStates(), alertSt{Metric: "swap", Level: "crit"})...))
	before := p.markers(t)
	requireMarker(t, "baseline", "badge-cpu", before.Badges["badge-cpu"])
	requireLevelBadge(t, "baseline", "badge-memory", "crit", before.Badges["badge-memory"])

	p.failAPI(t, pathAlerts)
	p.fire(t, alertsPollDelay)
	if after := p.markers(t); !reflect.DeepEqual(after, before) {
		t.Errorf("badges after a 503 = %s, want %s (unchanged)", markersJSON(t, after), markersJSON(t, before))
	}

	p.do(t, failNetworkJS)
	p.overrideAPI(t, map[string]apiAnswer{})
	p.fire(t, alertsPollDelay)
	if after := p.markers(t); !reflect.DeepEqual(after, before) {
		t.Errorf("badges after a network error = %s, want %s (unchanged)", markersJSON(t, after), markersJSON(t, before))
	}
}

// TestBrowser_OKMarkerIgnoresValueColour_AC6: a value coloured crit whose
// alert state is ok keeps the marker.
func TestBrowser_OKMarkerIgnoresValueColour_AC6(t *testing.T) {
	browser := newBrowser(t)
	provider := newFakeProvider()
	provider.mu.Lock()
	provider.snap.CPU.OverallPercent = 99
	provider.mu.Unlock()
	p := openMarkerPage(t, browser, markerOpts{theme: themeConsole, provider: provider})
	p.report(t, alertsBody(t, true, allOKStates()...))

	if !evalJS[bool](t, p, "document.querySelector('#cpu-overall').classList.contains('metric-crit')") {
		t.Fatal("precondition: #cpu-overall is not coloured crit, want a crit value over an ok alert state")
	}
	requireMarker(t, "crit value, ok state", "badge-cpu", p.markers(t).Badges["badge-cpu"])
}

// TestBrowser_NoMarkerOnLoad_AC7: the Load Average heading holds no badge in
// any theme, whatever the report says.
func TestBrowser_NoMarkerOnLoad_AC7(t *testing.T) {
	browser := newBrowser(t)
	for _, theme := range markerThemes {
		t.Run("AC7 "+theme+" Load Average has no badge", func(t *testing.T) {
			p := openMarkerPage(t, browser, markerOpts{theme: theme})
			p.report(t, alertsBody(t, true, append(allOKStates(), alertSt{Metric: "load", Level: "crit"})...))

			requireMarker(t, theme, "badge-cpu", p.markers(t).Badges["badge-cpu"])
			if n := evalJS[int](t, p, "document.querySelectorAll('#card-load .alert-badge').length"); n != 0 {
				t.Errorf("%s: #card-load holds %d alert badges, want none", theme, n)
			}
		})
	}
}

// TestBrowser_OKMarkerHiddenPerTheme_AC8: Clear and Berry never display the
// marker, in light and dark mode; Console Color shows it as Console.
func TestBrowser_OKMarkerHiddenPerTheme_AC8(t *testing.T) {
	browser := newBrowser(t)
	for _, theme := range markerThemes {
		for _, mode := range []string{"light", "dark"} {
			t.Run("AC8 "+theme+" "+mode, func(t *testing.T) {
				p := openMarkerPage(t, browser, markerOpts{theme: theme, mode: mode})
				p.report(t, alertsBody(t, true, allOKStates()...))

				got := p.markers(t)

				for _, id := range markerBadgeIDs {
					b := got.Badges[id]
					requireMarker(t, theme+" "+mode, id, b)
					shown := b.Display != "none"
					if want := theme == themeConsole || theme == themeColor; shown != want {
						t.Errorf("%s %s: #%s display = %q, want shown = %v", theme, mode, id, b.Display, want)
					}
				}
			})
		}
	}
}

// headingNames returns the accessibility-tree name of each marker heading.
func headingNames(t *testing.T, p *dashPage) []string {
	t.Helper()
	out := make([]string, 0, len(markerHeadings))
	for _, sel := range markerHeadings {
		out = append(out, canvasAccessibility(t, p, sel).name)
	}
	return out
}

// TestBrowser_OKMarkerAccessibleName_AC9: no heading's accessible name carries
// ok, and the names are the same in every theme; warn is announced as today.
func TestBrowser_OKMarkerAccessibleName_AC9(t *testing.T) {
	browser := newBrowser(t)
	warnStates := []alertSt{
		{Metric: "cpu", Level: "warn"}, {Metric: "temperature", Level: "warn"}, {Metric: "memory", Level: "warn"},
		{Metric: "disk", Resource: "/", Level: "warn"}, {Metric: "openhab_down", Level: "warn"},
	}
	cases := []struct {
		name   string
		states []alertSt
	}{{"ok", allOKStates()}, {"warn", warnStates}}
	for _, tc := range cases {
		var first []string
		for _, theme := range markerThemes {
			t.Run("AC9 "+tc.name+" report, "+theme+": the heading names", func(t *testing.T) {
				p := openMarkerPage(t, browser, markerOpts{theme: theme})
				p.report(t, alertsBody(t, true, tc.states...))
				if tc.name == "ok" {
					requireMarker(t, theme, "badge-disks", p.markers(t).Badges["badge-disks"])
				}

				names := headingNames(t, p)

				checkHeadingNames(t, theme, tc.name, names)
				// case-insensitive (AC9, amended): each theme's text-transform reaches Chromium's accessible name (Clear and Console uppercase the plain headings, Berry does not); this predates issue #224
				if first == nil {
					first = names
				} else if !strings.EqualFold(strings.Join(names, "|"), strings.Join(first, "|")) {
					t.Errorf("%s: heading names = %q, want %q (the same as %s)", theme, names, first, markerThemes[0])
				}
			})
		}
	}
}

// checkHeadingNames checks the names of the five headings for a report level.
func checkHeadingNames(t *testing.T, theme, report string, names []string) {
	t.Helper()
	for i, name := range names {
		switch {
		case report == "ok" && okWordRE.MatchString(name):
			t.Errorf("%s: %s name = %q, want no ok/OK text", theme, markerHeadings[i], name)
		case report == "warn" && i < 3 && !strings.HasSuffix(name, " — alert: warn"):
			t.Errorf("%s: %s name = %q, want the suffix \" — alert: warn\"", theme, markerHeadings[i], name)
		case report == "warn" && i >= 3 && !strings.Contains(strings.ToLower(name), "warn"):
			t.Errorf("%s: %s name = %q, want it to contain warn", theme, markerHeadings[i], name)
		}
	}
}

// TestAppJS_MarkerCardsFixed_AC7 scans app.js: the values of ALERT_BADGE_IDS
// are exactly the five marker badge ids, so no other card (Load Average
// included) can receive a badge.
func TestAppJS_MarkerCardsFixed_AC7(t *testing.T) {
	src := readAsset(t, "app.js")
	m := regexp.MustCompile(`(?s)const ALERT_BADGE_IDS = \{(.*?)\};`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("AC7: ALERT_BADGE_IDS literal not found in app.js")
	}
	got := map[string]bool{}
	for _, id := range regexp.MustCompile(`'(badge-[a-z-]+)'`).FindAllStringSubmatch(m[1], -1) {
		got[id[1]] = true
	}
	want := map[string]bool{}
	for _, id := range markerBadgeIDs {
		want[id] = true
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("AC7: ALERT_BADGE_IDS badge ids = %v, want exactly %v", got, want)
	}
}
