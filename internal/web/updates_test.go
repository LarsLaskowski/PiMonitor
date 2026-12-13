package web

import (
	"fmt"
	"regexp"
	"slices"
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
			"Array.isArray(updates.packages)",
			"updates.packages.filter(p => p !== null && typeof p === 'object' && !Array.isArray(p))",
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
			checkUpdatesPollRendered(t, p, kernel)
		})
	}
}

// twoPackagesPatch polls two upgradable packages.
const twoPackagesPatch = `j.updates.packages = [{name:"a",new_version:"2"},{name:"b",new_version:"3"}];`

// checkUpdatesPollRendered checks that the poll carrying kernel rendered on.
func checkUpdatesPollRendered(t *testing.T, p *dashPage, kernel string) {
	t.Helper()
	if got := pageText(t, p, "sys-kernel"); !strings.Contains(got, kernel) {
		t.Errorf("#sys-kernel = %q, want it to show %q (the rest of the poll rendered)", got, kernel)
	}
	if got := pageText(t, p, "header-subtitle"); !strings.HasPrefix(got, "Last updated ") {
		t.Errorf("#header-subtitle = %q, want it to start with %q", got, "Last updated ")
	}
}

// updatesShowState returns whether #updates-show is hidden and its text.
func updatesShowState(t *testing.T, p *dashPage) (hidden bool, text string) {
	t.Helper()
	hidden = evalJS[bool](t, p, "document.getElementById('updates-show').classList.contains('hidden')")
	return hidden, pageText(t, p, "updates-show")
}

// TestBrowser_UpdatesPackagesNonArray polls an updates.packages that is not an
// array while check_status is ok (#348). The smallest production change:
// renderUpdates stores the list only behind an Array.isArray guard and
// otherwise stores an empty list.
func TestBrowser_UpdatesPackagesNonArray(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	cases := []struct {
		name, patch, text string
		hidden            bool
	}{
		{"string", `j.updates.packages = "abc";`, "", true},
		{"one-character string", `j.updates.packages = "x";`, "", true},
		{"object", `j.updates.packages = {};`, "", true},
		{"number", `j.updates.packages = 5;`, "", true},
		{"true", `j.updates.packages = true;`, "", true},
		{"absent", `delete j.updates.packages;`, "", true},
		{"one package", `j.updates.packages = [{name:"a",new_version:"2"}];`, "Show 1 update", false},
		{"two packages", twoPackagesPatch, "Show all 2 updates", false},
	}
	for i, c := range cases {
		t.Run("AC1 "+c.name, func(t *testing.T) {
			checkUpdatesNonArrayHidden(t, p, i, c.patch, c.hidden, c.text)
		})
	}

	open := []struct{ name, patch string }{
		{"string", `j.updates.packages = "abc";`},
		{"object", `j.updates.packages = {};`},
	}
	for i, c := range open {
		t.Run("AC2 open list "+c.name, func(t *testing.T) {
			checkUpdatesNonArrayOpen(t, p, i, c.patch)
		})
	}
}

// checkUpdatesNonArrayHidden polls patch and checks the state of #updates-show.
func checkUpdatesNonArrayHidden(t *testing.T, p *dashPage, i int, patch string, wantHidden bool, wantText string) {
	t.Helper()
	kernel := fmt.Sprintf("probe-348-%d", i)
	pollPatchedMetrics(t, p, patch+` j.system.kernel_version = "`+kernel+`";`)
	hidden, text := updatesShowState(t, p)
	if hidden != wantHidden {
		t.Errorf("#updates-show hidden = %v, want %v", hidden, wantHidden)
	}
	if !wantHidden && text != wantText {
		t.Errorf("#updates-show = %q, want %q", text, wantText)
	}
	checkUpdatesPollRendered(t, p, kernel)
}

// checkUpdatesNonArrayOpen opens the list of two packages, polls patch and
// checks that the open list is emptied while the dialog stays open.
func checkUpdatesNonArrayOpen(t *testing.T, p *dashPage, i int, patch string) {
	t.Helper()
	pollPatchedMetrics(t, p, twoPackagesPatch)
	p.do(t, "document.getElementById('updates-show').click()")
	if !evalJS[bool](t, p, "document.getElementById('updates-modal').open") {
		t.Fatalf("#updates-modal is not open after the click")
	}
	if got := evalJS[int](t, p, "document.querySelectorAll('#updates-table-body tr').length"); got != 2 {
		t.Fatalf("#updates-table-body rows = %d, want 2", got)
	}
	kernel := fmt.Sprintf("probe-348-open-%d", i)
	pollPatchedMetrics(t, p, patch+` j.system.kernel_version = "`+kernel+`";`)
	if got := evalJS[int](t, p, "document.querySelectorAll('#updates-table-body tr').length"); got != 0 {
		t.Errorf("#updates-table-body rows = %d, want 0", got)
	}
	if !evalJS[bool](t, p, "document.getElementById('updates-modal').open") {
		t.Errorf("#updates-modal closed, want it to stay open")
	}
	checkUpdatesPollRendered(t, p, kernel)
	p.do(t, "document.getElementById('updates-modal').close()")
}

// mixedPackagesPatch polls a list whose elements are partly not objects: only
// the two package objects count.
const mixedPackagesPatch = `j.updates.packages = [null, "x", 5, true, [], {name:"a",new_version:"2"}, {name:"b",new_version:"3"}];`

// TestBrowser_UpdatesPackagesNonObjectEntries polls an updates.packages array
// with elements that are not objects while check_status is ok (#354). The
// smallest production change: renderUpdates stores only the elements that are
// objects, `updates.packages.filter(p => p !== null && typeof p === 'object'
// && !Array.isArray(p))`, so the button count and the rows agree.
func TestBrowser_UpdatesPackagesNonObjectEntries(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	cases := []struct {
		name, patch, text string
		hidden            bool
	}{
		{"null only", `j.updates.packages = [null];`, "", true},
		{"null and one package", `j.updates.packages = [null, {name:"a",new_version:"2"}];`, "Show 1 update", false},
		{"mixed", mixedPackagesPatch, "Show all 2 updates", false},
		{"empty object", `j.updates.packages = [{}];`, "Show 1 update", false},
	}
	for i, c := range cases {
		t.Run("AC1 "+c.name, func(t *testing.T) {
			checkUpdatesNonObjectShown(t, p, i, c.patch, c.hidden, c.text)
		})
	}

	t.Run("AC2 click mixed", func(t *testing.T) {
		checkUpdatesNonObjectClick(t, p)
	})

	t.Run("AC3 open list null", func(t *testing.T) {
		checkUpdatesNonObjectOpenList(t, p)
	})
}

// checkUpdatesNonObjectShown polls patch and checks the state of #updates-show.
func checkUpdatesNonObjectShown(t *testing.T, p *dashPage, i int, patch string, wantHidden bool, wantText string) {
	t.Helper()
	kernel := fmt.Sprintf("probe-354-%d", i)
	pollPatchedMetrics(t, p, patch+` j.system.kernel_version = "`+kernel+`";`)
	hidden, text := updatesShowState(t, p)
	if hidden != wantHidden {
		t.Errorf("#updates-show hidden = %v, want %v", hidden, wantHidden)
	}
	if !wantHidden && text != wantText {
		t.Errorf("#updates-show = %q, want %q", text, wantText)
	}
	checkUpdatesPollRendered(t, p, kernel)
}

const updatesPkgNamesJS = "Array.from(document.querySelectorAll('#updates-table-body tr')).map(r => r.querySelector('.pkg-name').textContent)"

// checkUpdatesNonObjectClick opens the list of the mixed packages and checks
// that only the two package objects are listed.
func checkUpdatesNonObjectClick(t *testing.T, p *dashPage) {
	t.Helper()
	pollPatchedMetrics(t, p, mixedPackagesPatch)
	p.do(t, "document.getElementById('updates-show').click()")
	if !evalJS[bool](t, p, "document.getElementById('updates-modal').open") {
		t.Fatalf("#updates-modal is not open after the click")
	}
	got := evalJS[[]string](t, p, updatesPkgNamesJS)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("#updates-table-body .pkg-name = %q, want [a b]", got)
	}
	p.do(t, "document.getElementById('updates-modal').close()")
}

// checkUpdatesNonObjectOpenList polls a list with a null entry while the list
// is open and checks that only the package object remains and the dialog stays open.
func checkUpdatesNonObjectOpenList(t *testing.T, p *dashPage) {
	t.Helper()
	pollPatchedMetrics(t, p, twoPackagesPatch)
	p.do(t, "document.getElementById('updates-show').click()")
	if !evalJS[bool](t, p, "document.getElementById('updates-modal').open") {
		t.Fatalf("#updates-modal is not open after the click")
	}
	kernel := "probe-354-open"
	pollPatchedMetrics(t, p, `j.updates.packages = [null, {name:"c",new_version:"4"}]; j.system.kernel_version = "`+kernel+`";`)
	got := evalJS[[]string](t, p, updatesPkgNamesJS)
	if !slices.Equal(got, []string{"c"}) {
		t.Errorf("#updates-table-body .pkg-name = %q, want [c]", got)
	}
	if !evalJS[bool](t, p, "document.getElementById('updates-modal').open") {
		t.Errorf("#updates-modal closed, want it to stay open")
	}
	checkUpdatesPollRendered(t, p, kernel)
	p.do(t, "document.getElementById('updates-modal').close()")
}
