package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"net"
	"strings"
	"time"
)

// The Piano debug screen: how the piano itself is doing, whether its controls answer, and how its values get here. It listens
// like the Remote screen, only one of the two is open. No addresses on it: the screen gets filmed.

// PianoDebug: the piano's own Debug and Check screens (../esp32-piano, main/ui.h)
type PianoDebug struct {
	Load               [2]int // of each core, %
	Heap, HeapMin      int    // free memory, KB
	Signal             int    // Wi-Fi, dBm. 0: off
	Uptime             int    // seconds
	Gap                int    // the longest time between two looks at the keys, ms
	Work, WorkMax      int    // one look at the keys, us
	KeyChip            bool   // it answers
	KnobChips          [2]bool
	BoxVolume, BoxTone int    // of the boom box, 0 to 100. -1: not read yet
	BoxRadio           int    // 1 radio, 0 tape, -1 not read yet
	Press, Turned      string // the last key or button, the screen knob's last move. "": none yet
}

// PianoWay: what the sender on the PC says about the way from the piano and to here
type PianoWay struct {
	Packets, Bad uint32 // from the piano. Bad: not understood, its firmware and the sender's checkout differ
	Silent       int    // ms since the last good one, -1: there was none
	Trip         int    // ms from sending the values before these until the tablet had drawn them
}

type linkSecond struct {
	lines, bytes    int
	gap, trip, draw float64 // the longest, ms. NaN: none
}

func newSecond() linkSecond { return linkSecond{gap: math.NaN(), trip: math.NaN(), draw: math.NaN()} }

// PianoLink: the connection, as the main loop sees it. Kept when the screen changes, so that this one shows how Remote did
type PianoLink struct {
	way     string
	since   time.Time // zero: not connected
	last    time.Time // values came
	lost    int
	why     string // the last time
	picture bool   // it sends one instead of values
	piano   PianoWay
	now     linkSecond
	history []linkSecond // the newest last
}

func newLink() *PianoLink { return &PianoLink{now: newSecond()} }

func worst(a, b float64) float64 {
	if math.IsNaN(a) {
		return b
	}
	return max(a, b)
}

func milliseconds(d time.Duration) float64 { return float64(d) / 1e6 }

func (l *PianoLink) closed() {
	l.since, l.last, l.picture, l.piano = time.Time{}, time.Time{}, false, PianoWay{}
}

func (l *PianoLink) heard(n RemoteNews, at time.Time) {
	if n.lost != "" {
		l.closed()
		l.lost++
		l.why = n.lost
		return
	}
	if l.since.IsZero() {
		l.since = at
	}
	if !l.last.IsZero() {
		l.now.gap = worst(l.now.gap, milliseconds(at.Sub(l.last)))
	}
	l.way, l.last, l.picture, l.piano = n.way, at, n.pic != nil, n.sent
	l.now.lines++
	l.now.bytes += n.bytes
	if n.sent.Trip > 0 {
		l.now.trip = worst(l.now.trip, float64(n.sent.Trip))
	}
}

func (l *PianoLink) drew(took time.Duration) { l.now.draw = worst(l.now.draw, milliseconds(took)) }

// second: another one is over
func (l *PianoLink) second() {
	if len(l.history) == sampleCount {
		l.history = l.history[:copy(l.history, l.history[1:])]
	}
	l.history = append(l.history, l.now)
	l.now = newSecond()
}

func (l *PianoLink) values(of func(linkSecond) float64) (out []float64) {
	for _, s := range l.history {
		out = append(out, of(s))
	}
	return
}

// whyLost: in words, without the addresses that Go's errors have
func whyLost(err error) string {
	var network net.Error
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case errors.As(err, &network) && network.Timeout():
		return fmt.Sprintf("Silent for %.0f s", remoteLost.Seconds())
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return "Closed by the PC"
	case errors.As(err, &network):
		return "Broken off"
	case errors.As(err, &syntax), errors.As(err, &kind):
		return "Values not understood"
	}
	return err.Error()
}

// wayOf: how a connection comes in
func wayOf(c net.Conn) string {
	here, ok := c.LocalAddr().(*net.TCPAddr)
	if !ok {
		return ""
	}
	all, _ := net.Interfaces()
	for _, i := range all {
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(here.IP) {
				if strings.HasPrefix(i.Name, "wl") {
					return "Wi-Fi"
				} else if strings.HasPrefix(i.Name, "usb") {
					return "USB cable"
				}
				return i.Name
			}
		}
	}
	return ""
}

func debugCards() (out []image.Rectangle) {
	places := []place{{"", 0, 0, 6, 6}, {"", 6, 0, 6, 6}, {"", 0, 6, 6, 6}, {"", 6, 6, 6, 6}}
	if W < H {
		places = []place{{"", 0, 0, 12, 5}, {"", 0, 5, 12, 5}, {"", 0, 10, 12, 5}, {"", 0, 15, 12, 5}}
	}
	for _, pl := range places {
		out = append(out, pl.rect())
	}
	return
}

const debugControls = 2 // its card

func drawPianoDebug(p *Painter, l *PianoLink, s *Piano, message string, now time.Time) {
	p.rect(p.Bounds(), background)
	r := debugCards()
	drawDebugPiano(p, r[0], s)
	drawDebugLink(p, r[1], l, s, message, now)
	drawDebugControls(p, r[debugControls], s)
	drawDebugGraphs(p, r[3], l)
}

type debugRow struct {
	name, value string
	c           color.RGBA
}

func debugRows(p *Painter, r image.Rectangle, title string, rows []debugRow) {
	p.rect(r, background)
	p.box(r, 6, card)
	p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, title)
	step := (r.Dy() - 42) / 8
	for i, row := range rows {
		y := r.Min.Y + 28 + (i+1)*step
		w := p.text(r.Min.X+14, y, -1, 17, dim, row.name)
		p.text(r.Max.X-14, y, 1, p.fitting(-17, r.Dx()-40-w, row.value), row.c, row.value)
	}
}

// ifBad: red if it is
func ifBad(bad bool) color.RGBA {
	if bad {
		return named["red"]
	}
	return bright
}

func drawDebugPiano(p *Painter, r image.Rectangle, s *Piano) {
	if s == nil {
		debugRows(p, r, "The piano", []debugRow{{"Nothing from it", "", dim}})
		return
	}
	d := s.Debug
	signal := "Off"
	if d.Signal != 0 {
		signal = fmt.Sprint(d.Signal, " dBm")
	}
	ms := func(us int) string { return say(float64(us)/1000, 1) }
	debugRows(p, r, "The piano", []debugRow{
		{"Core 0", fmt.Sprint(d.Load[0], " %"), ifBad(d.Load[0] >= 80)},
		{"Core 1", fmt.Sprint(d.Load[1], " %"), ifBad(d.Load[1] >= 80)},
		{"Free memory", fmt.Sprint(d.Heap, " KB"), bright},
		{"Lowest since its start", fmt.Sprint(d.HeapMin, " KB"), bright},
		{"Its Wi-Fi", signal, bright},
		{"Longest gap between key scans", fmt.Sprint(d.Gap, " ms"), ifBad(d.Gap > 20)}, // as on the piano
		{"A key scan, usual / longest", ms(d.Work) + " / " + ms(d.WorkMax) + " ms", bright},
		{"Running for", duration(float64(d.Uptime)), bright},
	})
}

func drawDebugLink(p *Painter, r image.Rectangle, l *PianoLink, s *Piano, message string, now time.Time) {
	last := newSecond()
	if n := len(l.history); n > 0 {
		last = l.history[n-1]
	}
	lost := debugRow{"Lost", "Never", bright}
	if l.lost > 0 {
		lost.value = fmt.Sprintf("%d x, last: %s", l.lost, l.why)
	}
	if l.since.IsZero() {
		if message == "" {
			message = "Waiting for the PC"
		}
		debugRows(p, r, "The connection", []debugRow{{"Now", message, pianoLit}, lost})
		return
	}
	state := debugRow{"Now", "Playing here", named["green"]}
	from := debugRow{"From the piano to the PC", fmt.Sprint(l.piano.Packets, " packets"), bright}
	switch {
	case l.picture:
		state = debugRow{"Now", "A picture, no values", pianoLit}
	case s == nil:
		state = debugRow{"Now", "The PC is here, the piano isn't", pianoLit}
		if l.piano.Silent >= 0 {
			from.value += ", last " + duration(float64(l.piano.Silent)/1000) + " ago"
		}
	default:
		state.value = "Values arrive"
	}
	debugRows(p, r, "The connection", []debugRow{
		state,
		{"Over", l.way + ", for " + duration(now.Sub(l.since).Seconds()), bright},
		{"Updates", fmt.Sprintf("%d a second, %s kB", last.lines, say(float64(last.bytes)/1000, 1)), bright},
		{"Longest pause", say(last.gap, 0) + " ms", ifBad(last.gap > 2000)}, // an idle piano's come once a second
		{"PC to screen and back", say(last.trip, 0) + " ms", ifBad(last.trip > 200)},
		from,
		{"Not understood", fmt.Sprint(l.piano.Bad), ifBad(l.piano.Bad > 0)},
		lost,
	})
}

// controls: what drawDebugControls shows
func (s *Piano) controls() any {
	d := s.Debug
	return [...]any{s.Keys, s.Held, s.Knobs, d.KeyChip, d.KnobChips, d.BoxVolume, d.BoxTone, d.BoxRadio, d.Press, d.Turned}
}

func keyNumbers(keys uint32) string {
	var out []string
	for k := range 32 {
		if keys>>k&1 != 0 {
			out = append(out, fmt.Sprint(k+1))
		}
	}
	if out == nil {
		return "–"
	}
	return strings.Join(out, " ")
}

func drawDebugControls(p *Painter, r image.Rectangle, s *Piano) {
	if s == nil {
		debugRows(p, r, "Its controls", nil)
		return
	}
	d := s.Debug
	var broken []string
	for i, ok := range []bool{d.KeyChip, d.KnobChips[0], d.KnobChips[1]} {
		if !ok {
			broken = append(broken, [...]string{"keys", "knobs 1", "knobs 2"}[i])
		}
	}
	chips := debugRow{"Chips", "All three answer", named["green"]}
	if broken != nil {
		chips = debugRow{"Chips", "No answer: " + strings.Join(broken, ", "), named["red"]}
	}
	level := func(v int) string {
		if v < 0 {
			return "–"
		}
		return fmt.Sprint(v)
	}
	box := "Volume " + level(d.BoxVolume) + ", tone " + level(d.BoxTone)
	if d.BoxRadio >= 0 {
		box += ", " + [...]string{"tape", "radio"}[min(d.BoxRadio, 1)]
	}
	orNone := func(v string) string {
		if v == "" {
			return "None yet"
		}
		return v
	}
	knobs := func(from, to int) (out string) {
		for i := from; i < to; i++ {
			if i > from {
				out += "   "
			}
			out += pianoKnobs[i] + " " + fmt.Sprint(s.Knobs[i])
		}
		return
	}
	debugRows(p, r, "Its controls", []debugRow{
		chips,
		{"Keys", keyNumbers(s.Keys), bright},
		{"Held back as ghosts", keyNumbers(s.Held), ifBad(s.Held != 0)},
		{"Last key or button", orNone(d.Press), bright},
		{"Screen knob", orNone(d.Turned), bright},
		{"Boom box", box, bright},
		{"", knobs(0, 5), bright},
		{"", knobs(5, 10), bright},
	})
}

func drawDebugGraphs(p *Painter, r image.Rectangle, l *PianoLink) {
	p.box(r, 6, card)
	in := image.Rect(r.Min.X+14, r.Min.Y+10, r.Max.X-14, r.Max.Y-12)
	h := (in.Dy() + 10) / 3
	for i, g := range []struct {
		name  string
		of    func(linkSecond) float64
		least float64
		c     color.RGBA
	}{
		{"Updates a second", func(s linkSecond) float64 { return float64(s.lines) }, 10, named["green"]},
		{"PC to screen and back, longest, ms", func(s linkSecond) float64 { return s.trip }, 50, named["orange"]},
		{"Drawing on Remote, longest, ms", func(s linkSecond) float64 { return s.draw }, 20, named["blue"]},
	} {
		v := l.values(g.of)
		chart(p, image.Rect(in.Min.X, in.Min.Y+i*h, in.Max.X, in.Min.Y+(i+1)*h-10), g.name, v, 0, top(v, g.least), g.c)
	}
}

func iconPianoDebug(p *Painter, r image.Rectangle) { // three keys and a pulse
	for i := range 3 {
		p.box(image.Rect(r.Min.X+8+i*29, r.Min.Y+6, r.Min.X+34+i*29, r.Max.Y-6), 5, dim)
	}
	pts := []Pt{{0, 56}, {28, 56}, {40, 26}, {56, 82}, {68, 56}, {100, 56}}
	p.line(r, pts, 14, card)
	p.line(r, pts, 6, named["green"])
}

// exampleLink: made up, for pictures and tests
func exampleLink(now time.Time) *PianoLink {
	l := newLink()
	l.way, l.since, l.last, l.lost, l.why = "USB cable", now.Add(-754*time.Second), now, 2, "Silent for 5 s"
	l.piano = PianoWay{Packets: 48211, Trip: 17}
	for i := range sampleCount {
		k := math.Sin(float64(i) / 9)
		l.history = append(l.history, linkSecond{int(18 + 11*k), int(15000 + 9000*k), 80 - 30*k, 21 + 6*k, 9 + 3*k})
	}
	return l
}
