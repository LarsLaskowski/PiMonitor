package web

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The guards of the openHAB card (issue #181) scan the committed assets for
// the polling, visibility and warning wiring the plan fixes.

// enclosingFunctionBody returns the body of the innermost `function`
// declaration of src that contains needle, or "" when there is none.
func enclosingFunctionBody(src, needle string) string {
	idx := strings.Index(src, needle)
	if idx < 0 {
		return ""
	}
	for pos := strings.LastIndex(src[:idx], "function "); pos >= 0; pos = strings.LastIndex(src[:pos], "function ") {
		if body := jsFunctionBody(src[pos:], "function "); strings.Contains(body, needle) {
			return body
		}
	}
	return ""
}

// assetCheck is one part of an asset that must contain every string of want.
type assetCheck struct {
	name string
	part string
	want []string
}

func checkAssetParts(t *testing.T, checks []assetCheck) {
	t.Helper()
	for _, c := range checks {
		if c.part == "" {
			t.Errorf("%s: not found", c.name)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(c.part, w) {
				t.Errorf("%s: expected %q", c.name, w)
			}
		}
	}
}

// checkAssetPartsAbsent fails for every string of want that a part contains.
func checkAssetPartsAbsent(t *testing.T, checks []assetCheck) {
	t.Helper()
	for _, c := range checks {
		for _, w := range c.want {
			if strings.Contains(c.part, w) {
				t.Errorf("%s: expected no %q", c.name, w)
			}
		}
	}
}

func TestAppJS_OpenHABPolling_AC12(t *testing.T) {
	js := readAsset(t, "app.js")

	checkAssetParts(t, []assetCheck{
		{"pollOpenHAB", jsFunctionBody(js, "async function pollOpenHAB("), []string{
			"if (openhabInFlight) return;", "openhabInFlight = true;", "finally", "openhabInFlight = false;",
			"fetchJSON('/api/v1/openhab')", "e.status === 401", "openAPIKeyModal()", "404",
		}},
		{"stopPolling", jsFunctionBody(js, "function stopPolling("), []string{"openhabTimer", "openhabTimer = null"}},
		{"wireVisibilityPolling", jsFunctionBody(js, "function wireVisibilityPolling("), []string{"void pollOpenHAB();"}},
		{"reloadAll", jsFunctionBody(js, "async function reloadAll("), []string{"pollOpenHAB()"}},
	})
	if !regexp.MustCompile(`openhabTimer = set(Timeout|Interval)\(`).MatchString(js) {
		t.Error("app.js: expected openhabTimer to be set with setTimeout or setInterval")
	}
}

func TestAppJS_OpenHABPendingRepoll_AC12(t *testing.T) {
	js := readAsset(t, "app.js")

	body := enclosingFunctionBody(js, "Math.max(60,")

	checkAssetParts(t, []assetCheck{
		{"openHAB poll interval (the function using Math.max(60, …))", body, []string{
			"'pending'", "config.poll_interval_seconds",
		}},
	})
}

func TestAppJS_OpenHABCardVisibility_AC12(t *testing.T) {
	js := readAsset(t, "app.js")
	html := readAsset(t, "index.html")
	cardDefs := ""
	if start := strings.Index(js, "const CARD_DEFS = ["); start >= 0 {
		cardDefs = js[start : start+strings.Index(js[start:], "];")]
	}

	checkAssetParts(t, []assetCheck{
		{"CARD_DEFS", cardDefs, []string{"{ id: 'openhab', domId: 'card-openhab', label: 'openHAB' }"}},
		{"applyLayout", jsFunctionBody(js, "function applyLayout("), []string{"'openhab'"}},
		{"applyOpenHABVisibility", jsFunctionBody(js, "function applyOpenHABVisibility("), []string{
			"applyDataCardVisibility('openhab', 'card-openhab',", "'not_installed'", "'pending'",
		}},
		{"applyDataCardVisibility", jsFunctionBody(js, "function applyDataCardVisibility("), []string{
			"getElementById(domId)", "e.id === id", "'hidden'",
		}},
		{"setCardVisible", jsFunctionBody(js, "function setCardVisible("), []string{"applyOpenHABVisibility("}},
		{"resetLayout", jsFunctionBody(js, "function resetLayout("), []string{"applyOpenHABVisibility("}},
	})
	if ids := cardDefIDs(cardDefs); len(ids) < 2 || ids[len(ids)-2] != "openhab" || ids[len(ids)-1] != "ups" {
		t.Errorf("app.js: CARD_DEFS ids = %v, want openhab second to last, followed only by ups (feature 306)", ids)
	}
	if !regexp.MustCompile(`<section class="card[^"]*\bhidden\b[^"]*" id="card-openhab">`).MatchString(html) {
		t.Error(`index.html: expected a <section class="card … hidden" id="card-openhab">, hidden until a qualifying answer`)
	}
	if strings.Index(html, `id="card-openhab"`) < strings.Index(html, `id="card-network"`) {
		t.Error("index.html: expected the openHAB card after the network card")
	}
}

// cardDefIDs returns the ids of the CARD_DEFS entries of defs, in order.
func cardDefIDs(defs string) []string {
	var ids []string
	for _, m := range regexp.MustCompile(`\bid: '([a-z]+)'`).FindAllStringSubmatch(defs, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func TestAppJS_OpenHABWarnClassDefined_AC13(t *testing.T) {
	js := readAsset(t, "app.js")
	css := readAsset(t, "style.css")

	checkAssetParts(t, []assetCheck{
		{"openHAB renderer (the function using 'card-warn')", enclosingFunctionBody(js, "'card-warn'"), []string{
			"'installed_not_running'", "'running_unreachable'", "not_online", "metric-warn", "textContent",
		}},
	})
	if !regexp.MustCompile(`\.card-warn\s*\{[^}]*var\(--warn\)`).MatchString(css) {
		t.Error("style.css: expected a .card-warn rule using var(--warn)")
	}
}

func TestAppJS_OpenHABTexts_AC13(t *testing.T) {
	js := readAsset(t, "app.js")

	checkAssetParts(t, []assetCheck{
		{"app.js", js, []string{
			"needs api_token", "api_token refused", "n/a", "Not running", "Not reachable", "Starting (start level ",
			"Process memory", "JVM heap", "% of RAM", "'Things offline: '",
		}},
	})
	checkAssetPartsAbsent(t, []assetCheck{
		{"app.js", js, []string{"Not-online Things"}},
	})
}

func TestAppJS_OpenHABRootRefusedStateText_AC13(t *testing.T) {
	js := readAsset(t, "app.js")

	checkAssetParts(t, []assetCheck{
		{"openhabStateText", jsFunctionBody(js, "function openhabStateText("), []string{
			"includes('root')", "openhabRefusedHint(",
		}},
		{"openhabRefusedHint", jsFunctionBody(js, "function openhabRefusedHint("), []string{
			"'api_token refused'", "'needs api_token'", "api_token_configured",
		}},
	})
}

func TestAppJS_OpenHABThingsToggle_AC13(t *testing.T) {
	js := readAsset(t, "app.js")
	toggle := jsFunctionBody(js, "function openhabThingsToggle(")
	render := jsFunctionBody(js, "function renderOpenHAB(")

	if !strings.Contains(js, "const OPENHAB_THINGS_KEY = 'pimonitor-openhab-things';") {
		t.Error("app.js: expected const OPENHAB_THINGS_KEY = 'pimonitor-openhab-things';")
	}
	checkAssetParts(t, []assetCheck{
		{"openhabThingsToggle", toggle, []string{
			"createElement('details')", "'Things offline: '", "'toggle'", "t.label || t.uid",
		}},
		{"renderOpenHAB", render, []string{"openhabThingsToggle("}},
	})
	checkAssetPartsAbsent(t, []assetCheck{
		{"openhabThingsToggle", toggle, []string{".status", ".description", "innerHTML"}},
		{"renderOpenHAB", render, []string{"t.uid"}},
	})
}

func TestAppJS_OpenHABChart_AC7(t *testing.T) {
	js := readAsset(t, "app.js")
	render := jsFunctionBody(js, "function renderOpenHAB(")
	history := jsFunctionBody(js, "function renderHistory(")
	redraw := jsFunctionBody(js, "function redrawSparklines(")
	drawer := enclosingFunctionBody(js, "drawTimeChart(")

	checkAssetParts(t, []assetCheck{
		{"renderOpenHAB", render, []string{
			"openhab-history", "openhab-chart", "openhab-legend", "legend-swatch", "legend-rss", "legend-heap",
			"'RSS'", "'Heap used'", "'Memory history'", "fmtBytes(", "textContent", "openhabThingsToggle(",
		}},
		{"renderHistory", history, []string{"renderOpenHAB(latestOpenHAB)", "'pending'", "'not_installed'"}},
		{"drawTimeChart caller", drawer, []string{
			"openhab_rss_bytes", "openhab_heap_used_bytes", "openhab_restarts", "poll_interval_seconds", "1.5",
			"themeColor(colors[line.key], canvas)", "--accent", "--muted", "--warn",
		}},
	})
	checkAssetPartsAbsent(t, []assetCheck{
		{"renderOpenHAB", render, []string{"innerHTML"}},
		{"drawTimeChart caller", drawer, []string{"innerHTML"}},
	})
	if !strings.Contains(strings.ToLower(redraw), "openhab") {
		t.Error("redrawSparklines: expected the openHAB chart to be redrawn there (history poll, theme, layout reveal)")
	}
	if !regexp.MustCompile(`length >= 2`).MatchString(js[strings.Index(js, "---- openHAB card"):]) {
		t.Error("app.js: expected the block to exist only with at least two points (length >= 2) in the openHAB section")
	}
	if !regexp.MustCompile(`legend-rss[\s\S]*legend-heap`).MatchString(render + drawer) {
		t.Error("app.js: expected the RSS legend entry before the Heap used entry")
	}
	// The label and the legend are built by renderOpenHAB only, so the card
	// is rebuilt when the chart's signature (line keys and largest value)
	// changes, not only when the chart appears or disappears.
	if !strings.Contains(strings.ToLower(history), "signature") {
		t.Error("renderHistory: expected a comparison of the chart signature (line keys and largest value) before and after the new history, so the label and legend never disagree with the drawn chart")
	}
}

// openhabRowView is what one row of the openHAB card renders: its value text
// and its fill ("" without a bar, "0" or "nonzero" by the rendered width).
type openhabRowView struct {
	Text string `json:"text"`
	Fill string `json:"fill"`
}

// openhabView is the openHAB card as rendered: the state line and the rows by
// name.
type openhabView struct {
	State string                    `json:"state"`
	Rows  map[string]openhabRowView `json:"rows"`
}

const openhabViewJS = `(() => {
  __pm.finish();
  const body = document.getElementById('openhab-body');
  const rows = {};
  body.querySelectorAll('.bar-row').forEach(row => {
    const fill = row.querySelector('.bar-fill');
    rows[row.querySelector('.bar-name').textContent] = {
      text: row.querySelector('.bar-pct').textContent,
      fill: fill ? (fill.getBoundingClientRect().width === 0 ? '0' : 'nonzero') : '',
    };
  });
  return { state: body.firstElementChild.textContent, rows };
})()`

// ohAbsent marks a key a test removes from the openHAB answer.
type ohAbsent struct{}

// openhabBody returns the openHAB answer of the fake (with its 120 s poll
// interval and a state line marker as version) after edit changed it.
func openhabBody(t *testing.T, marker string, edit func(m map[string]any)) string {
	t.Helper()
	m := map[string]any{
		"state":                 "ok",
		"poll_interval_seconds": 120,
		"history_window_hours":  24,
		"api_token_configured":  true,
		"version":               marker,
		"uptime_seconds":        3600,
		"items_count":           42,
		"addons_installed":      7,
		"process":               map[string]any{"pid": 812, "rss_bytes": 420 << 20, "rss_percent_of_ram": 12.5},
		"jvm":                   map[string]any{"heap_used_bytes": 210 << 20, "heap_total_bytes": 512 << 20},
		"things":                map[string]any{"total": 5, "by_status": map[string]any{"ONLINE": 5}, "not_online": []any{}},
	}
	edit(m)
	for k, v := range m {
		if _, ok := v.(ohAbsent); ok {
			delete(m, k)
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("encode openHAB answer: %v", err)
	}
	return string(data)
}

// ohCase is one subtest: the edit of the answer and the expected rows.
type ohCase struct {
	name  string
	edit  func(m map[string]any)
	state string // expected state line; empty for "Running · <marker>"
	rows  map[string]openhabRowView
}

// ohSet edits the key of the object at path (a top-level key when sub is
// empty); a value of ohAbsent{} removes it.
func ohSet(key, sub string, v any) func(m map[string]any) {
	return func(m map[string]any) {
		if sub == "" {
			m[key] = v
			return
		}
		obj := m[key].(map[string]any)
		if _, ok := v.(ohAbsent); ok {
			delete(obj, sub)
			return
		}
		obj[sub] = v
	}
}

// ohNonNumbers are the values of a key that is not a finite number.
var ohNonNumbers = []struct {
	name string
	v    any
}{{"null", nil}, {"string", "x"}, {"numeric string", "97"}}

// runOpenHABCase answers the openHAB poll with the edited answer, fires it and
// compares the card with the case.
func runOpenHABCase(t *testing.T, p *dashPage, n int, c ohCase) {
	t.Helper()
	marker := fmt.Sprintf("probe-340-%d", n)
	p.answerAPI(t, pathOpenHAB, openhabBody(t, marker, c.edit))
	p.fire(t, 120000)
	got := evalJS[openhabView](t, p, openhabViewJS)
	wantState := c.state
	if wantState == "" {
		wantState = "Running · " + marker
	}
	if got.State != wantState {
		t.Errorf("state line = %q, want %q", got.State, wantState)
	}
	for name, want := range c.rows {
		if g := got.Rows[name]; g != want {
			t.Errorf("row %q = %+v, want %+v", name, g, want)
		}
	}
}

// ohRow returns the expected rows map of one row.
func ohRow(name, text, fill string) map[string]openhabRowView {
	return map[string]openhabRowView{name: {Text: text, Fill: fill}}
}

// openhabCases builds the cases of every criterion.
func openhabCases() []ohCase {
	const dash = "\u2013"
	var cases []ohCase
	for _, nn := range ohNonNumbers {
		cases = append(cases,
			ohCase{name: "AC1 rss_percent_of_ram " + nn.name, edit: ohSet("process", "rss_percent_of_ram", nn.v), rows: ohRow("Process memory", "420 MB ("+dash+" % of RAM)", "")},
			ohCase{name: "AC2 uptime_seconds " + nn.name, edit: ohSet("uptime_seconds", "", nn.v), rows: ohRow("Uptime", dash, "")},
			ohCase{name: "AC3 items_count " + nn.name, edit: ohSet("items_count", "", nn.v), rows: ohRow("Items", dash, "")},
			ohCase{name: "AC3 addons_installed " + nn.name, edit: ohSet("addons_installed", "", nn.v), rows: ohRow("Add-ons", dash, "")},
			ohCase{name: "AC4 heap_used_bytes " + nn.name, edit: ohSet("jvm", "heap_used_bytes", nn.v), rows: ohRow("JVM heap", dash+" / 512 MB", "0")},
			ohCase{name: "AC5 start_level " + nn.name, edit: ohSet("start_level", "", nn.v)},
			ohCase{name: "AC6 OFFLINE count " + nn.name, edit: ohThings(map[string]any{"ONLINE": 5, "OFFLINE": nn.v}), rows: ohRow("Things", "5 ONLINE", "")},
			ohCase{name: "AC6 ONLINE count " + nn.name, edit: ohThings(map[string]any{"ONLINE": nn.v}), rows: ohRow("Things", "0 Things", "")},
		)
	}
	return append(cases,
		ohCase{name: "AC1 rss_percent_of_ram absent", edit: ohSet("process", "rss_percent_of_ram", ohAbsent{}), rows: ohRow("Process memory", "420 MB", "")},
		ohCase{name: "AC1 rss_percent_of_ram 12.5", edit: ohSet("process", "rss_percent_of_ram", 12.5), rows: ohRow("Process memory", "420 MB (12.5 % of RAM)", "")},
		ohCase{name: "AC2 uptime_seconds absent", edit: ohSet("uptime_seconds", "", ohAbsent{}), rows: ohRow("Uptime", "n/a", "")},
		ohCase{name: "AC2 uptime_seconds 3600", edit: ohSet("uptime_seconds", "", 3600), rows: ohRow("Uptime", "1h 0m", "")},
		ohCase{name: "AC3 items_count absent", edit: ohSet("items_count", "", ohAbsent{}), rows: ohRow("Items", "n/a", "")},
		ohCase{name: "AC3 items_count 42", edit: ohSet("items_count", "", 42), rows: ohRow("Items", "42", "")},
		ohCase{name: "AC3 addons_installed absent", edit: ohSet("addons_installed", "", ohAbsent{}), rows: ohRow("Add-ons", "n/a", "")},
		ohCase{name: "AC3 addons_installed 42", edit: ohSet("addons_installed", "", 42), rows: ohRow("Add-ons", "42", "")},
		ohCase{name: "AC4 heap_total_bytes numeric string", edit: ohSet("jvm", "heap_total_bytes", "97"), rows: ohRow("JVM heap", "210 MB / "+dash, "0")},
		ohCase{name: "AC4 heap_total_bytes null", edit: ohSet("jvm", "heap_total_bytes", nil), rows: ohRow("JVM heap", "n/a", "")},
		ohCase{name: "AC4 heap_total_bytes string", edit: ohSet("jvm", "heap_total_bytes", "x"), rows: ohRow("JVM heap", "n/a", "")},
		ohCase{name: "AC4 both heap sizes finite", edit: ohSet("jvm", "heap_used_bytes", 210<<20), rows: ohRow("JVM heap", "210 MB / 512 MB", "nonzero")},
		ohCase{name: "AC5 start_level 80", edit: ohSet("start_level", "", 80), state: "Starting (start level 80)"},
		ohCase{name: "AC6 both counts finite", edit: ohThings(map[string]any{"ONLINE": 5, "OFFLINE": 2}), rows: ohRow("Things", "5 ONLINE \u00b7 2 OFFLINE", "")},
	)
}

// ohThings sets things.by_status.
func ohThings(byStatus map[string]any) func(m map[string]any) {
	return ohSet("things", "by_status", byStatus)
}

// TestBrowser_OpenHABNonNumber answers the openHAB poll with values that are
// not finite numbers (#340 AC1 to AC6): the whole card renders, a dash stands
// for the value, and absent and finite values render as before. Every subtest
// keeps the poll interval of 120 s, so the next one fires the same timer.
func TestBrowser_OpenHABNonNumber(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	p.idle(t)
	for i, c := range openhabCases() {
		t.Run(c.name, func(t *testing.T) {
			runOpenHABCase(t, p, i, c)
		})
	}
}

// ohThingsView is what the openHAB card shows of its Things toggle.
type ohThingsView struct {
	State   string   `json:"state"`
	Toggles int      `json:"toggles"`
	Summary string   `json:"summary"`
	Lines   []string `json:"lines"`
	Warn    bool     `json:"warn"`
}

const ohThingsViewJS = `(() => {
  __pm.finish();
  const body = document.getElementById('openhab-body');
  const toggle = body.querySelector('.openhab-things');
  return {
    state: body.firstElementChild.textContent,
    toggles: body.querySelectorAll('.openhab-things').length,
    summary: toggle ? toggle.querySelector('summary').textContent : '',
    lines: Array.from(body.querySelectorAll('.openhab-thing')).map(e => e.textContent),
    warn: document.getElementById('card-openhab').classList.contains('card-warn'),
  };
})()`

// TestBrowser_OpenHABThingsNotOnlineMalformed answers the openHAB poll with a
// things.not_online that holds elements that are not objects, or is not an
// array (#356 AC3). The smallest production change: renderOpenHAB reads
// objectItems(st.things?.not_online), a helper that keeps only the elements
// that are objects of an array and returns an empty list otherwise, so the
// toggle, its count and card-warn agree.
func TestBrowser_OpenHABThingsNotOnlineMalformed(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	p.idle(t)
	cases := []ohThingsCase{
		{"null only", `[null]`, nil},
		{"mixed", `[null, "x", 5, true, [], {"uid":"zwave:a","label":"Lamp"}, {"uid":"zwave:b","label":""}]`, []string{"Lamp", "zwave:b"}},
		{"string", `"abc"`, nil},
		{"object with length", `{"length":2}`, nil},
		{"object", `{}`, nil},
		{"number", `5`, nil},
		{"true", `true`, nil},
	}
	for i, c := range cases {
		t.Run("AC3 "+c.name, func(t *testing.T) {
			marker := fmt.Sprintf("probe-356-oh-%d", i)
			raw := json.RawMessage(c.notOnline)
			p.answerAPI(t, pathOpenHAB, openhabBody(t, marker, ohSet("things", "not_online", raw)))
			p.fire(t, 120000)
			checkOpenHABThingsView(t, evalJS[ohThingsView](t, p, ohThingsViewJS), marker, c.lines)
		})
	}
}

// ohThingsCase is one malformed things.not_online payload of
// TestBrowser_OpenHABThingsNotOnlineMalformed and the lines the card must show.
type ohThingsCase struct {
	name, notOnline string
	lines           []string
}

// checkOpenHABThingsView asserts the card state, the Things toggle, its
// summary and its lines against the marker and lines expected; lines is nil
// when the toggle must be absent.
func checkOpenHABThingsView(t *testing.T, got ohThingsView, marker string, lines []string) {
	t.Helper()
	if want := "Running · " + marker; got.State != want {
		t.Errorf("state line = %q, want %q", got.State, want)
	}
	wantToggles := 0
	if lines != nil {
		wantToggles = 1
	}
	if got.Toggles != wantToggles || got.Warn != (wantToggles == 1) {
		t.Errorf("toggles = %d, card-warn = %v, want %d and %v", got.Toggles, got.Warn, wantToggles, wantToggles == 1)
	}
	if lines != nil && got.Summary != fmt.Sprintf("Things offline: %d", len(lines)) {
		t.Errorf("summary = %q, want %q", got.Summary, fmt.Sprintf("Things offline: %d", len(lines)))
	}
	sameLines := slices.Equal(got.Lines, lines) || (len(got.Lines) == 0 && len(lines) == 0)
	if !sameLines {
		t.Errorf(".openhab-thing lines = %q, want %q", got.Lines, lines)
	}
}
