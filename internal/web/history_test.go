package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/larslaskowski/pimonitor/internal/collector"
)

// appJS returns the embedded dashboard script for the source-scanning
// guards below; script behavior belongs in the browser tier
// (testhelpers_test.go, docs/UNIT_TESTS.md).
func appJS(t *testing.T) string {
	t.Helper()
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	return string(data)
}

// TestAppJS_HistoryFetchedIncrementally guards issue #112: the dashboard
// must ask for the points it doesn't have yet (?since=) instead of
// re-downloading the whole retained window once a minute, which is the
// single most expensive request the Pi serves.
func TestAppJS_HistoryFetchedIncrementally(t *testing.T) {
	js := appJS(t)

	if !strings.Contains(js, "/api/v1/metrics/history?since=") {
		t.Error("app.js: expected history polls to use the ?since= parameter instead of re-fetching the full window")
	}
	if !strings.Contains(js, "encodeURIComponent(since)") {
		t.Error("app.js: expected the since timestamp to be URL-encoded into the query string")
	}
	if !strings.Contains(js, "newestPoint ? newestPoint.t : null") {
		t.Error("app.js: expected the next ?since= to be the server's own timestamp string, passed back verbatim: re-formatting it through Date truncates the sub-millisecond precision and the boundary point comes back on every poll")
	}
}

// TestAppJS_HistoryRecoversFromGaps guards the client-side half of issue
// #112 that is easiest to get wrong: a delta that doesn't line up with the
// locally held window (points evicted while the tab was hidden, a restarted
// server serving restored history, a failed request) must discard the local
// state and re-fetch the full window, not append blindly.
func TestAppJS_HistoryRecoversFromGaps(t *testing.T) {
	js := appJS(t)

	start := strings.Index(js, "function mergeHistory(")
	if start == -1 {
		t.Fatal("app.js: expected a mergeHistory() that merges a ?since= delta into the held window")
	}
	merge := js[start:]
	if end := strings.Index(merge, "\n  }\n"); end != -1 {
		merge = merge[:end]
	}
	for _, want := range []struct{ snippet, why string }{
		{"incoming.oldest <= held.newest", "reject a delta whose points aren't strictly newer than what is already held"},
		{"historyGapToleranceMs()", "reject a delta that starts after a gap, i.e. points were evicted before this client saw them"},
		{"invalid", "reject a delta (or a held window) with an unparseable timestamp"},
	} {
		if !strings.Contains(merge, want.snippet) {
			t.Errorf("app.js: mergeHistory should %s (missing %q)", want.why, want.snippet)
		}
	}

	poll := js[strings.Index(js, "async function pollHistory("):]
	if end := strings.Index(poll, "\n  }\n"); end != -1 {
		poll = poll[:end]
	}
	if !strings.Contains(poll, "historyPath(null)") {
		t.Error("app.js: pollHistory should fall back to a full-window fetch when the delta cannot be merged")
	}
	if !strings.Contains(poll, "historySince = null") {
		t.Error("app.js: pollHistory should reset the since marker on a failed request, so the next poll refetches the full window")
	}
	if !strings.Contains(js, "HISTORY_RESYNC_EVERY_POLLS") {
		t.Error("app.js: expected a periodic full-window re-sync, the only way to notice a history that was replaced rather than appended to")
	}
}

// TestAppJS_HistoryTrimmedToServerWindow guards the other half of holding
// history client-side: an accumulating local window must be trimmed to
// history_window_minutes, or a dashboard left open all day would keep every
// point it ever received and chart more than the server retains.
func TestAppJS_HistoryTrimmedToServerWindow(t *testing.T) {
	js := appJS(t)

	if !strings.Contains(js, "config.history_window_minutes") {
		t.Error("app.js: expected the local window to be bounded by the server's history_window_minutes (GET /api/v1/config)")
	}
	start := strings.Index(js, "function trimHistoryWindow(")
	if start == -1 {
		t.Fatal("app.js: expected a trimHistoryWindow() bounding the locally accumulated history")
	}
	if !strings.Contains(js, "return trimHistoryWindow(merged)") {
		t.Error("app.js: expected mergeHistory to trim the merged window, or it would grow without bound")
	}
}

// TestAppJS_HistoryOpenHABKeys_AC8 guards the dashboard's handling of the
// three openHAB series: merged, re-synced and trimmed like the other keys,
// but to the openHAB window rather than history_window_minutes.
func TestAppJS_HistoryOpenHABKeys_AC8(t *testing.T) {
	js := readAsset(t, "app.js")

	checkAssetParts(t, []assetCheck{
		{"app.js", js, []string{
			"const HISTORY_OPENHAB_KEYS = [", "'openhab_rss_bytes'", "'openhab_heap_used_bytes'", "'openhab_restarts'",
		}},
		{"forEachHistorySeries", jsFunctionBody(js, "function forEachHistorySeries("), []string{"HISTORY_OPENHAB_KEYS"}},
		{"mergeHistory", jsFunctionBody(js, "function mergeHistory("), []string{"HISTORY_OPENHAB_KEYS"}},
		{"trimHistoryWindow", jsFunctionBody(js, "function trimHistoryWindow("), []string{
			"HISTORY_OPENHAB_KEYS", "history_window_hours", "latestOpenHAB", "3600000",
		}},
	})
}

// historyDeltaBody is a ?since= answer holding one network point of the device
// at offset after fakeTime.
func historyDeltaBody(device string, offset time.Duration, v float64) string {
	return fmt.Sprintf(`{"network_rx_bytes_per_sec":{%q:[{"t":%q,"v":%g}]}}`, device, fakeTime.Add(offset).Format(time.RFC3339Nano), v)
}

// historySinceRequests returns the history requests made after the first n
// requests of the page.
func historySinceRequests(p *dashPage, n int) []string {
	var out []string
	for _, u := range p.requestURLs()[n:] {
		if strings.Contains(u, historyAPIPath) {
			out = append(out, u)
		}
	}
	return out
}

// TestBrowser_HistoryInheritedDeviceNames merges a ?since= delta of a device
// named like a member every object inherits (#358 AC5). The smallest
// production change: mergeHistory and trimHistoryWindow build each device map
// with Object.create(null) in place of {}.
func TestBrowser_HistoryInheritedDeviceNames(t *testing.T) {
	browser := newBrowser(t)
	for _, name := range inheritedNames {
		for _, held := range []bool{false, true} {
			label := "AC5 " + name + " new in delta"
			if held {
				label = "AC5 " + name + " held"
			}
			t.Run(label, func(t *testing.T) {
				prov := newFakeProvider()
				prov.hist.NetworkRxBytesPerSec = map[string][]collector.HistoryPoint{"eth0": fakeSeries(10, 20, 30)}
				if held {
					prov.hist.NetworkRxBytesPerSec[name] = fakeSeries(1, 2, 3)
				}
				p := openDashboard(t, browser, prov, dashSetup{})
				p.idle(t)

				p.answerAPI(t, historyAPIPath, historyDeltaBody(name, 10*time.Second, 5))
				p.fire(t, historyPollDelay)
				mark := len(p.requestURLs())
				p.fire(t, historyPollDelay)

				got := historySinceRequests(p, mark)
				want := historyAPIPath + "?since=" + url.QueryEscape(fakeTime.Add(10*time.Second).Format(time.RFC3339Nano))
				if len(got) == 0 || !strings.HasSuffix(got[0], want) {
					t.Errorf("history request after the merge = %v, want %q", got, want)
				}
			})
		}
	}
}
