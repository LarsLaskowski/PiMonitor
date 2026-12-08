package web

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// appFunction returns the body of the named function of app.js, failing the
// test when it is missing.
func appFunction(t *testing.T, name string) string {
	t.Helper()
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	body := jsFunctionBody(string(data), "function "+name+"(")
	if body == "" {
		t.Fatalf("app.js defines no function %s", name)
	}
	return body
}

// requireAll reports every want that body lacks.
func requireAll(t *testing.T, where, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("%s lacks %q", where, want)
		}
	}
}

// TestAppJS_UpdatesCardFollowsCheckStatus guards the dashboard's Updates card
// per updates.check_status. It scans the source of renderUpdates and
// aptCheckedLine.
func TestAppJS_UpdatesCardFollowsCheckStatus(t *testing.T) {
	t.Run("AC4 count only when ok", func(t *testing.T) {
		body := appFunction(t, "renderUpdates")
		requireAll(t, "renderUpdates", body,
			"updates.check_status === 'ok'",
			"setText('updates-count', numberOrDash(updates.count, 0));")
	})

	t.Run("AC4 state texts", func(t *testing.T) {
		requireAll(t, "renderUpdates", appFunction(t, "renderUpdates"),
			"'Not checked yet'", "'Check failed'")
		requireAll(t, "aptCheckedLine", appFunction(t, "aptCheckedLine"),
			"'Last successful check '", "'Checked '")
	})

	t.Run("AC4 zero checked_at shows no line", func(t *testing.T) {
		body := appFunction(t, "renderUpdates")
		requireAll(t, "renderUpdates", body, "setText('updates-checked', aptCheckedLine(updates))")
		if regexp.MustCompile(`if\s*\(\s*(snap\.)?updates\.checked_at`).MatchString(body) {
			t.Errorf("renderUpdates still guards the Checked line with an if on checked_at; it must be set on every render")
		}
		requireAll(t, "aptCheckedLine", appFunction(t, "aptCheckedLine"), "Date.parse", "NaN", "<= 0")
	})

	t.Run("AC4 stale and button only when ok", func(t *testing.T) {
		body := appFunction(t, "renderUpdates")
		requireAll(t, "renderUpdates", body,
			"classList.toggle('hidden', !(ok && updates.stale))",
			"classList.toggle('hidden', !ok || latestPackages.length === 0)")
	})

	t.Run("AC4 open list closes outside ok", func(t *testing.T) {
		body := appFunction(t, "renderUpdates")
		requireAll(t, "renderUpdates", body,
			"latestPackages = ok ? (updates.packages || []) : [];",
			"dialog.open",
			"dialog.close()",
			"renderUpdatesTable()")
	})
}

// TestBrowser_UpdatesCountNonNumber polls an updates.count that is not a
// finite number or absent while check_status is ok (#346 AC1): the Updates
// count shows a dash and the rest of the poll renders; 0 and 7 show their
// number. The smallest production change: renderUpdates sets the count with
// numberOrDash(updates.count, 0) instead of String(updates.count).
func TestBrowser_UpdatesCountNonNumber(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	cases := []struct{ name, patch, want string }{
		{"null", `j.updates.count = null;`, metricDash},
		{"string", `j.updates.count = "x";`, metricDash},
		{"numeric string", `j.updates.count = "3";`, metricDash},
		{"absent", `delete j.updates.count;`, metricDash},
		{"zero", `j.updates.count = 0;`, "0"},
		{"finite", `j.updates.count = 7;`, "7"},
	}
	for i, c := range cases {
		t.Run("AC1 "+c.name, func(t *testing.T) {
			kernel := fmt.Sprintf("probe-346-%d", i)
			pollPatchedMetrics(t, p, c.patch+` j.system.kernel_version = "`+kernel+`";`)
			if got := pageText(t, p, "updates-count"); got != c.want {
				t.Errorf("#updates-count = %q, want %q", got, c.want)
			}
			if got := pageText(t, p, "sys-kernel"); !strings.Contains(got, kernel) {
				t.Errorf("#sys-kernel = %q, want it to show %q (the rest of the poll rendered)", got, kernel)
			}
			if got := pageText(t, p, "header-subtitle"); !strings.HasPrefix(got, "Last updated ") {
				t.Errorf("#header-subtitle = %q, want it to start with %q", got, "Last updated ")
			}
		})
	}
}
