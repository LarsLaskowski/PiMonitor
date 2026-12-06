package web

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// This file guards the polling state of the dashboard header (issue #223): the
// status dot before "Last updated", the one setter that writes subtitle, dot
// and status region, and the dot's look per theme. The TestBrowser_ tests run
// the assets in headless Chrome (testhelpers_test.go) for the states the polls
// lead to, the announcements and the computed look; the other tests guard the
// markup, the page script's structure and the stylesheet's rules as text.

const (
	sdMetrics = "/api/v1/metrics"
	sdAlerts  = "/api/v1/alerts"
	sdHistory = "/api/v1/history"
	sdOpenHAB = "/api/v1/openhab"

	// sdPollDelay is the delay of the metrics and the alerts timer (the
	// fake provider's poll interval is 5 s).
	sdPollDelay = 5000

	sdUnauthorized = 401
)

// sdTagOf returns the opening tag of the element with the given id.
func sdTagOf(t *testing.T, html, id string) string {
	t.Helper()
	m := regexp.MustCompile(`<[a-z]+\b[^>]*\bid="` + regexp.QuoteMeta(id) + `"[^>]*>`).FindString(html)
	if m == "" {
		t.Fatalf("index.html has no element with id %s", id)
	}
	return m
}

func TestIndexHTML_StatusDotMarkup(t *testing.T) {
	html := readAsset(t, "index.html")

	t.Run("AC1 the dot starts in loading before Loading…", func(t *testing.T) {
		dot := sdTagOf(t, html, "header-status-dot")
		requireContains(t, "the dot tag", dot, `data-state="loading"`)
		at := strings.Index(html, `id="header-status-dot"`)
		sub := strings.Index(html, `id="header-subtitle"`)
		if at < 0 || sub < at {
			t.Errorf("index.html: #header-status-dot at %d, #header-subtitle at %d, want the dot first", at, sub)
		}
		requireMatch(t, "the subtitle element", html, `(?s)id="header-subtitle"[^>]*>\s*Loading&hellip;\s*<`)
	})

	t.Run("AC7 the dot is aria-hidden, has no name and sits outside the subtitle", func(t *testing.T) {
		dot := sdTagOf(t, html, "header-status-dot")
		requireContains(t, "the dot tag", dot, `aria-hidden="true"`)
		requireMatch(t, "the dot tag", dot, `class="[^"]*\bstatus-dot\b[^"]*"`)
		requireAbsent(t, "the dot tag", dot, "aria-label", "aria-labelledby", "title=", "role=")
		inner := regexp.MustCompile(`(?s)<div[^>]*\bid="header-subtitle"[^>]*>(.*?)</div>`).FindStringSubmatch(html)
		if inner == nil {
			t.Fatal("index.html has no <div id=\"header-subtitle\">")
		}
		requireAbsent(t, "the subtitle element", inner[1], "header-status-dot", "status-dot")
	})

	t.Run("AC10 the status region is a polite status and the subtitle is no live region", func(t *testing.T) {
		live := sdTagOf(t, html, "header-status-live")
		requireContains(t, "the status region tag", live, `role="status"`)
		requireMatch(t, "the status region tag", live, `class="[^"]*\bsr-only\b[^"]*"`)
		sub := sdTagOf(t, html, "header-subtitle")
		requireAbsent(t, "the subtitle tag", sub, "aria-live", "role=")
	})
}

func TestAppJS_PollStateSetter(t *testing.T) {
	js := readAsset(t, "app.js")

	t.Run("AC6 only setPollState writes subtitle, dot and region, and only three sites call it", func(t *testing.T) {
		body := requireJSBody(t, js, "function setPollState(")
		for _, id := range []string{"header-subtitle", "header-status-dot", "header-status-live"} {
			if !strings.Contains(body, id) {
				t.Errorf("setPollState does not write %s", id)
			}
			if got, in := strings.Count(js, id), strings.Count(body, id); got != in {
				t.Errorf("app.js names %s %d times, %d outside setPollState, want 0", id, got, got-in)
			}
		}
		calls := strings.Count(js, "setPollState(") - strings.Count(js, "function setPollState(")
		inMetrics := strings.Count(requireJSBody(t, js, "function pollMetrics("), "setPollState(")
		inKey := strings.Count(requireJSBody(t, js, "function openAPIKeyModal("), "setPollState(")
		if calls != 3 || inMetrics != 2 || inKey != 1 {
			t.Errorf("calls of setPollState: %d in total, %d in pollMetrics, %d in openAPIKeyModal, want 3, 2 and 1", calls, inMetrics, inKey)
		}
	})

	t.Run("AC11 the setter assigns no style and no innerHTML and index.html has no style attribute", func(t *testing.T) {
		body := requireJSBody(t, js, "function setPollState(")
		requireAbsent(t, "setPollState", body, ".style", "innerHTML")
		requireAbsent(t, "index.html", readAsset(t, "index.html"), " style=")
	})
}

// sdDotRules are the declarations AC8 requires of the dot's stylesheet rules.
var sdDotRules = []struct{ selector, token string }{
	{".status-dot", "var(--muted)"},
	{`.status-dot[data-state="ok"]`, "var(--ok-ink)"},
	{`.status-dot[data-state="error"]`, "var(--crit-ink)"},
	{`.status-dot[data-state="auth"]`, "var(--warn-ink)"},
}

// sdContrastProblems reports each dot token of one palette below 3:1 against --bg.
func sdContrastProblems(mode string, tokens map[string]string) []string {
	var out []string
	bg, err := tokenRGB(tokens, "--bg")
	if err != nil {
		return []string{mode + ": " + err.Error()}
	}
	for _, name := range []string{"--muted", "--ok-ink", "--crit-ink", "--warn-ink"} {
		fg, err := tokenRGB(tokens, name)
		if err != nil {
			out = append(out, mode+": "+err.Error())
			continue
		}
		out = append(out, ratioProblem(mode, name, fg, "--bg", bg, 3)...)
	}
	return out
}

func TestStyleCSS_StatusDotColours(t *testing.T) {
	rules := parseCSSRules(readAsset(t, "style.css"))

	t.Run("AC8 the helper reports a token below 3:1", func(t *testing.T) {
		tokens := map[string]string{"--bg": "#ffffff", "--muted": "#5a626e", "--ok-ink": "#15803d", "--crit-ink": "#b91c1c", "--warn-ink": "#ffee99"}
		if got := sdContrastProblems("fixture", tokens); len(got) != 1 || !strings.Contains(got[0], "--warn-ink") {
			t.Errorf("problems = %v, want exactly --warn-ink", got)
		}
	})

	t.Run("AC8 the four states fill the dot with --muted, --ok-ink, --crit-ink and --warn-ink", func(t *testing.T) {
		for _, r := range sdDotRules {
			got := declsFor(rules, r.selector)["background"]
			if got != r.token {
				t.Errorf("style.css: %s { background } = %q, want %q", r.selector, got, r.token)
			}
		}
	})

	t.Run("AC8 each of the four tokens reaches 3:1 against --bg in every mode of every theme", func(t *testing.T) {
		for id, modes := range effectivePalettes(rules) {
			for i, mode := range paletteModeNames {
				reportAll(t, sdContrastProblems(id+" "+mode, modes[i]))
			}
		}
	})
}

// sdState is what the header shows of the polling state.
type sdState struct {
	Present  bool   `json:"present"`
	State    string `json:"state"`
	Subtitle string `json:"subtitle"`
	Live     string `json:"live"`
	Modal    bool   `json:"modal"`
}

// sdRead returns the polling state the header shows.
func sdRead(t *testing.T, p *dashPage) sdState {
	t.Helper()
	return evalJS[sdState](t, p, `(() => {
  const dot = document.getElementById('header-status-dot');
  const live = document.getElementById('header-status-live');
  return {
    present: dot !== null,
    state: dot ? (dot.dataset.state ?? '') : '',
    subtitle: document.getElementById('header-subtitle').textContent,
    live: live ? live.textContent : '',
    modal: document.getElementById('apikey-modal').open,
  };
})()`)
}

// sdRequire fails the test unless the header shows the state, the exact
// subtitle (or one starting with wantSubtitle when prefix) and the region text.
func sdRequire(t *testing.T, what string, got sdState, state, subtitle string, prefix bool, live string) {
	t.Helper()
	okSubtitle := got.Subtitle == subtitle
	if prefix {
		okSubtitle = strings.HasPrefix(got.Subtitle, subtitle)
	}
	if !got.Present || got.State != state || !okSubtitle {
		t.Errorf("%s: dot present %v, state %q, subtitle %q, want state %q and subtitle %q (prefix %v)", what, got.Present, got.State, got.Subtitle, state, subtitle, prefix)
	}
	if live != "*" && got.Live != live {
		t.Errorf("%s: status region %q, want %q", what, got.Live, live)
	}
}

// sdOrderCalls makes the page's fetch of the path second wait until the call
// of the path first has answered and two frames have passed, so that the poll
// under test finishes last: __pm.fire starts the metrics and the alerts poll
// together, and without it their order is not defined.
func sdOrderCalls(t *testing.T, p *dashPage, first, second string) {
	t.Helper()
	p.do(t, fmt.Sprintf(`(() => {
  const inner = window.fetch;
  let release;
  const firstDone = new Promise(resolve => { release = resolve; });
  window.fetch = async (input, init) => {
    const path = new URL(typeof input === 'string' ? input : input.url, location.href).pathname;
    if (path === %q) await firstDone;
    const res = await inner(input, init);
    if (path === %q) requestAnimationFrame(() => requestAnimationFrame(() => release(true)));
    return res;
  };
})()`, second, first))
}

// sdUnauthorizedAt answers 401 on the path.
func sdUnauthorizedAt(t *testing.T, p *dashPage, paths ...string) {
	t.Helper()
	answers := map[string]apiAnswer{}
	for _, path := range paths {
		answers[path] = apiAnswer{Status: sdUnauthorized, Body: "{}"}
	}
	p.overrideAPI(t, answers)
}

// sdOpenHABDelay returns the delay of the one timer that polls openHAB: the
// armed one-shot timer no interval shares.
func sdOpenHABDelay(t *testing.T, p *dashPage) int {
	t.Helper()
	for _, tm := range p.armedTimers(t) {
		if tm.Once {
			return tm.Delay
		}
	}
	t.Fatalf("the page armed no one-shot timer for the openHAB poll: %v", p.armedTimers(t))
	return 0
}

// sdCheckUnauthorizedPoll checks that a 401 of the path shows auth and the key
// dialog, and that an accepted key makes the dot ok again and closes the dialog.
func sdCheckUnauthorizedPoll(t *testing.T, browser context.Context, path string) {
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	delay := sdPollDelay
	if path == sdOpenHAB {
		delay = sdOpenHABDelay(t, p)
	}
	sdOrderCalls(t, p, sdMetrics, sdAlerts)
	sdUnauthorizedAt(t, p, path)
	p.fire(t, delay)
	got := sdRead(t, p)
	sdRequire(t, "after the 401", got, "auth", "API key required", false, "*")
	if !got.Modal {
		t.Error("after the 401 the key dialog is closed, want it open")
	}

	p.overrideAPI(t, map[string]apiAnswer{})
	p.do(t, `document.getElementById('apikey-input').value = 'secret'; document.getElementById('apikey-form').requestSubmit()`)
	evalJS[bool](t, p, "__pm.frames()")
	p.idle(t)
	got = sdRead(t, p)
	sdRequire(t, "after the key was accepted", got, "ok", "Last updated ", true, "*")
	if got.Modal {
		t.Error("after the key was accepted the key dialog is open, want it closed")
	}
}

func TestBrowser_StatusDotPollOutcomes(t *testing.T) {
	browser := newBrowser(t)

	t.Run("AC1 a page loaded hidden stays loading", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{Hidden: true})
		sdRequire(t, "hidden page", sdRead(t, p), "loading", "Loading…", false, "")
	})

	t.Run("AC2 AC7 the first successful poll makes the dot ok and it stays", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		sdRequire(t, "after the initial load", sdRead(t, p), "ok", "Last updated ", true, "")
		p.fire(t, sdPollDelay)
		sdRequire(t, "after a second poll", sdRead(t, p), "ok", "Last updated ", true, "")
	})

	t.Run("AC3 AC7 a 503 shows error, the next success ok", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		cpuBefore := evalJS[string](t, p, "document.getElementById('cpu-overall').textContent")
		p.failAPI(t, sdMetrics)
		p.fire(t, sdPollDelay)
		sdRequire(t, "after a failed poll", sdRead(t, p), "error", "Connection error", false, "*")
		if got := evalJS[string](t, p, "document.getElementById('cpu-overall').textContent"); got != cpuBefore {
			t.Errorf("cards after a failed poll: cpu-overall %q, want the last value %q", got, cpuBefore)
		}
		p.failAPI(t)
		p.fire(t, sdPollDelay)
		sdRequire(t, "after the next success", sdRead(t, p), "ok", "Last updated ", true, "*")
	})

	for _, path := range []string{sdMetrics, sdAlerts, sdOpenHAB} {
		t.Run("AC4 a 401 of "+path+" shows auth and the key dialog, an accepted key ok", func(t *testing.T) {
			sdCheckUnauthorizedPoll(t, browser, path)
		})
	}

	t.Run("AC5 failing history and alerts polls leave the ok state", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		before := sdRead(t, p)
		p.failAPI(t, sdHistory)
		p.fire(t, 60000)
		sdRequire(t, "after a failed history poll", sdRead(t, p), "ok", before.Subtitle, false, "")

		sdOrderCalls(t, p, sdMetrics, sdAlerts)
		p.failAPI(t, sdAlerts, sdHistory)
		p.fire(t, sdPollDelay)
		sdRequire(t, "after a failed alerts poll", sdRead(t, p), "ok", "Last updated ", true, "")
	})

	t.Run("AC5 failing history and alerts polls leave the error state", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		p.failAPI(t, sdMetrics)
		p.fire(t, sdPollDelay)
		sdRequire(t, "error state", sdRead(t, p), "error", "Connection error", false, "Connection error")

		p.failAPI(t, sdMetrics, sdAlerts, sdHistory)
		p.fire(t, 60000)
		sdRequire(t, "after a failed history poll", sdRead(t, p), "error", "Connection error", false, "Connection error")
		p.fire(t, sdPollDelay)
		sdRequire(t, "after failed alerts and metrics polls", sdRead(t, p), "error", "Connection error", false, "")
	})

	t.Run("AC7 the dot stays in the page after ok and after error", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		if !sdRead(t, p).Present {
			t.Error("after an ok poll the dot is gone")
		}
		p.failAPI(t, sdMetrics)
		p.fire(t, sdPollDelay)
		if !sdRead(t, p).Present {
			t.Error("after a failed poll the dot is gone")
		}
	})
}

func TestBrowser_StatusAnnouncements(t *testing.T) {
	browser := newBrowser(t)

	t.Run("AC10 only a change of state is announced, never a time or a repeat", func(t *testing.T) {
		p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
		sdRequire(t, "initial load", sdRead(t, p), "ok", "Last updated ", true, "")

		p.fire(t, sdPollDelay)
		sdRequire(t, "second ok poll", sdRead(t, p), "ok", "Last updated ", true, "")

		p.failAPI(t, sdMetrics)
		p.fire(t, sdPollDelay)
		sdRequire(t, "first failed poll", sdRead(t, p), "error", "Connection error", false, "Connection error")

		p.fire(t, sdPollDelay)
		sdRequire(t, "second failed poll", sdRead(t, p), "error", "Connection error", false, "")

		p.failAPI(t)
		p.fire(t, sdPollDelay)
		got := sdRead(t, p)
		sdRequire(t, "recovery", got, "ok", "Last updated ", true, got.Subtitle)
		if !strings.HasPrefix(got.Live, "Last updated ") {
			t.Errorf("recovery: status region %q, want the Last updated text", got.Live)
		}

		sdUnauthorizedAt(t, p, sdMetrics)
		p.fire(t, sdPollDelay)
		sdRequire(t, "401", sdRead(t, p), "auth", "API key required", false, "API key required")
	})
}

// sdWatchRegion counts the writes to the status region from now on.
func sdWatchRegion(t *testing.T, p *dashPage) {
	t.Helper()
	p.do(t, `window.__sdWrites = 0;
const region = document.getElementById('header-status-live');
if (region) {
  new MutationObserver(records => { window.__sdWrites += records.length; })
    .observe(region, { childList: true, characterData: true, subtree: true });
}`)
}

// sdRegionWrites returns the writes since sdWatchRegion once pending records are delivered.
func sdRegionWrites(t *testing.T, p *dashPage) int {
	t.Helper()
	return evalJS[int](t, p, "new Promise(resolve => requestAnimationFrame(() => resolve(window.__sdWrites)))")
}

func TestBrowser_StatusDotSurvivesRepaint(t *testing.T) {
	browser := newBrowser(t)
	ids := openDashboard(t, browser, newFakeProvider(), dashSetup{}).themeIDs(t)

	for _, c := range []struct {
		name, state, subtitle string
		setup                 func(t *testing.T, p *dashPage)
	}{
		{"error", "error", "Connection error", func(t *testing.T, p *dashPage) {
			p.failAPI(t, sdMetrics)
			p.fire(t, sdPollDelay)
		}},
		{"auth", "auth", "API key required", func(t *testing.T, p *dashPage) {
			sdUnauthorizedAt(t, p, sdMetrics)
			p.fire(t, sdPollDelay)
			p.do(t, "document.getElementById('apikey-modal').close()")
		}},
	} {
		t.Run("AC12 a theme, a mode and an OS scheme change leave the "+c.name+" state as it was", func(t *testing.T) {
			p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
			c.setup(t, p)
			sdRequire(t, "before the repaints", sdRead(t, p), c.state, c.subtitle, false, "*")
			sdWatchRegion(t, p)

			p.setScheme(t, "dark")
			sdRequire(t, "after the OS scheme change", sdRead(t, p), c.state, c.subtitle, false, "*")

			openLayoutDialog(t, p)
			chooseTheme(t, p, ids[1])
			sdRequire(t, "after choosing a theme", sdRead(t, p), c.state, c.subtitle, false, "*")

			clickModeButton(t, p)
			sdRequire(t, "after the mode change", sdRead(t, p), c.state, c.subtitle, false, "*")

			if n := sdRegionWrites(t, p); n != 0 {
				t.Errorf("the repaints wrote the status region %d time(s), want none", n)
			}
		})
	}
}

// sdLook is the computed look of the dot and the subtitle beside it.
type sdLook struct {
	Width, Height   float64
	Radius          string
	Gap, CentreDiff float64
	Fills           map[string]string
	Tokens          map[string]string
}

// sdLookJS reads the look of the dot in each of its states; the states are
// set on the attribute directly, as the stylesheet alone paints them.
const sdLookJS = `(() => {
  const dot = document.getElementById('header-status-dot');
  const sub = document.getElementById('header-subtitle');
  if (!dot) return { Width: 0, Height: 0, Radius: '', Gap: 0, CentreDiff: 0, Fills: {}, Tokens: {} };
  const colour = token => {
    const probe = document.createElement('span');
    probe.style.color = 'var(' + token + ')';
    document.body.appendChild(probe);
    const value = getComputedStyle(probe).color;
    probe.remove();
    return value;
  };
  const tokens = { loading: '--muted', ok: '--ok-ink', error: '--crit-ink', auth: '--warn-ink' };
  const fills = {}, resolved = {};
  const original = dot.dataset.state;
  for (const state of Object.keys(tokens)) {
    dot.dataset.state = state;
    fills[state] = getComputedStyle(dot).backgroundColor;
    resolved[state] = colour(tokens[state]);
  }
  dot.dataset.state = original;
  const d = dot.getBoundingClientRect(), s = sub.getBoundingClientRect();
  return {
    Width: d.width, Height: d.height,
    Radius: getComputedStyle(dot).borderTopLeftRadius,
    Gap: s.left - d.right,
    CentreDiff: Math.abs((d.top + d.bottom) / 2 - (s.top + s.bottom) / 2),
    Fills: fills, Tokens: resolved,
  };
})()`

// sdLookProblems reports what differs from the theme's look.
func sdLookProblems(name string, square bool, got sdLook) []string {
	var out []string
	size, radiusOK := 8.0, got.Radius == "50%" || got.Radius == "4px"
	if square {
		size, radiusOK = 7, got.Radius == "0px"
	}
	if got.Width != size || got.Height != size {
		out = append(out, fmt.Sprintf("%s: dot is %vx%v px, want %vx%v", name, got.Width, got.Height, size, size))
	}
	if !radiusOK {
		out = append(out, fmt.Sprintf("%s: border radius %q, want a circle=%v", name, got.Radius, !square))
	}
	if got.Gap < 7.5 || got.Gap > 8.5 {
		out = append(out, fmt.Sprintf("%s: gap to the subtitle %.1f px, want 8", name, got.Gap))
	}
	if got.CentreDiff > 1.5 {
		out = append(out, fmt.Sprintf("%s: dot centre is %.1f px off the subtitle's, want centred", name, got.CentreDiff))
	}
	for state, token := range got.Tokens {
		if got.Fills[state] != token {
			out = append(out, fmt.Sprintf("%s: %s dot is %q, want its token's %q", name, state, got.Fills[state], token))
		}
	}
	return out
}

func sdOpenLooks(t *testing.T, browser context.Context, id, mode string, first bool) sdLook {
	t.Helper()
	entries := map[string]string{"pimonitor-theme": mode}
	if !first {
		entries["pimonitor-style"] = id
	}
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{Entries: entries})
	return evalJS[sdLook](t, p, sdLookJS)
}

func TestBrowser_StatusDotLook(t *testing.T) {
	browser := newBrowser(t)
	ids := openDashboard(t, browser, newFakeProvider(), dashSetup{}).themeIDs(t)

	for i, id := range ids {
		for _, mode := range []string{"light", "dark"} {
			name := id + " " + mode
			t.Run("AC8 AC9 the dot of "+name+" is painted by its tokens and has its shape", func(t *testing.T) {
				got := sdOpenLooks(t, browser, id, mode, i == 0)
				square := id == "console" || strings.HasPrefix(id, "console-")
				reportAll(t, sdLookProblems(name, square, got))
			})
		}
	}
}
