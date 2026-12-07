package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/larslaskowski/pimonitor/internal/alert"
	"github.com/larslaskowski/pimonitor/internal/collector"
	"github.com/larslaskowski/pimonitor/internal/config"
	"github.com/larslaskowski/pimonitor/internal/httpapi"
)

// This file holds the browser tier of the package (decision 0050): it runs
// index.html with theme-init.js, app.js, chart.js, gauge.js and style.css in
// headless Chrome or Chromium, served by the real httpapi server over the fake
// metrics of fakeProvider. The page's timers are recorded and fired by the
// test, never by the clock; storage and the canvas drawing calls are
// instrumented by dashboardInitScript before the page's own scripts run.

// browserSkipMessage is the skip message of a browser test on a machine
// without Chrome or Chromium.
const browserSkipMessage = "browser tests skipped: no Chrome or Chromium found (set PIMONITOR_CHROME)"

// browserEnv names the executable of the browser, overriding the search on PATH.
const browserEnv = "PIMONITOR_CHROME"

// browserNames are the executables searched on PATH, in this order.
var browserNames = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "headless_shell", "chrome"}

// pageTimeout bounds every page and subtest, so a hung page fails instead of
// stalling the run; no test asserts on it.
const pageTimeout = 60 * time.Second

// findBrowser returns the browser to run: the executable PIMONITOR_CHROME
// names when it is set, else the first of browserNames on PATH.
func findBrowser(getenv func(string) string, lookPath func(string) (string, error)) (string, error) {
	if name := getenv(browserEnv); name != "" {
		path, err := lookPath(name)
		if err != nil {
			return "", fmt.Errorf("%s=%q is no executable: %w", browserEnv, name, err)
		}
		return path, nil
	}
	for _, name := range browserNames {
		if path, err := lookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("none of " + strings.Join(browserNames, ", ") + " is on PATH")
}

// missingBrowser decides what a browser test does without a browser: it
// fails when ci (the CI environment variable) is set, else it is skipped.
func missingBrowser(ci string, err error) (fail bool, msg string) {
	if ci == "" {
		return false, browserSkipMessage
	}
	return true, "browser tests: no Chrome or Chromium found and CI is set: " + err.Error()
}

// requireBrowser returns the path of the browser, or skips or fails the test
// as missingBrowser decides.
func requireBrowser(t *testing.T) string {
	t.Helper()
	path, err := findBrowser(os.Getenv, exec.LookPath)
	if err == nil {
		return path
	}
	if fail, msg := missingBrowser(os.Getenv("CI"), err); fail {
		t.Fatal(msg)
	}
	t.Skip(browserSkipMessage)
	return ""
}

// withoutSandbox reports whether the browser starts without its sandbox: only
// when the CI environment variable is set, because the GitHub-hosted runner
// forbids the unprivileged user namespaces Chrome's sandbox needs. Elsewhere
// chromedp's own rule applies: the sandbox stays on unless the test runs as
// root. The browser loads nothing but the loopback test server.
func withoutSandbox(getenv func(string) string) bool {
	return getenv("CI") != ""
}

// newBrowser starts a headless browser for one top-level test and returns its
// context; the browser stops when the test ends. It resolves no host name but
// 127.0.0.1 and uses no proxy.
func newBrowser(t *testing.T) context.Context {
	t.Helper()
	path := requireBrowser(t)
	opts := []chromedp.ExecAllocatorOption{
		chromedp.ExecPath(path),
		chromedp.Flag("no-proxy-server", true),
		chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"),
	}
	if withoutSandbox(os.Getenv) {
		opts = append(opts, chromedp.NoSandbox)
	}
	ctx, cancel := chromedp.NewContext(context.Background(), chromedp.WithAllocatorOptions(opts...))
	t.Cleanup(cancel)
	// The first run starts the browser; it must not carry a timeout, which
	// would stop the browser with it.
	if err := chromedp.Do(ctx); err != nil {
		t.Fatalf("start browser %s: %v", path, err)
	}
	return ctx
}

// fakeTime is the fixed time of the fixture: the snapshot's timestamp and the
// newest history point.
var fakeTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// fakeProvider is the httpapi.MetricsProvider behind the browser tests: a
// fixed snapshot of four cores, a history with three points per series and a
// running openHAB, with a setter for the per-core values.
type fakeProvider struct {
	mu      sync.Mutex
	snap    collector.Snapshot
	hist    collector.History
	gen     uint64
	openhab collector.OpenHABStatus
}

// fakeSeries returns one point per value, one minute apart, ending at fakeTime.
func fakeSeries(values ...float64) []collector.HistoryPoint {
	return pointsEvery(time.Minute, values...)
}

// pointsEvery returns one point per value, step apart in time order, the last
// at fakeTime.
func pointsEvery(step time.Duration, values ...float64) []collector.HistoryPoint {
	out := make([]collector.HistoryPoint, len(values))
	for i, v := range values {
		out[i] = collector.HistoryPoint{Timestamp: fakeTime.Add(time.Duration(i-len(values)+1) * step), Value: v}
	}
	return out
}

// largeSeriesN is the point count of the large-series tests (issue #336): above
// the argument limit of a spread into Math.min (measured between 120,000 and
// 150,000 in Chrome 158) and below the history capacity of 1,000,000.
const largeSeriesN = 250000

// Extremes of largeTempSeries, placed away from the newest point; the other
// points are largeSeriesBase.
const (
	largeSeriesLow  = 41.5
	largeSeriesHigh = 63.5
	// largeSeriesBase is the value of every other point (and so of the newest).
	largeSeriesBase = 50.0
)

// largeTempSeries returns largeSeriesN temperature points 3 ms apart ending at
// fakeTime (12.5 minutes, shown as "Last 13 min", within the 60-minute window and the 15-minute
// detail range), with the minimum at index 1000 and the maximum at index 2000.
func largeTempSeries() []collector.HistoryPoint {
	values := make([]float64, largeSeriesN)
	for i := range values {
		values[i] = largeSeriesBase
	}
	values[1000] = largeSeriesLow
	values[2000] = largeSeriesHigh
	return pointsEvery(3*time.Millisecond, values...)
}

// requireSpreadThrows fails unless a spread of largeSeriesN numbers into
// Math.min throws a RangeError in the page's engine, so a large-series test
// keeps exercising the defect on the browser that runs it.
func requireSpreadThrows(t *testing.T, p *dashPage) {
	t.Helper()
	threw := evalJS[bool](t, p, fmt.Sprintf(
		"(() => { try { Math.min(...new Array(%d).fill(0)); return false; } catch (e) { return e instanceof RangeError; } })()", largeSeriesN))
	if !threw {
		t.Fatalf("Math.min(...) of %d numbers did not throw a RangeError in this browser, want it to: raise largeSeriesN", largeSeriesN)
	}
}

func newFakeProvider() *fakeProvider {
	rssPercent := 12.5
	return &fakeProvider{
		snap: collector.Snapshot{
			Timestamp:     fakeTime,
			UptimeSeconds: 3600,
			CPU:           collector.CPUUsage{OverallPercent: 25, PerCorePercent: []float64{10, 20, 30, 40}},
			CPUValid:      true,
			Load:          collector.LoadAverage{Load1: 0.5, Load5: 0.8, Load15: 1},
			CPUCount:      4,
			Temperature:   collector.Temperature{Zone: "cpu-thermal", Celsius: 48.2},
			Memory:        collector.Memory{TotalBytes: 4 << 30, AvailableBytes: 2 << 30, UsedPercent: 50},
			Swap:          collector.Swap{TotalBytes: 1 << 30, UsedBytes: 1 << 28, UsedPercent: 25},
			Disks:         []collector.Disk{{Mountpoint: "/", Device: "/dev/root", FSType: "ext4", TotalBytes: 32 << 30, UsedBytes: 8 << 30, UsedPercent: 25}},
			Network:       []collector.NetworkInterface{{Name: "eth0", RxBytesPerSec: 1200, TxBytesPerSec: 300}},
			System:        collector.SystemInfo{KernelVersion: "6.6.31", Distribution: "Raspberry Pi OS", PiModel: "Raspberry Pi 4 Model B", Hostname: "pi"},
			Updates:       collector.Updates{CheckStatus: collector.UpdatesCheckOK, CheckedAt: fakeTime},
		},
		hist: collector.History{
			CPUPercent:           fakeSeries(20, 30, 25),
			Load1:                fakeSeries(0.4, 0.6, 0.5),
			Temperature:          fakeSeries(47, 48, 48.2),
			MemoryUsedPercent:    fakeSeries(49, 50, 50),
			OpenHABRSSBytes:      fakeSeries(400<<20, 410<<20, 420<<20),
			OpenHABHeapUsedBytes: fakeSeries(200<<20, 220<<20, 210<<20),
		},
		gen: 1,
		openhab: collector.OpenHABStatus{
			State:               collector.OpenHABStateOK,
			PollIntervalSeconds: 120,
			HistoryWindowHours:  24,
			Version:             "4.1.0",
			Process:             &collector.OpenHABProcess{PID: 812, RSSBytes: 420 << 20, RSSPercentOfRAM: &rssPercent},
			JVM:                 &collector.OpenHABJVM{HeapUsedBytes: 210 << 20, HeapTotalBytes: 512 << 20},
		},
	}
}

// setPerCore sets the per-core values of the snapshot; nil sends none.
func (f *fakeProvider) setPerCore(values []float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snap.CPU.PerCorePercent = values
	f.snap.CPUCount = max(len(values), 1)
}

// setSparkSeries replaces the CPU and the temperature series of the history
// and bumps the generation, so the server serves the new series instead of its
// cached copy (a nil series is encoded as null, an empty one as []).
func (f *fakeProvider) setSparkSeries(cpu, temperature []collector.HistoryPoint) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hist.CPUPercent = cpu
	f.hist.Temperature = temperature
	f.gen++
}

func (f *fakeProvider) Snapshot() collector.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *fakeProvider) History() collector.History {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hist
}

func (f *fakeProvider) HistoryGeneration() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gen
}

func (f *fakeProvider) Alerts() alert.Report {
	return alert.Report{Enabled: true, States: []alert.State{}, Events: []alert.Event{}}
}

func (f *fakeProvider) Processes() collector.Processes { return collector.Processes{} }

func (f *fakeProvider) OpenHAB() collector.OpenHABStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.openhab
}

// dashboardInitScript instruments the page before its own scripts run; %s is
// the JSON of dashSetup. setInterval and setTimeout record their callbacks and
// never fire them: __pm.fire(delay) calls those recorded with that delay and
// resolves after their promises, and __pm.ready resolves at the first
// setInterval, which app.js arms last in its initial load. Storage starts with
// the setup's entries, optionally blocked (reading localStorage throws) or with
// a throwing setItem. The 2D context counts the draws of each canvas (one per
// clearRect) and keeps the arc spans, the alpha and fill style of each fill
// and the stroke style of each stroke of its latest draw. The page's visibility is a double: own getters for
// document.hidden and document.visibilityState over a state starting as the
// setup's hidden flag, switched by __pm.hide() and __pm.show(), which dispatch
// a bubbling visibilitychange event on the document as the browser does (no
// CDP command sets it). fetch is wrapped: __pm.calls() lists the URL paths of
// the API calls in call order, a call is open from fetch until its json()
// settles, and __pm.idle() resolves at a task boundary (a MessageChannel
// message, no timer) when no call is open; __pm.armed() lists the recorded
// timers not cleared; __pm.loaded resolves at the window's load event.
const dashboardInitScript = `(function () {
  const setup = %s;
  const timers = [];
  let resolveReady;
  const ready = new Promise(resolve => { resolveReady = resolve; });
  const record = (fn, delay, once) => {
    timers.push({ fn, delay: Number(delay) || 0, once, cleared: false });
    return timers.length;
  };
  window.setInterval = (fn, delay) => {
    const id = record(fn, delay, false);
    resolveReady();
    return id;
  };
  window.setTimeout = (fn, delay) => record(fn, delay, true);
  window.clearInterval = id => { if (timers[id - 1]) timers[id - 1].cleared = true; };
  window.clearTimeout = window.clearInterval;

  const storage = window.localStorage;
  storage.clear();
  for (const [key, value] of Object.entries(setup.entries || {})) storage.setItem(key, value);
  if (setup.storage === 'blocked') {
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      get() { throw new DOMException('storage is blocked', 'SecurityError'); },
    });
  } else if (setup.storage === 'throwing-set') {
    Storage.prototype.setItem = function () { throw new DOMException('storage is full', 'QuotaExceededError'); };
  }

  const canvases = new Map();
  const info = canvas => {
    if (!canvases.has(canvas)) canvases.set(canvas, { draws: 0, arcs: [], fills: [], strokes: [] });
    return canvases.get(canvas);
  };
  const proto = CanvasRenderingContext2D.prototype;
  const wrap = (name, note) => {
    const original = proto[name];
    proto[name] = function (...args) {
      note(info(this.canvas), args, this);
      return original.apply(this, args);
    };
  };
  wrap('clearRect', i => { i.draws++; i.arcs = []; i.fills = []; i.strokes = []; });
  wrap('arc', (i, args) => { i.arcs.push(args[4] - args[3]); });
  wrap('fill', (i, args, ctx) => { i.fills.push({ alpha: ctx.globalAlpha, style: String(ctx.fillStyle) }); });
  wrap('stroke', (i, args, ctx) => { i.strokes.push(String(ctx.strokeStyle)); });

  let hidden = Boolean(setup.hidden);
  Object.defineProperty(document, 'hidden', { configurable: true, get() { return hidden; } });
  Object.defineProperty(document, 'visibilityState', { configurable: true, get() { return hidden ? 'hidden' : 'visible'; } });
  const setHidden = value => {
    hidden = value;
    document.dispatchEvent(new Event('visibilitychange', { bubbles: true }));
  };

  const calls = [];
  let open = 0;
  const idleWaiters = [];
  const channel = new MessageChannel();
  const settleIdle = () => {
    if (open === 0) idleWaiters.splice(0).forEach(resolve => resolve(true));
  };
  channel.port1.onmessage = settleIdle;
  const closeCall = () => {
    open--;
    if (open === 0) channel.port2.postMessage(0);
  };
  const realFetch = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const url = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (!url.pathname.startsWith('/api/v1/')) return realFetch(input, init);
    calls.push(url.pathname);
    open++;
    return realFetch(input, init).then(res => {
      if (!res.ok) {
        closeCall();
        return res;
      }
      const json = res.json.bind(res);
      res.json = () => json().then(v => { closeCall(); return v; }, e => { closeCall(); throw e; });
      return res;
    }, e => { closeCall(); throw e; });
  };
  const loaded = new Promise(resolve => window.addEventListener('load', () => resolve(true)));

  window.__pm = {
    ready,
    loaded,
    calls() { return calls.slice(); },
    armed() { return timers.filter(tm => !tm.cleared).map(tm => ({ delay: tm.delay, once: tm.once })); },
    idle() {
      return new Promise(resolve => {
        idleWaiters.push(resolve);
        channel.port2.postMessage(0);
      });
    },
    hide() { setHidden(true); },
    show() { setHidden(false); },
    fire(delay) {
      const due = timers.filter(tm => !tm.cleared && tm.delay === delay);
      due.forEach(tm => { if (tm.once) tm.cleared = true; });
      return Promise.all(due.map(tm => tm.fn())).then(() => due.length);
    },
    draws(selector) {
      const canvas = document.querySelector(selector);
      const i = canvas && canvases.get(canvas);
      return i ? { draws: i.draws, arcs: i.arcs.slice(), fills: i.fills.slice(), strokes: i.strokes.slice() }
        : { draws: 0, arcs: [], fills: [], strokes: [] };
    },
    stored(key) { return storage.getItem(key); },
    finish() { document.getAnimations().forEach(a => a.finish()); },
    frames() { return new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve(true)))); },
  };
})();
`

// Storage modes of dashSetup.
const (
	storageBlocked     = "blocked"
	storageThrowingSet = "throwing-set"
)

// dashSetup is what a page starts with: the stored entries, the storage mode
// (empty, storageBlocked or storageThrowingSet), the viewport width (1280 when
// zero), the OS colour scheme (light when empty), a substitute theme-init.js
// and whether the page starts hidden (a hidden page is opened up to its load event and then an idle point,
// since it arms no timer).
type dashSetup struct {
	Entries map[string]string `json:"entries"`
	Storage string            `json:"storage"`
	Hidden  bool              `json:"hidden"`
	Width   int64             `json:"-"`
	Scheme  string            `json:"-"`
	// ThemeInit, when not empty, is served as /theme-init.js instead of the asset.
	ThemeInit string `json:"-"`
}

// dashPage is one dashboard page in a tab of the browser.
type dashPage struct {
	tab    context.Context
	ctx    context.Context
	origin string

	mu         sync.Mutex
	exceptions []string
	requests   []string
}

// listen records the uncaught exceptions and the requests of the page.
func (p *dashPage) listen(ev any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch e := ev.(type) {
	case *runtime.EventExceptionThrown:
		text := e.ExceptionDetails.Text
		if e.ExceptionDetails.Exception != nil {
			text += " " + e.ExceptionDetails.Exception.Description
		}
		p.exceptions = append(p.exceptions, text)
	case *network.EventRequestWillBeSent:
		p.requests = append(p.requests, e.Request.URL)
	}
}

// requireNoExceptions fails the test on an exception the page threw.
func (p *dashPage) requireNoExceptions(t *testing.T) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.exceptions) > 0 {
		t.Fatalf("the page threw %d exception(s), want none: %s", len(p.exceptions), strings.Join(p.exceptions, "; "))
	}
}

// requestURLs returns the URLs the page requested so far.
func (p *dashPage) requestURLs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.requests...)
}

// renew gives the page a fresh timeout for the test t.
func (p *dashPage) renew(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(p.tab, pageTimeout)
	t.Cleanup(cancel)
	p.ctx = ctx
}

// dashboardServer serves the dashboard and the API of provider like the
// binary does: the real routes, middleware and Content-Security-Policy.
// themeInit, when not empty, is served as /theme-init.js in place of the asset.
func dashboardServer(t *testing.T, provider *fakeProvider, themeInit string) *httptest.Server {
	t.Helper()
	assets, err := Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if themeInit != "" {
		inner := assets
		assets = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/theme-init.js" {
				inner.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = io.WriteString(w, themeInit)
		})
	}
	cfg := httpapi.Config{
		OpenHABEnabled: true,
		Client: httpapi.ClientConfig{
			Version:              "dev",
			PollIntervalSeconds:  5,
			HistoryWindowMinutes: 60,
			NetworkEnabled:       true,
			Thresholds:           config.Default().Thresholds,
		},
	}
	srv := httptest.NewServer(httpapi.New(provider, cfg, assets, slog.New(slog.DiscardHandler)).Handler())
	t.Cleanup(srv.Close)
	return srv
}

// openDashboard loads the dashboard of provider in a new tab of browser with
// setup applied and returns the page once its initial load has finished.
func openDashboard(t *testing.T, browser context.Context, provider *fakeProvider, setup dashSetup) *dashPage {
	t.Helper()
	srv := dashboardServer(t, provider, setup.ThemeInit)
	p := &dashPage{origin: srv.URL}
	tab, cancel := chromedp.NewContext(browser, chromedp.WithListener(p.listen))
	t.Cleanup(cancel)
	if err := chromedp.Do(tab); err != nil {
		t.Fatalf("open tab: %v", err)
	}
	p.tab = tab
	p.renew(t)
	t.Cleanup(func() { p.requireNoExceptions(t) })

	setupJSON, err := json.Marshal(setup)
	if err != nil {
		t.Fatalf("encode setup: %v", err)
	}
	if _, err := chromedp.Call(p.ctx, network.Enable, network.EnableParams{}); err != nil {
		t.Fatalf("Network.enable: %v", err)
	}
	if _, err := chromedp.Call(p.ctx, page.AddScriptToEvaluateOnNewDocument,
		page.AddScriptToEvaluateOnNewDocumentParams{Source: fmt.Sprintf(dashboardInitScript, setupJSON)}); err != nil {
		t.Fatalf("Page.addScriptToEvaluateOnNewDocument: %v", err)
	}
	p.setWidth(t, setup.Width)
	p.setScheme(t, setup.Scheme)
	if err := chromedp.Do(p.ctx, chromedp.Navigate(srv.URL+"/")); err != nil {
		t.Fatalf("navigate to %s: %v", srv.URL, err)
	}
	if setup.Hidden {
		evalJS[bool](t, p, "__pm.loaded.then(() => __pm.idle())")
	} else {
		evalJS[bool](t, p, "__pm.ready.then(() => true)")
	}
	return p
}

// armedTimer is a recorded timer the page has not cleared.
type armedTimer struct {
	Delay int  `json:"delay"`
	Once  bool `json:"once"`
}

// apiCalls returns the URL paths (query dropped) the page passed to fetch for
// the API, in call order.
func (p *dashPage) apiCalls(t *testing.T) []string {
	t.Helper()
	return evalJS[[]string](t, p, "__pm.calls()")
}

// armedTimers returns the timers the page recorded and did not clear.
func (p *dashPage) armedTimers(t *testing.T) []armedTimer {
	t.Helper()
	return evalJS[[]armedTimer](t, p, "__pm.armed()")
}

// idle waits until no API call of the page is open, checked at a task
// boundary: the page continues a load in microtasks only, so this is the end
// of the load.
func (p *dashPage) idle(t *testing.T) {
	t.Helper()
	evalJS[bool](t, p, "__pm.idle()")
}

// evalJS evaluates expr in the page, awaiting a promise, and returns its value;
// it fails the test on an error or an exception the page threw.
func evalJS[T any](t *testing.T, p *dashPage, expr string) T {
	t.Helper()
	v, err := chromedp.Run(p.ctx, chromedp.Evaluate[T](expr, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatalf("evaluate %q: %v", expr, err)
	}
	p.requireNoExceptions(t)
	return v
}

// do evaluates expr in the page for its effect.
func (p *dashPage) do(t *testing.T, expr string) {
	t.Helper()
	evalJS[chromedp.Void](t, p, expr)
}

// setWidth sets the viewport width (1280 when zero) at a height of 900 px.
func (p *dashPage) setWidth(t *testing.T, width int64) {
	t.Helper()
	if width == 0 {
		width = 1280
	}
	params := emulation.SetDeviceMetricsOverrideParams{Width: width, Height: 900, DeviceScaleFactor: 1}
	if _, err := chromedp.Call(p.ctx, emulation.SetDeviceMetricsOverride, params); err != nil {
		t.Fatalf("Emulation.setDeviceMetricsOverride(%d): %v", width, err)
	}
}

// setScheme sets the OS colour scheme (light when empty) and waits two frames,
// so the page's media-query listeners have run.
func (p *dashPage) setScheme(t *testing.T, scheme string) {
	t.Helper()
	if scheme == "" {
		scheme = "light"
	}
	params := emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: scheme}}}
	if _, err := chromedp.Call(p.ctx, emulation.SetEmulatedMedia, params); err != nil {
		t.Fatalf("Emulation.setEmulatedMedia(%s): %v", scheme, err)
	}
	evalJS[bool](t, p, "window.__pm ? __pm.frames() : true")
}

// fire runs the page's timers of the given delay and waits for their work.
func (p *dashPage) fire(t *testing.T, delay int) {
	t.Helper()
	if evalJS[int](t, p, fmt.Sprintf("__pm.fire(%d)", delay)) == 0 {
		t.Fatalf("the page has no timer of %d ms to fire", delay)
	}
}

// canvasDraws is what the instrumented context recorded for a canvas: the
// draw count and, of the latest draw, the arc spans, the fills and the stroke
// style of each stroke (the last one is the value arc of a gauge).
type canvasDraws struct {
	Draws   int          `json:"draws"`
	Arcs    []float64    `json:"arcs"`
	Fills   []canvasFill `json:"fills"`
	Strokes []string     `json:"strokes"`
}

// canvasFill is the alpha and the fill style (as the context serialises it) of
// one fill() call; the area fill of a sparkline is the first of a draw.
type canvasFill struct {
	Alpha float64 `json:"alpha"`
	Style string  `json:"style"`
}

// draws returns the draws of the canvas selector matches.
func (p *dashPage) draws(t *testing.T, selector string) canvasDraws {
	t.Helper()
	return evalJS[canvasDraws](t, p, fmt.Sprintf("__pm.draws(%q)", selector))
}

// apiOverrideJS wraps the page's fetch once (over __pm's wrapper, so the calls
// are still logged and closed): a call to a path of __pmAnswers awaits the real
// response's json(), which closes __pm's open call, and answers the status and
// body the map holds for that path instead. %s is the JSON of the map.
const apiOverrideJS = `(() => {
  window.__pmAnswers = %s;
  if (window.__pmOverrideWrapped) return;
  window.__pmOverrideWrapped = true;
  const inner = window.fetch;
  window.fetch = async (input, init) => {
    const res = await inner(input, init);
    const path = new URL(typeof input === 'string' ? input : input.url, location.href).pathname;
    const answer = window.__pmAnswers[path];
    if (!answer) return res;
    await res.json();
    return new Response(answer.body, { status: answer.status, headers: { 'Content-Type': 'application/json' } });
  };
})()`

// apiAnswer is the status and body a path of apiOverrideJS answers.
type apiAnswer struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

// overrideAPI installs the answers of apiOverrideJS; a later call replaces the
// map, an empty one ends the overriding.
func (p *dashPage) overrideAPI(t *testing.T, answers map[string]apiAnswer) {
	t.Helper()
	data, err := json.Marshal(answers)
	if err != nil {
		t.Fatalf("encode answers: %v", err)
	}
	p.do(t, fmt.Sprintf(apiOverrideJS, data))
}

// failAPI makes the page's later calls to the API paths answer 503; a later
// call replaces the list, none ends the failing.
func (p *dashPage) failAPI(t *testing.T, paths ...string) {
	t.Helper()
	answers := map[string]apiAnswer{}
	for _, path := range paths {
		answers[path] = apiAnswer{Status: http.StatusServiceUnavailable}
	}
	p.overrideAPI(t, answers)
}

// answerAPI makes the page's later calls to the API path answer 200 with body
// (JSON) instead of the server's answer, for a response the Go server cannot
// produce; a later call of failAPI or answerAPI replaces it.
func (p *dashPage) answerAPI(t *testing.T, path, body string) {
	t.Helper()
	p.overrideAPI(t, map[string]apiAnswer{path: {Status: http.StatusOK, Body: body}})
}

// themeCanvases are the canvas widgets a theme or mode switch redraws.
var themeCanvases = []string{"#gauge-load1", "#gauge-load5", "#gauge-load15", "#cpu-sparkline", "#temp-sparkline", "#openhab-body .openhab-chart"}

// drawCounts returns the draw count of each of themeCanvases.
func (p *dashPage) drawCounts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, sel := range themeCanvases {
		out[sel] = p.draws(t, sel).Draws
	}
	return out
}

// requireRedrawn fails for each canvas whose draw count did not grow from
// before to after.
func requireRedrawn(t *testing.T, what string, before, after map[string]int) {
	t.Helper()
	for _, sel := range themeCanvases {
		if before[sel] == 0 {
			t.Errorf("%s: %s was never drawn before, want a drawn canvas", what, sel)
		}
		if after[sel] <= before[sel] {
			t.Errorf("%s: %s draws = %d, want more than %d (redrawn)", what, sel, after[sel], before[sel])
		}
	}
}

// requireNotRedrawn fails for each canvas whose draw count changed.
func requireNotRedrawn(t *testing.T, what string, before, after map[string]int) {
	t.Helper()
	for _, sel := range themeCanvases {
		if after[sel] != before[sel] {
			t.Errorf("%s: %s draws = %d, want %d (not redrawn)", what, sel, after[sel], before[sel])
		}
	}
}

// themeIDs returns the ids of the theme registry as the page holds it.
func (p *dashPage) themeIDs(t *testing.T) []string {
	t.Helper()
	ids := evalJS[[]string](t, p, "PIMONITOR_THEMES.map(theme => theme.id)")
	if len(ids) < 2 {
		t.Fatalf("PIMONITOR_THEMES ids = %v, want at least two themes", ids)
	}
	return ids
}

// TestMissingBrowser_SkipOrFail_AC4 pins the decision without a browser and
// the search for one.
func TestMissingBrowser_SkipOrFail_AC4(t *testing.T) {
	notFound := errors.New("none of chromium, chrome is on PATH")

	t.Run("AC4 without CI the browser tests are skipped with the message", func(t *testing.T) {
		fail, msg := missingBrowser("", notFound)

		if fail || msg != browserSkipMessage {
			t.Errorf("missingBrowser(\"\") = %v, %q, want false, %q", fail, msg, browserSkipMessage)
		}
	})

	t.Run("AC4 with CI set the browser tests fail", func(t *testing.T) {
		fail, msg := missingBrowser("true", notFound)

		want := "browser tests: no Chrome or Chromium found and CI is set: none of chromium, chrome is on PATH"
		if !fail || msg != want {
			t.Errorf("missingBrowser(\"true\") = %v, %q, want true, %q", fail, msg, want)
		}
	})

	for _, tc := range findBrowserCases() {
		t.Run("AC4 "+tc.name, func(t *testing.T) {
			got, err := findBrowser(tc.env.get, tc.path.look)

			if got != tc.want || (err != nil) != tc.wantErr {
				t.Errorf("findBrowser = %q, %v, want %q with error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// TestWithoutSandbox_OnlyInCI_AC4 pins when the browser starts without its
// sandbox: with CI set, never otherwise (chromedp then decides by the user).
func TestWithoutSandbox_OnlyInCI_AC4(t *testing.T) {
	t.Run("AC4 with CI set the browser starts without its sandbox", func(t *testing.T) {
		env := func(name string) string {
			if name == "CI" {
				return "true"
			}
			return ""
		}

		if !withoutSandbox(env) {
			t.Errorf("withoutSandbox(CI=true) = false, want true")
		}
	})

	t.Run("AC4 without CI the browser keeps chromedp's sandbox rule", func(t *testing.T) {
		if withoutSandbox(fakeEnv("/opt/bin/chromium").get) {
			t.Errorf("withoutSandbox(CI unset) = true, want false")
		}
	})
}

// fakeEnv is an environment of one variable, PIMONITOR_CHROME.
type fakeEnv string

func (e fakeEnv) get(name string) string {
	if name == browserEnv {
		return string(e)
	}
	return ""
}

// fakePath is a PATH holding the named executables under /opt/bin.
type fakePath []string

func (f fakePath) look(name string) (string, error) {
	for _, have := range f {
		if have == name || "/opt/bin/"+have == name {
			return "/opt/bin/" + have, nil
		}
	}
	return "", exec.ErrNotFound
}

type findBrowserCase struct {
	name    string
	env     fakeEnv
	path    fakePath
	want    string
	wantErr bool
}

func findBrowserCases() []findBrowserCase {
	return []findBrowserCase{
		{"PIMONITOR_CHROME names the executable", "/opt/bin/my-chrome", fakePath{"my-chrome", "chromium"}, "/opt/bin/my-chrome", false},
		{"PIMONITOR_CHROME naming no executable is an error, not a fallback", "/opt/bin/missing", fakePath{"chromium"}, "", true},
		{"the first name on PATH wins", "", fakePath{"chrome", "google-chrome", "chromium-browser"}, "/opt/bin/chromium-browser", false},
		{"headless_shell is found", "", fakePath{"headless_shell"}, "/opt/bin/headless_shell", false},
		{"no browser on PATH is an error", "", fakePath{"firefox"}, "", true},
	}
}

// TestBrowser_OnlyLoopbackRequests_AC3 checks that the page requests nothing
// but the test server during its load, the polls and a theme switch.
func TestBrowser_OnlyLoopbackRequests_AC3(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})

	p.fire(t, 5000)
	p.fire(t, 60000)
	p.fire(t, 120000)
	p.do(t, `document.getElementById('layout-toggle').click();
		document.querySelectorAll('#style-options input')[1].click();`)

	urls := p.requestURLs()
	if !containsPrefix(urls, p.origin+"/api/v1/metrics") {
		t.Fatalf("requests = %v, want the metrics poll among them", urls)
	}
	for _, u := range urls {
		if !strings.HasPrefix(u, p.origin+"/") && !strings.HasPrefix(u, "data:") && !strings.HasPrefix(u, "about:") {
			t.Errorf("request to %s, want only %s, data: or about:", u, p.origin)
		}
	}
}

// containsPrefix reports whether a string of list starts with prefix.
func containsPrefix(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// axNode returns the accessibility node of the first element matching selector,
// nil when the browser reports none, and fails the test when no element matches.
func axNode(t *testing.T, ctx context.Context, selector string) *accessibility.Node {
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
	if len(res.Nodes) == 0 {
		return nil
	}
	return res.Nodes[0]
}
