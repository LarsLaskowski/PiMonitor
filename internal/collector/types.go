// Package collector reads system metrics from /proc, /sys, and apt, and
// exposes them as a periodically refreshed Snapshot with short in-memory
// history.
package collector

import "time"

// CPUUsage is the instantaneous CPU utilization, derived from deltas
// between two /proc/stat samples.
type CPUUsage struct {
	OverallPercent float64   `json:"overall_percent"`
	PerCorePercent []float64 `json:"per_core_percent,omitempty"`
}

// CPUCoreFrequency is a single CPU core's current clock speed and active
// scaling governor, read from sysfs cpufreq.
type CPUCoreFrequency struct {
	Core     int     `json:"core"`
	MHz      float64 `json:"mhz"`
	Governor string  `json:"governor"`
}

// LoadAverage is the standard Unix load average as reported by the kernel.
type LoadAverage struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

// Temperature is a single thermal-zone reading.
type Temperature struct {
	Zone    string  `json:"zone"`
	Celsius float64 `json:"celsius"`
}

// GPUTemperature is the optional vcgencmd-sourced GPU/SoC temperature.
type GPUTemperature struct {
	Celsius float64 `json:"celsius"`
}

// PMICTemperature is the optional vcgencmd-sourced temperature of the
// Power-Management IC. Unlike GPUTemperature — which reads the same
// physical die sensor as Temperature, since CPU and GPU share the SoC die
// — the PMIC is a genuinely separate on-board sensor, and it exists only
// on the Raspberry Pi 4 and 5. Raspberry Pi OS does not expose it through
// sysfs hwmon, so TemperatureSensor below never carries it; `vcgencmd
// measure_temp pmic` is the only way to read it.
type PMICTemperature struct {
	Celsius float64 `json:"celsius"`
}

// TemperatureSensor is a single reading enumerated from the kernel's hwmon
// subsystem: the SoC sensor itself, or a genuinely separate sensor (a
// PoE-HAT fan controller, an NVMe/SSD drive, a user-attached I2C/1-Wire
// sensor, ...). Chip is the backing driver's hwmon "name" (e.g.
// "cpu_thermal", "nvme"); Label is a human-readable channel name (the
// sysfs "label" file when present, otherwise Chip plus channel index).
// Hwmon is the sysfs directory the reading came from (e.g. "hwmon3"),
// which disambiguates two chips that report the same Chip/Label - two NVMe
// drives both named "nvme" with a "Composite" channel, for instance - since
// Chip and Label alone cannot tell them apart. hwmon numbering is not
// guaranteed stable across reboots, so Hwmon identifies a sensor only
// within a single boot, not across restarts. This is additive breadth
// alongside the primary Temperature reading above, not a replacement for
// it.
type TemperatureSensor struct {
	Chip    string  `json:"chip"`
	Label   string  `json:"label"`
	Hwmon   string  `json:"hwmon"`
	Celsius float64 `json:"celsius"`
}

// Throttled is the Raspberry Pi under-voltage / throttling state decoded
// from the `vcgencmd get_throttled` bitmask. The *Now flags reflect the
// current state; the *SinceBoot flags latch whether the condition has
// occurred at any point since boot.
type Throttled struct {
	UnderVoltageNow          bool `json:"under_voltage_now"`
	FrequencyCappedNow       bool `json:"frequency_capped_now"`
	ThrottledNow             bool `json:"throttled_now"`
	SoftTempLimitNow         bool `json:"soft_temp_limit_now"`
	UnderVoltageSinceBoot    bool `json:"under_voltage_since_boot"`
	FrequencyCappedSinceBoot bool `json:"frequency_capped_since_boot"`
	ThrottledSinceBoot       bool `json:"throttled_since_boot"`
	SoftTempLimitSinceBoot   bool `json:"soft_temp_limit_since_boot"`
	// Raw is the original hex bitmask string (e.g. "0x50005").
	Raw string `json:"raw"`
}

// Memory holds RAM usage figures.
type Memory struct {
	TotalBytes     uint64  `json:"total_bytes"`
	AvailableBytes uint64  `json:"available_bytes"`
	UsedPercent    float64 `json:"used_percent"`
}

// Swap holds swap usage figures.
type Swap struct {
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

// Disk is the usage of a single mounted filesystem.
type Disk struct {
	Mountpoint  string  `json:"mountpoint"`
	Device      string  `json:"device"`
	FSType      string  `json:"fstype"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

// NetworkInterface is the throughput of a single network interface,
// computed from a delta between two /proc/net/dev samples.
type NetworkInterface struct {
	Name          string  `json:"name"`
	RxBytesPerSec float64 `json:"rx_bytes_per_sec"`
	TxBytesPerSec float64 `json:"tx_bytes_per_sec"`
}

// Wireless is the link quality and signal level of a single wireless
// network interface, read from /proc/net/wireless.
type Wireless struct {
	Interface   string  `json:"interface"`
	LinkQuality float64 `json:"link_quality"`
	SignalDBm   float64 `json:"signal_dbm"`
}

// DiskIO is the read/write throughput of a single block device, computed
// from a delta between two /proc/diskstats samples (sectors × 512 bytes).
type DiskIO struct {
	Device           string  `json:"device"`
	ReadBytesPerSec  float64 `json:"read_bytes_per_sec"`
	WriteBytesPerSec float64 `json:"write_bytes_per_sec"`
}

// Process is a single running process's identity and current CPU/memory
// usage, as reported by GET /api/v1/processes.
type Process struct {
	PID        int     `json:"pid"`
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	RSSBytes   uint64  `json:"rss_bytes"`
}

// Processes is the top-N running processes by CPU usage and by resident
// memory (RSS). It is recomputed on the slow tick (see
// Config.ProcessesTopN) rather than the fast one, since walking every
// /proc/<pid> entry is too costly to do at the same cadence as the other
// metrics, and is served by its own GET /api/v1/processes endpoint rather
// than folded into Snapshot, to bound the main snapshot's payload size.
type Processes struct {
	ByCPU    []Process `json:"by_cpu"`
	ByMemory []Process `json:"by_memory"`
}

// SystemInfo holds identity information that rarely changes at runtime.
type SystemInfo struct {
	KernelVersion string `json:"kernel_version"`
	Distribution  string `json:"distribution"`
	PiModel       string `json:"pi_model"`
	CPUModel      string `json:"cpu_model"`
	// Hostname is the kernel host name; empty when disabled or unreadable.
	Hostname string `json:"hostname,omitempty"`
}

// PackageUpdate is a single upgradable apt package.
type PackageUpdate struct {
	Name       string `json:"name"`
	NewVersion string `json:"new_version"`
	OldVersion string `json:"old_version,omitempty"`
	Arch       string `json:"arch,omitempty"`
}

// Updates summarizes available apt package updates and the freshness of
// the underlying apt cache (refreshed out-of-band by a root-privileged
// systemd timer; this process only ever reads it).
type Updates struct {
	Count           int             `json:"count"`
	Packages        []PackageUpdate `json:"packages,omitempty"`
	CacheAgeSeconds float64         `json:"cache_age_seconds"`
	Stale           bool            `json:"stale"`
	CheckedAt       time.Time       `json:"checked_at"`
	// CheckStatus is the state of the apt check: one of the UpdatesCheck
	// constants.
	CheckStatus string `json:"check_status"`
}

const (
	// UpdatesCheckOK means the latest apt check succeeded.
	UpdatesCheckOK = "ok"
	// UpdatesCheckNotChecked means no apt check has finished yet.
	UpdatesCheckNotChecked = "not_checked"
	// UpdatesCheckFailed means the latest apt check failed.
	UpdatesCheckFailed = "failed"
)

// PiholeComponent is the version state of one Pi-hole component (core,
// web or ftl), as last recorded by Pi-hole's own update checker.
type PiholeComponent struct {
	Name             string `json:"name"`
	InstalledVersion string `json:"installed_version"`
	LatestVersion    string `json:"latest_version,omitempty"`
	Branch           string `json:"branch,omitempty"`
	UpdateAvailable  bool   `json:"is_update_available"`
}

// Pihole reports whether a native Pi-hole v6+ installation was detected
// and whether Pi-hole itself has updates available. It is deliberately
// separate from Updates: Pi-hole is not installed through apt, so its
// updates never appear in Updates.Count, and folding them in would change
// what existing integrations read from updates.count. The underlying
// versions file is refreshed out-of-band by Pi-hole's own cron job; this
// process only ever reads it.
type Pihole struct {
	Installed       bool              `json:"is_installed"`
	UpdateAvailable bool              `json:"is_update_available"`
	Components      []PiholeComponent `json:"components,omitempty"`
	CacheAgeSeconds float64           `json:"cache_age_seconds,omitempty"`
	Stale           bool              `json:"stale,omitempty"`
	CheckedAt       time.Time         `json:"checked_at"`
}

// Snapshot is the full set of current metric values.
type Snapshot struct {
	Timestamp     time.Time `json:"timestamp"`
	UptimeSeconds float64   `json:"uptime_seconds"`
	CPU           CPUUsage  `json:"cpu"`
	// CPUValid reports whether the most recent fast tick read the CPU usage:
	// false before the first tick, on the first tick after start (no previous
	// sample) and after a failed read. It is kept out of the JSON via
	// json:"-" so the v1 shape stays unchanged; it exists for in-process
	// consumers such as the Prometheus renderer in internal/httpapi, which
	// must tell a real 0 % reading apart from no reading at all.
	CPUValid     bool               `json:"-"`
	CPUFrequency []CPUCoreFrequency `json:"cpu_frequency,omitempty"`
	Load         LoadAverage        `json:"load_average"`
	CPUCount     int                `json:"cpu_count"`
	Temperature  Temperature        `json:"temperature"`
	// TemperatureValid reports whether the most recent temperature
	// collection succeeded — false both before the first successful
	// collection and whenever the most recent one failed (e.g. no readable
	// thermal zone). Temperature itself stays a plain, non-pointer value so
	// the /api/v1/metrics JSON shape (which has always reported zero values
	// there rather than omitting the field) doesn't change; this field is
	// deliberately excluded from JSON via json:"-" and exists purely for
	// in-process consumers — namely the Prometheus renderer in
	// internal/httpapi — that need to tell a genuine 0°C reading apart from
	// no reading at all, the same distinction alert.Sample.TemperatureValid
	// already draws for the alert engine.
	TemperatureValid bool                `json:"-"`
	GPUTemperature   *GPUTemperature     `json:"gpu_temperature,omitempty"`
	PMICTemperature  *PMICTemperature    `json:"pmic_temperature,omitempty"`
	Sensors          []TemperatureSensor `json:"sensors,omitempty"`
	Throttled        *Throttled          `json:"throttled,omitempty"`
	Memory           Memory              `json:"memory"`
	Swap             Swap                `json:"swap"`
	// MemoryValid reports whether the most recent fast tick read the memory
	// and swap figures: false before the first tick and after a failed read.
	// It is kept out of the JSON via json:"-" so the v1 shape stays
	// unchanged; it exists for in-process consumers such as the Prometheus
	// renderer in internal/httpapi, which must tell a real 0 reading apart
	// from no reading at all.
	MemoryValid bool               `json:"-"`
	Disks       []Disk             `json:"disks"`
	DiskIO      []DiskIO           `json:"disk_io"`
	Network     []NetworkInterface `json:"network,omitempty"`
	Wireless    []Wireless         `json:"wireless,omitempty"`
	System      SystemInfo         `json:"system"`
	Updates     Updates            `json:"updates"`
	Pihole      Pihole             `json:"pihole"`
	UPS         UPSStatus          `json:"ups"`
}

// HistoryPoint is a single timestamped sample in a metric's ring buffer.
type HistoryPoint struct {
	Timestamp time.Time `json:"t"`
	Value     float64   `json:"v"`
}
