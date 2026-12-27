package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// What the tablet says about itself, for the System screen. NaN or "" where it says nothing.

const (
	sampleEvery = 2 * time.Second
	sampleCount = 151 // five minutes
	signalEvery = 5   // samples, while nobody looks: asking for it starts a program
)

type Sample struct {
	load           float64 // of the processor, percent
	volts, amps    float64 // amps: what the tablet takes from the battery wires
	used           float64 // memory, MB
	signal         float64 // Wi-Fi, dBm
	received, sent float64 // over Wi-Fi, kB/s
}

type speed struct{ mhz, share float64 }

type supply struct {
	name  string
	on    bool
	volts float64
}

type System struct {
	history   []Sample // the newest last
	mhz, core float64  // the processor's speed and voltage
	speeds    []speed  // share of the time since the start, the fastest first
	lowest    float64  // volts, by the gauge itself: it sees the dips between two samples
	cable     bool     // USB, it takes over a part of the current
	memory    float64  // MB
	channel   string
	rate      float64 // Mbit/s

	kernel, build, alpine string
	why                   string // it started, from dash/last-start
	uptime, own           float64 // seconds
	cardUsed, cardSize    float64 // MB
	ownMemory             float64
	supplies              []supply
	light, lightMax       float64
	fetched               Fetched
	log                   []KernelLine // the newest last
}

// Fetched: how the talk with Grafana goes
type Fetched struct {
	at         time.Time // zero: no answer yet
	took, drew time.Duration
	failed     int
}

type Monitor struct {
	System
	root       string // "" on the tablet, another place in the tests
	started    time.Time
	last       time.Time
	busy, all  float64
	down, up   float64
	count      int
	fetchState *atomic.Pointer[Fetched]
	kmsg       int // the open kernel log, below 0: there is none
}

func (m *Monitor) read(file string) string {
	b, _ := os.ReadFile(m.root + file)
	return strings.TrimRight(strings.TrimSpace(string(b)), "\x00")
}

func parse(s string, unit float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return math.NaN()
	}
	return v * unit
}

func (m *Monitor) value(file string, unit float64) float64 { return parse(m.read(file), unit) }

// meminfo and status of a process: "Name:   123 kB", in MB
func megabytes(text, name string) float64 {
	for l := range strings.Lines(text) {
		if f := strings.Fields(l); len(f) >= 2 && f[0] == name+":" {
			return parse(f[1], 1./1024)
		}
	}
	return math.NaN()
}

// sample reads what the graphs show
func (m *Monitor) sample(now time.Time, signal bool) {
	s := Sample{load: math.NaN(), received: math.NaN(), sent: math.NaN(), signal: math.NaN()}

	var busy, all float64
	first, _, _ := strings.Cut(m.read("/proc/stat"), "\n")
	for i, f := range strings.Fields(first) {
		if i >= 1 && i <= 8 { // user nice system idle iowait irq softirq steal
			v := parse(f, 1)
			all += v
			if i != 4 && i != 5 {
				busy += v
			}
		}
	}
	if m.all > 0 && all > m.all {
		s.load = 100 * (busy - m.busy) / (all - m.all)
	}
	m.busy, m.all = busy, all

	const gauge = "/sys/class/power_supply/max170xx_battery/"
	s.volts, s.amps = m.value(gauge+"voltage_now", 1e-6), m.value(gauge+"current_now", -1e-6)

	mem := m.read("/proc/meminfo")
	m.memory = megabytes(mem, "MemTotal")
	s.used = m.memory - megabytes(mem, "MemAvailable")

	down, up := math.NaN(), math.NaN()
	for l := range strings.Lines(m.read("/proc/net/dev")) {
		if name, rest, _ := strings.Cut(l, ":"); strings.TrimSpace(name) == "wlan0" {
			if f := strings.Fields(rest); len(f) > 8 {
				down, up = parse(f[0], 1e-3), parse(f[8], 1e-3)
			}
		}
	}
	if dt := now.Sub(m.last).Seconds(); !m.last.IsZero() && dt > 0 && down >= m.down && up >= m.up {
		s.received, s.sent = (down-m.down)/dt, (up-m.up)/dt
	}
	m.down, m.up, m.last = down, up, now

	if signal {
		s.signal, m.rate = wifiSignal()
	} else if n := len(m.history); n > 0 {
		s.signal = m.history[n-1].signal
	}
	if len(m.history) == sampleCount {
		m.history = m.history[:copy(m.history, m.history[1:])]
	}
	m.history = append(m.history, s)
}

// The board's supplies worth naming, by their names in the device tree
var supplyNames = []struct{ name, regulator string }{
	{"Processor", "vddarm"}, {"Screen", "LVDS_VDD3.3V"}, {"Touchscreen", "TOUCH_EN"}, {"Internal storage", "MASSMEMORY"},
	{"SD card", "VTF_2.8V"}, {"USB", "VUSB_3.3V"}, {"Camera", "CAM_"}, {"Vibration motor", "MOTOR_3.4V"},
}

// look reads the rest, only needed when it gets drawn
func (m *Monitor) look() {
	const policy = "/sys/devices/system/cpu/cpufreq/policy0/"
	m.mhz = m.value(policy+"scaling_cur_freq", 1e-3)
	m.speeds = nil
	total := 0.
	for l := range strings.Lines(m.read(policy + "stats/time_in_state")) {
		if f := strings.Fields(l); len(f) == 2 {
			m.speeds = append(m.speeds, speed{parse(f[0], 1e-3), parse(f[1], 1)})
			total += parse(f[1], 1)
		}
	}
	for i := range m.speeds {
		m.speeds[i].share /= max(total, 1)
	}
	m.lowest = m.value("/sys/class/power_supply/max170xx_battery/voltage_min", 1e-6)
	m.cable = false
	cables, _ := filepath.Glob(m.root + "/sys/class/extcon/*/state")
	for _, c := range cables {
		b, _ := os.ReadFile(c)
		m.cable = m.cable || strings.Contains("\n"+string(b), "\nUSB=1")
	}

	m.kernel = m.read("/proc/sys/kernel/osrelease")
	m.build = buildOf(m.read("/proc/sys/kernel/version"))
	m.alpine = m.read("/etc/alpine-release")
	if m.why = m.read("/run/last-start"); m.why == "" {
		m.why = "–"
	}
	up, _, _ := strings.Cut(m.read("/proc/uptime"), " ")
	m.uptime, m.own = parse(up, 1), time.Since(m.started).Seconds()
	m.ownMemory = megabytes(m.read("/proc/self/status"), "VmRSS")
	m.cardUsed, m.cardSize = math.NaN(), math.NaN()
	var fs syscall.Statfs_t
	if err := syscall.Statfs(m.root+"/", &fs); err == nil {
		mb := float64(fs.Bsize) / (1 << 20)
		m.cardSize, m.cardUsed = float64(fs.Blocks)*mb, float64(fs.Blocks-fs.Bfree)*mb
	}
	m.light, m.lightMax = math.NaN(), math.NaN()
	if d, _ := filepath.Glob(m.root + "/sys/class/backlight/*"); len(d) > 0 {
		d := strings.TrimPrefix(d[0], m.root)
		m.light, m.lightMax = m.value(d+"/brightness", 1), m.value(d+"/max_brightness", 1)
	}

	m.supplies = nil
	dirs, _ := filepath.Glob(m.root + "/sys/class/regulator/*")
	found := map[string]supply{}
	m.core = math.NaN()
	for _, d := range dirs {
		d = strings.TrimPrefix(d, m.root)
		regulator := m.read(d + "/name")
		for _, n := range supplyNames {
			if regulator != n.regulator && !(strings.HasSuffix(n.regulator, "_") && strings.HasPrefix(regulator, n.regulator)) {
				continue
			}
			s := supply{n.name, m.read(d+"/state") == "enabled", m.value(d+"/microvolts", 1e-6)}
			if old, ok := found[n.name]; !ok || s.on && !old.on { // the camera has several: on if one is
				found[n.name] = s
			}
			if regulator == "vddarm" {
				m.core = s.volts
			}
		}
	}
	for _, n := range supplyNames {
		if s, ok := found[n.name]; ok {
			m.supplies = append(m.supplies, s)
		}
	}
	if f := m.fetchState.Load(); f != nil {
		m.fetched = *f
	}
}

// buildOf: "#28 PREEMPT Sat Dec 26 15:15:18 CET 2026" becomes "#28, 26 Dec 2026"
func buildOf(version string) string {
	f := strings.Fields(version)
	n := len(f)
	if n < 7 {
		return version
	}
	return fmt.Sprintf("%s, %s %s %s", f[0], f[n-4], f[n-5], f[n-1])
}

func iw(in []byte, args ...string) string {
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, "iw", append([]string{"dev", "wlan0"}, args...)...)
	cmd.Stdin = bytes.NewReader(in)
	out, _ := cmd.Output()
	return string(out)
}

// Commands of the Wi-Fi chip's firmware (fwil.h in brcmfmac). It is too old to answer the usual question for the
// signal, so this asks the chip itself, through the driver. Only ever reads: "set" stays 0.
const chipRate, chipSignal = 12, 127

func chipAsks(command uint32) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint32{command, 12, 20, 0, 0}) // length of the answer, of this, set, magic
	return b.Bytes()
}

// chipSays: the first number in what iw prints, "vendor response: 10 00 02 00 d2 ff ff ff ...", after 4 bytes of header
func chipSays(out string) (int32, bool) {
	_, s, ok := strings.Cut(out, "vendor response:")
	s, _, _ = strings.Cut(s, "\n")
	b, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	if !ok || err != nil || len(b) < 8 {
		return 0, false
	}
	return int32(binary.LittleEndian.Uint32(b[4:])), true
}

func wifiSignal() (dbm, mbit float64) {
	dbm, mbit = math.NaN(), math.NaN()
	ask := func(command uint32) (int32, bool) {
		return chipSays(iw(chipAsks(command), "vendor", "recv", "0x001018", "0x1", "-"))
	}
	if v, ok := ask(chipSignal); ok && v < 0 {
		dbm = float64(v)
		if v, ok := ask(chipRate); ok && v > 0 {
			mbit = float64(v) / 2
		}
	}
	return
}

var channelLine = regexp.MustCompile(`channel (\d+) \((\d+) MHz\)`)

func wifiChannel() string {
	if f := channelLine.FindStringSubmatch(iw(nil, "info")); f != nil {
		return "Channel " + f[1] + ", " + f[2] + " MHz"
	}
	return ""
}

// watch samples all the time, so that the graphs are full when the screen is opened, and draws while it is open.
func watch(m *Monitor, out chan<- [][]uint32, spare <-chan [][]uint32, open, moving *atomic.Bool, opened <-chan struct{}) {
	body := NewPainter(W, bodyH)
	wait := func() {
		for moving.Load() {
			time.Sleep(20 * time.Millisecond)
		}
	}
	var kernelPic []uint32 // drawn only when something is new, it is a lot of text
	draw := func() {
		m.look()
		news := m.readKernel()
		if m.channel = ""; len(m.history) > 0 && !math.IsNaN(m.history[len(m.history)-1].signal) {
			m.channel = wifiChannel()
		}
		pics := <-spare
		for i := range systemPages {
			if i == systemLog && !news && kernelPic != nil {
				copy(pics[i], kernelPic)
				continue
			}
			drawSystem(body, i, &m.System, wait)
			body.turned(pics[i])
			if i == systemLog {
				kernelPic = append(kernelPic[:0], pics[i]...)
			}
		}
		wait()
		out <- pics
	}
	m.sample(time.Now(), true)
	draw() // so that there is something to show at once
	tick := time.NewTicker(sampleEvery)
	for {
		select {
		case <-opened:
		case <-tick.C:
			m.count++
			m.sample(time.Now(), open.Load() || m.count%signalEvery == 0)
		}
		if open.Load() {
			draw()
		}
	}
}
