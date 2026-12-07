package web

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// sparkDotReach is the distance from the newest point's centre to the edge of
// its ring for Clear's 8 px dot: radius 4 plus a 3 px ring (plan.md, Approach,
// and Challenge notes, minor 1). The dot must stay inside the canvas, so the
// plot is inset by at least this much in Clear and Console (Berry's 10 px dot
// reaches 8, TestChartJS_BerrySparkline_AC8).
const sparkDotReach = 4 + 3

// TestChartJS_Sparkline_AC7 guards the sparkline style of feature 217 as the
// feature 219 declares it: Clear's 2 px round-joined accent line (the width
// through the --spark-line-width token), a fill fading to transparent built
// without string concatenation on the colour, a dot with a card-coloured ring
// at the newest point, nothing drawn below two points, and a plot inset that
// keeps the dot inside the canvas.
func TestChartJS_Sparkline_AC7(t *testing.T) {
	js := readAsset(t, "chart.js")
	body := jsFunctionBody(js, "function drawSparkline(")
	if strings.TrimSpace(body) == "" {
		t.Fatal("chart.js: expected a function drawSparkline")
	}

	t.Run("AC7 line, gradient fade and dot", func(t *testing.T) {
		checkSparklineStyle(t, js, body)
	})

	t.Run("AC7 fewer than two points draw nothing", func(t *testing.T) {
		checkSparklineGuard(t, body)
	})

	t.Run("AC7 dot stays inside the canvas", func(t *testing.T) {
		checkSparklinePad(t, js, body)
	})
}

// checkSparklineStyle checks the line, the gradient fade and the dot of the
// sparkline: drawSparkline takes its style from sparkStyle and draws grid,
// fill, line and dot in that order; Clear's values are asserted from its block.
func checkSparklineStyle(t *testing.T, js, body string) {
	t.Helper()
	checkAssetParts(t, []assetCheck{
		{"drawSparkline", body, []string{
			"sparkStyle(canvas)", "drawSparkGrid(", "fillSparkline(", "traceSparkline(", "drawSparkDot(",
			"ctx.lineJoin = 'round'", "ctx.stroke()", "themeColor('--accent', canvas)",
		}},
		{"fillSparkline (fade)", jsFunctionBody(js, "function fillSparkline("), []string{
			"createLinearGradient(", "destination-out", "source-over", "globalAlpha",
		}},
		{"drawSparkDot (ring)", jsFunctionBody(js, "function drawSparkDot("), []string{"arc(", "cardBg"}},
		{"sparkStyle", jsFunctionBody(js, "function sparkStyle("), []string{
			"themeNumber('--spark-line-width'", "themeNumber('--spark-fill-alpha', 0, 1, canvas)", "themeColor('--card-bg')",
		}},
	})
	checkAssetPartsAbsent(t, []assetCheck{
		{"drawSparkline (width through the token, fill works for any CSS colour)", body, []string{"color + '", "ctx.lineWidth = 2;", "lineWidth = 1.5"}},
	})
	if !regexp.MustCompile(`ctx\.lineWidth\s*=\s*\w+\.lineWidth\s*;`).MatchString(body) {
		t.Error("chart.js drawSparkline: expected ctx.lineWidth = <style>.lineWidth; (the --spark-line-width token)")
	}
	if n := strings.Count(jsFunctionBody(js, "function drawSparkDot("), "arc("); n < 2 {
		t.Errorf("chart.js drawSparkDot: %d arc( calls, want at least 2 (ring and dot)", n)
	}
	checkSparklineOrder(t, body)
	checkClearSparklineTokens(t, readAsset(t, "style.css"))
}

// checkSparklineOrder checks that drawSparkline draws grid, fill, line and dot in that order.
func checkSparklineOrder(t *testing.T, body string) {
	t.Helper()
	last := -1
	for _, call := range []string{"drawSparkGrid(", "fillSparkline(", "ctx.stroke()", "drawSparkDot("} {
		i := strings.Index(body, call)
		if i < 0 || i < last {
			t.Errorf("chart.js drawSparkline: %s at %d, want grid, fill, line, dot in that order (previous call at %d)", call, i, last)
		}
		last = i
	}
}

// checkClearSparklineTokens checks Clear's drawing values (the blocks of all three of its palette selectors).
func checkClearSparklineTokens(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	want := map[string]string{
		"--spark-line-width": "2", "--spark-shape": "line", "--spark-fill": "fade", "--spark-dot": "ring", "--spark-grid": "none",
	}
	for _, sel := range []string{selLight, selDark, selMediaDark} {
		block, _ := blockTokens(rules, sel)
		for _, d := range tokenDiffs(sel, block, want) {
			t.Error(d)
		}
	}
}

// checkSparklineGuard checks that nothing is drawn before the points.length < 2 guard.
func checkSparklineGuard(t *testing.T, body string) {
	t.Helper()
	guard := strings.Index(body, "points.length < 2")
	if guard < 0 {
		t.Fatal("chart.js drawSparkline: expected the points.length < 2 guard")
	}
	if !strings.Contains(body[guard:guard+80], "return") {
		t.Errorf("chart.js drawSparkline: the points.length < 2 guard does not return")
	}
	for _, call := range []string{
		"beginPath(", "stroke(", "fill(", "arc(", "createLinearGradient(",
		"drawSparkGrid(", "traceSparkline(", "fillSparkline(", "drawSparkDot(",
	} {
		if i := strings.Index(body, call); i >= 0 && i < guard {
			t.Errorf("chart.js drawSparkline: %s comes before the points.length < 2 guard", call)
		}
	}
}

// sparkDotRing is the file constant SPARK_DOT_RING of chart.js: the 3 px ring around the end dot.
const sparkDotRing = 3

var (
	sparkPadRE           = regexp.MustCompile(`const pad\s*=\s*style\.dotSize\s*/\s*2\s*\+\s*SPARK_DOT_RING\s*;`)
	sparkRingRE          = regexp.MustCompile(`(?m)^const SPARK_DOT_RING\s*=\s*(\d+)\s*;`)
	sparkLiteralRadiusRE = regexp.MustCompile(`\barc\(\s*last\.x\s*,\s*last\.y\s*,\s*\d`)
	sparkDotSizeRE       = regexp.MustCompile(`themeNumber\('--spark-dot-size',\s*2,\s*16\)`)
)

// sparkPad mirrors the inset of drawSparkline for a dot of dotSize px: the dot's radius plus the ring.
func sparkPad(dotSize float64) float64 { return dotSize/2 + sparkDotRing }

// checkSparklinePad checks that the plot inset is derived from the dot size and
// keeps the dot and its ring inside the canvas: at least 7 px for Clear's 8 px
// dot (radius 4 plus ring 3, as before the dot size was a token) and the dot's
// radius plus the ring for every theme's size (8 px in Clear and Console, 10 px
// in Berry), with the guard of fewer than two points still first.
func checkSparklinePad(t *testing.T, js, body string) {
	t.Helper()
	if !sparkPadRE.MatchString(body) {
		t.Fatal("chart.js drawSparkline: expected const pad = style.dotSize / 2 + SPARK_DOT_RING; (the inset derives from the dot size)")
	}
	m := sparkLiteralRadiusRE.FindString(jsFunctionBody(js, "function drawSparkDot("))
	if m != "" {
		t.Errorf("chart.js drawSparkDot: %q has a literal radius, want both radii from style.dotSize", m)
	}
	ring := sparkRingRE.FindStringSubmatch(js)
	if ring == nil || ring[1] != strconv.Itoa(sparkDotRing) {
		t.Fatalf("chart.js: SPARK_DOT_RING = %v, want a file constant `const SPARK_DOT_RING = %d;`", ring, sparkDotRing)
	}
	if style, pad, guard := strings.Index(body, "const style = sparkStyle(canvas);"), strings.Index(body, "const pad"), strings.Index(body, "points.length < 2"); guard < 0 || style < guard || pad < style {
		t.Errorf("chart.js drawSparkline: guard at %d, sparkStyle() at %d, pad at %d, want that order (the style is read before the inset, after the guard)", guard, style, pad)
	}
	fallbackDot, err := strconv.ParseFloat(parseDrawingFallbacks(readAsset(t, "theme-init.js"))["--spark-dot-size"], 64)
	if err != nil {
		t.Fatalf("theme-init.js: DRAWING_FALLBACKS['--spark-dot-size'] is not a number: %v", err)
	}
	if got := sparkPad(fallbackDot); got < sparkDotReach {
		t.Errorf("chart.js drawSparkline: pad = %v for Clear's %v px dot, want at least %d (dot radius 4 plus ring 3)", got, fallbackDot, sparkDotReach)
	}
	checkAssetParts(t, []assetCheck{
		{"drawSparkline x range uses pad", body, []string{"cssWidth - pad * 2", "cssHeight - pad * 2", "cssHeight - pad -"}},
		{"drawSparkline flat-series padding kept", body, []string{"min -= 1;", "max += 1;"}},
	})
}

// TestChartJS_TimeChart_AC7 guards drawTimeChart (feature 183): the openHAB
// memory chart places points by time, not by index like drawSparkline, breaks
// the line across a gap, marks restarts and scales y from 0.
func TestChartJS_TimeChart_AC7(t *testing.T) {
	js := readAsset(t, "chart.js")
	body := jsFunctionBody(js, "function drawTimeChart(")

	checkAssetParts(t, []assetCheck{
		{"drawTimeChart", body, []string{
			"opts.from", "opts.to", "opts.gapMs", "opts.markers", "opts.markerColor",
			"moveTo(", "lineTo(", "setLineDash(", "stroke()", "p.t", "p.v",
		}},
	})
	checkAssetPartsAbsent(t, []assetCheck{
		{"drawTimeChart (no index spacing, no fill)", body, []string{"stepX", "fill()", "innerHTML"}},
	})
	patterns := []struct{ name, re string }{
		{"a break where neighbors are more than opts.gapMs apart", `>\s*(opts\.)?gapMs`},
		{"a y scale starting at 0", `\b\w*[mM]in\w*\s*=\s*0\b`},
		{"a y scale ending at the largest value", `valueRange\([^)]*\)\.hi\b`},
	}
	for _, p := range patterns {
		if !regexp.MustCompile(p.re).MatchString(body) {
			t.Errorf("chart.js drawTimeChart: expected %s (pattern %s)", p.name, p.re)
		}
	}
}

// TestBrowser_DetailChartLargeSeries_AC2 checks that the Temperature detail view
// of a series above the argument limit of a spread (issue #336) draws the chart
// and reads the series' minimum, average and maximum.
func TestBrowser_DetailChartLargeSeries_AC2(t *testing.T) {
	browser := newBrowser(t)
	prov := newFakeProvider()
	prov.setSparkSeries(fakeSeries(20, 30, 25), largeTempSeries())
	p := openDashboard(t, browser, prov, dashSetup{})
	requireSpreadThrows(t, p)

	p.do(t, "document.getElementById('card-temperature').click()")

	if got := len(p.draws(t, "#detail-chart").Strokes); got < 1 {
		t.Errorf("#detail-chart strokes = %d, want at least 1", got)
	}
	// Average: 50 + (41.5 - 50 + 63.5 - 50) / 250000 = 50.00002 -> 50.0.
	want := "Now 50.0 °C · min 41.5 °C · avg 50.0 °C · max 63.5 °C · 250000 samples"
	if got := evalJS[string](t, p, "document.getElementById('detail-stats').textContent"); got != want {
		t.Errorf("detail statistics = %q, want %q", got, want)
	}
}

// spreadIntoMinMax matches a spread anywhere in the argument list of
// Math.min / Math.max, and an .apply call on either.
var spreadIntoMinMax = regexp.MustCompile(`Math\.(min|max)\([^)]*\.\.\.|Math\.(min|max)\.apply\(`)

// TestChartJS_NoSpreadIntoMinMax_AC3 guards issue #336: a series may hold up to
// 1,000,000 points, more than an engine accepts as arguments, so no dashboard
// script spreads values into Math.min or Math.max.
func TestChartJS_NoSpreadIntoMinMax_AC3(t *testing.T) {
	t.Run("AC3 the scan matches the forbidden forms", func(t *testing.T) {
		for _, in := range []string{"Math.min(...v)", "Math.max( ...v)", "Math.max(0, ...v)", "Math.min(a, b, ...v.map(x => x))", "Math.max.apply(null, v)", "Math.min.apply(Math, v)"} {
			if !spreadIntoMinMax.MatchString(in) {
				t.Errorf("scan on %q: no match, want a match", in)
			}
		}
	})
	t.Run("AC3 the scan passes the calls the scripts keep", func(t *testing.T) {
		for _, in := range []string{"Math.min(Math.max(value, 0), 100)", "Math.max(0, Math.floor(seconds || 0))", "Math.max(1, Math.min(ring.width, ring.height) / 2)"} {
			if spreadIntoMinMax.MatchString(in) {
				t.Errorf("scan on %q: match, want none", in)
			}
		}
	})
	for _, name := range []string{"app.js", "chart.js", "gauge.js", "theme-init.js"} {
		t.Run("AC3 "+name+" has no spread into Math.min or Math.max", func(t *testing.T) {
			js := readAsset(t, name)
			if m := spreadIntoMinMax.FindString(js); m != "" {
				t.Errorf("%s: found %q, want no spread or .apply into Math.min or Math.max", name, m)
			}
		})
	}
}

// TestChartJS_ConsoleSparkline_AC7 guards Console's sparkline and detail chart:
// a stepped line in --text (Console's --accent) with a flat low-opacity fill, a
// solid baseline and two dashed grid lines and no end dot, all declared as
// tokens and drawn by drawSparkline's helpers; the detail chart is drawn by
// drawSparkline as well.
func TestChartJS_ConsoleSparkline_AC7(t *testing.T) {
	js := readAsset(t, "chart.js")
	css := readAsset(t, "style.css")
	body := jsFunctionBody(js, "function drawSparkline(")

	t.Run("AC7 Console declares the stepped style and a --text line in all three blocks", func(t *testing.T) {
		checkConsoleSparkTokens(t, css)
	})
	t.Run("AC7 sparkStyle reads every property with its allowed words", func(t *testing.T) {
		checkAssetParts(t, []assetCheck{{"sparkStyle", jsFunctionBody(js, "function sparkStyle("), []string{
			"themeKeyword('--spark-shape', ['line', 'step'])",
			"themeKeyword('--spark-fill', ['fade', 'flat'])",
			"themeKeyword('--spark-dot', ['ring', 'none'])",
			"themeKeyword('--spark-grid', ['none', 'lines'])",
			"themeColor('--border')",
		}}})
	})
	t.Run("AC7 drawSparkline derives the stepping from the shape and draws grid and dot by the style", func(t *testing.T) {
		checkSparklineBranches(t, body)
	})
	t.Run("AC7 a stepped path holds each point to the next x, then goes vertical", func(t *testing.T) {
		trace := jsFunctionBody(js, "function traceSparkline(")
		requireContains(t, "traceSparkline", trace, "moveTo(", "stepped")
		if n := strings.Count(trace, "lineTo("); n < 2 {
			t.Errorf("chart.js traceSparkline: %d lineTo( calls, want a horizontal and a vertical segment (at least 2)", n)
		}
	})
	t.Run("AC7 the fill is flat or faded by the style", func(t *testing.T) {
		requireContains(t, "fillSparkline", jsFunctionBody(js, "function fillSparkline("), "'flat'", "'fade'", "closePath(", "fillAlpha")
	})
	t.Run("AC7 the grid is a solid baseline and two dashed lines at 25 % and 62.5 % of the height", func(t *testing.T) {
		checkSparkGrid(t, jsFunctionBody(js, "function drawSparkGrid("))
	})
	t.Run("AC7 the detail chart is drawn by drawSparkline", func(t *testing.T) {
		requireContains(t, "renderDetailChart", jsFunctionBody(readAsset(t, "app.js"), "function renderDetailChart("), "drawSparkline(")
	})
}

// checkConsoleSparkTokens checks Console's sparkline tokens and its --text line in its three blocks.
func checkConsoleSparkTokens(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	want := map[string]string{
		"--spark-line-width": "1.5", "--spark-shape": "step", "--spark-fill": "flat", "--spark-dot": "none", "--spark-grid": "lines",
	}
	light, dark, media := themeSelectors("console", false)
	for _, sel := range []string{light, dark, media} {
		block, n := blockTokens(rules, sel)
		if n != 1 {
			t.Errorf("%s: %d rules, want 1", sel, n)
		}
		for _, d := range tokenDiffs(sel, block, want) {
			t.Error(d)
		}
		if block["--accent"] != block["--text"] {
			t.Errorf("%s: --accent = %q, want --text %q (the line is drawn in --accent)", sel, block["--accent"], block["--text"])
		}
	}
}

// checkSparklineBranches checks the style-dependent branches of drawSparkline.
func checkSparklineBranches(t *testing.T, body string) {
	t.Helper()
	for _, re := range []string{
		`\.shape\s*===\s*'step'`,
		`\.grid\s*[!=]==\s*'(lines|none)'`,
		`\.dot\s*[!=]==\s*'(ring|none)'`,
	} {
		if !regexp.MustCompile(re).MatchString(body) {
			t.Errorf("chart.js drawSparkline: expected a match for %s", re)
		}
	}
}

// checkSparkGrid checks the baseline and the two dashed lines of drawSparkGrid.
func checkSparkGrid(t *testing.T, grid string) {
	t.Helper()
	requireContains(t, "drawSparkGrid", grid, "setLineDash([2, 4])", "setLineDash([])", "stroke(", "strokeStyle")
	for _, re := range []string{`0?\.25\b|/ 4\b`, `0?\.625\b|5 / 8\b`} {
		if !regexp.MustCompile(re).MatchString(grid) {
			t.Errorf("chart.js drawSparkGrid: expected a grid line position matching %s", re)
		}
	}
}

// TestChartJS_BerrySparkline_AC8 guards the Berry sparkline and detail chart
// (feature 220, AC8): the drawing properties Berry declares in all three
// blocks (a 2.5 px accent line, a fade fill at 26 % light and 30 % dark, a 10 px
// ring dot), the dot size read through themeNumber within 2 to 16 with Clear's
// 8 as fallback, and a plot inset derived from the dot size and its 3 px ring,
// so the 10 px dot with its ring is never clipped (8 px for Berry, 7 px for
// Clear and Console as before), while nothing is drawn below two points.
func TestChartJS_BerrySparkline_AC8(t *testing.T) {
	js := readAsset(t, "chart.js")
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC8 Berry declares the line, fill, dot and dot size in every block", func(t *testing.T) {
		checkBerrySparkTokens(t, rules)
	})
	t.Run("AC8 sparkStyle reads the dot size within 2 to 16 and the style reaches the dot", func(t *testing.T) {
		style := jsFunctionBody(js, "function sparkStyle(")
		if !sparkDotSizeRE.MatchString(style) || !strings.Contains(style, "dotSize:") {
			t.Errorf("chart.js sparkStyle = %q, want dotSize: themeNumber('--spark-dot-size', 2, 16)", style)
		}
		requireContains(t, "drawSparkline", jsFunctionBody(js, "function drawSparkline("), "drawSparkDot(ctx, xy[xy.length - 1], color, style)")
	})
	t.Run("AC8 the dot is drawn at the dot size and its ring 3 px wider in the card colour", func(t *testing.T) {
		checkSparkDotDrawing(t, jsFunctionBody(js, "function drawSparkDot("))
	})
	for _, c := range []struct {
		theme, selector string
		dot, pad        float64
	}{
		{"Clear", selLight, 8, 7},
		{"Console", consoleScope, 8, 7},
		{"Berry", `:root[data-style="berry"]`, 10, 8},
	} {
		t.Run("AC8 "+c.theme+" inset keeps its dot and ring inside the canvas", func(t *testing.T) {
			checkThemeSparkInset(t, rules, c.theme, c.selector, c.dot, c.pad)
		})
	}
	t.Run("AC8 the dot size is bounded 2 to 16 and Clear's value is the fallback", func(t *testing.T) {
		bounds, ok := numberReads(t)["--spark-dot-size"]
		if !ok || bounds != [2]float64{2, 16} {
			t.Errorf("chart.js: themeNumber('--spark-dot-size') bounds = %v (read: %v), want [2 16]", bounds, ok)
		}
		if got := parseDrawingFallbacks(readAsset(t, "theme-init.js"))["--spark-dot-size"]; got != "8" {
			t.Errorf("DRAWING_FALLBACKS['--spark-dot-size'] = %q, want Clear's 8", got)
		}
	})
	t.Run("AC8 fewer than two points draw nothing and the detail chart uses the same style", func(t *testing.T) {
		checkSparklineGuard(t, jsFunctionBody(js, "function drawSparkline("))
		requireContains(t, "renderDetailChart", jsFunctionBody(readAsset(t, "app.js"), "function renderDetailChart("), "drawSparkline(")
	})
}

// checkBerrySparkTokens checks Berry's sparkline tokens, the accent and the card colour in its three blocks.
func checkBerrySparkTokens(t *testing.T, rules []cssRule) {
	t.Helper()
	light, dark, media := themeSelectors("berry", false)
	for sel, alpha := range map[string]string{light: "0.26", dark: "0.30", media: "0.30"} {
		block, _ := blockTokens(rules, sel)
		want := map[string]string{
			"--spark-line-width": "2.5", "--spark-shape": "line", "--spark-fill": "fade", "--spark-dot": "ring",
			"--spark-grid": "none", "--spark-dot-size": "10", "--spark-fill-alpha": alpha,
		}
		for _, d := range tokenDiffs(sel, block, want) {
			t.Error(d)
		}
		if block["--accent"] == "" || block["--card-bg"] == "" {
			t.Errorf("%s: --accent = %q, --card-bg = %q, want both declared (the line and the dot ring are drawn in them)", sel, block["--accent"], block["--card-bg"])
		}
	}
}

// checkSparkDotDrawing checks that drawSparkDot sizes the ring from the dot size and the ring constant and draws it before the dot.
func checkSparkDotDrawing(t *testing.T, dot string) {
	t.Helper()
	requireContains(t, "drawSparkDot", dot, "style.dotSize", "SPARK_DOT_RING", "style.cardBg")
	ring, fillRing, fillCore := strings.Index(dot, "SPARK_DOT_RING"), strings.Index(dot, "style.cardBg"), strings.Index(dot, "= color")
	if fillRing < 0 || fillCore < fillRing || ring > fillRing {
		t.Errorf("chart.js drawSparkDot: ring radius at %d, ring fill style.cardBg at %d, dot fill `= color` at %d, want the ring sized and drawn first in the card colour, then the dot in the line colour", ring, fillRing, fillCore)
	}
	if n := strings.Count(dot, "arc("); n != 2 {
		t.Errorf("chart.js drawSparkDot: %d arc( calls, want 2 (ring and dot)", n)
	}
}

// checkThemeSparkInset checks a theme's dot size token and the inset derived from it.
func checkThemeSparkInset(t *testing.T, rules []cssRule, theme, selector string, dot, pad float64) {
	t.Helper()
	block, _ := blockTokens(rules, selector)
	size, err := strconv.ParseFloat(block["--spark-dot-size"], 64)
	if err != nil || size != dot {
		t.Fatalf("%s --spark-dot-size = %q, want %v", selector, block["--spark-dot-size"], dot)
	}
	if got := sparkPad(size); got != pad {
		t.Errorf("%s: inset = %v, want %v (dot radius %v plus the %d px ring)", theme, got, pad, size/2, sparkDotRing)
	}
}

// fillAlphaTol is the tolerance of a compared fill alpha: the context keeps
// globalAlpha as a float32.
const fillAlphaTol = 1e-6

// openThemeState opens the dashboard with theme stored in the mode state st.
func openThemeState(t *testing.T, browser context.Context, theme string, st paletteState) *dashPage {
	t.Helper()
	entries := map[string]string{"pimonitor-style": theme}
	for k, v := range st.entries {
		entries[k] = v
	}
	return openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: entries, Scheme: st.scheme})
}

// openCPUDetail opens the detail dialog of the CPU card.
func openCPUDetail(t *testing.T, p *dashPage) {
	t.Helper()
	p.do(t, "document.getElementById('card-cpu').click()")
}

// rootToken returns the computed value of the custom property name on the root.
func rootToken(t *testing.T, p *dashPage, name string) string {
	t.Helper()
	return evalJS[string](t, p, fmt.Sprintf("getComputedStyle(document.documentElement).getPropertyValue(%q).trim()", name))
}

// areaFill returns the first fill of the latest draw of the canvas selector
// matches: the area fill of a sparkline. It fails the test without one, so a
// canvas that drew no fill never passes vacuously.
func areaFill(t *testing.T, p *dashPage, selector string) canvasFill {
	t.Helper()
	fills := p.draws(t, selector).Fills
	if len(fills) == 0 {
		t.Fatalf("%s: the latest draw recorded no fill", selector)
	}
	return fills[0]
}

// fillProblems reports an area fill whose alpha or colour differs from want.
func fillProblems(what string, got canvasFill, alpha float64, color string) []string {
	var out []string
	if math.Abs(got.Alpha-alpha) > fillAlphaTol {
		out = append(out, fmt.Sprintf("%s: fill alpha = %v, want %v", what, got.Alpha, alpha))
	}
	if normCSS(got.Style) != normCSS(color) {
		out = append(out, fmt.Sprintf("%s: fill style = %q, want %q", what, got.Style, color))
	}
	return out
}

// consoleFillAlpha is Console's sparkline fill alpha in the mode of st.
func consoleFillAlpha(st paletteState) float64 {
	if st.mode == 0 {
		return 0.07
	}
	return 0.09
}

// TestBrowser_DetailChartFillAlpha_AC1 checks, in headless Chrome, that the
// detail chart's area fill has Console's alpha and the root --text colour with
// Console Color active as with Console, in each of the four mode states
// (issue 318, AC1).
func TestBrowser_DetailChartFillAlpha_AC1(t *testing.T) {
	t.Run("AC1 the fill comparison reports a wrong alpha and a wrong colour and accepts a respelling", func(t *testing.T) {
		if got := fillProblems("fixture", canvasFill{Alpha: 0.12, Style: "#0B0F14"}, 0.07, "#0b0f14"); len(got) != 1 {
			t.Errorf("fillProblems(alpha 0.12) = %v, want only the alpha", got)
		}
		if got := fillProblems("fixture", canvasFill{Alpha: 0.07, Style: "#111111"}, 0.07, "#0b0f14"); len(got) != 1 {
			t.Errorf("fillProblems(colour #111111) = %v, want only the colour", got)
		}
		if got := fillProblems("fixture", canvasFill{Alpha: 0.07, Style: "#0B0F14"}, 0.07, "#0b0f14"); len(got) != 0 {
			t.Errorf("fillProblems(equal) = %v, want none", got)
		}
	})

	browser := newBrowser(t)
	for _, theme := range []string{"console-color", "console"} {
		for _, st := range paletteStates {
			t.Run("AC1 "+theme+" detail chart fill: "+st.name, func(t *testing.T) {
				p := openThemeState(t, browser, theme, st)
				openCPUDetail(t, p)
				got := areaFill(t, p, "#detail-chart")
				reportAll(t, fillProblems(theme+", "+st.name, got, consoleFillAlpha(st), rootToken(t, p, "--text")))
			})
		}
	}
}

// TestBrowser_CardSparklineFillAlpha_AC2 checks, in headless Chrome, that with
// Console Color active the card sparklines keep their card's fill alpha (0.12
// light, 0.14 dark) and the card accent as the fill colour, in each of the four
// mode states (issue 318, AC2).
func TestBrowser_CardSparklineFillAlpha_AC2(t *testing.T) {
	browser := newBrowser(t)
	for _, st := range paletteStates {
		t.Run("AC2 console-color card sparkline fill: "+st.name, func(t *testing.T) {
			p := openThemeState(t, browser, "console-color", st)
			alpha := 0.12
			if st.mode != 0 {
				alpha = 0.14
			}
			for sel, token := range map[string]string{
				"#cpu-sparkline":  "--accent-cpu",
				"#temp-sparkline": "--accent-temperature",
			} {
				got := areaFill(t, p, sel)
				reportAll(t, fillProblems(sel+", "+st.name, got, alpha, rootToken(t, p, token)))
			}
		})
	}
}

// sparkAlphaThemes are the fill alphas (light, dark) of the themes that keep
// one alpha for the cards and the detail chart (issue 318, AC3).
var sparkAlphaThemes = []struct {
	id          string
	light, dark float64
}{
	{"clear", 0.28, 0.30},
	{"console", 0.07, 0.09},
	{"berry", 0.26, 0.30},
}

// TestBrowser_SparklineFillAlphaOtherThemes_AC3 checks, in headless Chrome,
// that in Clear, Console and Berry both card sparklines and the detail chart
// draw their area fill with the theme's alpha in each of the four mode states
// (issue 318, AC3).
func TestBrowser_SparklineFillAlphaOtherThemes_AC3(t *testing.T) {
	browser := newBrowser(t)
	for _, th := range sparkAlphaThemes {
		for _, st := range paletteStates {
			t.Run("AC3 "+th.id+" fill alpha: "+st.name, func(t *testing.T) {
				p := openThemeState(t, browser, th.id, st)
				openCPUDetail(t, p)
				alpha := th.light
				if st.mode != 0 {
					alpha = th.dark
				}
				checkFillAlphas(t, p, th.id+", "+st.name, alpha)
			})
		}
	}
}

// checkFillAlphas checks that the two card sparklines and the detail chart
// draw their area fill with alpha.
func checkFillAlphas(t *testing.T, p *dashPage, what string, alpha float64) {
	t.Helper()
	for _, sel := range []string{"#cpu-sparkline", "#temp-sparkline", "#detail-chart"} {
		got := areaFill(t, p, sel)
		if math.Abs(got.Alpha-alpha) > fillAlphaTol {
			t.Errorf("%s, %s: fill alpha = %v, want %v", what, sel, got.Alpha, alpha)
		}
	}
}

// TestBrowser_DetailChartAlphaOnSwitch_AC6 checks that switching the theme or
// the mode while the detail dialog is open redraws the detail chart with the
// new theme's fill alpha (issue 318, AC6).
func TestBrowser_DetailChartAlphaOnSwitch_AC6(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Scheme: "light"})
	openLayoutDialog(t, p) // builds the theme picker
	p.do(t, "document.getElementById('layout-modal-close').click()")
	openCPUDetail(t, p)
	pickTheme := func(id string) {
		p.do(t, fmt.Sprintf(`{ const radio = document.querySelector('#style-options input[value=%q]');
			radio.checked = true; radio.dispatchEvent(new Event('change')); }`, id))
	}
	steps := []struct {
		what  string
		do    func()
		alpha float64
	}{
		{"Clear, OS light, when opened", func() {}, 0.28},
		{"Console Color chosen", func() { pickTheme("console-color") }, 0.07},
		{"OS scheme dark", func() { p.setScheme(t, "dark") }, 0.09},
		{"Clear chosen again", func() { pickTheme("clear") }, 0.30},
	}
	for _, step := range steps {
		step.do()
		t.Run("AC6 "+step.what, func(t *testing.T) {
			got := areaFill(t, p, "#detail-chart")
			if math.Abs(got.Alpha-step.alpha) > fillAlphaTol {
				t.Errorf("%s: detail chart fill alpha = %v, want %v", step.what, got.Alpha, step.alpha)
			}
		})
	}
}
