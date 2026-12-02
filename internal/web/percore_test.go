package web

import (
	"regexp"
	"strings"
	"testing"
)

// This file guards the per-core CPU meters of the dashboard (issue #221): the
// markup of the list, the page-script functions levelName, perCoreMeter and
// renderPerCore, and the three theme renderings in the stylesheet. The stack
// has no JavaScript runner, so the tests scan the embedded assets as text; the
// rendering itself is checked in the running dashboard (plan, AC7 run).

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

const (
	warnFill = `.core-meter[data-level="warn"] .core-fill`
	critFill = `.core-meter[data-level="crit"] .core-fill`
	warnVal  = `.core-meter[data-level="warn"] .core-value`
	critVal  = `.core-meter[data-level="crit"] .core-value`
)

func TestAppJS_PerCoreMeters_AC1(t *testing.T) {
	js := readAsset(t, "app.js")

	t.Run("AC1 perCoreMeter builds the meter by createElement with label, value and bar", func(t *testing.T) {
		body := requireJSBody(t, js, "function perCoreMeter(")
		requireContains(t, "perCoreMeter", body,
			"createElement('li')", "core-meter", "core-label", "'C' + index",
			"core-value", "core-number", "core-unit", "'%'", "core-bar", "core-fill", "textContent")
	})

	t.Run("AC1 renderPerCore writes the whole-number value and the clamped fill", func(t *testing.T) {
		body := requireJSBody(t, js, "function renderPerCore(")
		requireContains(t, "renderPerCore", body, ".toFixed(0)", "'--meter-fill'", "textContent")
		requireMatch(t, "renderPerCore", body, `Math\.min\(Math\.max\(\w+, 0\), 100\)`)
	})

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

func TestStyleCSS_PerCoreFill_AC1(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	fill := `re:var\(--meter-fill`

	t.Run("AC1 Clear and Console fills take their width from --meter-fill", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{{[]string{".core-fill"}, "width", fill}}, false)
		checkWants(t, rules, "", []cssWant{{[]string{".core-fill"}, "width", fill}}, false)
	})
	t.Run("AC1 Berry's fill takes its height from --meter-fill", func(t *testing.T) {
		checkWants(t, rules, berryScope, []cssWant{{[]string{".core-fill"}, "height", fill}}, true)
	})
}

func TestAppJS_PerCoreEmpty_AC2(t *testing.T) {
	js := readAsset(t, "app.js")

	t.Run("AC2 renderMetrics calls renderPerCore outside any per_core_percent condition", func(t *testing.T) {
		body := requireJSBody(t, js, "function renderMetrics(")
		requireMatch(t, "renderMetrics", body, `renderPerCore\(\s*snap\.cpu\.per_core_percent\b`)
		requireAbsent(t, "renderMetrics", body, "setText('cpu-per-core'")
		if regexp.MustCompile(`if\s*\([^\n]*per_core_percent`).MatchString(body) {
			t.Errorf("renderMetrics guards per_core_percent with a condition")
		}
	})
	t.Run("AC2 fewer than two values empty and hide the list", func(t *testing.T) {
		body := requireJSBody(t, js, "function renderPerCore(")
		requireMatch(t, "renderPerCore", body, `length\s*<\s*2`)
		requireContains(t, "renderPerCore", body, "replaceChildren()", "classList.add('hidden')", "classList.remove('hidden')")
	})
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

func TestAppJS_PerCoreReuse_AC3(t *testing.T) {
	js := readAsset(t, "app.js")
	body := requireJSBody(t, js, "function renderPerCore(")

	cond := regexp.MustCompile(`if\s*\(\s*[\w.]*children\.length\s*!==\s*values\.length\s*\)`).FindString(body)
	if cond == "" {
		t.Fatalf("renderPerCore does not rebuild under children.length !== values.length")
	}
	rebuild := jsFunctionBody(body, cond)
	rest := body[strings.Index(body, cond)+len(cond):]

	t.Run("AC3 the meters are created only inside the count condition", func(t *testing.T) {
		requireContains(t, "the rebuild block", rebuild, "perCoreMeter(")
		requireAbsent(t, "the rebuild block", rebuild, "dataset.level", "setProperty(", "toFixed")
		if n := strings.Count(body, "perCoreMeter("); n != 1 {
			t.Errorf("renderPerCore calls perCoreMeter %d times, want 1", n)
		}
	})
	t.Run("AC3 the update loop runs on every poll after the condition", func(t *testing.T) {
		after := rest[len(rebuild):]
		requireContains(t, "the update code", after, "dataset.level", "setProperty(", "toFixed(0)")
	})
}

func TestAppJS_LevelName_AC4(t *testing.T) {
	js := readAsset(t, "app.js")

	t.Run("AC4 levelName checks crit before warn with greater than or equal", func(t *testing.T) {
		body := requireJSBody(t, js, "function levelName(")
		crit := regexp.MustCompile(`value\s*>=\s*crit`).FindStringIndex(body)
		warn := regexp.MustCompile(`value\s*>=\s*warn`).FindStringIndex(body)
		if crit == nil || warn == nil || crit[0] > warn[0] {
			t.Errorf("levelName compares crit at %v, warn at %v, want both with >= and crit first", crit, warn)
		}
		requireContains(t, "levelName", body, "'crit'", "'warn'", "'ok'")
	})
	t.Run("AC4 levelClass is built on levelName", func(t *testing.T) {
		body := requireJSBody(t, js, "function levelClass(")
		requireMatch(t, "levelClass", body, `return\s+'metric-'\s*\+\s*levelName\(\s*value,\s*warn,\s*crit\s*\)`)
	})
	t.Run("AC4 each meter's level comes from its unrounded value", func(t *testing.T) {
		body := requireJSBody(t, js, "function renderPerCore(")
		line := regexp.MustCompile(`dataset\.level\s*=[^\n]*`).FindString(body)
		if !strings.Contains(line, "levelName(") {
			t.Fatalf("renderPerCore sets dataset.level = %q, want a levelName call", line)
		}
		requireAbsent(t, "the dataset.level line", line, "toFixed", "Math.round", "parseInt", "Math.floor")
	})
	t.Run("AC4 the CPU thresholds are passed to renderPerCore", func(t *testing.T) {
		body := requireJSBody(t, js, "function renderMetrics(")
		requireMatch(t, "renderMetrics", body, `renderPerCore\([^)]*cpu_warn_percent[^)]*cpu_crit_percent`)
	})
}

func TestStyleCSS_PerCoreLevels_AC4(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC4 Clear and Berry fills use the ok-fill, warn and crit tokens", func(t *testing.T) {
		for _, scope := range []string{"", berryScope} {
			checkWants(t, rules, scope, []cssWant{
				{[]string{".core-fill"}, "background", "var(--ok-fill)"},
				{[]string{warnFill}, "background", "var(--warn)"},
				{[]string{critFill}, "background", "var(--crit)"},
			}, false)
		}
	})
	t.Run("AC4 Console's segmented fill uses the same tokens", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".core-fill"}, "background", segmented("var(--ok-fill)")},
			{[]string{warnFill}, "background", segmented("var(--warn)")},
			{[]string{critFill}, "background", segmented("var(--crit)")},
		}, true)
	})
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

func TestStyleCSS_PerCoreValueColour_AC5(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC5 the value is in the text colour, warn and crit in the ink colours", func(t *testing.T) {
		checkWants(t, rules, "", []cssWant{
			{[]string{".core-value"}, "color", "var(--text)"},
			{[]string{warnVal}, "color", "var(--warn-ink)"},
			{[]string{critVal}, "color", "var(--crit-ink)"},
		}, false)
	})
	t.Run("AC5 no theme rule colours a value otherwise", func(t *testing.T) {
		for _, r := range meterRules(rules) {
			for _, s := range r.selectors {
				checkValueColour(t, r, s)
			}
		}
	})
}

// checkValueColour fails when rule r, through selector s, gives a core value or
// number a colour other than the one its level allows.
func checkValueColour(t *testing.T, r cssRule, s string) {
	t.Helper()
	if !strings.Contains(s, ".core-value") && !strings.Contains(s, ".core-number") {
		return
	}
	want := "var(--text)"
	switch {
	case strings.Contains(s, `data-level="warn"`):
		want = "var(--warn-ink)"
	case strings.Contains(s, `data-level="crit"`):
		want = "var(--crit-ink)"
	}
	for _, d := range r.decls {
		if d.prop == "color" && d.value != want {
			t.Errorf("style.css: %s { color: %s }, want %s", s, d.value, want)
		}
	}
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
	t.Run("AC8 the meter text is DOM text and the bar is hidden from assistive technology", func(t *testing.T) {
		body := requireJSBody(t, readAsset(t, "app.js"), "function perCoreMeter(")
		requireMatch(t, "perCoreMeter", body, `setAttribute\('aria-hidden',\s*'true'\)`)
		requireMatch(t, "perCoreMeter", body, `\.textContent\s*=\s*'C'\s*\+\s*index`)
		requireMatch(t, "perCoreMeter", body, `\.textContent\s*=\s*'%'`)
	})
}

func TestAppJS_PerCoreNoAlerts_AC9(t *testing.T) {
	js := readAsset(t, "app.js")
	for _, sig := range []string{"function renderPerCore(", "function perCoreMeter(", "function levelName("} {
		t.Run("AC9 "+sig+" touches no alert element", func(t *testing.T) {
			body := strings.ToLower(requireJSBody(t, js, sig))
			requireAbsent(t, sig, body, "badge", "alert", "banner")
		})
	}
}

func TestAppJS_PerCoreNoInnerHTML_AC10(t *testing.T) {
	js := readAsset(t, "app.js")

	for _, sig := range []string{"function renderPerCore(", "function perCoreMeter("} {
		t.Run("AC10 "+sig+" builds nodes without innerHTML, inline style or theme branch", func(t *testing.T) {
			body := requireJSBody(t, js, sig)
			requireAbsent(t, sig, body,
				"innerHTML", "outerHTML", "insertAdjacentHTML", "style.width", "style.height", "style.cssText",
				"setAttribute('style'", `setAttribute("style"`, "data-style", "dataset.style", "documentElement")
			requireAbsent(t, sig, strings.ToLower(body), "console'", "berry", "clear")
		})
	}
	t.Run("AC10 renderPerCore sets exactly one fill value per meter", func(t *testing.T) {
		body := requireJSBody(t, js, "function renderPerCore(")
		if n := strings.Count(body, "setProperty("); n != 1 {
			t.Errorf("renderPerCore calls setProperty %d times, want 1 (--meter-fill)", n)
		}
	})
	t.Run("AC10 the id cpu-per-core stays", func(t *testing.T) {
		_ = cpuListTag(t)
		requireContains(t, "app.js", js, "'cpu-per-core'")
	})
}
