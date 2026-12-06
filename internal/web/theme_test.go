package web

import (
	"context"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// This file guards the theme selection of issue #218: the registry in
// theme-init.js, the stored choice, the picker of the layout dialog, the
// per-theme token blocks of style.css and the readers of the canvas
// renderers. The TestBrowser_ tests run the assets in headless Chrome
// (testhelpers_test.go) for the stored choice, the picker, the mode button and
// the redraws; the other tests read the embedded assets as text.

type themeEntry struct{ id, name string }

var (
	themeRegistryRE  = regexp.MustCompile(`(?s)const PIMONITOR_THEMES = Object\.freeze\(\[(.*?)\]\);`)
	themeEntryRE     = regexp.MustCompile(`Object\.freeze\(\{\s*id:\s*'([^']*)'\s*,\s*name:\s*'([^']*)'\s*\}\)`)
	themeFallbackRE  = regexp.MustCompile(`(?s)const DRAWING_FALLBACKS = Object\.freeze\(\{(.*?)\}\);`)
	themeFallbackKV  = regexp.MustCompile(`'(--[a-z-]+)'\s*:\s*'([^']*)'`)
	themeReaderRE    = regexp.MustCompile(`theme(?:Color|Number|Keyword)\(\s*'(--[a-z-]+)'`)
	themeReturnRE    = regexp.MustCompile(`return '(--[a-z-]+)'`)
	themeColorsRE    = regexp.MustCompile(`'openhab_[a-z_]+'\s*:\s*'(--[a-z-]+)'`)
	themeEntryLitRE  = regexp.MustCompile(`\{\s*id:\s*'[^']*'\s*,\s*name:`)
	storageKeyRE     = regexp.MustCompile("['\"`](pimonitor-[a-z-]+)['\"`]")
	jsCommentRE      = regexp.MustCompile(`(?s:/\*.*?\*/)|(?m:^\s*//[^\n]*$)`)
	styleKeyDeclRE   = regexp.MustCompile(`STYLE_KEY\s*=\s*'pimonitor-style'`)
	scriptCreateRE   = regexp.MustCompile("createElement\\(\\s*['\"`](?:link|style)['\"`]")
	linkStylesheetRE = regexp.MustCompile(`(?i)\brel\s*=\s*["']?stylesheet`)
	ariaLabelHTMLRE  = regexp.MustCompile(`aria-label="([^"]*)"`)
	linkTagRE        = regexp.MustCompile(`<link\b[^>]*>`)
	scriptHeadRE     = regexp.MustCompile(`<script\b[^>]*\bsrc="theme-init\.js"[^>]*>`)
)

var storageKeys = []string{
	"pimonitor-api-key", "pimonitor-theme", "pimonitor-style", "pimonitor-layout", "pimonitor-openhab-things",
}

// parseThemeRegistry returns the entries of the PIMONITOR_THEMES array of src.
func parseThemeRegistry(src string) []themeEntry {
	m := themeRegistryRE.FindStringSubmatch(src)
	if m == nil {
		return nil
	}
	var out []themeEntry
	for _, e := range themeEntryRE.FindAllStringSubmatch(m[1], -1) {
		out = append(out, themeEntry{e[1], e[2]})
	}
	return out
}

// parseDrawingFallbacks returns the property -> value map of DRAWING_FALLBACKS.
func parseDrawingFallbacks(src string) map[string]string {
	out := map[string]string{}
	if m := themeFallbackRE.FindStringSubmatch(src); m != nil {
		for _, kv := range themeFallbackKV.FindAllStringSubmatch(m[1], -1) {
			out[kv[1]] = kv[2]
		}
	}
	return out
}

// themeInitIIFE returns the body of the self-invoking function of theme-init.js.
func themeInitIIFE(src string) string {
	return jsFunctionBody(src, "(function ()")
}

// drawingReads returns the sorted custom properties the canvas renderers read:
// the literal arguments of themeColor/themeNumber in chart.js, gauge.js and
// app.js, the returns of gaugeColorVar and the values of the openHAB colors map.
func drawingReads(t *testing.T) []string {
	t.Helper()
	set := map[string]bool{}
	add := func(re *regexp.Regexp, src string) {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			set[m[1]] = true
		}
	}
	gauge := readAsset(t, "gauge.js")
	app := readAsset(t, "app.js")
	for _, src := range []string{readAsset(t, "chart.js"), gauge, app} {
		add(themeReaderRE, src)
	}
	add(themeReturnRE, jsFunctionBody(gauge, "function gaugeColorVar("))
	add(themeColorsRE, app)
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// themeSelectors returns the selectors of a theme's light, explicit dark and
// OS-dark blocks; the default theme (Clear) is unscoped, and Console's blocks
// use the prefix match so they also apply to every Console variant (decision
// 0049, issue 316).
func themeSelectors(id string, isDefault bool) (light, dark, media string) {
	if isDefault {
		return selLight, selDark, selMediaDark
	}
	base := fmt.Sprintf(`:root[data-style="%s"]`, id)
	if id == "console" {
		base = consoleScope
	}
	return base, base + `[data-theme="dark"]`, base + ":not([data-theme])"
}

// isConsoleVariant reports whether id is a Console variant: an id starting
// with "console-" (decision 0049).
func isConsoleVariant(id string) bool {
	return strings.HasPrefix(id, "console-")
}

// paletteModeNames names the three palette blocks of a theme in the order of
// themeSelectors.
var paletteModeNames = [3]string{"light", "dark", "OS-dark"}

// ownPalette returns the tokens each of a theme's three palette blocks declares
// itself, the number of rules found for each and its selectors.
func ownPalette(rules []cssRule, id string, isDefault bool) (tokens [3]map[string]string, counts [3]int, sels [3]string) {
	sels[0], sels[1], sels[2] = themeSelectors(id, isDefault)
	for i, sel := range sels {
		tokens[i], counts[i] = blockTokens(rules, sel)
	}
	return tokens, counts, sels
}

// effectivePalette returns the light, explicit dark and OS-dark token maps a
// theme resolves to in style.css: for a Console variant Console's block of each
// mode overlaid by the variant's block of the same mode, otherwise the theme's
// own blocks.
func effectivePalette(rules []cssRule, id string, isDefault bool) [3]map[string]string {
	own, _, _ := ownPalette(rules, id, isDefault)
	if !isConsoleVariant(id) {
		return own
	}
	base, _, _ := ownPalette(rules, "console", false)
	var out [3]map[string]string
	for i := range out {
		out[i] = maps.Clone(base[i])
		maps.Copy(out[i], own[i])
	}
	return out
}

// blockTokens returns the custom properties of the rules whose selector list
// holds selector and how many such rules there are.
func blockTokens(rules []cssRule, selector string) (map[string]string, int) {
	out := map[string]string{}
	found := 0
	for _, r := range rules {
		if !r.has(selector) {
			continue
		}
		found++
		for _, d := range r.decls {
			if strings.HasPrefix(d.prop, "--") {
				out[d.prop] = d.value
			}
		}
	}
	return out, found
}

// keySetDiff names the keys of want that got lacks and the keys of got that want lacks.
func keySetDiff(got, want map[string]string) []string {
	var out []string
	for _, k := range sortedKeys(want) {
		if _, ok := got[k]; !ok {
			out = append(out, "lacks "+k)
		}
	}
	for _, k := range sortedKeys(got) {
		if _, ok := want[k]; !ok {
			out = append(out, "has extra "+k)
		}
	}
	return out
}

// themeBlockProblems reports every way the palette blocks of the registered
// ids deviate from the contract: exactly one rule per selector, the OS-dark
// block inside the prefers-color-scheme media query, one key set across a
// theme's three blocks and every property in reads defined by each theme.
func themeBlockProblems(css string, ids, reads []string) []string {
	var problems []string
	plain := cssCommentRE.ReplaceAllString(css, "")
	rules := parseCSSRules(css)
	for i, id := range ids {
		problems = append(problems, themeBlockProblemsFor(plain, rules, id, i == 0, reads)...)
	}
	return problems
}

// themeBlockProblemsFor checks the three palette blocks of one theme: one rule
// per selector, the OS-dark block inside the media query, one key set across
// the theme's effective blocks and every property in reads in the effective
// light block. A Console variant is checked against Console's blocks overlaid
// by its own (issue 316): its own blocks may only declare tokens Console's
// blocks of the same mode hold and must agree in key set.
func themeBlockProblemsFor(plain string, rules []cssRule, id string, isDefault bool, reads []string) []string {
	var problems []string
	own, counts, sels := ownPalette(rules, id, isDefault)
	mediaRE := regexp.MustCompile(`@media\s*\(\s*prefers-color-scheme:\s*dark\s*\)\s*\{\s*` + regexp.QuoteMeta(sels[2]) + `\s*\{`)
	if !mediaRE.MatchString(plain) {
		problems = append(problems, fmt.Sprintf("%s: no %s block inside the prefers-color-scheme: dark media query", id, sels[2]))
	}
	for i, sel := range sels {
		if counts[i] != 1 {
			problems = append(problems, fmt.Sprintf("%s: %d rules for %s, want exactly 1", id, counts[i], sel))
		}
	}
	eff := effectivePalette(rules, id, isDefault)
	for i := 1; i < 3; i++ {
		for _, d := range keySetDiff(eff[i], eff[0]) {
			problems = append(problems, fmt.Sprintf("%s: %s block %s compared with the light block", id, paletteModeNames[i], d))
		}
	}
	for _, p := range reads {
		if _, ok := eff[0][p]; !ok {
			problems = append(problems, fmt.Sprintf("%s: light block lacks %s read by a canvas renderer", id, p))
		}
	}
	if isConsoleVariant(id) {
		problems = append(problems, variantBlockProblems(rules, id, own)...)
	}
	return problems
}

// variantBlockProblems reports each token a Console variant's block declares
// that Console's block of the same mode lacks, and each key set of the
// variant's dark and OS-dark blocks that differs from its light block.
func variantBlockProblems(rules []cssRule, id string, own [3]map[string]string) []string {
	var problems []string
	base, _, _ := ownPalette(rules, "console", false)
	for i := range own {
		for _, k := range sortedKeys(own[i]) {
			if _, ok := base[i][k]; !ok {
				problems = append(problems, fmt.Sprintf("%s: %s block declares %s, which Console's %s block lacks", id, paletteModeNames[i], k, paletteModeNames[i]))
			}
		}
	}
	for i := 1; i < 3; i++ {
		for _, d := range keySetDiff(own[i], own[0]) {
			problems = append(problems, fmt.Sprintf("%s: variant %s block %s compared with the variant's light block", id, paletteModeNames[i], d))
		}
	}
	return problems
}

// fixtureDecls returns a declaration list holding each of tokens but omit.
func fixtureDecls(tokens []string, omit string) string {
	var b strings.Builder
	for _, k := range tokens {
		if k != omit {
			b.WriteString(k + ": #000;\n")
		}
	}
	return b.String()
}

// fixtureBlocks returns the three palette blocks of the selector base with the
// declaration lists light, dark and media.
func fixtureBlocks(base, light, dark, media string) string {
	return base + " {\n" + light + "}\n" + base + "[data-theme=\"dark\"] {\n" + dark + "}\n" +
		"@media (prefers-color-scheme: dark) {\n  " + base + ":not([data-theme]) {\n" + media + "}\n}\n"
}

// themeFixtureCSS builds a stylesheet with Clear's three blocks and one block
// set per extra id; a token listed in skip is left out of the extra theme's
// light block. A Console variant (an id starting with "console-") gets a
// complete Console block set first (when extra does not list "console" itself)
// and its own partial blocks, which hold every token but the first of tokens
// (issue 316).
func themeFixtureCSS(skip string, tokens, extra []string) string {
	all := fixtureDecls(tokens, "")
	var b strings.Builder
	b.WriteString(fixtureBlocks(":root", all, all, all))
	if slices.ContainsFunc(extra, isConsoleVariant) && !slices.Contains(extra, "console") {
		b.WriteString(fixtureBlocks(consoleScope, all, all, all))
	}
	for _, id := range extra {
		switch {
		case id == "console":
			b.WriteString(fixtureBlocks(consoleScope, fixtureDecls(tokens, skip), all, all))
		case isConsoleVariant(id):
			part := tokens[1:]
			b.WriteString(fixtureBlocks(fmt.Sprintf(`:root[data-style="%s"]`, id), fixtureDecls(part, skip), fixtureDecls(part, ""), fixtureDecls(part, "")))
		default:
			b.WriteString(fixtureBlocks(fmt.Sprintf(`:root[data-style="%s"]`, id), fixtureDecls(tokens, skip), all, all))
		}
	}
	return b.String()
}

// checkThemeInitSync checks that theme-init.js loads synchronously after style.css and before <body.
func checkThemeInitSync(t *testing.T, html string) {
	t.Helper()
	tag := scriptHeadRE.FindString(html)
	if tag == "" {
		t.Fatal("index.html: expected a <script src=\"theme-init.js\"> tag")
	}
	for _, bad := range []string{"defer", "async", "module"} {
		if strings.Contains(tag, bad) {
			t.Errorf("index.html: %s has %q, want a synchronous script", tag, bad)
		}
	}
	at, css, body := strings.Index(html, tag), strings.Index(html, `href="style.css"`), strings.Index(html, "<body")
	if css < 0 || at < css || body < at {
		t.Errorf("index.html: style.css at %d, theme-init.js at %d, <body at %d, want that order", css, at, body)
	}
}

func TestThemeInit_AppliesStoredThemeBeforePaint_AC2(t *testing.T) {
	html := readAsset(t, "index.html")

	t.Run("AC2 theme-init.js is a synchronous script in head before body", func(t *testing.T) {
		checkThemeInitSync(t, html)
	})

	t.Run("AC2 the registry parser reads a two-entry fixture", func(t *testing.T) {
		fixture := "const PIMONITOR_THEMES = Object.freeze([\n" +
			"  Object.freeze({ id: 'clear', name: 'Clear' }),\n" +
			"  Object.freeze({ id: 'probe', name: 'Probe' }),\n]);\n"
		want := []themeEntry{{"clear", "Clear"}, {"probe", "Probe"}}
		if got := parseThemeRegistry(fixture); !slices.Equal(got, want) {
			t.Errorf("parseThemeRegistry(fixture) = %v, want %v", got, want)
		}
	})
}

// TestIndexHTML_StylePickerBeforeHint_AC4 guards the markup order of the layout
// dialog: the style picker comes before the layout hint. The picker's
// behavior is proven by TestBrowser_StylePicker_AC3.
func TestIndexHTML_StylePickerBeforeHint_AC4(t *testing.T) {
	html := readAsset(t, "index.html")

	t.Run("AC4 the picker comes before the layout hint", func(t *testing.T) {
		picker, hint := strings.Index(html, `id="style-picker"`), strings.Index(html, `class="layout-hint"`)
		if picker < 0 || hint < 0 || picker > hint {
			t.Errorf("index.html: #style-picker at %d, .layout-hint at %d, want the picker first", picker, hint)
		}
	})
}

// TestIndexHTML_StylePickerHidden_AC6 guards that the picker is hidden in the
// markup, before any script ran; its visibility by the registry size is proven
// by TestBrowser_StylePicker_AC3.
func TestIndexHTML_StylePickerHidden_AC6(t *testing.T) {
	t.Run("AC6 the picker is statically hidden by the hidden class", func(t *testing.T) {
		requireContains(t, "index.html", readAsset(t, "index.html"), `<fieldset class="style-picker hidden" id="style-picker">`)
	})
}

// registryProblems reports an empty registry, a default other than clear, and duplicate or empty entries.
func registryProblems(themes []themeEntry) []string {
	if len(themes) == 0 || themes[0].id != "clear" {
		return []string{fmt.Sprintf("theme-init.js registry = %v, want clear first", themes)}
	}
	var out []string
	seen := map[string]bool{}
	for _, th := range themes {
		if seen[th.id] || th.id == "" || th.name == "" {
			out = append(out, fmt.Sprintf("theme-init.js registry entry %v: duplicate or empty id/name", th))
		}
		seen[th.id] = true
	}
	return out
}

// registryCopyProblems reports a registry entry or a registered id literal in src.
func registryCopyProblems(src string, themes []themeEntry) []string {
	var out []string
	if themeEntryLitRE.MatchString(src) {
		out = append(out, "app.js: expected no { id: '…', name: … } entry, the registry lives in theme-init.js")
	}
	for _, th := range themes {
		for _, lit := range []string{"'" + th.id + "'", `"` + th.id + `"`} {
			if strings.Contains(src, lit) {
				out = append(out, fmt.Sprintf("app.js: expected no literal %s of a registered id", lit))
			}
		}
	}
	return out
}

// scriptCopyProblems runs registryCopyProblems on each named asset.
func scriptCopyProblems(t *testing.T, names []string, themes []themeEntry) []string {
	t.Helper()
	var out []string
	for _, name := range names {
		for _, p := range registryCopyProblems(readAsset(t, name), themes) {
			out = append(out, name+": "+p)
		}
	}
	return out
}

func TestThemeRegistry_SingleSource_AC9(t *testing.T) {
	initJS := readAsset(t, "theme-init.js")
	app := readAsset(t, "app.js")
	themes := parseThemeRegistry(initJS)

	t.Run("AC9 ids are unique and the default comes first", func(t *testing.T) {
		for _, p := range registryProblems(themes) {
			t.Error(p)
		}
	})

	t.Run("AC9 app.js holds no copy of the registry", func(t *testing.T) {
		for _, p := range registryCopyProblems(app, themes) {
			t.Error(p)
		}
	})

	t.Run("AC9 no other script holds a copy of the registry", func(t *testing.T) {
		for _, p := range scriptCopyProblems(t, []string{"chart.js", "gauge.js"}, themes) {
			t.Error(p)
		}
	})

	t.Run("AC9 the copy check reports an entry and an id literal", func(t *testing.T) {
		got := registryCopyProblems("const T = [{ id: 'probe', name: 'Probe' }];", []themeEntry{{"probe", "Probe"}})
		if len(got) != 2 {
			t.Errorf("registryCopyProblems(copy fixture) = %v, want the entry and the id literal", got)
		}
	})

	t.Run("AC9 the registry parser reads a two-entry fixture", func(t *testing.T) {
		fixture := "const PIMONITOR_THEMES = Object.freeze([\n" +
			"  Object.freeze({ id: 'clear', name: 'Clear' }),\n" +
			"  Object.freeze({ id: 'probe', name: 'Probe' }),\n]);\n"
		if got := parseThemeRegistry(fixture); len(got) != 2 || got[1].id != "probe" {
			t.Errorf("parseThemeRegistry(fixture) = %v, want clear and probe", got)
		}
		if !themeEntryLitRE.MatchString("{ id: 'probe', name: 'Probe' }") {
			t.Error("themeEntryLitRE: expected it to match a registry entry literal")
		}
	})
}

func TestStyleCSS_ThemeTokenSets_AC10(t *testing.T) {
	css := readAsset(t, "style.css")
	themes := parseThemeRegistry(readAsset(t, "theme-init.js"))
	reads := drawingReads(t)
	var ids []string
	for _, th := range themes {
		ids = append(ids, th.id)
	}

	t.Run("AC10 every registered theme has one token set and defines every property read", func(t *testing.T) {
		if len(reads) == 0 {
			t.Fatal("chart.js, gauge.js, app.js: expected reads through themeColor/themeNumber, found none")
		}
		for _, p := range themeBlockProblems(css, ids, reads) {
			t.Error(p)
		}
	})

	tokens := []string{"--bg", "--accent", "--track"}
	t.Run("AC10 the checker accepts a complete probe theme", func(t *testing.T) {
		fixture := themeFixtureCSS("", tokens, []string{"probe"})
		if got := themeBlockProblems(fixture, []string{"clear", "probe"}, tokens); len(got) != 0 {
			t.Errorf("themeBlockProblems(complete fixture) = %v, want none", got)
		}
	})

	t.Run("AC10 the checker reports a probe theme missing a token", func(t *testing.T) {
		fixture := themeFixtureCSS("--track", tokens, []string{"probe"})
		got := strings.Join(themeBlockProblems(fixture, []string{"clear", "probe"}, tokens), "\n")
		if !strings.Contains(got, "probe: dark block has extra --track") || !strings.Contains(got, "probe: light block lacks --track") {
			t.Errorf("themeBlockProblems(fixture missing --track) = %q, want the missing token named for probe", got)
		}
	})

	t.Run("AC10 the extractor finds the non-literal reads", func(t *testing.T) {
		checkReadExtractors(t)
	})
}

// checkReadExtractors runs the non-literal read patterns on fixture strings.
func checkReadExtractors(t *testing.T) {
	t.Helper()
	gauge := jsFunctionBody("function gaugeColorVar(c) { if (c) return '--crit'; return '--ok'; }", "function gaugeColorVar(")
	if got := themeReturnRE.FindAllStringSubmatch(gauge, -1); len(got) != 2 || got[0][1] != "--crit" || got[1][1] != "--ok" {
		t.Errorf("gaugeColorVar returns = %v, want --crit and --ok", got)
	}
	if m := themeColorsRE.FindStringSubmatch("{ 'openhab_heap_used_bytes': '--muted' }"); m == nil || m[1] != "--muted" {
		t.Errorf("colors map match = %v, want --muted", m)
	}
	if m := themeReaderRE.FindStringSubmatch("const s = themeKeyword('--spark-shape', ['line', 'step']);"); m == nil || m[1] != "--spark-shape" {
		t.Errorf("keyword read match = %v, want --spark-shape", m)
	}
}

func TestIndexHTML_StylePickerIsRadioGroup_AC11(t *testing.T) {
	html := readAsset(t, "index.html")
	js := readAsset(t, "app.js")

	t.Run("AC11 the picker is a fieldset with the legend Theme", func(t *testing.T) {
		requireContains(t, "index.html", html, `<fieldset class="style-picker hidden" id="style-picker"><legend>Theme</legend>`)
	})

	t.Run("AC11 buildStylePicker creates labelled radio inputs of one group", func(t *testing.T) {
		requireContains(t, "buildStylePicker", jsFunctionBody(js, "function buildStylePicker("),
			"createElement('label')", "createElement('input')", "type = 'radio'", "name = 'style-choice'", "selectStyle(")
	})
}

func TestAssets_StorageKeys_AC12(t *testing.T) {
	entries, err := assetsFS.ReadDir("assets")
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	found := map[string]bool{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		src := jsCommentRE.ReplaceAllString(readAsset(t, e.Name()), "")
		for _, m := range storageKeyRE.FindAllStringSubmatch(src, -1) {
			found[m[1]] = true
			if !slices.Contains(storageKeys, m[1]) {
				t.Errorf("%s: storage key %q is not one of %v", e.Name(), m[1], storageKeys)
			}
		}
	}
	for _, k := range storageKeys {
		if !found[k] {
			t.Errorf("assets: expected the storage key %q in a JS asset", k)
		}
	}
	checkStyleKeyAgreement(t)
}

// checkStyleKeyAgreement pins the style key of both scripts and the extractor on a fixture.
func checkStyleKeyAgreement(t *testing.T) {
	t.Helper()
	if !styleKeyDeclRE.MatchString(readAsset(t, "app.js")) || !strings.Contains(readAsset(t, "theme-init.js"), "getItem('pimonitor-style')") {
		t.Error("app.js, theme-init.js: expected STYLE_KEY = 'pimonitor-style' and getItem('pimonitor-style') to agree on the key")
	}
	fixture := jsCommentRE.ReplaceAllString("// 'pimonitor-x'\nconst k = `pimonitor-y`;", "")
	if got := storageKeyRE.FindAllStringSubmatch(fixture, -1); len(got) != 1 || got[0][1] != "pimonitor-y" {
		t.Errorf("storage key extractor on fixture = %v, want only pimonitor-y (comments skipped, backticks read)", got)
	}
}

func TestIndexHTML_ModeButtonLabel_AC15(t *testing.T) {
	html := readAsset(t, "index.html")
	app := readAsset(t, "app.js")

	t.Run("AC15 the mode button is labelled Toggle mode", func(t *testing.T) {
		requireContains(t, "index.html", html, `id="theme-toggle" aria-label="Toggle mode"`)
	})

	t.Run("AC15 no accessible label calls the mode a theme", func(t *testing.T) {
		for _, m := range ariaLabelHTMLRE.FindAllStringSubmatch(html, -1) {
			if strings.Contains(strings.ToLower(m[1]), "theme") {
				t.Errorf("index.html: aria-label %q mentions theme, want mode", m[1])
			}
		}
		for i, line := range strings.Split(app, "\n") {
			if strings.Contains(line, "aria-label") && strings.Contains(strings.ToLower(line), "theme") {
				t.Errorf("app.js:%d: aria-label line %q mentions theme, want mode", i+1, strings.TrimSpace(line))
			}
		}
	})
}

func TestIndexHTML_ThemesLoadedStatically_AC16(t *testing.T) {
	html := readAsset(t, "index.html")

	t.Run("AC16 only style.css is linked as a stylesheet", func(t *testing.T) {
		if sheets := stylesheetLinks(html); len(sheets) != 1 || !strings.Contains(sheets[0], `href="style.css"`) {
			t.Errorf("index.html: stylesheet links = %v, want only style.css", sheets)
		}
	})

	t.Run("AC16 neither the page nor style.css pulls in another stylesheet", func(t *testing.T) {
		if strings.Contains(strings.ToLower(html), "<style") {
			t.Error("index.html: unexpected <style> element, every theme ships in style.css")
		}
		if cssImportRE.MatchString(readAsset(t, "style.css")) {
			t.Error("style.css: unexpected @import, every theme ships in style.css")
		}
	})

	t.Run("AC16 the stylesheet scan sees single-quoted and unquoted rel", func(t *testing.T) {
		got := stylesheetLinks("<link rel='stylesheet' href='a.css'><link REL=stylesheet href=b.css><link rel=\"icon\" href=\"x\">")
		if len(got) != 2 {
			t.Errorf("stylesheetLinks(fixture) = %v, want the two stylesheets", got)
		}
	})

	t.Run("AC16 no script creates a stylesheet", func(t *testing.T) {
		for _, name := range []string{"app.js", "theme-init.js", "chart.js", "gauge.js"} {
			for _, bad := range scriptStylesheetCreation(readAsset(t, name)) {
				t.Errorf("%s: unexpected %s, every theme ships in style.css", name, bad)
			}
		}
	})
}

// stylesheetLinks returns the <link rel="stylesheet"> tags of html.
func stylesheetLinks(html string) []string {
	var sheets []string
	for _, l := range linkTagRE.FindAllString(html, -1) {
		if linkStylesheetRE.MatchString(l) {
			sheets = append(sheets, l)
		}
	}
	return sheets
}

// scriptStylesheetCreation returns the ways src could add a stylesheet at runtime.
func scriptStylesheetCreation(src string) []string {
	var found []string
	if m := scriptCreateRE.FindString(src); m != "" {
		found = append(found, m)
	}
	for _, bad := range []string{"insertRule", "adoptedStyleSheets", "<link", "<style", "@import"} {
		if strings.Contains(src, bad) {
			found = append(found, bad)
		}
	}
	return found
}

func TestThemeInit_DrawingFallbacks_AC17(t *testing.T) {
	initJS := readAsset(t, "theme-init.js")
	css := readAsset(t, "style.css")
	fallbacks := parseDrawingFallbacks(initJS)

	t.Run("AC17 the fallbacks cover exactly the properties read", func(t *testing.T) {
		reads := drawingReads(t)
		keys := sortedKeys(fallbacks)
		if !slices.Equal(keys, reads) {
			t.Errorf("DRAWING_FALLBACKS keys = %v, want the properties read %v", keys, reads)
		}
	})

	t.Run("AC17 each fallback equals Clear's light value", func(t *testing.T) {
		light, _, _ := paletteBlocks(t, css)
		for _, k := range sortedKeys(fallbacks) {
			if normCSS(fallbacks[k]) != normCSS(light[k]) {
				t.Errorf("DRAWING_FALLBACKS[%s] = %q, want Clear's light value %q", k, fallbacks[k], light[k])
			}
		}
	})

	t.Run("AC17 themeNumber validates finiteness and range without a default", func(t *testing.T) {
		body := jsFunctionBody(initJS, "function themeNumber(")
		requireContains(t, "themeNumber", body, "Number.isFinite(", "min", "max")
		if strings.Contains(body, "||") {
			t.Error("themeNumber: expected no || default, an invalid value falls back to Clear's")
		}
	})

	t.Run("AC17 themeColor validates the color", func(t *testing.T) {
		requireContains(t, "themeColor", jsFunctionBody(initJS, "function themeColor("), "CSS.supports(", "DRAWING_FALLBACKS")
	})

	t.Run("AC17 the renderers read only through themeColor and themeNumber", func(t *testing.T) {
		for _, name := range []string{"chart.js", "gauge.js", "app.js"} {
			if strings.Contains(readAsset(t, name), "getPropertyValue(") {
				t.Errorf("%s: unexpected getPropertyValue(, read through themeColor/themeNumber", name)
			}
		}
	})
}

var (
	themeKeywordReadRE = regexp.MustCompile(`themeKeyword\(\s*'(--[a-z-]+)'\s*,\s*\[([^\]]*)\]\s*\)`)
	themeNumberReadRE  = regexp.MustCompile(`themeNumber\(\s*'(--[a-z-]+)'\s*,\s*(-?[0-9.]+)\s*,\s*(-?[0-9.]+)\s*(?:,\s*[A-Za-z_]+\s*)?\)`)
	quotedWordRE       = regexp.MustCompile(`'([^']*)'`)
)

// newDrawingReads are the properties the plan adds to the canvas readers, with the reader each one uses.
var newDrawingReads = map[string]string{
	"--border": "Color", "--ok-fill": "Color",
	"--spark-line-width": "Number", "--gauge-width": "Number",
	"--spark-shape": "Keyword", "--spark-fill": "Keyword", "--spark-dot": "Keyword",
	"--spark-grid": "Keyword", "--gauge-cap": "Keyword",
	// Feature 220: the ring shape word and the sparkline dot diameter.
	"--gauge-shape": "Keyword", "--spark-dot-size": "Number",
}

// keywordReads returns the allowed words of every themeKeyword read of the canvas scripts, by property.
func keywordReads(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, name := range []string{"chart.js", "gauge.js", "app.js"} {
		for _, m := range themeKeywordReadRE.FindAllStringSubmatch(readAsset(t, name), -1) {
			var words []string
			for _, w := range quotedWordRE.FindAllStringSubmatch(m[2], -1) {
				words = append(words, w[1])
			}
			out[m[1]] = words
		}
	}
	return out
}

// numberReads returns the [min, max] bounds of every themeNumber read of the canvas scripts, by property.
func numberReads(t *testing.T) map[string][2]float64 {
	t.Helper()
	out := map[string][2]float64{}
	for _, name := range []string{"chart.js", "gauge.js", "app.js"} {
		for _, m := range themeNumberReadRE.FindAllStringSubmatch(readAsset(t, name), -1) {
			lo, errLo := strconv.ParseFloat(m[2], 64)
			hi, errHi := strconv.ParseFloat(m[3], 64)
			if errLo != nil || errHi != nil {
				t.Fatalf("parse bounds of themeNumber(%s): %v %v", m[1], errLo, errHi)
			}
			out[m[1]] = [2]float64{lo, hi}
		}
	}
	return out
}

// effectivePalettes returns the effective light, explicit dark and OS-dark
// token maps of the themes clear, console, berry and console-color, by id.
func effectivePalettes(rules []cssRule) map[string][3]map[string]string {
	out := map[string][3]map[string]string{}
	for _, id := range []string{"clear", "console", "berry", "console-color"} {
		out[id] = effectivePalette(rules, id, id == "clear")
	}
	return out
}

func TestThemeInit_KeywordReader_AC14(t *testing.T) {
	initJS := readAsset(t, "theme-init.js")
	rules := parseCSSRules(readAsset(t, "style.css"))
	fallbacks := parseDrawingFallbacks(initJS)

	t.Run("AC14 themeKeyword returns an allowed computed value, else Clear's value, without a default", func(t *testing.T) {
		checkThemeKeywordBody(t, jsFunctionBody(initJS, "function themeKeyword("))
	})
	t.Run("AC14 every new property is read through its reader", func(t *testing.T) {
		checkNewReads(t)
	})
	t.Run("AC14 each keyword's allowed list holds Clear's fallback and every block's value", func(t *testing.T) {
		checkKeywordLists(t, rules, fallbacks)
	})
	t.Run("AC14 each number's bounds hold Clear's and Console's value in every block", func(t *testing.T) {
		checkNumberBounds(t, rules)
	})
	t.Run("AC14 Clear's three blocks hold each new property with the fallback's value", func(t *testing.T) {
		checkClearNewTokens(t, rules, fallbacks)
	})
	t.Run("AC14 Clear's ok fill is the hex of its --ok in every block, and --ok is no longer read", func(t *testing.T) {
		checkOkFillHex(t, rules, fallbacks)
	})
}

// checkThemeKeywordBody checks the form of themeKeyword.
func checkThemeKeywordBody(t *testing.T, body string) {
	t.Helper()
	requireContains(t, "themeKeyword", body, "themeValue(", "allowed", "DRAWING_FALLBACKS[name]")
	if strings.Contains(body, "||") {
		t.Error("themeKeyword: expected no || default, a missing or unknown value falls back to Clear's")
	}
	if !strings.Contains(body, "includes(") && !strings.Contains(body, "indexOf(") {
		t.Error("themeKeyword: expected a membership test of the value in allowed (includes( or indexOf()")
	}
}

// checkNewReads checks that each new property is read through the reader named in newDrawingReads.
func checkNewReads(t *testing.T) {
	t.Helper()
	reads := drawingReads(t)
	keywords, numbers := keywordReads(t), numberReads(t)
	for _, prop := range sortedKeys(newDrawingReads) {
		if !slices.Contains(reads, prop) {
			t.Errorf("chart.js, gauge.js: %s is not read through theme%s", prop, newDrawingReads[prop])
			continue
		}
		if newDrawingReads[prop] == "Keyword" && keywords[prop] == nil {
			t.Errorf("%s: expected themeKeyword('%s', [allowed words])", prop, prop)
		}
		if _, ok := numbers[prop]; newDrawingReads[prop] == "Number" && !ok {
			t.Errorf("%s: expected themeNumber('%s', min, max)", prop, prop)
		}
	}
}

// checkKeywordLists checks each keyword read's allowed words against Clear's fallback and every block's value.
func checkKeywordLists(t *testing.T, rules []cssRule, fallbacks map[string]string) {
	t.Helper()
	keywords := keywordReads(t)
	for _, prop := range sortedKeys(newDrawingReads) {
		if newDrawingReads[prop] != "Keyword" {
			continue
		}
		allowed := keywords[prop]
		if !slices.Contains(allowed, fallbacks[prop]) {
			t.Errorf("%s: allowed %v lacks Clear's fallback %q", prop, allowed, fallbacks[prop])
		}
		for id, modes := range effectivePalettes(rules) {
			for i, block := range modes {
				if v := block[prop]; !slices.Contains(allowed, v) {
					t.Errorf("%s in the %s %s palette = %q, want one of %v", prop, id, paletteModeNames[i], v, allowed)
				}
			}
		}
	}
}

// checkNumberBounds checks that every block's number lies within the bounds of its themeNumber read.
func checkNumberBounds(t *testing.T, rules []cssRule) {
	t.Helper()
	numbers := numberReads(t)
	for _, prop := range []string{"--spark-line-width", "--gauge-width", "--spark-dot-size"} {
		bounds, ok := numbers[prop]
		if !ok {
			t.Errorf("%s: no themeNumber read found", prop)
			continue
		}
		for id, modes := range effectivePalettes(rules) {
			for i, block := range modes {
				v, err := strconv.ParseFloat(block[prop], 64)
				if err != nil || v < bounds[0] || v > bounds[1] {
					t.Errorf("%s in the %s %s palette = %q, want a number within %v", prop, id, paletteModeNames[i], block[prop], bounds)
				}
			}
		}
	}
}

// checkClearNewTokens checks Clear's blocks hold every new property and the fallbacks equal Clear's light values.
func checkClearNewTokens(t *testing.T, rules []cssRule, fallbacks map[string]string) {
	t.Helper()
	for _, sel := range []string{selLight, selDark, selMediaDark} {
		block, _ := blockTokens(rules, sel)
		for _, prop := range sortedKeys(newDrawingReads) {
			if _, ok := block[prop]; !ok {
				t.Errorf("%s lacks %s", sel, prop)
			}
		}
	}
	light, _ := blockTokens(rules, selLight)
	for _, prop := range sortedKeys(newDrawingReads) {
		if normCSS(fallbacks[prop]) != normCSS(light[prop]) {
			t.Errorf("DRAWING_FALLBACKS[%s] = %q, want Clear's light value %q", prop, fallbacks[prop], light[prop])
		}
	}
}

// checkOkFillHex checks Clear's --ok-fill is the hex of its --ok and that --ok is neither a fallback nor read.
func checkOkFillHex(t *testing.T, rules []cssRule, fallbacks map[string]string) {
	t.Helper()
	for _, sel := range []string{selLight, selDark, selMediaDark} {
		block, _ := blockTokens(rules, sel)
		if block["--ok-fill"] != block["--ok"] || !strings.HasPrefix(block["--ok-fill"], "#") {
			t.Errorf("%s: --ok-fill = %q, want the hex literal of --ok %q", sel, block["--ok-fill"], block["--ok"])
		}
	}
	if _, ok := fallbacks["--ok"]; ok {
		t.Error("theme-init.js: DRAWING_FALLBACKS holds --ok, which no renderer reads any more")
	}
	if slices.Contains(drawingReads(t), "--ok") {
		t.Error("chart.js, gauge.js, app.js: --ok is still read by a canvas renderer, want --ok-fill")
	}
}

// TestThemeRegistry_HasConsole_AC1 guards the registry entry of feature 219:
// Console follows Clear with the id the stylesheet and the stored choice use
// and the name the picker shows. The picker, the stored-theme and the
// attribute tests run over the registry, so this entry reaches them. Later
// themes (Berry, feature 220) follow Console; the exact list is
// TestThemeRegistry_HasBerry_AC1's.
func TestThemeRegistry_HasConsole_AC1(t *testing.T) {
	themes := parseThemeRegistry(readAsset(t, "theme-init.js"))

	t.Run("AC1 Console is the second entry after Clear", func(t *testing.T) {
		want := []themeEntry{{"clear", "Clear"}, {"console", "Console"}}
		if len(themes) < len(want) || !slices.Equal(themes[:len(want)], want) {
			t.Errorf("theme-init.js registry = %v, want it to start with %v", themes, want)
		}
	})

	t.Run("AC1 the picker is built from the registry and shown with two themes", func(t *testing.T) {
		body := jsFunctionBody(readAsset(t, "app.js"), "function buildStylePicker(")
		requireContains(t, "buildStylePicker", body, "for (const theme of PIMONITOR_THEMES)",
			"classList.toggle('hidden', PIMONITOR_THEMES.length < 2)")
	})
}

// TestThemeRegistry_HasBerry_AC1 guards the registry entry of feature 220
// (issue 220, AC1): Berry is the third theme, id `berry`, name "Berry". The
// picker and the stored-choice code run over the registry, so the entry makes
// it a radio option and lets a stored `berry` apply before the first paint; a
// stored value that is not exactly a registered id keeps meaning Clear (E8).
func TestThemeRegistry_HasBerry_AC1(t *testing.T) {
	initJS := readAsset(t, "theme-init.js")
	themes := parseThemeRegistry(initJS)

	t.Run("AC1 the registry is exactly Clear, Console, Berry, Console Color in that order", func(t *testing.T) {
		want := []themeEntry{{"clear", "Clear"}, {"console", "Console"}, {"berry", "Berry"}, {"console-color", "Console Color"}}
		if !slices.Equal(themes, want) {
			t.Errorf("theme-init.js registry = %v, want %v", themes, want)
		}
	})

	t.Run("AC1 only an exact registered id is applied, so Berry or 'berry ' stays Clear", func(t *testing.T) {
		checkExactIDMatch(t, themes, initJS)
	})

	t.Run("AC1 the picker lists every registry entry as a radio option", func(t *testing.T) {
		requireContains(t, "buildStylePicker", jsFunctionBody(readAsset(t, "app.js"), "function buildStylePicker("),
			"for (const theme of PIMONITOR_THEMES)", "type = 'radio'", "theme.name")
	})
}

// TestThemeRegistry_HasConsoleColor_AC1 guards the registry entry of feature
// 304 (issue 304, AC1): Console Color is the fourth theme, id `console-color`,
// name "Console Color". The picker and the stored-choice code run over the
// registry, so the entry makes it a radio option and lets a stored
// `console-color` apply before the first paint; a stored value that is not
// exactly the id keeps meaning Clear (E1).
func TestThemeRegistry_HasConsoleColor_AC1(t *testing.T) {
	initJS := readAsset(t, "theme-init.js")
	themes := parseThemeRegistry(initJS)

	t.Run("AC1 Console Color is the fourth entry, id console-color, name Console Color", func(t *testing.T) {
		want := themeEntry{"console-color", "Console Color"}
		if len(themes) != 4 || themes[3] != want {
			t.Errorf("theme-init.js registry = %v, want four entries ending with %v", themes, want)
		}
	})

	t.Run("AC1 a stored console-color passes the pre-paint check and a near miss stays Clear", func(t *testing.T) {
		for v, want := range map[string]bool{"console-color": true, "Console-Color": false, "console-color ": false, "console_color": false, "consolecolor": false, "console-": false} {
			if got := registeredID(themes, v); got != want {
				t.Errorf("registeredID(%q) = %v, want %v", v, got, want)
			}
		}
		iife := themeInitIIFE(initJS)
		requireContains(t, "theme-init.js IIFE", iife, "PIMONITOR_THEMES", "dataset.style = ")
		if strings.Contains(iife, "'console-color'") {
			t.Error("theme-init.js IIFE: unexpected 'console-color' literal, the stored choice is matched against the registry")
		}
	})
}

// registeredID reports whether v is exactly the id of a registry entry.
func registeredID(themes []themeEntry, v string) bool {
	return slices.ContainsFunc(themes, func(th themeEntry) bool { return th.id == v })
}

// checkExactIDMatch checks that only the exact id berry matches the registry and that theme-init.js holds no id literal.
func checkExactIDMatch(t *testing.T, themes []themeEntry, initJS string) {
	t.Helper()
	for v, want := range map[string]bool{"berry": true, "Berry": false, "berry ": false, " berry": false, "BERRY": false, "": false} {
		if got := registeredID(themes, v); got != want {
			t.Errorf("registeredID(%q) = %v, want %v", v, got, want)
		}
	}
	iife := themeInitIIFE(initJS)
	requireContains(t, "theme-init.js IIFE", iife, "PIMONITOR_THEMES", "dataset.style = ")
	if strings.Contains(iife, "'berry'") {
		t.Error("theme-init.js IIFE: unexpected 'berry' literal, the stored choice is matched against the registry")
	}
}

// themeColorCallRE matches a themeColor call with its argument text; a
// parenthesised argument (gaugeColorVar(colorClass)) holds no nested call.
var themeColorCallRE = regexp.MustCompile(`themeColor\(((?:[^()]|\([^()]*\))*)\)`)

// nestedParensRE matches an innermost parenthesised group.
var nestedParensRE = regexp.MustCompile(`\([^()]*\)`)

// canvasColorReads returns, per script, the element argument of every
// themeColor call that has a second argument.
func canvasColorReads(src string) []string {
	var out []string
	for _, m := range themeColorCallRE.FindAllStringSubmatch(src, -1) {
		if _, el, ok := strings.Cut(nestedParensRE.ReplaceAllString(m[1], "()"), ","); ok {
			out = append(out, strings.TrimSpace(el))
		}
	}
	return out
}

// accentOverrideProblems reports each Console Color rule that declares
// --accent or --ok-fill for a selector other than `.card`: a canvas outside a
// card (the detail chart) must keep the root's value.
func accentOverrideProblems(rules []cssRule) []string {
	var out []string
	for _, r := range scopedRules(rules, consoleColorScope) {
		for _, d := range r.decls {
			if d.prop != "--accent" && d.prop != "--ok-fill" {
				continue
			}
			for _, s := range r.selectors {
				if s != consoleColorScope+" .card" {
					out = append(out, fmt.Sprintf("style.css: %s { %s: %s } sets the drawing colour outside .card", s, d.prop, d.value))
				}
			}
		}
	}
	return out
}

// detailModalHTML returns the markup of the detail dialog of index.html.
func detailModalHTML(html string) string {
	start := strings.Index(html, `id="detail-modal"`)
	end := strings.Index(html[max(start, 0):], "</dialog>")
	if start < 0 || end < 0 {
		return ""
	}
	return html[start : start+end]
}

// checkThemeReadersKeepRoot checks that themeNumber passes its element on to
// themeValue and that themeKeyword reads the root's style.
func checkThemeReadersKeepRoot(t *testing.T, initJS string) {
	t.Helper()
	number := jsFunctionBody(initJS, "function themeNumber(")
	requireContains(t, "theme-init.js", initJS, "function themeNumber(name, min, max, el)")
	requireContains(t, "themeNumber", number, "themeValue(name, el)")
	keyword := jsFunctionBody(initJS, "function themeKeyword(")
	if !strings.Contains(keyword, "themeValue(name)") || strings.Contains(keyword, "themeValue(name,") {
		t.Errorf("function themeKeyword(: expected a read of the root, themeValue(name)")
	}
}

// checkCanvasThemeColorCalls checks the three themeColor calls that take the canvas.
func checkCanvasThemeColorCalls(t *testing.T) {
	t.Helper()
	for _, c := range []struct{ file, call string }{
		{"chart.js", "themeColor('--accent', canvas)"},
		{"gauge.js", "themeColor(gaugeColorVar(colorClass), canvas)"},
		{"app.js", "themeColor(colors[line.key], canvas)"},
	} {
		requireContains(t, c.file, readAsset(t, c.file), c.call)
	}
	n := 0
	for _, file := range []string{"chart.js", "gauge.js", "app.js"} {
		for _, el := range canvasColorReads(readAsset(t, file)) {
			n++
			if el != "canvas" {
				t.Errorf("%s: a themeColor call passes %q, want canvas", file, el)
			}
		}
	}
	if n != 3 {
		t.Errorf("chart.js, gauge.js, app.js: %d themeColor calls with an element, want 3", n)
	}
}

// TestThemeInit_ColorFromElement_AC7 guards the per-card drawing colour of
// feature 304 (issue 304, AC7, section 8): the colour lookup reads the
// computed style of the element it is given (the root by default), only the
// three callers that draw inside a card pass their canvas, the detail chart
// sits in no card and no Console Color rule sets --accent or --ok-fill
// outside `.card`, so it keeps the root's value.
func TestThemeInit_ColorFromElement_AC7(t *testing.T) {
	initJS := readAsset(t, "theme-init.js")

	t.Run("AC7 themeValue reads the computed style of its element, the root by default", func(t *testing.T) {
		requireContains(t, "theme-init.js", initJS, "function themeValue(name, el = document.documentElement)")
		body := jsFunctionBody(initJS, "function themeValue(")
		requireContains(t, "themeValue", body, "getComputedStyle(el).getPropertyValue(name).trim()")
		if strings.Contains(body, "getComputedStyle(document.documentElement)") {
			t.Error("themeValue: expected the element's style, not the root's")
		}
	})
	t.Run("AC7 themeColor and themeNumber pass the element on and themeKeyword keeps the root", func(t *testing.T) {
		requireContains(t, "theme-init.js", initJS, "function themeColor(name, el)")
		requireContains(t, "themeColor", jsFunctionBody(initJS, "function themeColor("), "themeValue(name, el)")
		checkThemeReadersKeepRoot(t, initJS)
	})
	t.Run("AC7 exactly three themeColor calls take the canvas: the sparkline, the gauge arc and the openHAB lines", func(t *testing.T) {
		checkCanvasThemeColorCalls(t)
	})
	t.Run("AC7 the canvas-argument reader finds the element of a call and ignores a one-argument call", func(t *testing.T) {
		got := canvasColorReads("themeColor('--a'); themeColor(gaugeColorVar(c), canvas); themeColor(x[k], el)")
		if !slices.Equal(got, []string{"canvas", "el"}) {
			t.Errorf("canvasColorReads(fixture) = %v, want [canvas el]", got)
		}
	})
	t.Run("AC7 the detail chart sits in the detail dialog, outside every card", func(t *testing.T) {
		modal := detailModalHTML(readAsset(t, "index.html"))
		requireContains(t, "index.html detail dialog", modal, `id="detail-chart"`)
		if strings.Contains(modal, `class="card`) {
			t.Error("index.html: the detail dialog holds a card, want the detail chart outside any card")
		}
	})
	t.Run("AC7 no Console Color rule sets --accent or --ok-fill outside .card", func(t *testing.T) {
		rules := parseCSSRules(readAsset(t, "style.css"))
		requireConsoleColorRules(t, rules)
		reportAll(t, accentOverrideProblems(rules))
	})
	t.Run("AC7 the override check reports a rule for the detail dialog", func(t *testing.T) {
		fixture := parseCSSRules(consoleColorScope + " .card { --accent: var(--card-accent); }\n" +
			consoleColorScope + " #detail-modal { --accent: var(--card-accent); }")
		if got := accentOverrideProblems(fixture); len(got) != 1 {
			t.Errorf("accentOverrideProblems(fixture) = %v, want one problem", got)
		}
	})
}

// absent stands for an attribute or a stored value that is not there.
const absent = "(absent)"

// themeState is the theme and mode as the page shows and stores them.
type themeState struct {
	Style       string `json:"style"`
	Theme       string `json:"theme"`
	StoredStyle string `json:"storedStyle"`
	StoredTheme string `json:"storedTheme"`
	Checked     string `json:"checked"`
	Open        bool   `json:"open"`
	Marker      bool   `json:"marker"`
	Pressed     string `json:"pressed"`
	Label       string `json:"label"`
}

// themeStateJS reads a themeState from the page.
const themeStateJS = `({
  style: document.documentElement.dataset.style ?? '` + absent + `',
  theme: document.documentElement.dataset.theme ?? '` + absent + `',
  storedStyle: __pm.stored('pimonitor-style') ?? '` + absent + `',
  storedTheme: __pm.stored('pimonitor-theme') ?? '` + absent + `',
  checked: document.querySelector('#style-options input:checked')?.value ?? '` + absent + `',
  open: document.getElementById('layout-modal').open,
  marker: window.__pmMarker === true,
  pressed: document.getElementById('theme-toggle').getAttribute('aria-pressed') ?? '` + absent + `',
  label: document.getElementById('theme-toggle').getAttribute('aria-label') ?? '` + absent + `',
})`

// readThemeState returns the page's themeState.
func readThemeState(t *testing.T, p *dashPage) themeState {
	t.Helper()
	return evalJS[themeState](t, p, themeStateJS)
}

// themeInitCase is one stored value of TestBrowser_ThemeInit_AC2 and the
// attribute it must give.
type themeInitCase struct {
	name    string
	key     string
	stored  string
	attr    func(themeState) string
	wantSet bool
}

func styleAttr(s themeState) string { return s.Style }
func themeAttr(s themeState) string { return s.Theme }

// themeInitCases returns the stored themes and modes of TestBrowser_ThemeInit_AC2:
// every registered id (only those after the first apply), near misses and
// unknown values, and both modes.
func themeInitCases(ids []string) []themeInitCase {
	cases := []themeInitCase{{"AC2 no stored theme leaves data-style unset", "pimonitor-style", absent, styleAttr, false}}
	for i, id := range ids {
		cases = append(cases, themeInitCase{"AC1 AC3 stored theme " + id, "pimonitor-style", id, styleAttr, i > 0})
	}
	for _, v := range []string{"Berry", " berry", "bogus"} {
		cases = append(cases, themeInitCase{"AC3 stored value " + strconv.Quote(v) + " is ignored and kept", "pimonitor-style", v, styleAttr, false})
	}
	return append(cases,
		themeInitCase{"AC2 stored mode light", "pimonitor-theme", "light", themeAttr, true},
		themeInitCase{"AC2 stored mode dark", "pimonitor-theme", "dark", themeAttr, true},
		themeInitCase{"AC2 no stored mode leaves data-theme unset", "pimonitor-theme", absent, themeAttr, false},
	)
}

// storedEntries returns the storage entries of one stored value; absent stores nothing.
func storedEntries(key, value string) map[string]string {
	if value == absent {
		return nil
	}
	return map[string]string{key: value}
}

// TestBrowser_ThemeInit_AC2 loads the page with each stored theme and mode and
// checks what theme-init.js applies before the page's own script runs (#218
// AC1-AC3, AC8 on load).
func TestBrowser_ThemeInit_AC2(t *testing.T) {
	browser := newBrowser(t)
	ids := openDashboard(t, browser, newFakeProvider(), dashSetup{}).themeIDs(t)

	for _, tc := range themeInitCases(ids) {
		t.Run(tc.name, func(t *testing.T) {
			p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: storedEntries(tc.key, tc.stored)})

			got := readThemeState(t, p)

			want := absent
			if tc.wantSet {
				want = tc.stored
			}
			if attr := tc.attr(got); attr != want {
				t.Errorf("stored %s = %q: attribute = %q, want %q", tc.key, tc.stored, attr, want)
			}
			if stored := evalJS[string](t, p, fmt.Sprintf("__pm.stored(%q) ?? %q", tc.key, absent)); stored != tc.stored {
				t.Errorf("stored %s = %q after load, want it kept as %q", tc.key, stored, tc.stored)
			}
		})
	}

	t.Run("AC8 blocked storage throws nothing and sets neither attribute", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{
			Entries: map[string]string{"pimonitor-style": ids[1], "pimonitor-theme": "dark"},
			Storage: storageBlocked,
		})

		got := readThemeState(t, p)

		if got.Style != absent || got.Theme != absent {
			t.Errorf("blocked storage: data-style = %q, data-theme = %q, want both %q", got.Style, got.Theme, absent)
		}
	})
}

// openLayoutDialog opens the layout dialog by its button and marks the window,
// so a reload of the page shows as a lost marker.
func openLayoutDialog(t *testing.T, p *dashPage) {
	t.Helper()
	p.do(t, "window.__pmMarker = true; document.getElementById('layout-toggle').click()")
}

// chooseTheme clicks the radio of the theme id in the layout dialog.
func chooseTheme(t *testing.T, p *dashPage, id string) {
	t.Helper()
	p.do(t, fmt.Sprintf(`document.querySelector('#style-options input[value=%q]').click()`, id))
}

// clickModeButton clicks the mode button of the header.
func clickModeButton(t *testing.T, p *dashPage) {
	t.Helper()
	p.do(t, "document.getElementById('theme-toggle').click()")
}

// wantStyle is the data-style a chosen theme gives: none for the first.
func wantStyle(ids []string, id string) string {
	if id == ids[0] {
		return absent
	}
	return id
}

// rotated returns ids from the second on, then the first, so every choice
// changes the checked radio.
func rotated(ids []string) []string {
	return append(append([]string(nil), ids[1:]...), ids[0])
}

// checkChosenTheme checks the state after choosing the theme id with the mode
// dark stored.
func checkChosenTheme(t *testing.T, ids []string, id string, got themeState) {
	t.Helper()
	want := themeState{Style: wantStyle(ids, id), Theme: "dark", StoredStyle: id, StoredTheme: "dark", Checked: id, Open: true, Marker: true}
	got.Pressed, got.Label = "", ""
	if got != want {
		t.Errorf("after choosing %s: state = %+v, want %+v", id, got, want)
	}
}

// TestBrowser_ThemeChoice_AC2 drives the theme picker, the mode button and the
// OS colour scheme (#218 AC5, AC7, AC13; #219/#220/#304 AC10).
func TestBrowser_ThemeChoice_AC2(t *testing.T) {
	browser := newBrowser(t)
	ids := openDashboard(t, browser, newFakeProvider(), dashSetup{}).themeIDs(t)

	t.Run("AC5 AC7 AC10 choosing a theme applies, stores and checks it and redraws the canvases", func(t *testing.T) { themeChoicePicker(t, browser, ids) })
	t.Run("AC7 AC10 the mode button flips and stores the mode, keeps the theme and redraws", func(t *testing.T) { themeChoiceModeButton(t, browser, ids) })
	t.Run("AC10 an OS scheme change redraws without a stored mode and changes nothing with one", func(t *testing.T) { themeChoiceOSScheme(t, browser, ids) })
	t.Run("AC10 with the detail dialog open an OS scheme change and a theme radio change redraw the detail chart", func(t *testing.T) { themeChoiceDetailChart(t, browser, ids) })
	t.Run("AC10 the gauges draw a full ring only in a theme whose --gauge-shape is ring", func(t *testing.T) { themeChoiceGaugeShape(t, browser, ids) })
	t.Run("AC13 resetting the layout keeps the theme", func(t *testing.T) { themeChoiceReset(t, browser, ids) })
}

// themeChoicePicker checks choosing each theme in the layout dialog with the mode dark stored.
func themeChoicePicker(t *testing.T, browser context.Context, ids []string) {
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: map[string]string{"pimonitor-theme": "dark"}})
	openLayoutDialog(t, p)

	for _, id := range rotated(ids) {
		before := p.drawCounts(t)
		chooseTheme(t, p, id)

		checkChosenTheme(t, ids, id, readThemeState(t, p))
		requireRedrawn(t, "choosing "+id, before, p.drawCounts(t))
	}
}

// themeChoiceModeButton checks the mode button with a theme stored.
func themeChoiceModeButton(t *testing.T, browser context.Context, ids []string) {
	other := ids[1]
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: map[string]string{"pimonitor-style": other}})
	p.do(t, "window.__pmMarker = true")

	for _, want := range []themeState{
		{Style: other, Theme: "dark", StoredStyle: other, StoredTheme: "dark", Checked: absent, Marker: true, Pressed: "true", Label: "Switch to light mode"},
		{Style: other, Theme: "light", StoredStyle: other, StoredTheme: "light", Checked: absent, Marker: true, Pressed: "false", Label: "Switch to dark mode"},
	} {
		before := p.drawCounts(t)
		clickModeButton(t, p)

		if got := readThemeState(t, p); got != want {
			t.Errorf("after the mode button: state = %+v, want %+v", got, want)
		}
		requireRedrawn(t, "mode "+want.Theme, before, p.drawCounts(t))
	}
}

// themeChoiceOSScheme checks an OS scheme change without and with a stored mode.
func themeChoiceOSScheme(t *testing.T, browser context.Context, ids []string) {
	free := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	free.do(t, "window.__pmMarker = true")
	before := free.drawCounts(t)
	free.setScheme(t, "dark")
	requireRedrawn(t, "OS scheme dark without a stored mode", before, free.drawCounts(t))
	if got := readThemeState(t, free); got.Theme != absent || !got.Marker {
		t.Errorf("OS scheme dark without a stored mode: data-theme = %q, marker %v, want %q and the marker kept", got.Theme, got.Marker, absent)
	}

	fixed := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: map[string]string{"pimonitor-theme": "light"}})
	before = fixed.drawCounts(t)
	fixed.setScheme(t, "dark")
	requireNotRedrawn(t, "OS scheme dark with the stored mode light", before, fixed.drawCounts(t))
	if got := readThemeState(t, fixed); got.Theme != "light" {
		t.Errorf("OS scheme dark with the stored mode light: data-theme = %q, want light", got.Theme)
	}
}

// themeChoiceDetailChart checks the detail chart redraws while the detail dialog is open.
func themeChoiceDetailChart(t *testing.T, browser context.Context, ids []string) {
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	openLayoutDialog(t, p)
	p.do(t, "document.getElementById('layout-modal-close').click(); document.getElementById('card-cpu').click()")
	opened := p.draws(t, "#detail-chart").Draws

	p.setScheme(t, "dark")
	afterScheme := p.draws(t, "#detail-chart").Draws
	p.do(t, fmt.Sprintf(`const radio = document.querySelector('#style-options input[value=%q]');
		radio.checked = true; radio.dispatchEvent(new Event('change'));`, ids[1]))
	afterRadio := p.draws(t, "#detail-chart").Draws

	if opened == 0 || afterScheme <= opened || afterRadio <= afterScheme {
		t.Errorf("detail chart draws: %d when opened, %d after the OS scheme change, %d after the radio change, want each larger", opened, afterScheme, afterRadio)
	}
}

// themeChoiceGaugeShape checks the gauge shape after each theme choice.
func themeChoiceGaugeShape(t *testing.T, browser context.Context, ids []string) {
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	openLayoutDialog(t, p)
	shapes := map[string]bool{}

	for _, id := range rotated(ids) {
		chooseTheme(t, p, id)
		shape := evalJS[string](t, p, "getComputedStyle(document.documentElement).getPropertyValue('--gauge-shape').trim()")
		shapes[shape] = true
		checkGaugeShape(t, p, id, shape)
	}

	if !shapes["ring"] || !shapes["half"] {
		t.Errorf("--gauge-shape over the themes = %v, want ring and half among them", shapes)
	}
}

// themeChoiceReset checks that resetting the layout keeps the theme.
func themeChoiceReset(t *testing.T, browser context.Context, ids []string) {
	other := ids[1]
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: map[string]string{"pimonitor-style": other}})
	openLayoutDialog(t, p)

	p.do(t, "document.getElementById('layout-reset').click()")

	if got := readThemeState(t, p); got.Style != other || got.StoredStyle != other || !got.Marker {
		t.Errorf("after reset: data-style = %q, stored %q, marker %v, want %q stored and applied and the marker kept", got.Style, got.StoredStyle, got.Marker, other)
	}
}

// checkGaugeShape checks the arcs of each load gauge's latest draw: a full
// turn exactly when the theme's shape is ring.
func checkGaugeShape(t *testing.T, p *dashPage, id, shape string) {
	t.Helper()
	for _, sel := range []string{"#gauge-load1", "#gauge-load5", "#gauge-load15"} {
		full := slices.ContainsFunc(p.draws(t, sel).Arcs, func(span float64) bool { return math.Abs(span-2*math.Pi) < 1e-9 })
		if full != (shape == "ring") {
			t.Errorf("theme %s (--gauge-shape %q): %s draws a full ring = %v, want %v", id, shape, sel, full, shape == "ring")
		}
	}
}

// TestBrowser_StorageThrows_AC2 chooses a theme and flips the mode with
// storage that cannot be written (#218 AC8).
func TestBrowser_StorageThrows_AC2(t *testing.T) {
	browser := newBrowser(t)

	for _, mode := range []string{storageBlocked, storageThrowingSet} {
		t.Run("AC8 "+mode+" storage", func(t *testing.T) {
			p := openDashboard(t, browser, newFakeProvider(), dashSetup{Storage: mode})
			ids := p.themeIDs(t)
			openLayoutDialog(t, p)

			chooseTheme(t, p, ids[1])
			clickModeButton(t, p)

			if got := readThemeState(t, p); got.Style != ids[1] || got.Theme != "dark" {
				t.Errorf("%s storage: data-style = %q, data-theme = %q, want %q and dark", mode, got.Style, got.Theme, ids[1])
			}
		})
	}
}

// consoleVariants lists the registered themes that are variants of Console and
// may therefore share its rules through the `data-style|="console"` prefix
// match (decision 0049).
var consoleVariants = []string{"console-color"}

var (
	prefixMatchRE  = regexp.MustCompile(`(?i)\[\s*(?:[a-z0-9_*-]*\|)?data-style\s*\|=\s*(?:"([^"]*)"|'([^']*)'|([^\s\]"']+))`)
	registryJunkRE = regexp.MustCompile(`[\s,]+`)
)

// consolePrefixProblems reports a registered id that starts with "console-"
// without being a listed Console variant, and a listed variant that is not
// registered.
func consolePrefixProblems(ids, variants []string) []string {
	var problems []string
	for _, id := range ids {
		if strings.HasPrefix(id, "console-") && !slices.Contains(variants, id) {
			problems = append(problems, fmt.Sprintf("theme-init.js: theme id %q starts with \"console-\" but is not in consoleVariants; Console's rules reach it by prefix match (decision 0049)", id))
		}
	}
	for _, v := range variants {
		if !slices.Contains(ids, v) {
			problems = append(problems, fmt.Sprintf("consoleVariants: %q is not a registered theme id", v))
		}
	}
	return problems
}

// registryReadProblems reports registry text that parseThemeRegistry does not
// read: it removes every entry it parses and the comments, and any text left
// besides whitespace and commas is a problem.
func registryReadProblems(src string) []string {
	m := themeRegistryRE.FindStringSubmatch(src)
	if m == nil {
		return []string{"theme-init.js: no PIMONITOR_THEMES array found"}
	}
	rest := themeEntryRE.ReplaceAllString(jsCommentRE.ReplaceAllString(m[1], ""), "")
	rest = registryJunkRE.ReplaceAllString(rest, " ")
	if rest = strings.TrimSpace(rest); rest != "" {
		return []string{fmt.Sprintf("theme-init.js: registry text not read by parseThemeRegistry: %q", rest)}
	}
	return nil
}

// prefixMatchProblems reports every `data-style|=` selector of css whose value
// is not exactly "console".
func prefixMatchProblems(css string) []string {
	var problems []string
	for _, m := range prefixMatchRE.FindAllStringSubmatch(cssCommentRE.ReplaceAllString(css, ""), -1) {
		if v := m[1] + m[2] + m[3]; v != "console" {
			problems = append(problems, fmt.Sprintf("style.css: %q uses the prefix match |= on data-style with value %q, want only \"console\" (decision 0049)", m[0], v))
		}
	}
	return problems
}

func registryIDs(t *testing.T, src string) []string {
	t.Helper()
	var ids []string
	for _, th := range parseThemeRegistry(src) {
		ids = append(ids, th.id)
	}
	return ids
}

func registryFixture(entries ...string) string {
	return "const PIMONITOR_THEMES = Object.freeze([\n" + strings.Join(entries, "\n") + "\n]);\n"
}

func reportProblems(t *testing.T, problems []string) {
	t.Helper()
	for _, p := range problems {
		t.Error(p)
	}
}

const registryGoodEntry = "  Object.freeze({ id: 'clear', name: 'Clear' }),"

func TestThemeRegistry_ConsolePrefixReserved(t *testing.T) {
	src := readAsset(t, "theme-init.js")
	good := registryGoodEntry

	t.Run("AC1 the shipped registry reserves the console- prefix", func(t *testing.T) {
		reportProblems(t, consolePrefixProblems(registryIDs(t, src), consoleVariants))
	})

	t.Run("AC1 AC5 an unlisted console-x id is reported with its name and the decision", func(t *testing.T) {
		got := consolePrefixProblems([]string{"clear", "console", "console-color", "console-x"}, consoleVariants)
		if len(got) != 1 || !strings.Contains(got[0], "console-x") || !strings.Contains(got[0], "0049") {
			t.Errorf("consolePrefixProblems(console-x) = %v, want one problem naming console-x and 0049", got)
		}
	})

	t.Run("AC1 AC5 the id console and a listed variant pass", func(t *testing.T) {
		if got := consolePrefixProblems([]string{"clear", "console", "console-color"}, consoleVariants); len(got) != 0 {
			t.Errorf("consolePrefixProblems(listed) = %v, want none", got)
		}
	})

	t.Run("AC2 AC5 a listed variant that is not registered is reported", func(t *testing.T) {
		got := consolePrefixProblems([]string{"clear", "console"}, consoleVariants)
		want := `consoleVariants: "console-color" is not a registered theme id`
		if !slices.Equal(got, []string{want}) {
			t.Errorf("consolePrefixProblems(missing variant) = %v, want [%s]", got, want)
		}
	})

	t.Run("AC6 the shipped registry is read completely", func(t *testing.T) {
		reportProblems(t, registryReadProblems(src))
	})

	t.Run("AC6 AC5 a fully parsed fixture with comments passes", func(t *testing.T) {
		fixture := registryFixture("  // the default", good, "  /* second */", "  Object.freeze({ id: 'probe', name: 'Probe' }),")
		if got := registryReadProblems(fixture); len(got) != 0 {
			t.Errorf("registryReadProblems(good fixture) = %v, want none", got)
		}
	})

	t.Run("AC6 AC5 a source without the array fails", func(t *testing.T) {
		if got := registryReadProblems("const OTHER = 1;"); len(got) != 1 || !strings.Contains(got[0], "PIMONITOR_THEMES") {
			t.Errorf("registryReadProblems(no array) = %v, want one problem naming PIMONITOR_THEMES", got)
		}
	})
}

func TestThemeRegistry_SkippedEntriesFail(t *testing.T) {
	good := registryGoodEntry
	failing := map[string]struct{ entry, quoted string }{
		"double-quoted id":   {`  Object.freeze({ id: "console-x", name: 'X' }),`, `console-x`},
		"backtick id":        {"  Object.freeze({ id: `console-x`, name: 'X' }),", "`console-x`"},
		"no Object.freeze":   {`  { id: 'console-x', name: 'X' },`, `console-x`},
		"name before id":     {`  Object.freeze({ name: 'X', id: 'console-x' }),`, `console-x`},
		"spread of an array": {`  ...MORE,`, `...MORE`},
	}
	for name, c := range failing {
		t.Run("AC6 AC5 an entry the reader skips fails: "+name, func(t *testing.T) {
			got := registryReadProblems(registryFixture(good, c.entry))
			if len(got) != 1 || !strings.Contains(got[0], c.quoted) {
				t.Errorf("registryReadProblems(%s) = %v, want one problem quoting %s", name, got, c.quoted)
			}
		})
	}
}

func TestStyleCSS_ConsoleVariantPaletteBlocks(t *testing.T) {
	tokens := []string{"--bg", "--accent", "--track"}
	ids := []string{"clear", "console", "console-x"}

	t.Run("AC3 every shipped Console variant has its three palette blocks", func(t *testing.T) {
		shipped := append([]string{"clear", "console"}, consoleVariants...)
		for _, p := range themeBlockProblems(readAsset(t, "style.css"), shipped, nil) {
			t.Error(p)
		}
	})

	t.Run("AC3 AC5 a complete Console and a partial Console variant pass", func(t *testing.T) {
		if got := themeBlockProblems(themeFixtureCSS("", tokens, []string{"console", "console-x"}), ids, tokens); len(got) != 0 {
			t.Errorf("themeBlockProblems(complete variant) = %v, want none", got)
		}
	})

	t.Run("AC3 a variant fixture without a Console id in extra still gets Console's blocks", func(t *testing.T) {
		if got := themeBlockProblems(themeFixtureCSS("", tokens, []string{"console-x"}), ids, tokens); len(got) != 0 {
			t.Errorf("themeBlockProblems(variant fixture) = %v, want none", got)
		}
	})

	cases := []struct{ name, base, selector, theme string }{
		{"light block", `:root\[data-style="console-x"\]`, `:root[data-style="console-x"]`, "console-x"},
		{"dark block", `:root\[data-style="console-x"\]`, `:root[data-style="console-x"][data-theme="dark"]`, "console-x"},
		{"OS-dark block", `:root\[data-style="console-x"\]`, `:root[data-style="console-x"]:not([data-theme])`, "console-x"},
		{"Console light block", `:root\[data-style\|="console"\]`, consoleScope, "console"},
		{"Console dark block", `:root\[data-style\|="console"\]`, consoleScope + `[data-theme="dark"]`, "console"},
		{"Console OS-dark block", `:root\[data-style\|="console"\]`, consoleScope + `:not([data-theme])`, "console"},
	}
	for _, c := range cases {
		t.Run("AC3 AC5 a theme lacking its "+c.name+" fails", func(t *testing.T) {
			full := themeFixtureCSS("", tokens, []string{"console", "console-x"})
			css := regexp.MustCompile(removalRE(c.base, c.selector)).ReplaceAllString(full, "")
			if css == full {
				t.Fatalf("fixture: expected the %s to be removed", c.name)
			}
			want := fmt.Sprintf("%s: 0 rules for %s, want exactly 1", c.theme, c.selector)
			if got := themeBlockProblems(css, ids, tokens); !slices.Contains(got, want) {
				t.Errorf("themeBlockProblems(no %s) = %v, want it to contain %q", c.name, got, want)
			}
		})
	}

	t.Run("AC3 a token removed from one Console block is reported for Console and for the variant", func(t *testing.T) {
		checkConsoleTokenRemoved(t, tokens, ids)
	})
	t.Run("AC3 a canvas read missing from the effective light set is reported for the variant", func(t *testing.T) {
		checkEffectiveReadMissing(t, tokens, ids)
	})
	t.Run("AC3 a variant block declaring a token Console's blocks lack is reported", func(t *testing.T) {
		checkVariantExtraToken(t, tokens, ids)
	})
	t.Run("AC3 a variant whose three blocks differ in key set is reported", func(t *testing.T) {
		checkVariantKeySetsDiffer(t, tokens, ids)
	})
}

// removalRE returns the expression of the block with selector (the quoted
// form of base followed by the mode part of selector) including the media
// query around the OS-dark block.
func removalRE(base, selector string) string {
	switch {
	case strings.HasSuffix(selector, ":not([data-theme])"):
		return `@media \(prefers-color-scheme: dark\) \{\n  ` + base + `:not\(\[data-theme\]\) \{[^}]*\}\n\}\n`
	case strings.HasSuffix(selector, `[data-theme="dark"]`):
		return base + `\[data-theme="dark"\] \{[^}]*\}\n`
	}
	return base + ` \{[^}]*\}\n`
}

// variantFixtureCSS builds Clear's blocks (every token), Console's blocks with
// the token lists console and the blocks of console-x with the lists variant,
// each as light, explicit dark and OS-dark.
func variantFixtureCSS(tokens []string, console, variant [3][]string) string {
	all := fixtureDecls(tokens, "")
	decls := func(l []string) string { return fixtureDecls(l, "") }
	return fixtureBlocks(":root", all, all, all) +
		fixtureBlocks(consoleScope, decls(console[0]), decls(console[1]), decls(console[2])) +
		fixtureBlocks(`:root[data-style="console-x"]`, decls(variant[0]), decls(variant[1]), decls(variant[2]))
}

// triple returns the same token list for the three modes.
func triple(l []string) [3][]string {
	return [3][]string{l, l, l}
}

// checkConsoleTokenRemoved removes --track from each one of Console's blocks in turn.
func checkConsoleTokenRemoved(t *testing.T, tokens, ids []string) {
	t.Helper()
	without := []string{"--bg", "--accent"}
	for i, name := range paletteModeNames {
		console := triple(tokens)
		console[i] = without
		css := variantFixtureCSS(tokens, console, triple([]string{"--accent"}))
		got := themeBlockProblems(css, ids, tokens)
		for _, theme := range []string{"console", "console-x"} {
			if !slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, theme+": ") && strings.Contains(p, "--track") }) {
				t.Errorf("themeBlockProblems(no --track in Console's %s block) = %v, want a problem naming %s and --track", name, got, theme)
			}
		}
	}
}

// checkEffectiveReadMissing leaves --track out of all of Console's blocks.
func checkEffectiveReadMissing(t *testing.T, tokens, ids []string) {
	t.Helper()
	css := variantFixtureCSS(tokens, triple([]string{"--bg", "--accent"}), triple([]string{"--accent"}))
	want := "console-x: light block lacks --track read by a canvas renderer"
	if got := themeBlockProblems(css, ids, tokens); !slices.Contains(got, want) {
		t.Errorf("themeBlockProblems(no --track in Console) = %v, want it to contain %q", got, want)
	}
}

// checkVariantExtraToken lets the variant declare --track, which Console's blocks lack.
func checkVariantExtraToken(t *testing.T, tokens, ids []string) {
	t.Helper()
	css := variantFixtureCSS(tokens, triple([]string{"--bg", "--accent"}), triple([]string{"--accent", "--track"}))
	for _, mode := range paletteModeNames {
		want := fmt.Sprintf("console-x: %s block declares --track, which Console's %s block lacks", mode, mode)
		if got := themeBlockProblems(css, ids, nil); !slices.Contains(got, want) {
			t.Errorf("themeBlockProblems(variant declares --track) = %v, want it to contain %q", got, want)
		}
	}
}

// checkVariantKeySetsDiffer gives the variant's dark block no token.
func checkVariantKeySetsDiffer(t *testing.T, tokens, ids []string) {
	t.Helper()
	css := variantFixtureCSS(tokens, triple(tokens), [3][]string{{"--accent"}, nil, {"--accent"}})
	want := "console-x: variant dark block lacks --accent compared with the variant's light block"
	if got := themeBlockProblems(css, ids, nil); !slices.Contains(got, want) {
		t.Errorf("themeBlockProblems(variant dark block empty) = %v, want it to contain %q", got, want)
	}
}

func TestStyleCSS_PrefixMatchOnlyForConsole(t *testing.T) {
	t.Run("AC4 the shipped style.css uses |= on data-style only for console", func(t *testing.T) {
		css := readAsset(t, "style.css")
		if !prefixMatchRE.MatchString(css) {
			t.Fatal("style.css: expected data-style|= selectors, found none")
		}
		for _, p := range prefixMatchProblems(css) {
			t.Error(p)
		}
	})

	passing := map[string]string{
		"double quotes":       `[data-style|="console"] .a { color: red; }`,
		"no quotes":           `[data-style|=console] .a { color: red; }`,
		"exact match berry":   `[data-style="berry"] .a { color: red; }`,
		"another attribute":   `[data-theme|="berry"] .a { color: red; }`,
		"commented-out berry": `/* [data-style|="berry"] */ [data-style|="console"] .a { color: red; }`,
	}
	for name, css := range passing {
		t.Run("AC4 AC5 passes: "+name, func(t *testing.T) {
			if got := prefixMatchProblems(css); len(got) != 0 {
				t.Errorf("prefixMatchProblems(%s) = %v, want none", name, got)
			}
		})
	}

	failing := map[string]struct{ css, value string }{
		"double quotes":     {`[data-style|="berry"] .a {}`, "berry"},
		"single quotes":     {`[data-style|='berry'] .a {}`, "berry"},
		"no quotes":         {`[data-style|=berry] .a {}`, "berry"},
		"inner whitespace":  {`[ data-style |= "berry" ] .a {}`, "berry"},
		"attribute case":    {`[DATA-STYLE|="berry"] .a {}`, "berry"},
		"namespace prefix":  {`[*|data-style|="berry"] .a {}`, "berry"},
		"i modifier":        {`[data-style|="berry" i] .a {}`, "berry"},
		"s modifier":        {`[data-style|="berry" s] .a {}`, "berry"},
		"inside :is()":      {`:is([data-style|="berry"], .x) .a {}`, "berry"},
		"inside @scope":     {`@scope ([data-style|="berry"]) { .a {} }`, "berry"},
		"console variant":   {`[data-style|="console-color"] .a {}`, "console-color"},
		"capitalized value": {`[data-style|="Console"] .a {}`, "Console"},
	}
	for name, c := range failing {
		t.Run("AC4 AC5 fails: "+name, func(t *testing.T) {
			got := prefixMatchProblems(c.css)
			if len(got) != 1 || !strings.Contains(got[0], `"`+c.value+`"`) {
				t.Errorf("prefixMatchProblems(%s) = %v, want one problem naming %q", name, got, c.value)
			}
		})
	}
}

// TestThemeNumberRead_FourthArgument_AC5 checks that the bounds reader accepts
// the element argument of themeNumber and that --spark-fill-alpha is read
// within 0 to 1 from the canvas (issue 318, AC5, Challenge notes, minor 1).
func TestThemeNumberRead_FourthArgument_AC5(t *testing.T) {
	t.Run("AC5 the reader matches a read with and without the element", func(t *testing.T) {
		for _, src := range []string{"themeNumber('--a', 0, 1)", "themeNumber('--a', 0, 1, canvas)"} {
			m := themeNumberReadRE.FindStringSubmatch(src)
			if m == nil || m[1] != "--a" || m[2] != "0" || m[3] != "1" {
				t.Errorf("themeNumberReadRE on %q = %v, want --a with bounds 0 and 1", src, m)
			}
		}
	})
	t.Run("AC5 the fill alpha is read within 0 to 1", func(t *testing.T) {
		bounds, ok := numberReads(t)["--spark-fill-alpha"]
		if !ok || bounds != [2]float64{0, 1} {
			t.Errorf("numberReads()[--spark-fill-alpha] = %v (read: %v), want [0 1]", bounds, ok)
		}
	})
}

// themeNumberProbeJS appends a probe element to the body with the inline style
// %q and returns its own computed --spark-fill-alpha and what themeNumber
// answers for it.
const themeNumberProbeJS = `(() => {
  const probe = document.createElement('div');
  probe.style.cssText = %q;
  document.body.appendChild(probe);
  const own = getComputedStyle(probe).getPropertyValue('--spark-fill-alpha');
  const got = themeNumber('--spark-fill-alpha', 0, 1, probe);
  probe.remove();
  return { own, got };
})()`

// TestBrowser_ThemeNumber_AC5 checks, in headless Chrome, that themeNumber
// reads the computed value of the element it is given, the root's without one,
// and falls back to Clear's value for an empty, unparseable or out-of-range
// value (issue 318, AC5; Challenge notes, minor 2).
func TestBrowser_ThemeNumber_AC5(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: map[string]string{"pimonitor-style": "console"}})
	if got := rootToken(t, p, "--spark-fill-alpha"); normCSS(got) != ".07" {
		t.Fatalf("root --spark-fill-alpha = %q, want Console's 0.07", got)
	}
	for _, c := range []struct {
		name, decl string
		own        string
		want       float64
	}{
		{"0.5 is used", "--spark-fill-alpha: 0.5;", "0.5", 0.5},
		{"0 is within range and used", "--spark-fill-alpha: 0;", "0", 0},
		{"abc falls back to Clear's value", "--spark-fill-alpha: abc;", "abc", 0.28},
		{"2 is out of range and falls back", "--spark-fill-alpha: 2;", "2", 0.28},
		{"an empty value falls back", "--spark-fill-alpha: ;", "", 0.28},
	} {
		t.Run("AC5 element read: "+c.name, func(t *testing.T) {
			got := evalJS[struct {
				Own string  `json:"own"`
				Got float64 `json:"got"`
			}](t, p, fmt.Sprintf(themeNumberProbeJS, c.decl))
			if strings.TrimSpace(got.Own) != c.own {
				t.Fatalf("probe own computed --spark-fill-alpha = %q, want %q (the value must reach the probe)", got.Own, c.own)
			}
			if math.Abs(got.Got-c.want) > 1e-9 {
				t.Errorf("themeNumber('--spark-fill-alpha', 0, 1, probe) with %q = %v, want %v", c.decl, got.Got, c.want)
			}
		})
	}
	t.Run("AC5 without an element the root's value is read", func(t *testing.T) {
		got := evalJS[float64](t, p, "themeNumber('--spark-fill-alpha', 0, 1)")
		if math.Abs(got-0.07) > 1e-9 {
			t.Errorf("themeNumber('--spark-fill-alpha', 0, 1) = %v, want 0.07", got)
		}
	})
}

// TestAppJS_StylePickerClear_AC1 checks that buildStylePicker empties the
// picker without innerHTML (#319 AC1).
func TestAppJS_StylePickerClear_AC1(t *testing.T) {
	t.Run("AC1 buildStylePicker clears with replaceChildren, not innerHTML", func(t *testing.T) {
		body := jsFunctionBody(readAsset(t, "app.js"), "function buildStylePicker(")
		if body == "" {
			t.Fatal("app.js defines no function buildStylePicker(")
		}
		requireContains(t, "buildStylePicker", body, "options.replaceChildren()")
		if strings.Contains(body, "innerHTML") {
			t.Errorf("buildStylePicker contains innerHTML, want the picker emptied with replaceChildren()")
		}
	})
}

// defaultReadProblems reports the reads of the default theme id in src (named
// where) that are not PIMONITOR_THEMES[0].id: an optional-chaining read.
func defaultReadProblems(where, src string) []string {
	var problems []string
	if strings.Contains(src, "PIMONITOR_THEMES[0]?.") {
		problems = append(problems, where+" reads PIMONITOR_THEMES[0]?. with optional chaining")
	}
	return problems
}

// TestAssets_DefaultThemeRead_AC2 checks that the default theme id is read in
// one form in both scripts (#319 AC2).
func TestAssets_DefaultThemeRead_AC2(t *testing.T) {
	t.Run("AC2 every default-id read is PIMONITOR_THEMES[0].id", func(t *testing.T) {
		for _, name := range []string{"app.js", "theme-init.js"} {
			src := readAsset(t, name)
			requireContains(t, name, src, "PIMONITOR_THEMES[0].id")
			for _, p := range defaultReadProblems(name, src) {
				t.Error(p)
			}
		}
		for _, name := range []string{"index.html", "style.css", "chart.js", "gauge.js"} {
			for _, p := range defaultReadProblems(name, readAsset(t, name)) {
				t.Error(p)
			}
		}
	})
	t.Run("AC2 the check reports an optional-chaining read", func(t *testing.T) {
		if got := defaultReadProblems("fixture", "const id = PIMONITOR_THEMES[0]?.id;"); len(got) != 1 {
			t.Errorf("problems for an optional-chaining read = %v, want one", got)
		}
		if got := defaultReadProblems("fixture", "const id = PIMONITOR_THEMES[0].id;"); len(got) != 0 {
			t.Errorf("problems for a plain read = %v, want none", got)
		}
	})
}

// pickerState reads the values of the style picker's radios in document order
// and the value of the checked one ("" when none is checked).
type pickerState struct {
	Values  []string
	Checked string
}

// readPicker reads the style picker of the open layout dialog.
func readPicker(t *testing.T, p *dashPage) pickerState {
	t.Helper()
	return evalJS[pickerState](t, p, `(() => {
		const radios = [...document.querySelectorAll('#style-options input[type=radio]')];
		const on = radios.filter(r => r.checked).map(r => r.value);
		return {Values: radios.map(r => r.value), Checked: on.join(',')};
	})()`)
}

// TestBrowser_StylePickerRebuilt_AC1 opens the layout dialog twice and checks
// that the picker lists each registered theme once, in registry order, with
// the active one checked (#319 AC1).
func TestBrowser_StylePickerRebuilt_AC1(t *testing.T) {
	browser := newBrowser(t)
	ids := openDashboard(t, browser, newFakeProvider(), dashSetup{}).themeIDs(t)

	t.Run("AC1 opening the layout dialog twice lists each theme once in registry order with the active one checked", func(t *testing.T) {
		stored := ids[min(2, len(ids)-1)]
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: map[string]string{"pimonitor-style": stored}})
		for _, open := range []string{"first", "second"} {
			openLayoutDialog(t, p)
			got := readPicker(t, p)
			if !slices.Equal(got.Values, ids) || got.Checked != stored {
				t.Errorf("%s open: radios = %v, checked %q, want %v, checked %q", open, got.Values, got.Checked, ids, stored)
			}
			p.do(t, "document.getElementById('layout-modal-close').click()")
		}
	})
	t.Run("AC1 without a stored style the default theme is checked after two openings", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		for _, open := range []string{"first", "second"} {
			openLayoutDialog(t, p)
			got := readPicker(t, p)
			if !slices.Equal(got.Values, ids) || got.Checked != ids[0] {
				t.Errorf("%s open: radios = %v, checked %q, want %v, checked %q", open, got.Values, got.Checked, ids, ids[0])
			}
			p.do(t, "document.getElementById('layout-modal-close').click()")
		}
	})
}

// oneThemeInit returns theme-init.js with a registry cut to its first entry.
func oneThemeInit(t *testing.T) string {
	t.Helper()
	src := readAsset(t, "theme-init.js")
	loc := themeRegistryRE.FindStringSubmatchIndex(src)
	if loc == nil {
		t.Fatal("theme-init.js: expected a PIMONITOR_THEMES registry")
	}
	entry := themeEntryRE.FindString(src[loc[2]:loc[3]])
	if entry == "" {
		t.Fatal("theme-init.js: expected a registry entry")
	}
	out := src[:loc[2]] + "\n  " + entry + ",\n" + src[loc[3]:]
	if got := parseThemeRegistry(out); len(got) != 1 || got[0] != parseThemeRegistry(src)[0] {
		t.Fatalf("one-theme registry = %v, want the first entry only", got)
	}
	return out
}

// pickerVisibleJS reports whether the style picker is rendered.
const pickerVisibleJS = "document.getElementById('style-picker').getClientRects().length > 0"

// pickerLabelsJS lists the texts of the picker's option labels.
const pickerLabelsJS = "[...document.querySelectorAll('#style-options label span')].map(s => s.textContent)"

// TestBrowser_StylePicker_AC3 runs the style picker of the layout dialog (#322
// AC3): each radio is labelled with its theme's name, every opening checks the
// theme in effect, and the picker shows only with at least two themes.
func TestBrowser_StylePicker_AC3(t *testing.T) {
	browser := newBrowser(t)

	t.Run("AC3 each radio is labelled with its theme's name", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		want := evalJS[[]string](t, p, "PIMONITOR_THEMES.map(t => t.name)")

		openLayoutDialog(t, p)

		if got := evalJS[[]string](t, p, pickerLabelsJS); !slices.Equal(got, want) || len(want) < 2 {
			t.Errorf("picker labels = %v, want the registry names %v (at least two)", got, want)
		}
	})

	t.Run("AC3 every opening checks the theme in effect, the first one for an unregistered style", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		ids := p.themeIDs(t)
		closeDialog := "document.getElementById('layout-modal-close').click()"
		openLayoutDialog(t, p)
		p.do(t, closeDialog)

		p.do(t, fmt.Sprintf("document.documentElement.dataset.style = %q", ids[1]))
		openLayoutDialog(t, p)
		if got := readPicker(t, p); got.Checked != ids[1] {
			t.Errorf("after the style changed to %q: checked %q, want %q", ids[1], got.Checked, ids[1])
		}
		p.do(t, closeDialog)

		p.do(t, "document.documentElement.dataset.style = 'unregistered'")
		openLayoutDialog(t, p)
		if got := readPicker(t, p); got.Checked != ids[0] {
			t.Errorf("after an unregistered style: checked %q, want %q", got.Checked, ids[0])
		}
	})

	t.Run("AC3 the picker shows with the real registry", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})

		openLayoutDialog(t, p)

		if !evalJS[bool](t, p, pickerVisibleJS) {
			t.Error("style picker is not rendered with the registry's themes, want it shown")
		}
	})

	t.Run("AC3 the picker is hidden with a one-theme registry", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{ThemeInit: oneThemeInit(t)})
		if n := evalJS[int](t, p, "PIMONITOR_THEMES.length"); n != 1 {
			t.Fatalf("PIMONITOR_THEMES.length = %d, want 1 (the substituted theme-init.js)", n)
		}

		openLayoutDialog(t, p)

		if evalJS[bool](t, p, pickerVisibleJS) {
			t.Error("style picker is rendered with one theme, want it hidden")
		}
	})
}
