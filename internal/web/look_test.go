package web

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// This file guards the markup and script of the Clear look (issue #217) that
// is not about icons or the palette: the bar label split of Memory & Swap
// and Filesystems (AC6), the 44 px touch targets (AC5) and the absence of
// inline styles, inline scripts and foreign origins (AC11). It reads the embedded assets as text.

// unconditionalLevelClass matches a percentage element whose class is
// always extended with the level class, ok included.
var unconditionalLevelClass = regexp.MustCompile(`['"]bar-pct ['"]\s*\+\s*cls`)

func TestAppJS_BarLabelSplit_AC6(t *testing.T) {
	js := readAsset(t, "app.js")
	html := readAsset(t, "index.html")

	t.Run("AC6 Memory & Swap labels hold a percentage and a byte element", func(t *testing.T) {
		checkBarLabelMarkup(t, html)
	})

	t.Run("AC6 renderBar fills percentage and bytes separately by textContent", func(t *testing.T) {
		checkRenderBar(t, js)
	})

	t.Run("AC6 barRow builds percentage and bytes as two elements by textContent", func(t *testing.T) {
		checkBarRow(t, js)
	})

	t.Run("AC6 callers pass the bytes element id", func(t *testing.T) {
		requireContains(t, "app.js", js,
			"renderBar('mem-bar', 'mem-pct', 'mem-bytes',",
			"renderBar('swap-bar', 'swap-pct', 'swap-bytes',",
		)
	})
}

// checkBarLabelMarkup checks that the Memory and Swap labels hold a percentage and a byte element.
func checkBarLabelMarkup(t *testing.T, html string) {
	t.Helper()
	for _, prefix := range []string{"mem", "swap"} {
		for _, want := range []string{
			`<span class="bar-pct" id="` + prefix + `-pct">`,
			`<span class="bar-bytes" id="` + prefix + `-bytes">`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("index.html: expected %s", want)
			}
		}
	}
}

// checkRenderBar checks that renderBar fills the percentage and the bytes separately.
func checkRenderBar(t *testing.T, js string) {
	t.Helper()
	body := jsFunctionBody(js, "function renderBar(barId, pctId, bytesId, value, warn, crit, bytesText)")
	if strings.TrimSpace(body) == "" {
		t.Fatal("app.js: expected a function renderBar(barId, pctId, bytesId, value, warn, crit, bytesText)")
	}
	requireContains(t, "renderBar", body,
		"setText(pctId, value.toFixed(1) + ' %')",
		"'· ' + bytesText",
		"setText(bytesId,",
		"metric-ok",
	)
	if unconditionalLevelClass.MatchString(body) {
		t.Error("renderBar: expected the level class on the percentage only at warn and crit, not always")
	}
	if strings.Contains(body, "innerHTML") {
		t.Error("renderBar: expected no innerHTML")
	}
}

// checkBarRow checks that barRow builds the percentage and the bytes as two elements.
func checkBarRow(t *testing.T, js string) {
	t.Helper()
	body := jsFunctionBody(js, "function barRow(name, pct, warn, crit, bytesText)")
	if strings.TrimSpace(body) == "" {
		t.Fatal("app.js: expected a function barRow(name, pct, warn, crit, bytesText)")
	}
	requireContains(t, "barRow", body,
		"'bar-pct'",
		"'bar-bytes'",
		"pct.toFixed(1) + '%'",
		"'· ' + bytesText",
		"metric-ok",
	)
	if strings.Contains(body, "'% · '") {
		t.Error("barRow: expected percentage and bytes in separate elements, not one text")
	}
	if unconditionalLevelClass.MatchString(body) {
		t.Error("barRow: expected the level class on the percentage only at warn and crit, not always")
	}
	if strings.Contains(body, "innerHTML") {
		t.Error("barRow: expected no innerHTML")
	}
	if got := strings.Count(body, "textContent"); got < 3 {
		t.Errorf("barRow: textContent written %d times, want at least 3 (name, percentage, bytes)", got)
	}
}

// pxValue parses a whole-pixel length such as "44px"; ok is false for any
// other unit or spelling.
func pxValue(v string) (int, bool) {
	num, found := strings.CutSuffix(strings.TrimSpace(v), "px")
	if !found {
		return 0, false
	}
	n, err := strconv.Atoi(num)
	return n, err == nil
}

// The selectors of AC5: the first group needs a height of at least 44 px
// (min-height or height), the second one is icon-only and needs 44 px in both
// directions.
var (
	touchHeightOnly = []string{".card h2", ".card-header-btn", ".updates-button", ".range-button", ".layout-reset", ".apikey-submit"}
	touchSquare     = []string{".theme-toggle", ".layout-toggle", ".modal-close", ".layout-move"}
)

// atLeast44 reports whether decls give the dimension (its min- form or the
// plain property) at least 44 px.
func atLeast44(decls map[string]string, dim string) bool {
	for _, prop := range []string{"min-" + dim, dim} {
		if n, ok := pxValue(decls[prop]); ok && n >= 44 {
			return true
		}
	}
	return false
}

// touchTargetFailures returns one message per selector of AC5 that css does
// not size to at least 44 px.
func touchTargetFailures(css string) []string {
	rules := parseCSSRules(css)
	var out []string
	for _, sel := range touchHeightOnly {
		if !atLeast44(declsFor(rules, sel), "height") {
			out = append(out, sel+": height below 44px or missing")
		}
	}
	for _, sel := range touchSquare {
		d := declsFor(rules, sel)
		if !atLeast44(d, "height") || !atLeast44(d, "width") {
			out = append(out, sel+": width or height below 44px or missing")
		}
	}
	return out
}

func conformingTouchCSS() string {
	var b strings.Builder
	for _, sel := range touchHeightOnly {
		fmt.Fprintf(&b, "%s { min-height: 44px; }\n", sel)
	}
	for _, sel := range touchSquare {
		fmt.Fprintf(&b, "%s { width: 44px; height: 44px; }\n", sel)
	}
	return b.String()
}

func TestStyleCSS_TouchTargets_AC5(t *testing.T) {
	t.Run("AC5 every control is at least 44 px", func(t *testing.T) {
		for _, f := range touchTargetFailures(readAsset(t, "style.css")) {
			t.Error(f)
		}
	})

	t.Run("AC5 the scanner flags a small, missing or half-sized target", func(t *testing.T) {
		good := conformingTouchCSS()
		if got := touchTargetFailures(good); len(got) != 0 {
			t.Fatalf("scanner on a conforming sheet: got %v, want none", got)
		}
		cases := map[string]string{
			"43px high":      strings.Replace(good, ".range-button { min-height: 44px; }", ".range-button { min-height: 43px; }", 1),
			"unit in rem":    strings.Replace(good, ".updates-button { min-height: 44px; }", ".updates-button { min-height: 2.75rem; }", 1),
			"width only":     strings.Replace(good, ".modal-close { width: 44px; height: 44px; }", ".modal-close { width: 44px; }", 1),
			"rule missing":   strings.Replace(good, ".layout-reset { min-height: 44px; }", "", 1),
			"narrow icon":    strings.Replace(good, ".theme-toggle { width: 44px; height: 44px; }", ".theme-toggle { width: 36px; height: 44px; }", 1),
			"override later": good + ".card-header-btn { min-height: 20px; }\n",
		}
		for name, css := range cases {
			if css == good {
				t.Fatalf("%s: mutation did not change the sheet", name)
			}
			if len(touchTargetFailures(css)) == 0 {
				t.Errorf("%s: scanner reported nothing, want a failure", name)
			}
		}
	})
}

var (
	inlineStyleAttrRE = regexp.MustCompile(`(?i)<[a-z][^>]*\sstyle\s*=`)
	styleElementRE    = regexp.MustCompile(`(?i)<style[\s>]`)
	scriptElementRE   = regexp.MustCompile(`(?is)<script([^>]*)>(.*?)</script\s*>`)
	scriptSrcRE       = regexp.MustCompile(`(?i)\ssrc\s*=`)
)

// inlineFindings reports a style attribute, a style element and a script
// element that has no src or has a body.
func inlineFindings(html string) []string {
	var out []string
	if inlineStyleAttrRE.MatchString(html) {
		out = append(out, "style attribute")
	}
	if styleElementRE.MatchString(html) {
		out = append(out, "style element")
	}
	for _, m := range scriptElementRE.FindAllStringSubmatch(html, -1) {
		if !scriptSrcRE.MatchString(m[1]) || strings.TrimSpace(m[2]) != "" {
			out = append(out, "inline script")
		}
	}
	return out
}

func TestIndexHTML_NoInlineStyle_AC11(t *testing.T) {
	t.Run("AC11 index.html has no inline style or script", func(t *testing.T) {
		if got := inlineFindings(readAsset(t, "index.html")); len(got) != 0 {
			t.Errorf("index.html: found %v, want none", got)
		}
	})

	t.Run("AC11 the scanner flags each kind of inline code", func(t *testing.T) {
		if got := inlineFindings(`<script src="a.js"></script><div class="x"><svg viewBox="0 0 1 1"></svg></div>`); len(got) != 0 {
			t.Fatalf("scanner on clean markup: got %v, want none", got)
		}
		for name, html := range map[string]string{
			"style attribute":       `<div style="width:1px"></div>`,
			"style attr on svg":     "<svg\n  STYLE = 'fill:red'></svg>",
			"style element":         `<style>.a{}</style>`,
			"script body":           `<script>alert(1)</script>`,
			"script without src":    `<script></script>`,
			"script src plus body":  `<script src="a.js">x()</script>`,
			"upper case script tag": `<SCRIPT>x()</SCRIPT>`,
		} {
			if len(inlineFindings(html)) == 0 {
				t.Errorf("%s: scanner reported nothing, want a finding", name)
			}
		}
	})
}

const svgNamespace = "http://www.w3.org/2000/svg"

var (
	absoluteURLRE = regexp.MustCompile(`(?i)https?://[^\s'"<>)]*`)
	protoRelRE    = regexp.MustCompile(`["'(=]\s*//[A-Za-z0-9]`)
	cssImportRE   = regexp.MustCompile(`(?i)@import\b`)
)

// originFindings lists every reference to another origin: an absolute URL
// other than the SVG namespace, a protocol-relative URL or a CSS @import.
func originFindings(text string) []string {
	var out []string
	for _, u := range absoluteURLRE.FindAllString(text, -1) {
		if u != svgNamespace {
			out = append(out, u)
		}
	}
	out = append(out, protoRelRE.FindAllString(text, -1)...)
	if cssImportRE.MatchString(text) {
		out = append(out, "@import")
	}
	return out
}

func TestAssets_NoOtherOrigin_AC11(t *testing.T) {
	t.Run("AC11 no asset references another origin", func(t *testing.T) {
		for _, name := range []string{"index.html", "style.css", "app.js", "chart.js", "gauge.js", "theme-init.js"} {
			if got := originFindings(readAsset(t, name)); len(got) != 0 {
				t.Errorf("%s: found %v, want none", name, got)
			}
		}
	})

	t.Run("AC11 the scanner allows the SVG namespace only", func(t *testing.T) {
		if got := originFindings(`<svg xmlns='http://www.w3.org/2000/svg'> // a comment`); len(got) != 0 {
			t.Fatalf("scanner on the SVG namespace: got %v, want none", got)
		}
		for name, text := range map[string]string{
			"https url":           `<img src="https://example.com/a.png">`,
			"http url":            `fetch('http://example.com/x')`,
			"other xml namespace": `xmlns="http://www.w3.org/1999/xlink"`,
			"protocol relative":   `<script src="//cdn.example.com/a.js">`,
			"css url":             `background: url(//cdn.example.com/a.png)`,
			"css import":          `@import "a.css";`,
			"upper case scheme":   `HTTPS://example.com`,
		} {
			if len(originFindings(text)) == 0 {
				t.Errorf("%s: scanner reported nothing, want a finding", name)
			}
		}
	})
}

// headingBtnInheriting lists the properties a <button> does not inherit by
// default, so .card-header-btn has to set them explicitly to look like the
// plain .card h2 headings (issue #217, heading 12 px, weight 600, uppercase,
// letter-spacing 0.06em, --muted).
var headingBtnInheriting = []string{"text-transform", "letter-spacing"}

// headingBtnMatches reports whether the button's value for prop is
// "inherit" or the same value the heading has.
func headingBtnMatches(btn, h2 map[string]string, prop string) bool {
	v, ok := btn[prop]
	if !ok {
		return false
	}
	v = normCSS(v)
	return v == "inherit" || v == normCSS(h2[prop])
}

// headingBtnFindings returns the ways .card-header-btn departs from the
// typography of .card h2 in css.
func headingBtnFindings(css string) []string {
	rules := parseCSSRules(css)
	h2 := declsFor(rules, ".card h2")
	btn := declsFor(rules, ".card-header-btn")
	var out []string
	for _, prop := range headingBtnInheriting {
		if !headingBtnMatches(btn, h2, prop) {
			out = append(out, fmt.Sprintf(".card-header-btn %s = %q, want inherit or %q (a <button> does not inherit it)", prop, btn[prop], h2[prop]))
		}
	}
	if c := normCSS(btn["color"]); c != "inherit" && c != "var(--muted)" {
		out = append(out, fmt.Sprintf(".card-header-btn color = %q, want inherit or var(--muted)", btn["color"]))
	}
	if normCSS(btn["font"]) != "inherit" {
		out = append(out, fmt.Sprintf(".card-header-btn font = %q, want inherit", btn["font"]))
	}
	for _, prop := range []string{"font-size", "font-weight"} {
		if v, ok := btn[prop]; ok && normCSS(v) != "inherit" && normCSS(v) != normCSS(h2[prop]) {
			out = append(out, fmt.Sprintf(".card-header-btn %s = %q, want the heading's %q", prop, v, h2[prop]))
		}
	}
	return out
}

func TestStyleCSS_HeadingButtonTypography_AC5(t *testing.T) {
	t.Run("AC5 clickable card heading buttons look like the plain headings", func(t *testing.T) {
		for _, f := range headingBtnFindings(readAsset(t, "style.css")) {
			t.Error(f)
		}
	})

	t.Run("AC5 the check accepts inherit and rejects a missing reset", func(t *testing.T) {
		const h2 = ".card h2 { font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); font-weight: 600; }\n"
		good := h2 + ".card-header-btn { font: inherit; color: inherit; text-transform: inherit; letter-spacing: inherit; }\n"
		bad := h2 + ".card-header-btn { font: inherit; color: inherit; }\n"
		if got := headingBtnFindings(good); len(got) != 0 {
			t.Errorf("conforming CSS: got findings %v, want none", got)
		}
		if got := headingBtnFindings(bad); len(got) != 2 {
			t.Errorf("CSS without text-transform and letter-spacing: got %d findings %v, want 2", len(got), got)
		}
	})
}

var headerToggleSelectors = []string{".theme-toggle", ".layout-toggle"}

var nonNegativeLengthRE = regexp.MustCompile(`^\+?(?:\d+|\d*\.\d+)(?:px|rem|em)?$`)

// headerToggleFocusFindings checks the keyboard focus ring and the hover
// state of one header button selector.
func headerToggleFocusFindings(rules []cssRule, sel string) []string {
	var out []string
	focus := declsFor(rules, sel+":focus-visible")
	if len(focus) == 0 {
		return []string{sel + ":focus-visible has no rule"}
	}
	if normCSS(focus["outline"]) != "2pxsolidvar(--accent)" {
		out = append(out, fmt.Sprintf("%s:focus-visible outline = %q, want 2px solid var(--accent)", sel, focus["outline"]))
	}
	if !nonNegativeLengthRE.MatchString(strings.TrimSpace(focus["outline-offset"])) {
		out = append(out, fmt.Sprintf("%s:focus-visible outline-offset = %q, want a non-negative length", sel, focus["outline-offset"]))
	}
	return append(out, headerToggleHoverFindings(rules, sel)...)
}

// headerToggleHoverFindings requires the soft-halo hover: the border keeps
// its resting colour, the box-shadow adds a 3px accent halo to the resting
// shadow, and no outline competes with the focus ring.
func headerToggleHoverFindings(rules []cssRule, sel string) []string {
	var out []string
	hover := declsFor(rules, sel+":hover")
	if _, ok := hover["border-color"]; ok {
		out = append(out, sel+":hover sets border-color, want the resting border")
	}
	if _, ok := hover["outline"]; ok {
		out = append(out, sel+":hover sets outline, want a box-shadow halo")
	}
	shadow := normCSS(hover["box-shadow"])
	for _, part := range []string{"var(--shadow)", "0003px", "color-mix(insrgb,var(--accent)", "transparent"} {
		if !strings.Contains(shadow, part) {
			out = append(out, fmt.Sprintf("%s:hover box-shadow = %q, want it to contain %q", sel, hover["box-shadow"], part))
		}
	}
	return out
}

func TestStyleCSS_HeaderButtonFocusRing_AC5(t *testing.T) {
	t.Run("AC5 header buttons have an explicit accent focus ring and a border-only hover", func(t *testing.T) {
		rules := parseCSSRules(readAsset(t, "style.css"))
		for _, sel := range headerToggleSelectors {
			for _, f := range headerToggleFocusFindings(rules, sel) {
				t.Error(f)
			}
		}
	})

	t.Run("AC5 the check accepts a conforming rule and rejects a missing ring", func(t *testing.T) {
		const halo = ".theme-toggle:hover { box-shadow: var(--shadow), 0 0 0 3px color-mix(in srgb, var(--accent) 18%, transparent); }\n"
		const ring = ".theme-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }\n"
		badRing := ".theme-toggle:focus-visible { outline: 2px solid #fff; outline-offset: -2px; }\n"
		oldHover := ".theme-toggle:hover { border-color: var(--accent); }\n"
		if f := headerToggleFocusFindings(parseCSSRules(halo+ring), ".theme-toggle"); len(f) != 0 {
			t.Errorf("conforming CSS: got findings %v, want none", f)
		}
		if f := headerToggleFocusFindings(parseCSSRules(halo+badRing), ".theme-toggle"); len(f) != 2 {
			t.Errorf("literal colour and negative offset: got %d findings %v, want 2", len(f), f)
		}
		if f := headerToggleFocusFindings(parseCSSRules(halo), ".theme-toggle"); len(f) != 1 {
			t.Errorf("no focus rule: got %d findings %v, want 1", len(f), f)
		}
		if f := headerToggleHoverFindings(parseCSSRules(oldHover), ".theme-toggle"); len(f) != 5 {
			t.Errorf("border-colour hover without halo: got %d findings %v, want 5", len(f), f)
		}
	})
}

// consoleScope is the prefix of every selector of a Console rule (decision
// 0038: Console's look is scoped rules plus tokens); berryScope is Berry's.
const (
	consoleScope = `:root[data-style="console"]`
	berryScope   = `:root[data-style="berry"]`
)

// cssWant is one expectation: the declaration prop (alternatives separated by
// "|") of any of the selectors sels (without the scope) has the value want.
// want is compared normalized (normCSS); a want starting with "re:" is a
// regular expression applied to the normalized value.
type cssWant struct {
	sels       []string
	prop, want string
}

// declValue returns the value of the last declaration of one of the props
// (separated by "|") in the rules whose selector list holds selector.
func declValue(rules []cssRule, selector, props string) (string, bool) {
	for _, prop := range strings.Split(props, "|") {
		if v, ok := declsFor(rules, selector)[prop]; ok {
			return v, true
		}
	}
	return "", false
}

// scopedValue returns the value a rule under scope gives prop for one of sels.
func scopedValue(rules []cssRule, scope, props string, sels []string) (string, bool) {
	for _, sel := range sels {
		if v, ok := declValue(rules, scope+" "+sel, props); ok {
			return v, true
		}
	}
	return "", false
}

// effectiveValue returns the value under scope, else the unscoped one.
func effectiveValue(rules []cssRule, scope, props string, sels []string) (string, bool) {
	if v, ok := scopedValue(rules, scope, props, sels); ok {
		return v, true
	}
	for _, sel := range sels {
		if v, ok := declValue(rules, sel, props); ok {
			return v, true
		}
	}
	return "", false
}

// wantMatches reports whether the declared value got meets want.
func wantMatches(got, want string) bool {
	if re, ok := strings.CutPrefix(want, "re:"); ok {
		return regexp.MustCompile(re).MatchString(normCSS(got))
	}
	return normCSS(got) == normCSS(want)
}

// checkWants checks each want against the value under scope (scopedOnly) or the effective value.
func checkWants(t *testing.T, rules []cssRule, scope string, wants []cssWant, scopedOnly bool) {
	t.Helper()
	for _, w := range wants {
		got, ok := effectiveValue(rules, scope, w.prop, w.sels)
		if scopedOnly {
			got, ok = scopedValue(rules, scope, w.prop, w.sels)
		}
		switch {
		case !ok:
			t.Errorf("style.css: %s { %s } is not declared under the scope, want %q", scope+" "+strings.Join(w.sels, " | "), w.prop, w.want)
		case !wantMatches(got, w.want):
			t.Errorf("style.css: %s { %s } = %q, want %q", scope+" "+strings.Join(w.sels, " | "), w.prop, got, w.want)
		}
	}
}

// scopedRules returns the non-palette rules that have a selector under scope.
func scopedRules(rules []cssRule, scope string) []cssRule {
	var out []cssRule
	for _, r := range rules {
		if isPaletteRule(r) {
			continue
		}
		for _, s := range r.selectors {
			if strings.HasPrefix(s, scope) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// hasScopedSelector reports whether a rule under scope has a selector holding every one of parts.
func hasScopedSelector(rules []cssRule, scope string, parts ...string) bool {
	for _, r := range scopedRules(rules, scope) {
		for _, s := range r.selectors {
			if containsAll(s, parts) {
				return true
			}
		}
	}
	return false
}

func containsAll(s string, parts []string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

// TestStyleCSS_ConsoleMonospace_AC4 guards Console's typeface: the monospace
// system stack of section 2 is written once, in one rule that covers the
// header, card titles, values, banner, buttons, dialogs and footer, and no
// font is added to the assets or requested.
func TestStyleCSS_ConsoleMonospace_AC4(t *testing.T) {
	css := readAsset(t, "style.css")
	rules := parseCSSRules(css)

	t.Run("AC4 the stack is declared once, in one Console rule", func(t *testing.T) {
		checkMonoStack(t, rules)
	})
	t.Run("AC4 that rule covers the elements of section 2", func(t *testing.T) {
		checkMonoCoverage(t, rules)
	})
	t.Run("AC4 Clear keeps the sans stack", func(t *testing.T) {
		got, ok := declValue(rules, "body", "font-family")
		if !ok || !strings.Contains(got, "system-ui") || strings.Contains(got, "monospace") {
			t.Errorf("style.css: body { font-family } = %q, want Clear's sans stack", got)
		}
	})
	t.Run("AC4 no font file, @font-face or font url", func(t *testing.T) {
		checkNoFontFiles(t, css)
	})
}

// monoRules returns the Console rules that declare a font-family.
func monoRules(rules []cssRule) []cssRule {
	var out []cssRule
	for _, r := range scopedRules(rules, consoleScope) {
		for _, d := range r.decls {
			if d.prop == "font-family" {
				out = append(out, r)
			}
		}
	}
	return out
}

// checkMonoStack checks the form of the stack and that it is declared once.
func checkMonoStack(t *testing.T, rules []cssRule) {
	t.Helper()
	mono := monoRules(rules)
	if len(mono) != 1 {
		t.Fatalf("style.css: %d Console rules declare font-family, want exactly 1 (the stack is written once)", len(mono))
	}
	for _, d := range mono[0].decls {
		if d.prop != "font-family" {
			continue
		}
		if !strings.Contains(d.value, "ui-monospace") || !strings.HasSuffix(d.value, "monospace") || strings.Contains(d.value, "system-ui") {
			t.Errorf("style.css: Console font-family = %q, want a system monospace stack (ui-monospace first, generic monospace last)", d.value)
		}
	}
}

// checkMonoCoverage checks the selector list of the monospace rule.
func checkMonoCoverage(t *testing.T, rules []cssRule) {
	t.Helper()
	mono := monoRules(rules)
	if len(mono) != 1 {
		t.Fatalf("style.css: %d Console rules declare font-family, want exactly 1", len(mono))
	}
	list := strings.Join(mono[0].selectors, ", ")
	if !strings.Contains(list, "button") {
		t.Errorf("style.css: the monospace rule %q does not cover buttons, which do not inherit the face", list)
	}
	if strings.Contains(list, consoleScope+" body") {
		return
	}
	for _, need := range []string{"header", "h2", ".metric-value", ".alert-banner", "dialog", "footer"} {
		if !strings.Contains(list, need) {
			t.Errorf("style.css: the monospace rule %q does not cover %s", list, need)
		}
	}
}

// checkNoFontFiles checks that no font is added to the assets or the stylesheet.
func checkNoFontFiles(t *testing.T, css string) {
	t.Helper()
	if strings.Contains(css, "@font-face") {
		t.Error("style.css: expected no @font-face")
	}
	if regexp.MustCompile(`(?i)url\([^)]*\.(woff2?|ttf|otf|eot)`).MatchString(css) {
		t.Error("style.css: expected no font url")
	}
	entries, err := fs.ReadDir(assetsFS, "assets")
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	for _, e := range entries {
		if regexp.MustCompile(`(?i)\.(woff2?|ttf|otf|eot)$`).MatchString(e.Name()) {
			t.Errorf("assets/%s: expected no font file", e.Name())
		}
	}
}

// TestStyleCSS_ConsoleCards_AC5 guards Console's cards: a 6 px radius, no
// shadow, a heading strip with a bottom border (the whole strip is the button of
// a clickable card), and card icons in --muted without a chip.
func TestStyleCSS_ConsoleCards_AC5(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC5 Console's blocks give the card a 6 px radius, no shadow and no chip", func(t *testing.T) {
		light, dark, media := themeSelectors("console", false)
		for _, sel := range []string{light, dark, media} {
			block, _ := blockTokens(rules, sel)
			want := map[string]string{"--radius-card": "6px", "--shadow": "0 0 0 transparent", "--chip-tint": "0%"}
			for _, d := range tokenDiffs(sel, block, want) {
				t.Error(d)
			}
		}
	})
	t.Run("AC5 the heading is a strip with a bottom border", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".card h2"}, "min-height", "44px"},
			{[]string{".card h2"}, "margin", "0 -14px 12px"},
			{[]string{".card h2"}, "padding", "0 14px"},
			{[]string{".card h2"}, "border-bottom", "1px solid var(--border)"},
			{[]string{".card h2"}, "color", "var(--text)"},
			{[]string{".card h2"}, "font-size", "12px"},
			{[]string{".card h2"}, "font-weight", "600"},
			{[]string{".card h2"}, "text-transform", "uppercase"},
			{[]string{".card h2"}, "letter-spacing", "0.08em"},
		}, true)
	})
	t.Run("AC5 in a clickable card the whole strip is the button", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".card-clickable h2", ".card-clickable > h2"}, "padding", "re:^0$|^0(px)?0(px)?$"},
			{[]string{".card-clickable .card-header-btn", ".card-header-btn"}, "padding", "0 14px"},
		}, true)
	})
	t.Run("AC5 icons are muted, chipless and 14 px, the chevron too", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".card-icon"}, "color", "var(--muted)"},
			{[]string{".card-icon"}, "background", "re:^(none|transparent)$"},
			{[]string{".card-icon .icon", ".card-icon"}, "width", "14px"},
			{[]string{".card-header-btn .chevron"}, "width", "14px"},
			{[]string{".card-header-btn .chevron"}, "color", "var(--muted)"},
		}, true)
	})
	t.Run("AC5 the System and Uptime cards have their own body padding", func(t *testing.T) {
		for _, id := range []string{"#card-system", "#card-uptime"} {
			if !hasScopedSelector(rules, consoleScope, id) {
				t.Errorf("style.css: no Console rule for %s", id)
			}
		}
	})
}

// TestStyleCSS_ConsoleSegmentedBars_AC6 guards Console's bars: 12 px high,
// square, segments of 6 px with 2 px gaps drawn by one repeating gradient on the
// track and on the fill, both starting at the track's left edge so that they
// stay aligned at every fill width.
func TestStyleCSS_ConsoleSegmentedBars_AC6(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	seg := func(colour string) string {
		return "repeating-linear-gradient(90deg, " + colour + " 0 6px, transparent 6px 8px)"
	}

	t.Run("AC6 track and fill are 12 px high and square", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".bar-track"}, "height", "12px"},
			{[]string{".bar-fill"}, "height", "re:^(12px|100%)$"},
			{[]string{".bar-track"}, "border-radius", "0"},
			{[]string{".bar-fill"}, "border-radius", "0"},
		}, true)
	})
	t.Run("AC6 each bar is a gradient of 6 px segments and 2 px gaps in its colour", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".bar-track"}, "background", seg("var(--track)")},
			{[]string{".bar-fill"}, "background", seg("var(--ok-fill)")},
			{[]string{".bar-fill.metric-warn"}, "background", seg("var(--warn)")},
			{[]string{".bar-fill.metric-crit"}, "background", seg("var(--crit)")},
		}, true)
	})
	t.Run("AC6 the patterns share the track's left edge", func(t *testing.T) {
		for _, sel := range []string{".bar-track", ".bar-fill"} {
			for _, prop := range []string{"padding", "border", "margin", "background-position", "background-size", "background-origin"} {
				if v, ok := scopedValue(rules, consoleScope, prop, []string{sel}); ok && !wantMatches(v, "re:^(0|none|0px)$") {
					t.Errorf("style.css: Console %s { %s: %s } would shift a pattern against the other", sel, prop, v)
				}
			}
		}
	})
	t.Run("AC6 bar rows are 12 px apart and labels 12 px", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".bar-row"}, "margin-bottom", "12px"},
			{[]string{".bar-label"}, "font-size", "12px"},
		}, true)
	})
}

// TestAppJS_MetricValueUnit_AC9 guards the split of a metric value into number
// and unit: setMetricValue builds a number span and, only for a non-empty unit,
// a unit span by createElement and textContent; the CPU and temperature callers
// use it; Clear restores the gap with a ::before and Console sets the unit apart
// by its 4 px margin only.
func TestAppJS_MetricValueUnit_AC9(t *testing.T) {
	js := readAsset(t, "app.js")
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC9 setMetricValue builds the elements by textContent, the unit only when set", func(t *testing.T) {
		checkSetMetricValue(t, jsFunctionBody(js, "function setMetricValue("))
	})
	t.Run("AC9 CPU and temperature use it and no longer set a joined string", func(t *testing.T) {
		checkMetricCallers(t, js)
	})
	t.Run("AC9 the markup holds no unit element", func(t *testing.T) {
		if strings.Contains(readAsset(t, "index.html"), "metric-unit") {
			t.Error("index.html: expected no metric-unit, one DOM for every theme and the unit is built by app.js")
		}
	})
	t.Run("AC9 Clear restores the gap with a space before the unit and adds nothing else", func(t *testing.T) {
		if got := declsFor(rules, ".metric-unit::before")["content"]; got != `" "` {
			t.Errorf("style.css: .metric-unit::before { content } = %q, want %q", got, `" "`)
		}
	})
	t.Run("AC9 Console sets the unit smaller and muted, apart by 4 px and no space", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".metric-unit"}, "font-size", "15px"},
			{[]string{".metric-unit"}, "font-weight", "500"},
			{[]string{".metric-unit"}, "color", "var(--muted)"},
			{[]string{".metric-unit"}, "margin-left", "4px"},
			{[]string{".metric-unit::before"}, "content", "none"},
			{[]string{".metric-value"}, "font-size", "30px"},
			{[]string{".metric-value"}, "font-weight", "600"},
			{[]string{".metric-value"}, "letter-spacing", "-0.03em"},
			{[]string{".metric-value"}, "line-height", "1.1"},
			{[]string{".metric-sub"}, "font-size", "12px"},
		}, true)
	})
}

// checkSetMetricValue checks the body of setMetricValue.
func checkSetMetricValue(t *testing.T, body string) {
	t.Helper()
	if strings.TrimSpace(body) == "" {
		t.Fatal("app.js: expected a function setMetricValue(id, number, unit)")
	}
	requireContains(t, "setMetricValue", body, "replaceChildren(", "'metric-number'", "'metric-unit'", "textContent")
	if n := strings.Count(body, "createElement('span')"); n != 2 {
		t.Errorf("app.js setMetricValue: %d createElement('span') calls, want 2 (number and unit)", n)
	}
	if !regexp.MustCompile(`\bunit\b\s*(\?|&&|!==|!=|\.length)|if\s*\(\s*!?unit\b`).MatchString(body) {
		t.Error("app.js setMetricValue: expected the unit element to be built only when unit is non-empty")
	}
	for _, bad := range []string{"innerHTML", "createTextNode", "' '", `" "`} {
		if strings.Contains(body, bad) {
			t.Errorf("app.js setMetricValue: unexpected %s, the gap is CSS and nothing is assigned as markup", bad)
		}
	}
}

// checkMetricCallers checks the callers of setMetricValue.
func checkMetricCallers(t *testing.T, js string) {
	t.Helper()
	for _, re := range []string{
		`setMetricValue\(\s*'cpu-overall'\s*,[^;]*,\s*'%'\s*\)`,
		`setMetricValue\(\s*'temp-value'\s*,[^;]*,\s*'°C'\s*\)`,
		`setMetricValue\(\s*'temp-value'\s*,\s*'n/a'\s*,\s*''\s*\)`,
	} {
		if !regexp.MustCompile(re).MatchString(js) {
			t.Errorf("app.js: expected a call matching %s", re)
		}
	}
	for _, bad := range []string{"setText('cpu-overall'", "setText('temp-value'"} {
		if strings.Contains(js, bad) {
			t.Errorf("app.js: unexpected %s, number and unit are separate elements", bad)
		}
	}
}

// consoleChromeWants are the declarations of sections 4 to 14 the plan fixes;
// each is checked against Console's effective value, so a value Clear already
// has needs no Console rule.
var consoleChromeWants = []cssWant{
	{[]string{"body"}, "font-size", "13px"},
	{[]string{".logo-tile"}, "display", "none"},
	{[]string{"header h1"}, "font-size", "18px"},
	{[]string{"header h1"}, "font-weight", "700"},
	{[]string{".subtitle", "header .subtitle"}, "font-size", "12px"},
	{[]string{".subtitle", "header .subtitle"}, "color", "var(--muted)"},
	{[]string{".layout-toggle", ".theme-toggle", ".header-buttons button"}, "border-radius", "re:^var\\(--radius-(button|control)\\)$"},
	{[]string{".alert-banner.metric-warn"}, "border|border-color", "re:var\\(--warn\\)$"},
	{[]string{".alert-banner.metric-crit"}, "border|border-color", "re:var\\(--crit\\)$"},
	{[]string{".alert-banner.metric-warn"}, "background", "color-mix(in srgb, var(--warn) 10%, transparent)"},
	{[]string{".alert-banner.metric-crit"}, "background", "color-mix(in srgb, var(--crit) 10%, transparent)"},
	{[]string{".alert-badge"}, "border-radius", "0"},
	{[]string{".alert-badge"}, "text-transform", "uppercase"},
	{[]string{".alert-badge"}, "font-size", "re:^(11px|0\\.6875rem)$"},
	{[]string{".stale-badge"}, "border-radius", "0"},
	{[]string{".kv-row"}, "font-size", "13px"},
	{[]string{".kv-row"}, "padding", "6px 0"},
	{[]string{".kv-row"}, "border-bottom", "re:dashed"},
	{[]string{".kv-val"}, "font-weight", "re:^(400|normal)$"},
	{[]string{".updates-button"}, "min-height", "44px"},
	{[]string{".updates-button"}, "font-size", "13px"},
	{[]string{".updates-button"}, "font-weight", "600"},
	{[]string{".pihole-section"}, "border-top", "re:dashed"},
	{[]string{".net-row"}, "border-bottom", "re:dashed"},
	{[]string{".net-name"}, "font-weight", "600"},
	{[]string{".sparkline"}, "height", "48px"},
	{[]string{".gauge .gauge-label"}, "font-size", "11px"},
	{[]string{".gauge .gauge-label"}, "text-transform", "uppercase"},
	{[]string{".gauge .gauge-label"}, "letter-spacing", "0.06em"},
	{[]string{".gauge .gauge-label"}, "color", "var(--muted)"},
	{[]string{".gauge .gauge-value"}, "font-weight", "600"},
	{[]string{"footer"}, "font-size", "12px"},
	{[]string{"footer"}, "color", "var(--muted)"},
	{[]string{"footer a"}, "color", "var(--text)"},
	{[]string{"footer a"}, "text-decoration", "re:underline"},
}

// consoleCascadeWants are the rules Console must repeat at its higher
// specificity so that its dashed dividers do not return on the rows Clear
// leaves without one.
var consoleCascadeWants = []cssWant{
	{[]string{".kv-row:last-child"}, "border-bottom", "re:^(none|0)"},
	{[]string{".net-row:last-child"}, "border-bottom", "re:^(none|0)"},
	{[]string{".pihole-section .kv-row"}, "border-bottom", "re:^(none|0)"},
}

// TestStyleCSS_ConsoleChrome_AC15 guards the header, banner, badges, key/value
// rows, Updates card, network card, gauge and sparkline captions and footer of
// sections 4 to 14 where the plan fixes a value.
func TestStyleCSS_ConsoleChrome_AC15(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC15 the chrome takes the values of sections 4 to 14", func(t *testing.T) {
		checkWants(t, rules, consoleScope, consoleChromeWants, false)
	})
	t.Run("AC15 badges and the banner carry a square dot", func(t *testing.T) {
		for _, parts := range [][]string{{".alert-badge", "::before"}, {".stale-badge", "::before"}} {
			if !hasScopedSelector(rules, consoleScope, parts...) {
				t.Errorf("style.css: no Console rule for a selector holding %v", parts)
			}
		}
	})
	t.Run("AC15 dashed dividers do not return on the last rows", func(t *testing.T) {
		checkWants(t, rules, consoleScope, consoleCascadeWants, true)
	})
	t.Run("AC15 the checker reports a missing and a wrong declaration", func(t *testing.T) {
		fixture := parseCSSRules(consoleScope + " .a { color: red; }")
		if _, ok := scopedValue(fixture, consoleScope, "color", []string{".a"}); !ok {
			t.Error("scopedValue(fixture): want the declared value")
		}
		if _, ok := scopedValue(fixture, consoleScope, "margin", []string{".a"}); ok {
			t.Error("scopedValue(fixture): want no value for an undeclared property")
		}
		if wantMatches("2px", "3px") || !wantMatches(" 2PX ", "2px") || !wantMatches("dashed 1px", "re:dashed") {
			t.Error("wantMatches: want normalized comparison and regexp wants")
		}
	})
}

// flexShrinkZero reports whether decls forbid shrinking: flex-shrink 0 or a
// flex shorthand whose second value is 0.
func flexShrinkZero(decls map[string]string) bool {
	if v, ok := decls["flex-shrink"]; ok && strings.TrimSpace(v) == "0" {
		return true
	}
	if f := strings.Fields(decls["flex"]); len(f) >= 2 && f[1] == "0" {
		return true
	}
	return false
}

// shrinkProblems names the rules of rules that give selector flex-shrink 0.
func shrinkProblems(rules []cssRule, selector string) []string {
	var out []string
	for _, r := range rules {
		if r.has(selector) && flexShrinkZero(declsFor([]cssRule{r}, selector)) {
			out = append(out, strings.Join(r.selectors, ", "))
		}
	}
	return out
}

// TestStyleCSS_BerryCards_AC5 guards Berry's cards: a 22 px radius, no border
// and a soft shadow in light, a 1 px border and no shadow in dark, both drawn by
// the unscoped .card through --card-border and --shadow.
func TestStyleCSS_BerryCards_AC5(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	light, dark, media := themeSelectors("berry", false)

	t.Run("AC5 the radius is 22px in all three blocks", func(t *testing.T) {
		checkBerryRadius(t, rules, []string{light, dark, media})
	})
	t.Run("AC5 light has a transparent border and a shadow", func(t *testing.T) {
		checkBerryLightCard(t, rules, light)
	})
	t.Run("AC5 dark has a #2c2832 border and no shadow", func(t *testing.T) {
		checkBerryDarkCard(t, rules, []string{dark, media})
	})
	t.Run("AC5 the unscoped card draws the border and the shadow tokens", func(t *testing.T) {
		checkUnscopedCard(t, rules)
	})
}

func checkBerryRadius(t *testing.T, rules []cssRule, selectors []string) {
	t.Helper()
	for _, sel := range selectors {
		block, _ := blockTokens(rules, sel)
		for _, d := range tokenDiffs(sel, block, map[string]string{"--radius-card": "22px"}) {
			t.Error(d)
		}
	}
}

func checkBerryLightCard(t *testing.T, rules []cssRule, light string) {
	t.Helper()
	block, _ := blockTokens(rules, light)
	if got := block["--card-border"]; normCSS(got) != "transparent" {
		t.Errorf("style.css: %s { --card-border } = %q, want transparent", light, got)
	}
	if got := normCSS(block["--shadow"]); got == "" || got == "none" || got == "0 0 0 transparent" {
		t.Errorf("style.css: %s { --shadow } = %q, want a visible shadow", light, block["--shadow"])
	}
}

func checkBerryDarkCard(t *testing.T, rules []cssRule, selectors []string) {
	t.Helper()
	want := map[string]string{"--card-border": "#2c2832", "--shadow": "0 0 0 transparent"}
	for _, sel := range selectors {
		block, _ := blockTokens(rules, sel)
		for _, d := range tokenDiffs(sel, block, want) {
			t.Error(d)
		}
	}
}

func checkUnscopedCard(t *testing.T, rules []cssRule) {
	t.Helper()
	d := declsFor(rules, ".card")
	if got, want := d["border"], "1px solid var(--card-border)"; normCSS(got) != normCSS(want) {
		t.Errorf("style.css: .card { border } = %q, want %q", got, want)
	}
	if got, want := d["box-shadow"], "var(--shadow)"; got != want {
		t.Errorf("style.css: .card { box-shadow } = %q, want %q", got, want)
	}
	if len(scopedRules(rules, berryScope)) == 0 {
		t.Error("style.css: no Berry rule")
	}
}

var (
	berryWordRE       = regexp.MustCompile(`(?i)\bberry\b`)
	innerHTMLAssignRE = regexp.MustCompile(`innerHTML\s*=\s*([^;\n]*)`)
)

// berryMarkupFindings lists every Berry-specific word in an asset and every
// innerHTML assignment with non-empty content.
func berryMarkupFindings(text string) []string {
	out := berryWordRE.FindAllString(text, -1)
	for _, m := range innerHTMLAssignRE.FindAllStringSubmatch(text, -1) {
		if v := strings.TrimSpace(m[1]); v != "''" && v != `""` {
			out = append(out, "innerHTML = "+v)
		}
	}
	return out
}

// TestAssets_NoBerryMarkup_AC13 guards that Berry is CSS only: index.html and
// app.js hold no Berry word (so no markup or branch for it), no inline style or
// script and no non-empty innerHTML.
func TestAssets_NoBerryMarkup_AC13(t *testing.T) {
	t.Run("AC13 index.html and app.js hold no Berry-specific markup or branch", func(t *testing.T) {
		checkNoBerryMarkup(t)
	})
	t.Run("AC13 the scanner matches the word only", func(t *testing.T) {
		checkBerryScanner(t)
	})
}

func checkNoBerryMarkup(t *testing.T) {
	t.Helper()
	for _, name := range []string{"index.html", "app.js"} {
		if got := berryMarkupFindings(readAsset(t, name)); len(got) != 0 {
			t.Errorf("%s: found %v, want none", name, got)
		}
	}
	if got := inlineFindings(readAsset(t, "index.html")); len(got) != 0 {
		t.Errorf("index.html: inline code %v, want none", got)
	}
}

func checkBerryScanner(t *testing.T) {
	t.Helper()
	for _, clean := range []string{`<h1>Raspberry Pi</h1>`, `el.innerHTML = '';`, `el.innerHTML = "";`} {
		if got := berryMarkupFindings(clean); len(got) != 0 {
			t.Errorf("scanner on %q: got %v, want none", clean, got)
		}
	}
	for name, text := range map[string]string{
		"lower case word":  `if (theme === 'berry') {}`,
		"upper case word":  `<div class="BERRY"></div>`,
		"filled innerHTML": `el.innerHTML = '<b>' + x;`,
	} {
		if len(berryMarkupFindings(text)) == 0 {
			t.Errorf("%s: scanner reported nothing, want a finding", name)
		}
	}
}

// TestStyleCSS_BerryHeadings_AC6 guards Berry's card headings: sentence case at
// 15 px / 650 in the text colour, a 48 px strip and a slight negative tracking.
func TestStyleCSS_BerryHeadings_AC6(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	t.Run("AC6 the card heading is 15px, 650, sentence case, in --text", func(t *testing.T) {
		checkWants(t, rules, berryScope, []cssWant{
			{[]string{".card h2"}, "text-transform", "none"},
			{[]string{".card h2"}, "font-size", "15px"},
			{[]string{".card h2"}, "font-weight", "650"},
			{[]string{".card h2"}, "color", "var(--text)"},
			{[]string{".card h2"}, "min-height", "48px"},
			{[]string{".card h2"}, "letter-spacing", "-0.01em"},
		}, true)
	})
}

// berryTileWants are the Updates row, its button, the two tiles (Pi-hole and
// network rows) and the Pi-hole pill of the plan's Approach.
var berryTileWants = []cssWant{
	{[]string{"#card-updates"}, "display", "flex"},
	{[]string{"#card-updates"}, "flex-wrap", "wrap"},
	{[]string{"#card-updates"}, "align-items", "center"},
	{[]string{"#card-updates"}, "column-gap", "12px"},
	{[]string{"#card-updates h2"}, "flex", "0 0 100%"},
	{[]string{"#updates-count"}, "flex", "1 1 auto"},
	{[]string{"#updates-show"}, "order", "1"},
	{[]string{"#updates-checked"}, "order", "2"},
	{[]string{"#updates-stale"}, "order", "2"},
	{[]string{"#pihole-section"}, "order", "2"},
	{[]string{"#updates-checked"}, "flex", "0 0 100%"},
	{[]string{"#pihole-section"}, "flex", "0 0 100%"},
	{[]string{".updates-button"}, "background", "var(--accent)"},
	{[]string{".updates-button"}, "color", "var(--on-accent)"},
	{[]string{".updates-button"}, "border", "re:^(0|none)$"},
	{[]string{".updates-button"}, "font-size", "14px"},
	{[]string{".updates-button"}, "font-weight", "650"},
	{[]string{".updates-button"}, "padding", "0 20px"},
	{[]string{".updates-button"}, "margin-top", "0"},
	{[]string{".updates-button"}, "min-height", "44px"},
	{[]string{".updates-button:hover"}, "filter", "brightness(1.08)"},
	{[]string{".pihole-section"}, "background", "var(--bg)"},
	{[]string{".pihole-section"}, "border-radius", "14px"},
	{[]string{".pihole-section"}, "padding", "12px 14px"},
	{[]string{".pihole-section"}, "margin-top", "16px"},
	{[]string{".pihole-section"}, "border-top", "re:^(0|none)$"},
	{[]string{"#pihole-status"}, "font-size", "12px"},
	{[]string{"#pihole-status"}, "font-weight", "650"},
	{[]string{"#pihole-status"}, "padding", "2px 10px"},
	{[]string{"#pihole-status"}, "border-radius", "999px"},
	{[]string{"#pihole-status.metric-ok", ".kv-val#pihole-status.metric-ok"}, "background", "color-mix(in srgb, var(--ok) var(--pill-tint), transparent)"},
	{[]string{"#pihole-status.metric-warn", ".kv-val#pihole-status.metric-warn"}, "background", "color-mix(in srgb, var(--warn) var(--pill-tint), transparent)"},
	{[]string{".net-row"}, "background", "var(--bg)"},
	{[]string{".net-row"}, "border-radius", "14px"},
	{[]string{".net-row"}, "padding", "11px 14px"},
	{[]string{".net-row"}, "margin-bottom", "8px"},
	{[]string{".net-row"}, "border-bottom", "re:^(0|none)$"},
	{[]string{".net-row:last-child"}, "margin-bottom", "0"},
	{[]string{".net-rate:first-child .net-icon", ".net-rate:first-of-type .net-icon"}, "color", "var(--accent)"},
	{[]string{".net-rate:last-child .net-icon", ".net-rate:last-of-type .net-icon"}, "color", "var(--muted)"},
}

// TestStyleCSS_BerryTiles_AC9 guards Berry's Updates row (a wrapping flex row
// with the button beside the count), the inset tiles of Pi-hole and the network
// rows without a divider, and a count that may shrink so that "Not checked yet"
// wraps in a narrow card.
func TestStyleCSS_BerryTiles_AC9(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC9 the Updates row, the tiles and the pill take the plan's values", func(t *testing.T) {
		checkWants(t, rules, berryScope, berryTileWants, true)
	})
	t.Run("AC9 the count may shrink", func(t *testing.T) {
		if len(scopedRules(rules, berryScope)) == 0 {
			t.Fatal("style.css: no Berry rule")
		}
		if got := shrinkProblems(rules, ":root[data-style=\"berry\"] #updates-count"); len(got) != 0 {
			t.Errorf("style.css: %v give #updates-count flex-shrink 0, want it shrinkable", got)
		}
		if got := shrinkProblems(rules, "#updates-count"); len(got) != 0 {
			t.Errorf("style.css: %v give #updates-count flex-shrink 0, want it shrinkable", got)
		}
	})
	t.Run("AC9 the shrink checker reports flex-shrink 0 in both spellings", func(t *testing.T) {
		for _, css := range []string{"#c { flex-shrink: 0; }", "#c { flex: 1 0 auto; }"} {
			if got := shrinkProblems(parseCSSRules(css), "#c"); len(got) != 1 {
				t.Errorf("shrinkProblems(%q) = %v, want one problem", css, got)
			}
		}
		if got := shrinkProblems(parseCSSRules("#c { flex: 1 1 auto; }"), "#c"); len(got) != 0 {
			t.Errorf("shrinkProblems(flex: 1 1 auto) = %v, want none", got)
		}
	})
}

// berryChromeWants are the page, header, banner, card, value, bar, badge and
// dialog declarations of the plan's Approach, each a Berry rule (the gauge box
// is guarded by feature 220's ring tests).
var berryChromeWants = []cssWant{
	{[]string{".range-button:hover"}, "border-color", "var(--accent)"},
	{[]string{".layout-move:hover:not(:disabled)"}, "border-color", "var(--accent)"},
	{[]string{".layout-reset:hover"}, "border-color", "var(--accent)"},
	{[]string{"body"}, "font-size", "14px"},
	{[]string{"header"}, "padding", "22px 28px 8px"},
	{[]string{"main"}, "padding", "12px 28px 22px"},
	{[]string{".alert-banner"}, "margin", "0 28px 20px"},
	{[]string{"footer"}, "padding", "0 28px 22px"},
	{[]string{"footer"}, "font-size", "12px"},
	{[]string{".logo-tile"}, "width", "48px"},
	{[]string{".logo-tile"}, "height", "48px"},
	{[]string{".logo-tile"}, "border-radius", "50%"},
	{[]string{".logo-tile .icon"}, "width", "24px"},
	{[]string{"header h1"}, "font-size", "22px"},
	{[]string{"header h1"}, "font-weight", "750"},
	{[]string{"header h1"}, "letter-spacing", "-0.02em"},
	{[]string{".theme-toggle", ".layout-toggle"}, "border-radius", "50%"},
	{[]string{".alert-banner"}, "border", "re:^(0|none)$"},
	{[]string{".alert-banner"}, "font-weight", "650"},
	{[]string{".alert-banner-icon"}, "width", "32px"},
	{[]string{".alert-banner-icon"}, "height", "32px"},
	{[]string{".alert-banner-icon"}, "border-radius", "50%"},
	{[]string{".alert-banner-icon"}, "display", "re:flex"},
	{[]string{".alert-banner-icon"}, "align-items", "center"},
	{[]string{".alert-banner-icon"}, "justify-content", "center"},
	{[]string{".alert-banner-icon .icon"}, "width", "17px"},
	{[]string{".alert-banner.metric-warn .alert-banner-icon"}, "background", "color-mix(in srgb, var(--warn) 22%, transparent)"},
	{[]string{".alert-banner.metric-crit .alert-banner-icon"}, "background", "color-mix(in srgb, var(--crit) 22%, transparent)"},
	{[]string{".card-icon"}, "width", "32px"},
	{[]string{".card-icon"}, "height", "32px"},
	{[]string{".card-icon .icon"}, "width", "17px"},
	{[]string{".card-header-btn .chevron"}, "width", "18px"},
	{[]string{".kv-row"}, "font-size", "14px"},
	{[]string{".kv-row"}, "padding", "8px 0"},
	{[]string{".metric-value"}, "font-size", "38px"},
	{[]string{".metric-value"}, "font-weight", "750"},
	{[]string{".metric-value"}, "letter-spacing", "-0.035em"},
	{[]string{".metric-value"}, "line-height", "1"},
	{[]string{".metric-unit"}, "font-size", "18px"},
	{[]string{".metric-unit"}, "font-weight", "650"},
	{[]string{".metric-unit"}, "margin-left", "4px"},
	{[]string{".metric-unit::before"}, "content", "none"},
	{[]string{".metric-sub"}, "font-size", "13px"},
	{[]string{".metric-sub"}, "margin-top", "6px"},
	{[]string{".bar-track"}, "height", "10px"},
	{[]string{".bar-label"}, "font-size", "14px"},
	{[]string{".bar-label"}, "margin-bottom", "8px"},
	{[]string{".bar-pct"}, "font-weight", "650"},
	{[]string{".bar-row"}, "margin-bottom", "16px"},
	{[]string{".bar-row:last-child"}, "margin-bottom", "0"},
	{[]string{".gauge .gauge-label"}, "font-size", "12px"},
	{[]string{".gauge .gauge-label"}, "margin-top", "8px"},
	{[]string{".net-name"}, "font-weight", "650"},
	{[]string{".net-icon", ".net-rate .net-icon"}, "stroke-width", "2.5"},
	{[]string{".alert-badge"}, "font-size", "12px"},
	{[]string{".alert-badge"}, "font-weight", "650"},
	{[]string{".alert-badge"}, "padding", "2px 10px"},
	{[]string{".alert-badge"}, "text-transform", "none"},
	{[]string{".alert-badge"}, "letter-spacing", "0"},
	{[]string{".alert-badge::first-letter"}, "text-transform", "uppercase"},
	{[]string{".stale-badge"}, "font-size", "12px"},
	{[]string{".stale-badge"}, "font-weight", "650"},
	{[]string{".stale-badge"}, "padding", "2px 10px"},
	{[]string{".range-button.active"}, "font-weight", "650"},
	{[]string{".apikey-submit"}, "font-weight", "650"},
	{[]string{".range-button"}, "background", "var(--bg)"},
	{[]string{".range-button"}, "border-color", "transparent"},
	{[]string{".range-button"}, "border-radius", "999px"},
	{[]string{".layout-move"}, "background", "var(--bg)"},
	{[]string{".layout-move"}, "border-color", "transparent"},
	{[]string{".layout-move"}, "border-radius", "999px"},
	{[]string{".layout-reset"}, "background", "var(--bg)"},
	{[]string{".layout-reset"}, "border-color", "transparent"},
	{[]string{".layout-reset"}, "border-radius", "999px"},
	{[]string{".modal-close"}, "background", "var(--bg)"},
	{[]string{".modal-close"}, "border-color", "transparent"},
	{[]string{".modal-close"}, "border-radius", "999px"},
	{[]string{".apikey-input"}, "border-radius", "999px"},
}

// TestStyleCSS_BerryChrome_AC14 guards the header, banner, cards, values, bars,
// badges and dialogs of Berry: the chrome table takes the plan's values, the
// capital of the alert badge is drawn on the badge only, and no font file is
// added.
func TestStyleCSS_BerryChrome_AC14(t *testing.T) {
	css := readAsset(t, "style.css")
	rules := parseCSSRules(css)

	t.Run("AC14 the chrome takes the plan's values", func(t *testing.T) {
		checkWants(t, rules, berryScope, berryChromeWants, true)
	})
	t.Run("AC14 the capital is drawn on the alert badge only", func(t *testing.T) {
		if !hasScopedSelector(rules, berryScope, ".alert-badge", "::first-letter") {
			t.Error("style.css: no Berry rule for .alert-badge::first-letter")
		}
		if hasScopedSelector(rules, berryScope, ".stale-badge", "::first-letter") {
			t.Error("style.css: a Berry rule for .stale-badge::first-letter, want the capital on .alert-badge only")
		}
	})
	t.Run("AC14 no font file is added", func(t *testing.T) {
		checkNoFontFiles(t, css)
	})
}
