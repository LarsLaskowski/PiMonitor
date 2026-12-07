package web

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/chromedp"

	"github.com/larslaskowski/pimonitor/internal/collector"
)

// The tests of the caption under the CPU Usage and Temperature sparklines
// (issue #222, specs/feature-222-sparkline-caption). They rely on the markup
// contract of the plan: a <p class="spark-caption"> with the id
// cpu-sparkline-caption / temp-sparkline-caption directly after each canvas,
// holding <span class="spark-span"> and <span class="spark-range"> in that
// order, and the canvas attributes role, aria-label and aria-describedby.

const (
	cpuCaptionID  = "cpu-sparkline-caption"
	tempCaptionID = "temp-sparkline-caption"
	// historyAPIPath is the path of the history poll.
	historyAPIPath = "/api/v1/metrics/history"
	// historyPollDelay is the delay of the history timer (ms).
	historyPollDelay = 60000
)

// sparkSelectors are the two canvases whose captions are under test.
var sparkSelectors = []string{"#cpu-sparkline", "#temp-sparkline"}

// rectJS is a bounding box as the page reports it.
type rectJS struct {
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Height float64 `json:"height"`
}

// captionView is what the page shows of one caption.
type captionView struct {
	Exists      bool    `json:"exists"`
	Span        string  `json:"span"`
	Range       string  `json:"range"`
	Text        string  `json:"text"`
	Hidden      bool    `json:"hidden"`
	AfterCanvas bool    `json:"afterCanvas"`
	Box         *rectJS `json:"box"`
	Canvas      *rectJS `json:"canvas"`
	SpanBox     *rectJS `json:"spanBox"`
	RangeBox    *rectJS `json:"rangeBox"`
}

// captionViewJS reads a caption by its id (argument of the call).
const captionViewJS = `((id) => {
  const c = document.getElementById(id);
  if (!c) return { exists: false };
  const cv = document.getElementById(id.replace(/-caption$/, ''));
  const s = c.querySelector('.spark-span');
  const r = c.querySelector('.spark-range');
  const box = e => {
    if (!e) return null;
    const b = e.getBoundingClientRect();
    return { top: b.top, bottom: b.bottom, left: b.left, right: b.right, height: b.height };
  };
  return {
    exists: true,
    span: s ? s.textContent : '',
    range: r ? r.textContent : '',
    text: c.textContent,
    hidden: c.classList.contains('hidden'),
    afterCanvas: Boolean(cv) && cv.nextElementSibling === c,
    box: box(c), canvas: box(cv), spanBox: box(s), rangeBox: box(r),
  };
})(%q)`

// caption reads the caption with the id.
func (p *dashPage) caption(t *testing.T, id string) captionView {
	t.Helper()
	return evalJS[captionView](t, p, fmt.Sprintf(captionViewJS, id))
}

// requireCaption fails unless the caption exists and shows span and rng.
func requireCaption(t *testing.T, what string, got captionView, span, rng string) {
	t.Helper()
	if !got.Exists {
		t.Errorf("%s: no caption element in the page, want span %q and range %q", what, span, rng)
		return
	}
	if got.Span != span {
		t.Errorf("%s: span text = %q, want %q", what, got.Span, span)
	}
	if got.Range != rng {
		t.Errorf("%s: range text = %q, want %q", what, got.Range, rng)
	}
}

// requireEmptyCaption fails unless the caption exists, is empty and takes no
// vertical space.
func requireEmptyCaption(t *testing.T, what string, got captionView) {
	t.Helper()
	if !got.Exists {
		t.Errorf("%s: no caption element in the page, want an empty caption of 0 px", what)
		return
	}
	if got.Span != "" || got.Range != "" || got.Text != "" {
		t.Errorf("%s: caption text = span %q range %q text %q, want empty", what, got.Span, got.Range, got.Text)
	}
	if got.Box == nil || got.Box.Height != 0 {
		t.Errorf("%s: caption box = %+v, want a height of 0 px", what, got.Box)
	}
}

// openSpark opens the dashboard over a fake history with the given CPU and
// temperature series.
func openSpark(t *testing.T, browser context.Context, cpu, temp []collector.HistoryPoint) (*dashPage, *fakeProvider) {
	t.Helper()
	prov := newFakeProvider()
	prov.setSparkSeries(cpu, temp)
	return openDashboard(t, browser, prov, dashSetup{}), prov
}

// reloadSeries replaces the series of the fake and makes the page fetch the
// full window: one failed history poll leaves the page without a ?since= mark,
// so the next poll asks for everything.
func reloadSeries(t *testing.T, p *dashPage, prov *fakeProvider, cpu, temp []collector.HistoryPoint) {
	t.Helper()
	prov.setSparkSeries(cpu, temp)
	p.failAPI(t, historyAPIPath)
	p.fire(t, historyPollDelay)
	p.failAPI(t)
	p.fire(t, historyPollDelay)
}

// pointsAtOffsets returns one point per offset from fakeTime, in the order
// given; the values are 10, 20, 30, ... unless values are given.
func pointsAtOffsets(offsets []time.Duration, values ...float64) []collector.HistoryPoint {
	out := make([]collector.HistoryPoint, len(offsets))
	for i, off := range offsets {
		v := float64(10 * (i + 1))
		if i < len(values) {
			v = values[i]
		}
		out[i] = collector.HistoryPoint{Timestamp: fakeTime.Add(off), Value: v}
	}
	return out
}

// requireSparkRedrawn fails for each sparkline canvas whose draw count did not
// grow from before to after.
func requireSparkRedrawn(t *testing.T, what string, before, after map[string]int) {
	t.Helper()
	for _, sel := range sparkSelectors {
		if after[sel] <= before[sel] {
			t.Errorf("%s: %s draws = %d, want more than %d (redrawn)", what, sel, after[sel], before[sel])
		}
	}
}

// TestBrowser_SparkCaptionCPU_AC1 checks the CPU caption: span at the left,
// the range at the right of one row, directly below the sparkline, whole
// percent and the unit once.
func TestBrowser_SparkCaptionCPU_AC1(t *testing.T) {
	browser := newBrowser(t)
	// 4 min 55 s = 295 s: three points 147.5 s apart; 295 s / 60 = 4.92 -> 5.
	p, _ := openSpark(t, browser, pointsEvery(147500*time.Millisecond, 12.4, 30.6, 20), fakeSeries(47, 48, 48.2))

	got := p.caption(t, cpuCaptionID)

	t.Run("AC1 the span and the range read as the spec says", func(t *testing.T) {
		requireCaption(t, "CPU caption", got, "Last 5 min", "min 12 · max 31 %")
	})
	t.Run("AC1 the caption is the element directly after the canvas and below it", func(t *testing.T) {
		if !got.AfterCanvas {
			t.Errorf("CPU caption is not the next element sibling of #cpu-sparkline, want it directly after")
		}
		if got.Box == nil || got.Canvas == nil || got.Box.Top < got.Canvas.Bottom-0.5 {
			t.Errorf("caption box = %+v, canvas box = %+v, want the caption below the canvas", got.Box, got.Canvas)
		}
	})
	t.Run("AC1 the span part is left of the range part on one row", func(t *testing.T) {
		if got.SpanBox == nil || got.RangeBox == nil {
			t.Fatalf("span box = %+v, range box = %+v, want both parts laid out", got.SpanBox, got.RangeBox)
		}
		if got.SpanBox.Right > got.RangeBox.Left+0.5 || math.Abs(got.SpanBox.Top-got.RangeBox.Top) > 1 {
			t.Errorf("span box = %+v, range box = %+v, want the span left of the range on the same row", got.SpanBox, got.RangeBox)
		}
	})
}

// TestBrowser_SparkCaptionTemperature_AC2 checks the temperature caption with
// one decimal and the unit once, and a flat series.
func TestBrowser_SparkCaptionTemperature_AC2(t *testing.T) {
	browser := newBrowser(t)
	p, prov := openSpark(t, browser, fakeSeries(20, 30, 25), pointsEvery(147500*time.Millisecond, 46.2, 49.1, 47))

	t.Run("AC2 span, minimum and maximum with one decimal and the unit once", func(t *testing.T) {
		got := p.caption(t, tempCaptionID)

		requireCaption(t, "temperature caption", got, "Last 5 min", "min 46.2 · max 49.1 °C")
		if !got.AfterCanvas {
			t.Errorf("temperature caption is not the next element sibling of #temp-sparkline, want it directly after")
		}
	})
	t.Run("AC2 a flat series shows both equal values", func(t *testing.T) {
		reloadSeries(t, p, prov, fakeSeries(20, 30, 25), pointsEvery(time.Minute, 47, 47))

		requireCaption(t, "flat temperature caption", p.caption(t, tempCaptionID), "Last 1 min", "min 47.0 · max 47.0 °C")
	})
}

// spanCase is one row of TestBrowser_SparkCaptionSpan_AC3: the offsets of the
// points from fakeTime and the span text wanted.
type spanCase struct {
	name    string
	offsets []time.Duration
	want    string
}

func spanCases() []spanCase {
	s := time.Second
	m := time.Minute
	return []spanCase{
		{"40 s", []time.Duration{-40 * s, 0}, "Last 40 s"},
		{"59.4 s rounds to 59 s", []time.Duration{-59400 * time.Millisecond, 0}, "Last 59 s"},
		{"59.6 s rounds to 60 s and reads 1 min", []time.Duration{-59600 * time.Millisecond, 0}, "Last 1 min"},
		{"4 min 29 s", []time.Duration{-269 * s, 0}, "Last 4 min"},
		{"4 min 30 s", []time.Duration{-270 * s, 0}, "Last 5 min"},
		{"1 min 50 s after a restart", []time.Duration{-110 * s, -55 * s, 0}, "Last 2 min"},
		{"90 min beyond the window of 60", []time.Duration{-90 * m, -45 * m, 0}, "Last 90 min"},
		{"timestamps out of order", []time.Duration{-2 * m, 0, -5 * m}, "Last 5 min"},
	}
}

// TestBrowser_SparkCaptionSpan_AC3 checks the span text: rounding, the Pi's
// timestamps, a span beyond the window, any order, and an unparsable
// timestamp.
func TestBrowser_SparkCaptionSpan_AC3(t *testing.T) {
	browser := newBrowser(t)
	for _, tc := range spanCases() {
		t.Run("AC3 "+tc.name, func(t *testing.T) {
			series := pointsAtOffsets(tc.offsets)
			p, _ := openSpark(t, browser, series, series)

			cpu := p.caption(t, cpuCaptionID)
			temp := p.caption(t, tempCaptionID)

			if !cpu.Exists || cpu.Span != tc.want {
				t.Errorf("CPU caption span = %q (exists %v), want %q", cpu.Span, cpu.Exists, tc.want)
			}
			if !temp.Exists || temp.Span != tc.want {
				t.Errorf("temperature caption span = %q (exists %v), want %q", temp.Span, temp.Exists, tc.want)
			}
		})
	}

	t.Run("AC3 an unparsable timestamp leaves the span empty and the range shown", func(t *testing.T) {
		p, _ := openSpark(t, browser, fakeSeries(20, 30, 25), fakeSeries(47, 48, 48.2))
		p.answerAPI(t, historyAPIPath, unparsableHistoryBody(t))

		p.fire(t, historyPollDelay)

		got := p.caption(t, cpuCaptionID)
		requireCaption(t, "CPU caption with an unparsable time", got, "", "min 10 · max 30 %")
		if strings.Contains(got.Text, "NaN") {
			t.Errorf("CPU caption text = %q, want no NaN", got.Text)
		}
	})
}

// unparsableHistoryBody is a full-window answer whose last CPU point has a
// timestamp no Date parses (the Go server cannot produce one).
func unparsableHistoryBody(t *testing.T) string {
	t.Helper()
	type point struct {
		T string  `json:"t"`
		V float64 `json:"v"`
	}
	good := func(back time.Duration, v float64) point {
		return point{T: fakeTime.Add(-back).Format(time.RFC3339Nano), V: v}
	}
	body := map[string][]point{
		"cpu_percent": {good(2*time.Minute, 10), good(time.Minute, 30), {T: "not-a-time", V: 20}},
		"temperature": {good(time.Minute, 47), good(0, 48)},
		"load1":       {},
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encode history body: %v", err)
	}
	return string(data)
}

// TestBrowser_SparkCaptionRangeOverPlotted_AC4 checks that a gap in the series
// changes neither the span ends nor the range: both come from the points
// present.
func TestBrowser_SparkCaptionRangeOverPlotted_AC4(t *testing.T) {
	browser := newBrowser(t)
	m := time.Minute
	// Points at -8, -7, -4 (a 3-minute gap) and -3 minutes: the span is 5 min.
	offsets := []time.Duration{-8 * m, -7 * m, -4 * m, -3 * m}
	cpu := pointsAtOffsets(offsets, 50, 20, 70, 30)
	temp := pointsAtOffsets(offsets, 45.0, 44.5, 47.5, 46.0)
	p, _ := openSpark(t, browser, cpu, temp)

	t.Run("AC4 the CPU range and span come from the points present", func(t *testing.T) {
		requireCaption(t, "CPU caption", p.caption(t, cpuCaptionID), "Last 5 min", "min 20 · max 70 %")
	})
	t.Run("AC4 the temperature range and span come from the points present", func(t *testing.T) {
		requireCaption(t, "temperature caption", p.caption(t, tempCaptionID), "Last 5 min", "min 44.5 · max 47.5 °C")
	})
}

// TestBrowser_SparkCaptionEmpty_AC5 checks the empty caption: below two points
// (also without a thermal zone, also when it had text before) it is empty and
// takes no vertical space.
func TestBrowser_SparkCaptionEmpty_AC5(t *testing.T) {
	browser := newBrowser(t)

	t.Run("AC5 one point leaves both captions empty and 0 px high", func(t *testing.T) {
		p, _ := openSpark(t, browser, fakeSeries(20), fakeSeries(47))

		requireEmptyCaption(t, "CPU caption", p.caption(t, cpuCaptionID))
		requireEmptyCaption(t, "temperature caption", p.caption(t, tempCaptionID))
	})

	t.Run("AC5 no thermal zone empties a caption that had text, the temperature path ran", func(t *testing.T) {
		p, prov := openSpark(t, browser, fakeSeries(20, 30, 25), fakeSeries(47, 48, 48.2))
		requireCaption(t, "temperature caption before", p.caption(t, tempCaptionID), "Last 2 min", "min 47.0 · max 48.2 °C")
		before := p.drawCounts(t)
		prov.mu.Lock()
		prov.snap.Temperature = collector.Temperature{}
		prov.mu.Unlock()

		// An empty, non-nil series, as the collector sends without a thermal zone.
		reloadSeries(t, p, prov, fakeSeries(20, 30, 25), []collector.HistoryPoint{})

		requireEmptyCaption(t, "temperature caption without a thermal zone", p.caption(t, tempCaptionID))
		requireSparkRedrawn(t, "no thermal zone", before, p.drawCounts(t))
	})

	t.Run("AC5 a full resync below two points empties a caption that had text", func(t *testing.T) {
		p, prov := openSpark(t, browser, fakeSeries(20, 30, 25), fakeSeries(47, 48, 48.2))
		requireCaption(t, "CPU caption before", p.caption(t, cpuCaptionID), "Last 2 min", "min 20 · max 30 %")
		before := p.drawCounts(t)

		reloadSeries(t, p, prov, fakeSeries(20), fakeSeries(47))

		requireEmptyCaption(t, "CPU caption after the resync", p.caption(t, cpuCaptionID))
		requireEmptyCaption(t, "temperature caption after the resync", p.caption(t, tempCaptionID))
		requireSparkRedrawn(t, "resync", before, p.drawCounts(t))
	})
}

// overwriteCaptions replaces the text of both captions with a marker, so a
// later rewrite shows as the restored text.
func overwriteCaptions(t *testing.T, p *dashPage) {
	t.Helper()
	p.do(t, `document.querySelectorAll('.spark-caption .spark-span, .spark-caption .spark-range')
		.forEach(e => { e.textContent = 'stale'; })`)
}

// redrawTrigger is one way a sparkline is redrawn other than a history poll.
type redrawTrigger struct {
	name string
	act  func(t *testing.T, p *dashPage, ids []string)
}

// toggleCardTwice hides and reveals a card by its checkbox in the layout
// dialog.
func toggleCardTwice(t *testing.T, p *dashPage, card string) {
	t.Helper()
	p.do(t, fmt.Sprintf(`(() => {
		const box = document.querySelector('.layout-item[data-card-id=%q] input[type=checkbox]');
		box.click();
		box.click();
	})()`, card))
}

func redrawTriggers() []redrawTrigger {
	return []redrawTrigger{
		{"a theme switch", func(t *testing.T, p *dashPage, ids []string) { chooseTheme(t, p, ids[1]) }},
		{"a mode switch", func(t *testing.T, p *dashPage, _ []string) { clickModeButton(t, p) }},
		{"a layout reveal", func(t *testing.T, p *dashPage, _ []string) {
			toggleCardTwice(t, p, "cpu")
			toggleCardTwice(t, p, "temperature")
		}},
		{"a layout reset", func(t *testing.T, p *dashPage, _ []string) {
			p.do(t, "document.getElementById('layout-reset').click()")
		}},
	}
}

// TestBrowser_SparkCaptionRedraw_AC6 checks that every redraw of a sparkline
// rewrites its caption from the held points, with no API call, and that the
// canvas is redrawn each time.
func TestBrowser_SparkCaptionRedraw_AC6(t *testing.T) {
	browser := newBrowser(t)
	p, prov := openSpark(t, browser, fakeSeries(20, 30, 25), fakeSeries(47, 48, 48.2))

	t.Run("AC6 a history poll with changed points rewrites both captions", func(t *testing.T) {
		reloadSeries(t, p, prov, pointsEvery(time.Minute, 5, 80), pointsEvery(time.Minute, 40.04, 41.26))

		requireCaption(t, "CPU caption", p.caption(t, cpuCaptionID), "Last 1 min", "min 5 · max 80 %")
		requireCaption(t, "temperature caption", p.caption(t, tempCaptionID), "Last 1 min", "min 40.0 · max 41.3 °C")
	})

	openLayoutDialog(t, p)
	ids := p.themeIDs(t)
	for _, trig := range redrawTriggers() {
		t.Run("AC6 "+trig.name+" restores an overwritten caption without an API call", func(t *testing.T) {
			overwriteCaptions(t, p)
			calls := len(p.apiCalls(t))
			before := p.drawCounts(t)

			trig.act(t, p, ids)

			requireCaption(t, "CPU caption", p.caption(t, cpuCaptionID), "Last 1 min", "min 5 · max 80 %")
			requireCaption(t, "temperature caption", p.caption(t, tempCaptionID), "Last 1 min", "min 40.0 · max 41.3 °C")
			if got := len(p.apiCalls(t)); got != calls {
				t.Errorf("API calls after %s = %d, want %d (no additional request)", trig.name, got, calls)
			}
			requireSparkRedrawn(t, trig.name, before, p.drawCounts(t))
		})
	}
}

// detailNumbers returns the minimum and maximum of the detail view's
// statistics line of the card, without unit.
func detailNumbers(t *testing.T, p *dashPage, card, unit string) (lo, hi string) {
	t.Helper()
	p.do(t, fmt.Sprintf("document.getElementById('card-%s').click()", card))
	stats := evalJS[string](t, p, "document.getElementById('detail-stats').textContent")
	p.do(t, "document.getElementById('detail-modal-close').click()")
	re := regexp.MustCompile(`min (\S+) ` + regexp.QuoteMeta(unit) + ` · avg \S+ ` + regexp.QuoteMeta(unit) + ` · max (\S+) ` + regexp.QuoteMeta(unit))
	m := re.FindStringSubmatch(stats)
	if m == nil {
		t.Fatalf("detail statistics of %s = %q, want min, avg and max with unit %q", card, stats, unit)
	}
	return m[1], m[2]
}

// captionNumbers returns the minimum and maximum numbers of a range text.
func captionNumbers(t *testing.T, rng, unit string) (lo, hi string) {
	t.Helper()
	m := regexp.MustCompile(`^min (\S+) · max (\S+) ` + regexp.QuoteMeta(unit) + `$`).FindStringSubmatch(rng)
	if m == nil {
		t.Fatalf("range text = %q, want min <a> · max <b> %s", rng, unit)
	}
	return m[1], m[2]
}

// TestBrowser_SparkCaptionMatchesDetail_AC7 compares the numbers of the
// captions with those of the detail view's statistics line for the same
// points: identical for temperature, rounded to whole percent for CPU.
func TestBrowser_SparkCaptionMatchesDetail_AC7(t *testing.T) {
	browser := newBrowser(t)
	p, _ := openSpark(t, browser, pointsEvery(147500*time.Millisecond, 12.4, 30.6, 20), pointsEvery(147500*time.Millisecond, 46.2, 49.1, 47))

	t.Run("AC7 temperature minimum and maximum are those of the detail line", func(t *testing.T) {
		capLo, capHi := captionNumbers(t, p.caption(t, tempCaptionID).Range, "°C")
		detLo, detHi := detailNumbers(t, p, "temperature", "°C")

		if capLo != detLo || capHi != detHi {
			t.Errorf("temperature caption numbers = %s, %s; detail line numbers = %s, %s, want identical", capLo, capHi, detLo, detHi)
		}
	})
	t.Run("AC7 CPU caption numbers are the detail's raw values in whole percent", func(t *testing.T) {
		capLo, capHi := captionNumbers(t, p.caption(t, cpuCaptionID).Range, "%")
		detLo, detHi := detailNumbers(t, p, "cpu", "%")

		if detLo != "12.4" || detHi != "30.6" {
			t.Fatalf("detail line numbers = %s, %s, want 12.4, 30.6 (one decimal, unchanged)", detLo, detHi)
		}
		if capLo != "12" || capHi != "31" {
			t.Errorf("CPU caption numbers = %s, %s, want 12, 31 (whole percent of 12.4 and 30.6)", capLo, capHi)
		}
	})
}

// TestBrowser_SparkCaptionLargeSeries_AC1 checks that a temperature series
// above the argument limit of a spread (issue #336) is drawn on the initial
// load: the sparkline strokes, the caption shows the series' minimum and
// maximum, and the next history poll asks for ?since= (the render completed,
// so the page did not reset its mark).
func TestBrowser_SparkCaptionLargeSeries_AC1(t *testing.T) {
	browser := newBrowser(t)
	p, _ := openSpark(t, browser, fakeSeries(20, 30, 25), largeTempSeries())
	requireSpreadThrows(t, p)

	t.Run("AC1 the sparkline is drawn", func(t *testing.T) {
		if got := len(p.draws(t, "#temp-sparkline").Strokes); got < 1 {
			t.Errorf("#temp-sparkline strokes = %d, want at least 1", got)
		}
	})
	// (250000 - 1) points 3 ms apart = 749.997 s; sparkSpanText rounds to whole
	// seconds first (750 s), then 750 / 60 = 12.5 min rounds to 13.
	t.Run("AC1 the caption range is the minimum and maximum of the series", func(t *testing.T) {
		requireCaption(t, "temperature caption", p.caption(t, tempCaptionID), "Last 13 min", "min 41.5 · max 63.5 °C")
	})
	t.Run("AC1 the next history poll asks for the new points only", func(t *testing.T) {
		p.fire(t, historyPollDelay)

		urls := p.requestURLs()
		last := ""
		for _, u := range urls {
			if strings.Contains(u, historyAPIPath) {
				last = u
			}
		}
		if !strings.Contains(last, historyAPIPath+"?since=") {
			t.Errorf("last history request = %q, want a %s?since=... request", last, historyAPIPath)
		}
	})
}

// sparkCaptionFunctions are the private functions of app.js the caption
// consists of, by the start of their declarations.
var sparkCaptionFunctions = []string{
	"function sparkSpanText(",
	"function sparkRangeText(",
	"function renderSparkCaption(",
	"function drawCardSparkline(",
}

// detailTemperatureFmt returns the declaration of DETAIL_METRICS.temperature.
func detailTemperatureFmt(js string) string {
	detail := js[strings.Index(js, "const DETAIL_METRICS"):]
	temperature := detail[strings.Index(detail, "temperature: {"):]
	if end := strings.Index(temperature, "},"); end > 0 {
		temperature = temperature[:end]
	}
	return temperature
}

// requireNoToFixed fails for each caption function that is missing or formats
// a number itself.
func requireNoToFixed(t *testing.T, js string) {
	t.Helper()
	for _, sig := range sparkCaptionFunctions {
		body := jsFunctionBody(js, sig)
		if strings.TrimSpace(body) == "" {
			t.Errorf("app.js: expected a non-empty %s", sig)
		}
		if strings.Contains(body, "toFixed(") {
			t.Errorf("app.js: %s uses toFixed(, want the shared number functions", sig)
		}
	}
}

// TestAppJS_SparkCaptionSharesTemperatureNumber_AC7 scans app.js: the
// temperature caption and the detail view's temperature format use the one
// number function celsiusNumber, and no caption function formats a number
// itself.
func TestAppJS_SparkCaptionSharesTemperatureNumber_AC7(t *testing.T) {
	js := readAsset(t, "app.js")

	t.Run("AC7 celsiusNumber is the number of the temperature caption and of the detail line", func(t *testing.T) {
		if jsFunctionBody(js, "function celsiusNumber(") == "" {
			t.Fatal("app.js: expected a function celsiusNumber")
		}
		if !regexp.MustCompile(`TEMP_CAPTION\s*=\s*\{[^}]*num:\s*celsiusNumber\b`).MatchString(js) {
			t.Errorf("app.js: expected TEMP_CAPTION = { num: celsiusNumber, ... }")
		}
		if temperature := detailTemperatureFmt(js); !strings.Contains(temperature, "celsiusNumber(") {
			t.Errorf("app.js: DETAIL_METRICS.temperature = %q, want its fmt to call celsiusNumber", temperature)
		}
	})
	t.Run("AC7 no caption function formats a number with toFixed itself", func(t *testing.T) {
		requireNoToFixed(t, js)
	})
}

// canvasAX is the accessibility node of a canvas as the browser computes it.
type canvasAX struct {
	role, name, description string
}

// axString decodes a JSON string of an accessibility value; "" without one.
func axString(t *testing.T, v *accessibility.Value) string {
	t.Helper()
	if v == nil {
		return ""
	}
	var s string
	if err := json.Unmarshal(v.Value, &s); err != nil {
		t.Fatalf("decode accessibility value %s: %v", v.Value, err)
	}
	return s
}

// canvasAccessibility reads the accessibility node of the element by CDP.
func canvasAccessibility(t *testing.T, p *dashPage, selector string) canvasAX {
	t.Helper()
	nodes, err := chromedp.Run(p.ctx, chromedp.Nodes(chromedp.CSS(selector)))
	if err != nil || len(nodes) == 0 {
		t.Fatalf("find %s: %v (%d nodes)", selector, err, len(nodes))
	}
	relatives := false
	res, err := chromedp.Call(p.ctx, accessibility.GetPartialAXTree,
		accessibility.GetPartialAXTreeParams{BackendNodeID: nodes[0].BackendNodeID, FetchRelatives: &relatives})
	if err != nil || len(res.Nodes) == 0 {
		t.Fatalf("Accessibility.getPartialAXTree(%s): %v (%d nodes)", selector, err, len(res.Nodes))
	}
	n := res.Nodes[0]
	return canvasAX{role: axString(t, n.Role), name: axString(t, n.Name), description: axString(t, n.Description)}
}

// TestBrowser_SparkCaptionAccessible_AC8 checks each canvas in the browser's
// accessibility tree: an image with its name, described by its caption (the
// span text and the range text joined by one space), the caption being the
// canvas's next sibling.
func TestBrowser_SparkCaptionAccessible_AC8(t *testing.T) {
	browser := newBrowser(t)
	p, _ := openSpark(t, browser, pointsEvery(147500*time.Millisecond, 12.4, 30.6, 20), pointsEvery(147500*time.Millisecond, 46.2, 49.1, 47))

	cases := []struct{ name, selector, captionID, wantName, wantDescription string }{
		{"CPU", "#cpu-sparkline", cpuCaptionID, "CPU usage history", "Last 5 min min 12 · max 31 %"},
		{"temperature", "#temp-sparkline", tempCaptionID, "Temperature history", "Last 5 min min 46.2 · max 49.1 °C"},
	}
	for _, tc := range cases {
		t.Run("AC8 the "+tc.name+" canvas is a named image described by its caption", func(t *testing.T) {
			caption := p.caption(t, tc.captionID)
			ax := canvasAccessibility(t, p, tc.selector)

			if ax.role != "image" || ax.name != tc.wantName {
				t.Errorf("%s accessibility role = %q, name = %q, want image, %q", tc.selector, ax.role, ax.name, tc.wantName)
			}
			if ax.description != tc.wantDescription {
				t.Errorf("%s accessibility description = %q, want %q (span text, one space, range text)", tc.selector, ax.description, tc.wantDescription)
			}
			if want := caption.Span + " " + caption.Range; ax.description != want {
				t.Errorf("%s accessibility description = %q, want the caption's %q", tc.selector, ax.description, want)
			}
			if !caption.AfterCanvas {
				t.Errorf("%s: the caption is not the next element sibling of the canvas", tc.selector)
			}
		})
	}
}

// themeCaptionJS switches the page to a theme and mode (arguments: the
// data-style or "" for the default, the mode, the caption ids) and returns the
// computed style of each caption.
const themeCaptionJS = `((style, mode, ids) => {
  const root = document.documentElement;
  if (style) root.dataset.style = style; else delete root.dataset.style;
  root.dataset.theme = mode;
  ids.forEach(id => document.getElementById(id)?.getBoundingClientRect());
  __pm.finish();
  return ids.map(id => {
    const c = document.getElementById(id);
    if (!c) return { exists: false };
    const cs = getComputedStyle(c);
    const probe = document.createElement('span');
    probe.style.color = 'var(--muted)';
    c.appendChild(probe);
    const muted = getComputedStyle(probe).color;
    probe.remove();
    return { exists: true, text: c.textContent, fontSize: cs.fontSize, color: cs.color, muted,
      marginTop: cs.marginTop, numeric: cs.fontVariantNumeric, transform: cs.textTransform,
      spacing: cs.letterSpacing, family: cs.fontFamily };
  });
})(%q, %q, %s)`

// captionStyle is the computed style of one caption.
type captionStyle struct {
	Exists     bool   `json:"exists"`
	Text       string `json:"text"`
	FontSize   string `json:"fontSize"`
	Color      string `json:"color"`
	Muted      string `json:"muted"`
	MarginTop  string `json:"marginTop"`
	Numeric    string `json:"numeric"`
	Transform  string `json:"transform"`
	Spacing    string `json:"spacing"`
	Family     string `json:"family"`
	ThemeLabel string `json:"-"`
}

// captionStyles switches the page to the theme id (the first theme id is the
// default, data-style unset) and the mode and returns the styles of both
// captions.
func captionStyles(t *testing.T, p *dashPage, ids []string, id, mode string) []captionStyle {
	t.Helper()
	style := id
	if id == ids[0] {
		style = ""
	}
	captionIDs, err := json.Marshal([]string{cpuCaptionID, tempCaptionID})
	if err != nil {
		t.Fatalf("encode ids: %v", err)
	}
	styles := evalJS[[]captionStyle](t, p, fmt.Sprintf(themeCaptionJS, style, mode, captionIDs))
	for i := range styles {
		styles[i].ThemeLabel = fmt.Sprintf("%s %s caption %d", id, mode, i)
	}
	return styles
}

// captionIsConsole reports whether the theme id renders as Console: the
// console theme itself or one of its variants.
func captionIsConsole(id string) bool {
	return id == "console" || isConsoleVariant(id)
}

// requireCaptionStyle fails for each property of a caption that deviates from
// what the theme id says (spec S6).
func requireCaptionStyle(t *testing.T, id string, s captionStyle) {
	t.Helper()
	if !s.Exists {
		t.Errorf("%s: no caption element in the page", s.ThemeLabel)
		return
	}
	console := captionIsConsole(id)
	wantSize, wantMargin := "12px", "6px"
	if console {
		wantSize = "11px"
	}
	if id == "berry" {
		wantMargin = "8px"
	}
	if s.FontSize != wantSize || s.MarginTop != wantMargin {
		t.Errorf("%s: font-size = %q, margin-top = %q, want %q, %q", s.ThemeLabel, s.FontSize, s.MarginTop, wantSize, wantMargin)
	}
	if s.Color != s.Muted {
		t.Errorf("%s: color = %q, want the computed --muted %q", s.ThemeLabel, s.Color, s.Muted)
	}
	if !strings.Contains(s.Numeric, "tabular-nums") {
		t.Errorf("%s: font-variant-numeric = %q, want tabular-nums", s.ThemeLabel, s.Numeric)
	}
	requireCaptionCase(t, id, s)
}

// requireCaptionCase checks the Console-only properties: uppercase by CSS,
// letter-spacing 0.06em of 11 px (0.66 px) and a monospace family; the other
// themes keep the text as written.
func requireCaptionCase(t *testing.T, id string, s captionStyle) {
	t.Helper()
	if !captionIsConsole(id) {
		if s.Transform == "uppercase" {
			t.Errorf("%s: text-transform = uppercase, want none outside Console", s.ThemeLabel)
		}
		return
	}
	spacing, err := strconv.ParseFloat(strings.TrimSuffix(s.Spacing, "px"), 64)
	if !strings.HasSuffix(s.Spacing, "px") || err != nil || math.Abs(spacing-0.66) > 0.01 {
		t.Errorf("%s: letter-spacing = %q, want 0.66px (0.06em of 11px)", s.ThemeLabel, s.Spacing)
	}
	if s.Transform != "uppercase" {
		t.Errorf("%s: text-transform = %q, want uppercase", s.ThemeLabel, s.Transform)
	}
	if !strings.Contains(s.Family, "monospace") {
		t.Errorf("%s: font-family = %q, want a monospace stack", s.ThemeLabel, s.Family)
	}
}

// narrowJS narrows the card of the caption (argument: its id) to 140 px by
// CSSOM and measures the caption.
const narrowJS = `((id) => {
  const c = document.getElementById(id);
  if (!c) return { exists: false };
  const card = c.closest('.card');
  card.style.width = '140px';
  card.style.maxWidth = '140px';
  const s = c.querySelector('.spark-span').getBoundingClientRect();
  const r = c.querySelector('.spark-range').getBoundingClientRect();
  const cardBox = card.getBoundingClientRect();
  const out = { exists: true, cardWidth: cardBox.width, spanBottom: s.bottom, rangeTop: r.top, rangeRight: r.right,
    cardRight: cardBox.right, scrollWidth: c.scrollWidth, clientWidth: c.clientWidth };
  card.style.width = '';
  card.style.maxWidth = '';
  return out;
})(%q)`

// narrowMeasure is the result of narrowJS.
type narrowMeasure struct {
	Exists       bool    `json:"exists"`
	CardWidth    float64 `json:"cardWidth"`
	SpanBottom   float64 `json:"spanBottom"`
	RangeTop     float64 `json:"rangeTop"`
	RangeRight   float64 `json:"rangeRight"`
	CardRight    float64 `json:"cardRight"`
	ScrollWidth  float64 `json:"scrollWidth"`
	ClientWidth  float64 `json:"clientWidth"`
	themeAndMode string
}

// requireWrapped fails unless the range part sits on a second line of the
// narrowed card without horizontal overflow.
func requireWrapped(t *testing.T, m narrowMeasure) {
	t.Helper()
	if !m.Exists {
		t.Errorf("%s: no caption element in the page to narrow", m.themeAndMode)
		return
	}
	if m.CardWidth > 141 {
		t.Errorf("%s: narrowed card width = %.0f px, want 140 (the narrowing did not apply)", m.themeAndMode, m.CardWidth)
	}
	if m.RangeTop < m.SpanBottom-1 {
		t.Errorf("%s: range top = %.1f, span bottom = %.1f, want the range on a second line", m.themeAndMode, m.RangeTop, m.SpanBottom)
	}
	if m.ScrollWidth > m.ClientWidth+1 || m.RangeRight > m.CardRight+1 {
		t.Errorf("%s: scrollWidth = %.0f, clientWidth = %.0f, range right = %.1f, card right = %.1f, want no horizontal overflow",
			m.themeAndMode, m.ScrollWidth, m.ClientWidth, m.RangeRight, m.CardRight)
	}
}

// TestBrowser_SparkCaptionThemes_AC9 checks the caption's computed style per
// theme and mode, its text identical in all of them, and its wrapping in a
// narrow card.
func TestBrowser_SparkCaptionThemes_AC9(t *testing.T) {
	browser := newBrowser(t)
	p, _ := openSpark(t, browser, pointsEvery(147500*time.Millisecond, 12.4, 30.6, 20), pointsEvery(147500*time.Millisecond, 46.2, 49.1, 47))
	ids := p.themeIDs(t)
	texts := map[string]bool{}

	for _, id := range ids {
		for _, mode := range []string{"light", "dark"} {
			t.Run(fmt.Sprintf("AC9 %s %s", id, mode), func(t *testing.T) {
				styles := captionStyles(t, p, ids, id, mode)
				for _, s := range styles {
					requireCaptionStyle(t, id, s)
					texts[s.Text] = true
				}
				m := evalJS[narrowMeasure](t, p, fmt.Sprintf(narrowJS, tempCaptionID))
				m.themeAndMode = id + " " + mode
				requireWrapped(t, m)
			})
		}
	}

	t.Run("AC9 the text is identical in every theme and mode", func(t *testing.T) {
		if len(texts) != 2 {
			t.Errorf("distinct caption texts across themes and modes = %d (%v), want 2 (one per caption)", len(texts), texts)
		}
	})
}

// TestAppJS_SparkCaptionTextOnly_AC10 scans the caption functions of app.js:
// text is set through textContent only, with no innerHTML, no
// insertAdjacentHTML and no inline style.
func TestAppJS_SparkCaptionTextOnly_AC10(t *testing.T) {
	js := readAsset(t, "app.js")
	banned := regexp.MustCompile(`innerHTML|insertAdjacentHTML|outerHTML|\.style\b|cssText|setAttribute\(\s*['"]style['"]`)

	for _, sig := range sparkCaptionFunctions {
		t.Run("AC10 "+strings.TrimSuffix(strings.TrimPrefix(sig, "function "), "(")+" sets text only", func(t *testing.T) {
			body := jsFunctionBody(js, sig)

			if strings.TrimSpace(body) == "" {
				t.Fatalf("app.js: expected a non-empty %s", sig)
			}
			if m := banned.FindString(body); m != "" {
				t.Errorf("app.js: %s contains %q, want text set through textContent only", sig, m)
			}
		})
	}

	t.Run("AC10 the caption text is set through textContent", func(t *testing.T) {
		if body := jsFunctionBody(js, "function renderSparkCaption("); !strings.Contains(body, ".textContent =") {
			t.Errorf("app.js: renderSparkCaption = %q, want it to set text through textContent", body)
		}
	})
}
