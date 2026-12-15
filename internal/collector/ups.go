package collector

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// States of the UPS status.
const (
	// UPSStateDisabled means the UPS read is switched off.
	UPSStateDisabled = "disabled"
	// UPSStatePending means no poll has finished yet.
	UPSStatePending = "pending"
	// UPSStateOK means the last poll read the variables.
	UPSStateOK = "ok"
	// UPSStateUnreachable means the upsd could not be reached.
	UPSStateUnreachable = "unreachable"
	// UPSStateError means the upsd answered with an error or garbage.
	UPSStateError = "error"
)

// Error codes of the UPS status that are not upsd's own ERR codes.
const (
	// UPSErrorNoUPS means upsd lists no UPS.
	UPSErrorNoUPS = "NO-UPS"
	// UPSErrorSeveralUPS means upsd lists several UPS and none is configured.
	UPSErrorSeveralUPS = "SEVERAL-UPS"
	// UPSErrorInvalidResponse means the answer does not follow the protocol.
	UPSErrorInvalidResponse = "INVALID-RESPONSE"
	// UPSErrorResponseTooLarge means the answer exceeded the size limit.
	UPSErrorResponseTooLarge = "RESPONSE-TOO-LARGE"
)

// UPSConfig configures a UPSCollector.
type UPSConfig struct {
	// Enabled switches the UPS read on.
	Enabled bool
	// Address is the host:port of the upsd.
	Address string
	// Name is the UPS name; empty means discovery through LIST UPS.
	Name string
	// Interval is the time between polls.
	Interval time.Duration
	// Timeout bounds one poll; zero means five seconds.
	Timeout time.Duration
	// Now returns the current time; nil means the wall clock.
	Now func() time.Time
}

// UPSStatus is the latest UPS reading, the "ups" object of the metrics.
type UPSStatus struct {
	State                       string     `json:"state"`
	Error                       string     `json:"error,omitempty"`
	Name                        string     `json:"name,omitempty"`
	CheckedAt                   *time.Time `json:"checked_at,omitempty"`
	StatusFlags                 []string   `json:"status_flags,omitempty"`
	BatteryChargePercent        *float64   `json:"battery_charge_percent,omitempty"`
	BatteryChargeLowPercent     *float64   `json:"battery_charge_low_percent,omitempty"`
	BatteryChargeWarningPercent *float64   `json:"battery_charge_warning_percent,omitempty"`
	BatteryRuntimeSeconds       *float64   `json:"battery_runtime_seconds,omitempty"`
	BatteryRuntimeLowSeconds    *float64   `json:"battery_runtime_low_seconds,omitempty"`
	LoadPercent                 *float64   `json:"load_percent,omitempty"`
	InputVoltageVolts           *float64   `json:"input_voltage_volts,omitempty"`
	OutputVoltageVolts          *float64   `json:"output_voltage_volts,omitempty"`
	BatteryVoltageVolts         *float64   `json:"battery_voltage_volts,omitempty"`
	RealpowerNominalWatts       *float64   `json:"realpower_nominal_watts,omitempty"`
}

// UPSCollector polls a NUT upsd for the status of one UPS.
type UPSCollector struct {
	cfg    UPSConfig
	log    *slog.Logger
	mu     sync.RWMutex
	status UPSStatus
}

// NewUPSCollector returns a collector for cfg; it does not poll.
func NewUPSCollector(cfg UPSConfig, log *slog.Logger) *UPSCollector {
	return &UPSCollector{cfg: cfg, log: log, status: UPSStatus{State: UPSStatePending}}
}

// Run polls at once and then every cfg.Interval until ctx ends.
func (c *UPSCollector) Run(ctx context.Context) {}

// Poll reads the UPS once and stores the result.
func (c *UPSCollector) Poll(ctx context.Context) {}

// Status returns the latest stored status.
func (c *UPSCollector) Status() UPSStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

var errUPSNotImplemented = errors.New("not implemented")

// splitNUTLine splits one protocol line into its elements.
func splitNUTLine(line string) ([]string, bool) {
	return nil, false
}

// readNUTList reads one LIST answer of the given kind.
func readNUTList(r *bufio.Reader, kind, name string) ([][]string, error) {
	return nil, errUPSNotImplemented
}

// parseNUTNumber parses a plain decimal number; only finite values pass.
func parseNUTNumber(s string) (float64, bool) {
	return 0, false
}

// parseUPSStatusFlags splits ups.status into its flag words, nil when invalid.
func parseUPSStatusFlags(s string) []string {
	return nil
}
