package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/larslaskowski/pimonitor/internal/alert"
	"github.com/larslaskowski/pimonitor/internal/collector"
	"github.com/larslaskowski/pimonitor/internal/config"
	"github.com/larslaskowski/pimonitor/internal/httpapi"
)

func newTestNotifier(t *testing.T) *alert.Notifier {
	t.Helper()
	n, err := alert.NewNotifier(config.Alerts{
		Webhooks: []config.Webhook{{URL: "http://example.invalid/webhook"}},
	}, nil)
	if err != nil {
		t.Fatalf("NewNotifier: %v", err)
	}
	if n == nil {
		t.Fatal("expected a non-nil notifier for a configured webhook")
	}
	return n
}

// TestServerConfig_MapsFields guards the config.Config -> httpapi.Config
// mapping, in particular that TLSCertFile/TLSKeyFile (issue #41) are wired
// through to the HTTP layer rather than silently dropped.
func TestServerConfig_MapsFields(t *testing.T) {
	cfg := config.Config{
		ListenAddr:                 ":9443",
		APIKey:                     "secret",
		AccessLogEnabled:           false,
		TLSCertFile:                "/etc/pimonitor/cert.pem",
		TLSKeyFile:                 "/etc/pimonitor/key.pem",
		PrometheusEnabled:          true,
		PollIntervalSeconds:        5,
		HealthzMaxStalenessSeconds: 30,
		OpenHAB:                    config.OpenHAB{Enabled: "auto"},
	}

	got := serverConfig(cfg, "v1.2.3")

	if got.ListenAddr != ":9443" {
		t.Errorf("ListenAddr = %q, want :9443", got.ListenAddr)
	}
	if got.APIKey != "secret" {
		t.Errorf("APIKey = %q, want secret", got.APIKey)
	}
	if got.AccessLogEnabled {
		t.Errorf("AccessLogEnabled = true, want false (mapped from cfg.AccessLogEnabled)")
	}
	if got.TLSCertFile != "/etc/pimonitor/cert.pem" {
		t.Errorf("TLSCertFile = %q, want /etc/pimonitor/cert.pem", got.TLSCertFile)
	}
	if got.TLSKeyFile != "/etc/pimonitor/key.pem" {
		t.Errorf("TLSKeyFile = %q, want /etc/pimonitor/key.pem", got.TLSKeyFile)
	}
	if !got.PrometheusEnabled {
		t.Error("PrometheusEnabled = false, want true (mapped from cfg.PrometheusEnabled)")
	}
	if got.Client.Version != "v1.2.3" {
		t.Errorf("Client.Version = %q, want v1.2.3", got.Client.Version)
	}
	if !got.OpenHABEnabled {
		t.Error("OpenHABEnabled = false, want true (mapped from openhab.enabled auto)")
	}
}

// TestClientConfig_OpenHABThresholds_AC8 asserts that the default
// configuration exposes the four openHAB thresholds in /api/v1/config.
func TestClientConfig_OpenHABThresholds_AC8(t *testing.T) {
	data, err := json.Marshal(clientConfig(config.Default(), "v1"))
	if err != nil {
		t.Fatalf("marshal ClientConfig: %v", err)
	}
	var decoded struct {
		Thresholds map[string]float64 `json:"thresholds"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := map[string]float64{
		"openhab_rss_warn_percent":    50,
		"openhab_rss_crit_percent":    75,
		"openhab_things_offline_warn": 1,
		"openhab_things_offline_crit": 0,
	}
	for key, wantVal := range want {
		if gotVal, ok := decoded.Thresholds[key]; !ok || gotVal != wantVal {
			t.Errorf("AC8 thresholds[%q] = %v (present=%v), want %v", key, gotVal, ok, wantVal)
		}
	}
}

// TestClientConfig_ThresholdsRoundTrip guards against a field-by-field
// mapping mistake (e.g. a copy-paste swap like assigning SwapWarnPercent to
// DiskWarnPercent) going unnoticed between config.Thresholds and the JSON
// served by GET /api/v1/config. Every threshold is given a distinct,
// non-default value so a swapped pair fails the assertion for both
// affected keys rather than passing by coincidence (issue #113).
func TestClientConfig_ThresholdsRoundTrip(t *testing.T) {
	cfg := config.Config{
		PollIntervalSeconds: 5,
		NetworkEnabled:      true,
		Thresholds: config.Thresholds{
			TemperatureWarnC:  1,
			TemperatureCritC:  2,
			CPUWarnPercent:    3,
			CPUCritPercent:    4,
			DiskWarnPercent:   5,
			DiskCritPercent:   6,
			SwapWarnPercent:   7,
			SwapCritPercent:   8,
			MemoryWarnPercent: 9,
			MemoryCritPercent: 10,

			OpenHABRSSWarnPercent:    11,
			OpenHABRSSCritPercent:    12,
			OpenHABThingsOfflineWarn: 13,
			OpenHABThingsOfflineCrit: 14,
		},
	}

	data, err := json.Marshal(clientConfig(cfg, "v9.9.9"))
	if err != nil {
		t.Fatalf("marshal ClientConfig: %v", err)
	}

	var decoded struct {
		Version    string             `json:"version"`
		Thresholds map[string]float64 `json:"thresholds"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	want := map[string]float64{
		"temperature_warn_c":  1,
		"temperature_crit_c":  2,
		"cpu_warn_percent":    3,
		"cpu_crit_percent":    4,
		"disk_warn_percent":   5,
		"disk_crit_percent":   6,
		"swap_warn_percent":   7,
		"swap_crit_percent":   8,
		"memory_warn_percent": 9,
		"memory_crit_percent": 10,

		"openhab_rss_warn_percent":    11,
		"openhab_rss_crit_percent":    12,
		"openhab_things_offline_warn": 13,
		"openhab_things_offline_crit": 14,
	}
	for key, wantVal := range want {
		if gotVal, ok := decoded.Thresholds[key]; !ok || gotVal != wantVal {
			t.Errorf("thresholds[%q] = %v (present=%v), want %v", key, gotVal, ok, wantVal)
		}
	}
	if len(decoded.Thresholds) != len(want) {
		t.Errorf("thresholds has %d keys, want %d: %v", len(decoded.Thresholds), len(want), decoded.Thresholds)
	}
	if decoded.Version != "v9.9.9" {
		t.Errorf("Version = %q, want %q", decoded.Version, "v9.9.9")
	}
}

// TestClientConfig_ExposesHistoryWindow covers the value the dashboard
// needs to bound the history window it accumulates locally from ?since=
// deltas (issue #112): served from the same configuration the collector
// retains history with, not hardcoded in the frontend.
func TestClientConfig_ExposesHistoryWindow(t *testing.T) {
	cfg := config.Config{
		PollIntervalSeconds:  5,
		HistoryWindowMinutes: 42,
	}

	data, err := json.Marshal(clientConfig(cfg, "v9.9.9"))
	if err != nil {
		t.Fatalf("marshal ClientConfig: %v", err)
	}

	var decoded struct {
		HistoryWindowMinutes float64 `json:"history_window_minutes"`
		PollIntervalSeconds  float64 `json:"poll_interval_seconds"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.HistoryWindowMinutes != 42 {
		t.Errorf("history_window_minutes = %v, want 42", decoded.HistoryWindowMinutes)
	}
	if decoded.PollIntervalSeconds != 5 {
		t.Errorf("poll_interval_seconds = %v, want 5", decoded.PollIntervalSeconds)
	}
}

func TestWarnIfNotifierInert(t *testing.T) {
	tests := []struct {
		name        string
		enabled     bool
		withNotif   bool
		wantWarning bool
	}{
		{"no webhooks configured, alerts disabled", false, false, false},
		{"webhooks configured, alerts enabled", true, true, false},
		{"webhooks configured, alerts disabled", false, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var notifier *alert.Notifier
			if tt.withNotif {
				notifier = newTestNotifier(t)
			}

			var buf bytes.Buffer
			log := slog.New(slog.NewTextHandler(&buf, nil))

			warnIfNotifierInert(log, config.Alerts{Enabled: tt.enabled}, notifier)

			gotWarning := bytes.Contains(buf.Bytes(), []byte("no notifications will be sent"))
			if gotWarning != tt.wantWarning {
				t.Fatalf("warnIfNotifierInert: got warning=%v, want %v (log: %q)", gotWarning, tt.wantWarning, buf.String())
			}
		})
	}
}

func TestAwaitCollector(t *testing.T) {
	t.Run("AC5 stalled collector returns at the deadline", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		done := make(chan struct{}) // never closed

		result := make(chan bool, 1)
		go func() { result <- awaitCollector(ctx, done) }()

		select {
		case got := <-result:
			if got {
				t.Error("awaitCollector = true for a collector that never finished, want false")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("awaitCollector did not return after the context was done")
		}
	})

	t.Run("finished collector", func(t *testing.T) {
		done := make(chan struct{})
		close(done)

		if !awaitCollector(context.Background(), done) {
			t.Error("awaitCollector = false for a finished collector, want true")
		}
	})
}

// mappedField is one collector.Config field compared by
// TestCollectorConfig_MapsFields.
type mappedField struct {
	name string
	got  any
	want any
}

func checkMappedFields(t *testing.T, fields []mappedField) {
	t.Helper()
	for _, f := range fields {
		if f.got != f.want {
			t.Errorf("%s = %v, want %v", f.name, f.got, f.want)
		}
	}
}

// TestCollectorConfig_MapsFields guards the config.Config ->
// collector.Config mapping, in particular that hostname_enabled, the host
// name's privacy opt-out, reaches the collector.
func TestCollectorConfig_MapsFields(t *testing.T) {
	t.Run("AC3 default true reaches the collector", func(t *testing.T) {
		cfg := config.Default()
		cfg.PollIntervalSeconds = 7
		cfg.UpdatesCheckMinutes = 20
		cfg.UpdatesStaleThresholdMinutes = 90
		cfg.HistoryWindowMinutes = 45
		cfg.HistoryPersistEnabled = true
		cfg.DataDir = "/srv/pimonitor-data"
		cfg.ProcessesEnabled = true
		cfg.ProcessesTopN = 9
		cfg.Alerts.ForSeconds = 12
		cfg.Thresholds.CPUWarnPercent = 77
		cfg.OpenHAB = config.OpenHAB{Enabled: "auto", BaseURL: "http://127.0.0.1:8081", APIToken: "tok", PollIntervalSeconds: 90, HistoryWindowHours: 36}
		notifier := newTestNotifier(t)

		got := collectorConfig(cfg, notifier)

		checkMappedFields(t, []mappedField{
			{"HostnameEnabled", got.HostnameEnabled, true},
			{"FastInterval", got.FastInterval, 7 * time.Second},
			{"SlowInterval", got.SlowInterval, 20 * time.Minute},
			{"HistoryCapacity", got.HistoryCapacity, cfg.HistoryCapacity()},
			{"NetworkEnabled", got.NetworkEnabled, true},
			{"HwmonEnabled", got.HwmonEnabled, true},
			{"UpdatesStaleThreshold", got.UpdatesStaleThreshold, 90 * time.Minute},
			{"DistroInfoEnabled", got.DistroInfoEnabled, true},
			{"PiModelEnabled", got.PiModelEnabled, true},
			{"HistoryWindow", got.HistoryWindow, 45 * time.Minute},
			{"AlertsEnabled", got.AlertsEnabled, true},
			{"AlertFor", got.AlertFor, 12 * time.Second},
			{"Thresholds", got.Thresholds, cfg.Thresholds},
			{"Notifier", got.Notifier, notifier},
			{"ProcessesEnabled", got.ProcessesEnabled, true},
			{"ProcessesTopN", got.ProcessesTopN, 9},
			{"PersistPath", got.PersistPath, filepath.Join("/srv/pimonitor-data", "history.bin")},
			{"OpenHAB.Enabled", got.OpenHAB.Enabled, true},
			{"OpenHAB.Always", got.OpenHAB.Always, false},
			{"OpenHAB.BaseURL", got.OpenHAB.BaseURL, "http://127.0.0.1:8081"},
			{"OpenHAB.Token", got.OpenHAB.Token, "tok"},
			{"OpenHAB.Interval", got.OpenHAB.Interval, 90 * time.Second},
			{"OpenHAB.HistoryWindowHours", got.OpenHAB.HistoryWindowHours, 36},
			{"OpenHAB.HistoryCapacity", got.OpenHAB.HistoryCapacity, 1440}, // 36 h at 90 s
		})
	})
	t.Run("AC3 hostname_enabled false reaches the collector", func(t *testing.T) {
		cfg := config.Default()
		cfg.HostnameEnabled = false

		got := collectorConfig(cfg, nil)

		if got.HostnameEnabled {
			t.Fatal("HostnameEnabled = true for hostname_enabled false, want false")
		}
	})
}

func TestRun_ConfigErrorNamesOption_AC1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "listen_addr: 127.0.0.1:0\npoll_interval_seconds: .nan\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	done := make(chan error, 1)

	go func() { done <- run([]string{"-config", path}) }()

	select {
	case err := <-done:
		want := "load config: poll_interval_seconds must be a finite number"
		if err == nil || err.Error() != want {
			t.Fatalf("run error = %v, want %q", err, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not return: the config with poll_interval_seconds: .nan was accepted and the server started")
	}
}

func TestRun_AlertWindowAboveBound_AC3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "listen_addr: 127.0.0.1:0\nalerts:\n  for_seconds: 1e12\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	done := make(chan error, 1)

	go func() { done <- run([]string{"-config", path}) }()

	select {
	case err := <-done:
		want := "load config: alerts.for_seconds must be <= 604800 (got 1e+12)"
		if err == nil || err.Error() != want {
			t.Fatalf("run error = %v, want %q", err, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not return: the config with alerts.for_seconds: 1e12 was accepted and the server started")
	}
}

func TestRun_DurationOptionAboveBound_AC9(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "listen_addr: 127.0.0.1:0\nhistory_window_minutes: 1e12\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	done := make(chan error, 1)

	go func() { done <- run([]string{"-config", path}) }()

	select {
	case err := <-done:
		want := "load config: history_window_minutes must be <= 525600 (got 1e+12)"
		if err == nil || err.Error() != want {
			t.Fatalf("run error = %v, want %q", err, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not return: the config with history_window_minutes: 1e12 was accepted and the server started")
	}
}

func TestServerConfig_OpenHABEnabled_AC9(t *testing.T) {
	tests := []struct {
		enabled string
		want    bool
	}{
		{"auto", true},
		{"AUTO", true},
		{"true", true},
		{"True", true},
		{"false", false},
		{"FALSE", false},
	}
	for _, tc := range tests {
		t.Run("AC9 "+tc.enabled, func(t *testing.T) {
			cfg := config.Default()
			cfg.OpenHAB.Enabled = tc.enabled

			got := serverConfig(cfg, "v1.2.3")

			if got.OpenHABEnabled != tc.want {
				t.Fatalf("OpenHABEnabled = %v for enabled %q, want %v", got.OpenHABEnabled, tc.enabled, tc.want)
			}
		})
	}
}

func TestCollectorConfig_OpenHAB_AC11(t *testing.T) {
	tests := []struct {
		enabled     string
		wantEnabled bool
		wantAlways  bool
	}{
		{"auto", true, false},
		{"Auto", true, false},
		{"true", true, true},
		{"TRUE", true, true},
		{"false", false, false},
		{"False", false, false},
	}
	for _, tc := range tests {
		t.Run("AC11 "+tc.enabled, func(t *testing.T) {
			cfg := config.Default()
			cfg.OpenHAB = config.OpenHAB{Enabled: tc.enabled, BaseURL: "http://localhost:8081", APIToken: "tok", PollIntervalSeconds: 120}

			got := collectorConfig(cfg, nil).OpenHAB

			checkMappedFields(t, openHABMappedFields(got, tc.wantEnabled, tc.wantAlways))
		})
	}
}

func TestCollectorConfig_UPS_AC5(t *testing.T) {
	tests := []struct {
		name        string
		ups         config.UPS
		wantAddress string
	}{
		{"AC5 default is disabled", config.Default().UPS, "localhost:3493"},
		{"AC5 enabled with a name", config.UPS{Enabled: true, Host: "192.168.1.10", Port: 3494, Name: "myups"}, "192.168.1.10:3494"},
		{"AC5 enabled with a bare IPv6 literal", config.UPS{Enabled: true, Host: "fd00::10", Port: 3493}, "[fd00::10]:3493"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.PollIntervalSeconds = 7
			cfg.UPS = tc.ups

			got := collectorConfig(cfg, nil).UPS

			checkMappedFields(t, []mappedField{
				{"UPS.Enabled", got.Enabled, tc.ups.Enabled},
				{"UPS.Address", got.Address, tc.wantAddress},
				{"UPS.Name", got.Name, tc.ups.Name},
				{"UPS.Interval", got.Interval, 7 * time.Second},
				{"UPS.Timeout", got.Timeout, time.Duration(0)}, // zero is the 5 s bound
				{"UPS.Now is nil", got.Now == nil, true},
			})
		})
	}
}

// getBody serves one GET of path and returns the status code and body.
func getBody(h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

func TestClientConfig_NoOpenHABToken_AC8(t *testing.T) {
	const sentinel = "oh.sentinelTOKENvalue.4711"
	cfg := config.Default()
	cfg.OpenHAB.APIToken = sentinel
	coll := collector.New(collectorConfig(cfg, nil), nil)
	h := httpapi.New(coll, serverConfig(cfg, "v1.2.3"), nil, nil).Handler()

	configCode, configBody := getBody(h, "/api/v1/config")
	openhabCode, openhabBody := getBody(h, "/api/v1/openhab")

	if configCode != http.StatusOK || openhabCode != http.StatusOK {
		t.Fatalf("GET /api/v1/config, /api/v1/openhab = %d, %d, want 200, 200", configCode, openhabCode)
	}
	if !strings.Contains(openhabBody, `"api_token_configured":true`) {
		t.Fatalf("GET /api/v1/openhab body = %s, want api_token_configured true", openhabBody)
	}
	if strings.Contains(configBody+openhabBody, sentinel) {
		t.Fatalf("token served: config %s, openhab %s", configBody, openhabBody)
	}
}

// openHABMappedFields lists the openHAB fields collectorConfig must map;
// with the poll disabled only Enabled matters.
func openHABMappedFields(got collector.OpenHABConfig, wantEnabled, wantAlways bool) []mappedField {
	fields := []mappedField{{"OpenHAB.Enabled", got.Enabled, wantEnabled}}
	if !wantEnabled {
		return fields
	}
	return append(fields,
		mappedField{"OpenHAB.Always", got.Always, wantAlways},
		mappedField{"OpenHAB.BaseURL", got.BaseURL, "http://localhost:8081"},
		mappedField{"OpenHAB.Token", got.Token, "tok"},
		mappedField{"OpenHAB.Interval", got.Interval, 120 * time.Second},
	)
}
