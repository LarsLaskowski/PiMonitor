package web

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// This file guards the Clear palette of style.css (issue #217): the token
// blocks, the absence of colour literals outside them, the status-ink rules,
// the card chips and the WCAG contrast of the token pairs. It reads the
// embedded stylesheet as text, like the other tests of this package.

const (
	selLight      = ":root"
	selDark       = `:root[data-theme="dark"]`
	selMediaDark  = ":root:not([data-theme])"
	mediaDarkHead = `@media (prefers-color-scheme: dark) {`
)

var (
	cssCommentRE   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRuleRE      = regexp.MustCompile(`([^{}]*)\{([^{}]*)\}`)
	cssLeadZeroRE  = regexp.MustCompile(`(^|[^0-9])0\.`)
	cssTrailZeroRE = regexp.MustCompile(`(\.\d*[1-9])0+(\D|$)`)
	cssURLRE       = regexp.MustCompile(`url\([^)]*\)`)
	cssStringRE    = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	cssHexRE       = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)
	cssColourFnRE  = regexp.MustCompile(`(?i)\b(rgb|rgba|hsl|hsla|hwb|lab|lch|oklab|oklch)\(`)
	cssIdentRE     = regexp.MustCompile(`-{0,2}[a-zA-Z][a-zA-Z0-9-]*`)
	cssBaseTokenRE = regexp.MustCompile(`var\(\s*--(ok|warn|crit)\s*[,)]`)
	cssMediaDarkRE = regexp.MustCompile(`@media\s*\(\s*prefers-color-scheme:\s*dark\s*\)\s*\{\s*:root:not\(\[data-theme\]\)\s*\{`)
)

// cssNamedColours holds the CSS named colours that must not appear outside
// the palette blocks (transparent, currentColor and inherit are allowed).
var cssNamedColours = map[string]bool{}

func init() {
	names := `aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown
burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod
darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon
darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey
dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey
honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral
lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue
lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine
mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise
mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered
orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple
rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue
slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white
whitesmoke yellow yellowgreen`
	for _, n := range strings.Fields(names) {
		cssNamedColours[n] = true
	}
}

type cssDecl struct{ prop, value string }

type cssRule struct {
	selectors []string
	decls     []cssDecl
}

// splitTopLevel splits a selector list on the commas outside parentheses, so
// the selector list of :is(), :where(), :not() or :has() stays in its selector.
func splitTopLevel(list string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range list {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case r == ',' && depth == 0:
			out = append(out, list[start:i])
			start = i + 1
		}
	}
	return append(out, list[start:])
}

// parseCSSRules returns every innermost rule of css (rules inside @media
// included) with its comma-separated selectors and its declarations in
// source order. Comments are removed first.
func parseCSSRules(css string) []cssRule {
	var rules []cssRule
	for _, m := range cssRuleRE.FindAllStringSubmatch(cssCommentRE.ReplaceAllString(css, ""), -1) {
		var r cssRule
		for _, s := range splitTopLevel(m[1]) {
			if s = strings.Join(strings.Fields(s), " "); s != "" {
				r.selectors = append(r.selectors, s)
			}
		}
		for _, d := range strings.Split(m[2], ";") {
			prop, value, ok := strings.Cut(d, ":")
			if ok {
				r.decls = append(r.decls, cssDecl{strings.TrimSpace(prop), strings.Join(strings.Fields(value), " ")})
			}
		}
		rules = append(rules, r)
	}
	return rules
}

func TestParseCSSRules_TopLevelCommas_AC6(t *testing.T) {
	tests := []struct {
		name string
		css  string
		want []string
	}{
		{"AC6 a comma inside :is() stays in its selector", ":is(a, b) c, d { color: red }", []string{":is(a, b) c", "d"}},
		{"AC6 a plain selector list splits on every comma", "a, b { color: red }", []string{"a", "b"}},
		{"AC6 :where(), :not() and :has() keep their lists", ":where(x, y), :not(.a, .b) p,\n:has(> i, > b) { color: red }", []string{":where(x, y)", ":not(.a, .b) p", ":has(> i, > b)"}},
		{"AC6 nested parentheses keep their commas", ":is(:not(a, b), c) d, e { color: red }", []string{":is(:not(a, b), c) d", "e"}},
		{"AC6 whitespace is collapsed, inside parentheses too", ":is(a,\n   b)   c ,  d { color: red }", []string{":is(a, b) c", "d"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rules := parseCSSRules(tc.css)

			if len(rules) != 1 || !slices.Equal(rules[0].selectors, tc.want) {
				t.Errorf("parseCSSRules(%q) = %+v, want one rule with the selectors %q", tc.css, rules, tc.want)
			}
		})
	}
}

func (r cssRule) has(selector string) bool {
	for _, s := range r.selectors {
		if s == selector {
			return true
		}
	}
	return false
}

// paletteSelectors returns the three palette selectors (light, explicit dark,
// OS dark) of every theme the registry of theme-init.js holds, Clear's first.
var paletteSelectors = sync.OnceValue(func() map[string]bool {
	data, err := assetsFS.ReadFile("assets/theme-init.js")
	if err != nil {
		panic("read theme-init.js: " + err.Error())
	}
	out := map[string]bool{selLight: true, selDark: true, selMediaDark: true}
	for i, th := range parseThemeRegistry(string(data)) {
		light, dark, media := themeSelectors(th.id, i == 0)
		out[light], out[dark], out[media] = true, true, true
	}
	return out
})

// isPaletteRule reports whether r is a palette block of a registered theme:
// the light, the explicit dark or the OS dark block.
func isPaletteRule(r cssRule) bool {
	for _, s := range r.selectors {
		if paletteSelectors()[s] {
			return true
		}
	}
	return false
}

// declsFor merges the declarations of every rule whose selector list holds
// selector; a later declaration wins.
func declsFor(rules []cssRule, selector string) map[string]string {
	out := map[string]string{}
	for _, r := range rules {
		if r.has(selector) {
			for _, d := range r.decls {
				out[d.prop] = d.value
			}
		}
	}
	return out
}

// normCSS makes values comparable across spelling: case, whitespace, a
// leading zero before the decimal point and trailing decimal zeros.
func normCSS(v string) string {
	v = strings.ToLower(strings.Join(strings.Fields(v), ""))
	v = cssLeadZeroRE.ReplaceAllString(v, "${1}.")
	return cssTrailZeroRE.ReplaceAllString(v, "${1}${2}")
}

// paletteBlocks returns the custom properties of the light block, the
// explicit dark block and the prefers-color-scheme dark block.
func paletteBlocks(t *testing.T, css string) (light, dark, media map[string]string) {
	t.Helper()
	if !cssMediaDarkRE.MatchString(cssCommentRE.ReplaceAllString(css, "")) {
		t.Errorf("style.css: expected %s :root:not([data-theme]) { … } for the OS dark mode", mediaDarkHead)
	}
	rules := parseCSSRules(css)
	tokens := func(selector string) map[string]string {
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
		if found != 1 {
			t.Errorf("style.css: %d rules for %s, want exactly 1 palette block", found, selector)
		}
		return out
	}
	return tokens(selLight), tokens(selDark), tokens(selMediaDark)
}

// expectedTokens returns the issue's palette (sections 1 and 2, the openHAB
// colour of Q1) and the tokens the plan adds, for the light or dark mode.
func expectedTokens(dark bool) map[string]string {
	pick := func(light, dk string) string {
		if dark {
			return dk
		}
		return light
	}
	return map[string]string{
		"--bg":        pick("#f3f4f7", "#121418"),
		"--card-bg":   pick("#ffffff", "#1b1e24"),
		"--text":      pick("#171a1f", "#e8eaee"),
		"--muted":     pick("#5f6876", "#a0a7b3"),
		"--border":    pick("#e4e7ec", "#2b2f37"),
		"--track":     pick("#e8eaef", "#2c3039"),
		"--accent":    pick("#2563eb", "#60a5fa"),
		"--on-accent": pick("#ffffff", "#0b1220"),
		"--ok":        pick("#16a34a", "#22c55e"),
		"--ok-ink":    pick("#15803d", "#4ade80"),
		"--warn":      pick("#d97706", "#f59e0b"),
		"--warn-ink":  pick("#92400e", "#fbbf24"),
		"--crit":      pick("#dc2626", "#ef4444"),
		"--crit-ink":  pick("#b91c1c", "#f87171"),
		"--shadow": pick("0 1px 2px rgba(16,24,40,.05), 0 4px 14px rgba(16,24,40,.05)",
			"0 1px 2px rgba(0,0,0,.35)"),

		"--accent-system":      pick("#2563eb", "#60a5fa"),
		"--accent-updates":     pick("#b45309", "#fbbf24"),
		"--accent-uptime":      pick("#0f766e", "#2dd4bf"),
		"--accent-cpu":         pick("#7c3aed", "#a78bfa"),
		"--accent-load":        pick("#15803d", "#4ade80"),
		"--accent-temperature": pick("#c2410c", "#fb923c"),
		"--accent-memory":      pick("#4338ca", "#818cf8"),
		"--accent-disks":       pick("#0e7490", "#22d3ee"),
		"--accent-network":     pick("#be185d", "#f472b6"),
		"--accent-openhab":     pick("#0369a1", "#38bdf8"),
		"--accent-ups":         pick("#4d7c0f", "#84cc16"),

		"--chip-tint":             pick("12%", "16%"),
		"--btn-tint":              pick("8%", "14%"),
		"--btn-border-tint":       pick("30%", "35%"),
		"--spark-fill-alpha":      pick("0.28", "0.30"),
		"--card-spark-fill-alpha": pick("0.28", "0.30"),
		"--strip-tint":            "0%", // feature 304: read by Console Color only
		"--track-tint":            "0%",

		"--dialog-shadow":  "0 12px 40px rgba(0, 0, 0, 0.35)",
		"--backdrop":       "rgba(0, 0, 0, 0.5)",
		"--radius-card":    "14px",
		"--radius-control": "12px",
		"--radius-button":  "10px",
		"--radius-chip":    "8px",
		"--card-padding":   "8px 18px 18px",
		"--gap":            "16px",

		// Clear's drawing values (feature 219): its --ok-fill is the hex of its --ok.
		"--ok-fill":          pick("#16a34a", "#22c55e"),
		"--spark-line-width": "2",
		"--spark-shape":      "line",
		"--spark-fill":       "fade",
		"--spark-dot":        "ring",
		"--spark-grid":       "none",
		"--gauge-width":      "9",
		"--gauge-cap":        "round",

		// Feature 220: the four tokens every theme declares; Clear's keep its look.
		"--card-border":    pick("#e4e7ec", "#2b2f37"),
		"--pill-tint":      "20%",
		"--gauge-shape":    "half",
		"--spark-dot-size": "8",
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// tokenDiffs lists every expected token that block lacks or holds with
// another value.
func tokenDiffs(name string, block, want map[string]string) []string {
	var out []string
	for _, k := range sortedKeys(want) {
		got, ok := block[k]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s: %s is missing, want %q", name, k, want[k]))
		case normCSS(got) != normCSS(want[k]):
			out = append(out, fmt.Sprintf("%s: %s = %q, want %q", name, k, got, want[k]))
		}
	}
	return out
}

// mapDiffs lists the tokens in which two blocks differ (set and values).
func mapDiffs(a, b map[string]string) []string {
	var out []string
	for _, k := range sortedKeys(a) {
		if bv, ok := b[k]; !ok {
			out = append(out, k+" only in the first block")
		} else if normCSS(a[k]) != normCSS(bv) {
			out = append(out, fmt.Sprintf("%s: %q vs %q", k, a[k], bv))
		}
	}
	for _, k := range sortedKeys(b) {
		if _, ok := a[k]; !ok {
			out = append(out, k+" only in the second block")
		}
	}
	return out
}

func TestStyleCSS_PaletteBlocks_AC2(t *testing.T) {
	css := readAsset(t, "style.css")
	light, dark, media := paletteBlocks(t, css)

	t.Run("AC2 light block holds the palette and the added tokens", func(t *testing.T) {
		for _, d := range tokenDiffs("light block", light, expectedTokens(false)) {
			t.Error(d)
		}
	})
	t.Run("AC2 explicit dark block holds the palette and the added tokens", func(t *testing.T) {
		for _, d := range tokenDiffs(selDark, dark, expectedTokens(true)) {
			t.Error(d)
		}
	})
	t.Run("AC2 OS dark block holds the palette and the added tokens", func(t *testing.T) {
		for _, d := range tokenDiffs(selMediaDark, media, expectedTokens(true)) {
			t.Error(d)
		}
	})
	t.Run("AC2 both dark blocks hold the same tokens with the same values", func(t *testing.T) {
		for _, d := range mapDiffs(dark, media) {
			t.Errorf("dark blocks differ: %s", d)
		}
	})
	t.Run("AC2 --gauge-track is gone", func(t *testing.T) {
		if strings.Contains(css, "--gauge-track") {
			t.Error("style.css: expected no --gauge-track (replaced by --track)")
		}
	})
	t.Run("AC2 shadows, backdrop, radii, padding and gaps are used through tokens", func(t *testing.T) {
		rules := parseCSSRules(css)
		want := []struct{ selector, prop, value string }{
			{".card", "border-radius", "var(--radius-card)"},
			{".card", "padding", "var(--card-padding)"},
			{".card", "box-shadow", "var(--shadow)"},
			{".card", "margin-bottom", "var(--gap)"},
			{"main", "column-gap", "var(--gap)"},
			{".card-icon", "border-radius", "var(--radius-chip)"},
			{"dialog.modal[open]", "box-shadow", "var(--dialog-shadow)"},
			{"dialog.modal::backdrop", "background", "var(--backdrop)"},
		}
		for _, w := range want {
			if got := declsFor(rules, w.selector)[w.prop]; got != w.value {
				t.Errorf("style.css: %s { %s } = %q, want %q", w.selector, w.prop, got, w.value)
			}
		}
	})
}

// colourLiterals returns the colour literals (hex, rgb()/rgba()/hsl()/hsla()
// and friends, named colours) that the declaration values of css outside the
// three palette blocks hold. Named colours match whole value tokens only,
// never a property name such as white-space.
func colourLiterals(css string) []string {
	var found []string
	for _, r := range parseCSSRules(css) {
		if isPaletteRule(r) {
			continue
		}
		sel := strings.Join(r.selectors, ", ")
		for _, d := range r.decls {
			found = append(found, declLiterals(sel, d.prop, d.value)...)
		}
	}
	return found
}

// declLiterals returns the colour literals of one declaration value of the selector sel outside the palette blocks.
func declLiterals(sel, prop, value string) []string {
	var found []string
	v := cssStringRE.ReplaceAllString(cssURLRE.ReplaceAllString(value, ""), "")
	for _, lit := range cssHexRE.FindAllString(v, -1) {
		found = append(found, fmt.Sprintf("%s { %s: %s }: %s", sel, prop, value, lit))
	}
	for _, lit := range cssColourFnRE.FindAllString(v, -1) {
		found = append(found, fmt.Sprintf("%s { %s: %s }: %s", sel, prop, value, lit))
	}
	for _, tok := range cssIdentRE.FindAllString(v, -1) {
		if cssNamedColours[strings.ToLower(tok)] {
			found = append(found, fmt.Sprintf("%s { %s: %s }: %s", sel, prop, value, tok))
		}
	}
	return found
}

func TestStyleCSS_NoColourLiteralOutsidePalette_AC2(t *testing.T) {
	t.Run("AC2 scanner catches literals and spares names and allowed keywords", func(t *testing.T) {
		cases := []struct {
			name, css string
			want      int
		}{
			{"named colour", ".a { color: white; }", 1},
			{"white-space is a property name", ".a { white-space: nowrap; }", 0},
			{"hex", ".a { background: #fff; }", 1},
			{"rgba", ".a { box-shadow: 0 0 1px rgba(0, 0, 0, .5); }", 1},
			{"hsl", ".a { color: hsl(10 20% 30%); }", 1},
			{"allowed keywords", ".a { color: currentColor; background: transparent; border-color: inherit; }", 0},
			{"color-scheme keywords", ":root { color-scheme: light dark; }", 0},
			{"token reference named like a colour", ".a { color: var(--white); }", 0},
			{"inside color-mix", ".a { background: color-mix(in srgb, red 10%, transparent); }", 1},
			{"literal inside the palette block", ":root { --x: #fff; --y: rgba(0,0,0,.5); }", 0},
			{"literal inside the media palette block", "@media (prefers-color-scheme: dark) {\n :root:not([data-theme]) { --x: #fff; }\n}", 0},
			{"literal in a media rule", "@media (max-width: 1px) {\n .a { color: #fff; }\n}", 1},
			{"font names", `.a { font-family: system-ui, "Segoe UI", Roboto, sans-serif; }`, 0},
		}
		for _, c := range cases {
			if got := colourLiterals(c.css); len(got) != c.want {
				t.Errorf("%s: %d literals %v, want %d", c.name, len(got), got, c.want)
			}
		}
	})
	t.Run("AC2 style.css holds no colour literal outside the palette blocks", func(t *testing.T) {
		for _, lit := range colourLiterals(readAsset(t, "style.css")) {
			t.Errorf("style.css: colour literal outside the palette blocks: %s", lit)
		}
	})
}

// colourRule is one expectation of the status-text rules: the merged
// declarations of selector must hold prop with the value.
type colourRule struct{ selector, prop, value string }

func levelRules() []colourRule {
	var out []colourRule
	for _, l := range []string{"ok", "warn", "crit"} {
		ink := "var(--" + l + "-ink)"
		out = append(out,
			colourRule{".metric-" + l, "color", ink},
			colourRule{".kv-val.metric-" + l, "color", ink})
	}
	for _, l := range []string{"warn", "crit"} {
		ink := "var(--" + l + "-ink)"
		out = append(out,
			colourRule{".bar-label .bar-pct.metric-" + l, "color", ink},
			colourRule{".openhab-things summary.metric-" + l, "color", ink},
			colourRule{".alert-banner.metric-" + l, "color", ink},
			colourRule{".alert-banner.metric-" + l, "background", "color-mix(in srgb, var(--" + l + ") 14%, transparent)"},
			colourRule{".alert-banner.metric-" + l, "border-color", "color-mix(in srgb, var(--" + l + ") 35%, transparent)"},
			colourRule{".alert-badge.metric-" + l, "color", ink})
	}
	return append(out,
		colourRule{".stale-badge", "color", "var(--warn-ink)"},
		colourRule{".updates-table td.pkg-new", "color", "var(--ok-ink)"},
		colourRule{".apikey-error", "color", "var(--crit-ink)"},
		colourRule{".card-warn", "border-color", "var(--warn)"},
		// Fills keep the base token.
		colourRule{".bar-fill", "background", "var(--ok)"},
		colourRule{".bar-fill.metric-warn", "background", "var(--warn)"},
		colourRule{".bar-fill.metric-crit", "background", "var(--crit)"},
		// Text on an --accent fill.
		colourRule{".range-button.active", "color", "var(--on-accent)"},
		colourRule{".apikey-submit", "color", "var(--on-accent)"},
		colourRule{".logo-tile", "color", "var(--on-accent)"})
}

func TestStyleCSS_StatusTextUsesInk_AC3(t *testing.T) {
	css := readAsset(t, "style.css")

	t.Run("AC3 no text colour uses a base status token", func(t *testing.T) {
		checkNoBaseTokenText(t, css)
	})
	t.Run("AC3 status text, fills and text on accent follow their rules", func(t *testing.T) {
		checkLevelRules(t, css)
	})
	t.Run("AC3 bar and gauge tracks use --track", func(t *testing.T) {
		checkBarTrackToken(t, css)
	})
}

// checkNoBaseTokenText checks that no text colour in style.css takes a base status token.
func checkNoBaseTokenText(t *testing.T, css string) {
	t.Helper()
	for _, r := range parseCSSRules(css) {
		if isPaletteRule(r) {
			continue
		}
		for _, d := range r.decls {
			if d.prop == "color" && cssBaseTokenRE.MatchString(d.value) {
				t.Errorf("style.css: %s { color: %s }: text takes the *-ink token, fills the base token",
					strings.Join(r.selectors, ", "), d.value)
			}
		}
	}
}

// checkLevelRules checks the status text, fill and accent-text rules of levelRules.
func checkLevelRules(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	for _, w := range levelRules() {
		if got := declsFor(rules, w.selector)[w.prop]; normCSS(got) != normCSS(w.value) {
			t.Errorf("style.css: %s { %s } = %q, want %q", w.selector, w.prop, got, w.value)
		}
	}
}

// checkBarTrackToken checks that the bar track uses the --track token.
func checkBarTrackToken(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	if got := declsFor(rules, ".bar-track")["background"]; got != "var(--track)" {
		t.Errorf("style.css: .bar-track { background } = %q, want %q", got, "var(--track)")
	}
}

func TestStyleCSS_CardChips_AC4(t *testing.T) {
	css := readAsset(t, "style.css")

	t.Run("AC4 cards have no coloured top border", func(t *testing.T) {
		checkCardNoTopBorder(t, css)
	})
	t.Run("AC4 every card id maps its colour class to its palette token", func(t *testing.T) {
		checkCardAccentTokens(t, css)
	})
	t.Run("AC4 chip is 28 px with the chip radius and the tinted card colour", func(t *testing.T) {
		checkChipGeometry(t, css)
	})
	t.Run("AC4 the chip icon takes the card colour", func(t *testing.T) {
		checkChipIconColour(t, css)
	})
}

// checkCardNoTopBorder checks that cards and the warning card set no coloured top border in Clear and in the
// other themes outside the Console Color scope (rules whose selectors all start with consoleColorScope are skipped).
func checkCardNoTopBorder(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	for _, sel := range []string{".card", ".card-warn"} {
		for prop := range declsFor(rules, sel) {
			if strings.HasPrefix(prop, "border-top") {
				t.Errorf("style.css: %s sets %s, want no top border", sel, prop)
			}
		}
	}
	for _, r := range rules {
		if allSelectorsScoped(r.selectors, consoleColorScope) {
			continue
		}
		for _, d := range r.decls {
			if strings.HasPrefix(d.prop, "border-top") && strings.Contains(d.value, "--card-accent") {
				t.Errorf("style.css: %s { %s: %s }: the card colour stays off the border",
					strings.Join(r.selectors, ", "), d.prop, d.value)
			}
		}
	}
}

// allSelectorsScoped reports whether every selector starts with the scope.
func allSelectorsScoped(selectors []string, scope string) bool {
	for _, sel := range selectors {
		if !strings.HasPrefix(strings.TrimSpace(sel), scope) {
			return false
		}
	}
	return true
}

// checkCardAccentTokens checks that each card id maps its colour class to its palette token.
func checkCardAccentTokens(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	ids := []string{"system", "updates", "uptime", "cpu", "load", "temperature", "memory", "disks", "network", "openhab", "ups"}
	for _, id := range ids {
		sel := ".accent-" + id
		want := "var(--accent-" + id + ")"
		if got := declsFor(rules, sel)["--card-accent"]; got != want {
			t.Errorf("style.css: %s { --card-accent } = %q, want %q", sel, got, want)
		}
	}
}

// checkChipGeometry checks the size, radius and tinted background of the card icon chip.
func checkChipGeometry(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	chip := declsFor(rules, ".card-icon")
	want := map[string]string{
		"width":         "28px",
		"height":        "28px",
		"border-radius": "var(--radius-chip)",
		"background":    "color-mix(in srgb, var(--card-accent) var(--chip-tint), transparent)",
	}
	for prop, v := range want {
		if normCSS(chip[prop]) != normCSS(v) {
			t.Errorf("style.css: .card-icon { %s } = %q, want %q", prop, chip[prop], v)
		}
	}
}

// checkChipIconColour checks that the chip icon takes the card colour.
func checkChipIconColour(t *testing.T, css string) {
	t.Helper()
	rules := parseCSSRules(css)
	for _, sel := range []string{".card-icon", ".card-icon .icon", ".card-icon svg"} {
		if declsFor(rules, sel)["color"] == "var(--card-accent)" {
			return
		}
	}
	t.Error("style.css: expected .card-icon (or .card-icon .icon / .card-icon svg) { color: var(--card-accent) }")
}

// hexRGB parses #rgb and #rrggbb.
func hexRGB(v string) ([3]float64, error) {
	var rgb [3]float64
	h := strings.TrimPrefix(strings.TrimSpace(v), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return rgb, fmt.Errorf("%q is not a hex colour", v)
	}
	for i := range rgb {
		n, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return rgb, fmt.Errorf("%q is not a hex colour: %w", v, err)
		}
		rgb[i] = float64(n)
	}
	return rgb, nil
}

// luminance is the WCAG 2 relative luminance of a colour with 0-255 channels.
func luminance(rgb [3]float64) float64 {
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(rgb[0]) + 0.7152*lin(rgb[1]) + 0.0722*lin(rgb[2])
}

func contrastRatio(a, b [3]float64) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// mixRGB is color-mix(in srgb, fg pct%, transparent) composited over bg.
func mixRGB(fg, bg [3]float64, pct float64) [3]float64 {
	var out [3]float64
	for i := range out {
		out[i] = fg[i]*pct + bg[i]*(1-pct)
	}
	return out
}

// contrastFailures checks the AC12 pairs of one mode's tokens and returns a
// message for each pair that is missing, unparsable or below 4.5:1.
func contrastFailures(mode string, tokens map[string]string) []string {
	var out []string
	colour := func(name string) ([3]float64, bool) {
		v, ok := tokens[name]
		if !ok {
			out = append(out, fmt.Sprintf("%s: %s is missing", mode, name))
			return [3]float64{}, false
		}
		rgb, err := hexRGB(v)
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %s: %v", mode, name, err))
			return rgb, false
		}
		return rgb, true
	}
	check := func(fgName string, fg [3]float64, bgName string, bg [3]float64) {
		if r := contrastRatio(fg, bg); r < 4.5 {
			out = append(out, fmt.Sprintf("%s: %s on %s = %.2f:1, want at least 4.5:1", mode, fgName, bgName, r))
		}
	}
	pair := func(fgName, bgName string) {
		fg, okFg := colour(fgName)
		bg, okBg := colour(bgName)
		if okFg && okBg {
			check(fgName, fg, bgName, bg)
		}
	}
	for _, fg := range []string{"--text", "--muted", "--ok-ink", "--warn-ink", "--crit-ink"} {
		pair(fg, "--card-bg")
	}
	pair("--text", "--bg")
	pair("--muted", "--bg")
	pair("--on-accent", "--accent")

	accent, okAccent := colour("--accent")
	card, okCard := colour("--card-bg")
	tint, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(tokens["--btn-tint"]), "%"), 64)
	switch {
	case !okAccent || !okCard:
	case err != nil:
		out = append(out, fmt.Sprintf("%s: --btn-tint = %q is not a percentage", mode, tokens["--btn-tint"]))
	default:
		check("--accent label", accent, fmt.Sprintf("--accent at %s over --card-bg", tokens["--btn-tint"]), mixRGB(accent, card, tint/100))
	}
	return out
}

func TestStyleCSS_Contrast_AC12(t *testing.T) {
	t.Run("AC12 ratio helper matches known WCAG values", func(t *testing.T) {
		checkRatioHelper(t)
	})
	t.Run("AC12 a pair below 4.5 is reported", func(t *testing.T) {
		checkFailureReported(t)
	})
	t.Run("AC12 the issue's palette meets 4.5:1 in both modes", func(t *testing.T) {
		checkPaletteMeetsContrast(t)
	})

	light, dark, media := paletteBlocks(t, readAsset(t, "style.css"))
	for _, mode := range []struct {
		name   string
		tokens map[string]string
	}{{"light", light}, {"dark", dark}, {"OS dark", media}} {
		t.Run("AC12 style.css tokens reach 4.5:1 in "+mode.name+" mode", func(t *testing.T) {
			checkModeContrast(t, mode.name, mode.tokens)
		})
	}
}

// checkRatioHelper checks contrastRatio against known WCAG values.
func checkRatioHelper(t *testing.T) {
	t.Helper()
	black, _ := hexRGB("#000")
	white, _ := hexRGB("#ffffff")
	grey, _ := hexRGB("#767676")
	if got := contrastRatio(black, white); math.Abs(got-21) > 0.01 {
		t.Errorf("black on white = %.3f, want 21", got)
	}
	if got := contrastRatio(grey, white); got < 4.5 || got > 4.6 {
		t.Errorf("#767676 on white = %.3f, want about 4.54", got)
	}
	green, _ := hexRGB("#16a34a")
	if got := contrastRatio(green, white); got > 3.4 {
		t.Errorf("#16a34a on white = %.3f, want about 3.3 (the value that motivates --ok-ink)", got)
	}
}

// checkFailureReported checks that a pair below 4.5:1 is reported.
func checkFailureReported(t *testing.T) {
	t.Helper()
	tokens := expectedTokens(false)
	tokens["--ok-ink"] = "#16a34a"
	if got := contrastFailures("light", tokens); len(got) != 1 {
		t.Errorf("failures = %v, want exactly the --ok-ink pair", got)
	}
}

// checkPaletteMeetsContrast checks that the issue's palette meets 4.5:1 in both modes.
func checkPaletteMeetsContrast(t *testing.T) {
	t.Helper()
	for _, dark := range []bool{false, true} {
		if got := contrastFailures(fmt.Sprintf("dark=%v", dark), expectedTokens(dark)); len(got) != 0 {
			t.Errorf("failures = %v, want none", got)
		}
	}
}

// checkModeContrast reports every contrast failure of one mode's tokens.
func checkModeContrast(t *testing.T, mode string, tokens map[string]string) {
	t.Helper()
	for _, f := range contrastFailures(mode, tokens) {
		t.Error(f)
	}
}

// consoleTokens returns Console's palette blocks of feature 219 for the light
// or the dark mode: the palette of issue section 1, the tokens the plan adds
// and the literals it requires (accent, on-accent and the ok fill are hex, so
// the contrast checks can read them). The one departure from section 1 is
// --shadow and --dialog-shadow: `0 0 0 transparent` instead of `none`, because
// `none` inside the box-shadow list of .theme-toggle:hover makes the whole
// declaration invalid (plan.md, fact 10 and challenge note 2); it renders the
// same.
func consoleTokens(dark bool) map[string]string {
	pick := func(light, dk string) string {
		if dark {
			return dk
		}
		return light
	}
	text := pick("#111418", "#e6e8eb")
	tokens := map[string]string{
		"--bg":        pick("#f4f5f6", "#0b0c0e"),
		"--card-bg":   pick("#ffffff", "#121417"),
		"--text":      text,
		"--muted":     pick("#5a626e", "#98a0ab"),
		"--border":    pick("#d5d9df", "#282c33"),
		"--track":     pick("#dde0e5", "#2b2f36"),
		"--accent":    text,
		"--on-accent": pick("#ffffff", "#121417"),
		"--ok":        pick("#16a34a", "#22c55e"),
		"--ok-ink":    pick("#15803d", "#4ade80"),
		"--warn":      pick("#d97706", "#f59e0b"),
		"--warn-ink":  pick("#92400e", "#fbbf24"),
		"--crit":      pick("#dc2626", "#ef4444"),
		"--crit-ink":  pick("#b91c1c", "#f87171"),
		"--shadow":    "0 0 0 transparent",

		"--chip-tint":             "0%",
		"--btn-tint":              "0%",
		"--btn-border-tint":       "100%",
		"--spark-fill-alpha":      pick("0.07", "0.09"),
		"--card-spark-fill-alpha": pick("0.07", "0.09"),
		"--strip-tint":            "0%", // feature 304: read by Console Color only
		"--track-tint":            "0%",

		"--dialog-shadow":  "0 0 0 transparent",
		"--backdrop":       "rgba(0, 0, 0, 0.5)",
		"--radius-card":    "6px",
		"--radius-control": "6px",
		"--radius-button":  "6px",
		"--radius-chip":    "0",
		"--card-padding":   "0 14px 14px",
		"--gap":            "12px",

		"--ok-fill":          text,
		"--spark-line-width": "1.5",
		"--spark-shape":      "step",
		"--spark-fill":       "flat",
		"--spark-dot":        "none",
		"--spark-grid":       "lines",
		"--gauge-width":      "5",
		"--gauge-cap":        "butt",

		// Feature 220: the four tokens every theme declares; Console's keep its look.
		"--card-border":    pick("#d5d9df", "#282c33"),
		"--pill-tint":      "20%",
		"--gauge-shape":    "half",
		"--spark-dot-size": "8",
	}
	for _, card := range []string{"system", "updates", "uptime", "cpu", "load", "temperature", "memory", "disks", "network", "openhab", "ups"} {
		tokens["--accent-"+card] = text
	}
	return tokens
}

// blockProblems lists the tokens of block that differ from want and
// the keys it has too many or too few.
func blockProblems(name string, block, want map[string]string) []string {
	out := tokenDiffs(name, block, want)
	for _, d := range keySetDiff(block, want) {
		out = append(out, name+": "+d)
	}
	return out
}

// TestStyleCSS_ConsolePalette_AC2 guards Console's three palette blocks: one
// rule each, the values of consoleTokens, the same key set as Clear's, and
// identical explicit and OS dark blocks.
func TestStyleCSS_ConsolePalette_AC2(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	clearTokens, _ := blockTokens(rules, selLight)
	lightSel, darkSel, mediaSel := themeSelectors("console", false)
	light, nl := blockTokens(rules, lightSel)
	dark, nd := blockTokens(rules, darkSel)
	media, nm := blockTokens(rules, mediaSel)

	t.Run("AC2 each block is one rule", func(t *testing.T) {
		for sel, n := range map[string]int{lightSel: nl, darkSel: nd, mediaSel: nm} {
			if n != 1 {
				t.Errorf("style.css: %d rules for %s, want exactly 1", n, sel)
			}
		}
	})

	for _, b := range []struct {
		name string
		got  map[string]string
		dark bool
	}{{lightSel, light, false}, {darkSel, dark, true}, {mediaSel, media, true}} {
		t.Run("AC2 "+b.name+" holds the palette and exactly the tokens expected", func(t *testing.T) {
			for _, d := range blockProblems(b.name, b.got, consoleTokens(b.dark)) {
				t.Error(d)
			}
		})
		t.Run("AC2 "+b.name+" holds the key set of Clear's light block", func(t *testing.T) {
			for _, d := range keySetDiff(b.got, clearTokens) {
				t.Errorf("%s compared with Clear's light block: %s", b.name, d)
			}
		})
	}

	t.Run("AC2 both dark blocks are identical", func(t *testing.T) {
		for _, d := range mapDiffs(dark, media) {
			t.Errorf("Console dark blocks differ: %s", d)
		}
	})
}

// themeContrastFailures checks the AC11 pairs of one Console mode: text
// contrast of at least 4.5:1 for --text, --muted and the three inks against
// --card-bg, --text and --muted against --bg, and a graphic contrast of at
// least 3:1 for --ok, --warn and --crit against --card-bg.
func themeContrastFailures(mode string, tokens map[string]string) []string {
	var out []string
	check := func(fgName, bgName string, floor float64) {
		fg, errFg := hexRGB(tokens[fgName])
		bg, errBg := hexRGB(tokens[bgName])
		if errFg != nil || errBg != nil {
			out = append(out, fmt.Sprintf("%s: %s or %s is not a hex colour (%q, %q)", mode, fgName, bgName, tokens[fgName], tokens[bgName]))
			return
		}
		if r := contrastRatio(fg, bg); r < floor {
			out = append(out, fmt.Sprintf("%s: %s on %s = %.2f:1, want at least %.1f:1", mode, fgName, bgName, r, floor))
		}
	}
	for _, fg := range []string{"--text", "--muted", "--ok-ink", "--warn-ink", "--crit-ink"} {
		check(fg, "--card-bg", 4.5)
	}
	check("--text", "--bg", 4.5)
	check("--muted", "--bg", 4.5)
	for _, fg := range []string{"--ok", "--warn", "--crit"} {
		check(fg, "--card-bg", 3)
	}
	return out
}

// TestStyleCSS_ThemeContrast_AC11 guards the contrast of Console's tokens in
// both modes, read from the stylesheet's three blocks.
func TestStyleCSS_ThemeContrast_AC11(t *testing.T) {
	t.Run("AC11 a text pair below 4.5 and a fill below 3 are reported", func(t *testing.T) {
		tokens := consoleTokens(false)
		tokens["--muted"] = "#aaaaaa"
		tokens["--warn"] = "#ffee99"
		if got := themeContrastFailures("fixture", tokens); len(got) < 3 {
			t.Errorf("failures = %v, want --muted on --card-bg, --muted on --bg and --warn on --card-bg", got)
		}
	})

	rules := parseCSSRules(readAsset(t, "style.css"))
	lightSel, darkSel, mediaSel := themeSelectors("console", false)
	for _, m := range []struct{ name, selector string }{{"light", lightSel}, {"dark", darkSel}, {"OS dark", mediaSel}} {
		t.Run("AC11 Console "+m.name+" mode meets 4.5:1 for text and 3:1 for fills", func(t *testing.T) {
			block, _ := blockTokens(rules, m.selector)
			for _, f := range themeContrastFailures("Console "+m.name, block) {
				t.Error(f)
			}
		})
	}
}

// okInkRE matches a use of the green tokens other than the ok fill.
var okInkRE = regexp.MustCompile(`var\(\s*--ok(-ink)?\s*\)`)

// TestStyleCSS_ConsoleColourRule_AC3 guards Console's colour rule: a value in
// the ok level is drawn in --text, warn and crit keep their ink and base
// colours, and the only use of the green tokens is the Pi-hole status dot and
// the OK marker square (issue #224).
func TestStyleCSS_ConsoleColourRule_AC3(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC3 ok text is --text, the new-version column too", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{".metric-ok"}, "color", "var(--text)"},
			{[]string{".kv-val.metric-ok"}, "color", "var(--text)"},
			{[]string{".updates-table td.pkg-new"}, "color", "var(--text)"},
		}, true)
	})
	t.Run("AC3 the only green is the Pi-hole status dot and the OK marker square", func(t *testing.T) {
		checkOnlyPiholeGreen(t, rules)
	})
	t.Run("AC3 the Pi-hole dot is a 6 px square, green when up to date and amber when an update exists", func(t *testing.T) {
		checkWants(t, rules, consoleScope, []cssWant{
			{[]string{"#pihole-status::before"}, "width", "6px"},
			{[]string{"#pihole-status::before"}, "height", "6px"},
			{[]string{"#pihole-status::before"}, "content", "re:^(\"\"|''|\" \")$"},
			{[]string{"#pihole-status.metric-ok::before", ".metric-ok#pihole-status::before"}, "background", "var(--ok)"},
			{[]string{"#pihole-status.metric-warn::before", ".metric-warn#pihole-status::before"}, "background", "var(--warn)"},
		}, true)
	})
	t.Run("AC3 warn and crit text keep their ink colour", func(t *testing.T) {
		for _, r := range scopedRules(rules, consoleScope) {
			checkLevelInk(t, r)
		}
	})
	t.Run("AC3 the green check reports a green text rule", func(t *testing.T) {
		fixture := parseCSSRules(consoleScope + " .metric-ok { color: var(--ok-ink); }")
		if got := greenOutsideDot(fixture); len(got) != 1 {
			t.Errorf("greenOutsideDot(fixture) = %v, want the one rule", got)
		}
	})
	t.Run("AC3 the green check allows the marker square and reports green on another badge selector", func(t *testing.T) {
		allowed := parseCSSRules(consoleScope + " .alert-badge.metric-ok::before { background: var(--ok); }")
		if got := greenOutsideDot(allowed); len(got) != 0 {
			t.Errorf("greenOutsideDot(marker square) = %v, want none", got)
		}
		for _, css := range []string{
			consoleScope + " .alert-badge::before { background: var(--ok); }",
			consoleScope + " .alert-badge.metric-ok { color: var(--ok); }",
		} {
			if got := greenOutsideDot(parseCSSRules(css)); len(got) != 1 {
				t.Errorf("greenOutsideDot(%q) = %v, want the one rule", css, got)
			}
		}
	})
}

// markerSquareSelector is the selector tail of the OK marker's square.
const markerSquareSelector = ".alert-badge.metric-ok::before"

// greenOutsideDot returns the Console declarations that use --ok or --ok-ink outside the Pi-hole dot
// and the OK marker square.
func greenOutsideDot(rules []cssRule) []string {
	var out []string
	for _, r := range scopedRules(rules, consoleScope) {
		dot := true
		for _, s := range r.selectors {
			dot = dot && (strings.Contains(s, "#pihole-status") || strings.HasSuffix(strings.TrimSpace(s), markerSquareSelector))
		}
		for _, d := range r.decls {
			if !dot && okInkRE.MatchString(d.value) {
				out = append(out, fmt.Sprintf("%s { %s: %s }", strings.Join(r.selectors, ", "), d.prop, d.value))
			}
		}
	}
	return out
}

// checkOnlyPiholeGreen reports every Console use of the green tokens outside the Pi-hole dot and the OK marker square.
func checkOnlyPiholeGreen(t *testing.T, rules []cssRule) {
	t.Helper()
	if len(scopedRules(rules, consoleScope)) == 0 {
		t.Fatal("style.css: no Console-scoped rule")
	}
	for _, f := range greenOutsideDot(rules) {
		t.Errorf("style.css: %s: Console draws green only as the Pi-hole status dot and the OK marker square", f)
	}
}

// checkLevelInk checks that a Console rule colours warn and crit text in their ink token only.
func checkLevelInk(t *testing.T, r cssRule) {
	t.Helper()
	for _, s := range r.selectors {
		for _, level := range []string{"warn", "crit"} {
			if !strings.Contains(s, ".metric-"+level) || strings.Contains(s, "::before") || strings.Contains(s, "bar-fill") {
				continue
			}
			for _, d := range r.decls {
				if d.prop == "color" && d.value != "var(--"+level+"-ink)" {
					t.Errorf("style.css: %s { color: %s }, want var(--%s-ink)", s, d.value, level)
				}
			}
		}
	}
}

// TestStyleCSS_ConsoleRulesScoped_AC12 guards that Console changes only
// Console: every selector of a Console rule is under the scope, no Console rule
// uses !important or changes the gauge value box the chord check reads, and the
// one unscoped addition is Clear's unit gap; Clear's own values stay.
func TestStyleCSS_ConsoleRulesScoped_AC12(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC12 Console rules exist and every selector of one is scoped", func(t *testing.T) {
		if len(scopedRules(rules, consoleScope)) == 0 {
			t.Fatal("style.css: no Console-scoped rule")
		}
		for _, p := range unscopedMix(rules, consoleScope) {
			t.Error(p)
		}
	})
	t.Run("AC12 the mixed-selector check reports a rule", func(t *testing.T) {
		fixture := parseCSSRules(consoleScope + " .a, .b { color: var(--text); }")
		if got := unscopedMix(fixture, consoleScope); len(got) != 1 {
			t.Errorf("unscopedMix(fixture, consoleScope) = %v, want one problem", got)
		}
	})
	t.Run("AC12 no !important and no change of the gauge value box or canvas height", func(t *testing.T) {
		for _, p := range scopedBoxProblems(rules, consoleScope, true) {
			t.Error(p)
		}
	})
	t.Run("AC12 the only unscoped unit rule is the gap", func(t *testing.T) {
		checkClearUnitRule(t, rules)
	})
	t.Run("AC12 the unit check takes a prefix-scoped Console rule as scoped and reports an unscoped one", func(t *testing.T) {
		decls := []cssDecl{{"font-size", "0.6em"}}
		if got := unitRuleProblems(consoleScope+" .metric-unit", decls); len(got) != 0 {
			t.Errorf("unitRuleProblems(%s .metric-unit) = %v, want none (scoped to Console and its variants)", consoleScope, got)
		}
		if got := unitRuleProblems(".metric-unit", decls); len(got) != 1 {
			t.Errorf("unitRuleProblems(.metric-unit) = %v, want one problem", got)
		}
	})
	t.Run("AC12 Clear keeps its look", func(t *testing.T) {
		checkWantsUnscoped(t, rules)
	})
}

// unscopedMix reports each rule that lists a selector under scope together with another one.
func unscopedMix(rules []cssRule, scope string) []string {
	var out []string
	for _, r := range scopedRules(rules, scope) {
		for _, s := range r.selectors {
			if !strings.HasPrefix(s, scope) {
				out = append(out, fmt.Sprintf("style.css: the rule for %q lists the unscoped selector %q", strings.Join(r.selectors, ", "), s))
			}
		}
	}
	return out
}

// scopedBoxProblems reports !important in the rules under scope and, when boxLocked, changes of the gauge value box.
func scopedBoxProblems(rules []cssRule, scope string, boxLocked bool) []string {
	var out []string
	boxProps := map[string]bool{"font-size": true, "bottom": true, "line-height": true, "height": true}
	for _, r := range scopedRules(rules, scope) {
		gauge := false
		for _, s := range r.selectors {
			gauge = gauge || strings.Contains(s, ".gauge-value") || strings.Contains(s, ".gauge canvas") || strings.Contains(s, ".gauge-dial")
		}
		for _, d := range r.decls {
			if strings.Contains(d.value, "!important") {
				out = append(out, fmt.Sprintf("style.css: %s { %s: %s } uses !important", strings.Join(r.selectors, ", "), d.prop, d.value))
			}
			if boxLocked && gauge && boxProps[d.prop] {
				out = append(out, fmt.Sprintf("style.css: %s { %s: %s } changes the gauge box the chord check does not see", strings.Join(r.selectors, ", "), d.prop, d.value))
			}
		}
	}
	return out
}

// checkClearUnitRule checks that no unscoped rule styles the unit besides the gap.
func checkClearUnitRule(t *testing.T, rules []cssRule) {
	t.Helper()
	if !hasUnscopedSelector(rules, ".metric-unit::before") {
		t.Error("style.css: expected the unscoped rule .metric-unit::before { content: \" \"; }")
	}
	for _, r := range rules {
		for _, s := range r.selectors {
			for _, p := range unitRuleProblems(s, r.decls) {
				t.Error(p)
			}
		}
	}
}

// unitRuleProblems reports the declarations of an unscoped rule (not under any theme scope) for a unit selector other than the gap.
func unitRuleProblems(selector string, decls []cssDecl) []string {
	if !strings.Contains(selector, ".metric-unit") || strings.HasPrefix(selector, `:root[data-style`) {
		return nil
	}
	var out []string
	for _, d := range decls {
		if selector != ".metric-unit::before" || d.prop != "content" {
			out = append(out, fmt.Sprintf("style.css: %s { %s: %s }: Clear's unit takes size, weight and colour from the value", selector, d.prop, d.value))
		}
	}
	return out
}

// hasUnscopedSelector reports whether a rule lists selector.
func hasUnscopedSelector(rules []cssRule, selector string) bool {
	for _, r := range rules {
		if r.has(selector) {
			return true
		}
	}
	return false
}

// checkWantsUnscoped pins values of Clear's look that a Console rule written without its scope would change.
func checkWantsUnscoped(t *testing.T, rules []cssRule) {
	t.Helper()
	want := []struct{ selector, prop, value string }{
		{"body", "font-family", `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`},
		{".metric-value", "font-size", "30px"},
		{".metric-value", "font-weight", "700"},
		{".metric-value", "letter-spacing", "-0.02em"},
		{".metric-ok", "color", "var(--ok-ink)"},
		{".kv-val.metric-ok", "color", "var(--ok-ink)"},
		{".updates-table td.pkg-new", "color", "var(--ok-ink)"},
		{".bar-track", "border-radius", "999px"},
		{".bar-track", "height", "8px"},
		{".bar-fill", "background", "var(--ok)"},
		{".card h2", "color", "var(--muted)"},
		{".card h2", "margin", "0 0 0.75rem"},
		{".card-icon", "color", "var(--card-accent)"},
		{".kv-val", "font-weight", "600"},
		{".kv-row", "border-bottom", "1px solid var(--border)"},
		{".sparkline", "height", "52px"},
		{".logo-tile", "display", "inline-flex"},
		{".gauge .gauge-value", "font-weight", "700"},
	}
	for _, w := range want {
		if got := declsFor(rules, w.selector)[w.prop]; normCSS(got) != normCSS(w.value) {
			t.Errorf("style.css: %s { %s } = %q, want Clear's %q", w.selector, w.prop, got, w.value)
		}
	}
}

// berryTokens returns Berry's palette blocks of feature 220 for the light or
// the dark mode: issue 220 section 1 and the tokens the plan fixes. The two
// departures from section 1 are the light --ok-ink `#166534` (decision 0045:
// `#15803d` gives the Pi-hole pill 3.79:1) and the dark --shadow
// `0 0 0 transparent` instead of `none` (spec Q2: `none` inside the hover
// box-shadow list of the header buttons would invalidate the declaration). Every
// per-card accent equals the mode's --accent, --ok-fill equals --ok and
// --dialog-shadow the mode's --shadow.
func berryTokens(dark bool) map[string]string {
	pick := func(light, dk string) string {
		if dark {
			return dk
		}
		return light
	}
	accent, ok, shadow := pick("#c2255c", "#f06595"), pick("#16a34a", "#22c55e"),
		pick("0 1px 2px rgba(40, 20, 50, 0.05), 0 10px 28px rgba(40, 20, 50, 0.07)", "0 0 0 transparent")
	tokens := map[string]string{
		"--bg":          pick("#f4f1f4", "#131116"),
		"--card-bg":     pick("#ffffff", "#1d1a21"),
		"--card-border": pick("transparent", "#2c2832"),
		"--text":        pick("#1d1921", "#f0ebf3"),
		"--muted":       pick("#665f6d", "#a8a0b0"),
		"--border":      pick("#eee9ef", "#2e2a33"),
		"--track":       pick("#ece6ed", "#342f3a"),
		"--accent":      accent,
		"--on-accent":   pick("#ffffff", "#2a0a17"),
		"--ok":          ok,
		"--ok-ink":      pick("#166534", "#4ade80"),
		"--warn":        pick("#d97706", "#f59e0b"),
		"--warn-ink":    pick("#92400e", "#fbbf24"),
		"--crit":        pick("#dc2626", "#ef4444"),
		"--crit-ink":    pick("#b91c1c", "#f87171"),
		"--shadow":      shadow,

		"--chip-tint":             pick("11%", "15%"),
		"--pill-tint":             pick("16%", "18%"),
		"--btn-tint":              pick("8%", "14%"),
		"--btn-border-tint":       pick("30%", "35%"),
		"--spark-fill-alpha":      pick("0.26", "0.30"),
		"--card-spark-fill-alpha": pick("0.26", "0.30"),
		"--strip-tint":            "0%", // feature 304: read by Console Color only
		"--track-tint":            "0%",

		"--dialog-shadow":  shadow,
		"--backdrop":       "rgba(0, 0, 0, 0.5)",
		"--radius-card":    "22px",
		"--radius-control": "18px",
		"--radius-button":  "999px",
		"--radius-chip":    "50%",
		"--card-padding":   "10px 22px 22px",
		"--gap":            "20px",

		"--ok-fill":          ok,
		"--spark-line-width": "2.5",
		"--spark-shape":      "line",
		"--spark-fill":       "fade",
		"--spark-dot":        "ring",
		"--spark-grid":       "none",
		"--spark-dot-size":   "10",
		"--gauge-width":      "9",
		"--gauge-cap":        "round",
		"--gauge-shape":      "ring",
	}
	for _, card := range []string{"system", "updates", "uptime", "cpu", "load", "temperature", "memory", "disks", "network", "openhab", "ups"} {
		tokens["--accent-"+card] = accent
	}
	return tokens
}

// TestStyleCSS_BerryPalette_AC2 guards Berry's three palette blocks: one rule
// each, the values of berryTokens with exactly that key set, the same key set
// as Clear's light block, every per-card accent equal to --accent, --ok-fill
// equal to --ok and identical explicit and OS dark blocks.
func TestStyleCSS_BerryPalette_AC2(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	clearTokens, _ := blockTokens(rules, selLight)
	lightSel, darkSel, mediaSel := themeSelectors("berry", false)
	light, nl := blockTokens(rules, lightSel)
	dark, nd := blockTokens(rules, darkSel)
	media, nm := blockTokens(rules, mediaSel)

	t.Run("AC2 each block is one rule", func(t *testing.T) {
		for sel, n := range map[string]int{lightSel: nl, darkSel: nd, mediaSel: nm} {
			if n != 1 {
				t.Errorf("style.css: %d rules for %s, want exactly 1", n, sel)
			}
		}
	})
	for _, b := range []struct {
		name string
		got  map[string]string
		dark bool
	}{{lightSel, light, false}, {darkSel, dark, true}, {mediaSel, media, true}} {
		t.Run("AC2 "+b.name+" holds the palette, the key set of Clear's light block and the derived tokens", func(t *testing.T) {
			checkBerryBlock(t, b.name, b.got, berryTokens(b.dark), clearTokens)
		})
	}
	t.Run("AC2 both dark blocks are identical", func(t *testing.T) {
		for _, d := range mapDiffs(dark, media) {
			t.Errorf("Berry dark blocks differ: %s", d)
		}
	})
	t.Run("AC2 the two departures from the issue are kept: light ok ink and dark shadow", func(t *testing.T) {
		checkBerryDepartures(t, map[string]map[string]string{lightSel: light, darkSel: dark, mediaSel: media})
	})
	t.Run("AC2 the derived-token check reports a card with its own colour and an ok fill that differs", func(t *testing.T) {
		fixture := berryTokens(false)
		fixture["--accent-cpu"] = "#7c3aed"
		fixture["--ok-fill"] = "#000000"
		if got := berryDerivedProblems("fixture", fixture); len(got) != 2 {
			t.Errorf("berryDerivedProblems(fixture) = %v, want 2 problems", got)
		}
	})
}

// checkBerryDepartures checks the light --ok-ink of decision 0045 and the dark --shadow of spec Q2 in Berry's blocks, keyed by selector.
func checkBerryDepartures(t *testing.T, blocks map[string]map[string]string) {
	t.Helper()
	for sel, block := range blocks {
		want, token := "0 0 0 transparent", "--shadow"
		if !strings.Contains(sel, "[data-theme") && !strings.Contains(sel, ":not(") {
			want, token = "#166534", "--ok-ink"
		}
		if got := block[token]; normCSS(got) != normCSS(want) {
			t.Errorf("%s %s = %q, want %q (decision 0045, spec Q2)", sel, token, got, want)
		}
	}
}

// checkBerryBlock checks one Berry block against its expected tokens, Clear's key set and the derived tokens.
func checkBerryBlock(t *testing.T, name string, got, want, clearTokens map[string]string) {
	t.Helper()
	for _, d := range blockProblems(name, got, want) {
		t.Error(d)
	}
	for _, d := range keySetDiff(got, clearTokens) {
		t.Errorf("%s compared with Clear's light block: %s", name, d)
	}
	for _, p := range berryDerivedProblems(name, got) {
		t.Error(p)
	}
}

// berryDerivedProblems reports each --accent-<card> that is not the block's
// --accent and an --ok-fill that is not the block's --ok.
func berryDerivedProblems(name string, block map[string]string) []string {
	var out []string
	for _, k := range sortedKeys(block) {
		if strings.HasPrefix(k, "--accent-") && block[k] != block["--accent"] {
			out = append(out, fmt.Sprintf("%s: %s = %q, want the block's --accent %q", name, k, block[k], block["--accent"]))
		}
	}
	if block["--ok-fill"] != block["--ok"] {
		out = append(out, fmt.Sprintf("%s: --ok-fill = %q, want the block's --ok %q", name, block["--ok-fill"], block["--ok"]))
	}
	return out
}

// sharedTokenProblems reports the four tokens of feature 220 in one palette
// block of Clear or Console that deviate from the values keeping their look.
func sharedTokenProblems(name string, block map[string]string) []string {
	var out []string
	if block["--card-border"] == "" || block["--card-border"] != block["--border"] {
		out = append(out, fmt.Sprintf("%s: --card-border = %q, want the block's --border %q", name, block["--card-border"], block["--border"]))
	}
	for prop, want := range map[string]string{"--pill-tint": "20%", "--gauge-shape": "half", "--spark-dot-size": "8"} {
		if normCSS(block[prop]) != normCSS(want) {
			out = append(out, fmt.Sprintf("%s: %s = %q, want %q", name, prop, block[prop], want))
		}
	}
	return out
}

// TestStyleCSS_SharedNewTokens_AC2 guards the four tokens every palette block
// gains: Clear's and Console's six blocks keep their look through them
// (--card-border their --border, --pill-tint 20 %, --gauge-shape half,
// --spark-dot-size 8), and DRAWING_FALLBACKS holds the last two with Clear's
// value.
func TestStyleCSS_SharedNewTokens_AC2(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	for _, id := range []string{"clear", "console"} {
		light, dark, media := themeSelectors(id, id == "clear")
		for _, sel := range []string{light, dark, media} {
			t.Run("AC2 "+id+" block "+sel+" holds the four tokens that keep its look", func(t *testing.T) {
				block, _ := blockTokens(rules, sel)
				for _, p := range sharedTokenProblems(sel, block) {
					t.Error(p)
				}
			})
		}
	}

	t.Run("AC2 DRAWING_FALLBACKS holds the ring word and the dot size with Clear's values", func(t *testing.T) {
		fallbacks := parseDrawingFallbacks(readAsset(t, "theme-init.js"))
		for prop, want := range map[string]string{"--gauge-shape": "half", "--spark-dot-size": "8"} {
			if fallbacks[prop] != want {
				t.Errorf("DRAWING_FALLBACKS[%s] = %q, want %q", prop, fallbacks[prop], want)
			}
		}
	})

	t.Run("AC2 the check reports a missing token, a card border that is not the border and a wrong word", func(t *testing.T) {
		fixture := map[string]string{"--border": "#111", "--card-border": "#222", "--pill-tint": "20%", "--gauge-shape": "ring"}
		if got := sharedTokenProblems("fixture", fixture); len(got) != 3 {
			t.Errorf("sharedTokenProblems(fixture) = %v, want 3 problems (card border, gauge shape, dot size)", got)
		}
	})
}

// tokenRGB parses the hex colour of a token.
func tokenRGB(tokens map[string]string, name string) ([3]float64, error) {
	rgb, err := hexRGB(tokens[name])
	if err != nil {
		return rgb, fmt.Errorf("%s: %w", name, err)
	}
	return rgb, nil
}

// ratioProblem returns a message when fg on bg is below floor.
func ratioProblem(mode, fgName string, fg [3]float64, bgName string, bg [3]float64, floor float64) []string {
	if r := contrastRatio(fg, bg); r < floor {
		return []string{fmt.Sprintf("%s: %s on %s = %.2f:1, want at least %.1f:1", mode, fgName, bgName, r, floor)}
	}
	return nil
}

// berryContrastFailures checks the pairs of feature 220 in one Berry mode: the
// shared pairs of themeContrastFailures, --accent on --card-bg and --bg and
// --on-accent on --accent at 4.5:1, each status ink on its own pill tint
// (--pill-tint of the base colour) over --card-bg and over --bg and on its
// banner tint (14 %) over --bg at 4.5:1.
func berryContrastFailures(mode string, tokens map[string]string) []string {
	out := themeContrastFailures(mode, tokens)
	card, errCard := tokenRGB(tokens, "--card-bg")
	page, errPage := tokenRGB(tokens, "--bg")
	accent, errAccent := tokenRGB(tokens, "--accent")
	onAccent, errOn := tokenRGB(tokens, "--on-accent")
	tint, errTint := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(tokens["--pill-tint"]), "%"), 64)
	for _, err := range []error{errCard, errPage, errAccent, errOn} {
		if err != nil {
			return append(out, mode+": "+err.Error())
		}
	}
	if errTint != nil {
		return append(out, fmt.Sprintf("%s: --pill-tint = %q is not a percentage", mode, tokens["--pill-tint"]))
	}
	out = append(out, ratioProblem(mode, "--accent", accent, "--card-bg", card, 4.5)...)
	out = append(out, ratioProblem(mode, "--accent", accent, "--bg", page, 4.5)...)
	out = append(out, ratioProblem(mode, "--on-accent", onAccent, "--accent", accent, 4.5)...)
	for _, level := range []string{"ok", "warn", "crit"} {
		out = append(out, levelTintFailures(mode, tokens, level, card, page, tint)...)
	}
	return out
}

// levelTintFailures checks one status ink on its pill tint over --card-bg and --bg and on its banner tint over --bg.
func levelTintFailures(mode string, tokens map[string]string, level string, card, page [3]float64, tint float64) []string {
	base, errBase := tokenRGB(tokens, "--"+level)
	ink, errInk := tokenRGB(tokens, "--"+level+"-ink")
	if errBase != nil || errInk != nil {
		return []string{fmt.Sprintf("%s: --%s or --%s-ink is not a hex colour (%q, %q)", mode, level, level, tokens["--"+level], tokens["--"+level+"-ink"])}
	}
	name := "--" + level + "-ink"
	var out []string
	out = append(out, ratioProblem(mode, name, ink, fmt.Sprintf("--%s at %.0f%% over --card-bg", level, tint), mixRGB(base, card, tint/100), 4.5)...)
	out = append(out, ratioProblem(mode, name, ink, fmt.Sprintf("--%s at %.0f%% over --bg", level, tint), mixRGB(base, page, tint/100), 4.5)...)
	out = append(out, ratioProblem(mode, name, ink, fmt.Sprintf("--%s banner tint 14%% over --bg", level), mixRGB(base, page, 0.14), 4.5)...)
	return out
}

// TestStyleCSS_BerryContrast_AC11 guards the contrast of Berry's tokens in
// both modes, computed from the stylesheet's three blocks: text at 4.5:1 (the
// accent on both surfaces, the on-accent label, every ink on its pill tint and
// banner tint), fills and arcs at 3:1.
func TestStyleCSS_BerryContrast_AC11(t *testing.T) {
	t.Run("AC11 the issue's palette with the light ok ink #166534 passes in both modes", func(t *testing.T) {
		for _, dark := range []bool{false, true} {
			if got := berryContrastFailures(fmt.Sprintf("dark=%v", dark), berryTokens(dark)); len(got) != 0 {
				t.Errorf("berryContrastFailures(berryTokens(%v)) = %v, want none", dark, got)
			}
		}
	})
	t.Run("AC11 the issue's light ok ink #15803d fails on the Pi-hole pill tint over --bg", func(t *testing.T) {
		fixture := berryTokens(false)
		fixture["--ok-ink"] = "#15803d"
		got := strings.Join(berryContrastFailures("fixture", fixture), "\n")
		if !strings.Contains(got, "--ok-ink on --ok at 16% over --bg = 3.79:1") {
			t.Errorf("berryContrastFailures(#15803d) = %q, want the 3.79:1 pill pair over --bg reported", got)
		}
	})
	t.Run("AC11 a pair below the floor is reported for the accent, the label and the banner", func(t *testing.T) {
		fixture := berryTokens(false)
		fixture["--accent"] = "#f06595"
		fixture["--warn-ink"] = "#d97706"
		got := strings.Join(berryContrastFailures("fixture", fixture), "\n")
		for _, want := range []string{"--accent on --card-bg", "--accent on --bg", "--on-accent on --accent", "banner tint 14% over --bg"} {
			if !strings.Contains(got, want) {
				t.Errorf("berryContrastFailures(fixture) = %q, want a report of %q", got, want)
			}
		}
	})

	rules := parseCSSRules(readAsset(t, "style.css"))
	lightSel, darkSel, mediaSel := themeSelectors("berry", false)
	for _, m := range []struct{ name, selector string }{{"light", lightSel}, {"dark", darkSel}, {"OS dark", mediaSel}} {
		t.Run("AC11 Berry "+m.name+" mode meets 4.5:1 for text and pills and 3:1 for fills", func(t *testing.T) {
			checkBerryModeContrast(t, rules, m.name, m.selector)
		})
	}
}

// checkBerryModeContrast reports every contrast failure of the Berry block with selector.
func checkBerryModeContrast(t *testing.T, rules []cssRule, name, selector string) {
	t.Helper()
	block, n := blockTokens(rules, selector)
	if n != 1 {
		t.Fatalf("style.css: %d rules for %s, want exactly 1", n, selector)
	}
	for _, f := range berryContrastFailures("Berry "+name, block) {
		t.Error(f)
	}
}

// statusSelectorRE matches the selectors AC4 reserves for the status colours.
var statusSelectorRE = regexp.MustCompile(`\.metric-|\.bar-fill|\.bar-pct`)

// accentRE matches a use of --accent or a per-card accent token.
var accentRE = regexp.MustCompile(`var\(\s*--accent`)

// accentOnStatusProblems reports each rule under scope that gives a value, bar
// fill, bar percentage or gauge arc selector a colour or background taken from
// the accent.
func accentOnStatusProblems(rules []cssRule, scope string) []string {
	var out []string
	colourProps := map[string]bool{"color": true, "background": true, "background-color": true, "border-color": true, "fill": true, "stroke": true}
	for _, r := range scopedRules(rules, scope) {
		for _, s := range r.selectors {
			if !statusSelectorRE.MatchString(s) {
				continue
			}
			for _, d := range r.decls {
				if colourProps[d.prop] && accentRE.MatchString(d.value) {
					out = append(out, fmt.Sprintf("style.css: %s { %s: %s }: the accent is never the colour of a value, a fill or an arc", s, d.prop, d.value))
				}
			}
		}
	}
	return out
}

// TestStyleCSS_BerryStatusColours_AC4 guards that Berry colours levels as Clear
// does: its --ok-fill (the ok arc and bar fill) is its --ok in every block, and
// no Berry rule colours a value, a bar fill or a percentage with the accent.
// The arcs read --ok-fill, --warn and --crit (TestGaugeJS_OkFill_AC3).
func TestStyleCSS_BerryStatusColours_AC4(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC4 --ok-fill is --ok in each of Berry's blocks, and none of its status tokens is the accent", func(t *testing.T) {
		light, dark, media := themeSelectors("berry", false)
		for _, sel := range []string{light, dark, media} {
			checkBerryStatusBlock(t, rules, sel)
		}
	})
	t.Run("AC4 no Berry rule colours a value, a fill or a percentage with the accent", func(t *testing.T) {
		for _, p := range accentOnStatusProblems(rules, berryScope) {
			t.Error(p)
		}
	})
	t.Run("AC4 the scan reports a Berry value, fill and percentage coloured by the accent", func(t *testing.T) {
		fixture := parseCSSRules(berryScope + " .metric-value { color: var(--accent); }\n" +
			berryScope + " .bar-fill { background: var(--accent-cpu); }\n" +
			berryScope + " .bar-pct { color: var(--accent); }\n" +
			berryScope + " .card-icon { color: var(--accent); }")
		if got := accentOnStatusProblems(fixture, berryScope); len(got) != 3 {
			t.Errorf("accentOnStatusProblems(fixture) = %v, want 3 problems (not the icon chip)", got)
		}
	})
}

// checkBerryStatusBlock checks that one Berry block keeps --ok-fill equal to --ok and the status colours apart from --accent.
func checkBerryStatusBlock(t *testing.T, rules []cssRule, sel string) {
	t.Helper()
	block, n := blockTokens(rules, sel)
	if n != 1 {
		t.Errorf("style.css: %d rules for %s, want exactly 1", n, sel)
	}
	if block["--ok-fill"] == "" || block["--ok-fill"] != block["--ok"] {
		t.Errorf("%s: --ok-fill = %q, want --ok %q", sel, block["--ok-fill"], block["--ok"])
	}
	for _, level := range []string{"--ok", "--warn", "--crit"} {
		if block[level] == "" || block[level] == block["--accent"] {
			t.Errorf("%s: %s = %q, want a status colour distinct from --accent %q", sel, level, block[level], block["--accent"])
		}
	}
}

// checkUnscopedTokenReads pins the unscoped rules that read the two
// mode-dependent tokens of feature 220 (decision 0038, option 6): the border of
// the cards, the header buttons and the dialogs, and the badge tints.
func checkUnscopedTokenReads(t *testing.T, rules []cssRule) {
	t.Helper()
	for _, sel := range []string{".card", ".theme-toggle", ".layout-toggle", "dialog.modal[open]"} {
		if got, want := declsFor(rules, sel)["border"], "1px solid var(--card-border)"; normCSS(got) != normCSS(want) {
			t.Errorf("style.css: %s { border } = %q, want %q (a token every theme declares)", sel, got, want)
		}
	}
	if got, want := declsFor(rules, ".card")["box-shadow"], "var(--shadow)"; got != want {
		t.Errorf("style.css: .card { box-shadow } = %q, want %q", got, want)
	}
	for sel, level := range map[string]string{".stale-badge": "warn", ".alert-badge.metric-warn": "warn", ".alert-badge.metric-crit": "crit"} {
		want := "color-mix(in srgb, var(--" + level + ") var(--pill-tint), transparent)"
		if got := declsFor(rules, sel)["background"]; normCSS(got) != normCSS(want) {
			t.Errorf("style.css: %s { background } = %q, want %q", sel, got, want)
		}
	}
}

// TestStyleCSS_BerryRulesScoped_AC12 guards that Berry changes only Berry:
// every selector of a Berry rule is under its scope, no Berry rule uses
// !important, Clear's own values stay (the pins of checkWantsUnscoped) and the
// unscoped rules read the border and pill-tint tokens instead of a literal, so
// Clear and Console look as before.
func TestStyleCSS_BerryRulesScoped_AC12(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC12 Berry rules exist and every selector of one is scoped", func(t *testing.T) {
		if len(scopedRules(rules, berryScope)) == 0 {
			t.Fatal("style.css: no Berry-scoped rule")
		}
		for _, p := range unscopedMix(rules, berryScope) {
			t.Error(p)
		}
	})
	t.Run("AC12 the mixed-selector check reports a Berry rule listing an unscoped selector", func(t *testing.T) {
		fixture := parseCSSRules(berryScope + " .a, .b { color: var(--text); }")
		if got := unscopedMix(fixture, berryScope); len(got) != 1 {
			t.Errorf("unscopedMix(fixture, berryScope) = %v, want one problem", got)
		}
	})
	t.Run("AC12 no Berry rule uses !important", func(t *testing.T) {
		for _, p := range scopedBoxProblems(rules, berryScope, false) {
			t.Error(p)
		}
		fixture := parseCSSRules(berryScope + " .a { color: red !important; }")
		if got := scopedBoxProblems(fixture, berryScope, false); len(got) != 1 {
			t.Errorf("scopedBoxProblems(fixture) = %v, want one problem", got)
		}
	})
	t.Run("AC12 Clear keeps its look and the only unscoped unit rule is the gap", func(t *testing.T) {
		checkWantsUnscoped(t, rules)
		checkClearUnitRule(t, rules)
	})
	t.Run("AC12 the unscoped rules read the card border and pill tint tokens", func(t *testing.T) {
		checkUnscopedTokenReads(t, rules)
	})
	t.Run("AC12 no Console rule lists a Berry selector", func(t *testing.T) {
		for _, p := range consoleBerryMix(rules) {
			t.Error(p)
		}
	})
}

// consoleBerryMix reports each Console rule that lists a Berry selector.
func consoleBerryMix(rules []cssRule) []string {
	var out []string
	for _, r := range scopedRules(rules, consoleScope) {
		for _, s := range r.selectors {
			if strings.Contains(s, berryScope) {
				out = append(out, fmt.Sprintf("style.css: the Console rule %q lists the Berry selector %q", strings.Join(r.selectors, ", "), s))
			}
		}
	}
	return out
}

// berryCards are the eleven per-card accent tokens (--accent-<card>) of the palette blocks.
var berryCards = []string{"system", "updates", "uptime", "cpu", "load", "temperature", "memory", "disks", "network", "openhab", "ups"}

// berryNamedAccentRules returns the Berry rules (as selector text) that read a
// per-card accent token (var(--accent-<card>)): Berry has one accent, so its
// rules read --accent or --card-accent only.
func berryNamedAccentRules(rules []cssRule) []string {
	var out []string
	for _, r := range scopedRules(rules, berryScope) {
		for _, d := range r.decls {
			if strings.Contains(d.value, "var(--accent-") {
				out = append(out, strings.Join(r.selectors, ", ")+" { "+d.prop+" }")
			}
		}
	}
	return out
}

// TestStyleCSS_BerryAccent_AC3 guards Berry's single accent: every
// --accent-<card> token of its three blocks equals the block's --accent, the 32 px
// chip keeps var(--card-accent), the logo, the Updates button, the primary
// dialog buttons and the footer link take var(--accent), and no Berry rule
// names an --accent-<card> token.
func TestStyleCSS_BerryAccent_AC3(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC3 every card accent token of Berry's blocks equals --accent", func(t *testing.T) {
		light, dark, media := themeSelectors("berry", false)
		for _, sel := range []string{light, dark, media} {
			checkAccentBlock(t, rules, sel)
		}
	})
	t.Run("AC3 the chip keeps the card accent and the accent surfaces take --accent", func(t *testing.T) {
		checkWants(t, rules, berryScope, []cssWant{
			{[]string{".card-icon"}, "color", "var(--card-accent)"},
			{[]string{".logo-tile"}, "background", "var(--accent)"},
			{[]string{".updates-button"}, "background", "var(--accent)"},
			{[]string{".apikey-submit"}, "background", "var(--accent)"},
			{[]string{"footer a"}, "color", "var(--accent)"},
		}, false)
	})
	t.Run("AC3 the active range button keeps its accent under Berry's secondary-button rule", func(t *testing.T) {
		// A Berry rule for .range-button (specificity 0,3,0) beats Clear's
		// .range-button.active (0,2,0), so Berry must restate the active pill.
		checkWants(t, rules, berryScope, []cssWant{
			{[]string{".range-button.active"}, "background", "var(--accent)"},
			{[]string{".range-button.active"}, "color", "var(--on-accent)"},
		}, true)
	})
	t.Run("AC3 no Berry rule names a per-card accent token", func(t *testing.T) {
		checkNoNamedAccent(t, rules)
	})
	t.Run("AC3 the checker reports a per-card accent read", func(t *testing.T) {
		fixture := parseCSSRules(berryScope + " .a { color: var(--accent-cpu); }\n" + berryScope + " .b { color: var(--accent); }")
		if got := berryNamedAccentRules(fixture); len(got) != 1 {
			t.Errorf("berryNamedAccentRules(fixture) = %v, want one problem", got)
		}
	})
}

func checkAccentBlock(t *testing.T, rules []cssRule, sel string) {
	t.Helper()
	block, found := blockTokens(rules, sel)
	if found == 0 {
		t.Errorf("style.css: no block %s", sel)
		return
	}
	for _, card := range berryCards {
		if got, want := block["--accent-"+card], block["--accent"]; want == "" || normCSS(got) != normCSS(want) {
			t.Errorf("style.css: %s { --accent-%s } = %q, want --accent %q", sel, card, got, want)
		}
	}
}

func checkNoNamedAccent(t *testing.T, rules []cssRule) {
	t.Helper()
	if len(scopedRules(rules, berryScope)) == 0 {
		t.Fatal("style.css: no Berry rule")
	}
	for _, p := range berryNamedAccentRules(rules) {
		t.Errorf("style.css: %s reads an --accent-<card> token, want --accent or --card-accent", p)
	}
}

// consoleColorAccents are the per-card accent tokens of issue #304 section 2
// (light, dark): blue, sky, cyan and teal only.
var consoleColorAccents = map[string][2]string{
	"--accent-system":      {"#2563eb", "#60a5fa"},
	"--accent-updates":     {"#0284c7", "#38bdf8"},
	"--accent-uptime":      {"#0d9488", "#2dd4bf"},
	"--accent-cpu":         {"#0891b2", "#22d3ee"},
	"--accent-load":        {"#2563eb", "#60a5fa"},
	"--accent-temperature": {"#0d9488", "#2dd4bf"},
	"--accent-memory":      {"#2563eb", "#60a5fa"},
	"--accent-disks":       {"#0d9488", "#2dd4bf"},
	"--accent-network":     {"#0284c7", "#38bdf8"},
	"--accent-openhab":     {"#0891b2", "#22d3ee"},
	"--accent-ups":         {"#0284c7", "#38bdf8"},
}

// consoleColorOverrides are the tokens in which Console Color departs from
// Console (issue #304 section 2); every other token has Console's value.
var consoleColorOverrides = []string{
	"--accent-system", "--accent-updates", "--accent-uptime", "--accent-cpu", "--accent-load",
	"--accent-temperature", "--accent-memory", "--accent-disks", "--accent-network", "--accent-openhab",
	"--accent-ups", "--card-spark-fill-alpha", "--strip-tint", "--track-tint",
}

// consoleColorTokens returns Console Color's expected palette block for the
// light or the dark mode: Console's tokens with the eleven accents, the card sparkline
// fill alpha (--card-spark-fill-alpha; the root --spark-fill-alpha stays Console's) and the two tints of section 2. --accent and --ok-fill stay the
// text colour, as in Console.
func consoleColorTokens(dark bool) map[string]string {
	tokens := consoleTokens(dark)
	mode := 0
	if dark {
		mode = 1
	}
	for k, v := range consoleColorAccents {
		tokens[k] = v[mode]
	}
	if dark {
		tokens["--card-spark-fill-alpha"], tokens["--strip-tint"] = "0.14", "7%"
	} else {
		tokens["--card-spark-fill-alpha"], tokens["--strip-tint"] = "0.12", "5%"
	}
	tokens["--track-tint"] = "14%"
	return tokens
}

// consoleColorOverrideTokens returns the 13 tokens Console Color's block of
// the light or the dark mode holds (issue 316): the values of
// consoleColorTokens for the keys of consoleColorOverrides.
func consoleColorOverrideTokens(dark bool) map[string]string {
	full := consoleColorTokens(dark)
	out := map[string]string{}
	for _, k := range consoleColorOverrides {
		out[k] = full[k]
	}
	return out
}

// variantOverrideProblems reports each token of a Console variant's block that
// is not one of the overrides and each override the block lacks.
func variantOverrideProblems(name string, got map[string]string) []string {
	want := map[string]string{}
	for _, k := range consoleColorOverrides {
		want[k] = ""
	}
	var out []string
	for _, d := range keySetDiff(got, want) {
		out = append(out, fmt.Sprintf("%s compared with the overrides: %s", name, d))
	}
	return out
}

// namedPalettes names the three maps of a theme's palette "<id> light", "<id>
// dark" and "<id> OS-dark".
func namedPalettes(id string, modes [3]map[string]string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for i, m := range modes {
		out[id+" "+paletteModeNames[i]] = m
	}
	return out
}

// TestStyleCSS_ConsoleColorPalette_AC2 guards Console Color's three palette
// blocks (issue 304, AC2, issue 316): one rule each, holding exactly the 13
// overrides with the values of consoleColorTokens, so that Console's block
// overlaid by it equals consoleColorTokens, --accent and --ok-fill staying the
// text colour, and identical explicit and OS dark blocks.
func TestStyleCSS_ConsoleColorPalette_AC2(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	own, counts, sels := ownPalette(rules, "console-color", false)

	t.Run("AC2 each block is one rule", func(t *testing.T) {
		checkOneRuleEach(t, map[string]int{sels[0]: counts[0], sels[1]: counts[1], sels[2]: counts[2]})
	})
	for i, sel := range sels {
		dark := i > 0
		t.Run("AC2 "+sel+" holds exactly the 13 overrides with their values", func(t *testing.T) {
			reportAll(t, blockProblems(sel, own[i], consoleColorOverrideTokens(dark)))
		})
		t.Run("AC2 Console's block overlaid by "+sel+" is Console Color's palette", func(t *testing.T) {
			reportAll(t, blockProblems(sel, effectivePalette(rules, "console-color", false)[i], consoleColorTokens(dark)))
		})
	}
	t.Run("AC2 --accent and --ok-fill stay the text colour in every effective palette", func(t *testing.T) {
		checkAccentIsText(t, namedPalettes("console-color", effectivePalette(rules, "console-color", false)))
	})
	t.Run("AC2 both dark blocks are identical", func(t *testing.T) {
		checkDarkBlocksIdentical(t, own[1], own[2])
	})
	t.Run("AC2 the override check reports an extra token and a missing one", func(t *testing.T) {
		fixture := consoleColorOverrideTokens(false)
		fixture["--muted"] = "#000000"
		delete(fixture, "--strip-tint")
		if got := variantOverrideProblems("fixture", fixture); len(got) != 2 {
			t.Errorf("variantOverrideProblems(fixture) = %v, want 2 problems (--muted, --strip-tint)", got)
		}
		if got := variantOverrideProblems("fixture", consoleColorOverrideTokens(true)); len(got) != 0 {
			t.Errorf("variantOverrideProblems(the overrides) = %v, want none", got)
		}
	})
}

// ruleIndexes returns the source positions of the rules whose selector list holds selector.
func ruleIndexes(rules []cssRule, selector string) []int {
	var out []int
	for i, r := range rules {
		if r.has(selector) {
			out = append(out, i)
		}
	}
	return out
}

// TestStyleCSS_ConsoleVariantEffectivePalette_AC1 guards that the effective
// palettes of Console and Console Color, as the test resolver reads them from
// style.css, equal the values before issue 316 (consoleTokens and
// consoleColorTokens) key for key in the light, the explicit dark and the OS
// dark mode, and that every theme's effective light palette holds Clear's keys.
func TestStyleCSS_ConsoleVariantEffectivePalette_AC1(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	clearLight, _ := blockTokens(rules, selLight)

	for _, c := range []struct {
		id   string
		want func(dark bool) map[string]string
	}{{"console", consoleTokens}, {"console-color", consoleColorTokens}} {
		modes := effectivePalette(rules, c.id, false)
		for i, mode := range paletteModeNames {
			t.Run("AC1 the effective "+c.id+" "+mode+" palette equals the values before the change", func(t *testing.T) {
				reportAll(t, blockProblems(c.id+" "+mode, modes[i], c.want(i > 0)))
			})
		}
	}
	for _, id := range []string{"console", "berry", "console-color"} {
		t.Run("AC1 the effective "+id+" palettes hold the key set of Clear's light block", func(t *testing.T) {
			reportAll(t, paletteKeySetProblems(id, effectivePalette(rules, id, false), clearLight))
		})
	}
	t.Run("AC1 the resolver overlays Console's block with the variant's and reads other themes alone", func(t *testing.T) {
		checkResolverOverlay(t)
	})
}

// paletteKeySetProblems reports, per mode, the keys of a theme's palette that differ from want's.
func paletteKeySetProblems(id string, modes [3]map[string]string, want map[string]string) []string {
	var out []string
	for i, block := range modes {
		for _, d := range keySetDiff(block, want) {
			out = append(out, fmt.Sprintf("%s %s palette compared with Clear's light block: %s", id, paletteModeNames[i], d))
		}
	}
	return out
}

// checkResolverOverlay runs effectivePalette on a fixture of Console, a variant and Berry.
func checkResolverOverlay(t *testing.T) {
	t.Helper()
	fixture := parseCSSRules(themeFixtureCSS("", []string{"--bg", "--accent"}, []string{"console", "console-x", "berry"}))
	got := effectivePalette(fixture, "console-x", false)
	if len(got[0]) != 2 || len(got[1]) != 2 || len(got[2]) != 2 {
		t.Errorf("effectivePalette(console-x) = %v, want Console's two tokens in each mode", got)
	}
	if berry := effectivePalette(fixture, "berry", false); len(berry[0]) != 2 {
		t.Errorf("effectivePalette(berry) = %v, want its own two tokens", berry)
	}
}

// TestStyleCSS_ConsolePaletteWrittenOnce_AC2 guards the layout of issue 316:
// Console's three palette blocks use the prefix match (one rule each, Clear's
// key set), Console Color's three blocks hold exactly its 13 overrides with
// their values and follow Console's in the source, each other Console token is
// declared in one block per mode, and no selector uses the exact attribute.
func TestStyleCSS_ConsolePaletteWrittenOnce_AC2(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	clearLight, _ := blockTokens(rules, selLight)
	console, consoleCounts, consoleSels := ownPalette(rules, "console", false)
	variant, variantCounts, variantSels := ownPalette(rules, "console-color", false)

	t.Run("AC2 Console's blocks use the prefix match, one rule each", func(t *testing.T) {
		want := [3]string{consoleScope, consoleScope + `[data-theme="dark"]`, consoleScope + ":not([data-theme])"}
		if consoleSels != want {
			t.Fatalf("Console palette selectors = %v, want %v", consoleSels, want)
		}
		checkOneRuleEach(t, map[string]int{consoleSels[0]: consoleCounts[0], consoleSels[1]: consoleCounts[1], consoleSels[2]: consoleCounts[2]})
		for i, block := range console {
			for _, d := range keySetDiff(block, clearLight) {
				t.Errorf("%s compared with Clear's light block: %s", consoleSels[i], d)
			}
		}
	})
	t.Run("AC2 Console Color's blocks are one rule each with exactly the 13 overrides", func(t *testing.T) {
		checkOneRuleEach(t, map[string]int{variantSels[0]: variantCounts[0], variantSels[1]: variantCounts[1], variantSels[2]: variantCounts[2]})
		for i, block := range variant {
			reportAll(t, blockProblems(variantSels[i], block, consoleColorOverrideTokens(i > 0)))
		}
	})
	t.Run("AC2 every other Console token is declared in exactly one block per mode", func(t *testing.T) {
		reportAll(t, tokensDeclaredOnceProblems(console, variant))
	})
	t.Run("AC2 the check of declared-once tokens reports a token written in both blocks", func(t *testing.T) {
		fixture := [3]map[string]string{{"--a": "1", "--b": "2"}, {"--a": "1"}, {"--a": "1"}}
		twice := [3]map[string]string{{"--b": "3"}, {}, {}}
		if got := tokensDeclaredOnceProblems(fixture, twice); len(got) != 1 {
			t.Errorf("tokensDeclaredOnceProblems(fixture) = %v, want 1 problem (--b in the light blocks of both)", got)
		}
	})
	t.Run("AC2 Console Color's blocks come after Console's three", func(t *testing.T) {
		checkVariantBlocksAfterConsole(t, rules, consoleSels, variantSels)
	})
	t.Run("AC2 no selector of style.css starts with the exact Console attribute", func(t *testing.T) {
		reportAll(t, exactConsoleSelectors(rules))
	})
}

// tokensDeclaredOnceProblems reports, per mode, each token that is in neither
// of the two blocks, each one declared in both although it is not an override,
// and each override missing from the variant's block.
func tokensDeclaredOnceProblems(console, variant [3]map[string]string) []string {
	var out []string
	for i, mode := range paletteModeNames {
		for _, k := range sortedKeys(console[i]) {
			_, inVariant := variant[i][k]
			if inVariant != slices.Contains(consoleColorOverrides, k) {
				out = append(out, fmt.Sprintf("%s: %s is declared in Console's block and %v in the variant's, want exactly one block unless it is an override", mode, k, inVariant))
			}
		}
	}
	return out
}

// checkVariantBlocksAfterConsole checks that the first of the variant's blocks follows the last of Console's.
func checkVariantBlocksAfterConsole(t *testing.T, rules []cssRule, consoleSels, variantSels [3]string) {
	t.Helper()
	lastConsole, firstVariant := -1, len(rules)
	for _, sel := range consoleSels {
		for _, i := range ruleIndexes(rules, sel) {
			lastConsole = max(lastConsole, i)
		}
	}
	for _, sel := range variantSels {
		for _, i := range ruleIndexes(rules, sel) {
			firstVariant = min(firstVariant, i)
		}
	}
	if lastConsole < 0 || firstVariant == len(rules) {
		t.Fatalf("style.css: Console's last palette rule at %d, Console Color's first at %d, want both present", lastConsole, firstVariant)
	}
	if firstVariant <= lastConsole {
		t.Errorf("style.css: Console Color's first palette block is rule %d, before Console's last one at %d", firstVariant, lastConsole)
	}
}

// paletteState is one mode state of the dashboard: the stored entries, the OS
// colour scheme and the index of the palette block (light, explicit dark, OS
// dark) its tokens come from.
type paletteState struct {
	name, scheme string
	entries      map[string]string
	mode         int
}

// paletteStates are the four mode states of issue 316, AC1.
var paletteStates = []paletteState{
	{"no stored mode, OS light", "light", nil, 0},
	{"no stored mode, OS dark", "dark", nil, 2},
	{"stored mode dark", "light", map[string]string{"pimonitor-theme": "dark"}, 1},
	{"stored mode light, OS dark", "dark", map[string]string{"pimonitor-theme": "light"}, 0},
}

// computedTokensJS returns the trimmed computed value of each custom property
// in %s on the document element.
const computedTokensJS = `(() => {
  const cs = getComputedStyle(document.documentElement);
  return Object.fromEntries(%s.map(k => [k, cs.getPropertyValue(k).trim()]));
})()`

// TestBrowser_PaletteTokens_AC1 guards, in headless Chrome, that for each
// registered theme and each mode state every token of Clear's light block
// computes to the value the theme's effective palette gives it in style.css
// (issue 316, AC1).
func TestBrowser_PaletteTokens_AC1(t *testing.T) {
	t.Run("AC1 the comparison reports a differing token and accepts a respelling", func(t *testing.T) {
		got := map[string]string{"--a": "0.30", "--b": "#F3f4f7", "--c": "1"}
		want := map[string]string{"--a": ".3", "--b": "#f3f4f7", "--c": "2"}
		if p := computedTokenProblems("fixture", []string{"--a", "--b", "--c"}, got, want); len(p) != 1 {
			t.Errorf("computedTokenProblems(fixture) = %v, want only --c", p)
		}
	})

	browser := newBrowser(t)
	rules := parseCSSRules(readAsset(t, "style.css"))
	clearLight, _ := blockTokens(rules, selLight)
	keys := sortedKeys(clearLight)
	keysJSON, err := json.Marshal(keys)
	if err != nil {
		t.Fatalf("encode the token names: %v", err)
	}
	themes := parseThemeRegistry(readAsset(t, "theme-init.js"))
	for i, th := range themes {
		want := effectivePalette(rules, th.id, i == 0)
		for _, st := range paletteStates {
			t.Run("AC1 "+th.id+" computes its palette: "+st.name, func(t *testing.T) {
				entries := map[string]string{"pimonitor-style": th.id}
				for k, v := range st.entries {
					entries[k] = v
				}
				p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: entries, Scheme: st.scheme})
				got := evalJS[map[string]string](t, p, fmt.Sprintf(computedTokensJS, keysJSON))
				reportAll(t, computedTokenProblems(th.id+", "+st.name, keys, got, want[st.mode]))
			})
		}
	}
}

// computedTokenProblems reports each of keys whose computed value in got differs (normCSS) from want.
func computedTokenProblems(name string, keys []string, got, want map[string]string) []string {
	var out []string
	for _, k := range keys {
		if normCSS(got[k]) != normCSS(want[k]) {
			out = append(out, fmt.Sprintf("%s: %s computes to %q, want %q", name, k, got[k], want[k]))
		}
	}
	return out
}

// reportAll reports each problem as a test error.
func reportAll(t *testing.T, problems []string) {
	t.Helper()
	for _, p := range problems {
		t.Error(p)
	}
}

// checkOneRuleEach checks that every selector of counts has exactly one rule.
func checkOneRuleEach(t *testing.T, counts map[string]int) {
	t.Helper()
	for sel, n := range counts {
		if n != 1 {
			t.Errorf("style.css: %d rules for %s, want exactly 1", n, sel)
		}
	}
}

// checkAccentIsText checks that --accent and --ok-fill equal --text in every block.
func checkAccentIsText(t *testing.T, blocks map[string]map[string]string) {
	t.Helper()
	for sel, block := range blocks {
		for _, k := range []string{"--accent", "--ok-fill"} {
			if block["--text"] == "" || normCSS(block[k]) != normCSS(block["--text"]) {
				t.Errorf("%s: %s = %q, want the block's --text %q", sel, k, block[k], block["--text"])
			}
		}
	}
}

// checkDarkBlocksIdentical checks that the explicit and the OS dark block hold the same tokens.
func checkDarkBlocksIdentical(t *testing.T, dark, media map[string]string) {
	t.Helper()
	for _, d := range mapDiffs(dark, media) {
		t.Errorf("Console Color dark blocks differ: %s", d)
	}
}

// hueSaturation returns the HSL hue in degrees and the HSL saturation (0 to 1) of a colour with 0-255 channels.
func hueSaturation(rgb [3]float64) (hue, sat float64) {
	r, g, b := rgb[0]/255, rgb[1]/255, rgb[2]/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	light, delta := (hi+lo)/2, hi-lo
	if delta == 0 {
		return 0, 0
	}
	sat = delta / (1 - math.Abs(2*light-1))
	switch hi {
	case r:
		hue = math.Mod((g-b)/delta, 6)
	case g:
		hue = (b-r)/delta + 2
	default:
		hue = (r-g)/delta + 4
	}
	hue *= 60
	if hue < 0 {
		hue += 360
	}
	return hue, sat
}

// accentProblems checks the eleven accents of one mode's tokens (issue 304, AC9):
// a hue between 165 and 230 degrees (blue, sky, cyan, teal: no amber, orange,
// red, green, violet, indigo or magenta), a saturation of at least 50 % and a
// contrast of at least 3:1 against --card-bg and against the heading strip,
// the accent at --strip-tint over --card-bg.
func accentProblems(mode string, tokens map[string]string) []string {
	var out []string
	card, errCard := hexRGB(tokens["--card-bg"])
	tint, errTint := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(tokens["--strip-tint"]), "%"), 64)
	if errCard != nil || errTint != nil {
		return []string{fmt.Sprintf("%s: --card-bg = %q or --strip-tint = %q is unusable", mode, tokens["--card-bg"], tokens["--strip-tint"])}
	}
	for _, k := range sortedKeys(consoleColorAccentsOf(tokens)) {
		rgb, err := hexRGB(tokens[k])
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %s: %v", mode, k, err))
			continue
		}
		if hue, sat := hueSaturation(rgb); hue < 165 || hue > 230 || sat < 0.5 {
			out = append(out, fmt.Sprintf("%s: %s = %s has hue %.0f and saturation %.0f %%, want a hue of 165-230 degrees and at least 50 %%", mode, k, tokens[k], hue, sat*100))
		}
		for name, bg := range map[string][3]float64{"--card-bg": card, "the heading strip": mixRGB(rgb, card, tint/100)} {
			if r := contrastRatio(rgb, bg); r < 3 {
				out = append(out, fmt.Sprintf("%s: %s = %s on %s has contrast %.2f:1, want at least 3:1", mode, k, tokens[k], name, r))
			}
		}
	}
	return out
}

// consoleColorAccentsOf returns the per-card accent tokens of a block.
func consoleColorAccentsOf(tokens map[string]string) map[string]string {
	out := map[string]string{}
	for k := range consoleColorAccents {
		out[k] = tokens[k]
	}
	return out
}

// TestStyleCSS_ConsoleColorAccents_AC9 guards the accents of Console Color
// (issue 304, AC9): none in the excluded hue ranges and each at 3:1 against
// the card background and its tinted heading strip, in all three blocks.
func TestStyleCSS_ConsoleColorAccents_AC9(t *testing.T) {
	t.Run("AC9 the issue's accents pass in both modes", func(t *testing.T) {
		checkExpectedAccents(t)
	})
	t.Run("AC9 an amber accent is reported for its hue", func(t *testing.T) {
		fixture := consoleColorTokens(true)
		fixture["--accent-cpu"] = "#f59e0b"
		got := accentProblems("fixture", fixture)
		if len(got) == 0 || !strings.Contains(got[0], "hue") {
			t.Errorf("accentProblems(amber fixture) = %v, want a hue problem", got)
		}
	})
	t.Run("AC9 an accent below 3:1 is reported for its contrast and not for its hue", func(t *testing.T) {
		fixture := consoleColorTokens(false)
		fixture["--accent-network"] = "#7dd3fc"
		got := accentProblems("fixture", fixture)
		checkContrastProblems(t, got)
	})

	rules := parseCSSRules(readAsset(t, "style.css"))
	for i, mode := range paletteModeNames {
		t.Run("AC9 the accents of the Console Color "+mode+" palette are cool and reach 3:1", func(t *testing.T) {
			checkBlockAccents(t, rules, i)
		})
	}
}

// checkExpectedAccents checks the accents of the expected light and dark palettes.
func checkExpectedAccents(t *testing.T) {
	t.Helper()
	for _, dark := range []bool{false, true} {
		reportAll(t, accentProblems(fmt.Sprintf("expected, dark=%v", dark), consoleColorTokens(dark)))
	}
}

// checkContrastProblems checks that got holds exactly two problems, both about contrast.
func checkContrastProblems(t *testing.T, got []string) {
	t.Helper()
	if len(got) != 2 {
		t.Fatalf("accentProblems(pale sky fixture) = %v, want 2 contrast problems (card and strip)", got)
	}
	for _, p := range got {
		if !strings.Contains(p, "contrast") {
			t.Errorf("problem %q, want a contrast problem", p)
		}
	}
}

// checkBlockAccents checks the accents of the effective palette of Console
// Color for the mode i (it needs --card-bg, which only Console's block holds).
func checkBlockAccents(t *testing.T, rules []cssRule, i int) {
	t.Helper()
	block := effectivePalette(rules, "console-color", false)[i]
	if len(block) == 0 {
		t.Fatalf("style.css: no %s palette for console-color", paletteModeNames[i])
	}
	reportAll(t, accentProblems("console-color "+paletteModeNames[i], block))
}

// requireConsoleColorRules stops the test when the stylesheet holds no Console Color rule.
func requireConsoleColorRules(t *testing.T, rules []cssRule) {
	t.Helper()
	if len(scopedRules(rules, consoleColorScope)) == 0 {
		t.Fatal("style.css: no Console Color rule")
	}
}

// checkTintsZero checks that both tints are 0% in the nine blocks of Clear, Console and Berry.
func checkTintsZero(t *testing.T, rules []cssRule) {
	t.Helper()
	for _, id := range []string{"clear", "console", "berry"} {
		light, dark, media := themeSelectors(id, id == "clear")
		for _, sel := range []string{light, dark, media} {
			block, _ := blockTokens(rules, sel)
			reportAll(t, tokenDiffs(sel, block, map[string]string{"--strip-tint": "0%", "--track-tint": "0%"}))
		}
	}
}

// tintReadProblems reports each rule that reads --strip-tint or --track-tint
// (as var(...)) with a selector outside the Console Color scope.
func tintReadProblems(rules []cssRule) []string {
	var out []string
	for _, r := range rules {
		if !isPaletteRule(r) {
			out = append(out, ruleTintReadProblems(r)...)
		}
	}
	return out
}

// ruleTintReadProblems reports each selector of r outside the Console Color scope for each declaration reading a tint.
func ruleTintReadProblems(r cssRule) []string {
	var out []string
	for _, d := range r.decls {
		if !strings.Contains(d.value, "var(--strip-tint") && !strings.Contains(d.value, "var(--track-tint") {
			continue
		}
		for _, s := range r.selectors {
			if !strings.HasPrefix(s, consoleColorScope) {
				out = append(out, fmt.Sprintf("style.css: %s { %s: %s } reads a Console Color tint outside its scope", s, d.prop, d.value))
			}
		}
	}
	return out
}

// TestStyleCSS_OtherThemesUnchanged_AC11 guards that Console Color changes
// only itself (issue 304, AC11): every selector of a Console Color rule is
// under its own id, no such rule uses !important or changes the gauge value
// box, the two new tints are 0 % in the nine blocks of Clear, Console and
// Berry, and no rule outside the Console Color scope reads them.
func TestStyleCSS_OtherThemesUnchanged_AC11(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC11 Console Color rules exist and every selector of one is scoped to its own id", func(t *testing.T) {
		requireConsoleColorRules(t, rules)
		reportAll(t, unscopedMix(rules, consoleColorScope))
	})
	t.Run("AC11 the mixed-selector check reports a Console Color rule listing an unscoped selector", func(t *testing.T) {
		fixture := parseCSSRules(consoleColorScope + " .a, .b { color: var(--text); }")
		if got := unscopedMix(fixture, consoleColorScope); len(got) != 1 {
			t.Errorf("unscopedMix(fixture, consoleColorScope) = %v, want one problem", got)
		}
	})
	t.Run("AC11 no Console Color rule uses !important or changes the gauge value box or canvas", func(t *testing.T) {
		requireConsoleColorRules(t, rules)
		reportAll(t, scopedBoxProblems(rules, consoleColorScope, true))
	})
	t.Run("AC11 --strip-tint and --track-tint are 0% in the nine blocks of Clear, Console and Berry", func(t *testing.T) {
		checkTintsZero(t, rules)
	})
	t.Run("AC11 only Console Color rules read the two tints", func(t *testing.T) {
		requireConsoleColorRules(t, rules)
		reportAll(t, tintReadProblems(rules))
	})
	t.Run("AC11 the tint check reports an unscoped and a Console-scoped read", func(t *testing.T) {
		fixture := parseCSSRules(".h2 { background: color-mix(in srgb, red var(--strip-tint), blue); }\n" +
			consoleScope + " .bar-track { background: color-mix(in srgb, red var(--track-tint), blue); }\n" +
			consoleColorScope + " .card h2 { background: color-mix(in srgb, red var(--strip-tint), blue); }")
		if got := tintReadProblems(fixture); len(got) != 2 {
			t.Errorf("tintReadProblems(fixture) = %v, want 2 problems", got)
		}
	})
}

// cardSparkAlphaReadProblems reports each declaration whose value reads
// var(--card-spark-fill-alpha) outside the one allowed place: the Console
// Color card rule declaring --spark-fill-alpha with it.
func cardSparkAlphaReadProblems(rules []cssRule) []string {
	const (
		cardRule = `:root[data-style="console-color"] .card`
		read     = "var(--card-spark-fill-alpha)"
	)
	var out []string
	reads := 0
	for _, r := range rules {
		for _, d := range r.decls {
			if !strings.Contains(d.value, read) {
				continue
			}
			reads++
			if len(r.selectors) != 1 || r.selectors[0] != cardRule || d.prop != "--spark-fill-alpha" {
				out = append(out, fmt.Sprintf("style.css: %s { %s: %s } reads --card-spark-fill-alpha, want only %s { --spark-fill-alpha }", strings.Join(r.selectors, ", "), d.prop, d.value, cardRule))
			}
		}
	}
	if reads != 1 {
		out = append(out, fmt.Sprintf("style.css: %d reads of --card-spark-fill-alpha, want exactly 1 (the Console Color card rule)", reads))
	}
	return out
}

// TestStyleCSS_CardSparkFillAlpha_AC3 guards the card fill alpha token of
// issue 318: outside Console Color it equals the block's --spark-fill-alpha in
// the nine blocks of Clear, Console and Berry, and only the Console Color card
// rule reads it.
func TestStyleCSS_CardSparkFillAlpha_AC3(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))
	for i, id := range []string{"clear", "console", "berry"} {
		light, dark, media := themeSelectors(id, i == 0)
		for _, sel := range []string{light, dark, media} {
			t.Run("AC3 "+sel+" declares the card fill alpha equal to its fill alpha", func(t *testing.T) {
				block, _ := blockTokens(rules, sel)
				card, ok := block["--card-spark-fill-alpha"]
				if !ok || normCSS(card) != normCSS(block["--spark-fill-alpha"]) {
					t.Errorf("%s: --card-spark-fill-alpha = %q (declared: %v), want --spark-fill-alpha %q", sel, card, ok, block["--spark-fill-alpha"])
				}
			})
		}
	}
	t.Run("AC3 only the Console Color card rule reads the token", func(t *testing.T) {
		reportAll(t, cardSparkAlphaReadProblems(rules))
	})
	t.Run("AC3 the read check reports an unscoped read", func(t *testing.T) {
		fixture := parseCSSRules(`:root[data-style="console-color"] .card { --spark-fill-alpha: var(--card-spark-fill-alpha); }
.card { --spark-fill-alpha: var(--card-spark-fill-alpha); }`)
		if got := cardSparkAlphaReadProblems(fixture); len(got) != 2 {
			t.Errorf("cardSparkAlphaReadProblems(fixture) = %v, want 2 problems (the unscoped read and the count)", got)
		}
		good := parseCSSRules(`:root[data-style="console-color"] .card { --accent: var(--card-accent); --spark-fill-alpha: var(--card-spark-fill-alpha); }`)
		if got := cardSparkAlphaReadProblems(good); len(got) != 0 {
			t.Errorf("cardSparkAlphaReadProblems(good) = %v, want none", got)
		}
	})
}
