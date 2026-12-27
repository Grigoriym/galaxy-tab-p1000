package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
)

const margin = 8

type place struct {
	panel      string // "type/title" on the dashboard
	x, y, w, h int    // in cells of the page's grid
}

type page struct {
	title  string
	panels []place
}

// Where each panel goes. Pages are swiped sideways; wide ones have 12 columns x 12 rows, tall ones 12 x 20.
var wide = []page{
	{"Now", []place{
		{"stat/Temperature", 0, 0, 4, 4}, {"stat/Humidity", 4, 0, 4, 4}, {"stat/CO2", 8, 0, 4, 4},
		{"stat/Outdoor", 0, 4, 3, 2}, {"stat/AQI", 3, 4, 3, 2}, {"stat/Pressure", 6, 4, 3, 2}, {"stat/Pressure 3h", 9, 4, 3, 2},
		{"timeseries/CO2", 0, 6, 12, 6},
	}},
	{"Rooms", []place{{"timeseries/Temperature", 0, 0, 12, 6}, {"timeseries/Humidity", 0, 6, 12, 6}}},
	{"Outside", []place{
		{"timeseries/Pressure", 0, 0, 6, 6}, {"timeseries/Air quality (European AQI)", 6, 0, 6, 6},
		{"timeseries/Outdoor wind and UV", 0, 6, 6, 6}, {"timeseries/Pollen (grains/m³)", 6, 6, 6, 6},
	}},
	{"Devices", []place{
		{"stat/Desk display", 0, 0, 3, 2}, {"stat/Uptime Desk display", 3, 0, 3, 2},
		{"stat/Flip clock", 6, 0, 3, 2}, {"stat/Uptime Flip clock", 9, 0, 3, 2},
		{"stat/WiFi Desk display", 0, 2, 6, 2}, {"stat/WiFi Flip clock", 6, 2, 6, 2},
		{"timeseries/WiFi", 0, 4, 6, 8}, {"timeseries/Free heap", 6, 4, 6, 8},
	}},
}
var tall = []page{
	{"Now", []place{
		{"stat/Temperature", 0, 0, 12, 4}, {"stat/Humidity", 0, 4, 12, 4}, {"stat/CO2", 0, 8, 12, 4},
		{"stat/Outdoor", 0, 12, 6, 2}, {"stat/AQI", 6, 12, 6, 2}, {"stat/Pressure", 0, 14, 6, 2}, {"stat/Pressure 3h", 6, 14, 6, 2},
		{"timeseries/CO2", 0, 16, 12, 4},
	}},
	{"Rooms", []place{{"timeseries/Temperature", 0, 0, 12, 10}, {"timeseries/Humidity", 0, 10, 12, 10}}},
	{"Outside", []place{
		{"timeseries/Pressure", 0, 0, 12, 5}, {"timeseries/Air quality (European AQI)", 0, 5, 12, 5},
		{"timeseries/Outdoor wind and UV", 0, 10, 12, 5}, {"timeseries/Pollen (grains/m³)", 0, 15, 12, 5},
	}},
	{"Devices", []place{
		{"stat/Desk display", 0, 0, 6, 2}, {"stat/Uptime Desk display", 6, 0, 6, 2},
		{"stat/Flip clock", 0, 2, 6, 2}, {"stat/Uptime Flip clock", 6, 2, 6, 2},
		{"stat/WiFi Desk display", 0, 4, 6, 2}, {"stat/WiFi Flip clock", 6, 4, 6, 2},
		{"timeseries/WiFi", 0, 6, 12, 7}, {"timeseries/Free heap", 0, 13, 12, 7},
	}},
}

func (pl place) rect() image.Rectangle {
	cell := func(i, size, n int) int { return margin/2 + i*(size-margin)/n }
	return image.Rect(cell(pl.x, W, 12), cell(pl.y, bodyH, rows), cell(pl.x+pl.w, W, 12), cell(pl.y+pl.h, bodyH, rows)).Inset(margin / 2)
}

// unplaced: panels of the dashboard that no page shows
func unplaced(d *Data) (out []string) {
	for name := range d.Panels {
		if !slices.ContainsFunc(pages, func(p page) bool {
			return slices.ContainsFunc(p.panels, func(pl place) bool { return pl.panel == name })
		}) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return
}

// drawPage draws one page. wait is called between panels.
func drawPage(p *Painter, page int, d *Data, wait func()) {
	p.rect(p.Bounds(), background)
	for _, pl := range pages[page].panels {
		wait()
		r := pl.rect()
		p.box(r, 6, card)
		kind, title, _ := strings.Cut(pl.panel, "/")
		panel := d.Panels[pl.panel]
		switch {
		case panel == nil:
			p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, title)
			p.text(r.Min.X+14, r.Min.Y+52, -1, 16, named["red"], "not on the dashboard")
		case panel.Err != "" && len(panel.Series) == 0:
			p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, title)
			p.text(r.Min.X+14, r.Min.Y+52, -1, 16, named["red"], "Grafana returned an error")
		case kind == "stat" && pl.h > 2:
			drawRooms(p, r, panel, d)
		case kind == "stat":
			drawTile(p, r, panel, d)
		default:
			drawGraph(p, r, panel, d)
		}
	}
}

// drawRooms: a card with one column per room, the query labels them "Room: word"
func drawRooms(p *Painter, r image.Rectangle, panel *Panel, d *Data) {
	p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, panel.Title)
	n := max(len(panel.Series), 1)
	if len(panel.Series) == 0 {
		p.text(r.Min.X+14, r.Min.Y+90, -1, -44, dim, "–")
	}
	for i, s := range panel.Series {
		w := (r.Dx() - 28) / n
		x := r.Min.X + 14 + i*w
		room, word, ok := strings.Cut(s.Labels["level"], ": ")
		if !ok {
			room, word = "", s.Labels["level"]
		}
		num, unit, col := panel.text(s.Last())
		c := colorOf(col)
		p.text(x, r.Min.Y+54, -1, 18, bright, room)
		size := 46
		for size > 24 && p.width(-size, num)+p.width(20, unit)+8 > w-6 {
			size -= 2
		}
		nw := p.text(x, r.Min.Y+100, -1, -size, c, num)
		p.text(x+nw+5, r.Min.Y+100, -1, 20, c, unit)
		p.text(x, r.Min.Y+126, -1, 17, c, word)
		sparkline(p, image.Rect(x, r.Min.Y+136, x+w-14, r.Max.Y-8), s, d, c)
	}
}

// drawTile: one value, its line over the time range to the right
func drawTile(p *Painter, r image.Rectangle, panel *Panel, d *Data) {
	tw := p.text(r.Min.X+14, r.Min.Y+24, -1, 17, dim, panel.Title)
	if len(panel.Series) == 0 {
		p.text(r.Min.X+14, r.Min.Y+58, -1, -32, dim, "–")
		return
	}
	s := panel.Series[0]
	num, unit, col := panel.text(s.Last())
	c := colorOf(col)
	size := 32
	for size > 18 && p.width(-size, num) > r.Dx()-28 {
		size -= 2
	}
	nw := p.text(r.Min.X+14, r.Min.Y+56, -1, -size, c, num)
	nw += 5 + p.text(r.Min.X+14+nw+5, r.Min.Y+56, -1, 17, c, unit)
	if word := s.Labels["level"]; word != panel.Title {
		nw = max(nw, p.text(r.Min.X+14, r.Min.Y+77, -1, 16, c, word))
	}
	if panel.Options.GraphMode == "area" && panel.FieldConfig.Defaults.Unit != "dtdurations" {
		left := max(r.Min.X+14+nw+12, r.Min.X+r.Dx()*45/100)
		top := r.Min.Y + 14
		if left < r.Min.X+14+tw+8 { // a long title: start below it
			top += 18
		}
		if r.Max.X-10-left > 40 {
			sparkline(p, image.Rect(left, top, r.Max.X-10, r.Max.Y-10), s, d, c)
		}
	}
}

func sparkline(p *Painter, r image.Rectangle, s Series, d *Data, c color.RGBA) {
	lo, hi := bounds(s)
	if len(s.V) < 2 || math.IsInf(lo, 0) {
		return
	}
	if hi == lo {
		lo, hi = lo-1, hi+1
	}
	var pts []Pt
	for i, v := range s.V {
		if !math.IsNaN(v) {
			pts = append(pts, Pt{float64(s.T[i]-d.From) / float64(d.To-d.From) * float64(r.Dx()),
				2 + (hi-v)/(hi-lo)*float64(r.Dy()-4)})
		}
	}
	p.area(r, pts, fade(c, .15))
	p.line(r, pts, 1.6, fade(c, .8))
}

func bounds(ss ...Series) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, s := range ss {
		for _, v := range s.V {
			if !math.IsNaN(v) {
				lo, hi = min(lo, v), max(hi, v)
			}
		}
	}
	return
}

// axis: round numbers covering lo..hi in at most n steps
func axis(lo, hi float64, n int) (from, to, step float64) {
	if hi-lo < 1e-9 {
		lo, hi = lo-1, hi+1
	}
	raw := (hi - lo) / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 5, 10, 20} {
		step = m * mag
		from, to = math.Floor(lo/step+1e-9)*step, math.Ceil(hi/step-1e-9)*step
		if (to-from)/step < float64(n)+.5 {
			break
		}
	}
	return
}

type scale struct {
	from, to, step float64
	unit           string
	used           bool
}

func (s scale) y(v float64, h int) float64 { return (s.to - v) / (s.to - s.from) * float64(h) }

func drawGraph(p *Painter, r image.Rectangle, panel *Panel, d *Data) {
	f := &panel.FieldConfig.Defaults
	tw := p.text(r.Min.X+14, r.Min.Y+25, -1, 18, dim, panel.Title)
	if len(panel.Series) == 0 {
		s := f.NoValue
		if s == "" {
			s = "No data in this time range"
		}
		p.text((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, 0, 18, dim, s)
		return
	}

	// Two scales at most, left and right
	var axes [2]scale
	var on [2][]Series
	side := func(s Series) int {
		var a string
		if panel.property(s.Ref, "custom.axisPlacement", &a) && a == "right" {
			return 1
		}
		return 0
	}
	for _, s := range panel.Series {
		i := side(s)
		on[i] = append(on[i], s)
		axes[i].unit, axes[i].used = f.Unit, true
		panel.property(s.Ref, "unit", &axes[i].unit)
	}
	plot := image.Rect(r.Min.X+58, r.Min.Y+40, r.Max.X-16, r.Max.Y-28)
	if axes[1].used {
		plot.Max.X -= 26
	}
	for i := range axes {
		a := &axes[i]
		lo, hi := bounds(on[i]...)
		if !a.used || math.IsInf(lo, 0) {
			a.used = false
			continue
		}
		a.from, a.to, a.step = axis(lo, hi, max(plot.Dy()/38, 2))
	}

	// Ranges in the colours of the thresholds, faint
	if a := axes[0]; a.used && f.Custom.ThresholdsStyle.Mode == "area" {
		steps := f.Thresholds.Steps
		for i, s := range steps {
			lo, hi := a.from, a.to
			if s.Value != nil {
				lo = max(lo, *s.Value)
			}
			if i+1 < len(steps) && steps[i+1].Value != nil {
				hi = min(hi, *steps[i+1].Value)
			}
			if lo < hi {
				p.rect(image.Rect(plot.Min.X, plot.Min.Y+int(a.y(hi, plot.Dy())), plot.Max.X, plot.Min.Y+int(a.y(lo, plot.Dy()))),
					fade(colorOf(s.Color), .10))
			}
		}
	}
	for i, a := range axes {
		if !a.used {
			continue
		}
		for k := 0; float64(k) <= (a.to-a.from)/a.step+.01; k++ {
			v := a.from + float64(k)*a.step
			y := plot.Min.Y + int(a.y(v, plot.Dy()))
			label, _ := format(v, "none", max(0, int(math.Ceil(-math.Log10(a.step)-1e-9))))
			if i == 0 {
				p.rect(image.Rect(plot.Min.X, y, plot.Max.X, y+1), gridColor)
				p.text(plot.Min.X-8, y+5, 1, 15, dim, label)
			} else {
				p.text(plot.Max.X+8, y+5, -1, 15, dim, label)
			}
		}
	}

	// Times: whole hours of the day, as many as fit
	x := func(t int64) float64 { return float64(t-d.From) / float64(d.To-d.From) * float64(plot.Dx()) }
	every := 1
	for _, h := range []int{1, 2, 3, 4, 6, 12, 24} {
		every = h
		if float64(plot.Dx())/(float64(d.To-d.From)/3.6e6/float64(h)) >= 62 {
			break
		}
	}
	for t := time.UnixMilli(d.From).In(d.Now.Location()).Truncate(time.Hour); t.UnixMilli() <= d.To; t = t.Add(time.Hour) {
		if t.UnixMilli() < d.From || t.Hour()%every != 0 {
			continue
		}
		at := plot.Min.X + int(x(t.UnixMilli()))
		p.rect(image.Rect(at, plot.Min.Y, at+1, plot.Max.Y), gridColor)
		if at < r.Max.X-28 {
			p.text(at, plot.Max.Y+19, 0, 15, dim, t.Format("15:04"))
		}
	}
	for _, m := range d.Markers {
		if m.T < d.From || m.T > d.To {
			continue
		}
		at, c := plot.Min.X+int(x(m.T)), colorOf(m.Color)
		for y := plot.Min.Y; y < plot.Max.Y; y += 8 {
			p.rect(image.Rect(at, y, at+1, min(y+4, plot.Max.Y)), c)
		}
		p.rect(image.Rect(at-3, plot.Max.Y-3, at+4, plot.Max.Y+3), c)
	}

	type entry struct {
		c           color.RGBA
		long, short string
	}
	var legend []entry
	gap := panel.spanNulls()
	for i, s := range panel.Series {
		name, a := panel.Title, axes[side(s)]
		panel.property(s.Ref, "displayName", &name)
		c := colorOf(palette[i%len(palette)])
		var o struct{ FixedColor string }
		if panel.property(s.Ref, "color", &o) && o.FixedColor != "" {
			c = colorOf(o.FixedColor)
		}
		lo, hi := bounds(s)
		if !a.used || math.IsInf(lo, 0) {
			continue
		}
		var mode string
		panel.property(s.Ref, "custom.lineInterpolation", &mode)
		var pts []Pt
		for _, k := range s.present() {
			v := s.V[k]
			if len(pts) > 0 && s.broken(k, gap) { // the device was off
				p.line(plot, pts, 2, c)
				pts = pts[:0]
			}
			pt := Pt{x(s.T[k]), a.y(v, plot.Dy())}
			if mode == "stepAfter" && len(pts) > 0 {
				pts = append(pts, Pt{pt.X, pts[len(pts)-1].Y})
			}
			pts = append(pts, pt)
		}
		p.line(plot, pts, 2, c)
		num, unit := format(s.Last(), a.unit, f.Decimals)
		from, _ := format(lo, a.unit, f.Decimals)
		to, _ := format(hi, a.unit, f.Decimals)
		short := strings.TrimSpace(num + " " + unit)
		if len(panel.Series) > 1 {
			short = name + " " + short
		}
		legend = append(legend, entry{c, fmt.Sprintf("%s  (%s to %s)", short, from, to), short})
	}

	// Legend in the title's line: now, lowest and highest if there is room
	total := 0
	for _, e := range legend {
		total += p.width(16, e.long) + 34
	}
	long := total < r.Dx()-tw-30
	at := r.Max.X - 16
	for _, e := range slices.Backward(legend) {
		s := e.short
		if long {
			s = e.long
		}
		at -= p.text(at, r.Min.Y+25, 1, 16, bright, s)
		p.circle(float64(at-10), float64(r.Min.Y+19), 5, e.c)
		at -= 34
	}
}

// Header is the line above the pages; it stays while they move
type Header struct {
	Now    time.Time // zero: not known yet
	Screen int
	Page   int // of those that are swiped
	Status string
	Bad    bool
}

func drawHeader(p *Painter, h Header) {
	p.rect(p.Bounds(), background)
	left := 14
	if h.Screen != screenHome { // a tap anywhere on the header goes there
		iconHome(p, 28, 22, dim)
		left = 56
	}
	if !h.Now.IsZero() {
		w := p.text(left, 33, -1, -30, bright, h.Now.Format("15:04"))
		p.text(left+w+14, 32, -1, 18, dim, h.Now.Format("Monday, 2 January"))
	}
	middle := 0
	if W < H { // no room between date and status: a line of its own
		middle = 38
	}
	titles := swiped(h.Screen)
	if titles != nil {
		p.text(W/2, middle+21, 0, 17, bright, titles[h.Page])
	} else if i := slices.IndexFunc(apps, func(a app) bool { return a.screen == h.Screen }); i >= 0 {
		p.text(W/2, middle+27, 0, 22, bright, apps[i].title)
	} else if h.Screen == screenWifi {
		p.text(W/2, middle+27, 0, 22, bright, "Wi-Fi")
	}
	for i := range titles {
		c := gridColor
		if i == h.Page {
			c = bright
		}
		p.circle(float64(W/2-(len(titles)-1)*9+i*18), float64(middle+34), 4, c)
	}
	c := dim
	if h.Bad {
		c = named["red"]
	}
	p.text(W-14, 30, 1, 17, c, h.Status)
}
