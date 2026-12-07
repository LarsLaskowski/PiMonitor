package web

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/chromedp"
)

// This file guards the per-core CPU meters of the dashboard (issue #221): the
// markup of the list, the page-script functions levelName, perCoreMeter and
// renderPerCore, and the three theme renderings in the stylesheet. The
// TestBrowser_ tests run the assets in headless Chrome (testhelpers_test.go) for
// the meters' content, levels, colours, reuse, layout and accessible text (#334);
// the other tests guard the markup and the stylesheet's static rules as text.

// requireJSBody returns the body of the function starting with signature,
// failing the test when app.js does not define it.
func requireJSBody(t *testing.T, js, signature string) string {
	t.Helper()
	body := jsFunctionBody(js, signature)
	if body == "" {
		t.Fatalf("app.js defines no %s", signature)
	}
	return body
}

// requireAbsent reports each of parts that text contains.
func requireAbsent(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(text, p) {
			t.Errorf("%s contains %q", what, p)
		}
	}
}

// requireMatch reports a regular expression that text does not match.
func requireMatch(t *testing.T, what, text, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("%s does not match /%s/", what, pattern)
	}
}

// meterRules returns the rules with a selector that names a core meter class.
func meterRules(rules []cssRule) []cssRule {
	var out []cssRule
	for _, r := range rules {
		for _, s := range r.selectors {
			if strings.Contains(s, ".core-") {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// segmented is Console's segmented pattern of the per-core meters: 4 px
// segments with 2 px gaps in colour.
func segmented(colour string) string {
	return "repeating-linear-gradient(90deg, " + colour + " 0 4px, transparent 4px 6px)"
}

func TestAppJS_PerCoreMeters_AC1(t *testing.T) {
	t.Run("AC1 the list sits between the cores line and the sparkline", func(t *testing.T) {
		html := readAsset(t, "index.html")
		info := strings.Index(html, `id="cpu-info"`)
		list := strings.Index(html, `id="cpu-per-core"`)
		spark := strings.Index(html, `id="cpu-sparkline"`)
		if info < 0 || list < info || spark < list {
			t.Errorf("index.html order cpu-info=%d cpu-per-core=%d cpu-sparkline=%d, want ascending", info, list, spark)
		}
		head := strings.Index(html, `class="cpu-head"`)
		main := strings.Index(html, `class="cpu-main"`)
		overall := strings.Index(html, `id="cpu-overall"`)
		if head < 0 || main < head || overall < main || info < overall {
			t.Errorf("index.html order cpu-head=%d cpu-main=%d cpu-overall=%d cpu-info=%d, want ascending", head, main, overall, info)
		}
	})
}

func TestAppJS_PerCoreEmpty_AC2(t *testing.T) {
	t.Run("AC2 the container starts hidden and is a list", func(t *testing.T) {
		tag := cpuListTag(t)
		requireMatch(t, "the list tag", tag, `class="[^"]*\bhidden\b[^"]*"`)
		requireMatch(t, "the list tag", tag, `class="[^"]*\bcore-meters\b[^"]*"`)
	})
}

// cpuListTag returns the opening tag of the element with id cpu-per-core.
func cpuListTag(t *testing.T) string {
	t.Helper()
	html := readAsset(t, "index.html")
	m := regexp.MustCompile(`<[a-z]+\b[^>]*\bid="cpu-per-core"[^>]*>`).FindString(html)
	if m == "" {
		t.Fatalf("index.html has no element with id cpu-per-core")
	}
	return m
}

func TestStyleCSS_PerCoreLevels_AC4(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC4 no meter rule reads --ok or --accent", func(t *testing.T) {
		found := meterRules(rules)
		if len(found) == 0 {
			t.Fatalf("style.css has no rule for a .core- selector")
		}
		for _, r := range found {
			for _, d := range r.decls {
				if strings.Contains(d.value, "var(--ok)") || strings.Contains(d.value, "var(--accent") {
					t.Errorf("style.css: %s { %s: %s } reads a token of the overall card colour", r.selectors[0], d.prop, d.value)
				}
			}
		}
	})
}

func TestStyleCSS_PerCoreClear_AC6(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC6 Clear lists the meters in an auto-fill grid", func(t *testing.T) {
		checkWants(t, rules, "", []cssWant{
			{[]string{".core-meters"}, "display", "grid"},
			{[]string{".core-meters"}, "grid-template-columns", "repeat(auto-fill, minmax(64px, 1fr))"},
			{[]string{".core-meters"}, "gap", "12px"},
			{[]string{".core-meters"}, "margin-top", "12px"},
			{[]string{".core-meters"}, "padding", "0"},
			{[]string{".core-meters"}, "list-style", "none"},
		}, false)
	})
	t.Run("AC6 each Clear meter is a label/value row over a 4 px bar", func(t *testing.T) {
		checkWants(t, rules, "", []cssWant{
			{[]string{".core-meter"}, "display", "grid"},
			{[]string{".core-meter"}, "grid-template-areas", `"label value" "bar bar"`},
			{[]string{".core-meter"}, "min-width", "0"},
			{[]string{".core-label"}, "font-size", "12px"},
			{[]string{".core-label"}, "color", "var(--muted)"},
			{[]string{".core-value"}, "font-size", "12px"},
			{[]string{".core-value"}, "font-weight", "600"},
			{[]string{".core-value"}, "font-variant-numeric", "tabular-nums"},
			{[]string{".core-bar"}, "height", "4px"},
			{[]string{".core-bar"}, "border-radius", "999px"},
			{[]string{".core-bar"}, "background", "var(--track)"},
			{[]string{".core-bar"}, "overflow", "hidden"},
			{[]string{".core-fill"}, "transition", "width 0.4s ease"},
		}, false)
	})
}

func TestStyleCSS_PerCoreConsole_AC6(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC6 Console shows one row per core, two columns above eight", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".core-meters"}, "grid-template-columns", "1fr"},
			{[]string{".core-meters"}, "row-gap|gap", "re:^6px"},
			{[]string{".core-meters"}, "margin-top", "10px"},
			{[]string{".core-meters:has(> .core-meter:nth-child(9))"}, "grid-template-columns", `re:^(repeat\(2,.*\)|1fr1fr)$`},
		}, true)
	})
	t.Run("AC6 a Console row is label, bar and value in 24px 1fr 40px", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".core-meter"}, "grid-template-columns", "24px 1fr 40px"},
			{[]string{".core-meter"}, "grid-template-areas", `"label bar value"`},
			{[]string{".core-meter"}, "align-items", "center"},
			{[]string{".core-label"}, "font-size", "12px"},
			{[]string{".core-value"}, "font-size", "12px"},
			{[]string{".core-value"}, "text-align", "right"},
		}, true)
	})
	t.Run("AC6 the Console bar is 8 px high, square and segmented", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".core-bar"}, "height", "8px"},
			{[]string{".core-bar"}, "border-radius", "0"},
			{[]string{".core-bar"}, "background", segmented("var(--track)")},
			{[]string{".core-fill"}, "border-radius", "0"},
		}, true)
	})
	t.Run("AC6 no meter rule declares a font family", func(t *testing.T) {
		for _, r := range meterRules(rules) {
			for _, d := range r.decls {
				if d.prop == "font-family" {
					t.Errorf("style.css: %s declares font-family %q, want the inherited monospace stack", r.selectors[0], d.value)
				}
			}
		}
	})
}

func TestStyleCSS_PerCoreBerry_AC6(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC6 Berry puts the list beside the value and wraps it", func(t *testing.T) {
		checkWants(t, rules, berryScope, []cssWant{
			{[]string{".cpu-head"}, "display", "flex"},
			{[]string{".cpu-head"}, "flex-wrap", "wrap"},
			{[]string{".cpu-main"}, "flex", "1 0 auto"},
			{[]string{".core-meters"}, "display", "flex"},
			{[]string{".core-meters"}, "flex-wrap", "wrap"},
			{[]string{".core-meters"}, "gap", "12px"},
			{[]string{".core-meters"}, "margin-top", "0"},
			{[]string{".core-meters:has(> .core-meter:nth-child(5))"}, "flex-basis", "100%"},
		}, true)
	})
	t.Run("AC6 a Berry meter is a value over a vertical bar over a label", func(t *testing.T) {
		checkWants(t, rules, berryScope, []cssWant{
			{[]string{".core-meter"}, "grid-template-areas", `"value" "bar" "label"`},
			{[]string{".core-value"}, "font-size", "11px"},
			{[]string{".core-value"}, "font-weight", "650"},
			{[]string{".core-label"}, "font-size", "11px"},
			{[]string{".core-label"}, "color", "var(--muted)"},
			{[]string{".core-bar"}, "width", "10px"},
			{[]string{".core-bar"}, "height", "44px"},
			{[]string{".core-bar"}, "border-radius", "999px"},
			{[]string{".core-bar"}, "position", "relative"},
			{[]string{".core-fill"}, "position", "absolute"},
			{[]string{".core-fill"}, "bottom", "0"},
			{[]string{".core-fill"}, "width", "100%"},
			{[]string{".core-fill"}, "transition", "height 0.4s ease"},
		}, true)
	})
	t.Run("AC6 Berry hides the percent sign visually only", func(t *testing.T) {
		checkBerryUnitHidden(t, rules)
	})
	t.Run("AC6 no Berry meter rule uses !important", func(t *testing.T) {
		checkNoImportant(t, meterRules(scopedRules(rules, berryScope)))
	})
}

// checkBerryUnitHidden requires Berry's .core-unit to carry the .sr-only
// declarations and not display: none, so the percent sign is still read.
func checkBerryUnitHidden(t *testing.T, rules []cssRule) {
	t.Helper()
	unit := declsFor(scopedRules(rules, berryScope), berryScope+" .core-unit")
	if unit["display"] == "none" {
		t.Errorf("style.css: Berry .core-unit { display: none } removes the percent sign for screen readers")
	}
	for prop, want := range declsFor(rules, ".sr-only") {
		if got := unit[prop]; normCSS(got) != normCSS(want) {
			t.Errorf("style.css: Berry .core-unit { %s } = %q, want %q (the .sr-only declaration)", prop, got, want)
		}
	}
}

// checkNoImportant fails for every declaration of rules that uses !important.
func checkNoImportant(t *testing.T, rules []cssRule) {
	t.Helper()
	for _, r := range rules {
		for _, d := range r.decls {
			if strings.Contains(d.value, "!important") {
				t.Errorf("style.css: %s { %s: %s } uses !important", r.selectors[0], d.prop, d.value)
			}
		}
	}
}

func TestIndexHTML_PerCoreList_AC8(t *testing.T) {
	t.Run("AC8 the container is a ul with an explicit list role and its accessible name", func(t *testing.T) {
		tag := cpuListTag(t)
		requireMatch(t, "the list tag", tag, `^<ul\b`)
		requireContains(t, "the list tag", tag, `role="list"`, `aria-label="CPU usage per core"`)
	})
}

func TestAppJS_PerCoreNoInnerHTML_AC10(t *testing.T) {
	js := readAsset(t, "app.js")

	for _, sig := range []string{"function renderPerCore(", "function perCoreMeter("} {
		t.Run("AC10 "+sig+" parses no markup", func(t *testing.T) {
			requireAbsent(t, sig, requireJSBody(t, js, sig), "innerHTML", "outerHTML", "insertAdjacentHTML")
		})
	}
}

// perCoreValues are the per-core values of TestBrowser_PerCoreMeters_AC2:
// both thresholds (warn 80, crit 95) and the values around them, a value
// above 100 and one below 0.
var perCoreValues = []float64{0, 37.4, 79.6, 80, 94.9, 95, 120, -5}

// meterState is what one meter shows.
type meterState struct {
	Label  string `json:"label"`
	Number string `json:"number"`
	Fill   string `json:"fill"`
	Level  string `json:"level"`
}

// meterStatesJS reads the meters of the per-core list.
const meterStatesJS = `[...document.querySelectorAll('#cpu-per-core .core-meter')].map(m => ({
  label: m.querySelector('.core-label').textContent,
  number: m.querySelector('.core-number').textContent,
  fill: m.querySelector('.core-fill').style.getPropertyValue('--meter-fill'),
  level: m.dataset.level,
}))`

// meterLook is the geometry and the colours of one meter in a theme and mode:
// the bar's inner size, the fill's rendered size, the value's colour, the
// fill's paint and the computed colours of the tokens a meter may use.
type meterLook struct {
	BarW    float64 `json:"barW"`
	BarH    float64 `json:"barH"`
	FillW   float64 `json:"fillW"`
	FillH   float64 `json:"fillH"`
	Value   string  `json:"value"`
	Paint   string  `json:"paint"`
	Text    string  `json:"text"`
	WarnInk string  `json:"warnInk"`
	CritInk string  `json:"critInk"`
	OkFill  string  `json:"okFill"`
	Warn    string  `json:"warn"`
	Crit    string  `json:"crit"`
}

// meterLooksJS finishes the running transitions and reads a meterLook per
// meter; the token colours come from a probe element inside the meter.
const meterLooksJS = `(() => {
  __pm.finish();
  const px = (cs, a, b) => parseFloat(cs[a]) + parseFloat(cs[b]);
  return [...document.querySelectorAll('#cpu-per-core .core-meter')].map(m => {
    const bar = m.querySelector('.core-bar');
    const fill = m.querySelector('.core-fill');
    const b = bar.getBoundingClientRect();
    const f = fill.getBoundingClientRect();
    const bs = getComputedStyle(bar);
    const fs = getComputedStyle(fill);
    const probe = token => {
      const s = document.createElement('span');
      s.style.color = 'var(' + token + ')';
      m.appendChild(s);
      const c = getComputedStyle(s).color;
      s.remove();
      return c;
    };
    return {
      barW: b.width - px(bs, 'borderLeftWidth', 'borderRightWidth') - px(bs, 'paddingLeft', 'paddingRight'),
      barH: b.height - px(bs, 'borderTopWidth', 'borderBottomWidth') - px(bs, 'paddingTop', 'paddingBottom'),
      fillW: f.width,
      fillH: f.height,
      value: getComputedStyle(m.querySelector('.core-value')).color,
      paint: fs.backgroundColor + ' ' + fs.backgroundImage,
      text: probe('--text'), warnInk: probe('--warn-ink'), critInk: probe('--crit-ink'),
      okFill: probe('--ok-fill'), warn: probe('--warn'), crit: probe('--crit'),
    };
  });
})()`

// setLook sets the theme id (none for the first registered one) and the mode
// on the root element.
func setLook(t *testing.T, p *dashPage, first, id, mode string) {
	t.Helper()
	style := fmt.Sprintf("document.documentElement.dataset.style = %q;", id)
	if id == first {
		style = "delete document.documentElement.dataset.style;"
	}
	p.do(t, fmt.Sprintf("%s document.documentElement.dataset.theme = %q;", style, mode))
}

// checkMeterLook checks a meter's fill extent along the bar's long side and
// its colours against the tokens of its level.
func checkMeterLook(t *testing.T, where string, value float64, level string, l meterLook) {
	t.Helper()
	bar, fill := l.BarW, l.FillW
	if l.BarH > l.BarW {
		bar, fill = l.BarH, l.FillH
	}
	if want := bar * math.Min(math.Max(value, 0), 100) / 100; bar <= 0 || math.Abs(fill-want) > 1 {
		t.Errorf("%s value %v: fill extent %.2f px of a %.2f px bar, want %.2f px within 1 px", where, value, fill, bar, want)
	}
	ink := map[string]string{"ok": l.Text, "warn": l.WarnInk, "crit": l.CritInk}[level]
	paint := map[string]string{"ok": l.OkFill, "warn": l.Warn, "crit": l.Crit}[level]
	if l.Value != ink {
		t.Errorf("%s value %v (%s): value colour %s, want %s", where, value, level, l.Value, ink)
	}
	if !strings.Contains(l.Paint, paint) {
		t.Errorf("%s value %v (%s): fill paint %q, want it to contain %s", where, value, level, l.Paint, paint)
	}
}

// listShown is the per-core list's child count and whether it is rendered.
type listShown struct {
	Children int  `json:"children"`
	Rendered bool `json:"rendered"`
}

const listShownJS = `(() => {
  const list = document.getElementById('cpu-per-core');
  return { children: list.children.length, rendered: list.getClientRects().length > 0 };
})()`

// pollPerCore makes the next metrics poll return values and fires it.
func pollPerCore(t *testing.T, p *dashPage, provider *fakeProvider, values []float64) {
	t.Helper()
	provider.setPerCore(values)
	p.fire(t, 5000)
}

// TestBrowser_PerCoreMeters_AC2 runs the per-core meters of the CPU card
// (#221 AC1-AC5).
func TestBrowser_PerCoreMeters_AC2(t *testing.T) {
	browser := newBrowser(t)
	provider := newFakeProvider()
	provider.setPerCore(perCoreValues)
	p := openDashboard(t, browser, provider, dashSetup{})
	levels := []string{"ok", "ok", "ok", "warn", "warn", "crit", "crit", "ok"}

	t.Run("AC1 AC4 one meter per value with its label, whole number, clamped fill and level", func(t *testing.T) { perCoreContent(t, p, levels) })
	t.Run("AC1 AC4 AC5 in every theme and mode the fill spans its share and the colours follow the level", func(t *testing.T) { perCoreLooks(t, p, levels) })
	t.Run("AC3 a poll with the same count keeps the meters, one with another count replaces them", func(t *testing.T) { perCoreReuse(t, p, provider) })
	t.Run("AC2 no values and a single value leave the list empty and not rendered", func(t *testing.T) {
		checkPerCoreEmpty(t, browser)
	})
}

// perCoreContent checks the label, number, fill value and level of each meter.
func perCoreContent(t *testing.T, p *dashPage, levels []string) {
	p.renew(t)
	numbers := []string{"0", "37", "80", "80", "95", "95", "120", "-5"}
	fills := []string{"0.0", "37.4", "79.6", "80.0", "94.9", "95.0", "100.0", "0.0"}

	got := evalJS[[]meterState](t, p, meterStatesJS)

	want := make([]meterState, len(perCoreValues))
	for i := range want {
		want[i] = meterState{Label: fmt.Sprintf("C%d", i), Number: numbers[i], Fill: fills[i], Level: levels[i]}
	}
	if !slices.Equal(got, want) {
		t.Errorf("meters = %+v, want %+v", got, want)
	}
}

// perCoreLooks checks the fill extent and the colours of each meter in every theme and mode.
func perCoreLooks(t *testing.T, p *dashPage, levels []string) {
	p.renew(t)
	ids := p.themeIDs(t)
	for _, id := range ids {
		for _, mode := range []string{"light", "dark"} {
			setLook(t, p, ids[0], id, mode)
			looks := evalJS[[]meterLook](t, p, meterLooksJS)
			if len(looks) != len(perCoreValues) {
				t.Fatalf("%s %s: %d meters, want %d", id, mode, len(looks), len(perCoreValues))
			}
			for i, l := range looks {
				checkMeterLook(t, id+" "+mode, perCoreValues[i], levels[i], l)
			}
		}
	}
	setLook(t, p, ids[0], ids[0], "light")
}

// perCoreReuse checks that a poll keeps or replaces the meters by their count.
func perCoreReuse(t *testing.T, p *dashPage, provider *fakeProvider) {
	p.renew(t)
	p.do(t, "window.__pmKept = [...document.getElementById('cpu-per-core').children]")

	pollPerCore(t, p, provider, []float64{1, 2, 3, 4, 5, 6, 7, 8})
	same := evalJS[[]string](t, p, `[...document.getElementById('cpu-per-core').children].map((m, i) =>
		(m === __pmKept[i] ? 'kept ' : 'new ') + m.querySelector('.core-number').textContent)`)
	pollPerCore(t, p, provider, []float64{10, 20, 30, 40})
	other := evalJS[[]string](t, p, `[...document.getElementById('cpu-per-core').children].map(m =>
		__pmKept.includes(m) ? 'kept' : 'new')`)

	if want := []string{"kept 1", "kept 2", "kept 3", "kept 4", "kept 5", "kept 6", "kept 7", "kept 8"}; !slices.Equal(same, want) {
		t.Errorf("after a poll with 8 values: meters %v, want %v", same, want)
	}
	if want := []string{"new", "new", "new", "new"}; !slices.Equal(other, want) {
		t.Errorf("after a poll with 4 values: meters %v, want %v", other, want)
	}
}

// checkPerCoreEmpty checks that no values or one value show no list, also
// after a poll with four.
func checkPerCoreEmpty(t *testing.T, browser context.Context) {
	t.Helper()
	provider := newFakeProvider()
	provider.setPerCore(nil)
	p := openDashboard(t, browser, provider, dashSetup{})
	hidden := listShown{Children: 0, Rendered: false}
	steps := []struct {
		name   string
		values []float64
		want   listShown
	}{
		{"a single value", []float64{50}, hidden},
		{"four values", []float64{10, 20, 30, 40}, listShown{Children: 4, Rendered: true}},
		{"a single value after four", []float64{50}, hidden},
		{"no values after one", nil, hidden},
	}

	if got := evalJS[listShown](t, p, listShownJS); got != hidden {
		t.Errorf("no per-core values on load: list = %+v, want %+v", got, hidden)
	}
	for _, step := range steps {
		pollPerCore(t, p, provider, step.values)
		if got := evalJS[listShown](t, p, listShownJS); got != step.want {
			t.Errorf("poll with %s: list = %+v, want %+v", step.name, got, step.want)
		}
	}
}

// layoutProblemsJS reports a visible card wider than its box and a core label
// or value wider than its box or outside its card.
const layoutProblemsJS = `(() => {
  __pm.finish();
  const out = [];
  for (const card of document.querySelectorAll('.card')) {
    if (card.getClientRects().length && card.scrollWidth > card.clientWidth) {
      out.push(card.id + ': scrollWidth ' + card.scrollWidth + ' > clientWidth ' + card.clientWidth);
    }
  }
  for (const el of document.querySelectorAll('#cpu-per-core .core-label, #cpu-per-core .core-value')) {
    const name = el.className + ' of ' + el.closest('.core-meter').querySelector('.core-label').textContent;
    const r = el.getBoundingClientRect();
    const c = el.closest('.card').getBoundingClientRect();
    if (el.scrollWidth > el.clientWidth) out.push(name + ': scrollWidth ' + el.scrollWidth + ' > clientWidth ' + el.clientWidth);
    if (r.left < c.left - 0.5 || r.right > c.right + 0.5 || r.top < c.top - 0.5 || r.bottom > c.bottom + 0.5) {
      out.push(name + ': box ' + [r.left, r.top, r.right, r.bottom].join(',') + ' outside the card ' + [c.left, c.top, c.right, c.bottom].join(','));
    }
  }
  return out;
})()`

// TestBrowser_PerCoreLayout_AC2 lays the CPU card out for 2 to 16 cores at
// three widths in every theme and mode (#221 AC7).
func TestBrowser_PerCoreLayout_AC2(t *testing.T) {
	browser := newBrowser(t)
	widths := []struct {
		width   int64
		columns string
	}{{1280, "3"}, {900, "2"}, {390, "1"}}

	for _, cores := range []int{2, 4, 8, 16} {
		t.Run(fmt.Sprintf("AC7 %d cores", cores), func(t *testing.T) {
			provider := newFakeProvider()
			provider.setPerCore(slices.Repeat([]float64{100}, cores))
			p := openDashboard(t, browser, provider, dashSetup{})
			ids := p.themeIDs(t)
			for _, w := range widths {
				p.setWidth(t, w.width)
				if got := evalJS[string](t, p, "getComputedStyle(document.querySelector('main')).columnCount"); got != w.columns {
					t.Fatalf("%d px: main column-count = %s, want %s", w.width, got, w.columns)
				}
				checkLayoutLooks(t, p, ids, fmt.Sprintf("%d cores at %d px", cores, w.width))
			}
		})
	}
}

// checkLayoutLooks checks the layout in every theme and mode.
func checkLayoutLooks(t *testing.T, p *dashPage, ids []string, where string) {
	t.Helper()
	for _, id := range ids {
		for _, mode := range []string{"light", "dark"} {
			setLook(t, p, ids[0], id, mode)
			for _, problem := range evalJS[[]string](t, p, layoutProblemsJS) {
				t.Errorf("%s, %s %s: %s", where, id, mode, problem)
			}
		}
	}
}

// pollPatchedMetricsJS installs (or replaces) the patch of the metrics
// response: one wrapper of fetch reads the current patch from a page global, so
// a second call replaces the first patch instead of stacking on it.
const pollPatchedMetricsJS = `(() => {
  window.__pmPatch = %s;
  if (!window.__pmRealFetch) {
    window.__pmRealFetch = window.fetch.bind(window);
    window.fetch = async (input, init) => {
      const res = await window.__pmRealFetch(input, init);
      const url = typeof input === 'string' ? input : input.url;
      if (!url.split('?')[0].endsWith('/api/v1/metrics')) return res;
      const j = await res.json();
      window.__pmPatch(j);
      return new Response(JSON.stringify(j), { status: res.status, headers: res.headers });
    };
  }
})()`

// pollPatchedMetrics fires the metrics poll with patch (a JavaScript statement
// list editing the parsed response as j) applied to the response; the
// subtitle holds a marker before, so the poll must write it.
func pollPatchedMetrics(t *testing.T, p *dashPage, patch string) {
	t.Helper()
	p.do(t, fmt.Sprintf(pollPatchedMetricsJS, "j => { "+patch+" }"))
	p.do(t, "document.getElementById('header-subtitle').textContent = 'marker-319'")
	p.fire(t, 5000)
}

// pageText returns the text of the element with the id.
func pageText(t *testing.T, p *dashPage, id string) string {
	t.Helper()
	return evalJS[string](t, p, fmt.Sprintf("document.getElementById(%q).textContent", id))
}

// checkNonNumberMeters checks the meter states and the rest of the poll.
func checkNonNumberMeters(t *testing.T, p *dashPage, kernel string, want []meterState) {
	t.Helper()
	if got := evalJS[[]meterState](t, p, meterStatesJS); !slices.Equal(got, want) {
		t.Errorf("meters = %+v, want %+v", got, want)
	}
	if got := pageText(t, p, "sys-kernel"); !strings.Contains(got, kernel) {
		t.Errorf("#sys-kernel = %q, want it to show %q (the rest of the poll rendered)", got, kernel)
	}
	if got := pageText(t, p, "header-subtitle"); !strings.HasPrefix(got, "Last updated ") {
		t.Errorf("#header-subtitle = %q, want it to start with %q", got, "Last updated ")
	}
}

// TestBrowser_PerCoreNonNumber_AC3 polls values that are not finite numbers
// (#319 AC3): each shows a dash and an empty bar at level ok, the other meters
// keep their values, and the rest of the poll renders.
func TestBrowser_PerCoreNonNumber_AC3(t *testing.T) {
	browser := newBrowser(t)
	provider := newFakeProvider()
	provider.setPerCore([]float64{1, 2, 3, 4})
	p := openDashboard(t, browser, provider, dashSetup{})
	const dash = "–"

	t.Run("AC3 null and a string show a dash, an empty bar and level ok, and the poll renders on", func(t *testing.T) {
		pollPatchedMetrics(t, p, `j.cpu.per_core_percent = [12.4, null, "x", 55]; j.system.kernel_version = "probe-319";`)
		checkNonNumberMeters(t, p, "probe-319", []meterState{
			{Label: "C0", Number: "12", Fill: "12.4", Level: "ok"},
			{Label: "C1", Number: dash, Fill: "0.0", Level: "ok"},
			{Label: "C2", Number: dash, Fill: "0.0", Level: "ok"},
			{Label: "C3", Number: "55", Fill: "55.0", Level: "ok"},
		})
		looks := evalJS[[]meterLook](t, p, meterLooksJS)
		if len(looks) != 4 {
			t.Fatalf("%d meters, want 4", len(looks))
		}
		checkMeterLook(t, "default theme", 0, "ok", looks[1])
	})
	t.Run("AC3 a numeric string is not a number: a dash at level ok, a number still follows its level", func(t *testing.T) {
		pollPatchedMetrics(t, p, `j.cpu.per_core_percent = ["97", 96, 1, 2]; j.system.kernel_version = "probe-319b";`)
		checkNonNumberMeters(t, p, "probe-319b", []meterState{
			{Label: "C0", Number: dash, Fill: "0.0", Level: "ok"},
			{Label: "C1", Number: "96", Fill: "96.0", Level: "crit"},
			{Label: "C2", Number: "1", Fill: "1.0", Level: "ok"},
			{Label: "C3", Number: "2", Fill: "2.0", Level: "ok"},
		})
	})
}

// alertStateJS reads what the alerts poll renders: the banner's class and
// text, each badge's id, class and text and each card button's aria-label.
const alertStateJS = `JSON.stringify({
  banner: [document.getElementById('alert-banner').className, document.getElementById('alert-banner-text').textContent],
  badges: [...document.querySelectorAll('.alert-badge')].map(b => [b.id, b.className, b.textContent]),
  labels: [...document.querySelectorAll('.card-header-btn')].map(b => b.getAttribute('aria-label')),
})`

// TestBrowser_PerCoreNoAlerts_AC4 guards that the per-core meters touch no
// alert element (#322 AC4): a poll with every core above crit, the alerts poll
// failing, leaves every badge, its button's label and the banner as they were.
func TestBrowser_PerCoreNoAlerts_AC4(t *testing.T) {
	browser := newBrowser(t)
	provider := newFakeProvider()
	p := openDashboard(t, browser, provider, dashSetup{})
	p.idle(t)
	if !evalJS[bool](t, p, "document.getElementById('alert-banner').classList.contains('hidden') && [...document.querySelectorAll('.alert-badge')].every(b => b.classList.contains('hidden'))") {
		t.Fatal("baseline: the banner or a badge is shown, want all hidden")
	}
	before := evalJS[string](t, p, alertStateJS)
	p.failAPI(t, pathAlerts)

	pollPerCore(t, p, provider, []float64{96, 97, 98, 99})

	if n := evalJS[int](t, p, "document.querySelectorAll('#cpu-per-core .core-meter[data-level=crit]').length"); n != 4 {
		t.Fatalf("precondition: %d crit meters, want 4", n)
	}
	if after := evalJS[string](t, p, alertStateJS); after != before {
		t.Errorf("alert elements after the poll = %s, want %s (unchanged)", after, before)
	}
}

// perCoreMarkupJS reads the per-core list's markup and the inline styles in it.
const perCoreMarkupJS = `(() => {
  const list = document.getElementById('cpu-per-core');
  const styled = [...list.querySelectorAll('[style]')];
  return {
    html: list.outerHTML,
    styled: styled.map(el => [el.className, el.getAttribute('style').trim()]),
    count: list.querySelectorAll('.core-meter').length,
  };
})()`

// perCoreMarkup is what perCoreMarkupJS returns.
type perCoreMarkup struct {
	HTML   string     `json:"html"`
	Styled [][]string `json:"styled"`
	Count  int        `json:"count"`
}

// TestBrowser_PerCoreMarkup_AC5 guards that the per-core list's markup is the
// same in every theme and mode (#322 AC5), with --meter-fill on each .core-fill
// as its only inline style.
func TestBrowser_PerCoreMarkup_AC5(t *testing.T) {
	browser := newBrowser(t)
	provider := newFakeProvider()
	p := openDashboard(t, browser, provider, dashSetup{})
	ids := p.themeIDs(t)
	var first perCoreMarkup
	var firstWhere string

	for _, id := range ids {
		for _, mode := range []string{"light", "dark"} {
			where := id + " " + mode
			setLook(t, p, ids[0], id, mode)
			pollPerCore(t, p, provider, nil)
			pollPerCore(t, p, provider, []float64{10, 85, 97, 50})

			got := evalJS[perCoreMarkup](t, p, perCoreMarkupJS)

			if got.Count != 4 {
				t.Fatalf("%s: %d meters, want 4", where, got.Count)
			}
			if firstWhere == "" {
				first, firstWhere = got, where
			} else if got.HTML != first.HTML {
				t.Errorf("%s: list markup = %s, want the markup of %s: %s", where, got.HTML, firstWhere, first.HTML)
			}
			checkMeterStyles(t, where, got)
		}
	}
}

// checkMeterStyles checks that each inline style of the list is --meter-fill on a .core-fill.
func checkMeterStyles(t *testing.T, where string, got perCoreMarkup) {
	t.Helper()
	if len(got.Styled) != got.Count {
		t.Errorf("%s: %d elements with a style attribute, want %d (one per meter)", where, len(got.Styled), got.Count)
	}
	for _, s := range got.Styled {
		if s[0] != "core-fill" || !fillStyleRE.MatchString(s[1]) {
			t.Errorf("%s: styled element class %q, style %q, want a core-fill with only --meter-fill", where, s[0], s[1])
		}
	}
}

// fillStyleRE matches a style attribute holding exactly the --meter-fill declaration.
var fillStyleRE = regexp.MustCompile(`^--meter-fill:\s*[^;]+;?$`)

// axHidden is whether the accessibility tree leaves an element out and the
// reasons it names.
type axHidden struct {
	Ignored bool
	Reasons []string
}

// meterAX is what the accessibility tree exposes of one per-core meter: the
// names of its text nodes that are not ignored, and the state of its bar and fill.
type meterAX struct {
	Exposed   []string
	Bar, Fill axHidden
}

// hiddenState reads an element's accessibility node; a missing node is ignored.
func hiddenState(t *testing.T, p *dashPage, selector string) axHidden {
	t.Helper()
	n := axNode(t, p.ctx, selector)
	if n == nil {
		return axHidden{Ignored: true}
	}
	h := axHidden{Ignored: n.Ignored}
	for _, r := range n.IgnoredReasons {
		h.Reasons = append(h.Reasons, string(r.Name))
	}
	return h
}

// meterAccessibility reads the accessibility tree of the index-th per-core
// meter: the names of the StaticText nodes in its subtree that are not ignored
// (document order), and the bar's and the fill's state.
func meterAccessibility(t *testing.T, p *dashPage, index int) meterAX {
	t.Helper()
	selector := fmt.Sprintf("#cpu-per-core .core-meter:nth-child(%d)", index+1)
	nodes, err := chromedp.Run(p.ctx, chromedp.Nodes(chromedp.CSS(selector)))
	if err != nil || len(nodes) == 0 {
		t.Fatalf("find %s: %v (%d nodes)", selector, err, len(nodes))
	}
	res, err := chromedp.Call(p.ctx, accessibility.QueryAXTree,
		accessibility.QueryAXTreeParams{BackendNodeID: nodes[0].BackendNodeID, Role: "StaticText"})
	if err != nil {
		t.Fatalf("Accessibility.queryAXTree(%s): %v", selector, err)
	}
	var got meterAX
	for _, n := range res.Nodes {
		if !n.Ignored {
			got.Exposed = append(got.Exposed, axString(t, n.Name))
		}
	}
	got.Bar = hiddenState(t, p, selector+" .core-bar")
	got.Fill = hiddenState(t, p, selector+" .core-fill")
	return got
}

// checkMeterAccessible checks one meter: label, number and percent sign are
// exposed in this order and the bar and fill are ignored for the stated reason.
func checkMeterAccessible(t *testing.T, where string, index int, number string, got meterAX) {
	t.Helper()
	want := []string{fmt.Sprintf("C%d", index), number, "%"}
	if !slices.Equal(got.Exposed, want) {
		t.Errorf("%s meter %d: exposed text %q, want %q", where, index, got.Exposed, want)
	}
	if !got.Bar.Ignored || !slices.Contains(got.Bar.Reasons, "ariaHiddenElement") {
		t.Errorf("%s meter %d: bar ignored = %v, reasons %q, want ignored with ariaHiddenElement", where, index, got.Bar.Ignored, got.Bar.Reasons)
	}
	fillReason := slices.Contains(got.Fill.Reasons, "ariaHiddenElement") || slices.Contains(got.Fill.Reasons, "ariaHiddenSubtree")
	if !got.Fill.Ignored || !fillReason {
		t.Errorf("%s meter %d: fill ignored = %v, reasons %q, want ignored with ariaHiddenElement or ariaHiddenSubtree", where, index, got.Fill.Ignored, got.Fill.Reasons)
	}
}

// TestBrowser_PerCoreAccessible_AC1 reads the browser's accessibility tree of
// the per-core meters (#334 AC1): in every theme and mode each meter exposes
// its label, number and percent sign, and its bar and fill are hidden.
func TestBrowser_PerCoreAccessible_AC1(t *testing.T) {
	browser := newBrowser(t)
	provider := newFakeProvider()
	p := openDashboard(t, browser, provider, dashSetup{})
	ids := p.themeIDs(t)
	numbers := []string{"37", "85"}

	for _, id := range ids {
		for _, mode := range []string{"light", "dark"} {
			t.Run("AC1 "+id+" "+mode, func(t *testing.T) {
				setLook(t, p, ids[0], id, mode)
				pollPerCore(t, p, provider, nil)
				pollPerCore(t, p, provider, []float64{37.4, 85})

				for i, number := range numbers {
					got := meterAccessibility(t, p, i)
					checkMeterAccessible(t, id+" "+mode, i, number, got)
				}
			})
		}
	}
}
