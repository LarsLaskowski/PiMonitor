package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/larslaskowski/pimonitor/internal/alert"
	"github.com/larslaskowski/pimonitor/internal/config"
)

// These tests exercise the real Linux metric sources (/proc, /sys) since
// the orchestrator's job is wiring, not reimplementing parser logic
// (already covered by each metric's own unit tests). They are expected to
// run in a Linux CI environment; a missing thermal zone (common in
// containers) is tolerated gracefully rather than failing the test.

// hermeticUpdates points c's apt check at a binary that does not exist, so a
// tick never runs the host's real apt-cache (slow on a runner with large apt
// lists) and the result does not depend on the host.
func hermeticUpdates(c *Collector) *Collector {
	c.updates = &UpdatesCollector{aptCachePath: "/nonexistent/apt-cache", now: time.Now}
	return c
}

func newTestCollector() *Collector {
	return hermeticUpdates(New(Config{
		FastInterval:          time.Second,
		SlowInterval:          time.Minute,
		HistoryCapacity:       10,
		NetworkEnabled:        true,
		HwmonEnabled:          true,
		UpdatesStaleThreshold: time.Hour,
		DistroInfoEnabled:     true,
		PiModelEnabled:        true,
	}, nil))
}

func TestCollector_FastTick_PopulatesSnapshot(t *testing.T) {
	c := newTestCollector()
	ctx := context.Background()

	c.collectSysInfo()
	c.fastTick(ctx)

	snap := c.Snapshot()
	if snap.Timestamp.IsZero() {
		t.Fatal("expected non-zero timestamp after fastTick")
	}
	if snap.Memory.TotalBytes == 0 {
		t.Fatal("expected non-zero MemTotal after fastTick")
	}
	if snap.System.KernelVersion == "" {
		t.Fatal("expected KernelVersion to be populated by collectSysInfo")
	}
}

// TestCollector_Disks_NeverMarshalsAsNull covers issue #70: docs/API.md
// documents disks as reading as an empty array before the first fast tick,
// but a nil []Disk marshals to JSON null, not []. Snapshot.Disks must stay
// a non-nil (possibly empty) slice both before the first tick and after.
func TestCollector_Disks_NeverMarshalsAsNull(t *testing.T) {
	c := newTestCollector()

	assertDisksMarshalsAsEmptyArray := func(t *testing.T, snap Snapshot) {
		t.Helper()
		if snap.Disks == nil {
			t.Fatal("expected Snapshot.Disks to be non-nil")
		}
		b, err := json.Marshal(snap)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if got := string(raw["disks"]); got == "null" {
			t.Fatalf(`expected "disks" to marshal as [], got %s`, got)
		}
	}

	// Before the first fast tick completes.
	assertDisksMarshalsAsEmptyArray(t, c.Snapshot())

	// After a tick.
	c.fastTick(context.Background())
	assertDisksMarshalsAsEmptyArray(t, c.Snapshot())
}

// TestCollector_DiskIO_NeverMarshalsAsNull mirrors
// TestCollector_Disks_NeverMarshalsAsNull: Snapshot.DiskIO must stay a
// non-nil (possibly empty) slice both before the first tick and on the
// first tick itself, which never has a prior /proc/diskstats sample to
// diff against.
func TestCollector_DiskIO_NeverMarshalsAsNull(t *testing.T) {
	c := newTestCollector()

	assertDiskIOMarshalsAsEmptyArray := func(t *testing.T, snap Snapshot) {
		t.Helper()
		if snap.DiskIO == nil {
			t.Fatal("expected Snapshot.DiskIO to be non-nil")
		}
		b, err := json.Marshal(snap)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if got := string(raw["disk_io"]); got == "null" {
			t.Fatalf(`expected "disk_io" to marshal as [], got %s`, got)
		}
	}

	// Before the first fast tick completes.
	assertDiskIOMarshalsAsEmptyArray(t, c.Snapshot())

	// After the first tick, which has no prior sample to diff against.
	c.fastTick(context.Background())
	assertDiskIOMarshalsAsEmptyArray(t, c.Snapshot())
}

// TestCollector_FastTick_DiskCollectionErrorYieldsEmptyNotNilDisks covers
// the failed-collection path directly: DiskCollector.Collect returns
// (nil, err) when /proc/mounts can't be read, and fastTick must still
// normalize that nil into a non-nil empty slice rather than storing it
// verbatim.
func TestCollector_FastTick_DiskCollectionErrorYieldsEmptyNotNilDisks(t *testing.T) {
	c := newTestCollector()
	c.disk = &DiskCollector{
		mountsPath:     "/nonexistent/proc/mounts",
		excludedFSType: defaultExcludedFSTypes,
	}

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if snap.Disks == nil {
		t.Fatal("expected Snapshot.Disks to be non-nil even when disk collection fails")
	}
	if len(snap.Disks) != 0 {
		t.Fatalf("expected 0 disks after a failed collection, got %d", len(snap.Disks))
	}
}

// TestCollector_FastTick_DiskIOCollectionErrorYieldsEmptyNotNilDiskIO mirrors
// the disk-capacity case above for the DiskIOCollector: a failed
// /proc/diskstats read returns (nil, err), and fastTick must still
// normalize that nil into a non-nil empty slice.
func TestCollector_FastTick_DiskIOCollectionErrorYieldsEmptyNotNilDiskIO(t *testing.T) {
	c := newTestCollector()
	c.diskIO = &DiskIOCollector{path: "/nonexistent/proc/diskstats", now: time.Now}

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if snap.DiskIO == nil {
		t.Fatal("expected Snapshot.DiskIO to be non-nil even when disk io collection fails")
	}
	if len(snap.DiskIO) != 0 {
		t.Fatalf("expected 0 disk io devices after a failed collection, got %d", len(snap.DiskIO))
	}
}

// TestCollector_FastTick_TemperatureValid guards Snapshot.TemperatureValid
// (issue #6 review: the Prometheus renderer must be able to tell a
// genuine 0°C reading apart from no reading at all, which a bare zero
// Temperature can't express). It must be true only when the tick's
// temperature collection actually succeeded, mirroring the disk case above
// rather than just reflecting whether Temperature ended up non-zero.
func TestCollector_FastTick_TemperatureValid(t *testing.T) {
	t.Run("no thermal zone", func(t *testing.T) {
		c := newTestCollector()
		c.temp = &TemperatureCollector{zoneGlob: filepath.Join(t.TempDir(), "thermal_zone*")}

		c.fastTick(context.Background())

		snap := c.Snapshot()
		if snap.TemperatureValid {
			t.Fatalf("expected TemperatureValid = false with no thermal zone, got Temperature = %+v", snap.Temperature)
		}
	})

	t.Run("thermal zone present", func(t *testing.T) {
		root := t.TempDir()
		writeThermalZone(t, root, "thermal_zone0", "cpu-thermal", "40000")

		c := newTestCollector()
		c.temp = &TemperatureCollector{zoneGlob: filepath.Join(root, "thermal_zone*")}

		c.fastTick(context.Background())

		snap := c.Snapshot()
		if !snap.TemperatureValid {
			t.Fatal("expected TemperatureValid = true after a successful collection")
		}
		if diffFloat(snap.Temperature.Celsius, 40.0) > 0.001 {
			t.Fatalf("Temperature.Celsius = %v, want 40.0", snap.Temperature.Celsius)
		}
	})
}

func TestCollector_FastTick_BuildsHistory(t *testing.T) {
	c := newTestCollector()
	ctx := context.Background()

	c.collectSysInfo()
	c.fastTick(ctx)
	c.fastTick(ctx)

	hist := c.History()
	if len(hist.MemoryUsedPercent) != 2 {
		t.Fatalf("expected 2 memory history points after 2 ticks, got %d", len(hist.MemoryUsedPercent))
	}
	if len(hist.Load1) != 2 {
		t.Fatalf("expected 2 load1 history points after 2 ticks, got %d", len(hist.Load1))
	}
}

func TestCollector_HistoryGeneration_IncrementsOnFastTick(t *testing.T) {
	c := newTestCollector()
	ctx := context.Background()

	if got := c.HistoryGeneration(); got != 0 {
		t.Fatalf("HistoryGeneration before any tick = %d, want 0", got)
	}

	c.fastTick(ctx)
	if got := c.HistoryGeneration(); got != 1 {
		t.Fatalf("HistoryGeneration after 1 tick = %d, want 1", got)
	}

	c.fastTick(ctx)
	if got := c.HistoryGeneration(); got != 2 {
		t.Fatalf("HistoryGeneration after 2 ticks = %d, want 2", got)
	}
}

func TestCollector_CollectSysInfo_TogglesDistroAndPiModel(t *testing.T) {
	c := New(Config{
		FastInterval:      time.Second,
		SlowInterval:      time.Minute,
		HistoryCapacity:   10,
		DistroInfoEnabled: false,
		PiModelEnabled:    false,
	}, nil)

	c.collectSysInfo()

	snap := c.Snapshot()
	if snap.System.Distribution != "" {
		t.Fatalf("expected Distribution to be cleared when disabled, got %q", snap.System.Distribution)
	}
	if snap.System.PiModel != "" {
		t.Fatalf("expected PiModel to be cleared when disabled, got %q", snap.System.PiModel)
	}
	if snap.System.KernelVersion == "" {
		t.Fatal("expected KernelVersion to remain populated regardless of toggles")
	}
}

func TestCollector_FastTick_NetworkDisabled(t *testing.T) {
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		NetworkEnabled:  false,
	}, nil)

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if snap.Network != nil {
		t.Fatalf("expected no network data when disabled, got %+v", snap.Network)
	}
	hist := c.History()
	if hist.NetworkRxBytesPerSec != nil {
		t.Fatalf("expected no network history when disabled, got %+v", hist.NetworkRxBytesPerSec)
	}
}

// TestCollector_FastTick_Wireless verifies fastTick wires WirelessCollector
// results into Snapshot.Wireless, mirroring the network wiring test above.
func TestCollector_FastTick_Wireless(t *testing.T) {
	c := newTestCollector()
	path := writeWirelessFixture(t, wirelessMultiFixture)
	c.wireless = &WirelessCollector{path: path}

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if len(snap.Wireless) != 2 {
		t.Fatalf("expected 2 wireless interfaces from fixture, got %d: %+v", len(snap.Wireless), snap.Wireless)
	}
	if snap.Wireless[0].Interface != "wlan0" || snap.Wireless[1].Interface != "wlan1" {
		t.Fatalf("unexpected wireless interfaces: %+v", snap.Wireless)
	}
}

// TestCollector_FastTick_Wireless_NoInterfaces verifies that a host with no
// wireless interfaces reports Snapshot.Wireless as nil, so it marshals as
// an omitted field rather than an empty array - unlike Disks/DiskIO,
// fastTick deliberately does not normalize a nil wireless reading to
// []Wireless{} (contrast the s.disks == nil / s.diskIO == nil handling
// just above in fastTick).
func TestCollector_FastTick_Wireless_NoInterfaces(t *testing.T) {
	c := newTestCollector()
	path := writeWirelessFixture(t, wirelessEmptyFixture)
	c.wireless = &WirelessCollector{path: path}

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if snap.Wireless != nil {
		t.Fatalf("expected nil Snapshot.Wireless with no wireless interfaces, got %+v", snap.Wireless)
	}
}

// TestCollector_FastTick_Hwmon verifies fastTick wires HwmonCollector
// results into Snapshot.Sensors, mirroring the wireless wiring test above.
func TestCollector_FastTick_Hwmon(t *testing.T) {
	c := newTestCollector()
	root := t.TempDir()
	chipDir := filepath.Join(root, "hwmon0")
	if err := os.MkdirAll(chipDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", chipDir, err)
	}
	writeTempFile(t, chipDir, "name", "cpu_thermal\n")
	writeTempFile(t, chipDir, "temp1_input", "48600\n")
	c.hwmon = &HwmonCollector{glob: filepath.Join(root, "hwmon*")}

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if len(snap.Sensors) != 1 {
		t.Fatalf("expected 1 sensor from fixture, got %d: %+v", len(snap.Sensors), snap.Sensors)
	}
	if snap.Sensors[0].Chip != "cpu_thermal" || snap.Sensors[0].Celsius != 48.6 {
		t.Fatalf("unexpected sensor: %+v", snap.Sensors[0])
	}
}

// fakeVcgencmdCollector points a Collector's two vcgencmd-backed
// collectors at one fake binary that logs every invocation to countFile,
// so a test can assert both what a tick reads and how many firmware calls
// it costs. The fake answers get_throttled, measure_temp and measure_temp
// pmic the way a Pi 4/5 would.
func fakeVcgencmdCollector(t *testing.T, c *Collector) (countFile string) {
	t.Helper()
	dir := t.TempDir()
	countFile = filepath.Join(dir, "invocations")
	path := writeFakeVcgencmd(t, dir, "fake-vcgencmd", `echo "$@" >> `+countFile+`
if [ "$1" = "get_throttled" ]; then
  echo "throttled=0x0"
elif [ "$2" = "pmic" ]; then
  echo "temp=52.1'C"
else
  echo "temp=42.8'C"
fi`)
	vcg := &vcgencmdRunner{detected: true, path: path}

	zoneRoot := t.TempDir()
	writeThermalZone(t, zoneRoot, "thermal_zone0", "cpu-thermal", "50000")
	c.temp = &TemperatureCollector{
		zonePath: filepath.Join(zoneRoot, "thermal_zone0"),
		zoneType: "cpu-thermal",
		vcg:      vcg,
	}
	c.throttled = &ThrottledCollector{vcg: vcg}
	return countFile
}

// TestCollector_FastTick_PMICTemperature covers issue #56's wiring: the
// PMIC reading collected alongside the GPU/SoC one must reach the
// published snapshot.
func TestCollector_FastTick_PMICTemperature(t *testing.T) {
	c := newTestCollector()
	fakeVcgencmdCollector(t, c)

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if snap.GPUTemperature == nil || snap.GPUTemperature.Celsius != 42.8 {
		t.Fatalf("GPUTemperature = %+v, want Celsius=42.8", snap.GPUTemperature)
	}
	if snap.PMICTemperature == nil || snap.PMICTemperature.Celsius != 52.1 {
		t.Fatalf("PMICTemperature = %+v, want Celsius=52.1", snap.PMICTemperature)
	}
}

// TestWorstCaseTickOverhead_CoversEveryVcgencmdInvocation keeps the
// /healthz staleness budget honest: every vcgencmd call a fast tick makes
// runs sequentially and can each stall for up to vcgencmdTimeout, so
// WorstCaseTickOverhead must budget for all of them. Adding a firmware
// call (issue #56 added `measure_temp pmic`) without widening the constant
// would make /healthz flap on a Pi whose only problem is slow firmware, so
// this counts the invocations rather than trusting the constant's comment.
func TestWorstCaseTickOverhead_CoversEveryVcgencmdInvocation(t *testing.T) {
	c := newTestCollector()
	countFile := fakeVcgencmdCollector(t, c)

	c.fastTick(context.Background())

	logged, err := os.ReadFile(countFile)
	if err != nil {
		t.Fatalf("read vcgencmd invocation log: %v", err)
	}
	invocations := len(strings.Split(strings.TrimSpace(string(logged)), "\n"))
	if want := time.Duration(invocations)*vcgencmdTimeout + defaultStatfsTimeout; WorstCaseTickOverhead < want {
		t.Fatalf("WorstCaseTickOverhead = %v, want at least %v: a fast tick makes %d vcgencmd invocations (%s), each bounded by %v\ninvocations:\n%s",
			WorstCaseTickOverhead, want, invocations, countFile, vcgencmdTimeout, logged)
	}
}

// TestCollector_FastTick_HwmonDisabled verifies that HwmonEnabled: false
// skips hwmon collection entirely, mirroring the network disabled test
// above.
func TestCollector_FastTick_HwmonDisabled(t *testing.T) {
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		HwmonEnabled:    false,
	}, nil)
	root := t.TempDir()
	chipDir := filepath.Join(root, "hwmon0")
	if err := os.MkdirAll(chipDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", chipDir, err)
	}
	writeTempFile(t, chipDir, "temp1_input", "48600\n")
	c.hwmon = &HwmonCollector{glob: filepath.Join(root, "hwmon*")}

	c.fastTick(context.Background())

	snap := c.Snapshot()
	if snap.Sensors != nil {
		t.Fatalf("expected no sensors when hwmon is disabled, got %+v", snap.Sensors)
	}
}

func TestCollector_HistoryCapacityBounded(t *testing.T) {
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 3,
		NetworkEnabled:  false,
	}, nil)

	ctx := context.Background()
	for i := 0; i < 10; i++ {
		c.fastTick(ctx)
	}

	hist := c.History()
	if len(hist.MemoryUsedPercent) != 3 {
		t.Fatalf("expected history bounded to capacity 3, got %d", len(hist.MemoryUsedPercent))
	}
}

func TestCollector_Alerts_DisabledByDefault(t *testing.T) {
	c := newTestCollector()
	c.fastTick(context.Background())

	report := c.Alerts()
	if report.Enabled {
		t.Fatal("expected alerts to be disabled when AlertsEnabled is false")
	}
	if len(report.States) != 0 || len(report.Events) != 0 {
		t.Fatalf("expected empty report when disabled, got %+v", report)
	}
}

func TestCollector_Alerts_EncodesEmptyArrays(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		want    string
	}{
		{"AC1 AC3 alerts disabled", false, `{"enabled":false,"states":[],"events":[]}`},
		{"AC2 AC3 alerts enabled, nothing evaluated", true, `{"enabled":true,"states":[],"events":[]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := New(Config{FastInterval: time.Second, SlowInterval: time.Minute, HistoryCapacity: 10, AlertsEnabled: tc.enabled}, nil)
			got, err := json.Marshal(c.Alerts())
			if err != nil || string(got) != tc.want {
				t.Fatalf("encoded alerts = %s (err %v), want %s", got, err, tc.want)
			}
		})
	}
}

func TestCollector_Alerts_EvaluatedOnFastTick(t *testing.T) {
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		AlertsEnabled:   true,
		AlertFor:        0,
		// Zero thresholds mean every real reading classifies as crit, so the
		// wiring is observable regardless of the host's actual metrics.
		Thresholds: config.Thresholds{},
	}, nil)
	// The first CPU tick has no previous sample and is not evaluated, so the
	// collector ticks twice.
	c.cpu = &CPUCollector{path: writeStatFile(t, procStatFixture1)}

	c.fastTick(context.Background())
	c.fastTick(context.Background())

	report := c.Alerts()
	if !report.Enabled {
		t.Fatal("expected alerts to be enabled")
	}
	// CPU, memory, and swap collection succeed on any Linux CI host, so all
	// three states must be present. (Temperature may be skipped when no
	// thermal zone is available, e.g. in a container, so it is not asserted
	// here.)
	var haveCPU, haveMemory, haveSwap bool
	for _, st := range report.States {
		switch st.Metric {
		case "cpu":
			haveCPU = true
		case "memory":
			haveMemory = true
		case "swap":
			haveSwap = true
		}
	}
	if !haveCPU || !haveMemory || !haveSwap {
		t.Fatalf("expected cpu, memory, and swap alert states, got %+v", report.States)
	}
}

// TestCollector_Processes_DisabledByDefault covers the wiring half of issue
// #16: with ProcessesEnabled left false, slowTick must never touch the
// process collector, so Processes() keeps reporting both rankings empty.
func TestCollector_Processes_DisabledByDefault(t *testing.T) {
	c := newTestCollector()
	c.slowTick(context.Background())

	procs := c.Processes()
	if len(procs.ByCPU) != 0 || len(procs.ByMemory) != 0 {
		t.Fatalf("expected empty rankings while ProcessesEnabled is false, got %+v", procs)
	}
}

// TestCollector_Processes_PopulatedOnSlowTick covers the other half: with
// ProcessesEnabled true, slowTick refreshes Processes() from a fixture
// /proc root (per docs/UNIT_TESTS.md, injected rather than reading the real
// /proc), independent of whatever the updates collector (which shells out
// to apt) does on this tick.
func TestCollector_Processes_PopulatedOnSlowTick(t *testing.T) {
	c := New(Config{
		FastInterval:     time.Second,
		SlowInterval:     time.Minute,
		HistoryCapacity:  10,
		ProcessesEnabled: true,
		ProcessesTopN:    5,
	}, nil)
	dir := t.TempDir()
	writeFakeProcess(t, dir, 100, fakeProcess{comm: "hog", utime: 1000, stime: 200, rssKB: 51200, startTime: 1000})
	c.processes = &ProcessCollector{root: dir, now: time.Now}
	hermeticUpdates(c)

	c.slowTick(context.Background())

	procs := c.Processes()
	if len(procs.ByMemory) != 1 || procs.ByMemory[0].PID != 100 {
		t.Fatalf("Processes().ByMemory = %+v, want the fixture's single pid-100 entry", procs.ByMemory)
	}
}

// TestCollector_Processes_CollectedWhenUpdatesFail pins the reason slowTick
// no longer returns early on an updates-collection failure: process
// collection must still run on a tick where apt fails (a missing/broken
// apt binary, a stale PATH, ...), not be silently skipped as a side effect
// of an unrelated collector's error.
func TestCollector_Processes_CollectedWhenUpdatesFail(t *testing.T) {
	c := New(Config{
		FastInterval:     time.Second,
		SlowInterval:     time.Minute,
		HistoryCapacity:  10,
		ProcessesEnabled: true,
		ProcessesTopN:    5,
	}, nil)
	// aptCachePath is package-private and injectable (see updates_test.go);
	// point it at a path that can never exist so Collect fails (the dpkg
	// status path is empty too) rather than depending on whether this host
	// happens to have apt installed.
	c.updates = &UpdatesCollector{aptCachePath: "/nonexistent/apt-cache", now: time.Now}
	dir := t.TempDir()
	writeFakeProcess(t, dir, 100, fakeProcess{comm: "hog", utime: 1000, stime: 200, rssKB: 51200, startTime: 1000})
	c.processes = &ProcessCollector{root: dir, now: time.Now}

	c.slowTick(context.Background())

	procs := c.Processes()
	if len(procs.ByMemory) != 1 || procs.ByMemory[0].PID != 100 {
		t.Fatalf("Processes().ByMemory = %+v, want process collection to still run despite the updates failure", procs.ByMemory)
	}
}

// TestCollector_Notifier_NotWiredWhenAlertsDisabled ensures a notifier built
// from configured webhooks is never wired in while the alert engine is
// disabled, since a disabled engine never produces events to deliver.
func TestCollector_Notifier_NotWiredWhenAlertsDisabled(t *testing.T) {
	notifier, err := alert.NewNotifier(config.Alerts{
		Webhooks: []config.Webhook{{URL: "http://example.invalid/webhook"}},
	}, nil)
	if err != nil {
		t.Fatalf("NewNotifier: %v", err)
	}
	if notifier == nil {
		t.Fatal("expected a non-nil notifier for a configured webhook")
	}

	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		AlertsEnabled:   false,
		Notifier:        notifier,
	}, nil)

	if c.notifier != nil {
		t.Fatal("expected notifier to stay unwired when AlertsEnabled is false")
	}
}

// TestCollector_EvaluateOpenHABAlerts_Notifies_AC1 pins that the openHAB alert
// hook hands the engine's events to the notifier: a down openHAB with no
// debounce window posts exactly one openhab_down fired event.
func TestCollector_EvaluateOpenHABAlerts_Notifies_AC1(t *testing.T) {
	bodies := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies <- string(data)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	notifier, err := alert.NewNotifier(config.Alerts{Webhooks: []config.Webhook{{URL: srv.URL}}}, nil)
	if err != nil {
		t.Fatalf("NewNotifier: %v", err)
	}
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		AlertsEnabled:   true,
		Notifier:        notifier,
	}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	notifier.Start(ctx)
	defer notifier.Stop()
	defer cancel()

	c.evaluateOpenHABAlerts(alert.OpenHABSample{Timestamp: time.Now(), Installed: true, Down: true})

	select {
	case body := <-bodies:
		if !strings.Contains(body, `"metric":"openhab_down"`) || !strings.Contains(body, `"kind":"fired"`) {
			t.Fatalf("AC1 webhook body = %s, want an openhab_down fired event", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AC1 no webhook POST arrived within 5s")
	}
	select {
	case body := <-bodies:
		t.Fatalf("AC1 unexpected second POST: %s", body)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestEvictStaleSeries(t *testing.T) {
	const window = 3 * time.Second
	now := time.Unix(1_700_000_000, 0)

	tests := []struct {
		name        string
		present     bool
		age         time.Duration
		wantEvicted bool
	}{
		{"present device is kept regardless of sample age", true, 10 * window, false},
		{"absent device within the window is kept", false, window - time.Second, false},
		{"absent device exactly at the window boundary is kept", false, window, false},
		{"absent device past the window boundary is evicted", false, window + time.Nanosecond, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rb := NewRingBuffer[HistoryPoint](3)
			rb.Add(HistoryPoint{Timestamp: now.Add(-tt.age), Value: 1})
			hist := map[string]*RingBuffer[HistoryPoint]{"dev": rb}
			current := map[string]struct{}{}
			if tt.present {
				current["dev"] = struct{}{}
			}

			evictStaleSeries(hist, current, now, window)

			_, ok := hist["dev"]
			if ok == tt.wantEvicted {
				t.Fatalf("evictStaleSeries: entry present = %v, want evicted = %v", ok, tt.wantEvicted)
			}
		})
	}
}

func TestEvictStaleSeries_ZeroWindowDisablesEviction(t *testing.T) {
	rb := NewRingBuffer[HistoryPoint](3)
	rb.Add(HistoryPoint{Timestamp: time.Unix(0, 0), Value: 1})
	hist := map[string]*RingBuffer[HistoryPoint]{"dev": rb}

	evictStaleSeries(hist, map[string]struct{}{}, time.Now(), 0)

	if _, ok := hist["dev"]; !ok {
		t.Fatal("expected a non-positive window to disable eviction")
	}
}

// TestCollector_FastTick_EvictsStaleDeviceSeries drives eviction through the
// production code path (fastTick), rather than calling evictStaleSeries
// directly, so the wiring in fastTick itself — not just the helper — is
// under test.
func TestCollector_FastTick_EvictsStaleDeviceSeries(t *testing.T) {
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 3, // history window = 3s
		NetworkEnabled:  true,
	}, nil)

	// A mountpoint/interface name the host running this test can never
	// actually report, seeded with a sample far outside the history window.
	const goneDevice = "pimonitor-test-gone"
	stale := HistoryPoint{Timestamp: time.Now().Add(-time.Hour), Value: 1}
	for _, m := range []map[string]*RingBuffer[HistoryPoint]{c.diskHist, c.diskIOReadHist, c.diskIOWriteHist, c.rxHist, c.txHist} {
		rb := NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
		rb.Add(stale)
		m[goneDevice] = rb
	}

	c.fastTick(context.Background())

	hist := c.History()
	if _, ok := hist.DiskUsedPercent[goneDevice]; ok {
		t.Fatal("expected fastTick to evict the stale disk series")
	}
	if _, ok := hist.DiskIOReadBytesPerSec[goneDevice]; ok {
		t.Fatal("expected fastTick to evict the stale disk io read series")
	}
	if _, ok := hist.DiskIOWriteBytesPerSec[goneDevice]; ok {
		t.Fatal("expected fastTick to evict the stale disk io write series")
	}
	if _, ok := hist.NetworkRxBytesPerSec[goneDevice]; ok {
		t.Fatal("expected fastTick to evict the stale rx series")
	}
	if _, ok := hist.NetworkTxBytesPerSec[goneDevice]; ok {
		t.Fatal("expected fastTick to evict the stale tx series")
	}
}

// TestCollector_FastTick_KeepsRecentlyMissingDeviceSeries checks the
// counterpart of the eviction rule through the same fastTick path: a device
// missing for a single tick must not lose its history, matching
// DiskCollector.Collect skipping mountpoints that transiently fail to stat.
func TestCollector_FastTick_KeepsRecentlyMissingDeviceSeries(t *testing.T) {
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 3, // history window = 3s
		NetworkEnabled:  true,
	}, nil)

	const flakyDevice = "pimonitor-test-flaky"
	recent := HistoryPoint{Timestamp: time.Now(), Value: 1}
	for _, m := range []map[string]*RingBuffer[HistoryPoint]{c.diskHist, c.diskIOReadHist, c.diskIOWriteHist, c.rxHist, c.txHist} {
		rb := NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
		rb.Add(recent)
		m[flakyDevice] = rb
	}

	c.fastTick(context.Background())

	hist := c.History()
	if _, ok := hist.DiskUsedPercent[flakyDevice]; !ok {
		t.Fatal("expected fastTick to keep a disk series missing for only one tick")
	}
	if _, ok := hist.DiskIOReadBytesPerSec[flakyDevice]; !ok {
		t.Fatal("expected fastTick to keep a disk io read series missing for only one tick")
	}
	if _, ok := hist.DiskIOWriteBytesPerSec[flakyDevice]; !ok {
		t.Fatal("expected fastTick to keep a disk io write series missing for only one tick")
	}
	if _, ok := hist.NetworkRxBytesPerSec[flakyDevice]; !ok {
		t.Fatal("expected fastTick to keep an rx series missing for only one tick")
	}
	if _, ok := hist.NetworkTxBytesPerSec[flakyDevice]; !ok {
		t.Fatal("expected fastTick to keep a tx series missing for only one tick")
	}
}

// TestCollector_FastTick_EvictsWithNonPositiveFastInterval guards against
// the eviction window silently collapsing to zero (which disables eviction,
// see evictStaleSeries) for a Collector constructed with a non-positive
// FastInterval. Run's ticker already defends against this case via
// clampInterval; fastTick's history window must derive from the same
// clamped value rather than the raw, unclamped config field.
func TestCollector_FastTick_EvictsWithNonPositiveFastInterval(t *testing.T) {
	c := New(Config{
		FastInterval:    0, // invalid; clamped to 1s
		SlowInterval:    time.Minute,
		HistoryCapacity: 3, // clamped history window = 3s
	}, nil)

	const goneDevice = "pimonitor-test-gone"
	stale := HistoryPoint{Timestamp: time.Now().Add(-time.Hour), Value: 1}
	rb := NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
	rb.Add(stale)
	c.diskHist[goneDevice] = rb

	c.fastTick(context.Background())

	if _, ok := c.History().DiskUsedPercent[goneDevice]; ok {
		t.Fatal("expected eviction to still apply when FastInterval is non-positive")
	}
}

func TestCollector_Run_StopsOnContextCancel(t *testing.T) {
	c := New(Config{
		FastInterval:    10 * time.Millisecond,
		SlowInterval:    time.Hour,
		HistoryCapacity: 10,
		NetworkEnabled:  false,
	}, nil)
	hermeticUpdates(c)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		c.Run(ctx)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after context cancellation")
	}

	if c.Snapshot().Timestamp.IsZero() {
		t.Fatal("expected at least one tick to have run before cancellation")
	}
}

// historySinceFixture is a History whose series all sample at the same
// three timestamps (base, +5s, +10s), the way a fastTick records them,
// plus a device that only appears at the last of those.
func historySinceFixture(base time.Time) History {
	pts := func(offsets ...time.Duration) []HistoryPoint {
		out := make([]HistoryPoint, len(offsets))
		for i, off := range offsets {
			out[i] = HistoryPoint{Timestamp: base.Add(off), Value: float64(i) + 0.5}
		}
		return out
	}
	return History{
		CPUPercent:        pts(0, 5*time.Second, 10*time.Second),
		Load1:             pts(0, 5*time.Second, 10*time.Second),
		Load5:             pts(0, 5*time.Second, 10*time.Second),
		Load15:            pts(0, 5*time.Second, 10*time.Second),
		Temperature:       pts(0, 5*time.Second, 10*time.Second),
		MemoryUsedPercent: pts(0, 5*time.Second, 10*time.Second),
		SwapUsedPercent:   pts(0, 5*time.Second, 10*time.Second),
		DiskUsedPercent: map[string][]HistoryPoint{
			"/":     pts(0, 5*time.Second, 10*time.Second),
			"/boot": pts(0),
		},
		DiskIOReadBytesPerSec: map[string][]HistoryPoint{
			"mmcblk0": pts(0, 5*time.Second, 10*time.Second),
		},
		DiskIOWriteBytesPerSec: map[string][]HistoryPoint{
			"mmcblk0": pts(0, 5*time.Second, 10*time.Second),
		},
		NetworkRxBytesPerSec: map[string][]HistoryPoint{
			"eth0": pts(0, 5*time.Second, 10*time.Second),
		},
		NetworkTxBytesPerSec: map[string][]HistoryPoint{
			"eth0": pts(0, 5*time.Second, 10*time.Second),
		},
	}
}

func TestHistorySince_ReturnsOnlyNewerPoints(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	got := historySinceFixture(base).Since(base.Add(2 * time.Second))

	if len(got.CPUPercent) != 2 {
		t.Fatalf("CPUPercent = %d points, want 2", len(got.CPUPercent))
	}
	if !got.CPUPercent[0].Timestamp.Equal(base.Add(5 * time.Second)) {
		t.Fatalf("oldest returned point = %v, want %v", got.CPUPercent[0].Timestamp, base.Add(5*time.Second))
	}
	// Every scalar series is filtered, not just the first one.
	for name, points := range map[string][]HistoryPoint{
		"load1":               got.Load1,
		"load5":               got.Load5,
		"load15":              got.Load15,
		"temperature":         got.Temperature,
		"memory_used_percent": got.MemoryUsedPercent,
		"swap_used_percent":   got.SwapUsedPercent,
	} {
		if len(points) != 2 {
			t.Errorf("%s = %d points, want 2", name, len(points))
		}
	}
}

// TestHistorySince_ExcludesExactBoundary pins the strictly-newer rule: a
// client that passes back the timestamp of the newest point it holds must
// not be handed that same point again.
func TestHistorySince_ExcludesExactBoundary(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	got := historySinceFixture(base).Since(base.Add(5 * time.Second))

	if len(got.CPUPercent) != 1 {
		t.Fatalf("CPUPercent = %d points, want 1 (the boundary point must be excluded)", len(got.CPUPercent))
	}
	if !got.CPUPercent[0].Timestamp.Equal(base.Add(10 * time.Second)) {
		t.Fatalf("returned point = %v, want %v", got.CPUPercent[0].Timestamp, base.Add(10*time.Second))
	}
}

// TestHistorySince_FiltersDevicesIndependently covers the per-device rule:
// each key is filtered on its own, and a device left with no points is
// dropped rather than serialised as an empty array.
func TestHistorySince_FiltersDevicesIndependently(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	got := historySinceFixture(base).Since(base.Add(2 * time.Second))

	if len(got.DiskUsedPercent) != 1 {
		t.Fatalf("DiskUsedPercent has %d devices, want 1: %+v", len(got.DiskUsedPercent), got.DiskUsedPercent)
	}
	if _, ok := got.DiskUsedPercent["/boot"]; ok {
		t.Fatal("expected /boot (no points newer than since) to be omitted entirely")
	}
	if len(got.DiskUsedPercent["/"]) != 2 {
		t.Fatalf(`DiskUsedPercent["/"] = %d points, want 2`, len(got.DiskUsedPercent["/"]))
	}
	if len(got.NetworkRxBytesPerSec["eth0"]) != 2 || len(got.NetworkTxBytesPerSec["eth0"]) != 2 {
		t.Fatalf("network series not filtered: rx=%+v tx=%+v", got.NetworkRxBytesPerSec, got.NetworkTxBytesPerSec)
	}
	if len(got.DiskIOReadBytesPerSec["mmcblk0"]) != 2 || len(got.DiskIOWriteBytesPerSec["mmcblk0"]) != 2 {
		t.Fatalf("disk io series not filtered: read=%+v write=%+v", got.DiskIOReadBytesPerSec, got.DiskIOWriteBytesPerSec)
	}
}

func TestHistorySince_NewerThanEverySampleIsEmpty(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	got := historySinceFixture(base).Since(base.Add(time.Hour))

	if len(got.CPUPercent) != 0 {
		t.Fatalf("CPUPercent = %d points, want 0", len(got.CPUPercent))
	}
	if got.CPUPercent == nil {
		t.Fatal("expected an empty (but non-nil) series so it encodes as [] rather than null")
	}
	if got.DiskUsedPercent != nil || got.NetworkRxBytesPerSec != nil || got.NetworkTxBytesPerSec != nil ||
		got.DiskIOReadBytesPerSec != nil || got.DiskIOWriteBytesPerSec != nil {
		t.Fatalf("expected all device maps to be omitted: %+v", got)
	}
}

func TestHistorySince_OlderThanWholeWindowReturnsEverything(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	full := historySinceFixture(base)
	got := full.Since(base.Add(-time.Hour))

	if len(got.CPUPercent) != len(full.CPUPercent) {
		t.Fatalf("CPUPercent = %d points, want the full %d", len(got.CPUPercent), len(full.CPUPercent))
	}
	if len(got.DiskUsedPercent) != len(full.DiskUsedPercent) {
		t.Fatalf("DiskUsedPercent = %d devices, want the full %d", len(got.DiskUsedPercent), len(full.DiskUsedPercent))
	}
}

// TestHistorySince_ZeroTimeReturnsUnchanged covers the handler's
// no-?since= path, which relies on a zero time meaning "everything".
func TestHistorySince_ZeroTimeReturnsUnchanged(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	full := historySinceFixture(base)
	got := full.Since(time.Time{})

	if len(got.CPUPercent) != len(full.CPUPercent) || len(got.DiskUsedPercent) != len(full.DiskUsedPercent) {
		t.Fatalf("zero since changed the history: %+v", got)
	}
}

// TestHistorySince_DoesNotMutateSource guards the aliasing Since documents:
// the returned series share the source's backing arrays, so filtering must
// stay read-only for the cached copy the HTTP layer keeps.
func TestHistorySince_DoesNotMutateSource(t *testing.T) {
	base := time.Date(2026, 7, 12, 18, 0, 0, 0, time.UTC)
	full := historySinceFixture(base)

	_ = full.Since(base.Add(5 * time.Second))

	if len(full.CPUPercent) != 3 || len(full.DiskUsedPercent) != 2 {
		t.Fatalf("source history changed: cpu=%d disks=%d", len(full.CPUPercent), len(full.DiskUsedPercent))
	}
	if !full.CPUPercent[0].Timestamp.Equal(base) {
		t.Fatalf("source series start = %v, want %v", full.CPUPercent[0].Timestamp, base)
	}
}

// TestCollector_FastTick_ThrottledFailureLoggedOnce covers issue #176: a
// vcgencmd get_throttled that fails identically on every fast tick must
// produce one WARN line, not one per poll.
func TestCollector_FastTick_ThrottledFailureLoggedOnce(t *testing.T) {
	c := newTestCollector()
	log, buf := newCapturingLogger()
	c.log = log
	dir := t.TempDir()
	path := writeFakeVcgencmd(t, dir, "fake-vcgencmd", `echo "Can't open device file: /dev/vcio_gencmd"; exit 255`)
	c.throttled = NewThrottledCollector(&vcgencmdRunner{detected: true, path: path})

	for range 3 {
		c.collectFastTickSamples(context.Background())
	}

	out := buf.String()
	if got := countLogLines(out, "WARN", "throttled state collection failed"); got != 1 {
		t.Fatalf("WARN lines = %d, want 1; log:\n%s", got, out)
	}
	if !strings.Contains(out, "/dev/vcio_gencmd") {
		t.Fatalf("WARN line should carry vcgencmd's failure message; log:\n%s", out)
	}
}

// TestCollector_SlowTick_PiholeIndependentOfUpdates pins that the Pi-hole
// state is refreshed on the slow tick even when the apt check fails, and
// that it lands in its own snapshot field rather than in Updates.
func TestCollector_SlowTick_PiholeIndependentOfUpdates(t *testing.T) {
	c := newTestCollector()
	c.updates = &UpdatesCollector{aptCachePath: "/nonexistent/apt-cache", now: time.Now}
	c.pihole = newTestPiholeCollector(t, true, piholeVersionsCoreAndFTLUpdate, time.Now())

	c.slowTick(context.Background())

	snap := c.Snapshot()
	if !snap.Pihole.Installed || !snap.Pihole.UpdateAvailable {
		t.Fatalf("Snapshot().Pihole = %+v, want installed with an update available", snap.Pihole)
	}
	if snap.Updates.Count != 0 {
		t.Fatalf("Snapshot().Updates.Count = %d, want Pi-hole updates kept out of the apt count", snap.Updates.Count)
	}
}

// TestCollector_SlowTick_UpdatesFailureKeepsPreviousResult pins that a failed
// apt check keeps the last successful Updates with its CheckedAt, logs the
// warning, and leaves the zero values before a first success.
func TestCollector_SlowTick_UpdatesFailureKeepsPreviousResult(t *testing.T) {
	newTickCollector := func(t *testing.T, env *aptTestEnv, stub string, clock *time.Time) (*Collector, *bytes.Buffer) {
		t.Helper()
		log, buf := newCapturingLogger()
		c := New(Config{FastInterval: time.Second, SlowInterval: time.Minute, HistoryCapacity: 10}, log)
		uc := env.collector(stub)
		uc.now = func() time.Time { return *clock }
		c.updates = uc
		return c, buf
	}

	t.Run("AC4 failure keeps the previous result and its checked_at", func(t *testing.T) {
		env := newAptTestEnv(t)
		stub := env.stub(t, env.printFixture())
		clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
		first := clock
		c, buf := newTickCollector(t, env, stub, &clock)
		c.slowTick(context.Background())
		if got := c.Snapshot().Updates; got.Count != aptSampleUpgradeCount || !got.CheckedAt.Equal(first) {
			t.Fatalf("Updates after the first tick = count %d, checked_at %v; want %d, %v", got.Count, got.CheckedAt, aptSampleUpgradeCount, first)
		}

		env.stub(t, "exit 1")
		clock = first.Add(time.Hour)
		c.slowTick(context.Background())

		got := c.Snapshot().Updates
		if got.Count != aptSampleUpgradeCount || len(got.Packages) != aptSampleUpgradeCount || !got.CheckedAt.Equal(first) {
			t.Fatalf("Updates after the failed tick = count %d, %d packages, checked_at %v; want the first result (%d, checked_at %v)",
				got.Count, len(got.Packages), got.CheckedAt, aptSampleUpgradeCount, first)
		}
		if n := countLogLines(buf.String(), "WARN", "updates collection failed"); n != 1 {
			t.Fatalf("WARN lines %q = %d, want 1; log:\n%s", "updates collection failed", n, buf.String())
		}
	})

	t.Run("AC4 failure before a first success keeps the zero values", func(t *testing.T) {
		env := newAptTestEnv(t)
		stub := env.stub(t, "exit 1")
		clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
		c, buf := newTickCollector(t, env, stub, &clock)

		c.slowTick(context.Background())

		got := c.Snapshot().Updates
		if got.Count != 0 || len(got.Packages) != 0 || !got.CheckedAt.IsZero() {
			t.Fatalf("Updates after a failed first tick = count %d, %d packages, checked_at %v; want the zero values",
				got.Count, len(got.Packages), got.CheckedAt)
		}
		if n := countLogLines(buf.String(), "WARN", "updates collection failed"); n != 1 {
			t.Fatalf("WARN lines %q = %d, want 1; log:\n%s", "updates collection failed", n, buf.String())
		}
	})
}

// aptStatusCollector returns a collector whose apt check runs stub with the
// clock read from clock.
func aptStatusCollector(t *testing.T, env *aptTestEnv, stub string, clock *time.Time) *Collector {
	t.Helper()
	log, _ := newCapturingLogger()
	c := New(Config{FastInterval: time.Second, SlowInterval: time.Minute, HistoryCapacity: 10}, log)
	uc := env.collector(stub)
	uc.now = func() time.Time { return *clock }
	c.updates = uc
	return c
}

// TestCollector_SlowTick_UpdatesCheckStatus pins the check_status of the
// updates snapshot: not_checked from New, ok with each successful check,
// failed after a failure with the last result kept.
func TestCollector_SlowTick_UpdatesCheckStatus(t *testing.T) {
	t.Run("AC1 not_checked before any check", testUpdatesNotCheckedBeforeAnyCheck)
	t.Run("AC1 ok after a successful check", testUpdatesOKAfterSuccessfulCheck)
	t.Run("AC1 failed after a success keeps the result", testUpdatesFailedAfterSuccessKeepsResult)
	t.Run("AC1 failed before any success keeps the zero values", testUpdatesFailedBeforeSuccessKeepsZero)
	t.Run("AC1 ok again after a failure", testUpdatesOKAgainAfterFailure)
}

// updatesTestStart is the clock reading the updates status tests start from.
func updatesTestStart() time.Time {
	return time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
}

// expectUpdatesStatus fails t when the check_status of got is not want.
func expectUpdatesStatus(t *testing.T, got Updates, want string) {
	t.Helper()
	if got.CheckStatus != want {
		t.Errorf("CheckStatus = %q, want %q", got.CheckStatus, want)
	}
}

// expectUpdatesCount fails t when got does not hold count packages checked at
// checkedAt.
func expectUpdatesCount(t *testing.T, got Updates, count int, checkedAt time.Time) {
	t.Helper()
	if got.Count != count || !got.CheckedAt.Equal(checkedAt) {
		t.Errorf("Updates = count %d, checked_at %v; want %d, %v", got.Count, got.CheckedAt, count, checkedAt)
	}
}

func testUpdatesNotCheckedBeforeAnyCheck(t *testing.T) {
	c := newTestCollector()
	got := c.Snapshot().Updates
	expectUpdatesStatus(t, got, UpdatesCheckNotChecked)
	if got.Count != 0 || len(got.Packages) != 0 || !got.CheckedAt.IsZero() {
		t.Errorf("Updates after New = %+v, want the zero result", got)
	}
}

func testUpdatesOKAfterSuccessfulCheck(t *testing.T) {
	start := updatesTestStart()
	env := newAptTestEnv(t)
	clock := start
	c := aptStatusCollector(t, env, env.stub(t, env.printFixture()), &clock)

	c.slowTick(context.Background())

	got := c.Snapshot().Updates
	expectUpdatesStatus(t, got, UpdatesCheckOK)
	expectUpdatesCount(t, got, aptSampleUpgradeCount, start)
}

func testUpdatesFailedAfterSuccessKeepsResult(t *testing.T) {
	start := updatesTestStart()
	env := newAptTestEnv(t)
	clock := start
	c := aptStatusCollector(t, env, env.stub(t, env.printFixture()), &clock)
	c.slowTick(context.Background())
	first := c.Snapshot().Updates

	env.stub(t, "exit 1")
	clock = start.Add(time.Hour)
	c.slowTick(context.Background())

	got := c.Snapshot().Updates
	expectUpdatesStatus(t, got, UpdatesCheckFailed)
	got.CheckStatus = first.CheckStatus
	if !reflect.DeepEqual(got, first) {
		t.Errorf("Updates after the failure = %+v, want the first result %+v", got, first)
	}
	if first.Count != aptSampleUpgradeCount || len(first.Packages) != aptSampleUpgradeCount {
		t.Errorf("first result = count %d, %d packages, want %d", first.Count, len(first.Packages), aptSampleUpgradeCount)
	}
}

func testUpdatesFailedBeforeSuccessKeepsZero(t *testing.T) {
	env := newAptTestEnv(t)
	clock := updatesTestStart()
	c := aptStatusCollector(t, env, env.stub(t, "exit 1"), &clock)

	c.slowTick(context.Background())

	got := c.Snapshot().Updates
	expectUpdatesStatus(t, got, UpdatesCheckFailed)
	if got.Count != 0 || len(got.Packages) != 0 || !got.CheckedAt.IsZero() || got.Stale || got.CacheAgeSeconds != 0 {
		t.Errorf("Updates = %+v, want the zero result with only the status set", got)
	}
}

func testUpdatesOKAgainAfterFailure(t *testing.T) {
	start := updatesTestStart()
	env := newAptTestEnv(t)
	clock := start
	c := aptStatusCollector(t, env, env.stub(t, "exit 1"), &clock)
	c.slowTick(context.Background())

	env.stub(t, env.printFixture())
	clock = start.Add(time.Hour)
	c.slowTick(context.Background())

	got := c.Snapshot().Updates
	expectUpdatesStatus(t, got, UpdatesCheckOK)
	expectUpdatesCount(t, got, aptSampleUpgradeCount, clock)
}

// updatesStatusViolation names how u breaks the status/result pairing, or
// returns "" when it holds.
func updatesStatusViolation(u Updates) string {
	switch u.CheckStatus {
	case UpdatesCheckOK:
		if u.CheckedAt.IsZero() {
			return "ok with a zero checked_at"
		}
	case UpdatesCheckNotChecked:
		if !u.CheckedAt.IsZero() {
			return "not_checked with a non-zero checked_at"
		}
	case UpdatesCheckFailed:
	default:
		return "check_status " + strconv.Quote(u.CheckStatus) + " is none of the three values"
	}
	return ""
}

// TestCollector_SlowTick_UpdatesStatusMatchesResult runs slow ticks that
// alternate success and failure while a goroutine reads snapshots; run under
// -race.
func TestCollector_SlowTick_UpdatesStatusMatchesResult(t *testing.T) {
	t.Run("AC2 snapshot never mixes status and result", testUpdatesSnapshotNeverMixes)
}

func testUpdatesSnapshotNeverMixes(t *testing.T) {
	env := newAptTestEnv(t)
	clock := updatesTestStart()
	c := aptStatusCollector(t, env, env.stub(t, "exit 1"), &clock)

	stop := make(chan struct{})
	violations := make(chan string, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		readUpdatesUntilStop(c, stop, violations)
	}()

	alternateSlowTicks(t, env, c, 8)
	close(stop)
	wg.Wait()

	select {
	case v := <-violations:
		t.Fatalf("a read saw %s", v)
	default:
	}
	if v := updatesStatusViolation(c.Snapshot().Updates); v != "" {
		t.Fatalf("final snapshot has %s", v)
	}
}

// readUpdatesUntilStop reads the updates snapshot of c until stop is closed,
// sending the first violation it sees on violations.
func readUpdatesUntilStop(c *Collector, stop <-chan struct{}, violations chan<- string) {
	for {
		select {
		case <-stop:
			return
		default:
		}
		if v := updatesStatusViolation(c.Snapshot().Updates); v != "" {
			violations <- v
			return
		}
	}
}

// alternateSlowTicks runs n slow ticks: the even ones with a successful apt
// check, the odd ones with a failing one.
func alternateSlowTicks(t *testing.T, env *aptTestEnv, c *Collector, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			env.stub(t, env.printFixture())
		} else {
			env.stub(t, "exit 1")
		}
		c.slowTick(context.Background())
	}
}

// TestCollector_SlowTick_PiholeErrorKeepsPreviousState pins that a failed
// Pi-hole read keeps the last good state instead of reporting Pi-hole as
// uninstalled.
func TestCollector_SlowTick_PiholeErrorKeepsPreviousState(t *testing.T) {
	c := newTestCollector()
	c.updates = &UpdatesCollector{aptCachePath: "/nonexistent/apt-cache", now: time.Now}
	c.pihole = newTestPiholeCollector(t, true, piholeVersionsUpToDate, time.Now())
	c.slowTick(context.Background())

	overwriteTempFile(t, c.pihole.versionsPath, "garbage\n")
	c.slowTick(context.Background())

	if snap := c.Snapshot(); !snap.Pihole.Installed {
		t.Fatalf("Snapshot().Pihole = %+v, want the previous installed state kept", snap.Pihole)
	}
}

// optionalSourceEnv wires a Collector whose every optional hardware source
// (thermal zone, vcgencmd, wireless, hwmon, cpufreq) points at a fixture
// location that starts out empty, so a test decides which source is present
// and the host's real /sys, /proc/net/wireless and PATH add no log lines.
type optionalSourceEnv struct {
	c        *Collector
	buf      *bytes.Buffer
	zoneRoot string
	wireless string
	hwmon    string
	cpuFreq  string
	binDir   string
	now      time.Time
}

func newOptionalSourceEnv(t *testing.T) *optionalSourceEnv {
	t.Helper()
	e := &optionalSourceEnv{
		zoneRoot: t.TempDir(),
		wireless: filepath.Join(t.TempDir(), "wireless"),
		hwmon:    t.TempDir(),
		cpuFreq:  t.TempDir(),
		binDir:   t.TempDir(),
		now:      time.Unix(1_700_000_000, 0),
	}
	t.Setenv("PATH", e.binDir)
	clock := func() time.Time { return e.now }
	vcg := &vcgencmdRunner{now: clock, lastDetect: e.now}

	c := newTestCollector()
	c.log, e.buf = newCapturingLogger()
	c.temp = &TemperatureCollector{
		zoneGlob:       filepath.Join(e.zoneRoot, "thermal_zone*"),
		now:            clock,
		lastZoneDetect: e.now,
		vcg:            vcg,
	}
	c.throttled = &ThrottledCollector{vcg: vcg}
	c.wireless = &WirelessCollector{path: e.wireless}
	c.hwmon = &HwmonCollector{glob: filepath.Join(e.hwmon, "hwmon*")}
	c.cpuFreq = &CPUFreqCollector{glob: filepath.Join(e.cpuFreq, "cpu[0-9]*", "cpufreq")}
	c.memory = &MemoryCollector{path: writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture)}
	c.uptime = &UptimeCollector{path: writeTempFile(t, t.TempDir(), "uptime", "12345.67 54321.00\n")}
	e.c = c
	return e
}

// tick runs n fast ticks and advances the clock past the re-detection
// interval before each, so a source that appeared is found on the next tick.
func (e *optionalSourceEnv) tick(n int) {
	for range n {
		e.now = e.now.Add(detectRetryInterval + time.Second)
		e.c.fastTick(context.Background())
	}
}

func (e *optionalSourceEnv) installVcgencmd(t *testing.T) {
	t.Helper()
	writeFakeVcgencmd(t, e.binDir, "vcgencmd", `if [ "$1" = "get_throttled" ]; then
  echo "throttled=0x0"
elif [ "$2" = "pmic" ]; then
  echo "temp=52.1'C"
else
  echo "temp=42.8'C"
fi`)
}

func (e *optionalSourceEnv) addThermalZone(t *testing.T) {
	t.Helper()
	writeThermalZone(t, e.zoneRoot, "thermal_zone0", "cpu-thermal", "50000")
}

func (e *optionalSourceEnv) addWireless(t *testing.T) {
	t.Helper()
	overwriteTempFile(t, e.wireless, wirelessFixture)
}

func (e *optionalSourceEnv) addHwmon(t *testing.T) {
	t.Helper()
	chip := writeHwmonChip(t, e.hwmon, "hwmon0", "nvme")
	writeHwmonChannel(t, chip, 1, "40000", "Composite")
}

func (e *optionalSourceEnv) addCPUFreq(t *testing.T) {
	t.Helper()
	writeCPUFreqCore(t, e.cpuFreq, 0, "600000", "ondemand")
}

// assertLoggedOnceThenRecovered checks the log-once contract for msg after
// ticks missing ticks and one recovered tick: one WARN, one DEBUG per further
// tick, exactly one INFO "<msg>: recovered", and no second recovery line
// after one more healthy tick.
func (e *optionalSourceEnv) assertLoggedOnceThenRecovered(t *testing.T, msg string, missingTicks int) {
	t.Helper()
	warnKey := `msg="` + msg + `"`
	recKey := `msg="` + msg + `: recovered"`
	out := e.buf.String()
	if got := countLogLines(out, "WARN", warnKey); got != 1 {
		t.Fatalf("%s: WARN lines = %d, want 1; log:\n%s", msg, got, out)
	}
	if got := countLogLines(out, "DEBUG", warnKey); got != missingTicks-1 {
		t.Fatalf("%s: DEBUG lines = %d, want %d; log:\n%s", msg, got, missingTicks-1, out)
	}
	if got := countLogLines(out, "INFO", recKey); got != 0 {
		t.Fatalf("%s: recovered lines before recovery = %d, want 0; log:\n%s", msg, got, out)
	}
}

func (e *optionalSourceEnv) assertRecoveredOnce(t *testing.T, msg string) {
	t.Helper()
	out := e.buf.String()
	recKey := `msg="` + msg + `: recovered"`
	if got := countLogLines(out, "INFO", recKey); got != 1 {
		t.Fatalf("%s: recovered lines = %d, want 1; log:\n%s", msg, got, out)
	}
	e.tick(1)
	if got := countLogLines(e.buf.String(), "INFO", recKey); got != 1 {
		t.Fatalf("%s: recovered lines after another healthy tick = %d, want 1; log:\n%s", msg, got, e.buf.String())
	}
}

// optionalSourceTicks is the number of consecutive missing-source ticks the
// log-once subtests run.
const optionalSourceTicks = 3

// TestCollector_FastTick_OptionalSourceLoggedOnce covers issue #197: a
// missing optional source is logged once under its own message, repeats go to
// DEBUG, and the source appearing later logs one recovery line.
func TestCollector_FastTick_OptionalSourceLoggedOnce(t *testing.T) {
	t.Run("AC1 missing thermal zone", testOptionalSourceLoggedOnceAC1MissingThermalZone)
	t.Run("AC2 vcgencmd", testOptionalSourceLoggedOnceAC2Vcgencmd)
	t.Run("AC2 wireless", testOptionalSourceLoggedOnceAC2Wireless)
	t.Run("AC2 hwmon", testOptionalSourceLoggedOnceAC2Hwmon)
	t.Run("AC2 cpufreq", testOptionalSourceLoggedOnceAC2CPUFreq)
	t.Run("AC2 hwmon disabled logs nothing", testOptionalSourceLoggedOnceAC2HwmonDisabled)
}

func testOptionalSourceLoggedOnceAC1MissingThermalZone(t *testing.T) {
	e := newOptionalSourceEnv(t)

	e.tick(optionalSourceTicks)
	e.assertLoggedOnceThenRecovered(t, "temperature collection failed", optionalSourceTicks)
	e.addThermalZone(t)
	e.tick(1)

	e.assertRecoveredOnce(t, "temperature collection failed")
	if got := e.c.latest.TemperatureValid; !got {
		t.Fatalf("TemperatureValid = %v after the zone appeared, want true", got)
	}
}

func testOptionalSourceLoggedOnceAC2Vcgencmd(t *testing.T) {
	e := newOptionalSourceEnv(t)
	msgs := []string{
		"gpu temperature collection failed",
		"pmic temperature collection failed",
		"throttled state collection failed",
	}

	e.tick(optionalSourceTicks)
	for _, msg := range msgs {
		e.assertLoggedOnceThenRecovered(t, msg, optionalSourceTicks)
	}
	if snap := e.c.latest; snap.GPUTemperature != nil || snap.PMICTemperature != nil || snap.Throttled != nil {
		t.Fatalf("snapshot = gpu %+v pmic %+v throttled %+v, want all omitted without vcgencmd",
			snap.GPUTemperature, snap.PMICTemperature, snap.Throttled)
	}
	e.installVcgencmd(t)
	e.tick(1)

	for _, msg := range msgs {
		e.assertRecoveredOnce(t, msg)
	}
	if snap := e.c.latest; snap.GPUTemperature == nil || snap.PMICTemperature == nil || snap.Throttled == nil {
		t.Fatalf("snapshot = gpu %+v pmic %+v throttled %+v, want all reported once vcgencmd exists",
			snap.GPUTemperature, snap.PMICTemperature, snap.Throttled)
	}
}

func testOptionalSourceLoggedOnceAC2Wireless(t *testing.T) {
	e := newOptionalSourceEnv(t)

	e.tick(optionalSourceTicks)
	e.assertLoggedOnceThenRecovered(t, "wireless collection failed", optionalSourceTicks)
	if got := e.c.latest.Wireless; len(got) != 0 {
		t.Fatalf("Wireless = %+v, want omitted without /proc/net/wireless", got)
	}
	e.addWireless(t)
	e.tick(1)

	e.assertRecoveredOnce(t, "wireless collection failed")
	if got := e.c.latest.Wireless; len(got) != 1 {
		t.Fatalf("Wireless = %+v, want one interface after the file appeared", got)
	}
}

func testOptionalSourceLoggedOnceAC2Hwmon(t *testing.T) {
	e := newOptionalSourceEnv(t)

	e.tick(optionalSourceTicks)
	e.assertLoggedOnceThenRecovered(t, "hwmon sensor collection failed", optionalSourceTicks)
	if got := e.c.latest.Sensors; len(got) != 0 {
		t.Fatalf("Sensors = %+v, want omitted without hwmon chips", got)
	}
	e.addHwmon(t)
	e.tick(1)

	e.assertRecoveredOnce(t, "hwmon sensor collection failed")
	if got := e.c.latest.Sensors; len(got) != 1 {
		t.Fatalf("Sensors = %+v, want one sensor after the chip appeared", got)
	}
}

func testOptionalSourceLoggedOnceAC2CPUFreq(t *testing.T) {
	e := newOptionalSourceEnv(t)

	e.tick(optionalSourceTicks)
	e.assertLoggedOnceThenRecovered(t, "cpu frequency collection failed", optionalSourceTicks)
	if got := e.c.latest.CPUFrequency; len(got) != 0 {
		t.Fatalf("CPUFrequency = %+v, want omitted without a cpufreq directory", got)
	}
	e.addCPUFreq(t)
	e.tick(1)

	e.assertRecoveredOnce(t, "cpu frequency collection failed")
	if got := e.c.latest.CPUFrequency; len(got) != 1 {
		t.Fatalf("CPUFrequency = %+v, want one core after the directory appeared", got)
	}
}

func testOptionalSourceLoggedOnceAC2HwmonDisabled(t *testing.T) {
	e := newOptionalSourceEnv(t)
	e.c.cfg.HwmonEnabled = false

	e.tick(optionalSourceTicks)

	if out := e.buf.String(); strings.Contains(out, "hwmon sensor collection failed") {
		t.Fatalf("log mentions hwmon with hwmon_enabled off, want nothing; log:\n%s", out)
	}
	if got := e.c.latest.Sensors; len(got) != 0 {
		t.Fatalf("Sensors = %+v, want omitted with hwmon_enabled off", got)
	}
}

// TestCollector_FastTick_AllOptionalSourcesMissing_AC4 pins that a tick with
// every optional source absent completes and still reports the mandatory
// memory and uptime readings.
func TestCollector_FastTick_AllOptionalSourcesMissing_AC4(t *testing.T) {
	e := newOptionalSourceEnv(t)

	e.tick(2)

	snap := e.c.Snapshot()
	if snap.Memory.TotalBytes != 1000000*1024 {
		t.Errorf("Memory.TotalBytes = %d, want %d from the fixture", snap.Memory.TotalBytes, 1000000*1024)
	}
	if diffFloat(snap.UptimeSeconds, 12345.67) > 0.001 {
		t.Errorf("UptimeSeconds = %v, want 12345.67 from the fixture", snap.UptimeSeconds)
	}
	if snap.TemperatureValid {
		t.Error("TemperatureValid = true, want false without a thermal zone")
	}
	if snap.GPUTemperature != nil || snap.PMICTemperature != nil || snap.Throttled != nil {
		t.Errorf("snapshot = gpu %+v pmic %+v throttled %+v, want all omitted", snap.GPUTemperature, snap.PMICTemperature, snap.Throttled)
	}
	if len(snap.Wireless) != 0 || len(snap.Sensors) != 0 || len(snap.CPUFrequency) != 0 {
		t.Errorf("wireless %+v sensors %+v cpufreq %+v, want all omitted", snap.Wireless, snap.Sensors, snap.CPUFrequency)
	}
}

// TestCollector_FastTick_GPUAndPMICWithoutThermalZone_AC3 pins that a host
// whose vcgencmd answers still reports the GPU and PMIC temperatures when no
// thermal zone is readable, while the CPU temperature stays invalid.
func TestCollector_FastTick_GPUAndPMICWithoutThermalZone_AC3(t *testing.T) {
	e := newOptionalSourceEnv(t)
	e.installVcgencmd(t)

	e.tick(1)

	snap := e.c.Snapshot()
	if snap.GPUTemperature == nil || diffFloat(snap.GPUTemperature.Celsius, 42.8) > 0.001 {
		t.Fatalf("GPUTemperature = %+v, want 42.8 C without a thermal zone", snap.GPUTemperature)
	}
	if snap.PMICTemperature == nil || diffFloat(snap.PMICTemperature.Celsius, 52.1) > 0.001 {
		t.Fatalf("PMICTemperature = %+v, want 52.1 C without a thermal zone", snap.PMICTemperature)
	}
	if snap.TemperatureValid {
		t.Fatal("TemperatureValid = true, want false without a thermal zone")
	}
}

// TestCollector_FastTick_PMICUnsupportedLoggedOnce_AC5 covers a board without
// a PMIC sensor: one WARN, no repeated vcgencmd call, no false recovery.
func TestCollector_FastTick_PMICUnsupportedLoggedOnce_AC5(t *testing.T) {
	e := newOptionalSourceEnv(t)
	e.addThermalZone(t)
	countFile := filepath.Join(t.TempDir(), "pmic-invocations")
	path := writeFakeVcgencmd(t, e.binDir, "vcgencmd", `if [ "$1" = "get_throttled" ]; then
  echo "throttled=0x0"
elif [ "$2" = "pmic" ]; then
  echo "$@" >> `+countFile+`
  echo 'error=1 error_msg="Invalid arguments"'
else
  echo "temp=42.8'C"
fi`)
	e.c.temp.vcg.detected = true
	e.c.temp.vcg.path = path

	const ticks = 4
	e.tick(ticks)

	out := e.buf.String()
	const msg = `msg="pmic temperature collection failed"`
	if got := countLogLines(out, "WARN", msg); got != 1 {
		t.Fatalf("WARN lines = %d, want 1; log:\n%s", got, out)
	}
	if got := countLogLines(out, "DEBUG", msg); got != ticks-1 {
		t.Fatalf("DEBUG lines = %d, want %d; log:\n%s", got, ticks-1, out)
	}
	if strings.Contains(out, "pmic temperature collection failed: recovered") {
		t.Fatalf("unexpected recovered line for an unsupported PMIC; log:\n%s", out)
	}
	logged, err := os.ReadFile(countFile)
	if err != nil {
		t.Fatalf("read pmic invocation log (expected one invocation): %v", err)
	}
	if n := len(strings.Split(strings.TrimSpace(string(logged)), "\n")); n != 1 {
		t.Fatalf("measure_temp pmic ran %d times over %d ticks, want 1:\n%s", n, ticks, logged)
	}
}

// scalarSeriesLens returns the point count of each scalar history series by
// its JSON key.
func scalarSeriesLens(h History) map[string]int {
	return map[string]int{
		"cpu_percent":         len(h.CPUPercent),
		"load1":               len(h.Load1),
		"load5":               len(h.Load5),
		"load15":              len(h.Load15),
		"temperature":         len(h.Temperature),
		"memory_used_percent": len(h.MemoryUsedPercent),
		"swap_used_percent":   len(h.SwapUsedPercent),
	}
}

// assertFailedTickSeries fails the test unless, after one tick, every scalar
// series listed in affected is empty and every other one holds one point.
func assertFailedTickSeries(t *testing.T, c *Collector, affected []string) {
	t.Helper()
	failed := map[string]bool{}
	for _, k := range affected {
		failed[k] = true
	}
	for key, got := range scalarSeriesLens(c.History()) {
		want := 1
		if failed[key] {
			want = 0
		}
		if got != want {
			t.Errorf("series %s has %d points after one tick, want %d", key, got, want)
		}
	}
}

// TestCollector_FastTick_FailedReadingAddsNoHistoryPoint covers issue #198:
// a failed collection records no point in the affected scalar series, the
// other series of the same tick still get theirs, and the snapshot keeps its
// zero value.
func TestCollector_FastTick_FailedReadingAddsNoHistoryPoint(t *testing.T) {
	cases := []struct {
		name     string
		break_   func(t *testing.T, c *Collector, missing string)
		affected []string
		zero     func(s Snapshot) bool
	}{
		{
			name: "AC1 cpu failure leaves cpu_percent empty",
			break_: func(_ *testing.T, c *Collector, missing string) {
				c.cpu.path = missing
			},
			affected: []string{"cpu_percent"},
			zero:     func(s Snapshot) bool { return s.CPU.OverallPercent == 0 },
		},
		{
			name: "AC1 load average failure leaves load1 load5 load15 empty",
			break_: func(_ *testing.T, c *Collector, missing string) {
				c.loadAvg = &LoadAvgCollector{path: missing}
			},
			affected: []string{"load1", "load5", "load15"},
			zero: func(s Snapshot) bool {
				return s.Load.Load1 == 0 && s.Load.Load5 == 0 && s.Load.Load15 == 0
			},
		},
		{
			name: "AC1 memory failure leaves memory and swap empty",
			break_: func(_ *testing.T, c *Collector, missing string) {
				c.memory = &MemoryCollector{path: missing}
			},
			affected: []string{"memory_used_percent", "swap_used_percent"},
			zero: func(s Snapshot) bool {
				return s.Memory.UsedPercent == 0 && s.Swap.UsedPercent == 0
			},
		},
		{
			name: "AC1 temperature failure leaves temperature empty",
			break_: func(_ *testing.T, c *Collector, _ string) {
				c.temp = &TemperatureCollector{zoneGlob: filepath.Join(t.TempDir(), "thermal_zone*")}
			},
			affected: []string{"temperature"},
			zero:     func(s Snapshot) bool { return s.Temperature.Celsius == 0 },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeThermalZone(t, root, "thermal_zone0", "cpu-thermal", "40000")

			c := newTestCollector()
			c.temp = &TemperatureCollector{zoneGlob: filepath.Join(root, "thermal_zone*")}
			// Prime the CPU collector so the tick under test is not its first
			// one, which records no point either.
			c.cpu = &CPUCollector{path: writeStatFile(t, procStatFixture1)}
			if _, err := c.cpu.Collect(); !errors.Is(err, errNoPreviousSample) {
				t.Fatalf("prime cpu collector: error = %v, want errNoPreviousSample", err)
			}
			tc.break_(t, c, filepath.Join(t.TempDir(), "missing"))

			c.fastTick(context.Background())

			assertFailedTickSeries(t, c, tc.affected)
			if !tc.zero(c.Snapshot()) {
				t.Errorf("snapshot value of the failed source is not zero: %+v", c.Snapshot())
			}
		})
	}
}

func TestCollector_FastTick_NoThermalZoneLeavesTemperatureHistoryEmpty(t *testing.T) {
	t.Run("AC2 no thermal zone gives an empty temperature series", func(t *testing.T) {
		c := newTestCollector()
		c.temp = &TemperatureCollector{zoneGlob: filepath.Join(t.TempDir(), "thermal_zone*")}

		c.fastTick(context.Background())
		c.fastTick(context.Background())

		h := c.History()
		if got := len(h.Temperature); got != 0 {
			t.Errorf("temperature series has %d points without a thermal zone, want 0", got)
		}
		if got := len(h.MemoryUsedPercent); got != 2 {
			t.Errorf("memory_used_percent series has %d points after two ticks, want 2", got)
		}
	})
}

func TestHistory_JSONKeepsEmptyScalarSeries(t *testing.T) {
	scalarKeys := []string{
		"cpu_percent", "load1", "load5", "load15",
		"temperature", "memory_used_percent", "swap_used_percent",
	}
	before := time.Now().Add(-time.Minute)

	c := newTestCollector()
	c.temp = &TemperatureCollector{zoneGlob: filepath.Join(t.TempDir(), "thermal_zone*")}
	c.cpu = &CPUCollector{path: filepath.Join(t.TempDir(), "missing")}
	c.fastTick(context.Background())

	check := func(t *testing.T, h History) {
		t.Helper()
		b, err := json.Marshal(h)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		for _, k := range scalarKeys {
			if _, ok := raw[k]; !ok {
				t.Errorf("scalar key %q missing from %s", k, b)
			}
		}
		for _, k := range []string{"temperature", "cpu_percent"} {
			if got := string(raw[k]); got != "[]" {
				t.Errorf("series %s marshals as %s, want []", k, got)
			}
		}
	}

	t.Run("AC3 full", func(t *testing.T) {
		check(t, c.History())
	})
	t.Run("AC3 since", func(t *testing.T) {
		check(t, c.History().Since(before))
	})
}

// newHostnameTestCollector returns a collector whose host name source is
// path, logging into the returned buffer.
func newHostnameTestCollector(t *testing.T, enabled bool, path string) (*Collector, *bytes.Buffer) {
	t.Helper()
	log, buf := newCapturingLogger()
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		HostnameEnabled: enabled,
	}, log)
	sys := NewSysInfoCollector()
	sys.hostnamePath = path
	c.sysInfo = sys
	return c, buf
}

// checkSnapshotHostname fails the test when c's snapshot does not carry
// want as System.Hostname; why explains the expectation.
func checkSnapshotHostname(t *testing.T, c *Collector, want, why string) {
	t.Helper()
	if got := c.Snapshot().System.Hostname; got != want {
		t.Fatalf("System.Hostname = %q, want %q (%s)", got, want, why)
	}
}

// checkNoLogLineMentions fails the test when any line logged into buf, at
// any level, contains one of substrs.
func checkNoLogLineMentions(t *testing.T, buf *bytes.Buffer, substrs ...string) {
	t.Helper()
	out := buf.String()
	for _, substr := range substrs {
		if got := countLogLines(out, "", substr); got != 0 {
			t.Fatalf("log lines with %q = %d, want 0; log:\n%s", substr, got, out)
		}
	}
}

func TestCollector_CollectSysInfo_Hostname(t *testing.T) {
	const (
		hostnameWarning = "could not read host name"
		hostNameMention = "host name"
	)

	t.Run("AC1 enabled copies the fixture name into System.Hostname", func(t *testing.T) {
		path := writeTempFile(t, t.TempDir(), "hostname", "raspberrypi\n")
		c, _ := newHostnameTestCollector(t, true, path)

		c.collectSysInfo()

		checkSnapshotHostname(t, c, "raspberrypi", "copied from the fixture")
	})

	t.Run("AC1 a fast tick does not re-read the name", func(t *testing.T) {
		path := writeTempFile(t, t.TempDir(), "hostname", "first-name\n")
		c, _ := newHostnameTestCollector(t, true, path)

		c.collectSysInfo()
		overwriteTempFile(t, path, "second-name\n")
		c.fastTick(context.Background())

		checkSnapshotHostname(t, c, "first-name", "after rename and fastTick (read once at start)")
	})

	t.Run("AC2 unreadable source logs one warning", func(t *testing.T) {
		c, buf := newHostnameTestCollector(t, true, filepath.Join(t.TempDir(), "missing"))

		c.collectSysInfo()
		c.fastTick(context.Background())
		c.fastTick(context.Background())

		out := buf.String()
		if got := countLogLines(out, "WARN", hostnameWarning); got != 1 {
			t.Fatalf("WARN lines with %q = %d, want 1; log:\n%s", hostnameWarning, got, out)
		}
		checkSnapshotHostname(t, c, "", "for an unreadable source")
	})

	t.Run("AC2 empty source logs nothing", func(t *testing.T) {
		path := writeTempFile(t, t.TempDir(), "hostname", " \n")
		c, buf := newHostnameTestCollector(t, true, path)

		c.collectSysInfo()

		checkNoLogLineMentions(t, buf, hostNameMention)
		checkSnapshotHostname(t, c, "", "for a whitespace-only source")
	})

	t.Run("AC3 disabled leaves Hostname empty for a readable source", func(t *testing.T) {
		path := writeTempFile(t, t.TempDir(), "hostname", "raspberrypi\n")
		c, _ := newHostnameTestCollector(t, false, path)

		c.collectSysInfo()

		checkSnapshotHostname(t, c, "", "with HostnameEnabled false")
	})

	t.Run("AC3 disabled logs nothing for a missing source", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing")
		c, buf := newHostnameTestCollector(t, false, path)

		c.collectSysInfo()

		checkNoLogLineMentions(t, buf, hostNameMention, path)
	})
}

// TestCollector_FastTick_MissingAggregateCPULine_AC4 covers issue #233: after
// a valid tick, a /proc/stat without its aggregate cpu line adds no
// cpu_percent point, leaves the snapshot's cpu at zero and logs a warning.
func TestCollector_FastTick_MissingAggregateCPULine_AC4(t *testing.T) {
	path := writeStatFile(t, procStatFixture1)
	log, buf := newCapturingLogger()
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
	}, log)
	c.cpu = &CPUCollector{path: path}

	// The first tick has no previous sample and records no point.
	c.fastTick(context.Background())
	c.fastTick(context.Background())
	before := len(c.History().CPUPercent)
	if before != 1 {
		t.Fatalf("cpu_percent points after two valid ticks = %d, want 1", before)
	}
	if got := countLogLines(buf.String(), "WARN", "cpu collection failed"); got != 0 {
		t.Fatalf("warnings after a valid tick = %d, want 0; log:\n%s", got, buf.String())
	}

	rewriteStatFile(t, path, procStatNoAggregate)
	c.fastTick(context.Background())

	if got := len(c.History().CPUPercent); got != before {
		t.Errorf("cpu_percent has %d points after the failed tick, want %d", got, before)
	}
	cpu := c.Snapshot().CPU
	if cpu.OverallPercent != 0 {
		t.Errorf("snapshot overall_percent = %v, want 0", cpu.OverallPercent)
	}
	if cpu.PerCorePercent != nil {
		t.Errorf("snapshot per_core_percent = %v, want none", cpu.PerCorePercent)
	}
	if got := countLogLines(buf.String(), "WARN", "cpu collection failed"); got != 1 {
		t.Errorf("cpu collection failed warnings = %d, want 1; log:\n%s", got, buf.String())
	}
}

// TestCollector_FastTick_FirstCPUTickIsNoReading_AC3 covers issue #241: the
// first tick has no previous cpu sample, so it adds no cpu_percent point,
// logs no warning and leaves the snapshot's cpu at zero; the second tick
// adds one point.
func TestCollector_FastTick_FirstCPUTickIsNoReading_AC3(t *testing.T) {
	path := writeStatFile(t, procStatFixture1)
	log, buf := newCapturingLogger()
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
	}, log)
	c.cpu = &CPUCollector{path: path}

	c.fastTick(context.Background())

	if got := len(c.History().CPUPercent); got != 0 {
		t.Errorf("cpu_percent points after the first tick = %d, want 0", got)
	}
	if got := countLogLines(buf.String(), "WARN", "cpu collection failed"); got != 0 {
		t.Errorf("cpu collection failed warnings after the first tick = %d, want 0; log:\n%s", got, buf.String())
	}
	cpu := c.Snapshot().CPU
	if cpu.OverallPercent != 0 {
		t.Errorf("snapshot overall_percent = %v, want 0", cpu.OverallPercent)
	}
	if cpu.PerCorePercent != nil {
		t.Errorf("snapshot per_core_percent = %v, want none", cpu.PerCorePercent)
	}

	rewriteStatFile(t, path, procStatFixture2)
	c.fastTick(context.Background())

	if got := len(c.History().CPUPercent); got != 1 {
		t.Errorf("cpu_percent points after the second tick = %d, want 1", got)
	}
}

// TestCollector_FastTick_CPUValid_AC1 covers issue #243: the snapshot's
// CPUValid is false after every tick whose CPU collection returned an error
// and true after a tick with a reading.
func TestCollector_FastTick_CPUValid_AC1(t *testing.T) {
	newCollector := func(path string) *Collector {
		c := New(Config{FastInterval: time.Second, SlowInterval: time.Minute, HistoryCapacity: 10}, nil)
		c.cpu = &CPUCollector{path: path}
		return c
	}
	// validTwice runs the first (no reading) and second (reading) tick.
	validTwice := func(t *testing.T, path string) *Collector {
		t.Helper()
		c := newCollector(path)
		c.fastTick(context.Background())
		rewriteStatFile(t, path, procStatFixture2)
		c.fastTick(context.Background())
		if !c.Snapshot().CPUValid {
			t.Fatal("AC1: precondition: CPUValid false after the second tick")
		}
		return c
	}

	t.Run("AC1 first tick false", func(t *testing.T) {
		c := newCollector(writeStatFile(t, procStatFixture1))
		c.fastTick(context.Background())
		if c.Snapshot().CPUValid {
			t.Error("AC1: CPUValid true after the first tick, want false")
		}
	})
	t.Run("AC1 second tick true", func(t *testing.T) {
		path := writeStatFile(t, procStatFixture1)
		c := newCollector(path)
		c.fastTick(context.Background())
		rewriteStatFile(t, path, procStatFixture2)
		c.fastTick(context.Background())
		if !c.Snapshot().CPUValid {
			t.Error("AC1: CPUValid false after the second tick, want true")
		}
	})
	t.Run("AC1 no aggregate line after a valid tick false", func(t *testing.T) {
		path := writeStatFile(t, procStatFixture1)
		c := validTwice(t, path)
		rewriteStatFile(t, path, procStatNoAggregate)
		c.fastTick(context.Background())
		if c.Snapshot().CPUValid {
			t.Error("AC1: CPUValid true after a /proc/stat without aggregate line, want false")
		}
	})
	t.Run("AC1 file removed after a valid tick false", func(t *testing.T) {
		path := writeStatFile(t, procStatFixture1)
		c := validTwice(t, path)
		if err := os.Remove(path); err != nil {
			t.Fatalf("remove stat file: %v", err)
		}
		c.fastTick(context.Background())
		if c.Snapshot().CPUValid {
			t.Error("AC1: CPUValid true after the stat file was removed, want false")
		}
	})
}

// TestCollector_FastTick_MemoryValid_AC1 covers issue #246: the snapshot's
// MemoryValid is false before the first tick and after every tick whose
// /proc/meminfo read or parse failed, and true after a tick with a reading.
func TestCollector_FastTick_MemoryValid_AC1(t *testing.T) {
	newCollector := func(path string) *Collector {
		c := New(Config{FastInterval: time.Second, SlowInterval: time.Minute, HistoryCapacity: 10}, nil)
		c.memory = &MemoryCollector{path: path}
		return c
	}
	// validTick runs one tick on the valid fixture and checks the precondition.
	validTick := func(t *testing.T, path string) *Collector {
		t.Helper()
		c := newCollector(path)
		c.fastTick(context.Background())
		if !c.Snapshot().MemoryValid {
			t.Fatal("AC1: precondition: MemoryValid false after a tick on a valid meminfo")
		}
		return c
	}

	t.Run("AC1 before the first tick false", func(t *testing.T) {
		c := newCollector(writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture))
		if c.Snapshot().MemoryValid {
			t.Error("AC1: MemoryValid true before the first tick, want false")
		}
	})
	t.Run("AC1 valid fixture true", func(t *testing.T) {
		c := newCollector(writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture))
		c.fastTick(context.Background())
		if !c.Snapshot().MemoryValid {
			t.Error("AC1: MemoryValid false after a tick with a reading, want true")
		}
	})
	t.Run("AC1 file removed after a valid tick false", func(t *testing.T) {
		path := writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture)
		c := validTick(t, path)
		if err := os.Remove(path); err != nil {
			t.Fatalf("remove meminfo file: %v", err)
		}
		c.fastTick(context.Background())
		if c.Snapshot().MemoryValid {
			t.Error("AC1: MemoryValid true after the meminfo file was removed, want false")
		}
	})
	t.Run("AC1 non-numeric value after a valid tick false", func(t *testing.T) {
		path := writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture)
		c := validTick(t, path)
		overwriteTempFile(t, path, "MemTotal:        abc kB\nMemAvailable:     400000 kB\n")
		c.fastTick(context.Background())
		if c.Snapshot().MemoryValid {
			t.Error("AC1: MemoryValid true after a non-numeric meminfo value, want false")
		}
	})
}

// TestCollector_FastTick_IncompleteMeminfo_AC4 covers issue #249: content
// without MemTotal is a failed reading, so MemoryValid turns false and no
// memory or swap history point is added.
func TestCollector_FastTick_IncompleteMeminfo_AC4(t *testing.T) {
	path := writeTempFile(t, t.TempDir(), "meminfo", meminfoRealSample)
	c := New(Config{FastInterval: time.Second, SlowInterval: time.Minute, HistoryCapacity: 10}, nil)
	c.memory = &MemoryCollector{path: path}
	c.fastTick(context.Background())
	if !c.Snapshot().MemoryValid {
		t.Fatal("AC4: precondition: MemoryValid false after a tick on the full sample")
	}
	before := c.History()
	if len(before.MemoryUsedPercent) != 1 || len(before.SwapUsedPercent) != 1 {
		t.Fatalf("AC4: precondition: history points memory=%d swap=%d, want 1 each",
			len(before.MemoryUsedPercent), len(before.SwapUsedPercent))
	}

	overwriteTempFile(t, path, meminfoWithout(t, meminfoRealSample, "MemTotal"))
	c.fastTick(context.Background())

	if c.Snapshot().MemoryValid {
		t.Error("AC4: MemoryValid true after a tick on content without MemTotal, want false")
	}
	after := c.History()
	if got := len(after.MemoryUsedPercent); got != 1 {
		t.Errorf("AC4: memory_used_percent points = %d, want 1 (no new point)", got)
	}
	if got := len(after.SwapUsedPercent); got != 1 {
		t.Errorf("AC4: swap_used_percent points = %d, want 1 (no new point)", got)
	}
}

// cpuAlertState returns the alert state of the cpu metric, if any.
func cpuAlertState(c *Collector) (alert.State, bool) {
	for _, st := range c.Alerts().States {
		if st.Metric == "cpu" {
			return st, true
		}
	}
	return alert.State{}, false
}

// TestCollector_FastTick_FirstCPUTickNotEvaluated_AC4 covers issue #241: with
// alerts enabled the first tick produces no cpu alert state, the second one
// produces a state carrying the second tick's value.
func TestCollector_FastTick_FirstCPUTickNotEvaluated_AC4(t *testing.T) {
	path := writeStatFile(t, procStatFixture1)
	c := New(Config{
		FastInterval:    time.Second,
		SlowInterval:    time.Minute,
		HistoryCapacity: 10,
		AlertsEnabled:   true,
		AlertFor:        0,
		Thresholds:      config.Thresholds{},
	}, nil)
	c.cpu = &CPUCollector{path: path}

	c.fastTick(context.Background())
	if st, ok := cpuAlertState(c); ok {
		t.Fatalf("cpu alert state after the first tick = %+v, want none", st)
	}

	rewriteStatFile(t, path, procStatFixture2)
	c.fastTick(context.Background())

	st, ok := cpuAlertState(c)
	if !ok {
		t.Fatalf("no cpu alert state after the second tick: %+v", c.Alerts().States)
	}
	if diffFloat(st.Value, 66.67) > 0.01 {
		t.Errorf("cpu alert value = %v, want about 66.67", st.Value)
	}
}

// newOpenHABRunCollector builds a Collector with a 10 ms fast tick, the
// fixture meminfo (MemTotal 1000000 kB) and the openHAB poll enabled
// against srv and root with an hour between polls.
func newOpenHABRunCollector(t *testing.T, srv *ohServer, root string) *Collector {
	t.Helper()
	c := New(Config{
		FastInterval:    10 * time.Millisecond,
		SlowInterval:    time.Hour,
		HistoryCapacity: 10,
		OpenHAB: OpenHABConfig{
			Enabled:  true,
			BaseURL:  srv.URL,
			Interval: time.Hour,
			Root:     root,
			Timeout:  5 * time.Second,
		},
	}, nil)
	c.memory = &MemoryCollector{path: writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture)}
	return c
}

// startRun runs c until the returned stop function cancels it; stop fails
// the test when Run does not return within 5 s.
func startRun(t *testing.T, c *Collector) (stop func()) {
	t.Helper()
	hermeticUpdates(c)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		c.Run(ctx)
		close(done)
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return within 5 s of cancellation")
		}
	}
}

// waitFor polls cond every 5 ms for up to 5 s.
func waitFor(cond func() bool) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cond()
}

func TestCollector_Run_OpenHABPollsAtStartup_AC11(t *testing.T) {
	srv := newOHServer(t)
	c := newOpenHABRunCollector(t, srv, newOHRoot(t, "etc/openhab"))
	if got := c.OpenHAB().State; got != OpenHABStatePending {
		t.Fatalf("state before Run = %q, want %q", got, OpenHABStatePending)
	}

	stop := startRun(t, c)
	ok := waitFor(func() bool { return c.OpenHAB().State == OpenHABStateOK })
	time.Sleep(50 * time.Millisecond)
	stop()

	if !ok {
		t.Fatalf("state = %q, want %q after the startup poll", c.OpenHAB().State, OpenHABStateOK)
	}
	if got := srv.requests(); len(got) != len(ohRESTPaths) {
		t.Fatalf("requests = %v, want exactly one poll %v within the hour interval", got, ohRESTPaths)
	}
}

func TestCollector_Run_HungOpenHABDoesNotDelayFastTick_AC11(t *testing.T) {
	srv := newOHServer(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv.route("/rest/", func(_ http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(entered) })
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	c := newOpenHABRunCollector(t, srv, newOHRoot(t, "etc/openhab"))

	stop := startRun(t, c)
	defer stop()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("openHAB root call not made within 5 s of Run")
	}
	hungAt := c.Snapshot().Timestamp
	advanced := waitFor(func() bool { return c.Snapshot().Timestamp.After(hungAt) })

	if !advanced {
		t.Fatalf("snapshot timestamp stuck at %v while the openHAB call hangs, want further fast ticks", hungAt)
	}
	if got := c.OpenHAB().State; got != OpenHABStatePending {
		t.Fatalf("state during the hung first poll = %q, want %q", got, OpenHABStatePending)
	}
}

func TestCollector_Run_OpenHABFirstPollHasRAMPercent_AC11(t *testing.T) {
	srv := newOHServer(t)
	root := newOHRoot(t, "etc/openhab")
	writeOHProcess(t, root, 938, ohJavaArgv, 250000, 100000)
	c := newOpenHABRunCollector(t, srv, root)

	stop := startRun(t, c)
	ok := waitFor(func() bool { return c.OpenHAB().State == OpenHABStateOK })
	stop()

	got := c.OpenHAB().Process
	want := 25.0 // 250000 kB of the fixture's 1000000 kB
	if !ok || got == nil || got.RSSPercentOfRAM == nil {
		t.Fatalf("state, process = %q, %+v, want %q with rss_percent_of_ram", c.OpenHAB().State, got, OpenHABStateOK)
	}
	if diffFloat(*got.RSSPercentOfRAM, want) > 1e-9 {
		t.Fatalf("rss_percent_of_ram = %v, want %v", *got.RSSPercentOfRAM, want)
	}
}

func TestCollector_OpenHABDisabled_AC9(t *testing.T) {
	srv := newOHServer(t)
	root := newOHRoot(t, "usr/share/openhab", "etc/openhab", "var/lib/openhab")
	writeOHJava(t, root)
	c := New(Config{
		FastInterval:    10 * time.Millisecond,
		SlowInterval:    time.Hour,
		HistoryCapacity: 10,
		OpenHAB: OpenHABConfig{
			Enabled:  false,
			Always:   true,
			BaseURL:  srv.URL,
			Interval: time.Hour,
			Root:     root,
			Timeout:  5 * time.Second,
		},
	}, nil)
	c.memory = &MemoryCollector{path: writeTempFile(t, t.TempDir(), "meminfo", meminfoFixture)}

	stop := startRun(t, c)
	first := c.Snapshot().Timestamp
	ticked := waitFor(func() bool {
		ts := c.Snapshot().Timestamp
		return !ts.IsZero() && ts.After(first)
	})
	stop()

	if !ticked {
		t.Fatal("no fast tick within 5 s of Run, want the collector running")
	}
	if got := srv.requests(); len(got) != 0 {
		t.Fatalf("requests with openhab.enabled false = %v, want none", got)
	}
	want := OpenHABStatus{State: OpenHABStateNotInstalled}
	if got := c.OpenHAB(); mustJSON(t, got) != mustJSON(t, want) {
		t.Fatalf("OpenHAB() = %s, want %s", mustJSON(t, got), mustJSON(t, want))
	}
}

// newestHistoryTime returns the newest timestamp of any series of h, the
// value a dashboard passes back as ?since=.
func newestHistoryTime(h History) time.Time {
	var newest time.Time
	for _, series := range [][]HistoryPoint{h.CPUPercent, h.Load1, h.Load5, h.Load15, h.Temperature,
		h.MemoryUsedPercent, h.SwapUsedPercent, h.OpenHABRSSBytes, h.OpenHABHeapUsedBytes, h.OpenHABRestarts} {
		if n := len(series); n > 0 && series[n-1].Timestamp.After(newest) {
			newest = series[n-1].Timestamp
		}
	}
	return newest
}

// newOHDeltaCollector builds a Collector with an openHAB process and the
// default REST answers.
func newOHDeltaCollector(t *testing.T, now func() time.Time, opts ...func(*Config)) *Collector {
	t.Helper()
	root := newOHRoot(t, "etc/openhab")
	writeOHJava(t, root)
	return newOHHistoryCollector(t, newOHServer(t), root, now, opts...)
}

func TestCollector_FastTick_OpenHABSamples(t *testing.T) {
	t.Run("AC1 tick without a waiting sample adds no openHAB point", func(t *testing.T) {
		c := newOHDeltaCollector(t, nil)
		c.openhab.Poll(context.Background())

		for range 3 {
			c.fastTick(context.Background())
		}

		h := c.History()
		if len(h.OpenHABRSSBytes) != 1 || len(h.OpenHABHeapUsedBytes) != 1 {
			t.Fatalf("points after one poll and three ticks: rss %d, heap %d, want 1 each (a tick adds none)",
				len(h.OpenHABRSSBytes), len(h.OpenHABHeapUsedBytes))
		}
	})
	t.Run("AC1 waiting sample recorded once with its collected_at", func(t *testing.T) {
		at := time.Now().Add(-2 * time.Minute)
		clock := &ohClock{at: at}
		c := newOHDeltaCollector(t, clock.now)

		c.openhab.Poll(context.Background())
		c.fastTick(context.Background())
		c.fastTick(context.Background())

		h := c.History()
		pointsEqual(t, "OpenHABRSSBytes", h.OpenHABRSSBytes, []HistoryPoint{ohHistoryPoint(at, ohJavaRSSBytes)})
		pointsEqual(t, "OpenHABHeapUsedBytes", h.OpenHABHeapUsedBytes, []HistoryPoint{ohHistoryPoint(at, ohHeapUsedBytes)})
	})
}

func TestCollector_OpenHABHistory_DeltaSafe(t *testing.T) {
	t.Run("AC5 waiting sample invisible before the next tick and recorded by it", checkWaitingSampleInvisible)
	t.Run("AC5 Since of the newest point after one tick returns every point of the next", checkSinceAfterOneTick)
	t.Run("AC5 sample whose poll ended before tick k started but handed over after tick k's drain reaches a client passing tick k's newest t", checkLateHandOver)
	t.Run("AC5 waiting samples capped at the openHAB capacity without a tick", checkWaitingSamplesCapped)
}

func checkWaitingSampleInvisible(t *testing.T) {
	ctx := context.Background()
	c := newOHDeltaCollector(t, nil)
	c.fastTick(ctx)
	genBefore := c.HistoryGeneration()

	c.openhab.Poll(ctx)

	h := c.History()
	if len(h.OpenHABRSSBytes) != 0 || len(h.OpenHABHeapUsedBytes) != 0 || c.HistoryGeneration() != genBefore {
		t.Fatalf("after the poll: rss %d, heap %d, generation %d (before %d), want the sample waiting and invisible",
			len(h.OpenHABRSSBytes), len(h.OpenHABHeapUsedBytes), c.HistoryGeneration(), genBefore)
	}

	c.fastTick(ctx)

	h = c.History()
	if len(h.OpenHABRSSBytes) != 1 || len(h.OpenHABHeapUsedBytes) != 1 {
		t.Fatalf("after the next tick: rss %d, heap %d, want 1 each", len(h.OpenHABRSSBytes), len(h.OpenHABHeapUsedBytes))
	}
	if got := c.HistoryGeneration(); got != genBefore+1 {
		t.Fatalf("generation after the tick = %d, want %d", got, genBefore+1)
	}
}

func checkSinceAfterOneTick(t *testing.T) {
	ctx := context.Background()
	c := newOHDeltaCollector(t, nil)
	c.openhab.Poll(ctx)
	c.fastTick(ctx)
	newest := newestHistoryTime(c.History())
	time.Sleep(5 * time.Millisecond)
	c.openhab.Poll(ctx)
	c.fastTick(ctx)

	got := c.History().Since(newest)

	if len(got.OpenHABRSSBytes) != 1 || len(got.OpenHABHeapUsedBytes) != 1 || len(got.MemoryUsedPercent) != 1 {
		t.Fatalf("points newer than %v: rss %d, heap %d, memory %d, want 1 of each series",
			newest, len(got.OpenHABRSSBytes), len(got.OpenHABHeapUsedBytes), len(got.MemoryUsedPercent))
	}
}

func checkLateHandOver(t *testing.T) {
	ctx := context.Background()
	clock := &ohCallClock{}
	c := newOHDeltaCollector(t, clock.now)
	c.fastTick(ctx)
	newest := newestHistoryTime(c.History())
	clock.early = newest.Add(-time.Second) // the poll ended before tick k started
	clock.late = newest.Add(time.Second)   // the hand-over came after tick k's drain

	c.openhab.Poll(ctx)
	c.fastTick(ctx)

	got := c.History().Since(newest)
	if len(got.OpenHABRSSBytes) != 1 || len(got.OpenHABHeapUsedBytes) != 1 {
		t.Fatalf("points newer than tick k's newest %v: rss %d, heap %d, want 1 each (the sample must not be stamped with the poll's earlier end)",
			newest, len(got.OpenHABRSSBytes), len(got.OpenHABHeapUsedBytes))
	}
}

func checkWaitingSamplesCapped(t *testing.T) {
	const capacity = 3
	clock := &ohClock{}
	c := newOHDeltaCollector(t, clock.now, withOHHistory(24, capacity))
	base := time.Now().Add(-time.Hour)
	var want []HistoryPoint
	for i := range capacity + 2 {
		at := base.Add(time.Duration(i) * time.Minute)
		clock.set(at)
		c.openhab.Poll(context.Background())
		if i >= 2 {
			want = append(want, ohHistoryPoint(at, ohJavaRSSBytes))
		}
	}

	c.fastTick(context.Background())

	h := c.History()
	pointsEqual(t, "OpenHABRSSBytes", h.OpenHABRSSBytes, want)
	if len(h.OpenHABHeapUsedBytes) != capacity {
		t.Fatalf("heap points = %d, want the capacity %d, the two oldest dropped", len(h.OpenHABHeapUsedBytes), capacity)
	}
}

// TestCollector_OpenHABWaiting_CappedWithoutTick_AC5 pins the waiting slice
// itself (not only what a tick later records): it never holds more than the
// openHAB capacity, the oldest sample is dropped first, and a tick empties it.
func TestCollector_OpenHABWaiting_CappedWithoutTick_AC5(t *testing.T) {
	const capacity = 3
	c := newOHDeltaCollector(t, nil, withOHHistory(24, capacity))

	for i := range 10 * capacity {
		c.queueOpenHABSample(openHABSample{rssBytes: uint64(i + 1), rssOK: true})
		c.mu.Lock()
		held := len(c.ohWaiting)
		c.mu.Unlock()
		if held > capacity {
			t.Fatalf("waiting samples after %d queued = %d, want at most the capacity %d", i+1, held, capacity)
		}
	}

	c.mu.Lock()
	var got []uint64
	for _, s := range c.ohWaiting {
		got = append(got, s.rssBytes)
	}
	c.mu.Unlock()
	want := []uint64{10*capacity - 2, 10*capacity - 1, 10 * capacity}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("waiting samples = %v, want the newest %d: %v", got, capacity, want)
	}

	c.fastTick(context.Background())

	c.mu.Lock()
	left := len(c.ohWaiting)
	c.mu.Unlock()
	if left != 0 {
		t.Fatalf("waiting samples after a tick = %d, want 0", left)
	}
}

func TestCollector_History_OpenHABDisabled_AC4(t *testing.T) {
	c := newTestCollector()
	c.fastTick(context.Background())

	h := c.History()

	if h.OpenHABRSSBytes != nil || h.OpenHABHeapUsedBytes != nil || h.OpenHABRestarts != nil {
		t.Fatalf("openHAB series with openHAB disabled = %v, %v, %v, want none",
			h.OpenHABRSSBytes, h.OpenHABHeapUsedBytes, h.OpenHABRestarts)
	}
	body, err := json.Marshal(h)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(body), "openhab") {
		t.Fatalf("history JSON = %s, want no openhab key with openHAB disabled", body)
	}
	since := h.Since(time.Time{}.Add(time.Second))
	if since.OpenHABRSSBytes != nil || since.OpenHABHeapUsedBytes != nil || since.OpenHABRestarts != nil {
		t.Fatalf("Since() carries openHAB series with openHAB disabled: %+v", since)
	}
}

func TestCollector_OpenHABHistory_Retention(t *testing.T) {
	ctx := context.Background()
	t.Run("AC3 full series drops its oldest point", func(t *testing.T) {
		const capacity = 3
		clock := &ohClock{}
		c := newOHDeltaCollector(t, clock.now, withOHHistory(24, capacity))
		base := time.Now().Add(-time.Hour)
		var wantRSS, wantHeap []HistoryPoint
		for i := range capacity + 2 {
			at := base.Add(time.Duration(i) * time.Minute)
			clock.set(at)
			c.openhab.Poll(ctx)
			c.fastTick(ctx)
			if i >= 2 {
				wantRSS = append(wantRSS, ohHistoryPoint(at, ohJavaRSSBytes))
				wantHeap = append(wantHeap, ohHistoryPoint(at, ohHeapUsedBytes))
			}
		}

		h := c.History()

		pointsEqual(t, "OpenHABRSSBytes", h.OpenHABRSSBytes, wantRSS)
		pointsEqual(t, "OpenHABHeapUsedBytes", h.OpenHABHeapUsedBytes, wantHeap)
	})
	t.Run("AC3 History omits points older than the window before the latest tick", func(t *testing.T) {
		srv := newOHServer(t)
		root := newOHRoot(t, "etc/openhab")
		clock := &ohClock{}
		c := newOHHistoryCollector(t, srv, root, clock.now, withOHHistory(2, 1440))
		now := time.Now()
		polls := []struct {
			ago  time.Duration
			proc ohProc
		}{
			{3 * time.Hour, ohProc{938, ohStartTicks}},
			{150 * time.Minute, ohProc{ohOtherPID, ohOtherStartTicks}},
			{time.Hour, ohProc{ohOtherPID, ohOtherStartTicks}},
			{10 * time.Minute, ohProc{ohThirdPID, ohOtherStartTicks}},
		}
		for _, p := range polls {
			setOHProcess(t, root, p.proc)
			clock.set(now.Add(-p.ago))
			c.openhab.Poll(ctx)
		}

		c.fastTick(ctx)

		h := c.History()
		pointsEqual(t, "OpenHABRSSBytes", h.OpenHABRSSBytes, []HistoryPoint{
			ohHistoryPoint(now.Add(-time.Hour), ohJavaRSSBytes), ohHistoryPoint(now.Add(-10*time.Minute), ohJavaRSSBytes)})
		pointsEqual(t, "OpenHABHeapUsedBytes", h.OpenHABHeapUsedBytes, []HistoryPoint{
			ohHistoryPoint(now.Add(-time.Hour), ohHeapUsedBytes), ohHistoryPoint(now.Add(-10*time.Minute), ohHeapUsedBytes)})
		pointsEqual(t, "OpenHABRestarts", h.OpenHABRestarts, []HistoryPoint{ohHistoryPoint(now.Add(-10*time.Minute), ohThirdPID)})
	})
}

func TestHistorySince_FiltersOpenHABSeries_AC4(t *testing.T) {
	base := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	pts := func(offsets ...time.Duration) []HistoryPoint {
		out := make([]HistoryPoint, len(offsets))
		for i, off := range offsets {
			out[i] = HistoryPoint{Timestamp: base.Add(off), Value: float64(i)}
		}
		return out
	}
	h := History{
		OpenHABRSSBytes:      pts(0, time.Minute, 2*time.Minute),
		OpenHABHeapUsedBytes: pts(0, time.Minute),
		OpenHABRestarts:      pts(0),
	}
	t.Run("AC4 keeps only points newer than since and omits a series with none", func(t *testing.T) {
		got := h.Since(base.Add(30 * time.Second))

		pointsEqual(t, "OpenHABRSSBytes", got.OpenHABRSSBytes, h.OpenHABRSSBytes[1:])
		pointsEqual(t, "OpenHABHeapUsedBytes", got.OpenHABHeapUsedBytes, h.OpenHABHeapUsedBytes[1:])
		if len(got.OpenHABRestarts) != 0 {
			t.Fatalf("OpenHABRestarts = %v, want none newer than since", got.OpenHABRestarts)
		}
	})
	t.Run("AC4 excludes the exact boundary", func(t *testing.T) {
		got := h.Since(base.Add(time.Minute))

		pointsEqual(t, "OpenHABRSSBytes", got.OpenHABRSSBytes, h.OpenHABRSSBytes[2:])
		if len(got.OpenHABHeapUsedBytes) != 0 {
			t.Fatalf("OpenHABHeapUsedBytes = %v, want none strictly newer than since", got.OpenHABHeapUsedBytes)
		}
	})
}

// TestCollector_FastTick_NonFiniteVcgencmdTemp_AC3 checks that a vcgencmd
// answering temp=nan'C leaves both temperatures out of the snapshot, so the
// snapshot stays encodable as JSON.
func TestCollector_FastTick_NonFiniteVcgencmdTemp_AC3(t *testing.T) {
	e := newOptionalSourceEnv(t)
	writeFakeVcgencmd(t, e.binDir, "vcgencmd", `if [ "$1" = "get_throttled" ]; then
  echo "throttled=0x0"
else
  echo "temp=nan'C"
fi`)

	e.tick(1)

	snap := e.c.latest
	if snap.GPUTemperature != nil {
		t.Errorf("GPUTemperature = %+v, want nil for a non-finite answer", snap.GPUTemperature)
	}
	if snap.PMICTemperature != nil {
		t.Errorf("PMICTemperature = %+v, want nil for a non-finite answer", snap.PMICTemperature)
	}
	if _, err := json.Marshal(snap); err != nil {
		t.Errorf("json.Marshal(snapshot) error = %v, want nil", err)
	}
}

// TestCollector_FastTick_NonFiniteProcValues_AC4 pins that a NaN or Inf in
// /proc/loadavg, /proc/uptime and /proc/net/wireless fails those readings
// instead of reaching the snapshot and the history, whose JSON encoding
// would otherwise fail.
func TestCollector_FastTick_NonFiniteProcValues_AC4(t *testing.T) {
	e := newOptionalSourceEnv(t)
	e.c.loadAvg = &LoadAvgCollector{path: writeTempFile(t, t.TempDir(), "loadavg", "nan 0.50 0.50 1/1 1\n")}
	e.c.uptime = &UptimeCollector{path: writeTempFile(t, t.TempDir(), "uptime", "inf 1.00\n")}
	overwriteTempFile(t, e.wireless, strings.Replace(wirelessFixture, "70.", "nan", 1))

	e.tick(1)

	snap := e.c.Snapshot()
	if snap.Load != (LoadAverage{}) {
		t.Errorf("Load = %+v, want the zero LoadAverage", snap.Load)
	}
	if snap.UptimeSeconds != 0 {
		t.Errorf("UptimeSeconds = %v, want 0", snap.UptimeSeconds)
	}
	if snap.Wireless != nil {
		t.Errorf("Wireless = %+v, want nil", snap.Wireless)
	}
	h := e.c.History()
	if len(h.Load1) != 0 || len(h.Load5) != 0 || len(h.Load15) != 0 {
		t.Errorf("load history = %d, %d, %d points, want none", len(h.Load1), len(h.Load5), len(h.Load15))
	}
	if _, err := json.Marshal(snap); err != nil {
		t.Errorf("json.Marshal(snapshot): %v, want nil", err)
	}
	if _, err := json.Marshal(h); err != nil {
		t.Errorf("json.Marshal(history): %v, want nil", err)
	}
}

func TestNew_OpenHABAlertsOnlyWithAlertsEnabled_AC6(t *testing.T) {
	tests := []struct {
		name          string
		alerts        bool
		openhab       bool
		wantAlertHook bool
	}{
		{"AC6 alerts and openHAB enabled wire the hook", true, true, true},
		{"AC6 alerts disabled leaves the hook unset", false, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := New(Config{
				FastInterval:    time.Second,
				SlowInterval:    time.Minute,
				HistoryCapacity: 10,
				AlertsEnabled:   tc.alerts,
				OpenHAB:         OpenHABConfig{Enabled: tc.openhab, BaseURL: "http://127.0.0.1:1", Interval: time.Minute},
			}, nil)

			if c.openhab == nil {
				t.Fatal("openhab collector is nil, want it created")
			}
			if got := c.openhab.onAlert != nil; got != tc.wantAlertHook {
				t.Fatalf("onAlert set = %v, want %v", got, tc.wantAlertHook)
			}
		})
	}
}

// Each finished openHAB poll reaches the alert engine exactly once, in order,
// also when the history's hand-over queue (capacity 1) drops the points of
// earlier polls and no fast tick runs in between.
func TestCollector_OpenHABPollsEvaluatedOnce_AC5(t *testing.T) {
	srv := newOHServer(t)
	root := newOHRoot(t, "etc/openhab")
	clock := &ohClock{}
	c := newOHHistoryCollector(t, srv, root, clock.now, withOHHistory(24, 1), func(cfg *Config) { cfg.AlertsEnabled = true })
	base := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	rootFailing := []bool{true, false, true}

	for i, failing := range rootFailing {
		if failing {
			srv.failAll(http.StatusServiceUnavailable)
		} else {
			srv.route("/rest/", ohJSON(http.StatusOK, ohRootBody))
		}
		clock.set(base.Add(time.Duration(i) * time.Minute))

		c.openhab.Poll(context.Background())
	}

	events := c.Alerts().Events
	wantKinds := []string{alert.KindFired, alert.KindCleared, alert.KindFired}
	if len(events) != len(wantKinds) {
		t.Fatalf("events = %+v, want %d openhab_down events (one per poll)", events, len(wantKinds))
	}
	for i, ev := range events {
		if ev.Metric != alert.MetricOpenHABDown || ev.Kind != wantKinds[i] || !ev.At.Equal(base.Add(time.Duration(i)*time.Minute)) {
			t.Fatalf("event %d = %+v, want %s %s at poll %d's time", i, ev, alert.MetricOpenHABDown, wantKinds[i], i)
		}
	}
}

// newUPSRunCollector builds a Collector with a 10 ms fast tick and the UPS
// poll enabled against f for the UPS cp1000, an hour between polls and the
// clock upsNow.
func newUPSRunCollector(f *fakeUPSD) *Collector {
	return New(Config{
		FastInterval:    10 * time.Millisecond,
		SlowInterval:    time.Hour,
		HistoryCapacity: 10,
		UPS: UPSConfig{
			Enabled:  true,
			Address:  f.addr(),
			Name:     "cp1000",
			Interval: time.Hour,
			Timeout:  5 * time.Second,
			Now:      func() time.Time { return upsNow },
		},
	}, nil)
}

func TestCollector_Snapshot_UPSStatus_AC1(t *testing.T) {
	f := newFakeUPSD(t)
	f.serveFixture()
	c := newUPSRunCollector(f)

	stop := startRun(t, c)
	ok := waitWithin(2*time.Second, func() bool { return c.Snapshot().UPS.State == UPSStateOK })
	stop()

	if !ok {
		t.Fatalf("AC1 Snapshot().UPS.State = %q 2 s after Run, want %q", c.Snapshot().UPS.State, UPSStateOK)
	}
	var full map[string]json.RawMessage
	if err := json.Unmarshal([]byte(mustJSON(t, c.Snapshot())), &full); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if got := string(full["ups"]); got != upsFullJSON {
		t.Fatalf("AC1 snapshot ups = %s, want %s", got, upsFullJSON)
	}
}

func TestCollector_Run_UPSDoesNotDelayTicks_AC6(t *testing.T) {
	f := newFakeUPSD(t)
	f.setSilent(true)
	c := newUPSRunCollector(f)

	stop := startRun(t, c)
	defer stop()
	if !f.waitAccepted(1) {
		t.Fatal("AC6 Run opened no connection to upsd within 2 s, want a poll at startup")
	}
	hungAt := c.Snapshot().Timestamp
	advanced := waitWithin(2*time.Second, func() bool { return c.Snapshot().Timestamp.After(hungAt) })

	if !advanced {
		t.Fatalf("AC6 snapshot timestamp stuck at %v while upsd hangs, want further fast ticks", hungAt)
	}
	if got := c.Snapshot().UPS.State; got != UPSStatePending {
		t.Fatalf("AC6 UPS state during the hung first poll = %q, want %q", got, UPSStatePending)
	}
}

func TestCollector_Snapshot_UPSDisabled_AC5(t *testing.T) {
	f := newFakeUPSD(t)
	f.serveFixture()
	c := New(Config{
		FastInterval:    10 * time.Millisecond,
		SlowInterval:    time.Hour,
		HistoryCapacity: 10,
		UPS:             UPSConfig{Enabled: false, Address: f.addr(), Name: "cp1000", Interval: time.Millisecond, Timeout: time.Second},
	}, nil)
	if got := mustJSON(t, c.Snapshot().UPS); got != `{"state":"disabled"}` {
		t.Fatalf("AC5 UPS before Run = %s, want {\"state\":\"disabled\"}", got)
	}

	stop := startRun(t, c)
	first := waitWithin(2*time.Second, func() bool { return !c.Snapshot().Timestamp.IsZero() })
	firstAt := c.Snapshot().Timestamp
	ticked := waitWithin(2*time.Second, func() bool { return c.Snapshot().Timestamp.After(firstAt) })
	snap := c.Snapshot()
	stop()

	if !first || !ticked {
		t.Fatal("AC5 Run produced fewer than two fast ticks within 4 s, want ticks while the UPS read is off")
	}
	var full map[string]json.RawMessage
	if err := json.Unmarshal([]byte(mustJSON(t, snap)), &full); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if got := string(full["ups"]); got != `{"state":"disabled"}` {
		t.Fatalf("AC5 snapshot ups with ups.enabled false = %s, want {\"state\":\"disabled\"}", got)
	}
	if accepted, _ := f.counts(); accepted != 0 {
		t.Fatalf("AC5 fake upsd accepted %d connections with ups.enabled false, want 0", accepted)
	}
}
