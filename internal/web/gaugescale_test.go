package web

import (
	"context"
	"testing"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/chromedp"
)

// The tests of the scale line under the load gauges (issue #224,
// specs/feature-224-console-ok-marker-scale-line): <p class="gauge-scale"
// id="load-scale">, filled by renderMetrics, displayed by CSS in Console and
// Console Color only.

const loadScaleJS = `(() => {
  const el = document.getElementById('load-scale');
  if (!el) return { exists: false };
  const cs = getComputedStyle(el);
  return { exists: true, text: el.textContent, display: cs.display, height: el.getBoundingClientRect().height };
})()`

type scaleView struct {
	Exists  bool    `json:"exists"`
	Text    string  `json:"text"`
	Display string  `json:"display"`
	Height  float64 `json:"height"`
}

func (p *dashPage) scale(t *testing.T) scaleView {
	t.Helper()
	v := evalJS[scaleView](t, p, loadScaleJS)
	if !v.Exists {
		t.Fatal("#load-scale does not exist, want the scale line under the load gauges")
	}
	return v
}

func (v scaleView) shown() bool { return v.Display != "none" && v.Height > 0 }

// TestBrowser_GaugeScaleText_AC10: Console and Console Color show the scale
// line with the core count the gauges use as their maximum.
func TestBrowser_GaugeScaleText_AC10(t *testing.T) {
	browser := newBrowser(t)
	for _, theme := range consoleThemes {
		t.Run("AC10 "+theme+" shows the scale and follows the core count", func(t *testing.T) {
			provider := newFakeProvider()
			p := openMarkerPage(t, browser, markerOpts{theme: theme, provider: provider})

			if got := p.scale(t); got.Text != "Scale 0 – 4 · 4 cores" || !got.shown() {
				t.Errorf("%s scale with 4 cores = %+v, want text %q, displayed", theme, got, "Scale 0 – 4 · 4 cores")
			}
			for _, tc := range []struct {
				cores []float64
				want  string
			}{{[]float64{5}, "Scale 0 – 1 · 1 core"}, {[]float64{5, 6}, "Scale 0 – 2 · 2 cores"}} {
				provider.setPerCore(tc.cores)
				p.fire(t, alertsPollDelay)
				if got := p.scale(t); got.Text != tc.want || !got.shown() {
					t.Errorf("%s scale with %d cores = %+v, want text %q, displayed", theme, len(tc.cores), got, tc.want)
				}
			}
		})
	}
}

// axIgnored reports whether the accessibility tree leaves the element out.
func axIgnored(t *testing.T, ctx context.Context, selector string) bool {
	t.Helper()
	nodes, err := chromedp.Run(ctx, chromedp.Nodes(chromedp.CSS(selector)))
	if err != nil || len(nodes) == 0 {
		t.Fatalf("find %s: %v (%d nodes)", selector, err, len(nodes))
	}
	relatives := false
	res, err := chromedp.Call(ctx, accessibility.GetPartialAXTree,
		accessibility.GetPartialAXTreeParams{BackendNodeID: nodes[0].BackendNodeID, FetchRelatives: &relatives})
	if err != nil {
		t.Fatalf("Accessibility.getPartialAXTree(%s): %v", selector, err)
	}
	return len(res.Nodes) == 0 || res.Nodes[0].Ignored
}

// TestBrowser_GaugeScaleHiddenPerTheme_AC11: Clear and Berry neither display
// nor expose the scale line, in light and dark mode.
func TestBrowser_GaugeScaleHiddenPerTheme_AC11(t *testing.T) {
	browser := newBrowser(t)
	for _, theme := range []string{themeClear, themeBerry} {
		for _, mode := range []string{"light", "dark"} {
			t.Run("AC11 "+theme+" "+mode, func(t *testing.T) {
				p := openMarkerPage(t, browser, markerOpts{theme: theme, mode: mode})

				got := p.scale(t)

				if got.Display != "none" {
					t.Errorf("%s %s: #load-scale display = %q, want none", theme, mode, got.Display)
				}
				if got.Text != "Scale 0 – 4 · 4 cores" {
					t.Errorf("%s %s: #load-scale text = %q, want the text kept (one DOM for all themes)", theme, mode, got.Text)
				}
				if !axIgnored(t, p.ctx, "#load-scale") {
					t.Errorf("%s %s: #load-scale is in the accessibility tree, want it left out", theme, mode)
				}
			})
		}
	}
}

// TestBrowser_GaugeScaleEmptyBeforeSnapshot_AC13: without a snapshot the scale
// line holds no text and takes no room.
func TestBrowser_GaugeScaleEmptyBeforeSnapshot_AC13(t *testing.T) {
	browser := newBrowser(t)
	for _, theme := range consoleThemes {
		t.Run("AC13 "+theme+" without a snapshot", func(t *testing.T) {
			p := openMarkerPage(t, browser, markerOpts{theme: theme, blocked: []string{pathMetrics}})

			if got := p.scale(t); got.Text != "" || got.shown() {
				t.Errorf("%s scale before a snapshot = %+v, want empty text and not displayed", theme, got)
			}
		})
	}
}
