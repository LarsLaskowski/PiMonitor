package web

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestAppJS_LoadGaugeUsesCPUThresholds guards against regressing issue #67:
// the load-average gauge color scale must derive from the configured
// cpu_warn_percent/cpu_crit_percent thresholds (relative to core count), as
// documented in packaging/pimonitor.example.yaml, rather than a hardcoded
// 70 %/100 % of core count.
func TestAppJS_LoadGaugeUsesCPUThresholds(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	if strings.Contains(js, "lastCPUCount * 0.7") || strings.Contains(js, "lastCPUCount * 1.0") {
		t.Error("app.js: found hardcoded 0.7/1.0 core-count gauge thresholds; the load gauges must use the configured cpu_warn_percent/cpu_crit_percent instead")
	}
	if !strings.Contains(js, "lastCPUCount * warnPercent / 100") || !strings.Contains(js, "lastCPUCount * critPercent / 100") {
		t.Error("app.js: expected renderGauge to scale cpu_warn_percent/cpu_crit_percent by lastCPUCount")
	}
	for _, call := range []string{
		"renderGauge('gauge-load1', 'load1-value', snap.load_average.load1, t.cpu_warn_percent, t.cpu_crit_percent);",
		"renderGauge('gauge-load5', 'load5-value', snap.load_average.load5, t.cpu_warn_percent, t.cpu_crit_percent);",
		"renderGauge('gauge-load15', 'load15-value', snap.load_average.load15, t.cpu_warn_percent, t.cpu_crit_percent);",
	} {
		if !strings.Contains(js, call) {
			t.Errorf("app.js: expected call %q", call)
		}
	}
}

// gaugeCanvasHeight is the canvas height of .gauge canvas in style.css.
const gaugeCanvasHeight = 70.0

// gaugeNumber returns the first capture group of re in src as a number.
func gaugeNumber(t *testing.T, where, src, re string) float64 {
	t.Helper()
	m := regexp.MustCompile(re).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("%s: expected a match for %s", where, re)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatalf("%s: parse %q: %v", where, m[1], err)
	}
	return v
}

// gaugeValueDecls returns the declarations of the .gauge-value rule, whether
// it is written as `.gauge .gauge-value` or `.gauge-value`.
func gaugeValueDecls(css string) map[string]string {
	decls := cssDeclarations(css, ".gauge .gauge-value")
	for k, v := range cssDeclarations(css, ".gauge-value") {
		decls[k] = v
	}
	return decls
}

// gaugeArc mirrors the radius bound of gauge.js for a canvas of width w:
// the arc centre cy and the radius.
func gaugeArc(w, lineWidth, margin float64) (cy, radius float64) {
	cy = gaugeCanvasHeight - margin - lineWidth/2
	radius = math.Max(4, math.Min(w/2-lineWidth/2-margin, cy-lineWidth/2-margin))
	return cy, radius
}

// gaugeThemes are the themes whose arc the AC8 checks run for: the arc width is
// the theme's --gauge-width token, the value width the em width of NN.NN in the
// theme's face (88.88 in bold system-ui measures 2.89 em, plan.md fact 7 of
// feature 217; in the monospace stack at weight 600 at most 3.1 em, fact 15 of
// feature 219).
var gaugeThemes = []struct {
	name, selector string
	valueEm        float64
}{
	{"Clear", selLight, 2.89},
	{"Console", `:root[data-style="console"]`, 3.1},
}

// gaugeWidthToken returns the --gauge-width of the palette block with selector.
func gaugeWidthToken(t *testing.T, css, selector string) float64 {
	t.Helper()
	block, _ := blockTokens(parseCSSRules(css), selector)
	v, err := strconv.ParseFloat(block["--gauge-width"], 64)
	if err != nil {
		t.Fatalf("style.css: %s { --gauge-width } = %q, want a number", selector, block["--gauge-width"])
	}
	return v
}

// TestGaugeJS_ArcNeverClipped_AC8 guards the load gauge of feature 217 as
// feature 219 declares it: an arc on the --track token whose width is the
// --gauge-width token and whose radius bound is kept, so the arc (stroke and
// caps) lies inside the canvas at every gauge width from 72 px for Clear's 9 px
// and Console's 5 px, and the value NN.NN, positioned by CSS inside the arc,
// fits the arc's inner chord at the top edge of the value box (the tightest
// point, not the baseline) with each theme's glyph width.
func TestGaugeJS_ArcNeverClipped_AC8(t *testing.T) {
	js := readAsset(t, "gauge.js")
	css := readAsset(t, "style.css")
	body := jsFunctionBody(js, "function drawGauge(")
	if strings.TrimSpace(body) == "" {
		t.Fatal("gauge.js: expected a function drawGauge")
	}

	t.Run("AC8 stroke, track token and radius bound", func(t *testing.T) {
		checkGaugeStroke(t, body)
	})

	t.Run("AC8 CSS positions the value inside the arc", func(t *testing.T) {
		checkGaugeValueCSS(t, css)
	})

	margin := gaugeNumber(t, "gauge.js", body, `const margin\s*=\s*(\d+(?:\.\d+)?)\s*;`)

	for _, th := range gaugeThemes {
		lineWidth := gaugeWidthToken(t, css, th.selector)
		for _, w := range []float64{72, 100, 150, 250, 400} {
			t.Run("AC8 "+th.name+" arc inside canvas at "+strconv.FormatFloat(w, 'f', -1, 64)+" px", func(t *testing.T) {
				checkGaugeArcInside(t, w, lineWidth, margin)
			})
			t.Run("AC8 "+th.name+" value NN.NN fits the inner chord at "+strconv.FormatFloat(w, 'f', -1, 64)+" px", func(t *testing.T) {
				checkGaugeValueChord(t, css, w, lineWidth, margin, th.valueEm)
			})
		}
	}
}

// checkGaugeStroke checks the stroke width and cap through their tokens, the
// track token and the radius bound of drawGauge.
func checkGaugeStroke(t *testing.T, body string) {
	t.Helper()
	checkAssetParts(t, []assetCheck{
		{"drawGauge", body, []string{
			"const lineWidth = themeNumber('--gauge-width', 1, 12);",
			"themeKeyword('--gauge-cap', ['round', 'butt'])", "'--track'",
			"Math.min(cssWidth / 2 - lineWidth / 2 - margin, cy - lineWidth / 2 - margin)",
		}},
	})
	checkAssetPartsAbsent(t, []assetCheck{
		{"drawGauge", body, []string{"--gauge-track", "const lineWidth = 9;", "ctx.lineCap = 'round'", "ctx.lineCap = 'butt'"}},
	})
	if n := strings.Count(body, "ctx.lineCap = "); n != 2 {
		t.Errorf("gauge.js drawGauge: %d assignments of ctx.lineCap, want 2 (track and value arc, both from the token)", n)
	}
}

// checkGaugeValueCSS checks that the CSS positions the value inside the arc.
func checkGaugeValueCSS(t *testing.T, css string) {
	t.Helper()
	requireCSS(t, css, ".gauge", map[string]string{"container-type": "inline-size"})
	requireCSS(t, css, ".gauge-dial", map[string]string{"position": "relative"})
	requireCSS(t, css, ".gauge canvas", map[string]string{"height": "70px"})
	decls := gaugeValueDecls(css)
	for prop, want := range map[string]string{"position": "absolute", "text-align": "center", "line-height": "1"} {
		if decls[prop] != want {
			t.Errorf("style.css: .gauge-value { %s } = %q, want %q", prop, decls[prop], want)
		}
	}
	if _, ok := decls["bottom"]; !ok {
		t.Error("style.css: .gauge-value sets no bottom offset")
	}
}

// checkGaugeArcInside checks that the arc of a gauge of width w lies inside its canvas.
func checkGaugeArcInside(t *testing.T, w, lineWidth, margin float64) {
	t.Helper()
	cy, r := gaugeArc(w, lineWidth, margin)
	half := lineWidth / 2
	if left, right := w/2-r-half, w/2+r+half; left < 0 || right > w {
		t.Errorf("arc spans x %.2f..%.2f, want inside 0..%.0f", left, right, w)
	}
	if top := cy - r - half; top < 0 {
		t.Errorf("arc top at y %.2f, want at least 0", top)
	}
	if bottom := cy + half; bottom > gaugeCanvasHeight {
		t.Errorf("arc end caps reach y %.2f, want at most %.0f", bottom, gaugeCanvasHeight)
	}
}

// checkGaugeValueChord checks that the value, valueEm wide per em of font, fits the inner chord at the top edge of its box in a gauge of width w.
func checkGaugeValueChord(t *testing.T, css string, w, lineWidth, margin, valueEm float64) {
	t.Helper()
	decls := gaugeValueDecls(css)
	m := regexp.MustCompile(`^clamp\((\d+(?:\.\d+)?)px,\s*(\d+(?:\.\d+)?)cqi,\s*(\d+(?:\.\d+)?)px\)$`).FindStringSubmatch(decls["font-size"])
	if m == nil {
		t.Fatalf("style.css: .gauge-value font-size = %q, want clamp(<min>px, <n>cqi, <max>px)", decls["font-size"])
	}
	lo, _ := strconv.ParseFloat(m[1], 64)
	cqi, _ := strconv.ParseFloat(m[2], 64)
	hi, _ := strconv.ParseFloat(m[3], 64)
	font := math.Min(hi, math.Max(lo, cqi*w/100)) // 1cqi is 1 % of the .gauge width
	bottom, err := strconv.ParseFloat(strings.TrimSuffix(decls["bottom"], "px"), 64)
	if err != nil {
		t.Fatalf("style.css: .gauge-value bottom = %q, want a px value", decls["bottom"])
	}
	lineHeight, err := strconv.ParseFloat(decls["line-height"], 64)
	if err != nil {
		t.Fatalf("style.css: .gauge-value line-height = %q, want a number", decls["line-height"])
	}

	cy, r := gaugeArc(w, lineWidth, margin)
	inner := r - lineWidth/2
	top := gaugeCanvasHeight - bottom - font*lineHeight // top edge of the value box
	dy := cy - top
	if dy >= inner {
		t.Fatalf("value box top at y %.2f is outside the inner circle (cy %.2f, inner radius %.2f)", top, cy, inner)
	}
	chord := 2 * math.Sqrt(inner*inner-dy*dy)
	if width := valueEm * font; width > chord {
		t.Errorf("value width %.2f px (font %.2f px) exceeds the inner chord %.2f px at the top of the value box (gauge %.0f px)", width, font, chord, w)
	}
}

// TestGaugeJS_OkFill_AC3 guards the colour of the arc at the ok level: the
// gauge reads --ok-fill (Console draws it in --text, Clear in its green) and
// no longer --ok, while warn and crit keep their base colours.
func TestGaugeJS_OkFill_AC3(t *testing.T) {
	js := readAsset(t, "gauge.js")
	body := jsFunctionBody(js, "function gaugeColorVar(")

	t.Run("AC3 ok maps to --ok-fill, warn and crit to their base colours", func(t *testing.T) {
		requireContains(t, "gaugeColorVar", body,
			"if (colorClass === 'metric-crit') return '--crit';",
			"if (colorClass === 'metric-warn') return '--warn';",
			"return '--ok-fill';")
		if strings.Contains(body, "'--ok'") {
			t.Error("gauge.js gaugeColorVar: expected no '--ok', the ok arc is drawn in --ok-fill")
		}
	})

	t.Run("AC3 --ok-fill is --text in Console and --ok in Clear, in every block", func(t *testing.T) {
		rules := parseCSSRules(readAsset(t, "style.css"))
		for _, id := range []string{"clear", "console"} {
			light, dark, media := themeSelectors(id, id == "clear")
			for _, sel := range []string{light, dark, media} {
				block, _ := blockTokens(rules, sel)
				want := block["--ok"]
				if id == "console" {
					want = block["--text"]
				}
				if block["--ok-fill"] != want {
					t.Errorf("%s: --ok-fill = %q, want %q", sel, block["--ok-fill"], want)
				}
			}
		}
	})
}

// consoleGaugeBoxFindings returns a finding for every rule scoped to Console
// that sets font-size, bottom, line-height or height on the gauge value box
// or the gauge canvas. checkGaugeValueChord reads only the unscoped
// declarations, so such a rule would change the box the chord check
// validates without the check noticing (plan.md, challenge note 3).
func consoleGaugeBoxFindings(css string) []string {
	var out []string
	for _, r := range parseCSSRules(css) {
		for _, sel := range r.selectors {
			if consoleGaugeBoxSelector(sel) {
				out = append(out, boxDeclFindings(sel, r.decls)...)
			}
		}
	}
	return out
}

// consoleGaugeBoxSelector reports whether sel is a Console-scoped selector of
// the gauge value box or a canvas.
func consoleGaugeBoxSelector(sel string) bool {
	return strings.HasPrefix(sel, `:root[data-style="console"]`) &&
		(strings.Contains(sel, "gauge-value") || strings.Contains(sel, "canvas"))
}

// boxDeclFindings names the declarations of decls that change the box.
func boxDeclFindings(sel string, decls []cssDecl) []string {
	var out []string
	for _, d := range decls {
		if slices.Contains([]string{"font-size", "bottom", "line-height", "height"}, d.prop) {
			out = append(out, fmt.Sprintf("%s sets %s: %s", sel, d.prop, d.value))
		}
	}
	return out
}

// TestGaugeJS_ConsoleArc_AC8 guards Console's gauge: a 5 px arc with butt caps
// declared as tokens in all three blocks (the arc and chord checks of
// TestGaugeJS_ArcNeverClipped_AC8 run with that width and Console's 3.1 em
// glyph width), read through the keyword and number readers, and a value box
// that Console leaves to the unscoped rule the chord check reads.
func TestGaugeJS_ConsoleArc_AC8(t *testing.T) {
	css := readAsset(t, "style.css")
	rules := parseCSSRules(css)

	t.Run("AC8 Console declares a 5 px arc and butt caps in every block", func(t *testing.T) {
		light, dark, media := themeSelectors("console", false)
		for _, sel := range []string{light, dark, media} {
			block, _ := blockTokens(rules, sel)
			if block["--gauge-width"] != "5" || block["--gauge-cap"] != "butt" {
				t.Errorf("%s: --gauge-width = %q, --gauge-cap = %q, want 5 and butt", sel, block["--gauge-width"], block["--gauge-cap"])
			}
		}
	})

	t.Run("AC8 drawGauge reads the width and the caps through the readers", func(t *testing.T) {
		requireContains(t, "drawGauge", jsFunctionBody(readAsset(t, "gauge.js"), "function drawGauge("),
			"themeNumber('--gauge-width', 1, 12)", "themeKeyword('--gauge-cap', ['round', 'butt'])")
	})

	t.Run("AC8 no Console rule sets font-size, bottom, line-height or height on the value box or the canvas", func(t *testing.T) {
		for _, f := range consoleGaugeBoxFindings(css) {
			t.Error(f)
		}
	})

	t.Run("AC8 the box check reports a scoped rule and ignores the label and the palette blocks", func(t *testing.T) {
		fixture := `:root[data-style="console"] .gauge .gauge-value { font-size: 18px; bottom: 2px; }
:root[data-style="console"] .gauge canvas { height: 60px; }
:root[data-style="console"] .gauge-label { font-size: 11px; }
:root[data-style="console"] { --gauge-width: 5; }
.gauge .gauge-value { font-size: 12px; }`
		if got := consoleGaugeBoxFindings(fixture); len(got) != 3 {
			t.Errorf("consoleGaugeBoxFindings(fixture) = %v, want 3 findings (font-size, bottom, height)", got)
		}
	})
}
