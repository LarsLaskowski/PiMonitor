package collector

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/larslaskowski/pimonitor/internal/config"
)

// upsFullVarList is the LIST VAR answer of the test UPS "cp1000". Its
// variables and value formats are those of the NUT Device Dump Library entry
// Cyber_Power_Systems__CP1000PFCLCD__usbhid-ups__2.6.3__01.dev (upsc output
// of a CyberPower CP1000PFCLCD), wrapped in the VAR framing of NUT's
// docs/net-protocol.txt; the serials are the dump's placeholder CPS and the
// dump's "#BAD" annotations are dropped (docs/decisions/0058).
const upsFullVarList = `BEGIN LIST VAR cp1000
VAR cp1000 battery.charge "100"
VAR cp1000 battery.charge.low "10"
VAR cp1000 battery.charge.warning "20"
VAR cp1000 battery.mfr.date "CPS"
VAR cp1000 battery.runtime "2790"
VAR cp1000 battery.runtime.low "300"
VAR cp1000 battery.type "PbAcid"
VAR cp1000 battery.voltage "16.0"
VAR cp1000 battery.voltage.nominal "24"
VAR cp1000 device.mfr "CP1000PFCLCD"
VAR cp1000 device.model "CRDA103*AF1"
VAR cp1000 device.serial "CPS"
VAR cp1000 device.type "ups"
VAR cp1000 driver.name "usbhid-ups"
VAR cp1000 driver.parameter.pollfreq "30"
VAR cp1000 driver.parameter.pollinterval "2"
VAR cp1000 driver.parameter.port "auto"
VAR cp1000 driver.version "2.6.3"
VAR cp1000 driver.version.data "CyberPower HID 0.3"
VAR cp1000 driver.version.internal "0.35"
VAR cp1000 input.transfer.high "139"
VAR cp1000 input.transfer.low "88"
VAR cp1000 input.voltage "119.0"
VAR cp1000 input.voltage.nominal "120"
VAR cp1000 output.voltage "136.0"
VAR cp1000 ups.beeper.status "enabled"
VAR cp1000 ups.delay.shutdown "20"
VAR cp1000 ups.delay.start "30"
VAR cp1000 ups.load "12"
VAR cp1000 ups.mfr "CP1000PFCLCD"
VAR cp1000 ups.model "CRDA103*AF1"
VAR cp1000 ups.productid "0501"
VAR cp1000 ups.realpower.nominal "600"
VAR cp1000 ups.serial "CPS"
VAR cp1000 ups.status "OL"
VAR cp1000 ups.test.result "No test initiated"
VAR cp1000 ups.timer.shutdown "-60"
VAR cp1000 ups.timer.start "-60"
VAR cp1000 ups.vendorid "0764"
END LIST VAR cp1000
`

// upsListOne is the LIST UPS answer of a upsd serving only "cp1000".
const upsListOne = "BEGIN LIST UPS\nUPS cp1000 \"CyberPower CP1000PFCLCD\"\nEND LIST UPS\n"

// upsFullJSON is the status a poll of upsFullVarList at upsNow yields.
const upsFullJSON = `{"state":"ok","name":"cp1000","checked_at":"2026-12-01T10:00:00Z",` +
	`"status_flags":["OL"],"battery_charge_percent":100,"battery_charge_low_percent":10,` +
	`"battery_charge_warning_percent":20,"battery_runtime_seconds":2790,"battery_runtime_low_seconds":300,` +
	`"load_percent":12,"input_voltage_volts":119,"output_voltage_volts":136,"battery_voltage_volts":16,` +
	`"realpower_nominal_watts":600}`

// upsNow is the injected clock of the UPS tests.
var upsNow = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// upsVarKeys maps each NUT variable of the spec's N5 to its response key.
var upsVarKeys = []struct{ variable, key string }{
	{"battery.charge", "battery_charge_percent"},
	{"battery.charge.low", "battery_charge_low_percent"},
	{"battery.charge.warning", "battery_charge_warning_percent"},
	{"battery.runtime", "battery_runtime_seconds"},
	{"battery.runtime.low", "battery_runtime_low_seconds"},
	{"ups.load", "load_percent"},
	{"input.voltage", "input_voltage_volts"},
	{"output.voltage", "output_voltage_volts"},
	{"battery.voltage", "battery_voltage_volts"},
	{"ups.realpower.nominal", "realpower_nominal_watts"},
}

// fakeUPSDReply is the scripted answer of fakeUPSD to one command line.
type fakeUPSDReply struct {
	text   string // written as is
	close  bool   // close the connection after writing text
	silent bool   // never answer the command
}

// fakeUPSD is a NUT upsd stand-in on a local TCP listener. It records every
// command line it receives, answers each from a script keyed by the exact
// line, and can stay silent, close early or answer LIST VAR slowly. It
// counts connections and the most connections whose LIST VAR is still
// unanswered at once, which is the overlap of two polls.
type fakeUPSD struct {
	ln net.Listener
	wg sync.WaitGroup

	mu        sync.Mutex
	script    map[string]fakeUPSDReply
	silentAll bool
	delay     time.Duration
	commands  []string
	peers     []string
	conns     []net.Conn
	accepted  int
	open      int
	active    int
	maxActive int
}

// newFakeUPSD starts a fakeUPSD on a free loopback port.
func newFakeUPSD(t *testing.T) *fakeUPSD {
	t.Helper()
	return listenFakeUPSD(t, "127.0.0.1:0")
}

// listenFakeUPSD starts a fakeUPSD on addr; the test's cleanup stops it.
func listenFakeUPSD(t *testing.T, addr string) *fakeUPSD {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listen %s: %v", addr, err)
	}
	f := &fakeUPSD{ln: ln, script: map[string]fakeUPSDReply{}}
	f.wg.Add(1)
	go f.serve()
	t.Cleanup(f.Close)
	return f
}

// Close stops the listener and every open connection and waits for them.
func (f *fakeUPSD) Close() {
	_ = f.ln.Close()
	f.mu.Lock()
	for _, c := range f.conns {
		_ = c.Close()
	}
	f.mu.Unlock()
	f.wg.Wait()
}

func (f *fakeUPSD) addr() string { return f.ln.Addr().String() }

func (f *fakeUPSD) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

// set scripts the answer to the exact command line cmd.
func (f *fakeUPSD) set(cmd string, r fakeUPSDReply) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script[cmd] = r
}

// setSilent makes the fake read and record commands without answering.
func (f *fakeUPSD) setSilent(silent bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.silentAll = silent
}

// setDelay delays each LIST VAR answer by d.
func (f *fakeUPSD) setDelay(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = d
}

func (f *fakeUPSD) serve() {
	defer f.wg.Done()
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		f.accepted++
		f.open++
		f.active++
		f.maxActive = max(f.maxActive, f.active)
		f.conns = append(f.conns, c)
		f.peers = append(f.peers, c.RemoteAddr().String())
		f.mu.Unlock()
		f.wg.Add(1)
		go f.handle(c)
	}
}

// handle serves one connection. The connection stops counting as active just
// before its LIST VAR answer is written, so a client that waits for the
// answer before it dials again is never seen twice.
func (f *fakeUPSD) handle(c net.Conn) {
	released := false
	release := func() {
		if !released {
			released = true
			f.mu.Lock()
			f.active--
			f.mu.Unlock()
		}
	}
	defer func() {
		release()
		_ = c.Close()
		f.mu.Lock()
		f.open--
		f.mu.Unlock()
		f.wg.Done()
	}()
	r := bufio.NewReader(c)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSuffix(line, "\n")
		reply, delay := f.record(cmd)
		if reply.silent {
			continue
		}
		if strings.HasPrefix(cmd, "LIST VAR ") {
			time.Sleep(delay)
			release()
		}
		_, _ = c.Write([]byte(reply.text))
		if reply.close {
			return
		}
	}
}

// record stores cmd and returns its scripted answer.
func (f *fakeUPSD) record(cmd string) (fakeUPSDReply, time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, cmd)
	if f.silentAll {
		return fakeUPSDReply{silent: true}, f.delay
	}
	if r, ok := f.script[cmd]; ok {
		return r, f.delay
	}
	if cmd == "LOGOUT" {
		return fakeUPSDReply{text: "OK Goodbye\n", close: true}, f.delay
	}
	return fakeUPSDReply{text: "ERR UNKNOWN-COMMAND\n"}, f.delay
}

// serveFixture scripts the fake as a upsd serving upsFullVarList.
func (f *fakeUPSD) serveFixture() {
	f.set("LIST UPS", fakeUPSDReply{text: upsListOne})
	f.set("LIST VAR cp1000", fakeUPSDReply{text: upsFullVarList})
}

// waitIdle waits up to 2 s until no connection is open, so every command a
// finished poll sent has been recorded.
func (f *fakeUPSD) waitIdle(t *testing.T) {
	t.Helper()
	if !waitWithin(2*time.Second, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.open == 0
	}) {
		t.Fatal("fake upsd still has an open connection 2 s after the poll")
	}
}

// waitAccepted reports whether the fake accepted n connections within 2 s.
func (f *fakeUPSD) waitAccepted(n int) bool {
	return waitWithin(2*time.Second, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.accepted >= n
	})
}

func (f *fakeUPSD) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.commands)
}

func (f *fakeUPSD) peerAddrs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.peers)
}

func (f *fakeUPSD) counts() (accepted, maxActive int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.accepted, f.maxActive
}

// waitWithin polls cond every 2 ms for up to d.
func waitWithin(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}

func withUPSTimeout(d time.Duration) func(*UPSConfig) {
	return func(c *UPSConfig) { c.Timeout = d }
}

func withUPSInterval(d time.Duration) func(*UPSConfig) {
	return func(c *UPSConfig) { c.Interval = d }
}

// newUPSTestCollector builds a UPSCollector against addr with the clock
// upsNow, a 2 s timeout and a capturing debug logger.
func newUPSTestCollector(addr, name string, opts ...func(*UPSConfig)) (*UPSCollector, *bytes.Buffer) {
	cfg := UPSConfig{
		Enabled:  true,
		Address:  addr,
		Name:     name,
		Interval: time.Hour,
		Timeout:  2 * time.Second,
		Now:      func() time.Time { return upsNow },
	}
	for _, o := range opts {
		o(&cfg)
	}
	log, buf := newCapturingLogger()
	return NewUPSCollector(cfg, log), buf
}

func pollUPS(c *UPSCollector) UPSStatus {
	c.Poll(context.Background())
	return c.Status()
}

// startUPSRun runs c.Run until the returned stop function cancels it; stop
// fails the test when Run does not return within 3 s.
func startUPSRun(t *testing.T, c *UPSCollector) (stop func()) {
	t.Helper()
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
		case <-time.After(3 * time.Second):
			t.Fatal("UPSCollector.Run did not return within 3 s of cancellation")
		}
	}
}

// upsJSONMap returns the JSON object of s as a map.
func upsJSONMap(t *testing.T, s UPSStatus) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal([]byte(mustJSON(t, s)), &m); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	return m
}

// upsFullMap returns upsFullJSON as a map.
func upsFullMap(t *testing.T) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal([]byte(upsFullJSON), &m); err != nil {
		t.Fatalf("unmarshal upsFullJSON: %v", err)
	}
	return m
}

// upsReplaceVar returns upsFullVarList with the line of variable replaced by
// lines (none drops it); it fails the test unless the line occurs once.
func upsReplaceVar(t *testing.T, variable string, lines ...string) string {
	t.Helper()
	prefix := "VAR cp1000 " + variable + " "
	var out []string
	found := 0
	for _, l := range strings.Split(upsFullVarList, "\n") {
		if strings.HasPrefix(l, prefix) {
			found++
			out = append(out, lines...)
			continue
		}
		out = append(out, l)
	}
	if found != 1 {
		t.Fatalf("fixture has %d lines for %s, want 1", found, variable)
	}
	return strings.Join(out, "\n")
}

func upsVarLine(variable, rawValue string) string {
	return "VAR cp1000 " + variable + " " + rawValue
}

func TestUPSCollector_Poll_OK_AC1(t *testing.T) {
	tests := []struct {
		name string
		ups  string
		want []string
	}{
		{"AC1 discovered UPS", "", []string{"LIST UPS", "LIST VAR cp1000", "LOGOUT"}},
		{"AC1 configured UPS", "cp1000", []string{"LIST VAR cp1000", "LOGOUT"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeUPSD(t)
			f.serveFixture()
			addr := config.UPS{Host: "127.0.0.1", Port: f.port()}.Address()
			c, _ := newUPSTestCollector(addr, tc.ups)

			got := mustJSON(t, pollUPS(c))

			if got != upsFullJSON {
				t.Fatalf("AC1 status = %s, want %s", got, upsFullJSON)
			}
			f.waitIdle(t)
			if cmds := f.recorded(); !slices.Equal(cmds, tc.want) {
				t.Fatalf("AC1 commands = %q, want %q", cmds, tc.want)
			}
		})
	}
}

// upsVarCase is one row of TestUPSCollector_Poll_OptionalVariables_AC2: the
// LIST VAR answer, the key it changes and the key's value (nil: absent).
type upsVarCase struct {
	name string
	list string
	key  string
	want any
}

// upsNonNumbers are quoted values that are no decimal number (E6).
var upsNonNumbers = []struct{ label, raw string }{
	{"n/a", `"n/a"`},
	{"NaN", `"NaN"`},
	{"empty", `""`},
	{"hex float", `"0x1p4"`},
	{"exponent", `"1e3"`},
	{"Inf", `"Inf"`},
	{"plus sign", `"+5"`},
	{"trailing dot", `"5."`},
	{"leading dot", `".5"`},
	{"comma", `"1,5"`},
	{"1 and 400 zeros", `"1` + strings.Repeat("0", 400) + `"`},
	{"-1 and 400 zeros", `"-1` + strings.Repeat("0", 400) + `"`},
}

func upsVarCases(t *testing.T) []upsVarCase {
	t.Helper()
	var cases []upsVarCase
	for _, v := range upsVarKeys {
		cases = append(cases, upsVarCase{"AC2 " + v.variable + " missing", upsReplaceVar(t, v.variable), v.key, nil})
		for _, n := range upsNonNumbers {
			list := upsReplaceVar(t, v.variable, upsVarLine(v.variable, n.raw))
			cases = append(cases, upsVarCase{"AC2 " + v.variable + " " + n.label, list, v.key, nil})
		}
	}
	seventeen := strings.Repeat("ABCD ", 17)
	return append(cases,
		upsVarCase{"AC2 charge 150 unclamped", upsReplaceVar(t, "battery.charge", upsVarLine("battery.charge", `"150"`)), "battery_charge_percent", 150.0},
		upsVarCase{"AC2 charge -5 unclamped", upsReplaceVar(t, "battery.charge", upsVarLine("battery.charge", `"-5"`)), "battery_charge_percent", -5.0},
		upsVarCase{"AC2 load with fraction", upsReplaceVar(t, "ups.load", upsVarLine("ups.load", `"12.75"`)), "load_percent", 12.75},
		upsVarCase{"AC2 escaped digit", upsReplaceVar(t, "battery.charge", upsVarLine("battery.charge", `"9\5"`)), "battery_charge_percent", 95.0},
		upsVarCase{"AC2 comment after value", upsReplaceVar(t, "ups.load", upsVarLine("ups.load", `"33" # load in %`)), "load_percent", 33.0},
		upsVarCase{"AC2 later duplicate wins", upsReplaceVar(t, "battery.charge",
			upsVarLine("battery.charge", `"50"`), upsVarLine("battery.charge", `"60"`)), "battery_charge_percent", 60.0},
		upsVarCase{"AC2 unknown variables ignored", upsReplaceVar(t, "ups.vendorid", upsVarLine("ups.vendorid", `"0764"`),
			upsVarLine("ups.weird", `"<b>\"x\"</b>"`), upsVarLine("battery.charge.extra", `"999"`)), "load_percent", 12.0},
		upsVarCase{"AC2 status empty", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", `""`)), "status_flags", nil},
		upsVarCase{"AC2 status flags in order", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", `"OB DISCHRG LB"`)),
			"status_flags", []any{"OB", "DISCHRG", "LB"}},
		upsVarCase{"AC2 status 16 words", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", `"`+strings.Repeat("OL ", 15)+`OL"`)),
			"status_flags", slices.Repeat([]any{"OL"}, 16)},
		upsVarCase{"AC2 status 17 words", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", `"`+strings.TrimSpace(seventeen)+`"`)),
			"status_flags", nil},
		upsVarCase{"AC2 status 17-character word", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", `"OL `+strings.Repeat("A", 17)+`"`)),
			"status_flags", nil},
		upsVarCase{"AC2 status lower case", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", `"ol"`)), "status_flags", nil},
		upsVarCase{"AC2 status control character", upsReplaceVar(t, "ups.status", upsVarLine("ups.status", "\"OL\x07\"")), "status_flags", nil},
	)
}

func checkUPSVarCase(t *testing.T, tc upsVarCase) {
	t.Helper()
	f := newFakeUPSD(t)
	f.set("LIST VAR cp1000", fakeUPSDReply{text: tc.list})
	c, _ := newUPSTestCollector(f.addr(), "cp1000")

	got := pollUPS(c)

	want := upsFullMap(t)
	if tc.want == nil {
		delete(want, tc.key)
	} else {
		want[tc.key] = tc.want
	}
	if gotMap := upsJSONMap(t, got); !reflect.DeepEqual(gotMap, want) {
		t.Fatalf("status = %v, want %v", gotMap, want)
	}
	if _, err := json.Marshal(Snapshot{UPS: got}); err != nil {
		t.Fatalf("json.Marshal(Snapshot) = %v, want nil", err)
	}
}

func TestUPSCollector_Poll_OptionalVariables_AC2(t *testing.T) {
	for _, tc := range upsVarCases(t) {
		t.Run(tc.name, func(t *testing.T) { checkUPSVarCase(t, tc) })
	}
}

func TestSplitNUTLine_AC2(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		want   []string
		wantOK bool
	}{
		{"AC2 plain words", "BEGIN LIST VAR cp1000", []string{"BEGIN", "LIST", "VAR", "cp1000"}, true},
		{"AC2 quoted value", `VAR u x "No test initiated"`, []string{"VAR", "u", "x", "No test initiated"}, true},
		{"AC2 escaped quote and backslash", `VAR u x "a \"b\" \\ c"`, []string{"VAR", "u", "x", `a "b" \ c`}, true},
		{"AC2 hash inside quotes", `VAR u x "a # b"`, []string{"VAR", "u", "x", "a # b"}, true},
		{"AC2 comment outside quotes", `VAR u x "1" # trailing`, []string{"VAR", "u", "x", "1"}, true},
		{"AC2 comment only", "# nothing", nil, true},
		{"AC2 empty quoted element", `VAR u x ""`, []string{"VAR", "u", "x", ""}, true},
		{"AC2 escaped space outside quotes", `a\ b c`, []string{"a b", "c"}, true},
		{"AC2 tab and repeated spaces", "A\tB  C", []string{"A", "B", "C"}, true},
		{"AC2 quote inside a word", `a"b c`, []string{`a"b`, "c"}, true},
		{"AC2 equals sign", "a=b", []string{"a=b"}, true},
		{"AC2 unterminated quote", `VAR u x "open`, nil, false},
		{"AC2 trailing backslash", `VAR u x a\`, nil, false},
		{"AC2 trailing backslash in quotes", `VAR u x "a\`, nil, false},
		{"AC2 text right after the closing quote", `VAR u x "1"b`, nil, false},
		{"AC2 comment right after the closing quote", `VAR u x "1"# c`, []string{"VAR", "u", "x", "1"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := splitNUTLine(tc.line)

			if ok != tc.wantOK {
				t.Fatalf("splitNUTLine(%q) ok = %v, want %v (tokens %q)", tc.line, ok, tc.wantOK, got)
			}
			if tc.wantOK && (!slices.Equal(got, tc.want) || len(got) != len(tc.want)) {
				t.Fatalf("splitNUTLine(%q) = %q, want %q", tc.line, got, tc.want)
			}
		})
	}
}

func TestParseUPSStatusFlags_AC2(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"AC2 one flag", "OL", []string{"OL"}},
		{"AC2 two flags in order", "OL CHRG", []string{"OL", "CHRG"}},
		{"AC2 repeated space", "OB  DISCHRG", []string{"OB", "DISCHRG"}},
		{"AC2 16 words", strings.TrimSpace(strings.Repeat("OL ", 16)), slices.Repeat([]string{"OL"}, 16)},
		{"AC2 16-character word", strings.Repeat("A", 16), []string{strings.Repeat("A", 16)}},
		{"AC2 digits", "OL2", []string{"OL2"}},
		{"AC2 17 words", strings.TrimSpace(strings.Repeat("OL ", 17)), nil},
		{"AC2 17-character word", strings.Repeat("A", 17), nil},
		{"AC2 lower case", "ol", nil},
		{"AC2 control character", "OL\x07", nil},
		{"AC2 markup", "<img>", nil},
		{"AC2 empty", "", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseUPSStatusFlags(tc.in)

			if !slices.Equal(got, tc.want) || (got == nil) != (tc.want == nil) {
				t.Fatalf("parseUPSStatusFlags(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func hasListVar(cmds []string) bool {
	return slices.ContainsFunc(cmds, func(c string) bool { return strings.HasPrefix(c, "LIST VAR") })
}

// checkUPSDiscoveryOK polls a fake serving the UPS listed as upsName with
// the configured name cfgName and checks the status and the command lines.
func checkUPSDiscoveryOK(t *testing.T, upsName, cfgName string, wantCmds []string) {
	t.Helper()
	f := newFakeUPSD(t)
	f.set("LIST UPS", fakeUPSDReply{text: strings.ReplaceAll(upsListOne, "cp1000", upsName)})
	f.set("LIST VAR "+upsName, fakeUPSDReply{text: strings.ReplaceAll(upsFullVarList, "cp1000", upsName)})
	c, _ := newUPSTestCollector(f.addr(), cfgName)

	got := pollUPS(c)

	if got.State != UPSStateOK || got.Name != upsName {
		t.Fatalf("AC3 state, name = %q, %q, want %q, %q", got.State, got.Name, UPSStateOK, upsName)
	}
	f.waitIdle(t)
	if cmds := f.recorded(); !slices.Equal(cmds, wantCmds) {
		t.Fatalf("AC3 commands = %q, want %q", cmds, wantCmds)
	}
}

// checkUPSDiscoveryFailure polls a fake whose LIST UPS answer is list with
// an empty configured name and checks the error code and that no LIST VAR
// was sent.
func checkUPSDiscoveryFailure(t *testing.T, list, wantCode string) {
	t.Helper()
	f := newFakeUPSD(t)
	f.set("LIST UPS", fakeUPSDReply{text: list})
	c, _ := newUPSTestCollector(f.addr(), "")

	got := pollUPS(c)

	if got.State != UPSStateError || got.Error != wantCode {
		t.Fatalf("AC3 state, error = %q, %q, want %q, %q", got.State, got.Error, UPSStateError, wantCode)
	}
	f.waitIdle(t)
	if cmds := f.recorded(); hasListVar(cmds) || !slices.Contains(cmds, "LIST UPS") {
		t.Fatalf("AC3 commands = %q, want LIST UPS and no LIST VAR", cmds)
	}
}

func TestUPSCollector_Poll_Discovery_AC3(t *testing.T) {
	t.Run("AC3 configured name sends only LIST VAR of it", func(t *testing.T) {
		checkUPSDiscoveryOK(t, "myups", "myups", []string{"LIST VAR myups", "LOGOUT"})
	})
	t.Run("AC3 empty name sends LIST UPS then LIST VAR of the listed name", func(t *testing.T) {
		checkUPSDiscoveryOK(t, "cp1000", "", []string{"LIST UPS", "LIST VAR cp1000", "LOGOUT"})
	})
	failures := []struct {
		name string
		list string
		want string
	}{
		{"AC3 no UPS", "BEGIN LIST UPS\nEND LIST UPS\n", UPSErrorNoUPS},
		{"AC3 two UPS", "BEGIN LIST UPS\nUPS a \"A\"\nUPS b \"B\"\nEND LIST UPS\n", UPSErrorSeveralUPS},
		{"AC3 listed name with space", "BEGIN LIST UPS\nUPS \"a b\" \"A\"\nEND LIST UPS\n", UPSErrorInvalidResponse},
		{"AC3 listed name with semicolon", "BEGIN LIST UPS\nUPS x;y \"A\"\nEND LIST UPS\n", UPSErrorInvalidResponse},
		{"AC3 listed name of 65 characters", "BEGIN LIST UPS\nUPS " + strings.Repeat("a", 65) + " \"A\"\nEND LIST UPS\n", UPSErrorInvalidResponse},
		{"AC3 ERR answer to LIST UPS", "ERR ACCESS-DENIED\n", "ACCESS-DENIED"},
		{"AC3 non-NUT answer to LIST UPS", "HTTP/1.1 400 Bad Request\n", UPSErrorInvalidResponse},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) { checkUPSDiscoveryFailure(t, tc.list, tc.want) })
	}
}

// upsListOfSize returns a well-formed LIST VAR answer for cp1000 of exactly
// size bytes, padded with unknown variables.
func upsListOfSize(t *testing.T, size int) string {
	t.Helper()
	const head, tail = "BEGIN LIST VAR cp1000\n", "END LIST VAR cp1000\n"
	var b strings.Builder
	b.WriteString(head)
	for i := 0; b.Len()+len(tail) < size; i++ {
		prefix := fmt.Sprintf("VAR cp1000 pad.%05d \"", i)
		room := size - len(tail) - b.Len() - len(prefix) - len("\"\n")
		if room < 0 {
			t.Fatalf("cannot pad the answer to %d bytes", size)
		}
		b.WriteString(prefix + strings.Repeat("x", min(room, 200)) + "\"\n")
	}
	b.WriteString(tail)
	if b.Len() != size {
		t.Fatalf("padded answer has %d bytes, want %d", b.Len(), size)
	}
	return b.String()
}

// upsFailureCase is one row of TestUPSCollector_Poll_Failures_AC4: a change
// to the fake after a successful poll and the status the next poll yields.
type upsFailureCase struct {
	name      string
	timeout   time.Duration
	change    func(f *fakeUPSD)
	wantState string
	wantError string
}

func upsAnswer(text string, closeAfter bool) func(f *fakeUPSD) {
	return func(f *fakeUPSD) { f.set("LIST VAR cp1000", fakeUPSDReply{text: text, close: closeAfter}) }
}

func upsFailureCases(t *testing.T) []upsFailureCase {
	t.Helper()
	const begin, end = "BEGIN LIST VAR cp1000\n", "END LIST VAR cp1000\n"
	unreachable := func(name string, change func(*fakeUPSD)) upsFailureCase {
		return upsFailureCase{name: name, change: change, wantState: UPSStateUnreachable}
	}
	failed := func(name, code string, change func(*fakeUPSD)) upsFailureCase {
		return upsFailureCase{name: name, change: change, wantState: UPSStateError, wantError: code}
	}
	silent := unreachable("AC4 silent peer abandoned at the timeout", func(f *fakeUPSD) { f.setSilent(true) })
	silent.timeout = 50 * time.Millisecond
	return []upsFailureCase{
		unreachable("AC4 connection refused", func(f *fakeUPSD) { f.Close() }),
		silent,
		unreachable("AC4 close before any answer", upsAnswer("", true)),
		unreachable("AC4 close mid-list", upsAnswer(begin+"VAR cp1000 battery.charge \"100\"\n", true)),
		failed("AC4 ERR DATA-STALE", "DATA-STALE", upsAnswer("ERR DATA-STALE\n", false)),
		failed("AC4 ERR DRIVER-NOT-CONNECTED", "DRIVER-NOT-CONNECTED", upsAnswer("ERR DRIVER-NOT-CONNECTED\n", false)),
		failed("AC4 ERR with extra element", "ACCESS-DENIED", upsAnswer("ERR ACCESS-DENIED extra\n", false)),
		failed("AC4 ERR malformed code", UPSErrorInvalidResponse, upsAnswer("ERR bad!code\n", false)),
		failed("AC4 ERR lower-case code", UPSErrorInvalidResponse, upsAnswer("ERR data-stale\n", false)),
		failed("AC4 ERR code of 33 characters", UPSErrorInvalidResponse, upsAnswer("ERR "+strings.Repeat("A", 33)+"\n", false)),
		failed("AC4 ERR without code", UPSErrorInvalidResponse, upsAnswer("ERR\n", false)),
		failed("AC4 ERR inside the list", UPSErrorInvalidResponse, upsAnswer(begin+"ERR DATA-STALE\n", false)),
		failed("AC4 HTTP answer", UPSErrorInvalidResponse, upsAnswer("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n", true)),
		failed("AC4 binary garbage", UPSErrorInvalidResponse, upsAnswer("\x00\xff\x01\n", false)),
		failed("AC4 VAR of another UPS", UPSErrorInvalidResponse, upsAnswer(begin+"VAR other battery.charge \"100\"\n"+end, false)),
		failed("AC4 BEGIN of another UPS", UPSErrorInvalidResponse, upsAnswer("BEGIN LIST VAR other\n"+end, false)),
		failed("AC4 END of another UPS", UPSErrorInvalidResponse, upsAnswer(begin+"END LIST VAR other\n", false)),
		failed("AC4 UPS line inside LIST VAR", UPSErrorInvalidResponse, upsAnswer(begin+"UPS cp1000 \"x\"\n"+end, false)),
		failed("AC4 VAR line with three elements", UPSErrorInvalidResponse, upsAnswer(begin+"VAR cp1000 battery.charge\n"+end, false)),
		failed("AC4 VAR line with five elements", UPSErrorInvalidResponse, upsAnswer(begin+"VAR cp1000 battery.charge \"1\" \"2\"\n"+end, false)),
		failed("AC4 unterminated quote", UPSErrorInvalidResponse, upsAnswer(begin+"VAR cp1000 battery.charge \"100\n"+end, false)),
		failed("AC4 answer of 64 KiB + 1 bytes", UPSErrorResponseTooLarge, upsAnswer(upsListOfSize(t, 64*1024+1), false)),
		failed("AC4 endless line", UPSErrorResponseTooLarge, upsAnswer(strings.Repeat("A", 70000), false)),
	}
}

// checkUPSFailure fails t unless s has the state and error code and holds
// no value, only state, error, name and checked_at.
func checkUPSFailure(t *testing.T, s UPSStatus, wantState, wantError string) {
	t.Helper()
	if s.State != wantState || s.Error != wantError {
		t.Fatalf("AC4 state, error = %q, %q, want %q, %q", s.State, s.Error, wantState, wantError)
	}
	m := upsJSONMap(t, s)
	for k := range m {
		if !slices.Contains([]string{"state", "error", "name", "checked_at"}, k) {
			t.Fatalf("AC4 status %v keeps %q from the earlier poll, want no values", m, k)
		}
	}
	if m["checked_at"] != "2026-12-01T10:00:00Z" {
		t.Fatalf("AC4 checked_at = %v, want 2026-12-01T10:00:00Z", m["checked_at"])
	}
}

// pollAfterOK polls the full fixture once, applies change and polls again.
func pollAfterOK(t *testing.T, timeout time.Duration, change func(*fakeUPSD)) UPSStatus {
	t.Helper()
	f := newFakeUPSD(t)
	f.serveFixture()
	if timeout == 0 {
		timeout = 2 * time.Second
	}
	c, _ := newUPSTestCollector(f.addr(), "cp1000", withUPSTimeout(timeout))
	if first := pollUPS(c); first.State != UPSStateOK {
		t.Fatalf("first poll state = %q, want %q", first.State, UPSStateOK)
	}
	change(f)
	return pollUPS(c)
}

func TestUPSCollector_Poll_Failures_AC4(t *testing.T) {
	for _, tc := range upsFailureCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			got := pollAfterOK(t, tc.timeout, tc.change)

			checkUPSFailure(t, got, tc.wantState, tc.wantError)
		})
	}
	oks := []struct {
		name   string
		change func(*fakeUPSD)
	}{
		{"AC4 answer of exactly 64 KiB is read", upsAnswer(upsListOfSize(t, 64*1024), false)},
		{"AC4 garbage LOGOUT reply keeps ok", func(f *fakeUPSD) {
			f.set("LOGOUT", fakeUPSDReply{text: "\x00garbage\n", close: true})
		}},
		{"AC4 no LOGOUT reply keeps ok", func(f *fakeUPSD) { f.set("LOGOUT", fakeUPSDReply{close: true}) }},
		{"AC4 close right after END keeps ok", upsAnswer(upsFullVarList, true)},
	}
	for _, tc := range oks {
		t.Run(tc.name, func(t *testing.T) {
			got := pollAfterOK(t, 0, tc.change)

			if got.State != UPSStateOK || got.Error != "" {
				t.Fatalf("AC4 state, error = %q, %q, want %q, \"\"", got.State, got.Error, UPSStateOK)
			}
		})
	}
}

func TestUPSCollector_Status_PendingBeforeFirstPoll_AC5(t *testing.T) {
	f := newFakeUPSD(t)
	f.setSilent(true)
	c, _ := newUPSTestCollector(f.addr(), "cp1000")

	stop := startUPSRun(t, c)
	defer stop()

	if !f.waitAccepted(1) {
		t.Fatal("AC5 Run opened no connection to upsd within 2 s, want a poll at startup")
	}
	if got := mustJSON(t, c.Status()); got != `{"state":"pending"}` {
		t.Fatalf("AC5 status during the first poll = %s, want {\"state\":\"pending\"}", got)
	}
}

func TestUPSCollector_Status_NotBlockedByPoll_AC6(t *testing.T) {
	f := newFakeUPSD(t)
	f.setSilent(true)
	c, _ := newUPSTestCollector(f.addr(), "cp1000")
	ctx, cancel := context.WithCancel(context.Background())
	polled := make(chan struct{})
	go func() {
		c.Poll(ctx)
		close(polled)
	}()
	defer func() {
		cancel()
		<-polled
	}()

	if !f.waitAccepted(1) {
		t.Fatal("AC6 Poll opened no connection to upsd within 2 s")
	}
	got := make(chan UPSStatus, 1)
	go func() { got <- c.Status() }()
	select {
	case s := <-got:
		if s.State != UPSStatePending {
			t.Fatalf("AC6 state during the hung poll = %q, want %q", s.State, UPSStatePending)
		}
	case <-time.After(time.Second):
		t.Fatal("AC6 Status blocked for 1 s while a poll hangs")
	}
}

func TestUPSCollector_Run_NoOverlap_AC6(t *testing.T) {
	f := newFakeUPSD(t)
	f.serveFixture()
	f.setDelay(20 * time.Millisecond)
	c, _ := newUPSTestCollector(f.addr(), "cp1000", withUPSInterval(time.Millisecond))

	stop := startUPSRun(t, c)
	reached := f.waitAccepted(5)
	stop()

	accepted, maxActive := f.counts()
	if !reached {
		t.Fatalf("AC6 %d polls within 2 s at a 1 ms interval, want at least 5", accepted)
	}
	if maxActive != 1 {
		t.Fatalf("AC6 at most %d polls at once, want 1", maxActive)
	}
}

func TestUPSCollector_Poll_Logging_AC7(t *testing.T) {
	closed := newFakeUPSD(t)
	addr := closed.addr()
	closed.Close()
	c, logBuf := newUPSTestCollector(addr, "cp1000", withUPSTimeout(200*time.Millisecond))

	pollUPS(c) // refused: WARN
	pollUPS(c) // refused again: DEBUG
	f := listenFakeUPSD(t, addr)
	f.set("LIST VAR cp1000", fakeUPSDReply{text: "ERR DATA-STALE\n"})
	pollUPS(c) // changed text: WARN
	f.setSilent(true)
	pollUPS(c) // timeout: WARN
	f.setSilent(false)
	f.serveFixture()
	if got := pollUPS(c); got.State != UPSStateOK {
		t.Fatalf("AC7 last poll state = %q, want %q", got.State, UPSStateOK)
	}

	out := logBuf.String()
	checkLogCount(t, out, "WARN", `msg="UPS poll failed"`, 3)
	checkLogCount(t, out, "DEBUG", `msg="UPS poll failed"`, 1)
	checkLogCount(t, out, "INFO", `msg="UPS poll failed: recovered"`, 1)
	checkUPSLogLines(t, out, addr)
	for _, want := range []string{
		`error="upsd ` + addr + `: ERR DATA-STALE"`,
		`error="upsd ` + addr + `: no complete answer within 200ms"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("AC7 log lacks %s; log:\n%s", want, out)
		}
	}
	for _, peer := range f.peerAddrs() {
		if strings.Contains(out, peer) {
			t.Fatalf("AC7 log holds the local address %s; log:\n%s", peer, out)
		}
	}
}

// checkUPSLogLines fails t unless every UPS log line names the upsd address
// at the start of its error text.
func checkUPSLogLines(t *testing.T, out, addr string) {
	t.Helper()
	prefix := `error="upsd ` + addr + `: `
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, `msg="UPS poll failed`) {
			continue
		}
		n++
		if !strings.Contains(line, prefix) {
			t.Fatalf("AC7 line %q lacks %s", line, prefix)
		}
	}
	if n != 5 {
		t.Fatalf("AC7 %d UPS log lines, want 5; log:\n%s", n, out)
	}
}

func TestUPSCollector_Poll_DefaultTimeout_AC4(t *testing.T) {
	f := newFakeUPSD(t)
	f.setSilent(true)
	c, buf := newUPSTestCollector(f.addr(), "cp1000", withUPSTimeout(0))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	c.Poll(ctx)

	if got := c.Status(); got.State != UPSStateUnreachable || got.Error != "" {
		t.Fatalf("AC4 state, error = %q, %q, want %q, \"\"", got.State, got.Error, UPSStateUnreachable)
	}
	want := "upsd " + f.addr() + ": no complete answer within 5s"
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("AC4 log = %q, want a line holding %q (zero Timeout is the 5 s bound)", buf.String(), want)
	}
}

func TestUPSCollector_Run_ZeroInterval_AC6(t *testing.T) {
	f := newFakeUPSD(t)
	f.serveFixture()
	c, _ := newUPSTestCollector(f.addr(), "cp1000", withUPSInterval(0))

	stop := startUPSRun(t, c)
	ok := waitWithin(2*time.Second, func() bool { return c.Status().State == UPSStateOK })
	stop()

	if !ok {
		t.Fatalf("AC6 state with Interval 0 = %q 2 s after Run, want %q from the poll at startup", c.Status().State, UPSStateOK)
	}
	if accepted, _ := f.counts(); accepted != 1 {
		t.Fatalf("AC6 connections with Interval 0 = %d, want 1 (the 5 s default interval, not a busy loop)", accepted)
	}
}
