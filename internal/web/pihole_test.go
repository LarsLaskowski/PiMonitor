package web

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// TestIndexHTML_PiholeSectionInUpdatesCard guards issue #180's dashboard
// surface: the Pi-hole line lives inside the Updates card and is hidden by
// default, so a host without Pi-hole (or a first paint before any data)
// shows no Pi-hole line at all.
func TestIndexHTML_PiholeSectionInUpdatesCard(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	src := string(data)

	start := strings.Index(src, `id="card-updates"`)
	if start < 0 {
		t.Fatal("index.html has no Updates card")
	}
	end := strings.Index(src[start:], "</section>")
	if end < 0 {
		t.Fatal("Updates card is not closed")
	}
	card := src[start : start+end]

	if !regexp.MustCompile(`class="pihole-section hidden" id="pihole-section"`).MatchString(card) {
		t.Errorf("expected a hidden-by-default #pihole-section inside the Updates card")
	}
	for _, id := range []string{"pihole-status", "pihole-versions", "pihole-checked", "pihole-stale"} {
		if !strings.Contains(card, `id="`+id+`"`) {
			t.Errorf("expected #%s inside the Updates card", id)
		}
	}
}

// TestAppJS_PiholeRenderedSeparatelyFromAptCount pins that the Pi-hole
// state is rendered from snap.pihole, gated on is_installed, and never
// added to the apt-only updates count.
func TestAppJS_PiholeRenderedSeparatelyFromAptCount(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	src := string(data)

	if !strings.Contains(src, "renderPihole(snap.pihole,") {
		t.Errorf("expected app.js to render snap.pihole")
	}
	if !strings.Contains(src, "pihole?.is_installed === true") {
		t.Errorf("expected app.js to gate the Pi-hole section on is_installed")
	}
	if !strings.Contains(src, "pihole.is_update_available") {
		t.Errorf("expected app.js to show is_update_available in the Pi-hole status")
	}
	if !strings.Contains(src, "renderUpdates(snap.updates)") {
		t.Errorf("expected app.js to render the Updates card from snap.updates")
	}
	if !strings.Contains(src, "setText('updates-count', numberOrDash(updates.count, 0));") {
		t.Errorf("expected the Updates card's count to remain the apt-only updates.count")
	}
}

// TestAppJS_PiholeShowsCheckAge pins that the card shows how long ago
// Pi-hole's own (daily) update check ran, derived from the Pi's clock
// (snap.timestamp / checked_at) rather than the browser's, so the lag
// behind a live `pihole -up` is visible.
func TestAppJS_PiholeShowsCheckAge(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	src := string(data)

	for _, want := range []string{
		"renderPihole(snap.pihole, snap.timestamp)",
		"pihole.cache_age_seconds",
		"pihole.checked_at",
		"setText('pihole-checked',",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("expected app.js to contain %q", want)
		}
	}
	start := strings.Index(src, "function piholeCheckAge(")
	if start < 0 {
		t.Fatal("expected app.js to define piholeCheckAge")
	}
	end := strings.Index(src[start:], "\n  }\n")
	if end < 0 {
		t.Fatal("could not find the end of piholeCheckAge")
	}
	if strings.Contains(src[start:start+end], "Date.now()") {
		t.Errorf("piholeCheckAge must use the Pi's clock (snap.timestamp), not the browser's Date.now()")
	}
}

// piholeCore and piholeFTL are the two component objects of the malformed-list cases.
const (
	piholeCore = `{name:"core",installed_version:"v6.1",is_update_available:false}`
	piholeFTL  = `{name:"ftl",installed_version:"v6.2",is_update_available:true,latest_version:"v6.3"}`
)

// TestBrowser_PiholeComponentsMalformed polls a pihole.components that holds
// elements that are not objects, or is not an array (#356 AC1). The smallest
// production change: renderPihole maps objectItems(pihole.components), a
// helper that keeps only the elements that are objects of an array and returns
// an empty list otherwise, in place of `(pihole.components || [])`.
func TestBrowser_PiholeComponentsMalformed(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	cases := []struct{ name, components, want string }{
		{"null and one component", `[null, ` + piholeCore + `]`, "Core v6.1"},
		{"mixed", `[null, "x", 5, true, [], ` + piholeCore + `, ` + piholeFTL + `]`, "Core v6.1 · FTL v6.2 → v6.3"},
		{"string", `"abc"`, ""},
		{"object", `{}`, ""},
		{"number", `5`, ""},
		{"true", `true`, ""},
	}
	for i, c := range cases {
		t.Run("AC1 "+c.name, func(t *testing.T) {
			kernel := fmt.Sprintf("probe-356-pihole-%d", i)
			pollPatchedMetrics(t, p, `j.pihole = {is_installed:true, is_update_available:false, checked_at:j.timestamp, components:`+c.components+`}; j.system.kernel_version = "`+kernel+`";`)
			if got := pageText(t, p, "pihole-versions"); got != c.want {
				t.Errorf("#pihole-versions = %q, want %q", got, c.want)
			}
			if got := pageText(t, p, "pihole-status"); got != "Up to date" {
				t.Errorf("#pihole-status = %q, want %q", got, "Up to date")
			}
			checkUpdatesPollRendered(t, p, kernel)
		})
	}
}

// TestBrowser_PiholeComponentInheritedNames polls a Pi-hole component named
// like a member every object inherits (#358 AC3). The smallest production
// change: renderPihole reads PIHOLE_COMPONENT_LABELS through an own-property
// lookup (Object.hasOwn), so the raw name is listed.
func TestBrowser_PiholeComponentInheritedNames(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	for i, name := range inheritedNames {
		t.Run("AC3 "+name, func(t *testing.T) {
			kernel := fmt.Sprintf("probe-358-pihole-%d", i)
			component := fmt.Sprintf(`{name:%q,installed_version:"v6.1",is_update_available:false}`, name)
			pollPatchedMetrics(t, p, `j.pihole = {is_installed:true, is_update_available:false, checked_at:j.timestamp, components:[`+component+`, `+piholeFTL+`]}; j.system.kernel_version = "`+kernel+`";`)
			want := name + " v6.1 · FTL v6.2 → v6.3"
			if got := pageText(t, p, "pihole-versions"); got != want {
				t.Errorf("#pihole-versions = %q, want %q", got, want)
			}
			checkUpdatesPollRendered(t, p, kernel)
		})
	}
}
