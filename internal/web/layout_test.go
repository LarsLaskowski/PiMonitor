package web

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestIndexHTML_HasLayoutToggleAndModal guards issue #10: a header button
// must open a customization modal containing the card list the user
// toggles/reorders.
func TestIndexHTML_HasLayoutToggleAndModal(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	html := string(data)

	if !strings.Contains(html, `id="layout-toggle"`) {
		t.Error(`index.html: expected a button with id="layout-toggle" to open the layout customization modal`)
	}
	if !strings.Contains(html, `<dialog class="modal" id="layout-modal"`) {
		t.Error(`index.html: expected a native <dialog class="modal" id="layout-modal"> element`)
	}
	if !strings.Contains(html, `id="layout-list"`) {
		t.Error(`index.html: expected an id="layout-list" element inside the layout modal for the card list`)
	}
	if !strings.Contains(html, `id="layout-reset"`) {
		t.Error(`index.html: expected an id="layout-reset" button to restore the default layout`)
	}
}

// cardSectionRe matches one card <section>; cards do not nest.
var cardSectionRe = regexp.MustCompile(`(?s)<section\b.*?</section>`)

// mainColumnWrappers returns the class="column" occurrences in <main> outside
// its card sections, or a single "no <main>" entry when <main> is missing.
func mainColumnWrappers(html string) []string {
	start := strings.Index(html, "<main")
	end := strings.Index(html, "</main>")
	if start < 0 || end < start {
		return []string{"no <main>"}
	}
	outside := cardSectionRe.ReplaceAllString(html[start:end], "")
	var found []string
	for i := strings.Count(outside, `class="column"`); i > 0; i-- {
		found = append(found, `class="column"`)
	}
	return found
}

// TestMainColumnWrappers_AC5 checks the helper of the column wrapper test on
// fixtures: a wrapper around cards is found, the same class inside a card is
// not, and a missing <main> is a finding.
func TestMainColumnWrappers_AC5(t *testing.T) {
	tests := []struct {
		name string
		html string
		want int
	}{
		{"AC5 flat cards", "<main><section class=\"card\"></section></main>", 0},
		{"AC5 wrapper around cards", "<main><div class=\"column\"><section class=\"card\"></section></div></main>", 1},
		{"AC5 column inside a card", "<main><section class=\"card\"><div class=\"column\"></div></section></main>", 0},
		{"AC5 column outside main", "<div class=\"column\"></div><main></main>", 0},
		{"AC5 no main", "<div class=\"column\"></div>", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mainColumnWrappers(tc.html)

			if len(got) != tc.want {
				t.Errorf("mainColumnWrappers(%q) = %v, want %d finding(s)", tc.html, got, tc.want)
			}
		})
	}
}

// TestIndexHTML_MainHasNoColumnWrappers guards the flat single-list layout
// (issue #10): cards must be direct children of <main> so app.js can
// reorder/hide them by manipulating plain siblings, rather than nested
// inside fixed three-column wrapper <div>s. Scoped to <main> outside the
// cards.
func TestIndexHTML_MainHasNoColumnWrappers(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}

	for _, found := range mainColumnWrappers(string(data)) {
		t.Errorf("index.html: <main> has %s; cards must be flat children of <main> so they can be reordered/hidden individually (issue #10)", found)
	}
}

// cardDomIDs are the ids of every card app.js's layout customization must
// know how to show/hide/reorder.
var cardDomIDs = []string{
	"card-system", "card-updates", "card-uptime", "card-cpu", "card-load",
	"card-temperature", "card-memory", "card-disks", "card-network", "card-openhab",
	"card-ups",
}

// TestAppJS_CardDefsCoverAllCards guards issue #10: every card in
// index.html must have a corresponding entry in app.js's CARD_DEFS
// registry, or it could never be hidden/reordered through the layout
// modal, and DEFAULT_CARD_ORDER (used to reset and to backfill a stale
// stored layout) must be derived from that same registry rather than
// duplicated.
func TestAppJS_CardDefsCoverAllCards(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "const CARD_DEFS = [")
	if start == -1 {
		t.Fatal("app.js: expected a const CARD_DEFS registry")
	}
	end := strings.Index(js[start:], "];")
	if end == -1 {
		t.Fatal("app.js: could not find end of CARD_DEFS")
	}
	body := js[start : start+end]

	for _, domID := range cardDomIDs {
		if !strings.Contains(body, `domId: '`+domID+`'`) {
			t.Errorf("app.js: expected CARD_DEFS to include domId: %q", domID)
		}
	}
	if !strings.Contains(js, "const DEFAULT_CARD_ORDER = CARD_DEFS.map(") {
		t.Error("app.js: expected DEFAULT_CARD_ORDER to be derived from CARD_DEFS, not duplicated")
	}
}

// TestAppJS_LayoutPersistedToLocalStorage guards the issue's core
// acceptance criterion: hidden/reordered cards must persist across reloads,
// via localStorage (no server-side state).
func TestAppJS_LayoutPersistedToLocalStorage(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	if !strings.Contains(js, "const LAYOUT_KEY = 'pimonitor-layout';") {
		t.Error("app.js: expected a LAYOUT_KEY localStorage key for the stored layout")
	}
	if !strings.Contains(js, "localStorage.getItem(LAYOUT_KEY)") {
		t.Error("app.js: expected storedLayout to read LAYOUT_KEY from localStorage")
	}
	if !strings.Contains(js, "localStorage.setItem(LAYOUT_KEY,") {
		t.Error("app.js: expected persistLayout to write LAYOUT_KEY to localStorage")
	}
	for _, fn := range []string{"setCardVisible(", "moveCard(", "resetLayout("} {
		if !strings.Contains(js, "function "+strings.TrimSuffix(fn, "(")+"(") {
			t.Errorf("app.js: expected a function %s", fn)
		}
		if !strings.Contains(js, "persistLayout(layout)") {
			t.Error("app.js: expected layout mutations to call persistLayout(layout) so changes survive a reload")
			break
		}
	}
}

// TestAppJS_NormalizeLayoutReconcilesStoredLayout guards against a stale or
// corrupt localStorage value silently hiding or losing a card: an unknown
// stored id must be dropped, and a known card missing from the stored
// layout must be backfilled as visible.
func TestAppJS_NormalizeLayoutReconcilesStoredLayout(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function normalizeLayout(")
	if start == -1 {
		t.Fatal("app.js: expected a function normalizeLayout")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function normalizeLayout")
	}
	body := js[start : start+end]

	if !strings.Contains(body, "known.has(entry.id)") {
		t.Error("app.js: expected normalizeLayout to drop stored entries whose id is not a known card")
	}
	if !strings.Contains(body, "if (!seen.has(id))") {
		t.Error("app.js: expected normalizeLayout to backfill any known card missing from the stored layout")
	}
	if !strings.Contains(js, "let layout = normalizeLayout(storedLayout());") {
		t.Error("app.js: expected the initial layout state to go through normalizeLayout")
	}
}

// TestAppJS_ApplyLayoutReordersAndHidesCards guards the reorder/hide
// mechanism itself: applyLayout must move each card to its stored position
// via appendChild and toggle its "hidden" class from the stored visibility
// — except "network", whose visibility is decided in applyNetworkVisibility
// (see TestAppJS_NetworkVisibilityRespectsLayoutAndCapability).
func TestAppJS_ApplyLayoutReordersAndHidesCards(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function applyLayout(")
	if start == -1 {
		t.Fatal("app.js: expected a function applyLayout")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function applyLayout")
	}
	body := js[start : start+end]

	if !strings.Contains(body, "main.appendChild(el)") {
		t.Error("app.js: expected applyLayout to reorder cards via main.appendChild(el)")
	}
	if !strings.Contains(body, "def.id !== 'network'") {
		t.Error("app.js: expected applyLayout to skip toggling the 'hidden' class for the network card, which applyNetworkVisibility decides")
	}
	if !strings.Contains(body, "el.classList.toggle('hidden', !entry.visible)") {
		t.Error("app.js: expected applyLayout to toggle each card's 'hidden' class from its stored visibility")
	}

	for _, wireSite := range []string{"main"} {
		fnStart := strings.Index(js, "async function "+wireSite+"(")
		if fnStart == -1 {
			t.Fatalf("app.js: expected an async function %s", wireSite)
		}
		fnBody := js[fnStart:]
		body := fnBody[:strings.Index(fnBody, "\n  }\n")]
		if !strings.Contains(body, "applyLayout()") {
			t.Errorf("app.js: expected %s to call applyLayout() so the stored layout applies on load", wireSite)
		}
		if !strings.Contains(body, "wireLayoutModal()") {
			t.Errorf("app.js: expected %s to call wireLayoutModal() so the layout modal's gear button is wired up", wireSite)
		}
	}
}

// TestAppJS_ToggleAndResetRerenderNetworkImmediately guards a follow-up from
// the #152 review (issue #153): applyLayout never toggles the network
// card's "hidden" class (see TestAppJS_ApplyLayoutReordersAndHidesCards),
// so setCardVisible and resetLayout must each re-run applyNetworkVisibility
// on the held snapshot, or unchecking "Network" in the layout modal would
// have no visible effect until the next poll. This calls the narrower
// applyNetworkVisibility rather than the full renderMetrics so a layout
// change doesn't also re-stamp "Last updated" and mask a stale
// "Connection error" state after a failed poll. The same guard applies to
// redrawGauges: a card revealed by applyLayout was rendered at zero size
// while hidden (see redrawGauges's comment in app.js), so its gauges need
// a redraw too, not just on the next poll.
func TestAppJS_ToggleAndResetRerenderNetworkImmediately(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	for _, fn := range []string{"setCardVisible", "resetLayout"} {
		var start int
		switch fn {
		case "setCardVisible":
			start = strings.Index(js, "function setCardVisible(")
		case "resetLayout":
			start = strings.Index(js, "function resetLayout(")
		}
		if start == -1 {
			t.Fatalf("app.js: expected a function %s", fn)
		}
		end := strings.Index(js[start:], "\n  }\n")
		if end == -1 {
			t.Fatalf("app.js: could not find end of function %s", fn)
		}
		body := js[start : start+end]
		if !strings.Contains(body, "if (latestSnapshot) {") {
			t.Errorf("app.js: expected %s to guard its immediate re-render calls with if (latestSnapshot)", fn)
		}
		if !strings.Contains(body, "applyNetworkVisibility(latestSnapshot);") {
			t.Errorf("app.js: expected %s to call applyNetworkVisibility(latestSnapshot) when a snapshot is held, so the network card's visibility updates immediately", fn)
		}
		if !strings.Contains(body, "redrawGauges(latestSnapshot);") {
			t.Errorf("app.js: expected %s to call redrawGauges(latestSnapshot) when a snapshot is held, so a revealed card's gauges redraw at the correct size immediately", fn)
		}
	}
}

// TestAppJS_MoveCardFocusFallsBackToResetButton guards another #153
// follow-up: moveCard's keyboard-focus restore must not land on a disabled
// checkbox. That happens when the moved card is "network" with the
// network_enabled capability off (its checkbox is disabled) and the move
// landed it at a list end (its remaining move button is also disabled) —
// focus must fall back to the always-focusable "Reset to default" button.
func TestAppJS_MoveCardFocusFallsBackToResetButton(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function moveCard(")
	if start == -1 {
		t.Fatal("app.js: expected a function moveCard")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function moveCard")
	}
	body := js[start : start+end]

	if !strings.Contains(body, "checkbox && !checkbox.disabled && checkbox") {
		t.Error("app.js: expected moveCard's focus target to skip the checkbox when it is disabled")
	}
	if !strings.Contains(body, "document.getElementById('layout-reset')") {
		t.Error("app.js: expected moveCard's focus target to fall back to the #layout-reset button when neither a move button nor the checkbox is focusable")
	}
}

// TestAppJS_NetworkVisibilityRespectsLayoutAndCapability guards the issue's
// second acceptance criterion: a metric disabled on the server
// (network_enabled: false) must never appear, regardless of the stored
// layout's visibility preference for it. Also guards that renderMetrics
// delegates to applyNetworkVisibility rather than duplicating the check.
func TestAppJS_NetworkVisibilityRespectsLayoutAndCapability(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function applyNetworkVisibility(")
	if start == -1 {
		t.Fatal("app.js: expected a function applyNetworkVisibility")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function applyNetworkVisibility")
	}
	block := js[start : start+end]

	if !strings.Contains(block, "layout.find(e => e.id === 'network')") {
		t.Error("app.js: expected the network visibility check to read the stored layout preference for 'network'")
	}
	if !strings.Contains(block, "networkPref && config.network_enabled && nets.length") ||
		!strings.Contains(block, "objectItems(snap.network)") {
		t.Error("app.js: expected the network card to require the layout preference AND the server capability flag AND data before showing")
	}

	renderStart := strings.Index(js, "function renderMetrics(")
	if renderStart == -1 {
		t.Fatal("app.js: expected a function renderMetrics")
	}
	renderEnd := strings.Index(js[renderStart:], "\n  }\n")
	if renderEnd == -1 {
		t.Fatal("app.js: could not find end of function renderMetrics")
	}
	renderBody := js[renderStart : renderStart+renderEnd]
	if !strings.Contains(renderBody, "applyNetworkVisibility(snap)") {
		t.Error("app.js: expected renderMetrics to delegate to applyNetworkVisibility(snap) instead of duplicating the network visibility check")
	}
	if !strings.Contains(renderBody, "redrawGauges(snap)") {
		t.Error("app.js: expected renderMetrics to delegate to redrawGauges(snap) instead of drawing the load gauges inline")
	}
}

// TestAppJS_RedrawGaugesDrawsAllThreeLoadGauges guards redrawGauges (split
// out of renderMetrics so a layout change revealing a hidden card can
// redraw its gauges at the correct size without a full renderMetrics — see
// TestAppJS_ToggleAndResetRerenderNetworkImmediately): it must draw all
// three load-average gauges, not just one or two.
func TestAppJS_RedrawGaugesDrawsAllThreeLoadGauges(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function redrawGauges(")
	if start == -1 {
		t.Fatal("app.js: expected a function redrawGauges")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function redrawGauges")
	}
	body := js[start : start+end]

	for _, canvasID := range []string{"gauge-load1", "gauge-load5", "gauge-load15"} {
		if !strings.Contains(body, "renderGauge('"+canvasID+"'") {
			t.Errorf("app.js: expected redrawGauges to call renderGauge for %q", canvasID)
		}
	}
}

// TestAppJS_RedrawSparklinesDrawsBothSparklines guards redrawSparklines
// (split out of renderHistory so a layout change revealing a hidden card
// can redraw its sparkline at the correct size without waiting for the next
// history poll — see TestAppJS_ToggleAndResetRedrawSparklinesImmediately):
// it must draw both the CPU and temperature sparklines, and renderHistory
// must delegate to it rather than duplicating the draw calls.
func TestAppJS_RedrawSparklinesDrawsBothSparklines(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function redrawSparklines(")
	if start == -1 {
		t.Fatal("app.js: expected a function redrawSparklines")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function redrawSparklines")
	}
	body := js[start : start+end]

	for _, canvasID := range []string{"cpu-sparkline", "temp-sparkline"} {
		if !strings.Contains(body, "document.getElementById('"+canvasID+"')") {
			t.Errorf("app.js: expected redrawSparklines to draw the %q canvas", canvasID)
		}
	}

	renderStart := strings.Index(js, "function renderHistory(")
	if renderStart == -1 {
		t.Fatal("app.js: expected a function renderHistory")
	}
	renderEnd := strings.Index(js[renderStart:], "\n  }\n")
	if renderEnd == -1 {
		t.Fatal("app.js: could not find end of function renderHistory")
	}
	renderBody := js[renderStart : renderStart+renderEnd]
	if !strings.Contains(renderBody, "redrawSparklines(hist)") {
		t.Error("app.js: expected renderHistory to delegate to redrawSparklines(hist) instead of drawing the sparklines inline")
	}
}

// TestAppJS_ToggleAndResetRedrawSparklinesImmediately guards the same
// stale-bitmap-on-reveal defect as TestAppJS_ToggleAndResetRerenderNetworkImmediately
// covers for the gauges, for the CPU/temperature sparkline canvases:
// chart.js's drawSparkline sizes its canvas bitmap from
// canvas.clientWidth/clientHeight, which report 0 while a card is hidden
// via display: none, so a sparkline drawn during that window bakes in a
// stale, wrong-sized bitmap that stretches once the card is shown again.
// Unlike the gauge case, the only other redraw path (renderHistory, driven
// by pollHistory) runs on its own timer of at least 60s (60s at the default
// poll interval), so setCardVisible and resetLayout must each re-run
// redrawSparklines on the held history immediately, or a stretched
// sparkline could persist for a minute or more after being revealed.
func TestAppJS_ToggleAndResetRedrawSparklinesImmediately(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	for _, fn := range []string{"setCardVisible", "resetLayout"} {
		var start int
		switch fn {
		case "setCardVisible":
			start = strings.Index(js, "function setCardVisible(")
		case "resetLayout":
			start = strings.Index(js, "function resetLayout(")
		}
		if start == -1 {
			t.Fatalf("app.js: expected a function %s", fn)
		}
		end := strings.Index(js[start:], "\n  }\n")
		if end == -1 {
			t.Fatalf("app.js: could not find end of function %s", fn)
		}
		body := js[start : start+end]
		if !strings.Contains(body, "if (latestHistory) {") {
			t.Errorf("app.js: expected %s to guard its immediate sparkline redraw with if (latestHistory)", fn)
		}
		if !strings.Contains(body, "redrawSparklines(latestHistory);") {
			t.Errorf("app.js: expected %s to call redrawSparklines(latestHistory) when history is held, so a revealed card's sparkline redraws at the correct size immediately", fn)
		}
	}
}

// TestAppJS_LayoutModalWiredAndAccessible guards the modal's wiring
// (matching the other <dialog>-based modals: close button, backdrop
// dismiss, focus return) and that each move button has a descriptive
// aria-label rather than relying on its arrow glyph alone.
func TestAppJS_LayoutModalWiredAndAccessible(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(data)

	start := strings.Index(js, "function wireLayoutModal(")
	if start == -1 {
		t.Fatal("app.js: expected a function wireLayoutModal")
	}
	end := strings.Index(js[start:], "\n  }\n")
	if end == -1 {
		t.Fatal("app.js: could not find end of function wireLayoutModal")
	}
	body := js[start : start+end]

	if !strings.Contains(body, "wireBackdropDismiss(dialog)") {
		t.Error("app.js: expected wireLayoutModal to wire backdrop dismiss like the other modals")
	}
	if !strings.Contains(body, "wireModalFocusReturn(dialog)") {
		t.Error("app.js: expected wireLayoutModal to wire focus return like the other modals")
	}
	if !strings.Contains(body, "resetLayout") {
		t.Error("app.js: expected the reset button to call resetLayout")
	}

	if !strings.Contains(js, `upBtn.setAttribute('aria-label', 'Move ' + def.label + ' up')`) ||
		!strings.Contains(js, `downBtn.setAttribute('aria-label', 'Move ' + def.label + ' down')`) {
		t.Error("app.js: expected each move button to get a descriptive aria-label naming the card and direction")
	}
}

var (
	cssRuleRe     = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	cssMainGridRe = regexp.MustCompile(`grid-template-columns\s*:|display\s*:\s*(inline-)?grid\b`)
)

// mainGridSelectors returns the selectors of every rule of css, in the base
// sheet or inside an @media block, whose selector is "main" or ends in " main"
// (a theme override) and whose declarations set grid-template-columns or
// display: grid.
func mainGridSelectors(css string) []string {
	var found []string
	for _, m := range cssRuleRe.FindAllStringSubmatch(css, -1) {
		if !cssMainGridRe.MatchString(m[2]) {
			continue
		}
		for _, sel := range strings.Split(m[1], ",") {
			sel = strings.TrimSpace(sel)
			if sel == "main" || strings.HasSuffix(sel, " main") {
				found = append(found, sel)
			}
		}
	}
	return found
}

// TestMainGridSelectors_Detects checks the helper of the main-layout test: a
// grid declaration on a main rule is found in the base sheet, in a media block
// and on a theme override, and an unrelated grid rule is not.
func TestMainGridSelectors_Detects(t *testing.T) {
	css := "main {\n  column-count: 3;\n}\n" +
		"@media (max-width: 720px) {\n  main {\n    grid-template-columns: 1fr 1fr;\n  }\n}\n" +
		":root[data-style=\"x\"] main {\n  display: grid;\n}\n" +
		".cards {\n  display: grid;\n}\n"
	got := mainGridSelectors(css)
	if len(got) != 2 || got[0] != "main" || got[1] != `:root[data-style="x"] main` {
		t.Errorf("mainGridSelectors = %q, want [main, :root[data-style=\"x\"] main]", got)
	}
	if got := mainGridSelectors("main {\n  column-count: 3;\n}\n"); len(got) != 0 {
		t.Errorf("mainGridSelectors on a column-count rule = %q, want none", got)
	}
}

// TestStyleCSS_MainUsesFlatMultiColumnLayout guards the CSS side of the
// flat-list refactor: cards are laid out as plain siblings distributed by
// CSS multi-column (so app.js can reorder them by DOM order alone), with
// break-inside: avoid so a card is never split across two columns, matching
// the previous three-column breakpoints (3/2/1).
func TestStyleCSS_MainUsesFlatMultiColumnLayout(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/style.css")
	if err != nil {
		t.Fatalf("read style.css: %v", err)
	}
	css := string(data)

	mainRule := regexp.MustCompile(`(?s)\nmain\s*\{[^}]*column-count:\s*3;[^}]*\}`)
	if !mainRule.MatchString(css) {
		t.Error(`style.css: expected "main { column-count: 3; ... }"`)
	}
	if !strings.Contains(css, "break-inside: avoid;") {
		t.Error(`style.css: expected ".card" to set "break-inside: avoid;" so a card is never split across columns`)
	}
	for _, sel := range mainGridSelectors(css) {
		t.Errorf("style.css: rule %q sets a column grid; main must use CSS multi-column (column-count), not a column grid, now that cards are flat siblings", sel)
	}
	for _, width := range []string{"1100px", "720px"} {
		if !strings.Contains(css, "@media (max-width: "+width+") {\n  main {\n    column-count:") {
			t.Errorf("style.css: expected the %s breakpoint to adjust main's column-count", width)
		}
	}
}

// listsMalformedJS reads the rows of the Filesystems and Network cards.
const listsMalformedJS = `(() => ({
  diskRows: Array.from(document.querySelectorAll('#disks-list .bar-row .bar-name')).map(e => e.textContent),
  disksText: document.getElementById('disks-list').textContent,
  netHidden: document.getElementById('card-network').classList.contains('hidden'),
  netRows: Array.from(document.querySelectorAll('#card-network .net-row .net-name')).map(e => e.textContent),
}))()`

type listsView struct {
	DiskRows  []string `json:"diskRows"`
	DisksText string   `json:"disksText"`
	NetHidden bool     `json:"netHidden"`
	NetRows   []string `json:"netRows"`
}

// TestBrowser_ListsMalformed polls the Filesystems and Network lists with
// elements that are not objects, or not as an array (#356 AC5). The smallest
// production change: renderMetrics passes objectItems(snap.disks) and
// applyNetworkVisibility objectItems(snap.network), a helper that keeps only
// the elements that are objects of an array and returns an empty list
// otherwise, to the list renderer.
func TestBrowser_ListsMalformed(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	const disk = `{mountpoint:"/probe",used_percent:10,used_bytes:1,total_bytes:10}`
	const iface = `{name:"probe0",rx_bytes_per_sec:1,tx_bytes_per_sec:1}`
	poll := func(t *testing.T, n int, patch string) listsView {
		t.Helper()
		kernel := fmt.Sprintf("probe-356-lists-%d", n)
		pollPatchedMetrics(t, p, patch+` j.system.kernel_version = "`+kernel+`";`)
		checkUpdatesPollRendered(t, p, kernel)
		return evalJS[listsView](t, p, listsMalformedJS)
	}

	t.Run("AC5 disks null and one disk", func(t *testing.T) {
		got := poll(t, 0, `j.disks = [null, `+disk+`];`)
		if !slices.Equal(got.DiskRows, []string{"/probe"}) {
			t.Errorf("#disks-list .bar-name = %q, want [/probe]", got.DiskRows)
		}
	})
	t.Run("AC5 disks string", func(t *testing.T) {
		got := poll(t, 1, `j.disks = "abc";`)
		if len(got.DiskRows) != 0 || got.DisksText != "No data" {
			t.Errorf("#disks-list = %q with rows %q, want %q and no rows", got.DisksText, got.DiskRows, "No data")
		}
	})
	t.Run("AC5 network null and one interface", func(t *testing.T) {
		got := poll(t, 2, `j.network = [null, `+iface+`];`)
		if got.NetHidden || !slices.Equal(got.NetRows, []string{"probe0"}) {
			t.Errorf("#card-network hidden = %v, .net-name = %q, want shown and [probe0]", got.NetHidden, got.NetRows)
		}
	})
	t.Run("AC5 network string", func(t *testing.T) {
		got := poll(t, 3, `j.network = "abc";`)
		if !got.NetHidden {
			t.Errorf("#card-network is shown, want it hidden")
		}
	})
}
