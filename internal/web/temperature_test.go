package web

import (
	"strings"
	"testing"
)

// temperatureGateProblems reports what is wrong with the temperature display
// gate of renderMetrics: the only function that decides between a reading and
// "n/a". The scan is scoped to that body; the same text elsewhere is not a
// finding, and a missing renderMetrics is one.
func temperatureGateProblems(js string) []string {
	body := jsFunctionBody(js, "function renderMetrics(")
	if body == "" {
		return []string{"renderMetrics is missing"}
	}
	var problems []string
	if strings.Contains(body, "snap.temperature?.celsius)") || strings.Contains(body, "snap.temperature && snap.temperature.celsius)") {
		problems = append(problems, "renderMetrics gates the temperature display on celsius truthiness (0 °C is a valid reading)")
	}
	if !strings.Contains(body, "snap.temperature?.zone") {
		problems = append(problems, "renderMetrics does not key the temperature \"n/a\" fallback off snap.temperature?.zone")
	}
	return problems
}

// TestTemperatureGateProblems_AC3 checks the helper of the temperature test
// on fixtures: the gate in renderMetrics is found, the same text in another
// function is not, and a missing renderMetrics is a finding.
func TestTemperatureGateProblems_AC3(t *testing.T) {
	const okGate = "if (snap.temperature?.zone) { show(); }"
	tests := []struct {
		name string
		js   string
		want int
	}{
		{"AC3 zone gate in renderMetrics", "function renderMetrics(snap) { " + okGate + " }", 0},
		{"AC3 celsius gate in renderMetrics", "function renderMetrics(snap) { " + okGate + " if (snap.temperature?.celsius) { } }", 1},
		{"AC3 celsius gate only elsewhere", "function other(snap) { if (snap.temperature?.celsius) { } }\nfunction renderMetrics(snap) { " + okGate + " }", 0},
		{"AC3 zone key only elsewhere", "function other(snap) { " + okGate + " }\nfunction renderMetrics(snap) { }", 1},
		{"AC3 no renderMetrics", "function other(snap) { " + okGate + " }", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := temperatureGateProblems(tc.js)

			if len(got) != tc.want {
				t.Errorf("temperatureGateProblems(%q) = %v, want %d finding(s)", tc.js, got, tc.want)
			}
		})
	}
}

// TestAppJS_TemperatureNAUsesZoneNotCelsius guards against regressing issue
// #64: a legitimate 0.0 °C reading must not render as "n/a". A failed
// collection is distinguished by an empty zone (Temperature.Zone is always
// set on a successful reading), not by the celsius value's truthiness —
// 0 is a valid, falsy reading that a `snap.temperature?.celsius` check would
// wrongly treat as missing. Scoped to renderMetrics, where the gate lives.
func TestAppJS_TemperatureNAUsesZoneNotCelsius(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}

	for _, problem := range temperatureGateProblems(string(data)) {
		t.Error("app.js: " + problem)
	}
}

// TestAppJS_RendersPMICTemperature guards issue #56's dashboard surface:
// the Temperature card's sub-line must show the Pi 4/5 PMIC reading
// alongside the GPU/SoC one, and must keep each of them conditional — both
// fields are omitted from the snapshot on hardware (or a host) that has no
// such sensor, and rendering "undefined °C" there would be worse than
// showing nothing.
func TestAppJS_RendersPMICTemperature(t *testing.T) {
	data, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	src := string(data)

	if !strings.Contains(src, "snap.pmic_temperature") {
		t.Errorf("expected app.js to render snap.pmic_temperature in the temperature card")
	}
	if !strings.Contains(src, "if (snap.pmic_temperature)") {
		t.Errorf("expected app.js to gate the PMIC reading on the field being present")
	}
	if !strings.Contains(src, "if (snap.gpu_temperature)") {
		t.Errorf("expected app.js to keep the GPU reading conditional and independent of the PMIC one")
	}
}
