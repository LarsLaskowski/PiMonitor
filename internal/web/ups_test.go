package web

import (
	"fmt"
	"slices"
	"testing"

	"github.com/larslaskowski/pimonitor/internal/collector"
)

// The browser tests of the UPS card (feature 306, AC9 to AC11) serve a
// snapshot whose "ups" object the test sets, fire the metrics poll and read
// the card back from the DOM: its visibility, its status line with its level,
// its rows with their value text and level, and the card's warning state.

// upsDash is the text of a displayed value that is absent.
const upsDash = "–"

// upsMetricsPoll is the delay of the page's metrics poll (5 s in the fake config).
const upsMetricsPoll = 5000

// setUPS sets the "ups" object of the snapshot.
func (f *fakeProvider) setUPS(st collector.UPSStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snap.UPS = st
}

// upsNum returns a pointer to v, for the optional values of collector.UPSStatus.
func upsNum(v float64) *float64 { return &v }

// upsRowView is one row of the UPS card: its value text, the level of the
// value text and the level of its bar fill ("" without a bar).
type upsRowView struct {
	Text  string `json:"text"`
	Level string `json:"level"`
	Fill  string `json:"fill"`
}

// upsView is the UPS card as rendered.
type upsView struct {
	Hidden      bool                  `json:"hidden"`
	Warn        bool                  `json:"warn"`
	Status      string                `json:"status"`
	StatusLevel string                `json:"statusLevel"`
	StatusTile  bool                  `json:"statusTile"`
	RowCount    int                   `json:"rowCount"`
	Rows        map[string]upsRowView `json:"rows"`
	Markup      int                   `json:"markup"`
}

// upsViewJS reads the UPS card. A level is "crit" or "warn" when the element
// carries metric-crit or metric-warn, else "ok". The status line is the first
// child of #ups-body.
const upsViewJS = `(() => {
  __pm.finish();
  const card = document.getElementById('card-ups');
  const body = document.getElementById('ups-body');
  const lvl = el => !el ? '' : el.classList.contains('metric-crit') ? 'crit' : el.classList.contains('metric-warn') ? 'warn' : 'ok';
  const rows = {};
  body.querySelectorAll('.bar-row').forEach(row => {
    const name = row.querySelector('.bar-name');
    const value = row.querySelector('.bar-pct');
    rows[name ? name.textContent : ''] = {
      text: value ? value.textContent : '',
      level: lvl(value),
      fill: lvl(row.querySelector('.bar-fill')),
    };
  });
  const first = body.firstElementChild;
  return {
    hidden: card.classList.contains('hidden'),
    warn: card.classList.contains('card-warn'),
    status: first ? first.textContent : '',
    statusLevel: lvl(first),
    statusTile: !!first && first.classList.contains('text-tile-value'),
    rowCount: body.querySelectorAll('.bar-row').length,
    rows,
    markup: body.querySelectorAll('img, b, script').length,
  };
})()`

// openUPSPage opens the dashboard with the UPS object st and the stored
// entries (nil for none) and returns the page and its provider.
func openUPSPage(t *testing.T, st collector.UPSStatus, entries map[string]string) (*dashPage, *fakeProvider) {
	t.Helper()
	browser := newBrowser(t)
	prov := newFakeProvider()
	prov.setUPS(st)
	p := openDashboard(t, browser, prov, dashSetup{Entries: entries})
	p.idle(t)
	return p, prov
}

// pollUPS serves st, fires the metrics poll and returns the card.
func pollUPS(t *testing.T, p *dashPage, prov *fakeProvider, st collector.UPSStatus) upsView {
	t.Helper()
	prov.setUPS(st)
	p.fire(t, upsMetricsPoll)
	return evalJS[upsView](t, p, upsViewJS)
}

// upsOK returns an ok UPS object with the flags and a charge of 87 %, a
// runtime of 1800 s and a load of 12 %, without thresholds.
func upsOK(flags ...string) collector.UPSStatus {
	return collector.UPSStatus{
		State:                 collector.UPSStateOK,
		Name:                  "myups",
		StatusFlags:           flags,
		BatteryChargePercent:  upsNum(87),
		BatteryRuntimeSeconds: upsNum(1800),
		LoadPercent:           upsNum(12),
	}
}

// upsStateCase is one UPS state and whether it shows the card.
type upsStateCase struct {
	state collector.UPSStatus
	shown bool
}

func upsStateCases() []upsStateCase {
	return []upsStateCase{
		{upsOK("OL"), true},
		{collector.UPSStatus{State: collector.UPSStateUnreachable}, true},
		{collector.UPSStatus{State: collector.UPSStateError, Error: "DATA-STALE"}, true},
		{collector.UPSStatus{State: collector.UPSStateDisabled}, false},
		{collector.UPSStatus{State: collector.UPSStatePending}, false},
	}
}

// requireUPSHidden fails unless the card's hidden state is hidden.
func requireUPSHidden(t *testing.T, what string, got upsView, hidden bool) {
	t.Helper()
	if got.Hidden != hidden {
		t.Errorf("%s: #card-ups hidden = %v, want %v", what, got.Hidden, hidden)
	}
}

// upsLayoutView is the UPS entry of the layout dialog and the card.
type upsLayoutView struct {
	IDs    []string `json:"ids"`
	Label  string   `json:"label"`
	Hidden bool     `json:"hidden"`
}

// upsLayoutJS opens the layout dialog, runs act (JS statements) and reads the
// dialog's card ids, the label of the UPS entry and the card's hidden class.
const upsLayoutJS = `(() => {
  if (!document.getElementById('layout-modal').open) document.getElementById('layout-toggle').click();
  const box = () => document.querySelector('.layout-item[data-card-id="ups"] input[type=checkbox]');
  %s
  const item = document.querySelector('.layout-item[data-card-id="ups"]');
  return {
    ids: Array.from(document.querySelectorAll('.layout-item')).map(li => li.dataset.cardId),
    label: item ? item.querySelector('.layout-item-label span').textContent : '',
    hidden: document.getElementById('card-ups').classList.contains('hidden'),
  };
})()`

// upsLayout runs act in the layout dialog and returns what upsLayoutJS reads.
func upsLayout(t *testing.T, p *dashPage, act string) upsLayoutView {
	t.Helper()
	return evalJS[upsLayoutView](t, p, fmt.Sprintf(upsLayoutJS, act))
}

// TestAppJS_UPSCardVisibility_AC9 checks that the UPS card is shown exactly
// while ups.state is ok, unreachable or error and its layout preference is
// visible, that a preference toggled and a layout reset in the dialog take
// effect with no new poll, and that the dialog lists it as "ups" after
// openHAB. The smallest change that passes: applyUPSVisibility qualifies on
// the latest snapshot's ups.state being ok, unreachable or error.
func TestAppJS_UPSCardVisibility_AC9(t *testing.T) {
	t.Run("AC9 with the preference visible the card follows the state", func(t *testing.T) {
		p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
		for _, c := range upsStateCases() {
			requireUPSHidden(t, "state "+c.state.State, pollUPS(t, p, prov, c.state), !c.shown)
		}
	})

	t.Run("AC9 with the preference hidden no state shows the card", func(t *testing.T) {
		stored := map[string]string{"pimonitor-layout": `[{"id":"ups","visible":false}]`}
		p, prov := openUPSPage(t, upsOK("OL"), stored)
		for _, c := range upsStateCases() {
			requireUPSHidden(t, "state "+c.state.State, pollUPS(t, p, prov, c.state), true)
		}
	})

	t.Run("AC9 the dialog lists ups after openHAB and its toggle and the reset apply with no poll", func(t *testing.T) {
		p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
		requireUPSHidden(t, "after an ok poll", pollUPS(t, p, prov, upsOK("OL")), false)
		calls := len(p.apiCalls(t))

		opened := upsLayout(t, p, "")
		if n := len(opened.IDs); n < 2 || !slices.Equal(opened.IDs[n-2:], []string{"openhab", "ups"}) || opened.Label != "UPS" {
			t.Errorf("layout dialog ids = %v, UPS label = %q, want ... openhab, ups last and the label %q", opened.IDs, opened.Label, "UPS")
		}
		steps := []struct {
			name, act string
			hidden    bool
		}{
			{"preference unchecked", "box().click();", true},
			{"preference checked again", "box().click();", false},
			{"preference unchecked once more", "box().click();", true},
			{"layout reset", "document.getElementById('layout-reset').click();", false},
		}
		for _, s := range steps {
			if got := upsLayout(t, p, s.act); got.Hidden != s.hidden {
				t.Errorf("%s: #card-ups hidden = %v, want %v", s.name, got.Hidden, s.hidden)
			}
		}
		if got := len(p.apiCalls(t)); got != calls {
			t.Errorf("API calls after the dialog steps = %d, want %d (no new poll)", got, calls)
		}
	})
}

// upsStatusCase is one set of status flags, the status line it reads and its level.
type upsStatusCase struct {
	flags []string
	line  string
	level string
}

func upsStatusCases() []upsStatusCase {
	return []upsStatusCase{
		{[]string{"OL"}, "On Line (OL)", "ok"},
		{[]string{"OL", "CHRG"}, "On Line (OL CHRG)", "ok"},
		{[]string{"OB", "DISCHRG"}, "On Battery (OB DISCHRG)", "warn"},
		{[]string{"OB", "LB"}, "Low Battery (OB LB)", "crit"},
		{[]string{"LB"}, "Low Battery (LB)", "crit"},
		{[]string{"OL", "LB"}, "On Line (OL LB)", "warn"},
		{[]string{"OL", "FSD"}, "On Line (OL FSD)", "crit"},
		{[]string{"FSD"}, "Unknown (FSD)", "crit"},
		{[]string{"OL", "RB"}, "On Line (OL RB)", "warn"},
		{[]string{"OL", "OVER"}, "On Line (OL OVER)", "warn"},
		{[]string{"OL", "BYPASS"}, "On Line (OL BYPASS)", "warn"},
		{[]string{"OL", "OFF"}, "On Line (OL OFF)", "warn"},
		{[]string{"OL", "ALARM"}, "On Line (OL ALARM)", "warn"},
		{[]string{"OB", "OL"}, "On Battery (OB OL)", "warn"},
		{[]string{"CAL"}, "Unknown (CAL)", "warn"},
		{nil, "Unknown", "warn"},
	}
}

// checkUPSStatus compares the status line, its level and the card's warning
// state with the case.
func checkUPSStatus(t *testing.T, got upsView, line, level string) {
	t.Helper()
	if got.Hidden || !got.StatusTile {
		t.Errorf("card hidden = %v, status line .text-tile-value = %v, want a shown card with a .text-tile-value status line", got.Hidden, got.StatusTile)
	}
	if got.Status != line || got.StatusLevel != level {
		t.Errorf("status line = %q at %q, want %q at %q", got.Status, got.StatusLevel, line, level)
	}
	if wantWarn := level != "ok"; got.Warn != wantWarn {
		t.Errorf("#card-ups card-warn = %v, want %v", got.Warn, wantWarn)
	}
}

// TestAppJS_UPSStatusLine_AC10 checks the status line of S3: the label from
// OL, OB and LB, the flags in parentheses as received, and the level. The
// smallest change that passes: renderUPS builds a .text-tile-value line from
// a label and level function of the flags and toggles card-warn.
func TestAppJS_UPSStatusLine_AC10(t *testing.T) {
	p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
	for _, c := range upsStatusCases() {
		t.Run(fmt.Sprintf("AC10 flags %v", c.flags), func(t *testing.T) {
			checkUPSStatus(t, pollUPS(t, p, prov, upsOK(c.flags...)), c.line, c.level)
		})
	}
}

// upsValueCase is one UPS object and the rows it renders by name.
type upsValueCase struct {
	name string
	st   collector.UPSStatus
	rows map[string]upsRowView
}

// upsWith returns an ok UPS object with flags OL and the given values; a nil
// pointer leaves a value absent.
func upsWith(charge, warning, low, runtime, runtimeLow, load *float64) collector.UPSStatus {
	return collector.UPSStatus{
		State:                       collector.UPSStateOK,
		StatusFlags:                 []string{"OL"},
		BatteryChargePercent:        charge,
		BatteryChargeWarningPercent: warning,
		BatteryChargeLowPercent:     low,
		BatteryRuntimeSeconds:       runtime,
		BatteryRuntimeLowSeconds:    runtimeLow,
		LoadPercent:                 load,
	}
}

// battery returns the expected Battery row: its text, with the value and the
// bar at level.
func battery(text, level string) map[string]upsRowView {
	return map[string]upsRowView{"Battery": {Text: text, Level: level, Fill: level}}
}

func upsValueCases() []upsValueCase {
	w, l := upsNum(50), upsNum(20)
	rt, rl := upsNum(1800), upsNum(300)
	ld := upsNum(12)
	return []upsValueCase{
		{"charge above the warning value", upsWith(upsNum(51), w, l, rt, rl, ld), battery("51 %", "ok")},
		{"charge at the warning value", upsWith(upsNum(50), w, l, rt, rl, ld), battery("50 %", "warn")},
		{"charge above the low value", upsWith(upsNum(21), w, l, rt, rl, ld), battery("21 %", "warn")},
		{"charge at the low value", upsWith(upsNum(20), w, l, rt, rl, ld), battery("20 %", "crit")},
		{"charge below the low value", upsWith(upsNum(5), w, l, rt, rl, ld), battery("5 %", "crit")},
		{"no thresholds", upsWith(upsNum(10), nil, nil, rt, rl, ld), battery("10 %", "ok")},
		{"only the warning value", upsWith(upsNum(10), w, nil, rt, rl, ld), battery("10 %", "warn")},
		{"only the low value, charge below it", upsWith(upsNum(10), nil, l, rt, rl, ld), battery("10 %", "crit")},
		{"only the low value, charge above it", upsWith(upsNum(30), nil, l, rt, rl, ld), battery("30 %", "ok")},
		{"runtime at the low value", upsWith(upsNum(87), w, l, upsNum(300), rl, ld),
			map[string]upsRowView{"Runtime": {Text: "5 min", Level: "crit"}}},
		{"runtime above the low value", upsWith(upsNum(87), w, l, upsNum(301), rl, ld),
			map[string]upsRowView{"Runtime": {Text: "5 min", Level: "ok"}}},
		{"runtime without a low value", upsWith(upsNum(87), w, l, upsNum(10), nil, ld),
			map[string]upsRowView{"Runtime": {Text: "10 s", Level: "ok"}}},
		{"load has no level", upsWith(upsNum(87), w, l, rt, rl, upsNum(99)),
			map[string]upsRowView{"Load": {Text: "99 %", Level: "ok", Fill: "ok"}}},
		{"absent values show a dash", upsWith(nil, w, l, nil, rl, nil), map[string]upsRowView{
			"Battery": {Text: upsDash, Level: "ok"},
			"Runtime": {Text: upsDash, Level: "ok"},
			"Load":    {Text: upsDash, Level: "ok"},
		}},
	}
}

// checkUPSRows compares the named rows with want; a want without a fill
// leaves the bar unchecked.
func checkUPSRows(t *testing.T, got upsView, want map[string]upsRowView) {
	t.Helper()
	for name, w := range want {
		g, ok := got.Rows[name]
		if !ok {
			t.Errorf("row %q missing, rows = %+v", name, got.Rows)
			continue
		}
		if w.Fill == "" {
			g.Fill = ""
		}
		if g != w {
			t.Errorf("row %q = %+v, want %+v", name, g, w)
		}
	}
}

// TestAppJS_UPSValueLevels_AC10 checks the rows Battery, Runtime and Load:
// the charge and its bar colored by S4 (no color from an absent threshold),
// the runtime colored by battery.runtime.low, the load without a level and a
// dash for an absent value. The smallest change that passes: renderUPS
// appends three statRow rows and sets metric-warn or metric-crit on the
// charge and runtime value text and on the charge bar.
func TestAppJS_UPSValueLevels_AC10(t *testing.T) {
	p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
	for _, c := range upsValueCases() {
		t.Run("AC10 "+c.name, func(t *testing.T) {
			got := pollUPS(t, p, prov, c.st)
			if got.RowCount != 3 {
				t.Errorf("rows = %d, want 3 (Battery, Runtime, Load)", got.RowCount)
			}
			checkUPSRows(t, got, c.rows)
		})
	}
}

// TestAppJS_UPSFailureTexts_AC10 checks that unreachable and error show the
// texts of E1 and E2 in the warning state and no rows, also right after an
// ok poll. The smallest change that passes: renderUPS writes "Not reachable"
// or "Error: " + code as a metric-warn status line and no rows.
func TestAppJS_UPSFailureTexts_AC10(t *testing.T) {
	p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
	cases := []struct {
		name string
		st   collector.UPSStatus
		line string
	}{
		{"unreachable", collector.UPSStatus{State: collector.UPSStateUnreachable}, "Not reachable"},
		{"error DATA-STALE", collector.UPSStatus{State: collector.UPSStateError, Error: "DATA-STALE"}, "Error: DATA-STALE"},
		{"error INVALID-RESPONSE", collector.UPSStatus{State: collector.UPSStateError, Error: "INVALID-RESPONSE"}, "Error: INVALID-RESPONSE"},
	}
	for _, c := range cases {
		t.Run("AC10 "+c.name+" after an ok poll", func(t *testing.T) {
			pollUPS(t, p, prov, upsOK("OL"))
			got := pollUPS(t, p, prov, c.st)
			checkUPSStatus(t, got, c.line, "warn")
			if got.RowCount != 0 {
				t.Errorf("rows = %d, want 0 (no values in state %s)", got.RowCount, c.st.State)
			}
		})
	}
}

// TestAppJS_UPSTextOnlyViaTextContent_AC10 serves flags and an error code that
// hold markup and checks that the card shows them as text and creates no
// element from them. The smallest change that passes: renderUPS sets every
// text through textContent.
func TestAppJS_UPSTextOnlyViaTextContent_AC10(t *testing.T) {
	const markup = "<img src=x><b>OL</b>"
	p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
	cases := []struct {
		name string
		st   collector.UPSStatus
		line string
	}{
		{"flags", upsOK(markup), "Unknown (" + markup + ")"},
		{"error code", collector.UPSStatus{State: collector.UPSStateError, Error: markup}, "Error: " + markup},
	}
	for _, c := range cases {
		t.Run("AC10 "+c.name+" with markup render as text", func(t *testing.T) {
			got := pollUPS(t, p, prov, c.st)
			checkUPSStatus(t, got, c.line, "warn")
			if got.Markup != 0 {
				t.Errorf("#ups-body holds %d img/b/script elements, want 0", got.Markup)
			}
		})
	}
}

// TestAppJS_UPSRuntimeFormat_AC11 checks the runtime text: "<s> s" below 60 s,
// "<m> min" below one hour, "<h> h <m> min" from one hour on, rounded down,
// a dash for a negative runtime, and a charge above 100 shown as its number.
// The smallest change that passes: fmtRuntime floors the seconds and formats
// them in those three ranges, with a dash below zero.
func TestAppJS_UPSRuntimeFormat_AC11(t *testing.T) {
	p, prov := openUPSPage(t, collector.UPSStatus{State: collector.UPSStatePending}, nil)
	cases := []struct {
		seconds float64
		want    string
	}{
		{0, "0 s"},
		{59, "59 s"},
		{59.9, "59 s"},
		{60, "1 min"},
		{119, "1 min"},
		{3599, "59 min"},
		{3599.9, "59 min"},
		{3600, "1 h 0 min"},
		{3661, "1 h 1 min"},
		{7322, "2 h 2 min"},
		{86400, "24 h 0 min"},
		{-1, upsDash},
		{-0.5, upsDash},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("AC11 runtime %v s", c.seconds), func(t *testing.T) {
			st := upsOK("OL")
			st.BatteryRuntimeSeconds = upsNum(c.seconds)
			checkUPSRows(t, pollUPS(t, p, prov, st), map[string]upsRowView{"Runtime": {Text: c.want, Level: "ok"}})
		})
	}
	t.Run("AC11 a charge above 100 shows its number", func(t *testing.T) {
		st := upsOK("OL")
		st.BatteryChargePercent = upsNum(150)
		got := pollUPS(t, p, prov, st)
		if g := got.Rows["Battery"].Text; g != "150 %" {
			t.Errorf("Battery = %q, want %q", g, "150 %")
		}
	})
}
