package collector

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/larslaskowski/pimonitor/internal/alert"
	"github.com/larslaskowski/pimonitor/internal/config"
)

// Config controls the collector's polling behavior and history retention.
type Config struct {
	// OpenHAB configures the optional openHAB status poll.
	OpenHAB OpenHABConfig
	// OpenHABAlertFor is the debounce window of the openHAB alerts.
	OpenHABAlertFor time.Duration
	// UPS configures the optional NUT UPS status poll.
	UPS UPSConfig
	// FastInterval is how often CPU, load average, temperature,
	// memory/swap, disk, disk I/O, network, and wireless metrics are
	// sampled.
	FastInterval time.Duration
	// SlowInterval is how often available apt updates are checked, and (when
	// ProcessesEnabled) the top-N process ranking is recomputed. This can be
	// much less frequent than FastInterval since the underlying apt cache is
	// itself only refreshed periodically by a separate, root-privileged
	// systemd timer, and walking every /proc/<pid> entry is too costly to
	// repeat at FastInterval's cadence.
	SlowInterval time.Duration
	// HistoryCapacity is the number of samples retained per metric time
	// series (e.g. FastInterval=5s and HistoryCapacity=720 covers a 1
	// hour rolling window).
	HistoryCapacity int
	// NetworkEnabled toggles network throughput collection entirely.
	NetworkEnabled bool
	// HwmonEnabled toggles hwmon sensor enumeration (Snapshot.Sensors)
	// entirely. hwmon reads are cheap sysfs files, so this defaults to true;
	// it exists mainly for a host where the extra breadth isn't wanted.
	HwmonEnabled bool
	// UpdatesStaleThreshold is how old the apt cache may be before the
	// Updates.Stale flag is set.
	UpdatesStaleThreshold time.Duration
	// DistroInfoEnabled toggles whether Snapshot.System.Distribution is
	// populated.
	DistroInfoEnabled bool
	// PiModelEnabled toggles whether Snapshot.System.PiModel is populated.
	PiModelEnabled bool
	// HostnameEnabled toggles whether Snapshot.System.Hostname is populated.
	HostnameEnabled bool
	// PersistPath is the file metric history is periodically snapshotted
	// to and restored from at startup, so sparklines survive restarts.
	// Empty disables persistence.
	PersistPath string
	// HistoryWindow bounds how far back restored history may reach:
	// persisted points older than this are dropped on load. Zero disables
	// trimming.
	HistoryWindow time.Duration
	// AlertsEnabled toggles the threshold alert engine. When enabled, each
	// fast tick is evaluated against Thresholds into per-metric alert states
	// and transition events served by GET /api/v1/alerts.
	AlertsEnabled bool
	// AlertFor is the alert engine's debounce window: a threshold crossing
	// must persist this long before it is reported as an alert.
	AlertFor time.Duration
	// Thresholds are the warn/critical cutoffs the alert engine evaluates
	// against.
	Thresholds config.Thresholds
	// Notifier delivers alert transition events to configured HTTP webhooks.
	// Nil disables notifications. It is started by Run and fed the events each
	// evaluation emits.
	Notifier *alert.Notifier
	// ProcessesEnabled toggles the top-N process collector. When enabled,
	// each slow tick recomputes the top-N processes by CPU usage and by RSS,
	// served by GET /api/v1/processes.
	ProcessesEnabled bool
	// ProcessesTopN is how many processes are reported per ranking (CPU,
	// memory) when ProcessesEnabled is true.
	ProcessesTopN int
}

// History is the collected time series for every metric, keyed by
// mountpoint/interface name where the metric is per-device.
type History struct {
	CPUPercent             []HistoryPoint            `json:"cpu_percent"`
	Load1                  []HistoryPoint            `json:"load1"`
	Load5                  []HistoryPoint            `json:"load5"`
	Load15                 []HistoryPoint            `json:"load15"`
	Temperature            []HistoryPoint            `json:"temperature"`
	MemoryUsedPercent      []HistoryPoint            `json:"memory_used_percent"`
	SwapUsedPercent        []HistoryPoint            `json:"swap_used_percent"`
	DiskUsedPercent        map[string][]HistoryPoint `json:"disk_used_percent,omitempty"`
	DiskIOReadBytesPerSec  map[string][]HistoryPoint `json:"disk_io_read_bytes_per_sec,omitempty"`
	DiskIOWriteBytesPerSec map[string][]HistoryPoint `json:"disk_io_write_bytes_per_sec,omitempty"`
	NetworkRxBytesPerSec   map[string][]HistoryPoint `json:"network_rx_bytes_per_sec,omitempty"`
	NetworkTxBytesPerSec   map[string][]HistoryPoint `json:"network_tx_bytes_per_sec,omitempty"`
	OpenHABRSSBytes        []HistoryPoint            `json:"openhab_rss_bytes,omitempty"`
	OpenHABHeapUsedBytes   []HistoryPoint            `json:"openhab_heap_used_bytes,omitempty"`
	OpenHABRestarts        []HistoryPoint            `json:"openhab_restarts,omitempty"`
}

// Since returns h reduced to the points strictly newer than t, for callers
// that already hold everything up to t and only want the delta (see the
// ?since= parameter of GET /api/v1/metrics/history). A zero t returns h
// unchanged. Per-device series are filtered per key, and a device left
// with no points is dropped entirely, matching the `omitempty` shape the
// full response already has for devices that were never seen.
//
// The returned series alias h's backing arrays instead of copying them —
// they are sub-slices of it — so h must not be mutated afterwards. That
// holds for the deep copy History() hands out.
func (h History) Since(t time.Time) History {
	if t.IsZero() {
		return h
	}
	newer := func(p HistoryPoint) bool { return p.Timestamp.After(t) }
	out := History{
		CPUPercent:        dropPrefix(h.CPUPercent, newer),
		Load1:             dropPrefix(h.Load1, newer),
		Load5:             dropPrefix(h.Load5, newer),
		Load15:            dropPrefix(h.Load15, newer),
		Temperature:       dropPrefix(h.Temperature, newer),
		MemoryUsedPercent: dropPrefix(h.MemoryUsedPercent, newer),
		SwapUsedPercent:   dropPrefix(h.SwapUsedPercent, newer),
	}
	filterDevices := func(src map[string][]HistoryPoint) map[string][]HistoryPoint {
		var dst map[string][]HistoryPoint
		for key, points := range src {
			points = dropPrefix(points, newer)
			if len(points) == 0 {
				continue
			}
			if dst == nil {
				dst = make(map[string][]HistoryPoint, len(src))
			}
			dst[key] = points
		}
		return dst
	}
	out.DiskUsedPercent = filterDevices(h.DiskUsedPercent)
	out.DiskIOReadBytesPerSec = filterDevices(h.DiskIOReadBytesPerSec)
	out.DiskIOWriteBytesPerSec = filterDevices(h.DiskIOWriteBytesPerSec)
	out.NetworkRxBytesPerSec = filterDevices(h.NetworkRxBytesPerSec)
	out.NetworkTxBytesPerSec = filterDevices(h.NetworkTxBytesPerSec)
	out.OpenHABRSSBytes = dropPrefix(h.OpenHABRSSBytes, newer)
	out.OpenHABHeapUsedBytes = dropPrefix(h.OpenHABHeapUsedBytes, newer)
	out.OpenHABRestarts = dropPrefix(h.OpenHABRestarts, newer)
	return out
}

// dropPrefix returns the sub-slice of points starting at the first point
// keep reports true for. History points are stored oldest first, so every
// time-based filter over them drops a prefix; keep must therefore be
// monotonic in time (false for the oldest points, true from some point
// onwards), which lets the boundary be found by binary search instead of
// walking the whole series. Shared by Since and by importHistory's
// window trim, which differ only in whether the boundary point is kept.
func dropPrefix(points []HistoryPoint, keep func(HistoryPoint) bool) []HistoryPoint {
	return points[sort.Search(len(points), func(i int) bool { return keep(points[i]) }):]
}

// WorstCaseTickOverhead is the most a single fastTick may legitimately run
// over instant /proc-style reads before c.latest is updated. Within
// collectFastTickSamples, TemperatureCollector shells out to vcgencmd twice
// (`measure_temp` and `measure_temp pmic`) and ThrottledCollector once
// (`get_throttled`), each bounded by vcgencmdTimeout, and these run
// sequentially, not concurrently, so their worst case is additive — hence
// the factor of three below, which must be kept in step with the number of
// vcgencmd invocations a tick makes (see
// TestWorstCaseTickOverhead_CoversEveryVcgencmdInvocation).
// DiskCollector bounds a stalled statfs at defaultStatfsTimeout — counted
// once here, which is the common case: a single dying device or
// unresponsive network mount. Several mounts stalling at the same time cost
// that much each (they are retried together every defaultStatfsCooldown
// once it lapses), and would exceed this budget. Callers that derive a
// bound from tick timing (e.g. httpapi's /healthz staleness check) should
// add this on top of FastInterval so a slow-but-healthy tick — a hung
// firmware call or an unresponsive mount, both of which the collector
// deliberately degrades rather than dies on — isn't mistaken for a stalled
// collector.
const WorstCaseTickOverhead = 3*vcgencmdTimeout + defaultStatfsTimeout

// Collector periodically samples every metric source and keeps the latest
// snapshot plus a bounded in-memory history per metric.
type Collector struct {
	cfg Config

	cpu       *CPUCollector
	cpuFreq   *CPUFreqCollector
	loadAvg   *LoadAvgCollector
	memory    *MemoryCollector
	disk      *DiskCollector
	diskIO    *DiskIOCollector
	network   *NetworkCollector
	wireless  *WirelessCollector
	hwmon     *HwmonCollector
	temp      *TemperatureCollector
	throttled *ThrottledCollector
	sysInfo   *SysInfoCollector
	updates   *UpdatesCollector
	pihole    *PiholeCollector
	uptime    *UptimeCollector
	processes *ProcessCollector

	// alerts is nil when alerting is disabled.
	alerts *alert.Engine
	// notifier is nil when no webhooks are configured, or when alerting is
	// disabled (a disabled engine never produces events, so starting the
	// worker would only leave it idling forever).
	notifier *alert.Notifier

	log *slog.Logger
	// throttledFailures de-duplicates the throttled collector's failure
	// log: vcgencmd failing for an environmental reason (e.g. the service
	// user lacking access to /dev/vcio_gencmd) fails identically on every fast
	// tick, so it is logged at WARN once rather than on every poll.
	throttledFailures failureLog
	// piholeFailures does the same for the Pi-hole collector: an unreadable
	// /etc/pihole/versions fails identically on every slow tick.
	piholeFailures failureLog
	// The remaining optional sources use the same log-once rule, one
	// failureLog each, so a missing thermal zone, vcgencmd, wireless file,
	// hwmon chip or cpufreq directory is reported once (docs/decisions/0001).
	tempFailures, gpuTempFailures, pmicTempFailures  failureLog
	wirelessFailures, hwmonFailures, cpuFreqFailures failureLog

	// fastInterval is cfg.FastInterval clamped to a safe positive minimum
	// (see clampInterval), computed once at construction so Run's ticker
	// and fastTick's history-eviction window always agree, regardless of
	// whether Run has been started yet (e.g. in tests calling fastTick
	// directly).
	fastInterval time.Duration

	mu     sync.RWMutex
	latest Snapshot
	// latestProcesses is the most recently computed top-N process ranking,
	// refreshed on the slow tick when cfg.ProcessesEnabled is true. Kept
	// separate from latest/Snapshot so it stays off GET /api/v1/metrics,
	// bounding that response's payload size — see Processes().
	latestProcesses Processes
	// historyGen counts fastTicks (a tick may add no point, and eviction can
	// still change the history). HTTP handlers use it to detect whether the retained history has
	// actually changed since a cached, already-serialised response was built,
	// so a client polling faster than the collector ticks doesn't force a
	// fresh deep-copy-and-encode of the whole window on every request.
	historyGen uint64
	cpuHist    *RingBuffer[HistoryPoint]
	l1Hist     *RingBuffer[HistoryPoint]
	l5Hist     *RingBuffer[HistoryPoint]
	l15Hist    *RingBuffer[HistoryPoint]
	tempHist   *RingBuffer[HistoryPoint]
	memHist    *RingBuffer[HistoryPoint]
	swapHist   *RingBuffer[HistoryPoint]
	// ohRSSHist, ohHeapHist and ohRestartHist hold the openHAB series; nil
	// unless cfg.OpenHAB.Enabled. ohWaiting holds the samples of finished
	// polls that the next fast tick records (docs/decisions/0020), at most
	// cfg.OpenHAB.HistoryCapacity of them.
	ohRSSHist       *RingBuffer[HistoryPoint]
	ohHeapHist      *RingBuffer[HistoryPoint]
	ohRestartHist   *RingBuffer[HistoryPoint]
	ohWaiting       []openHABSample
	diskHist        map[string]*RingBuffer[HistoryPoint]
	diskIOReadHist  map[string]*RingBuffer[HistoryPoint]
	diskIOWriteHist map[string]*RingBuffer[HistoryPoint]
	rxHist          map[string]*RingBuffer[HistoryPoint]
	txHist          map[string]*RingBuffer[HistoryPoint]

	// persistWG tracks in-flight persistHistory writes; tests wait on it to
	// observe a background write's completion.
	persistWG sync.WaitGroup
	// persisting is a buffered try-lock (capacity 1): a successful send means
	// no write is currently in flight. persistHistory uses it to skip an
	// overlapping flush rather than queue it, since the next flush writes newer
	// data anyway; flushHistory instead waits on it, so the final write runs
	// after a running one.
	persisting chan struct{}
	// writeFile performs the atomic write (in persistHistory's background
	// goroutine, or inline in flushHistory). Defaults to writeFileAtomic;
	// overridable in tests to control write timing without touching real disk I/O.
	writeFile func(path string, data []byte) error

	// openhab is the optional openHAB status poll; nil when cfg.OpenHAB is
	// not enabled.
	openhab *OpenHABCollector
	// ups is the optional NUT UPS status poll; nil when cfg.UPS is not
	// enabled.
	ups *UPSCollector
}

// New creates a Collector wired to the standard Linux metric sources.
func New(cfg Config, log *slog.Logger) *Collector {
	if log == nil {
		log = slog.Default()
	}
	var alerts *alert.Engine
	var notifier *alert.Notifier
	if cfg.AlertsEnabled {
		alerts = alert.New(cfg.Thresholds, cfg.AlertFor, cfg.OpenHABAlertFor)
		notifier = cfg.Notifier
	}
	// TemperatureCollector and ThrottledCollector both shell out to
	// vcgencmd; sharing one runner means vcgencmd is detected once instead
	// of once per collector.
	vcg := newVcgencmdRunner(time.Now)
	c := &Collector{
		cfg: cfg,
		// Disks and DiskIO start as [] rather than nil so they marshal as
		// [] (not null) before the first fast tick completes, matching
		// docs/API.md.
		latest: Snapshot{Disks: []Disk{}, DiskIO: []DiskIO{}, Updates: Updates{CheckStatus: UpdatesCheckNotChecked}},
		// ByCPU/ByMemory start as [] for the same reason, before the first
		// slow tick has run (or when ProcessesEnabled is false).
		latestProcesses: Processes{ByCPU: []Process{}, ByMemory: []Process{}},
		alerts:          alerts,
		notifier:        notifier,
		cpu:             NewCPUCollector(),
		cpuFreq:         NewCPUFreqCollector(),
		loadAvg:         NewLoadAvgCollector(),
		memory:          NewMemoryCollector(),
		disk:            NewDiskCollector(),
		diskIO:          NewDiskIOCollector(),
		network:         NewNetworkCollector(),
		wireless:        NewWirelessCollector(),
		hwmon:           NewHwmonCollector(),
		temp:            NewTemperatureCollector(vcg),
		throttled:       NewThrottledCollector(vcg),
		sysInfo:         NewSysInfoCollector(),
		updates:         NewUpdatesCollector(cfg.UpdatesStaleThreshold),
		pihole:          NewPiholeCollector(),
		uptime:          NewUptimeCollector(),
		processes:       NewProcessCollector(),
		log:             log,
		cpuHist:         NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		l1Hist:          NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		l5Hist:          NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		l15Hist:         NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		tempHist:        NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		memHist:         NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		swapHist:        NewRingBuffer[HistoryPoint](cfg.HistoryCapacity),
		diskHist:        make(map[string]*RingBuffer[HistoryPoint]),
		diskIOReadHist:  make(map[string]*RingBuffer[HistoryPoint]),
		diskIOWriteHist: make(map[string]*RingBuffer[HistoryPoint]),
		rxHist:          make(map[string]*RingBuffer[HistoryPoint]),
		txHist:          make(map[string]*RingBuffer[HistoryPoint]),

		persisting: make(chan struct{}, 1),
		writeFile:  writeFileAtomic,
	}
	c.fastInterval = c.clampInterval(cfg.FastInterval, "FastInterval")
	if cfg.OpenHAB.Enabled {
		c.openhab = NewOpenHABCollector(cfg.OpenHAB, c.memoryTotal, log)
		c.openhab.onSample = c.queueOpenHABSample
		if c.alerts != nil {
			c.openhab.onAlert = c.evaluateOpenHABAlerts
		}
		capacity := max(cfg.OpenHAB.HistoryCapacity, 1)
		c.ohRSSHist = NewRingBuffer[HistoryPoint](capacity)
		c.ohHeapHist = NewRingBuffer[HistoryPoint](capacity)
		c.ohRestartHist = NewRingBuffer[HistoryPoint](capacity)
	}
	if cfg.UPS.Enabled {
		c.ups = NewUPSCollector(cfg.UPS, log)
	}
	return c
}

// Run collects an initial sample immediately, then continues sampling on
// FastInterval/SlowInterval until ctx is canceled. Intended to be run in
// its own goroutine.
func (c *Collector) Run(ctx context.Context) {
	c.loadHistory()
	c.collectSysInfo()
	if c.notifier != nil {
		c.notifier.Start(ctx)
		// Join the delivery worker on shutdown (ctx is canceled by the time
		// Run returns), so no webhook POST is left in flight past exit.
		defer c.notifier.Stop()
	}
	c.fastTick(ctx)
	// The openHAB poll runs on a loop of its own, so a hung openHAB cannot
	// delay either tick. It starts after the first fast tick, so its first
	// poll sees the memory total, and Run joins it before returning.
	if c.openhab != nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.openhab.Run(ctx)
		}()
		defer func() { <-done }()
	}
	// The UPS poll has its own loop for the same reason and is joined too.
	if c.ups != nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.ups.Run(ctx)
		}()
		defer func() { <-done }()
	}
	c.slowTick(ctx)

	// Defense in depth: a non-positive interval panics time.NewTicker.
	// config.Validate rejects such values at startup, but clamp here too so
	// no future caller can crash the collector. c.fastInterval was already
	// clamped in New; only SlowInterval needs it here.
	slowInterval := c.clampInterval(c.cfg.SlowInterval, "SlowInterval")

	fastTicker := time.NewTicker(c.fastInterval)
	defer fastTicker.Stop()
	slowTicker := time.NewTicker(slowInterval)
	defer slowTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Final flush so a clean shutdown (e.g. reboot for updates)
			// loses at most the points since the last fast tick. flushHistory
			// waits for a still-running slow-tick write and then writes the
			// current state itself, so the file holds the latest history:
			// cmd/pimonitor/main.go bounds this wait by its shutdown context,
			// so a stuck fsync cannot hang the process.
			c.flushHistory()
			return
		case <-fastTicker.C:
			c.fastTick(ctx)
		case <-slowTicker.C:
			c.slowTick(ctx)
			c.persistHistory()
		}
	}
}

// clampInterval guards against a non-positive tick interval, which would
// panic time.NewTicker. It substitutes a safe 1s minimum and logs a warning
// naming the offending field.
func (c *Collector) clampInterval(d time.Duration, name string) time.Duration {
	if d <= 0 {
		c.log.Warn("non-positive tick interval clamped to 1s", "field", name, "got", d)
		return time.Second
	}
	return d
}

// Snapshot returns a copy of the most recently collected metrics.
func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	snap := c.latest
	c.mu.RUnlock()
	if c.ups != nil {
		snap.UPS = c.ups.Status()
	} else {
		snap.UPS = UPSStatus{State: UPSStateDisabled}
	}
	return snap
}

// History returns a copy of every metric's retained history.
func (c *Collector) History() History {
	c.mu.RLock()
	defer c.mu.RUnlock()

	h := History{
		CPUPercent:        c.cpuHist.Snapshot(),
		Load1:             c.l1Hist.Snapshot(),
		Load5:             c.l5Hist.Snapshot(),
		Load15:            c.l15Hist.Snapshot(),
		Temperature:       c.tempHist.Snapshot(),
		MemoryUsedPercent: c.memHist.Snapshot(),
		SwapUsedPercent:   c.swapHist.Snapshot(),
	}
	if len(c.diskHist) > 0 {
		h.DiskUsedPercent = make(map[string][]HistoryPoint, len(c.diskHist))
		for k, rb := range c.diskHist {
			h.DiskUsedPercent[k] = rb.Snapshot()
		}
	}
	if len(c.diskIOReadHist) > 0 {
		h.DiskIOReadBytesPerSec = make(map[string][]HistoryPoint, len(c.diskIOReadHist))
		for k, rb := range c.diskIOReadHist {
			h.DiskIOReadBytesPerSec[k] = rb.Snapshot()
		}
	}
	if len(c.diskIOWriteHist) > 0 {
		h.DiskIOWriteBytesPerSec = make(map[string][]HistoryPoint, len(c.diskIOWriteHist))
		for k, rb := range c.diskIOWriteHist {
			h.DiskIOWriteBytesPerSec[k] = rb.Snapshot()
		}
	}
	if len(c.rxHist) > 0 {
		h.NetworkRxBytesPerSec = make(map[string][]HistoryPoint, len(c.rxHist))
		for k, rb := range c.rxHist {
			h.NetworkRxBytesPerSec[k] = rb.Snapshot()
		}
	}
	if len(c.txHist) > 0 {
		h.NetworkTxBytesPerSec = make(map[string][]HistoryPoint, len(c.txHist))
		for k, rb := range c.txHist {
			h.NetworkTxBytesPerSec[k] = rb.Snapshot()
		}
	}
	c.addOpenHABHistory(&h)
	return h
}

// addOpenHABHistory sets the openHAB series of h, each cut
// to the openHAB window before the latest fast tick (no cut before the first
// one). Called with c.mu held.
func (c *Collector) addOpenHABHistory(h *History) {
	if c.ohRSSHist == nil {
		return
	}
	cut := func(rb *RingBuffer[HistoryPoint]) []HistoryPoint {
		points := rb.Snapshot()
		if c.latest.Timestamp.IsZero() || c.cfg.OpenHAB.HistoryWindowHours <= 0 {
			return points
		}
		cutoff := c.latest.Timestamp.Add(-time.Duration(c.cfg.OpenHAB.HistoryWindowHours) * time.Hour)
		return dropPrefix(points, func(p HistoryPoint) bool { return !p.Timestamp.Before(cutoff) })
	}
	h.OpenHABRSSBytes = cut(c.ohRSSHist)
	h.OpenHABHeapUsedBytes = cut(c.ohHeapHist)
	h.OpenHABRestarts = cut(c.ohRestartHist)
}

// queueOpenHABSample is the OpenHABCollector's onSample hook. It stamps the
// sample with the time it reads while holding c.mu, so every waiting sample is
// newer than the start of every fast tick that drained before it, queues it
// for the next fast tick (the oldest is dropped beyond the openHAB capacity)
// and returns the time.
func (c *Collector) queueOpenHABSample(sample openHABSample) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	sample.at = c.openhab.now()
	c.ohWaiting = append(c.ohWaiting, sample)
	if over := len(c.ohWaiting) - max(c.cfg.OpenHAB.HistoryCapacity, 1); over > 0 {
		c.ohWaiting = append(c.ohWaiting[:0], c.ohWaiting[over:]...)
	}
	return sample.at
}

// evaluateOpenHABAlerts is the OpenHABCollector's onAlert hook. It hands the
// poll's sample to the alert engine and the resulting events to the notifier.
// It runs outside the bounded history queue, so every poll is evaluated
// exactly once, and holds no lock of the collector: the engine has its own.
func (c *Collector) evaluateOpenHABAlerts(sample alert.OpenHABSample) {
	events := c.alerts.EvaluateOpenHAB(sample)
	if c.notifier != nil && len(events) > 0 {
		c.notifier.Notify(events)
	}
}

// drainOpenHABSamples records the waiting openHAB samples in the series.
// Called from fastTick with c.mu held.
func (c *Collector) drainOpenHABSamples() {
	for _, s := range c.ohWaiting {
		if s.rssOK {
			c.ohRSSHist.Add(HistoryPoint{Timestamp: s.at, Value: float64(s.rssBytes)})
		}
		if s.heapOK {
			c.ohHeapHist.Add(HistoryPoint{Timestamp: s.at, Value: float64(s.heapBytes)})
		}
		if s.restart != 0 {
			c.ohRestartHist.Add(HistoryPoint{Timestamp: s.at, Value: float64(s.restart)})
		}
	}
	c.ohWaiting = c.ohWaiting[:0]
}

// HistoryGeneration returns a counter that increments every time fastTick
// records a new set of history points. Callers can compare successive
// values to tell whether History() would return anything different without
// having to call it (which deep-copies every ring buffer).
func (c *Collector) HistoryGeneration() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.historyGen
}

func (c *Collector) collectSysInfo() {
	info := c.sysInfo.Collect()
	if !c.cfg.DistroInfoEnabled {
		info.Distribution = ""
	}
	if !c.cfg.PiModelEnabled {
		info.PiModel = ""
	}
	if c.cfg.HostnameEnabled {
		name, err := c.sysInfo.hostname()
		if err != nil {
			c.log.Warn("could not read host name", "error", err)
		}
		info.Hostname = name
	}
	count, err := c.cpu.CoreCount()
	if err != nil {
		c.log.Warn("could not determine CPU core count", "error", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest.System = info
	c.latest.CPUCount = count
}

// fastTickSamples holds every metric fastTick reads before taking c.mu,
// plus each source's error, so history points and alerts can tell a real
// zero value apart from a failed or not yet available collection: such a
// source adds no scalar history point.
type fastTickSamples struct {
	now        time.Time
	cpuUsage   CPUUsage
	cpuErr     error
	cpuFreq    []CPUCoreFrequency
	load       LoadAverage
	temp       Temperature
	gpuTemp    *GPUTemperature
	pmicTemp   *PMICTemperature
	tempErr    error
	loadErr    error
	throttled  *Throttled
	mem        Memory
	swap       Swap
	memErr     error
	disks      []Disk
	diskErr    error
	diskIO     []DiskIO
	diskIOErr  error
	netIfaces  []NetworkInterface
	wireless   []Wireless
	sensors    []TemperatureSensor
	uptimeSecs float64
}

// collectFastTickSamples gathers every metric source fastTick needs. Each
// source's error is logged here (but never aborts the tick) so a single
// failing collector (e.g. no thermal zone on non-Pi hardware) leaves just
// that field at its zero value rather than blocking the others.
func (c *Collector) collectFastTickSamples(ctx context.Context) fastTickSamples {
	var s fastTickSamples
	s.now = time.Now()

	s.cpuUsage, s.cpuErr = c.cpu.Collect()
	if s.cpuErr != nil && !errors.Is(s.cpuErr, errNoPreviousSample) {
		c.log.Warn("cpu collection failed", "error", s.cpuErr)
	}
	var err error
	s.cpuFreq, err = c.cpuFreq.Collect()
	c.cpuFreqFailures.observe(c.log, "cpu frequency collection failed", err)
	s.load, s.loadErr = c.loadAvg.Collect()
	if s.loadErr != nil {
		c.log.Warn("load average collection failed", "error", s.loadErr)
	}
	s.temp, s.tempErr = c.temp.Collect()
	c.tempFailures.observe(c.log, "temperature collection failed", s.tempErr)
	s.gpuTemp, err = c.temp.CollectGPU(ctx)
	c.gpuTempFailures.observe(c.log, "gpu temperature collection failed", err)
	s.pmicTemp, err = c.temp.CollectPMIC(ctx)
	c.pmicTempFailures.observe(c.log, "pmic temperature collection failed", err)
	s.throttled, err = c.throttled.Collect(ctx)
	c.throttledFailures.observe(c.log, "throttled state collection failed", err)
	s.mem, s.swap, s.memErr = c.memory.Collect()
	if s.memErr != nil {
		c.log.Warn("memory collection failed", "error", s.memErr)
	}
	s.disks, s.diskErr = c.disk.Collect()
	if s.diskErr != nil {
		c.log.Warn("disk collection failed", "error", s.diskErr)
	}
	s.diskIO, s.diskIOErr = c.diskIO.Collect()
	if s.diskIOErr != nil {
		c.log.Warn("disk io collection failed", "error", s.diskIOErr)
	}
	if c.cfg.NetworkEnabled {
		s.netIfaces, err = c.network.Collect()
		if err != nil {
			c.log.Warn("network collection failed", "error", err)
		}
	}
	s.wireless, err = c.wireless.Collect()
	c.wirelessFailures.observe(c.log, "wireless collection failed", err)
	if c.cfg.HwmonEnabled {
		s.sensors, err = c.hwmon.Collect()
		c.hwmonFailures.observe(c.log, "hwmon sensor collection failed", err)
	}
	s.uptimeSecs, err = c.uptime.Collect()
	if err != nil {
		c.log.Warn("uptime collection failed", "error", err)
	}
	return s
}

func (c *Collector) fastTick(ctx context.Context) {
	s := c.collectFastTickSamples(ctx)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.latest.Timestamp = s.now
	c.latest.UptimeSeconds = s.uptimeSecs
	c.latest.CPU = s.cpuUsage
	c.latest.CPUValid = s.cpuErr == nil
	c.latest.CPUFrequency = s.cpuFreq
	c.latest.Load = s.load
	c.latest.Temperature = s.temp
	c.latest.TemperatureValid = s.tempErr == nil
	c.latest.GPUTemperature = s.gpuTemp
	c.latest.PMICTemperature = s.pmicTemp
	c.latest.Throttled = s.throttled
	c.latest.Memory = s.mem
	c.latest.Swap = s.swap
	c.latest.MemoryValid = s.memErr == nil
	if s.disks == nil {
		// A failed collection (e.g. /proc/mounts unreadable) leaves s.disks
		// nil; keep Snapshot.Disks marshaling as [] rather than null.
		s.disks = []Disk{}
	}
	c.latest.Disks = s.disks
	if s.diskIO == nil {
		// A failed collection (e.g. /proc/diskstats unreadable), or simply
		// the first tick with no prior sample to diff against, leaves
		// s.diskIO nil; keep Snapshot.DiskIO marshaling as [] rather than
		// null, matching Disks above.
		s.diskIO = []DiskIO{}
	}
	c.latest.DiskIO = s.diskIO
	c.latest.Network = s.netIfaces
	c.latest.Wireless = s.wireless
	c.latest.Sensors = s.sensors

	// A failed collection records no point: the zero value is no reading.
	addPoint := func(h *RingBuffer[HistoryPoint], err error, v float64) {
		if err == nil {
			h.Add(HistoryPoint{Timestamp: s.now, Value: v})
		}
	}
	addPoint(c.cpuHist, s.cpuErr, s.cpuUsage.OverallPercent)
	addPoint(c.l1Hist, s.loadErr, s.load.Load1)
	addPoint(c.l5Hist, s.loadErr, s.load.Load5)
	addPoint(c.l15Hist, s.loadErr, s.load.Load15)
	addPoint(c.tempHist, s.tempErr, s.temp.Celsius)
	addPoint(c.memHist, s.memErr, s.mem.UsedPercent)
	addPoint(c.swapHist, s.memErr, s.swap.UsedPercent)

	c.recordDeviceHistory(s.now, s.disks, s.diskIO, s.netIfaces)
	c.drainOpenHABSamples()
	c.historyGen++

	// Evaluate the freshly collected values against the alert thresholds.
	// The engine has its own lock and never calls back into the collector,
	// so doing this while c.mu is held cannot deadlock. Metrics whose
	// collection failed or is not yet available this tick are flagged invalid so
	// a bogus zero can't spuriously clear a real alert; the engine keeps their previous state.
	if c.alerts != nil {
		diskSamples := make([]alert.DiskSample, len(s.disks))
		for i, d := range s.disks {
			diskSamples[i] = alert.DiskSample{Mountpoint: d.Mountpoint, UsedPercent: d.UsedPercent}
		}
		events := c.alerts.Evaluate(alert.Sample{
			Timestamp:        s.now,
			CPUPercent:       s.cpuUsage.OverallPercent,
			CPUValid:         s.cpuErr == nil,
			TemperatureC:     s.temp.Celsius,
			TemperatureValid: s.tempErr == nil,
			MemoryPercent:    s.mem.UsedPercent,
			MemoryValid:      s.memErr == nil,
			SwapPercent:      s.swap.UsedPercent,
			SwapValid:        s.memErr == nil,
			Disks:            diskSamples,
			DisksValid:       s.diskErr == nil,
		})
		// Forward any transition events to the webhook notifier. Notify only
		// enqueues (never blocks), so a slow webhook can't stall collection.
		if c.notifier != nil && len(events) > 0 {
			c.notifier.Notify(events)
		}
	}
}

// recordDeviceHistory adds this tick's samples to the per-device history
// maps (diskHist, diskIOReadHist, diskIOWriteHist, rxHist, txHist) and
// evicts entries for devices that have vanished (unplugged USB drive,
// torn-down veth interface, ...), or those maps would otherwise grow
// without bound as devices churn. A device is only evicted once its
// *newest* sample falls outside the retained history window, not merely
// for being absent from this single tick: DiskCollector.Collect already
// skips mountpoints that fail to stat, so a device missing for one tick
// must keep its history rather than losing it immediately. Called from
// fastTick while c.mu is already held.
func (c *Collector) recordDeviceHistory(now time.Time, disks []Disk, diskIO []DiskIO, netIfaces []NetworkInterface) {
	diskKeys := make(map[string]struct{}, len(disks))
	for _, d := range disks {
		rb, ok := c.diskHist[d.Mountpoint]
		if !ok {
			rb = NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
			c.diskHist[d.Mountpoint] = rb
		}
		rb.Add(HistoryPoint{Timestamp: now, Value: d.UsedPercent})
		diskKeys[d.Mountpoint] = struct{}{}
	}
	diskIOKeys := make(map[string]struct{}, len(diskIO))
	for _, d := range diskIO {
		readRB, ok := c.diskIOReadHist[d.Device]
		if !ok {
			readRB = NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
			c.diskIOReadHist[d.Device] = readRB
		}
		readRB.Add(HistoryPoint{Timestamp: now, Value: d.ReadBytesPerSec})

		writeRB, ok := c.diskIOWriteHist[d.Device]
		if !ok {
			writeRB = NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
			c.diskIOWriteHist[d.Device] = writeRB
		}
		writeRB.Add(HistoryPoint{Timestamp: now, Value: d.WriteBytesPerSec})
		diskIOKeys[d.Device] = struct{}{}
	}
	netKeys := make(map[string]struct{}, len(netIfaces))
	for _, n := range netIfaces {
		rxRB, ok := c.rxHist[n.Name]
		if !ok {
			rxRB = NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
			c.rxHist[n.Name] = rxRB
		}
		rxRB.Add(HistoryPoint{Timestamp: now, Value: n.RxBytesPerSec})

		txRB, ok := c.txHist[n.Name]
		if !ok {
			txRB = NewRingBuffer[HistoryPoint](c.cfg.HistoryCapacity)
			c.txHist[n.Name] = txRB
		}
		txRB.Add(HistoryPoint{Timestamp: now, Value: n.TxBytesPerSec})
		netKeys[n.Name] = struct{}{}
	}

	historyWindow := c.fastInterval * time.Duration(c.cfg.HistoryCapacity)
	evictStaleSeries(c.diskHist, diskKeys, now, historyWindow)
	evictStaleSeries(c.diskIOReadHist, diskIOKeys, now, historyWindow)
	evictStaleSeries(c.diskIOWriteHist, diskIOKeys, now, historyWindow)
	evictStaleSeries(c.rxHist, netKeys, now, historyWindow)
	evictStaleSeries(c.txHist, netKeys, now, historyWindow)
}

// Processes returns the most recently computed top-N processes by CPU usage
// and by resident memory (RSS). When ProcessesEnabled is false, or before
// the first slow tick has run, it reports both rankings empty rather than a
// real reading.
func (c *Collector) Processes() Processes {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latestProcesses
}

// OpenHAB returns the latest openHAB status.
// With the poll disabled it reports not_installed.
func (c *Collector) OpenHAB() OpenHABStatus {
	if c.openhab == nil {
		return OpenHABStatus{State: OpenHABStateNotInstalled}
	}
	return c.openhab.Status()
}

// memoryTotal returns the total RAM of the latest snapshot in bytes, 0 before
// the first fast tick.
func (c *Collector) memoryTotal() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest.Memory.TotalBytes
}

// Alerts returns the current alert states and recent transition events. When
// alerting is disabled it reports enabled=false with no states or events.
func (c *Collector) Alerts() alert.Report {
	if c.alerts == nil {
		return alert.Report{Enabled: false, States: []alert.State{}, Events: []alert.Event{}}
	}
	return c.alerts.Report()
}

// evictStaleSeries deletes entries from hist whose key is not in current
// and whose newest sample is older than window. window <= 0 disables
// eviction (no history window configured to measure staleness against).
func evictStaleSeries(hist map[string]*RingBuffer[HistoryPoint], current map[string]struct{}, now time.Time, window time.Duration) {
	if window <= 0 {
		return
	}
	for key, rb := range hist {
		if _, ok := current[key]; ok {
			continue
		}
		newest, ok := rb.Newest()
		if !ok || now.Sub(newest.Timestamp) > window {
			delete(hist, key)
		}
	}
}

func (c *Collector) slowTick(ctx context.Context) {
	updates, err := c.updates.Collect(ctx)
	if err != nil {
		c.log.Warn("updates collection failed", "error", err)
		c.mu.Lock()
		c.latest.Updates.CheckStatus = UpdatesCheckFailed
		c.mu.Unlock()
	} else {
		updates.CheckStatus = UpdatesCheckOK
		c.mu.Lock()
		c.latest.Updates = updates
		c.mu.Unlock()
	}

	// Independent of the apt check above: an apt failure must not hide
	// Pi-hole's state, and vice versa.
	pihole, err := c.pihole.Collect()
	c.piholeFailures.observe(c.log, "pihole collection failed", err)
	if err == nil {
		c.mu.Lock()
		c.latest.Pihole = pihole
		c.mu.Unlock()
	}

	if !c.cfg.ProcessesEnabled {
		return
	}
	c.mu.RLock()
	coreCount := c.latest.CPUCount
	c.mu.RUnlock()
	procs, err := c.processes.Collect(c.cfg.ProcessesTopN, coreCount)
	if err != nil {
		c.log.Warn("process collection failed", "error", err)
		return
	}
	c.mu.Lock()
	c.latestProcesses = procs
	c.mu.Unlock()
}
