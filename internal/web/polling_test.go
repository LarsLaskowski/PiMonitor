package web

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// TestAppJS_AsyncCallsAreNotFloating guards issue #168 (SonarCloud
// javascript:S9383): a call to one of app.js's own async functions written
// as a bare statement drops the returned promise, so any rejection surfaces
// only as an anonymous "unhandled rejection". Every such call must be
// awaited, explicitly discarded with `void` (fire-and-forget refreshes), or
// chained to a rejection handler (`main().catch(...)`) — all of which keep
// the call from starting the statement.
func TestAppJS_AsyncCallsAreNotFloating(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	decls := regexp.MustCompile(`async function (\w+)\(`).FindAllStringSubmatch(js, -1)
	if len(decls) == 0 {
		t.Fatal("app.js: expected at least one async function declaration")
	}
	for _, d := range decls {
		bare := regexp.MustCompile(`(?m)^[ \t]*` + d[1] + `\([^)]*\);`)
		for _, loc := range bare.FindAllStringIndex(js, -1) {
			line := strings.Count(js[:loc[0]], "\n") + 1
			t.Errorf("app.js:%d: %s() is called as a bare statement; await it, prefix it with void, or attach .catch", line, d[1])
		}
	}
}

// The API paths of the initial load, in the order app.js requests them, and of
// a refresh (its order is free: the four polls run concurrently).
const (
	pathConfig  = "/api/v1/config"
	pathMetrics = "/api/v1/metrics"
	pathHistory = "/api/v1/metrics/history"
	pathAlerts  = "/api/v1/alerts"
	pathOpenHAB = "/api/v1/openhab"
)

var (
	initialLoadPaths = []string{pathConfig, pathMetrics, pathHistory, pathAlerts, pathOpenHAB}
	refreshPaths     = []string{pathMetrics, pathHistory, pathAlerts, pathOpenHAB}
)

// allTimers are the timers of a polling dashboard over the fixture: the
// metrics, history and alerts intervals (5000, 60000, 5000 ms) and the openHAB
// timeout (120000 ms).
var allTimers = []armedTimer{{5000, false}, {5000, false}, {60000, false}, {120000, true}}

// sortedTimers returns timers in a fixed order, for a multiset comparison.
func sortedTimers(timers []armedTimer) []armedTimer {
	out := append([]armedTimer{}, timers...)
	sort.Slice(out, func(i, j int) bool {
		return fmt.Sprint(out[i]) < fmt.Sprint(out[j])
	})
	return out
}

// requireTimers fails unless the page's armed timers are exactly want (empty
// for none), compared as a multiset.
func requireTimers(t *testing.T, p *dashPage, what string, want []armedTimer) {
	t.Helper()
	got := p.armedTimers(t)
	if !reflect.DeepEqual(sortedTimers(got), sortedTimers(want)) {
		t.Errorf("%s: armed timers = %v, want %v", what, got, want)
	}
}

// requireCalls fails unless the API calls of the page are exactly want, in order.
func requireCalls(t *testing.T, p *dashPage, what string, want []string) {
	t.Helper()
	got := p.apiCalls(t)
	if !reflect.DeepEqual(got, want) && (len(got) != 0 || len(want) != 0) {
		t.Errorf("%s: API calls = %v, want %v", what, got, want)
	}
}

// requireRefreshAfter fails unless the calls after the first have are the
// four refresh paths (order free), and returns all calls.
func requireRefreshAfter(t *testing.T, p *dashPage, what string, have []string) {
	t.Helper()
	all := p.apiCalls(t)
	if len(all) < len(have) {
		t.Errorf("%s: API calls = %v, want %v and then a refresh", what, all, have)
		return
	}
	got := append([]string{}, all[len(have):]...)
	want := append([]string{}, refreshPaths...)
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(all[:len(have)], have) {
		t.Errorf("%s: API calls = %v, want %v then %v in any order", what, all, have, refreshPaths)
	}
}

// TestBrowser_HiddenLoad_AC1 guards issue #203 (decision 0031): a page loaded
// hidden sends no API request and arms no timer; its first show runs the
// initial load, once, and then arms the timers.
func TestBrowser_HiddenLoad_AC1(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Hidden: true})

	t.Run("AC1 a page loaded hidden is hidden and sends no request and arms no timer", func(t *testing.T) {
		if !evalJS[bool](t, p, "document.hidden && document.visibilityState === 'hidden'") {
			t.Fatal("document.hidden, document.visibilityState = visible, want hidden and \"hidden\"")
		}
		requireCalls(t, p, "hidden load", nil)
		requireTimers(t, p, "hidden load", nil)
	})

	t.Run("AC1 the first show runs the initial load in order, then arms the timers", func(t *testing.T) {
		p.do(t, "__pm.show()")
		p.idle(t)

		requireCalls(t, p, "first show", initialLoadPaths)
		requireTimers(t, p, "first show", allTimers)
	})
}

// TestBrowser_HideAndShow_AC2 guards issues #111 and #203: a dashboard loaded
// visible loads at once, a hide leaves no timer and no request, and the next
// show refreshes (no config) and arms the timers again.
func TestBrowser_HideAndShow_AC2(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})

	t.Run("AC2 a dashboard loaded visible loads at once and arms the timers", func(t *testing.T) {
		p.idle(t)

		requireCalls(t, p, "visible load", initialLoadPaths)
		requireTimers(t, p, "visible load", allTimers)
	})

	t.Run("AC2 a hide clears every timer and sends no request", func(t *testing.T) {
		p.do(t, "__pm.hide()")
		p.idle(t)

		requireCalls(t, p, "after hide", initialLoadPaths)
		requireTimers(t, p, "after hide", nil)
	})

	t.Run("AC2 the next show refreshes without config and arms the timers", func(t *testing.T) {
		p.do(t, "__pm.show()")
		p.idle(t)

		requireRefreshAfter(t, p, "after show", initialLoadPaths)
		requireTimers(t, p, "after show", allTimers)
	})
}

// TestBrowser_HideDuringLoad_AC3 guards the races of the first show: a hide
// during the initial load leaves it to finish without arming a timer, and a
// second show during it refreshes instead of loading again.
func TestBrowser_HideDuringLoad_AC3(t *testing.T) {
	browser := newBrowser(t)

	t.Run("AC3 E1 a hide during the initial load arms no timer until the next show", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{Hidden: true})
		// The state is read in the same evaluation as the show and hide, before
		// any response can arrive: the load is certainly still running.
		pre := evalJS[loadState](t, p, "(() => { __pm.show(); __pm.hide(); return { calls: __pm.calls(), armed: __pm.armed() }; })()")
		if !reflect.DeepEqual(pre.Calls, []string{pathConfig}) || len(pre.Armed) != 0 {
			t.Fatalf("E1 precondition: calls = %v, armed = %v, want [%s] and no timer", pre.Calls, pre.Armed, pathConfig)
		}

		p.idle(t)

		requireCalls(t, p, "E1 load finished", initialLoadPaths)
		requireTimers(t, p, "E1 load finished while hidden", nil)

		p.do(t, "__pm.show()")
		p.idle(t)

		requireRefreshAfter(t, p, "E1 next show", initialLoadPaths)
		requireTimers(t, p, "E1 next show", allTimers)
	})

	t.Run("AC3 E2 a second show during the initial load requests config once", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{Hidden: true})
		pre := evalJS[loadState](t, p, "(() => { __pm.show(); __pm.hide(); __pm.show(); return { calls: __pm.calls(), armed: __pm.armed() }; })()")
		if n := countPath(pre.Calls, pathConfig); n != 1 || pre.Calls[0] != pathConfig {
			t.Fatalf("E2 precondition: calls = %v, want exactly one config request, first (the load still running)", pre.Calls)
		}

		p.idle(t)

		if n := countPath(p.apiCalls(t), pathConfig); n != 1 {
			t.Errorf("E2: config requests = %d, want 1 in total; calls = %v", n, p.apiCalls(t))
		}
		requireTimers(t, p, "E2 after the load", allTimers)
	})
}

// countPath returns how often path occurs in calls.
func countPath(calls []string, path string) int {
	n := 0
	for _, c := range calls {
		if c == path {
			n++
		}
	}
	return n
}

// loadState is the API calls and armed timers of a page at one instant.
type loadState struct {
	Calls []string     `json:"calls"`
	Armed []armedTimer `json:"armed"`
}

// sortedCopy returns list sorted, leaving list as it is.
func sortedCopy(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return out
}

// newCalls returns the API calls of the page after the first have.
func newCalls(t *testing.T, p *dashPage, have int) []string {
	t.Helper()
	all := p.apiCalls(t)
	if len(all) < have {
		t.Fatalf("API calls = %v, want at least %d", all, have)
	}
	return all[have:]
}

// TestBrowser_PollInFlight_AC1 guards issue #111 in the browser: while a poll
// is outstanding a second trigger requests none of the four refresh paths
// again, and after a round answered 503 the next trigger requests all four.
func TestBrowser_PollInFlight_AC1(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	p.idle(t)
	want := sortedCopy(refreshPaths)

	t.Run("AC1 precondition: one show requests the four refresh paths", func(t *testing.T) {
		have := len(p.apiCalls(t))
		p.do(t, "__pm.show()")
		p.idle(t)

		if got := sortedCopy(newCalls(t, p, have)); !slices.Equal(got, want) {
			t.Fatalf("calls after one show = %v, want %v", got, want)
		}
	})

	t.Run("AC1 a second trigger while the polls are outstanding requests none of them again", func(t *testing.T) {
		have := len(p.apiCalls(t))
		p.do(t, "(() => { __pm.show(); __pm.show(); })()")
		p.idle(t)

		if got := sortedCopy(newCalls(t, p, have)); !slices.Equal(got, want) {
			t.Errorf("calls after two overlapping shows = %v, want each of %v once", got, want)
		}
	})

	t.Run("AC1 after a round answered 503 the next trigger requests all four again", func(t *testing.T) {
		p.failAPI(t, refreshPaths...)
		have := len(p.apiCalls(t))
		p.do(t, "__pm.show()")
		p.idle(t)
		if got := sortedCopy(newCalls(t, p, have)); !slices.Equal(got, want) {
			t.Fatalf("calls of the failing round = %v, want %v", got, want)
		}

		p.failAPI(t)
		have = len(p.apiCalls(t))
		p.do(t, "__pm.show()")
		p.idle(t)

		if got := sortedCopy(newCalls(t, p, have)); !slices.Equal(got, want) {
			t.Errorf("calls after the failed round = %v, want %v (a flag latched by the failure blocks a poll)", got, want)
		}
	})
}
