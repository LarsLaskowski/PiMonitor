package collector

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/larslaskowski/pimonitor/internal/config"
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

const (
	// upsMaxResponseBytes is the most raw bytes read from upsd per poll.
	upsMaxResponseBytes = 64 * 1024
	// upsDefaultTimeout bounds one poll when UPSConfig.Timeout is zero.
	upsDefaultTimeout = 5 * time.Second
	// upsDefaultInterval is the poll interval when UPSConfig.Interval is not positive.
	upsDefaultInterval = 5 * time.Second
	// upsMaxFlags is the most words ups.status may hold.
	upsMaxFlags = 16
)

var (
	upsNumberRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
	upsFlagRe   = regexp.MustCompile(`^[A-Z0-9]{1,16}$`)
	upsErrCode  = regexp.MustCompile(`^[A-Z0-9-]{1,32}$`)
)

// UPSCollector polls a NUT upsd for the status of one UPS.
type UPSCollector struct {
	cfg    UPSConfig
	log    *slog.Logger
	fail   failureLog
	mu     sync.RWMutex
	status UPSStatus
}

// NewUPSCollector returns a collector for cfg; it does not poll.
func NewUPSCollector(cfg UPSConfig, log *slog.Logger) *UPSCollector {
	if log == nil {
		log = slog.Default()
	}
	return &UPSCollector{cfg: cfg, log: log, status: UPSStatus{State: UPSStatePending}}
}

// Run polls at once and then every cfg.Interval until ctx ends. Polls run on
// this goroutine, so they never overlap.
func (c *UPSCollector) Run(ctx context.Context) {
	c.Poll(ctx)
	interval := c.cfg.Interval
	if interval <= 0 {
		interval = upsDefaultInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.Poll(ctx)
		}
	}
}

// Poll reads the UPS once and stores the result.
func (c *UPSCollector) Poll(ctx context.Context) {
	status, err := c.read(ctx)
	now := time.Now
	if c.cfg.Now != nil {
		now = c.cfg.Now
	}
	at := now()
	status.CheckedAt = &at
	if err != nil {
		var f *upsFailure
		if errors.As(err, &f) {
			status.State, status.Error = f.state, f.code
		} else {
			status.State = UPSStateUnreachable
		}
	} else {
		status.State = UPSStateOK
	}
	c.mu.Lock()
	c.status = status
	c.mu.Unlock()
	c.fail.observe(c.log, "UPS poll failed", err)
}

// Status returns the latest stored status.
func (c *UPSCollector) Status() UPSStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// upsFailure is a failed poll: the state and error code it stores and the
// fixed text it logs. The text never holds bytes upsd sent, except a
// validated ERR code.
type upsFailure struct {
	state string
	code  string
	err   error
}

func (f *upsFailure) Error() string { return f.err.Error() }
func (f *upsFailure) Unwrap() error { return f.err }

func (c *UPSCollector) timeout() time.Duration {
	if c.cfg.Timeout > 0 {
		return c.cfg.Timeout
	}
	return upsDefaultTimeout
}

func (c *UPSCollector) failure(state, code, format string, args ...any) *upsFailure {
	return &upsFailure{state: state, code: code, err: fmt.Errorf("upsd %s: "+format, append([]any{c.cfg.Address}, args...)...)}
}

// read performs one poll and returns the status it read (name and values)
// and the failure, if any.
func (c *UPSCollector) read(ctx context.Context) (UPSStatus, error) {
	status := UPSStatus{Name: c.cfg.Name}
	pollCtx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(pollCtx, "tcp", c.cfg.Address)
	if err != nil {
		return status, c.classify(pollCtx, fmt.Errorf("upsd %s: %w", c.cfg.Address, err), nil)
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := pollCtx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(pollCtx, func() { _ = conn.Close() })
	defer stop()

	lr := &io.LimitedReader{R: conn, N: upsMaxResponseBytes + 1}
	vars, err := c.talk(conn, bufio.NewReader(lr), &status)
	if err == nil && lr.N <= 0 {
		err = c.failure(UPSStateError, UPSErrorResponseTooLarge, "response larger than 64 KiB")
	}
	if err != nil {
		return status, c.classify(pollCtx, err, lr)
	}
	// The result is final once END was read; LOGOUT is a courtesy.
	_, _ = conn.Write([]byte("LOGOUT\n"))
	fillUPSValues(&status, vars)
	return status, nil
}

// classify maps an error of one poll to an upsFailure.
func (c *UPSCollector) classify(pollCtx context.Context, err error, lr *io.LimitedReader) error {
	var f *upsFailure
	if lr != nil && lr.N <= 0 {
		return c.failure(UPSStateError, UPSErrorResponseTooLarge, "response larger than 64 KiB")
	}
	if errors.As(err, &f) {
		return f
	}
	switch {
	case errors.Is(pollCtx.Err(), context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded):
		return c.failure(UPSStateUnreachable, "", "no complete answer within %s", c.timeout())
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return c.failure(UPSStateUnreachable, "", "connection closed before the answer ended")
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return &upsFailure{state: UPSStateUnreachable, err: err}
	}
	return c.failure(UPSStateUnreachable, "", "connection failed")
}

// talk runs the conversation on one connection and returns the variables.
func (c *UPSCollector) talk(w io.Writer, r *bufio.Reader, status *UPSStatus) (map[string]string, error) {
	name := c.cfg.Name
	if name == "" {
		if _, err := io.WriteString(w, "LIST UPS\n"); err != nil {
			return nil, err
		}
		items, err := readNUTList(r, "UPS", "")
		if err != nil {
			return nil, c.protocolError(err)
		}
		switch {
		case len(items) == 0:
			return nil, c.failure(UPSStateError, UPSErrorNoUPS, "no UPS listed")
		case len(items) > 1:
			return nil, c.failure(UPSStateError, UPSErrorSeveralUPS, "several UPS listed, set ups.name")
		}
		name = items[0][1]
		if !config.ValidUPSName(name) {
			return nil, c.failure(UPSStateError, UPSErrorInvalidResponse, "invalid response")
		}
		status.Name = name
	}
	if _, err := io.WriteString(w, "LIST VAR "+name+"\n"); err != nil {
		return nil, err
	}
	items, err := readNUTList(r, "VAR", name)
	if err != nil {
		return nil, c.protocolError(err)
	}
	vars := make(map[string]string, len(items))
	for _, it := range items {
		vars[it[2]] = it[3]
	}
	return vars, nil
}

// protocolError turns a readNUTList error into an upsFailure where it is a
// protocol error; I/O errors pass through.
func (c *UPSCollector) protocolError(err error) error {
	var pe *nutProtocolError
	if !errors.As(err, &pe) {
		return err
	}
	if pe.code != "" {
		return c.failure(UPSStateError, pe.code, "ERR %s", pe.code)
	}
	return c.failure(UPSStateError, UPSErrorInvalidResponse, "invalid response")
}

// nutProtocolError is a protocol violation or an ERR answer of upsd; code is
// the validated ERR code, empty for a violation.
type nutProtocolError struct{ code string }

func (e *nutProtocolError) Error() string { return "NUT protocol error" }

// fillUPSValues copies the known variables of vars into status.
func fillUPSValues(status *UPSStatus, vars map[string]string) {
	targets := []struct {
		variable string
		field    **float64
	}{
		{"battery.charge", &status.BatteryChargePercent},
		{"battery.charge.low", &status.BatteryChargeLowPercent},
		{"battery.charge.warning", &status.BatteryChargeWarningPercent},
		{"battery.runtime", &status.BatteryRuntimeSeconds},
		{"battery.runtime.low", &status.BatteryRuntimeLowSeconds},
		{"ups.load", &status.LoadPercent},
		{"input.voltage", &status.InputVoltageVolts},
		{"output.voltage", &status.OutputVoltageVolts},
		{"battery.voltage", &status.BatteryVoltageVolts},
		{"ups.realpower.nominal", &status.RealpowerNominalWatts},
	}
	for _, t := range targets {
		if raw, ok := vars[t.variable]; ok {
			if v, ok := parseNUTNumber(raw); ok {
				*t.field = &v
			}
		}
	}
	status.StatusFlags = parseUPSStatusFlags(vars["ups.status"])
}

// splitNUTLine splits one protocol line into its elements.
func splitNUTLine(line string) ([]string, bool) {
	var tokens []string
	var cur strings.Builder
	inToken := false
	flush := func() {
		if inToken {
			tokens = append(tokens, cur.String())
			cur.Reset()
			inToken = false
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case ch == ' ' || ch == '\t':
			flush()
		case ch == '#':
			flush()
			return tokens, true
		case ch == '\\':
			i++
			if i >= len(line) {
				return nil, false
			}
			cur.WriteByte(line[i])
			inToken = true
		case ch == '"' && !inToken:
			value, next, ok := readQuoted(line, i+1)
			if !ok {
				return nil, false
			}
			tokens = append(tokens, value)
			i = next
		default:
			cur.WriteByte(ch)
			inToken = true
		}
	}
	flush()
	return tokens, true
}

// readQuoted reads a quoted element whose first character is at start and
// returns its value and the index of the closing quote; the closing quote
// must be followed by the end of the line, a separator or a comment.
func readQuoted(line string, start int) (string, int, bool) {
	var b strings.Builder
	for i := start; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
			if i >= len(line) {
				return "", 0, false
			}
			b.WriteByte(line[i])
		case '"':
			if i+1 < len(line) && line[i+1] != ' ' && line[i+1] != '\t' && line[i+1] != '#' {
				return "", 0, false
			}
			return b.String(), i, true
		default:
			b.WriteByte(line[i])
		}
	}
	return "", 0, false
}

// readNUTLine reads one line and splits it.
func readNUTLine(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	tokens, ok := splitNUTLine(strings.TrimRight(line, "\r\n"))
	if !ok {
		return nil, &nutProtocolError{}
	}
	return tokens, nil
}

// readNUTList reads one LIST answer of the given kind.
func readNUTList(r *bufio.Reader, kind, name string) ([][]string, error) {
	begin := []string{"BEGIN", "LIST", kind}
	itemLen := 3
	if kind == "VAR" {
		begin = append(begin, name)
		itemLen = 4
	}
	if err := readNUTBegin(r, begin); err != nil {
		return nil, err
	}
	end := append([]string{"END"}, begin[1:]...)
	var items [][]string
	for {
		tokens, err := readNUTLine(r)
		if err != nil {
			return nil, err
		}
		if equalTokens(tokens, end) {
			return items, nil
		}
		if len(tokens) != itemLen || tokens[0] != kind || (kind == "VAR" && tokens[1] != name) {
			return nil, &nutProtocolError{}
		}
		items = append(items, tokens)
	}
}

// readNUTBegin reads the first line of an answer: begin, or an ERR line.
func readNUTBegin(r *bufio.Reader, begin []string) error {
	first, err := readNUTLine(r)
	if err != nil {
		return err
	}
	if len(first) > 0 && first[0] == "ERR" {
		if len(first) < 2 || !upsErrCode.MatchString(first[1]) {
			return &nutProtocolError{}
		}
		return &nutProtocolError{code: first[1]}
	}
	if !equalTokens(first, begin) {
		return &nutProtocolError{}
	}
	return nil
}

func equalTokens(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// parseNUTNumber parses a plain decimal number; only finite values pass.
func parseNUTNumber(s string) (float64, bool) {
	if !upsNumberRe.MatchString(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// parseUPSStatusFlags splits ups.status into its flag words, nil when invalid.
func parseUPSStatusFlags(s string) []string {
	words := strings.Fields(s)
	if len(words) == 0 || len(words) > upsMaxFlags {
		return nil
	}
	for _, w := range words {
		if !upsFlagRe.MatchString(w) {
			return nil
		}
	}
	return words
}
