package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// spot is where a point of the picture belongs in the panel's memory
func spot(x, y int) (int, int) {
	switch turn {
	case 90:
		return y, panelH - 1 - x
	case 180:
		return x, y
	case 270:
		return panelW - 1 - y, x
	}
	return panelW - 1 - x, panelH - 1 - y
}

func eachTurn(t *testing.T, f func(t *testing.T)) {
	defer setTurn(0)
	for _, d := range []int{0, 90, 180, 270} {
		if err := setTurn(d); err != nil {
			t.Fatal(err)
		}
		t.Run(fmt.Sprint(d), f)
	}
}

func TestPictureLandsInItsPlace(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		at := func(page, x, y int) color.RGBA { return color.RGBA{uint8(page), uint8(x), uint8(x>>8 + y*4), 255} }
		paint := func(page, h int) []uint32 {
			p := NewPainter(W, h)
			for y := range h {
				for x := range W {
					p.SetRGBA(x, y, at(page, x, y))
				}
			}
			out := make([]uint32, W*h)
			p.turned(out)
			return out
		}
		pics := [][]uint32{paint(1, bodyH), paint(2, bodyH), paint(3, bodyH)}
		head := paint(9, headH)
		const stride = panelW + 8
		for _, pos := range []int{-5, 0, 1, 500, W, W + 333, 2 * W, 2*W + 9} {
			fb := make([]uint32, stride*panelH)
			copyHeader(fb, stride, head)
			copyStrip(fb, stride, pics, pos)
			from := max(0, min(pos, 2*W))
			for y := range H {
				for x := range W {
					c := at(9, x, y)
					if y >= headH {
						c = at((from+x)/W+1, (from+x)%W, y-headH)
					}
					want := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
					fx, fy := spot(x, y)
					if got := fb[fy*stride+fx]; got != want {
						t.Fatalf("pos %d, x %d y %d: %06x, want %06x", pos, x, y, got, want)
					}
				}
			}
		}
	})
}

func TestPartIsTheSameAsTheWhole(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		p := NewPainter(W, bodyH)
		part, whole := make([]uint32, W*bodyH), make([]uint32, W*bodyH)
		drawSettings(p, Settings{brightness: .2, sensor: true, sure: -1}, -1)
		p.turned(part)
		now := Settings{brightness: .9, auto: true, sensor: true, sure: -1}
		drawBrightness(p, now, false)
		p.turnedPart(part, brightnessCard)
		drawSettings(p, now, -1)
		p.turned(whole)
		if !slices.Equal(part, whole) {
			t.Error("different")
		}
	})
}

func TestTouchFollowsThePicture(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		var b bytes.Buffer
		ev := func(kind, code uint16, v int) {
			binary.Write(&b, binary.LittleEndian, struct {
				S, U int32
				K, C uint16
				V    int32
			}{0, 0, kind, code, int32(v)})
		}
		ev(1, 0x14a, 1)
		ev(0, 0, 0) // nothing changed since the last touch
		lx, ly := spot(50, 60)
		for _, x := range []int{0, 100, W - 1} {
			fx, fy := spot(x, H/2)
			ev(3, 0, fx)
			ev(3, 1, fy)
			ev(0, 0, 0)
		}
		ev(1, 0x14a, 0)
		ev(0, 0, 0)
		ev(1, keyHome, 1)
		ev(0, 0, 0)
		ev(1, keyHome, 0)
		ev(0, 0, 0)
		out, keys := make(chan Touch, 9), make(chan int, 9)
		decodeTouch(&b, [2]int{lx, ly}, [2]int{panelW - 1, panelH - 1}, out, keys)
		if len(out) != 5 || len(keys) != 1 || <-keys != keyHome {
			t.Fatal(len(out), "touches,", len(keys), "keys")
		}
		for _, want := range []Touch{{true, 50, 60}, {true, 0, H / 2}, {true, 100, H / 2}, {true, W - 1, H / 2}, {false, W - 1, H / 2}} {
			if got := <-out; got != want {
				t.Errorf("%v, want %v", got, want)
			}
		}
	})
}

func TestButtonsAreOnTheScreenAndApart(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		for _, rs := range [][]image.Rectangle{homeTiles(), append(settingsButtons(), sliderPlace()), {clearButton(), pad()}, {shutter()}} {
			for i, r := range rs {
				if !r.In(image.Rect(0, 0, W, bodyH)) || r.Dx() < 60 || r.Dy() < 60 {
					t.Error(i, r)
				}
				for _, other := range rs[:i] {
					if r.Overlaps(other) {
						t.Error(r, other)
					}
				}
			}
		}
		from, to := sliderEnds()
		if sliderAt(from-30) != 0 || sliderAt(to+30) != 1 || math.Abs(sliderAt((from+to)/2)-.5) > .01 {
			t.Error("slider")
		}
	})
}

func TestBrightness(t *testing.T) {
	if levelOf(0, 80) != lowestLevel || levelOf(1, 80) != 80 || brightnessOf(0, 80) != 0 || brightnessOf(99, 80) != 1 {
		t.Error("ends")
	}
	for l := lowestLevel; l <= 80; l++ {
		if got := levelOf(brightnessOf(l, 80), 80); got != l {
			t.Error(l, got)
		}
	}
}

func TestNight(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 26, h, m, 0, 0, time.UTC) }
	over, within := Night{true, 23 * 60, 7 * 60}, Night{true, 60, 6*60 + 30}
	for _, c := range []struct {
		n    Night
		t    time.Time
		want bool
	}{{over, at(22, 59), false}, {over, at(23, 0), true}, {over, at(0, 0), true}, {over, at(6, 59), true}, {over, at(7, 0), false},
		{within, at(0, 59), false}, {within, at(1, 0), true}, {within, at(6, 29), true}, {within, at(6, 30), false},
		{Night{true, 60, 60}, at(1, 0), false}, {Night{false, 0, 1439}, at(1, 0), false}, {over, time.Time{}, false}} {
		if got := c.n.at(c.t); got != c.want {
			t.Error(c.n, c.t, got)
		}
	}
	if n := (Night{true, 0, day - nightStep}).tapped(fromEarlier).tapped(toLater).tapped(nightSwitch); n != (Night{false, day - nightStep, 0}) {
		t.Error(n)
	}
	file := filepath.Join(t.TempDir(), "night")
	if n, err := readNight(file); err != nil || n.on {
		t.Error(n, err)
	}
	if err := keep(file, over); err != nil {
		t.Fatal(err)
	}
	if n, err := readNight(file); err != nil || n != over {
		t.Error(n, err)
	}
	for _, s := range []string{"", "23:00 07:00", "24:00 07:00 on", "23:00 07:00 maybe"} {
		if n, err := parseNight(s); err == nil {
			t.Error(s, n)
		}
	}
}

func TestCable(t *testing.T) {
	root := t.TempDir()
	if cableIn(root) {
		t.Error("no such chip")
	}
	if powerButton[switchOff].command != "poweroff" {
		t.Error("another button")
	}
	dir := filepath.Join(root, "sys/class/extcon/extcon0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]bool{"USB-HOST=0\nUSB=1\nDCP=0\nSDP=1\n": true, "USB-HOST=0\nUSB=0\nDCP=1\n": true,
		"USB-HOST=0\nUSB=0\nDCP=0\n": false, "USB-HOST=1\nUSB=0\n": false} {
		if err := os.WriteFile(filepath.Join(dir, "state"), []byte(state), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := cableIn(root); got != want {
			t.Error(state, got)
		}
	}
}

func TestIdle(t *testing.T) {
	if usualIdle.over(2*time.Minute) || !usualIdle.over(2*time.Minute+1) || Idle(0).over(day*time.Minute) {
		t.Error("over")
	}
	i, words := idleChoices[0].tapped(0), ""
	for range len(idleChoices) + 1 {
		words += i.String() + ", "
		i = i.tapped(1)
	}
	if words != "30 s, 1 min, 2 min, 5 min, 10 min, 30 min, Never, Never, " || i.tapped(0) != Idle(30*time.Minute) {
		t.Error(words, i)
	}
	file := filepath.Join(t.TempDir(), "idle")
	if i, err := readIdle(file); err != nil || i != usualIdle {
		t.Error(i, err)
	}
	for _, want := range idleChoices {
		if err := keep(file, want.seconds()); err != nil {
			t.Fatal(err)
		}
		if i, err := readIdle(file); err != nil || i != want {
			t.Error(i, want, err)
		}
	}
	for _, s := range []string{"", "-30", "45", "x"} {
		if err := keep(file, s); err != nil {
			t.Fatal(err)
		}
		if i, err := readIdle(file); err == nil || i != usualIdle {
			t.Error(s, i)
		}
	}
}

func TestEachSettingsButtonHasItsCard(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		if a, b, c, q, f, d, e := inCard(-1); a != -1 || b != -1 || c != -1 || q != -1 || d || e || f {
			t.Error("none")
		}
		for i, r := range settingsButtons() {
			turn, night, power, idle, wifi, turnAuto, auto := inCard(i)
			in := map[int]image.Rectangle{turn: turnCard}
			if wifi {
				in = map[int]image.Rectangle{0: wifiCard}
			} else if turnAuto {
				in = map[int]image.Rectangle{0: turnCard}
			} else if auto {
				in = map[int]image.Rectangle{0: brightnessCard}
			} else if night >= 0 {
				in = map[int]image.Rectangle{night: nightCard}
			} else if power >= 0 {
				in = map[int]image.Rectangle{power: powerCard}
			} else if idle >= 0 {
				in = map[int]image.Rectangle{idle: idleCard}
			}
			for n, c := range in {
				if n < 0 || !r.In(c) {
					t.Error(i, r, c)
				}
			}
		}
	})
}

func TestWideAndTallShowTheSamePanels(t *testing.T) {
	if len(wide) != len(tall) {
		t.Fatal("not the same number of pages")
	}
	for i := range wide {
		names := func(p page) (out []string) {
			for _, pl := range p.panels {
				out = append(out, pl.panel)
			}
			slices.Sort(out)
			return
		}
		if wide[i].title != tall[i].title || !slices.Equal(names(wide[i]), names(tall[i])) {
			t.Errorf("page %d: %v, %v", i, wide[i], tall[i])
		}
	}
}

func TestFrame(t *testing.T) {
	var f frame
	err := json.Unmarshal([]byte(`{"schema":{"fields":[{"name":"_start","type":"time"},{"name":"_time","type":"time"},
		{"name":"_value","type":"number","labels":{"level":"Office: Fine"}},{"name":"room","type":"string"}]},
		"data":{"values":[[1,1,1],[10,20,30],[5,7.5,null],["a","a","a"]]}}`), &f)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.series("A")
	if err != nil || s.T[2] != 30 || !math.IsNaN(s.V[2]) || s.Last() != 7.5 || s.Labels["level"] != "Office: Fine" {
		t.Errorf("%+v %v", s, err)
	}
}

func TestVariables(t *testing.T) {
	var d Dashboard
	if err := json.Unmarshal([]byte(`{"templating":{"list":[{"name":"room","current":{"value":["$__all"]},
		"options":[{"value":"$__all"},{"value":"bedroom"},{"value":"office"}]}]}}`), &d); err != nil {
		t.Fatal(err)
	}
	if got := d.variables("set: ${room:json})"); got != `set: ["bedroom","office"])` {
		t.Error(got)
	}
}

func TestWords(t *testing.T) {
	for _, c := range []struct {
		v    float64
		unit string
		dec  int
		want string
	}{{21.849, "celsius", 1, "21.8°C"}, {-.04, "celsius", 1, "0.0°C"}, {-2.5, "pressurehpa", 1, "-2.5hPa"},
		{2487896, "dtdurations", 2, "28 d 19 h"}, {200, "dtdurations", 2, "3 min"}, {39, "none", 0, "39"}} {
		if n, u := format(c.v, c.unit, c.dec); n+u != c.want {
			t.Errorf("%v: %s, want %s", c.v, n+u, c.want)
		}
	}
	if spanOf("now-7d") != 7*24*time.Hour || spanOf("now/d") != 24*time.Hour {
		t.Error("spanOf")
	}
}

func TestAxis(t *testing.T) {
	for _, c := range [][3]float64{{21.7, 22.4, 5}, {512, 1712, 5}, {39, 39, 4}, {0, 0, 4}, {-53, -48, 3}, {1010.2, 1017.6, 6}} {
		from, to, step := axis(c[0], c[1], int(c[2]))
		if from > c[0] || to < c[1] || (to-from)/step > c[2]+.5 || (to-from)/step < 1 {
			t.Errorf("%v: %v to %v in steps of %v", c, from, to, step)
		}
	}
}

func TestLineBreaksOnlyWhereReadingsAreMissing(t *testing.T) {
	nan := math.NaN()
	s := Series{T: []int64{0, 10, 20, 30, 40, 50}, V: []float64{1, 2, nan, 3, nan, nan}}
	s.T, s.V = append(s.T, 60), append(s.V, 4)
	if p := s.present(); len(p) != 4 || p[3] != 6 {
		t.Error(p)
	}
	if s.broken(0, 5) || s.broken(1, 5) || s.broken(3, 25) || !s.broken(3, 15) || !s.broken(6, 25) {
		t.Error("wrong places")
	}
}

func TestMonitorReadsTheTablet(t *testing.T) {
	root := t.TempDir()
	put := func(file, text string) {
		if err := os.MkdirAll(filepath.Dir(root+file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const gauge, policy = "/sys/class/power_supply/max170xx_battery/", "/sys/devices/system/cpu/cpufreq/policy0/"
	net := func(in, out int) string {
		return fmt.Sprintf("Inter-| Receive\n face |bytes\n  usb0: 9 1 0 0 0 0 0 0 9 1 0 0 0 0 0 0\n wlan0: %d 5 0 0 0 0 0 15 %d 7 0 0 0 0 0 0\n", in, out)
	}
	put("/proc/stat", "cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 1 1 1 1\n")
	put("/proc/net/dev", net(1000, 500))
	put("/proc/meminfo", "MemTotal:         585728 kB\nMemFree: 1 kB\nMemAvailable:     519168 kB\n")
	put(gauge+"voltage_now", "4050000\n")
	put(gauge+"current_now", "-800000\n")
	put(gauge+"voltage_min", "3940000\n")
	put(policy+"scaling_cur_freq", "800000\n")
	put(policy+"stats/time_in_state", "1000000 25\n100000 75\n")
	put("/sys/class/extcon/extcon0/state", "USB-HOST=0\nUSB=1\nSDP=1\n")
	put("/proc/uptime", "1417.23 1338.85\n")
	put("/run/last-start", "Froze\n")
	put("/proc/sys/kernel/version", "#28 PREEMPT Sat Dec 26 15:15:18 CET 2026\n")
	for i, r := range [][3]string{{"vddarm", "enabled", "1250000"}, {"CAM_A_2.8V", "disabled", "2800000"},
		{"CAM_IO_2.8V", "enabled", "2800000"}, {"MOTOR_3.4V", "disabled", "3400000"}, {"TOUCH_EN", "enabled", ""}} {
		for j, f := range []string{"name", "state", "microvolts"} {
			if r[j] != "" {
				put(fmt.Sprintf("/sys/class/regulator/regulator.%d/%s", i, f), r[j]+"\n")
			}
		}
	}

	var state atomic.Pointer[Fetched]
	state.Store(&Fetched{failed: 3})
	m := Monitor{root: root, fetchState: &state}
	at := time.Now()
	m.sample(at, false)
	if s := m.newest(); !math.IsNaN(s.load) || !math.IsNaN(s.received) {
		t.Error("the first sample has nothing to compare with: ", s)
	}
	put("/proc/stat", "cpu  120 0 105 770 105 0 0 0 0 0\n")
	put("/proc/net/dev", net(5000, 1500))
	m.sample(at.Add(2*time.Second), false)
	s := m.newest()
	if s.load != 25 || s.volts != 4.05 || math.Abs(s.amps-.8) > 1e-9 || s.used != 65 || s.received != 2 || s.sent != .5 || !math.IsNaN(s.signal) {
		t.Errorf("%+v", s)
	}
	m.look()
	if m.mhz != 800 || m.core != 1.25 || m.lowest != 3.94 || !m.cable || m.uptime != 1417.23 || m.why != "Froze" || m.build != "#28, 26 Dec 2026" || m.fetched.failed != 3 {
		t.Errorf("%+v", m.System)
	}
	if len(m.speeds) != 2 || m.speeds[1] != (speed{100, .75}) {
		t.Error(m.speeds)
	}
	var on []string
	for _, s := range m.supplies {
		on = append(on, fmt.Sprint(s.name, s.on))
	}
	if want := []string{"Processortrue", "Touchscreentrue", "Cameratrue", "Vibration motorfalse"}; !slices.Equal(on, want) {
		t.Error(on)
	}
	for range 2 * sampleCount {
		m.sample(at, false)
	}
	if len(m.history) != sampleCount {
		t.Error(len(m.history), "samples")
	}
}

func TestWifiChip(t *testing.T) {
	if got := fmt.Sprintf("% x", chipAsks(chipSignal)); got != "7f 00 00 00 0c 00 00 00 14 00 00 00 00 00 00 00 00 00 00 00" {
		t.Error(got)
	}
	v, ok := chipSays("vendor response: 10 00 02 00 d2 ff ff ff 00 00 00 00 00 00 00 00 \nvendor response: 06 00 01 00 0c 00 00 00 \n")
	if v != -46 || !ok {
		t.Error(v, ok)
	}
	for _, s := range []string{"", "command failed", "vendor response: 10 00\n"} {
		if _, ok := chipSays(s); ok {
			t.Error(s)
		}
	}
}

// Nothing known at all, as on a PC, must not stop the program. And nothing may be drawn outside the cards.
func TestSystemScreen(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		p := NewPainter(W, bodyH)
		for page := range systemPages {
			n := math.NaN()
			drawSystem(p, page, &System{}, func() {})
			drawSystem(p, page, &System{memory: n, light: n, history: []Sample{{n, n, n, n, n, n, n}, {}}}, func() {})
			drawSystem(p, page, exampleSystem(), func() {})
			for y := range bodyH {
				for x := range W {
					in := slices.ContainsFunc(systemCards(page), func(r image.Rectangle) bool { return image.Pt(x, y).In(r) })
					if !in && p.RGBAAt(x, y) != background {
						t.Fatalf("page %d: something at %d %d", page, x, y)
					}
				}
			}
		}
	})
}

func TestKernelLog(t *testing.T) {
	for record, want := range map[string]KernelLine{
		"3,48,90949,-;CPU0: something\n SUBSYSTEM=cpu\n":  {3, .090949, "CPU0: something"},
		"11,7,2000000,-;from a program, an error":         {3, 2, "from a program, an error"},
		"5,1,0,-;Linux version 6.18.71 (me@my-pc) (gcc)":  {5, 0, "Linux version 6.18.71 (…) (gcc)"},
		"6,1,0,-;usb0: HOST MAC 02:50:31:00:00:02":        {6, 0, "usb0: HOST MAC …"},
		"6,1,0,-;wlan0: joined SSID='My home' on 11":      {6, 0, "wlan0: joined SSID='…"},
		"6,1,0,-;from 192.168.0.75 to fe80::1ff:fe23 now": {6, 0, "from … to … now"},
		"6,1,0,-;Firmware: 4.220.48, 14:48:19, a::b":      {6, 0, "Firmware: 4.220.48, 14:48:19, …"},
	} {
		if got, ok := kernelLine(record); !ok || got.level != want.level || math.Abs(got.seconds-want.seconds) > 1e-9 || got.text != want.text {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	for _, s := range []string{"", "no record", "x,1,2,-;text", " SUBSYSTEM=cpu"} {
		if _, ok := kernelLine(s); ok {
			t.Error(s)
		}
	}
	p := NewPainter(1, 1)
	for _, l := range p.wrap(15, 100, "some words and a-very-long-one-without-any-space-in-it") {
		if l == "" || p.width(15, l) > 100 {
			t.Error(l)
		}
	}
}

func TestStrokeGoesWhereTheFingerWas(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		p := NewPainter(W, bodyH)
		part, whole := make([]uint32, W*bodyH), make([]uint32, W*bodyH)
		drawTouch(p, -1)
		p.turned(part)
		path := []Touch{{true, 100, 300}, {true, 200, 400}, {true, W - 1, H - 1}, {true, 300, 0}, {true, 0, H / 2}}
		for i, to := range path {
			p.turnedPart(part, stroke(p, path[max(i-1, 0)], to))
		}
		if p.RGBAAt(100, 300-headH) != named["yellow"] || p.RGBAAt(150, 350-headH) != named["green"] || p.RGBAAt(100, 400-headH) != card {
			t.Error("not where it belongs")
		}
		for x := range W {
			if c := p.RGBAAt(x, stripH-1); c != background {
				t.Fatal("outside its place at ", x)
			}
		}
		p.turnedPart(part, drawPlace(p, &path[1], -1))
		p.turned(whole)
		if !slices.Equal(part, whole) {
			t.Error("a changed part was not copied")
		}
	})
}

func TestKeyLight(t *testing.T) {
	dir := t.TempDir()
	openKeyLight(dir).set(true) // no light there: nothing happens
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("wrote without a light: ", files)
	}
	level := dir + "/brightness"
	os.WriteFile(dir+"/max_brightness", []byte("2\n"), 0o644)
	os.WriteFile(level, []byte("2\n"), 0o644)
	is := func(want string) {
		t.Helper()
		if b, _ := os.ReadFile(level); string(b) != want {
			t.Fatalf("%q, not %q", b, want)
		}
	}
	k := openKeyLight(dir)
	is("0")
	k.set(true)
	is("2")
	os.WriteFile(level, []byte("untouched"), 0o644)
	k.set(true)
	is("untouched")
	k.set(false)
	is("0")
}

func TestLivePictureStaysInItsPlace(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		live, strip := cameraPlaces()
		if !live.In(image.Rect(0, 0, W, bodyH)) || live.Overlaps(strip) || !shutter().In(strip) {
			t.Fatal(live, strip, shutter())
		}
		p := livePanel()
		if p.Dx()%16 != 0 || p.Min.X%8 != 0 || p.Dy()%2 != 0 {
			t.Error("not possible for FIMC: ", p)
		}
		shape := 4. / 3
		if photoTurn()%180 != 0 {
			shape = 3. / 4
		}
		if k := float64(live.Dx()) / float64(live.Dy()) / shape; math.Abs(k-1) > .025 {
			t.Error("stretched: ", p, k)
		}
		x, y := spot(live.Min.X, live.Min.Y+headH)
		if !image.Pt(x, y).In(p) || p.Size() != onPanel(live.Add(image.Pt(0, headH))).Size() {
			t.Error("elsewhere: ", live, p)
		}

		// Everything around it as copyStrip has it, nothing inside
		const stride, camera = panelW + 8, 0xcafe
		pic := make([]uint32, W*bodyH)
		for i := range pic {
			pic[i] = uint32(i)
		}
		got, want := make([]uint32, stride*panelH), make([]uint32, stride*panelH)
		copyStrip(want, stride, [][]uint32{pic}, 0)
		for y := p.Min.Y; y < p.Max.Y; y++ {
			for x := p.Min.X; x < p.Max.X; x++ {
				got[y*stride+x], want[y*stride+x] = camera, camera
			}
		}
		copyAround(got, stride, pic, p)
		if !slices.Equal(got, want) {
			t.Error("different around the live picture")
		}
	})
}

func TestPhotoIsWrittenWhole(t *testing.T) {
	file := filepath.Join(t.TempDir(), "photos", "a.jpg")
	pic := image.NewYCbCr(image.Rect(0, 0, 64, 48), image.YCbCrSubsampleRatio420)
	for i := range pic.Y {
		pic.Y[i] = 200
	}
	for i := range pic.Cb {
		pic.Cb[i], pic.Cr[i] = 128, 128
	}
	if err := savePhoto(pic, file); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	back, format, err := image.Decode(f)
	if err != nil || format != "jpeg" || back.Bounds() != pic.Rect {
		t.Fatal(err, format)
	}
	if r, _, _, _ := back.At(20, 20).RGBA(); r>>8 < 198 || r>>8 > 202 {
		t.Error("brightness ", r>>8)
	}
	if s, _ := f.Stat(); s.Mode().Perm() != 0o600 {
		t.Error("others can read it: ", s.Mode())
	}
	if n, free := photosIn(filepath.Dir(file)); n != 1 || free <= 0 {
		t.Error(n, "pictures,", free, "bytes free")
	}
	if n, free := photosIn(filepath.Join(t.TempDir(), "none")); n != 0 || free <= 0 {
		t.Error("no folder yet: ", n, free)
	}
}

func TestCurve(t *testing.T) {
	if c := usualCurve; c.at(0) != .1 || c.at(200) != .65 || c.at(9999) != 1 {
		t.Error("not through its points")
	}
	for _, lux := range []float64{0, 3, 10, 49, 50, 180, 200, 700, 1000, 2999, 3000, 50000} {
		for _, b := range []float64{0, .02, .3, .65, .99, 1} {
			c := usualCurve.taught(lux, b)
			if got := c.at(lux); math.Abs(got-b) > .01 {
				t.Errorf("%v lux: %.3f, not %v", lux, got, b)
			}
			if !slices.IsSorted(c[:]) || c[0] < 0 || c[len(c)-1] > 1 {
				t.Error(lux, b, c)
			}
			again, err := Auto{true, c}, error(nil)
			file := filepath.Join(t.TempDir(), "auto")
			os.WriteFile(file, []byte(again.String()+"\n"), 0o644)
			if again, err = readAuto(file); err != nil || !again.on || math.Abs(again.curve.at(lux)-b) > .011 {
				t.Error("read back: ", again, err)
			}
		}
	}
	if c := usualCurve.taught(1000, .5); c[0] != usualCurve[0] || c[1] != usualCurve[1] {
		t.Error("the day changed the night: ", c)
	}
	file := filepath.Join(t.TempDir(), "auto")
	if a, err := readAuto(file); err != nil || a != (Auto{false, usualCurve}) {
		t.Error("without a file: ", a, err)
	}
	for _, s := range []string{"", "on", "on .1 .2 .3 .4 .5", "on .1 .2 .3 .4 .5 1.5", "on .1 .2 .3 .4 .5 NaN", "on .1 .2 .9 .4 .5 .6", "yes .1 .2 .3 .4 .5 .6"} {
		os.WriteFile(file, []byte(s), 0o644)
		if a, err := readAuto(file); err == nil || a.on {
			t.Errorf("%q: %v", s, a)
		}
	}
}

func TestRoom(t *testing.T) {
	var r Room
	at := time.Date(2026, 12, 26, 20, 0, 0, 0, time.UTC)
	// the seconds until it counts as changed, -1: not within these
	feed := func(lux float64, seconds float64) float64 {
		start := at
		for at.Sub(start).Seconds() < seconds {
			at = at.Add(500 * time.Millisecond)
			if r.read(lux, at) {
				return at.Sub(start).Seconds()
			}
		}
		return -1
	}
	if feed(180, 1) != .5 || r.lux != 180 {
		t.Error("the first one counts at once")
	}
	for _, c := range []struct {
		what         string
		lux, seconds float64
		want         float64
	}{{"a little more", 200, 20, -1}, {"a little less", 150, 20, -1}, {"a hand", 0, 3, -1}, {"gone", 180, 9, -1},
		{"lamp off", 0, 9, 5.5}, {"noise in the dark", 2, 20, -1}, {"a flash", 900, 1, -1}, {"dark", 0, 9, -1}, {"lamp on", 180, 9, 2.5}, {"the sun", 3000, 9, 2.5}} {
		if got := feed(c.lux, c.seconds); got != c.want {
			t.Errorf("%s: %v, not %v", c.what, got, c.want)
		} else if got > 0 && r.lux != c.lux {
			t.Errorf("%s: %v lux", c.what, r.lux)
		}
	}
	b := 1.
	for range 200 { // 8 s
		b = towards(b, .1, 40*time.Millisecond)
	}
	if b != .1 || towards(.1, .1, time.Second) != .1 || math.Abs(towards(.1, 1, 40*time.Millisecond)-.12) > 1e-9 {
		t.Error("towards")
	}
}

func TestSensor(t *testing.T) {
	root := t.TempDir()
	if findSensor(root) != "" {
		t.Error("found one that isn't there")
	}
	dir := root + "/sys/bus/iio/devices/iio:device0"
	os.MkdirAll(dir, 0o755)
	os.WriteFile(dir+"/in_illuminance_raw", []byte("215\n"), 0o644)
	os.WriteFile(dir+"/in_illuminance_scale", []byte("0.833333\n"), 0o644)
	if l, err := readLux(findSensor(root)); err != nil || math.Abs(l-179.2) > .1 {
		t.Error(l, err)
	}
}

func TestMotion(t *testing.T) {
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	m := Motion{}
	// what it says after so many seconds, 5 readings each
	feed := func(g Gravity, seconds float64) (way int) {
		for range int(seconds * 5) {
			at = at.Add(200 * time.Millisecond)
			way = m.read(g, at)
		}
		return
	}
	for degrees, up := range upwards {
		if got := feed(Gravity{up[0], up[1], 0}, 1.2); got != degrees {
			t.Error(degrees, got)
		}
	}
	tilted := func(degrees, back float64) Gravity { // turned from upright, and leaning back
		s, c := math.Sincos(degrees * math.Pi / 180)
		b, u := math.Sincos(back * math.Pi / 180)
		return Gravity{s * u, c * u, b}
	}
	for _, c := range []struct {
		what    string
		g       Gravity
		seconds float64
		want    int
	}{{"upright", tilted(0, 0), 1.2, 0}, {"a short tilt", tilted(90, 0), .6, -1}, {"back", tilted(0, 0), 1.2, 0},
		{"a little crooked", tilted(25, 0), 1.2, 0}, {"in between", tilted(45, 0), 5, -1}, {"nearly over", tilted(65, 0), 1.2, 90},
		{"on a stand", tilted(0, 55), 1.2, 0}, {"flat", tilted(0, 88), 5, -1}, {"nearly flat", tilted(90, 70), 5, -1},
		{"falling", Gravity{0, .6, 0}, 5, -1}, {"shaken", Gravity{0, 1.8, 0}, 5, -1}, {"face down, tilted", Gravity{-.8, 0, -.6}, 1.2, 270}} {
		if got := feed(c.g, c.seconds); got != c.want {
			t.Errorf("%s: %d, not %d", c.what, got, c.want)
		}
	}
	root := t.TempDir()
	if findMotion(root) != "" {
		t.Error("found one that isn't there")
	}
	dir := root + "/sys/bus/iio/devices/iio:device0"
	os.MkdirAll(dir, 0o755)
	for name, v := range map[string]string{"x_raw": "0", "y_raw": "0", "z_raw": "-256", "scale": "0.038307"} {
		os.WriteFile(dir+"/in_accel_"+name, []byte(v+"\n"), 0o644)
	}
	if g, err := readGravity(findMotion(root)); err != nil || math.Abs(g.Z+1) > .001 || g.X != 0 || g.Y != 0 {
		t.Error(g, err)
	}
	if got := feed(fromSensor(.09, -1.02, .23), 1.2); got != 270 { // read off the tablet, tall, connector down
		t.Error("the chip's place:", got)
	}
	file := filepath.Join(root, "switch")
	if readSwitch(file) {
		t.Error("on without a file")
	}
	if err := keep(file, onOrOff(true)); err != nil || !readSwitch(file) {
		t.Error("on", err)
	}
}

func TestAnswerIsHandedOver(t *testing.T) {
	zero := 0.
	p := &Panel{ID: 3, Type: "timeseries", Title: "CO2", Series: []Series{{Ref: "A", Labels: map[string]string{"level": "x"}, T: []int64{1, 2, 3}, V: []float64{0, math.NaN(), 5}}}}
	p.FieldConfig.Defaults.Thresholds.Steps = []Step{{Color: "green"}, {Color: "red", Value: &zero}}
	d := &Data{Panels: map[string]*Panel{"timeseries/CO2": p}, Markers: []Marker{{2, "blue"}}, Now: time.Now(), From: 1, To: 3, Refresh: time.Minute}
	file := filepath.Join(t.TempDir(), "answer")
	if takeAnswer(file) != nil {
		t.Error("one that isn't there")
	}
	if err := (Answer{d, 7 * time.Second}).write(file); err != nil {
		t.Fatal(err)
	}
	a := takeAnswer(file)
	if a == nil || takeAnswer(file) != nil {
		t.Fatal("once and only once")
	}
	q := a.Data.Panels["timeseries/CO2"]
	steps := q.FieldConfig.Defaults.Thresholds.Steps
	if a.Age != 7*time.Second || !a.Data.Now.Equal(d.Now) || q.FieldConfig.Defaults.Custom.SpanNulls != nil || q.threshold(1) != p.threshold(1) ||
		steps[0].Value != nil || steps[1].Value == nil || !math.IsNaN(q.Series[0].V[1]) || q.Series[0].V[2] != 5 || a.Data.Markers[0] != d.Markers[0] {
		t.Errorf("%+v", q)
	}
}
