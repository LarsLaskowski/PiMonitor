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

	t.Run("AC3 --ok-fill is --text in Console and --ok in Clear and Berry, in every block", func(t *testing.T) {
		checkOkFillBlocks(t, parseCSSRules(readAsset(t, "style.css")))
	})
}

// checkOkFillBlocks checks --ok-fill in the light, dark and media block of each theme.
func checkOkFillBlocks(t *testing.T, rules []cssRule) {
	t.Helper()
	for _, id := range []string{"clear", "console", "berry", "console-color"} {
		light, dark, media := themeSelectors(id, id == "clear")
		for _, sel := range []string{light, dark, media} {
			block, _ := blockTokens(rules, sel)
			want := block["--ok"]
			if id == "console" || id == "console-color" {
				want = block["--text"]
			}
			if block["--ok-fill"] != want {
				t.Errorf("%s: --ok-fill = %q, want %q", sel, block["--ok-fill"], want)
			}
		}
	}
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

// consoleGaugeBoxSelector reports whether sel is a Console-scoped (prefix
// match, decision 0049) or Console Color-scoped selector of the gauge value
// box or a canvas.
func consoleGaugeBoxSelector(sel string) bool {
	return (strings.HasPrefix(sel, consoleScope) || strings.HasPrefix(sel, consoleColorScope)) &&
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

	t.Run("AC8 the box check reports a scoped rule of either theme and ignores the label and the palette blocks", func(t *testing.T) {
		fixture := `:root[data-style|="console"] .gauge .gauge-value { font-size: 18px; bottom: 2px; }
:root[data-style|="console"] .gauge canvas { height: 60px; }
:root[data-style|="console"] .gauge-label { font-size: 11px; }
:root[data-style="console"] { --gauge-width: 5; }
:root[data-style="console-color"] .gauge canvas { height: 62px; }
.gauge .gauge-value { font-size: 12px; }`
		if got := consoleGaugeBoxFindings(fixture); len(got) != 4 {
			t.Errorf("consoleGaugeBoxFindings(fixture) = %v, want 4 findings (font-size, bottom, height, and the Console Color height)", got)
		}
	})
}

// ringValueEm is the em width of NN.NN at weight 750 and letter-spacing -0.02em
// in the system stack (plan.md fact 11: 2.755 em measured in Inter, 3.0 used).
const ringValueEm = 3.0

// ringWidths are the gauge widths the ring checks run for: the narrowest gauge
// (about 68 px at 320 px viewport, plan.md fact 12) with room below it, the
// width where the ring reaches its 88 px, and wider columns.
var ringWidths = []float64{60, 68, 72, 88, 100, 150, 250, 400}

// ringOuter mirrors drawGaugeRing for a canvas of w by h px and a stroke of
// lineWidth: the radius is Math.max(1, Math.min(w, h) / 2 - lineWidth / 2), so
// the outer edge, round caps included, is that radius plus half the stroke.
func ringOuter(w, h, lineWidth float64) (radius, outer float64) {
	radius = math.Max(1, math.Min(w, h)/2-lineWidth/2)
	return radius, radius + lineWidth/2
}

// ringProblems checks that a ring in a w by h canvas lies inside it and that a
// value of font px (line-height lineHeight, valueEm wide per em), centred in a
// box that spans the canvas height, fits the ring's inner chord at the top edge
// of that box (the tightest point, as for the half circle).
func ringProblems(w, h, lineWidth, font, lineHeight, valueEm float64) []string {
	var out []string
	_, outer := ringOuter(w, h, lineWidth)
	cx, cy := w/2, h/2
	if cx-outer < 0 || cx+outer > w || cy-outer < 0 || cy+outer > h {
		out = append(out, fmt.Sprintf("ring spans x %.2f..%.2f, y %.2f..%.2f, want inside 0..%.0f by 0..%.0f", cx-outer, cx+outer, cy-outer, cy+outer, w, h))
	}
	inner := outer - lineWidth
	dy := font * lineHeight / 2 // the top edge of the centred box above the ring's centre
	if dy >= inner {
		return append(out, fmt.Sprintf("value box top at %.2f px above the centre is outside the inner circle (inner radius %.2f)", dy, inner))
	}
	if chord := 2 * math.Sqrt(inner*inner-dy*dy); valueEm*font > chord {
		out = append(out, fmt.Sprintf("value width %.2f px (font %.2f px) exceeds the inner chord %.2f px at the top of the value box", valueEm*font, font, chord))
	}
	return out
}

// berryGaugeFont evaluates Berry's clamp(<min>px, <n>cqi, <max>px) font size
// for a gauge of width w (1cqi is 1 % of the .gauge width).
func berryGaugeFont(t *testing.T, rules []cssRule, w float64) float64 {
	t.Helper()
	got, _ := scopedValue(rules, berryScope, "font-size", []string{".gauge .gauge-value"})
	m := regexp.MustCompile(`^clamp\((\d+(?:\.\d+)?)px,\s*(\d+(?:\.\d+)?)cqi,\s*(\d+(?:\.\d+)?)px\)$`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("style.css: Berry .gauge .gauge-value font-size = %q, want clamp(<min>px, <n>cqi, <max>px)", got)
	}
	lo, _ := strconv.ParseFloat(m[1], 64)
	cqi, _ := strconv.ParseFloat(m[2], 64)
	hi, _ := strconv.ParseFloat(m[3], 64)
	return math.Min(hi, math.Max(lo, cqi*w/100))
}

// berryGaugePx returns the px value Berry gives prop of sel, or fails.
func berryGaugePx(t *testing.T, rules []cssRule, sel, prop string) float64 {
	t.Helper()
	got, ok := scopedValue(rules, berryScope, prop, []string{sel})
	if !ok {
		t.Fatalf("style.css: %s { %s } is not declared for Berry", berryScope+" "+sel, prop)
	}
	n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(got), "px"), 64)
	if err != nil {
		t.Fatalf("style.css: Berry %s { %s } = %q, want a px number", sel, prop, got)
	}
	return n
}

// TestGaugeJS_Ring_AC7 guards Berry's load gauge (issue 220 section 10, spec
// AC7): drawGaugeRing draws a full circle track and a clockwise arc from 12
// o'clock to value / max of a full turn with the width and caps of the theme,
// nothing at 0 and a closed ring at the maximum; Berry's rules give the canvas
// 88 px and centre the value in it; the ring and the value fit inside the
// canvas from the narrowest gauge on, and the ring is 88 px from 88 px on.
func TestGaugeJS_Ring_AC7(t *testing.T) {
	ring := jsFunctionBody(readAsset(t, "gauge.js"), "function drawGaugeRing(")
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC7 the ring is a centred circle sized by the smaller canvas side and its stroke", func(t *testing.T) {
		checkRingForm(t, ring)
	})
	t.Run("AC7 the track is a full circle and the arc runs clockwise from 12 o'clock to the fraction", func(t *testing.T) {
		checkRingArcs(t, ring)
	})
	t.Run("AC7 a fraction of 0 returns after the track, before the value arc, so round caps leave no dot", func(t *testing.T) {
		checkRingZeroGuard(t, ring)
	})
	t.Run("AC7 Berry gives the canvas 88 px and centres the value in a box spanning it", func(t *testing.T) {
		checkBerryGaugeBox(t, rules)
	})
	for _, w := range ringWidths {
		t.Run("AC7 ring and value fit and the diameter is 88 px at most at "+strconv.FormatFloat(w, 'f', -1, 64)+" px", func(t *testing.T) {
			checkRingFits(t, rules, w)
		})
	}
	t.Run("AC7 the geometry check reports a value wider than the chord", func(t *testing.T) {
		if got := ringProblems(60, 88, 9, 30, 1, ringValueEm); len(got) == 0 {
			t.Error("ringProblems(60 px gauge, 30 px font) = none, want the value reported as too wide")
		}
		if got := ringProblems(88, 88, 9, 18, 1, ringValueEm); len(got) != 0 {
			t.Errorf("ringProblems(88 px gauge, 18 px font) = %v, want none", got)
		}
	})
}

// checkRingForm checks the centre, the radius and the ring fields of drawGaugeRing.
func checkRingForm(t *testing.T, ring string) {
	t.Helper()
	if strings.TrimSpace(ring) == "" {
		t.Fatal("gauge.js: expected a function drawGaugeRing(ctx, ring, fraction)")
	}
	requireContains(t, "drawGaugeRing", ring,
		"ring.width / 2", "ring.height / 2",
		"Math.max(1, Math.min(ring.width, ring.height) / 2 - ring.lineWidth / 2)",
		"ring.lineWidth", "ring.lineCap", "ring.trackColor", "ring.fillColor")
}

// checkRingArcs checks the full-circle track and the clockwise value arc from 12 o'clock.
func checkRingArcs(t *testing.T, ring string) {
	t.Helper()
	requireContains(t, "drawGaugeRing", ring, "0, 2 * Math.PI", "-Math.PI / 2, -Math.PI / 2 + 2 * Math.PI * fraction")
	if strings.Contains(ring, "true)") {
		t.Error("gauge.js drawGaugeRing: unexpected anticlockwise arc, the value runs clockwise")
	}
	if n := strings.Count(ring, "ctx.arc("); n != 2 {
		t.Errorf("gauge.js drawGaugeRing: %d ctx.arc( calls, want 2 (track and value arc)", n)
	}
}

// checkRingZeroGuard checks that the track is stroked, then a fraction of 0 returns, then the value arc is drawn.
func checkRingZeroGuard(t *testing.T, ring string) {
	t.Helper()
	guard := strings.Index(ring, "if (fraction <= 0) return;")
	track, value := strings.Index(ring, "ctx.arc("), strings.LastIndex(ring, "ctx.arc(")
	if guard < 0 || track < 0 || track > guard || guard > value {
		t.Errorf("gauge.js drawGaugeRing: track arc at %d, guard `if (fraction <= 0) return;` at %d, value arc at %d, want that order", track, guard, value)
	}
	if stroke := strings.Index(ring, "ctx.stroke()"); stroke < 0 || stroke > guard {
		t.Errorf("gauge.js drawGaugeRing: the track is stroked at %d, want it before the guard at %d", stroke, guard)
	}
}

// checkBerryGaugeBox checks Berry's canvas height and the value box that spans the dial and centres its text.
func checkBerryGaugeBox(t *testing.T, rules []cssRule) {
	t.Helper()
	checkWants(t, rules, berryScope, []cssWant{
		{[]string{".gauge canvas"}, "height", "88px"},
		{[]string{".gauge .gauge-value"}, "top", "0"},
		{[]string{".gauge .gauge-value"}, "bottom", "0"},
		{[]string{".gauge .gauge-value"}, "display", "flex"},
		{[]string{".gauge .gauge-value"}, "align-items", "center"},
		{[]string{".gauge .gauge-value"}, "justify-content", "center"},
	}, true)
	for prop, want := range map[string]string{"position": "absolute", "left": "0", "right": "0"} {
		if got, ok := effectiveValue(rules, berryScope, prop, []string{".gauge .gauge-value"}); !ok || normCSS(got) != want {
			t.Errorf("style.css: effective .gauge .gauge-value { %s } for Berry = %q, want %q (the box spans the dial)", prop, got, want)
		}
	}
}

// checkRingFits checks the ring and the centred value of a gauge of width w with Berry's values from the stylesheet.
func checkRingFits(t *testing.T, rules []cssRule, w float64) {
	t.Helper()
	h := berryGaugePx(t, rules, ".gauge canvas", "height")
	block, _ := blockTokens(rules, berryScope)
	lineWidth, err := strconv.ParseFloat(block["--gauge-width"], 64)
	if err != nil {
		t.Fatalf("style.css: Berry --gauge-width = %q, want a number", block["--gauge-width"])
	}
	lineHeight, _ := effectiveValue(rules, berryScope, "line-height", []string{".gauge .gauge-value"})
	lh, err := strconv.ParseFloat(lineHeight, 64)
	if err != nil {
		t.Fatalf("style.css: Berry .gauge .gauge-value line-height = %q, want a number", lineHeight)
	}
	for _, p := range ringProblems(w, h, lineWidth, berryGaugeFont(t, rules, w), lh, ringValueEm) {
		t.Errorf("gauge %.0f px: %s", w, p)
	}
	if _, outer := ringOuter(w, h, lineWidth); 2*outer != math.Min(w, 88) {
		t.Errorf("gauge %.0f px: outer diameter %.2f, want %.0f (88 px, smaller only where the gauge is narrower)", w, 2*outer, math.Min(w, 88))
	}
}

// TestGaugeJS_ShapePerDraw_AC10 guards that the shape of the load gauge is read
// at every draw (feature 220, AC10): a switch between Berry and another theme
// ends in repaintCanvases, which calls drawGauge again, so drawGauge reads
// --gauge-shape inside its body (no module-level cache), after clearing the
// canvas and before drawing, and the ring branch draws on the cleared canvas
// with the colours and the clamped fraction computed before it and returns.
func TestGaugeJS_ShapePerDraw_AC10(t *testing.T) {
	js := readAsset(t, "gauge.js")
	body := jsFunctionBody(js, "function drawGauge(")

	t.Run("AC10 the shape is read once, inside drawGauge, never at module level", func(t *testing.T) {
		if n := strings.Count(js, "'--gauge-shape'"); n != 1 {
			t.Errorf("gauge.js: %d mentions of '--gauge-shape', want exactly 1 (the read inside drawGauge)", n)
		}
		requireContains(t, "drawGauge", body, shapeRead)
	})
	t.Run("AC10 the read comes after clearRect and before the first path or arc", func(t *testing.T) {
		checkShapeReadOrder(t, body)
	})
	t.Run("AC10 the colours and the clamped fraction are computed before the first draw", func(t *testing.T) {
		checkComputedBeforeDraw(t, body)
	})
	t.Run("AC10 the ring branch hands the context, the ring and the clamped fraction over and returns", func(t *testing.T) {
		checkRingBranch(t, body)
	})
	t.Run("AC10 the half circle keeps its two cap assignments and the canvas size reads", func(t *testing.T) {
		requireContains(t, "drawGauge", body, "canvas.clientWidth", "canvas.clientHeight", "ctx.setTransform(dpr, 0, 0, dpr, 0, 0);")
		if n := strings.Count(body, "ctx.lineCap = "); n != 2 {
			t.Errorf("gauge.js drawGauge: %d assignments of ctx.lineCap, want 2 (the half circle's track and value arc)", n)
		}
	})
}

// shapeRead is the read of the gauge shape inside drawGauge.
const shapeRead = "themeKeyword('--gauge-shape', ['half', 'ring'])"

// firstDrawIndex returns the index of the first ctx.beginPath( or ctx.arc( of body, or its length.
func firstDrawIndex(body string) int {
	first := len(body)
	for _, call := range []string{"ctx.beginPath(", "ctx.arc("} {
		if i := strings.Index(body, call); i >= 0 && i < first {
			first = i
		}
	}
	return first
}

// checkShapeReadOrder checks that the shape is read after clearRect and before the first path or arc.
func checkShapeReadOrder(t *testing.T, body string) {
	t.Helper()
	clearIdx, shape, first := strings.Index(body, "ctx.clearRect("), strings.Index(body, shapeRead), firstDrawIndex(body)
	if clearIdx < 0 || shape < clearIdx || shape > first {
		t.Errorf("gauge.js drawGauge: clearRect at %d, shape read at %d, first beginPath/arc at %d, want that order", clearIdx, shape, first)
	}
}

// checkComputedBeforeDraw checks that the track and fill colours and the clamped fraction precede the first draw.
func checkComputedBeforeDraw(t *testing.T, body string) {
	t.Helper()
	first := firstDrawIndex(body)
	for _, decl := range []string{"const trackColor = themeColor('--track');", "const fillColor = themeColor(gaugeColorVar(colorClass), canvas);", "const clamped = Math.max(0, Math.min(value / max, 1));"} {
		if i := strings.Index(body, decl); i < 0 || i > first {
			t.Errorf("gauge.js drawGauge: %q at %d, want it before the first draw at %d", decl, i, first)
		}
	}
}

// ringBranchRE matches the ring branch of drawGauge: the call and the return.
var ringBranchRE = regexp.MustCompile(`(?s)if \(shape === 'ring'\) \{\s*drawGaugeRing\(ctx, [^;]*, clamped\);\s*return;\s*\}`)

// checkRingBranch checks the call of drawGaugeRing with the context, the ring and the clamped fraction, the return and the fields of the ring.
func checkRingBranch(t *testing.T, body string) {
	t.Helper()
	if !ringBranchRE.MatchString(body) {
		t.Fatal("gauge.js drawGauge: expected `if (shape === 'ring') { drawGaugeRing(ctx, <ring>, clamped); return; }`")
	}
	for _, field := range []string{"width", "height", "lineWidth", "lineCap", "trackColor", "fillColor"} {
		if !regexp.MustCompile(`\b` + field + `\b`).MatchString(body) {
			t.Errorf("gauge.js drawGauge: the ring object has no %s, want width, height, lineWidth, lineCap, trackColor and fillColor", field)
		}
	}
	if shape, clearIdx := strings.Index(body, "if (shape === 'ring')"), strings.Index(body, "ctx.clearRect("); shape < clearIdx {
		t.Errorf("gauge.js drawGauge: ring branch at %d before clearRect at %d, want the ring drawn on a cleared canvas", shape, clearIdx)
	}
}
