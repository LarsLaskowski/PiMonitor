package web

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

// This file guards the number formatting of renderMetrics (issue #330): a
// covered field that is not a finite number shows a dash at level ok with an
// empty bar instead of throwing out of the render, a byte size that is not a
// finite number shows a dash, and a finite number renders as before. The tests
// run the assets in headless Chrome (testhelpers_test.go) and patch the metrics
// response with pollPatchedMetrics (percore_test.go).

const metricDash = "–"

// metricsViewJS reads what a metrics poll renders into a flat object of
// strings: the poll state, the cards' numbers, units, classes and bar widths
// (the rendered width as "0" or "nonzero") and the size texts.
const metricsViewJS = `(() => {
  __pm.finish();
  const q =id => document.getElementById(id);
  const num = id => { const n = q(id).querySelector('.metric-number'); return n ? n.textContent : ''; };
  const unit = id => { const u = q(id).querySelector('.metric-unit'); return u ? u.textContent : ''; };
  const rendered = el => el.getBoundingClientRect().width === 0 ? '0' : 'nonzero';
  const row = document.querySelector('#disks-list .bar-row');
  const fill = row.querySelector('.bar-fill');
  return {
    subtitleOK: String(q('header-subtitle').textContent.startsWith('Last updated ')),
    dot: q('header-status-dot').dataset.state,
    kernel: q('sys-kernel').textContent,
    cpu: num('cpu-overall'), cpuUnit: unit('cpu-overall'), cpuClass: q('cpu-overall').className,
    temp: num('temp-value'), tempUnit: unit('temp-value'), tempClass: q('temp-value').className,
    tempGpu: q('temp-gpu').textContent,
    load1: q('load1-value').textContent, load5: q('load5-value').textContent, load15: q('load15-value').textContent,
    memPct: q('mem-pct').textContent, memPctClass: q('mem-pct').className, memFill: q('mem-bar').className,
    memStyle: q('mem-bar').style.width, memWidth: rendered(q('mem-bar')), memBytes: q('mem-bytes').textContent,
    swapPct: q('swap-pct').textContent, swapPctClass: q('swap-pct').className, swapFill: q('swap-bar').className,
    swapStyle: q('swap-bar').style.width, swapWidth: rendered(q('swap-bar')), swapBytes: q('swap-bytes').textContent,
    diskPct: row.querySelector('.bar-pct').textContent, diskPctClass: row.querySelector('.bar-pct').className,
    diskFill: fill.className, diskStyle: fill.style.width, diskWidth: rendered(fill),
    diskBytes: row.querySelector('.bar-bytes').textContent,
  };
})()`

// metricField is one covered field: the patch statements that set it to a
// value expression and that remove it, and what a non-number changes in the
// expected view.
type metricField struct {
	name string
	set  string // format with the value expression
	del  string
	// base is the finite value the base poll gives the field.
	base string
}

var metricFields = []metricField{
	{"cpu.overall_percent", `j.cpu.overall_percent = %s;`, `delete j.cpu.overall_percent;`, "25"},
	{"load_average.load1", `j.load_average.load1 = %s;`, `delete j.load_average.load1;`, "0.5"},
	{"load_average.load5", `j.load_average.load5 = %s;`, `delete j.load_average.load5;`, "0.8"},
	{"load_average.load15", `j.load_average.load15 = %s;`, `delete j.load_average.load15;`, "1"},
	{"temperature.celsius", `j.temperature.celsius = %s;`, `delete j.temperature.celsius;`, "48.2"},
	{"gpu_temperature.celsius", `j.gpu_temperature = {celsius: %s};`, `j.gpu_temperature = {};`, "50"},
	{"pmic_temperature.celsius", `j.pmic_temperature = {celsius: %s};`, `j.pmic_temperature = {};`, "40"},
	{"memory.used_percent", `j.memory.used_percent = %s;`, `delete j.memory.used_percent;`, "50"},
	{"swap.used_percent", `j.swap.used_percent = %s;`, `delete j.swap.used_percent;`, "25"},
	{"disks[0].used_percent", `j.disks[0].used_percent = %s;`, `delete j.disks[0].used_percent;`, "25"},
}

// nonNumber is a value that is not a finite number; an empty value expression
// is an absent key.
type nonNumber struct{ name, expr string }

var nonNumbers = []nonNumber{
	{"null", "null"},
	{"string", `"x"`},
	{"numeric string", `"97"`},
	{"absent key", ""},
}

// metricsPatch returns the patch statements: every covered field at its base
// value, the fields of bad replaced by the non-number, and the kernel probe.
func metricsPatch(bad map[string]bool, nn nonNumber, probe string) string {
	patch := ""
	for _, f := range metricFields {
		switch {
		case !bad[f.name]:
			patch += fmt.Sprintf(f.set, f.base)
		case nn.expr == "":
			patch += f.del
		default:
			patch += fmt.Sprintf(f.set, nn.expr)
		}
	}
	return patch + fmt.Sprintf("j.system.kernel_version = %q;", probe)
}

// finiteView is the view of a poll with every covered field at its base value.
func finiteView(probe string) map[string]string {
	return map[string]string{
		"subtitleOK": "true", "dot": "ok", "kernel": probe,
		"cpu": "25.0", "cpuUnit": "%", "cpuClass": "metric-value metric-ok",
		"temp": "48.2", "tempUnit": "°C", "tempClass": "metric-value metric-ok",
		"tempGpu": "GPU: 50.0 °C · PMIC: 40.0 °C",
		"load1":   "0.50", "load5": "0.80", "load15": "1.00",
		"memPct": "50.0 %", "memPctClass": "bar-pct", "memFill": "bar-fill metric-ok", "memStyle": "50%", "memWidth": "nonzero", "memBytes": "· 2.0 GB / 4.0 GB",
		"swapPct": "25.0 %", "swapPctClass": "bar-pct", "swapFill": "bar-fill metric-ok", "swapStyle": "25%", "swapWidth": "nonzero", "swapBytes": "· 256 MB / 1.0 GB",
		"diskPct": "25.0%", "diskPctClass": "bar-pct", "diskFill": "bar-fill metric-ok", "diskStyle": "25%", "diskWidth": "nonzero", "diskBytes": "· 8.0 GB / 32 GB",
	}
}

// expectedView is finiteView with the fields of bad shown as a dash, their
// bars empty and their level ok.
func expectedView(bad map[string]bool, probe string) map[string]string {
	v := finiteView(probe)
	set := func(name string, kv ...string) {
		if !bad[name] {
			return
		}
		for i := 0; i < len(kv); i += 2 {
			v[kv[i]] = kv[i+1]
		}
	}
	set("cpu.overall_percent", "cpu", metricDash)
	set("load_average.load1", "load1", metricDash)
	set("load_average.load5", "load5", metricDash)
	set("load_average.load15", "load15", metricDash)
	set("temperature.celsius", "temp", metricDash)
	set("memory.used_percent", "memPct", metricDash+" %", "memStyle", "0%", "memWidth", "0")
	set("swap.used_percent", "swapPct", metricDash+" %", "swapStyle", "0%", "swapWidth", "0")
	set("disks[0].used_percent", "diskPct", metricDash+"%", "diskStyle", "0%", "diskWidth", "0")
	gpu, pmic := "50.0", "40.0"
	if bad["gpu_temperature.celsius"] {
		gpu = metricDash
	}
	if bad["pmic_temperature.celsius"] {
		pmic = metricDash
	}
	v["tempGpu"] = "GPU: " + gpu + " °C · PMIC: " + pmic + " °C"
	return v
}

// requireView compares the keys of got with want and reports each difference.
func requireView(t *testing.T, got, want map[string]string, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if got[k] != want[k] {
			t.Errorf("%s = %q, want %q", k, got[k], want[k])
		}
	}
}

// Key sets per criterion.
var (
	viewPollKeys   = []string{"subtitleOK", "dot", "kernel"}
	viewTextKeys   = []string{"cpu", "cpuUnit", "temp", "tempUnit", "tempGpu", "load1", "load5", "load15", "memPct", "swapPct", "diskPct"}
	viewLevelKeys  = []string{"cpuClass", "tempClass", "memPctClass", "memFill", "memWidth", "swapPctClass", "swapFill", "swapWidth", "diskPctClass", "diskFill", "diskWidth"}
	viewStyleKeys  = []string{"memStyle", "swapStyle", "diskStyle"}
	viewBytesKeys  = []string{"memBytes", "swapBytes", "diskBytes"}
	allBadFieldSet = func() map[string]bool {
		m := map[string]bool{}
		for _, f := range metricFields {
			m[f.name] = true
		}
		return m
	}()
)

// pollView polls with the patch and reads the rendered view.
func pollView(t *testing.T, p *dashPage, patch string) map[string]string {
	t.Helper()
	pollPatchedMetrics(t, p, patch)
	return evalJS[map[string]string](t, p, metricsViewJS)
}

// gaugePixelsJS reads the pixels of the three load gauges.
const gaugePixelsJS = `['gauge-load1', 'gauge-load5', 'gauge-load15'].map(id => document.getElementById(id).toDataURL())`

// TestBrowser_MetricValueNonNumber polls covered fields that are not finite
// numbers (#330 AC1 to AC3): the poll completes, the field shows a dash at
// level ok with an empty bar, and the other fields keep their values.
func TestBrowser_MetricValueNonNumber(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	n := 0

	check := func(t *testing.T, bad map[string]bool, nn nonNumber, label string) {
		t.Helper()
		n++
		probe := fmt.Sprintf("probe-330-%d", n)
		got := pollView(t, p, metricsPatch(bad, nn, probe))
		want := expectedView(bad, probe)
		t.Run("AC1 "+label+" the poll completes and the cards after the field render", func(t *testing.T) {
			requireView(t, got, want, viewPollKeys...)
		})
		t.Run("AC2 "+label+" a dash in place of the number, the other fields keep theirs", func(t *testing.T) {
			requireView(t, got, want, viewTextKeys...)
		})
		t.Run("AC3 "+label+" level ok and an empty bar", func(t *testing.T) {
			requireView(t, got, want, viewLevelKeys...)
			requireView(t, got, want, viewStyleKeys...)
		})
	}

	for _, nn := range nonNumbers {
		check(t, allBadFieldSet, nn, nn.name+" in every covered field:")
		for _, f := range metricFields {
			check(t, map[string]bool{f.name: true}, nn, nn.name+" in "+f.name+" only:")
		}
	}

	t.Run("AC3 a load gauge holds the pixels of a poll with that load at 0", func(t *testing.T) {
		zero := nonNumber{"zero", "0"}
		pollPatchedMetrics(t, p, metricsPatch(allBadFieldSet, zero, "probe-330-zero"))
		want := evalJS[[]string](t, p, gaugePixelsJS)
		pollPatchedMetrics(t, p, metricsPatch(map[string]bool{}, zero, "probe-330-finite"))
		if finite := evalJS[[]string](t, p, gaugePixelsJS); finite[0] == want[0] {
			t.Fatalf("precondition: the gauge of a load of 0.5 equals the one of a load of 0, want them to differ")
		}
		for _, nn := range nonNumbers {
			pollPatchedMetrics(t, p, metricsPatch(allBadFieldSet, nn, "probe-330-gauge"))
			got := evalJS[[]string](t, p, gaugePixelsJS)
			for i, id := range []string{"load1", "load5", "load15"} {
				if got[i] != want[i] {
					t.Errorf("%s gauge with %s differs from the gauge of a load of 0", id, nn.name)
				}
			}
		}
	})
}

// byteField is one byte value: the patch statements that set it to a value
// expression and the size text its non-number changes.
type byteField struct {
	name  string
	set   string
	key   string // the view key of the size pair
	value string // the pair with this value shown as a dash
}

var byteFields = []byteField{
	// With a non-number total or available memory the used size cannot be
	// derived, so both sizes of the pair or the used one show a dash.
	{"memory.total_bytes", `j.memory.total_bytes = %s;`, "memBytes", "· – / –"},
	{"memory.available_bytes", `j.memory.available_bytes = %s;`, "memBytes", "· – / 4.0 GB"},
	{"swap.used_bytes", `j.swap.used_bytes = %s;`, "swapBytes", "· – / 1.0 GB"},
	{"swap.total_bytes", `j.swap.total_bytes = %s;`, "swapBytes", "· 256 MB / –"},
	{"disks[0].used_bytes", `j.disks[0].used_bytes = %s;`, "diskBytes", "· – / 32 GB"},
	{"disks[0].total_bytes", `j.disks[0].total_bytes = %s;`, "diskBytes", "· 8.0 GB / –"},
}

// TestBrowser_MetricBytesNonNumber_AC4 polls byte values that are not finite
// numbers: the size shows a dash, the other size of a swap or disk pair is
// unchanged, and the poll completes.
func TestBrowser_MetricBytesNonNumber_AC4(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	n := 0

	for _, nn := range nonNumbers {
		for _, f := range byteFields {
			t.Run("AC4 "+nn.name+" in "+f.name, func(t *testing.T) {
				n++
				probe := fmt.Sprintf("probe-330-bytes-%d", n)
				patch := "j.system.kernel_version = " + fmt.Sprintf("%q", probe) + ";"
				if nn.expr == "" {
					patch += "delete " + f.set[:len(f.set)-len(" = %s;")] + ";"
				} else {
					patch += fmt.Sprintf(f.set, nn.expr)
				}
				got := pollView(t, p, patch)
				want := finiteView(probe)
				want[f.key] = f.value
				requireView(t, got, want, viewPollKeys...)
				requireView(t, got, want, viewBytesKeys...)
			})
		}
	}
}

// TestBrowser_MetricValueFinite_AC5 polls finite numbers: they render with
// their number, level and bar width as before, and a negative percentage keeps
// its number and draws an empty bar.
func TestBrowser_MetricValueFinite_AC5(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})

	t.Run("AC5 finite numbers render their number, level and bar width", func(t *testing.T) {
		got := pollView(t, p, metricsPatch(map[string]bool{}, nonNumber{}, "probe-330-finite"))
		want := finiteView("probe-330-finite")
		requireView(t, got, want, viewPollKeys...)
		requireView(t, got, want, viewTextKeys...)
		requireView(t, got, want, viewLevelKeys...)
		requireView(t, got, want, viewStyleKeys...)
		requireView(t, got, want, viewBytesKeys...)
	})
	t.Run("AC5 a negative percentage keeps its number and draws an empty bar", func(t *testing.T) {
		patch := metricsPatch(map[string]bool{}, nonNumber{}, "probe-330-negative") +
			"j.memory.used_percent = -5; j.swap.used_percent = -5; j.disks[0].used_percent = -5;"
		got := pollView(t, p, patch)
		want := finiteView("probe-330-negative")
		maps.Copy(want, map[string]string{
			"memPct": "-5.0 %", "memStyle": "0%", "memWidth": "0",
			"swapPct": "-5.0 %", "swapStyle": "0%", "swapWidth": "0",
			"diskPct": "-5.0%", "diskStyle": "0%", "diskWidth": "0",
		})
		requireView(t, got, want, viewPollKeys...)
		requireView(t, got, want, viewTextKeys...)
		requireView(t, got, want, viewLevelKeys...)
		requireView(t, got, want, viewStyleKeys...)
	})
}

// TestBrowser_UptimeNonNumber polls an uptime_seconds that is not a finite
// number or absent (#340 AC7): the Uptime card shows a dash and the rest of
// the poll renders; 3600 shows 1h 0m.
func TestBrowser_UptimeNonNumber(t *testing.T) {
	browser := newBrowser(t)
	p := openDashboard(t, browser, newFakeProvider(), dashSetup{})
	cases := []struct{ name, patch, want string }{
		{"null", `j.uptime_seconds = null;`, metricDash},
		{"string", `j.uptime_seconds = "x";`, metricDash},
		{"numeric string", `j.uptime_seconds = "3600";`, metricDash},
		{"absent", `delete j.uptime_seconds;`, metricDash},
		{"finite", `j.uptime_seconds = 3600;`, "1h 0m"},
	}
	for i, c := range cases {
		t.Run("AC7 "+c.name, func(t *testing.T) {
			kernel := fmt.Sprintf("probe-340-%d", i)
			pollPatchedMetrics(t, p, c.patch+` j.system.kernel_version = "`+kernel+`";`)
			if got := pageText(t, p, "uptime-value"); got != c.want {
				t.Errorf("#uptime-value = %q, want %q", got, c.want)
			}
			if got := pageText(t, p, "sys-kernel"); !strings.Contains(got, kernel) {
				t.Errorf("#sys-kernel = %q, want it to show %q (the rest of the poll rendered)", got, kernel)
			}
			if got := pageText(t, p, "header-subtitle"); !strings.HasPrefix(got, "Last updated ") {
				t.Errorf("#header-subtitle = %q, want it to start with %q", got, "Last updated ")
			}
		})
	}
}
