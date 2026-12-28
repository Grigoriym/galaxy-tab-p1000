package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
)

// The System screen: what the tablet says about itself. No network name and no addresses: it gets filmed.
var systemPages = []string{"Live", "About", "Log"}

const systemLog = 2

func drawSystem(p *Painter, page int, s *System, wait func()) {
	p.rect(p.Bounds(), background)
	kernel := func(p *Painter, r image.Rectangle, s *System) { drawKernel(p, r, s, wait) }
	for i, draw := range [][]func(*Painter, image.Rectangle, *System){
		{drawPower, drawProcessor, drawMemory, drawWifi}, {drawTabletCard, drawProgram, drawSupplies}, {kernel},
	}[page] {
		wait()
		r := systemCards(page)[i]
		p.box(r, 6, card)
		draw(p, r, s)
	}
}

func systemCards(page int) (out []image.Rectangle) {
	places := [][]place{ // wide
		{{"", 0, 0, 6, 6}, {"", 6, 0, 6, 6}, {"", 0, 6, 6, 6}, {"", 6, 6, 6, 6}},
		{{"", 0, 0, 6, 7}, {"", 0, 7, 6, 5}, {"", 6, 0, 6, 12}},
		{{"", 0, 0, 12, 12}},
	}
	if W < H {
		places = [][]place{
			{{"", 0, 0, 12, 5}, {"", 0, 5, 12, 5}, {"", 0, 10, 12, 5}, {"", 0, 15, 12, 5}},
			{{"", 0, 0, 12, 7}, {"", 0, 7, 12, 5}, {"", 0, 12, 12, 8}},
			{{"", 0, 0, 12, 20}},
		}
	}
	for _, pl := range places[page] {
		out = append(out, pl.rect())
	}
	return
}

// say writes a number, "–" if it isn't known
func say(v float64, decimals int) string {
	if math.IsNaN(v) {
		return "–"
	}
	return strconv.FormatFloat(v, 'f', decimals, 64)
}

func duration(seconds float64) string {
	if math.IsNaN(seconds) {
		return "–"
	}
	if seconds < 60 {
		return say(seconds, 0) + " s"
	}
	n, unit := format(seconds, "dtdurations", 0)
	return n + unit
}

func (s *System) newest() Sample {
	if len(s.history) == 0 {
		n := math.NaN()
		return Sample{n, n, n, n, n, n, n}
	}
	return s.history[len(s.history)-1]
}

func (s *System) values(of func(Sample) float64) (out []float64) {
	for _, v := range s.history {
		out = append(out, of(v))
	}
	return
}

// facts: a live card's left side, the title, one big value and lines below. Returns the place for graphs.
func facts(p *Painter, r image.Rectangle, title, num, unit string, c color.RGBA, lines ...string) image.Rectangle {
	p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, title)
	w := p.text(r.Min.X+14, r.Min.Y+76, -1, -42, c, num)
	p.text(r.Min.X+14+w+6, r.Min.Y+76, -1, 20, c, unit)
	for i, l := range lines {
		p.text(r.Min.X+14, r.Min.Y+108+i*25, -1, 17, bright, l)
	}
	return image.Rect(r.Min.X+216, r.Min.Y+14, r.Max.X-14, r.Max.Y-14)
}

// split cuts a graph's place into an upper and a lower one
func split(r image.Rectangle) (upper, lower image.Rectangle) {
	upper, lower = r, r
	upper.Max.Y = (r.Min.Y+r.Max.Y)/2 - 5
	lower.Min.Y = upper.Max.Y + 10
	return
}

// chart: one value over the last minutes, now at the right edge
func chart(p *Painter, r image.Rectangle, name string, all []float64, lo, hi float64, c color.RGBA) {
	p.text(r.Min.X+44, r.Min.Y+13, -1, 15, dim, name)
	r.Min.Y += 20
	label := func(v float64) string { return strconv.FormatFloat(v, 'g', 4, 64) }
	p.text(r.Min.X+36, r.Min.Y+11, 1, 14, dim, label(hi))
	p.text(r.Min.X+36, r.Max.Y, 1, 14, dim, label(lo))
	r.Min.X += 44
	p.rect(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), gridColor)
	p.rect(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), gridColor)
	var pts []Pt
	flush := func() {
		if len(pts) > 1 {
			p.area(r, pts, fade(c, .15))
			p.line(r, pts, 2, c)
		}
		pts = pts[:0]
	}
	for i, v := range all {
		if math.IsNaN(v) {
			flush()
			continue
		}
		pts = append(pts, Pt{
			float64(r.Dx()) * (1 - float64(len(all)-1-i)/(sampleCount-1)),
			1 + (hi-max(lo, min(v, hi)))/(hi-lo)*float64(r.Dy()-2)})
	}
	flush()
}

func drawPower(p *Painter, r image.Rectangle, s *System) {
	n := s.newest()
	lines := []string{say(n.volts, 2) + " V    " + say(n.amps, 2) + " A", "Lowest " + say(s.lowest, 2) + " V"}
	if s.cable {
		lines = append(lines, "+ what the USB", "cable gives")
	}
	g := facts(p, r, "Power", say(n.volts*n.amps, 1), "W", named["yellow"], lines...)
	watts := s.values(func(s Sample) float64 { return s.volts * s.amps })
	upper, lower := split(g)
	chart(p, upper, "Watts", watts, 0, top(watts, 5), named["yellow"])
	chart(p, lower, "Volts", s.values(func(s Sample) float64 { return s.volts }), 3.8, 4.2, named["orange"])
}

// top: a round upper end for a graph that starts at 0, at least so much
func top(v []float64, least float64) float64 {
	_, hi := bounds(Series{V: v})
	_, to, _ := axis(0, max(least, hi), 2)
	return to
}

var speedColors = []string{"red", "orange", "yellow", "green", "blue"}

func drawProcessor(p *Painter, r image.Rectangle, s *System) {
	n := s.newest()
	g := facts(p, r, "Processor", say(n.load, 0), "%", named["green"], say(s.mhz, 0)+" MHz", say(s.core, 2)+" V")
	const bar = 62
	chart(p, image.Rect(g.Min.X, g.Min.Y, g.Max.X, g.Max.Y-bar), "Load", s.values(func(s Sample) float64 { return s.load }), 0, 100, named["green"])
	x, y := g.Min.X+44, g.Max.Y-bar+22
	p.text(x, y, -1, 15, dim, "Time at each speed (MHz)")
	from, w := x, float64(g.Max.X-x)
	sum := 0.
	for i, v := range s.speeds {
		c := named[speedColors[i%len(speedColors)]]
		sum += v.share
		to := x + int(math.Round(w*min(sum, 1)))
		p.rect(image.Rect(from, y+8, to, y+20), c)
		from = to
		at := x + int(w)*i/len(s.speeds) + min(i, 1)*6
		p.circle(float64(at+4), float64(y+34), 4, c)
		p.text(at+12, y+39, -1, 14, bright, say(v.mhz, 0))
	}
}

func drawMemory(p *Painter, r image.Rectangle, s *System) {
	n := s.newest()
	g := facts(p, r, "Memory", say(n.used, 0), "MB", named["blue"], "of "+say(s.memory, 0)+" MB in use", "This program "+say(s.ownMemory, 0)+" MB")
	hi := s.memory
	if math.IsNaN(hi) {
		hi = 1
	}
	chart(p, g, "MB", s.values(func(s Sample) float64 { return s.used }), 0, math.Round(hi), named["blue"])
}

func drawWifi(p *Painter, r image.Rectangle, s *System) {
	n := s.newest()
	lines := []string{"Not connected"}
	if !math.IsNaN(n.signal) {
		lines = []string{say(s.rate, 0) + " Mbit/s", s.channel, "In " + say(n.received, 1) + " kB/s", "Out " + say(n.sent, 1) + " kB/s"}
	}
	g := facts(p, r, "Wi-Fi", say(n.signal, 0), "dBm", named["purple"], lines...)
	both := s.values(func(s Sample) float64 { return s.received + s.sent })
	upper, lower := split(g)
	chart(p, upper, "Signal, dBm", s.values(func(s Sample) float64 { return s.signal }), -90, -30, named["purple"])
	chart(p, lower, "In and out, kB/s", both, 0, top(both, 10), named["blue"])
}

func fact(p *Painter, r image.Rectangle, y int, name, value string) {
	p.text(r.Min.X+14, r.Min.Y+y, -1, 17, dim, name)
	p.text(r.Max.X-14, r.Min.Y+y, 1, 17, bright, value)
}

func drawTabletCard(p *Painter, r image.Rectangle, s *System) {
	p.text(r.Min.X+14, r.Min.Y+40, -1, -28, bright, "Samsung Galaxy Tab, 2010")
	p.text(r.Min.X+14, r.Min.Y+78, -1, -28, named["green"], "Linux "+s.kernel)
	for i, f := range [][2]string{
		{"Kernel build", s.build}, {"System", "Alpine Linux " + s.alpine}, {"Running for", duration(s.uptime)}, {"Last restart", s.why},
		{"Processor", "ARM Cortex-A8, 1 core"}, {"Memory", say(s.memory, 0) + " MB"},
		{"Storage", say(s.cardUsed, 0) + " of " + say(s.cardSize, 0) + " MB used"},
	} {
		fact(p, r, 112+i*29, f[0], f[1])
	}
}

func drawProgram(p *Painter, r image.Rectangle, s *System) {
	p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, "The dashboard program")
	last, took, drew := "None yet", "–", "–"
	if f := s.fetched; !f.at.IsZero() {
		last = duration(time.Since(f.at).Seconds()) + " ago"
		took, drew = say(f.took.Seconds(), 1)+" s", say(f.drew.Seconds(), 1)+" s"
	}
	for i, f := range [][2]string{
		{"Running for", duration(s.own)}, {"Last answer from Grafana", last}, {"Waited for it", took},
		{"Drawing the pages", drew}, {"Requests without an answer", fmt.Sprint(s.fetched.failed)},
	} {
		fact(p, r, 62+i*33, f[0], f[1])
	}
}

func drawSupplies(p *Painter, r image.Rectangle, s *System) {
	p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, "What has power")
	step := min((r.Dy()-56)/(len(supplyNames)+1), 42)
	row := func(i int, on bool, name, value string) {
		y := 64 + i*step
		c, t := named["green"], bright
		if !on {
			c, t = gridColor, dim
		}
		p.circle(float64(r.Min.X+22), float64(r.Min.Y+y-6), 6, c)
		p.text(r.Min.X+40, r.Min.Y+y, -1, 18, t, name)
		p.text(r.Max.X-14, r.Min.Y+y, 1, 17, t, value)
	}
	for i, v := range s.supplies {
		value := "Off"
		if v.on {
			value = "On"
			if !math.IsNaN(v.volts) {
				value = say(v.volts, 2) + " V"
			}
		}
		row(i, v.on, v.name, value)
	}
	row(len(s.supplies), s.light > 0, "Backlight", say(s.light, 0)+" of "+say(s.lightMax, 0))
}

func iconSystem(p *Painter, r image.Rectangle) { // a chip
	c := named["orange"]
	in := r.Inset(20)
	for i := range 4 {
		at := 8 + i*15
		for _, leg := range []image.Rectangle{
			image.Rect(in.Min.X+at-3, r.Min.Y+4, in.Min.X+at+3, r.Max.Y-4), image.Rect(r.Min.X+4, in.Min.Y+at-3, r.Max.X-4, in.Min.Y+at+3),
		} {
			p.rect(leg, dim)
		}
	}
	p.box(in, 8, c)
	p.box(in.Inset(6), 4, card)
	p.box(in.Inset(18), 3, c)
}

// exampleSystem: made-up values, for the pictures on the PC and the tests
func exampleSystem() *System {
	s := &System{mhz: 800, core: 1.2, lowest: 3.94, cable: true, memory: 572, channel: "Channel 11, 2462 MHz", rate: 65,
		speeds: []speed{{1000, .12}, {800, .09}, {400, .05}, {200, .11}, {100, .63}},
		kernel: "6.18.0", build: "#1, 1 Jan 2026", alpine: "3.0.0", why: "Power was off", uptime: 90000, own: 4000, cardUsed: 500, cardSize: 900, ownMemory: 40,
		light: 40, lightMax: 80, fetched: Fetched{time.Now().Add(-12 * time.Second), 1100 * time.Millisecond, 2300 * time.Millisecond, 2}}
	for i := range kernelLines {
		s.log = append(s.log, KernelLine{6, float64(i) * 1.7, "usb 1-1: a made-up message, number " + strconv.Itoa(i)})
	}
	s.log[kernelLines-9] = KernelLine{3, 87, "mmc9: an error that is too long for one line, so that the picture shows how it goes on in the next one, below its beginning"}
	s.log[kernelLines-4] = KernelLine{4, 95, "a-word-without-any-spaces-" + strings.Repeat("0123456789", 15)}
	for i, n := range supplyNames {
		s.supplies = append(s.supplies, supply{n.name, i < 6, 3.3})
	}
	for i := range sampleCount {
		k := math.Sin(float64(i) / 7)
		s.history = append(s.history, Sample{30 + 25*k, 4.05 - .05*k, .7 + .2*k, 70 + 3*k, -50 + 4*k, 8 + 7*k, 2 + k})
	}
	return s
}
