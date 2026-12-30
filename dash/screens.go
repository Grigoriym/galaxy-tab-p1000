package main

import (
	"image"
	"image/color"
	"math"
	"slices"
)

// The screens besides the dashboard. Everything here is relative to the body, below the header.
const (
	screenHome = iota
	screenDashboard
	screenSettings
	screenSystem
	screenTouch
	screenCamera
	screenRemote
	screenWifi // from the Settings, no tile
	screenPianoDebug
	screenCount
)

type app struct {
	title  string
	screen int
	icon   func(p *Painter, r image.Rectangle)
}

// The home screen's tiles. A new app goes here, and into the loop in main.go.
var apps = []app{
	{"Dashboard", screenDashboard, iconDashboard},
	{"Settings", screenSettings, iconSettings},
	{"System", screenSystem, iconSystem},
	{"Touch", screenTouch, iconTouch},
	{"Camera", screenCamera, iconCamera},
	{"Remote", screenRemote, iconRemote},
	{"Piano debug", screenPianoDebug, iconPianoDebug},
}

// swiped: the titles of a screen's pages, none if it has only one
func swiped(screen int) (titles []string) {
	switch screen {
	case screenDashboard:
		for _, p := range pages {
			titles = append(titles, p.title)
		}
	case screenSystem:
		return systemPages
	}
	return
}

func homeTiles() (out []image.Rectangle) {
	columns, gap := 4, 24 // also in dash/touch.py
	if W < H {
		columns = 2
	}
	w, rows := (W-gap*(columns+1))/columns, (len(apps)+columns-1)/columns
	h := min(230, (bodyH-gap*(rows+1))/rows)
	for i := range apps {
		x, y := gap+i%columns*(w+gap), gap+i/columns*(h+gap)
		out = append(out, image.Rect(x, y, x+w, y+h))
	}
	return
}

func hit(rs []image.Rectangle, x, y int) int {
	for i, r := range rs {
		if image.Pt(x, y).In(r) {
			return i
		}
	}
	return -1
}

func drawHome(p *Painter, pressed int) {
	p.rect(p.Bounds(), background)
	for i, r := range homeTiles() {
		c := card
		if i == pressed {
			c = gridColor
		}
		p.box(r, 12, c)
		x, y := (r.Min.X+r.Max.X)/2, r.Min.Y+92
		apps[i].icon(p, image.Rect(x-50, y-50, x+50, y+50))
		p.text(x, r.Max.Y-30, 0, -26, bright, apps[i].title)
	}
}

func iconDashboard(p *Painter, r image.Rectangle) {
	at := func(x, y float64) Pt { return Pt{x * float64(r.Dx()), y * float64(r.Dy())} }
	pts := []Pt{at(.04, .72), at(.28, .42), at(.46, .60), at(.70, .16), at(.96, .34)}
	p.area(r, pts, fade(named["green"], .2))
	p.line(r, pts, 6, named["green"])
	p.rect(image.Rect(r.Min.X, r.Max.Y-4, r.Max.X, r.Max.Y), dim)
}

func iconSettings(p *Painter, r image.Rectangle) {
	for i, k := range []float64{.7, .3, .55} {
		y := r.Min.Y + 18 + i*32
		p.box(image.Rect(r.Min.X, y-3, r.Max.X, y+3), 3, dim)
		p.circle(float64(r.Min.X)+k*float64(r.Dx()), float64(y), 11, named["blue"])
	}
}

func iconHome(p *Painter, x, y float64, c color.RGBA) {
	r := image.Rect(int(x)-14, int(y)-14, int(x)+14, int(y)+14)
	p.line(r, []Pt{{2, 14}, {14, 3}, {26, 14}}, 3, c)
	p.line(r, []Pt{{6, 13}, {6, 25}, {22, 25}, {22, 13}}, 3, c)
}

// Settings: one card each

var brightnessCard, turnCard, nightCard, idleCard, wifiCard, powerCard image.Rectangle

func layoutSettings() {
	if W < H {
		brightnessCard = image.Rect(margin, margin, W-margin, 168)
		turnCard = image.Rect(margin, 176, W-margin, 444)
		nightCard = image.Rect(margin, 452, W-margin, 684)
		idleCard = image.Rect(margin, 692, W-margin, 768)
		wifiCard = image.Rect(margin, 776, W-margin, 852)
		powerCard = image.Rect(margin, 860, W-margin, 936)
		return
	}
	const middle = 460
	brightnessCard = image.Rect(margin, margin, middle, 168)
	nightCard = image.Rect(margin, 176, middle, 408)
	idleCard = image.Rect(margin, 416, middle, 504)
	turnCard = image.Rect(middle+margin, margin, W-margin, 288)
	powerCard = image.Rect(middle+margin, 296, W-margin, 408)
	wifiCard = image.Rect(middle+margin, 416, W-margin, 504)
}

// Settings is what the screen shows
type Settings struct {
	brightness float64 // 0 to 1, below 0 if there is no backlight to control
	auto       bool
	sensor     bool // there is one for the light
	turning    bool // by itself
	motion     bool // there is a sensor for that
	night      Night
	sure       int // the button that waits for a second tap, of powerButtons, -1 for none
	idle       Idle
	cable      bool // in the dock connector
	wifi       WifiView
}

// settingsButtons: those of all cards. inCard tells whose one is.
func settingsButtons() []image.Rectangle {
	return slices.Concat(turnButtons(), nightButtons(), powerButtons(), idleButtons(), []image.Rectangle{wifiCardButton(), turnAutoButton(), autoButton()})
}

func inCard(i int) (turn, night, power, idle int, wifi, turnAuto, auto bool) {
	turn, night, power, idle = -1, -1, -1, -1
	n, m, o, q := len(turns), len(nightButtons()), len(powerButtons()), len(idleButtons())
	switch {
	case i < 0:
	case i < n:
		turn = i
	case i < n+m:
		night = i - n
	case i < n+m+o:
		power = i - n - m
	case i < n+m+o+q:
		idle = i - n - m - o
	case i == n+m+o+q:
		wifi = true
	case i == n+m+o+q+1:
		turnAuto = true
	default:
		auto = true
	}
	return
}

// the places the slider's knob can be, from left to right
func sliderEnds() (from, to int) { return brightnessCard.Min.X + 40, brightnessCard.Max.X - 40 }

func sliderAt(x int) float64 {
	from, to := sliderEnds()
	return max(0, min(float64(x-from)/float64(to-from), 1))
}

var turns = []struct {
	degrees int
	name    string
}{{270, "Down"}, {90, "Up"}, {0, "Right"}, {180, "Left"}}

func turnButtons() (out []image.Rectangle) {
	in := image.Rect(turnCard.Min.X+14, turnCard.Min.Y+72, turnCard.Max.X-14, turnCard.Max.Y-14)
	w := (in.Dx() - 3*12) / 4
	for i := range turns {
		x := in.Min.X + i*(w+12)
		out = append(out, image.Rect(x, in.Min.Y, x+w, in.Max.Y))
	}
	return
}

func drawSettings(p *Painter, s Settings, pressed int) {
	turn, night, power, idle, wifi, turnAuto, auto := inCard(pressed)
	p.rect(p.Bounds(), background)
	drawBrightness(p, s, auto)
	drawTurns(p, s, turn, turnAuto)
	drawNight(p, s.night, night)
	drawIdle(p, s.idle, idle)
	drawWifiCard(p, s.wifi, wifi)
	drawOff(p, s.sure, power, s.cable)
}

func drawBrightness(p *Painter, s Settings, pressed bool) {
	r, brightness := brightnessCard, s.brightness
	p.rect(r, background) // its round corners are drawn over what was there
	p.box(r, 6, card)
	p.text(r.Min.X+14, r.Min.Y+32, -1, 22, bright, "Brightness")
	if brightness >= 0 && s.sensor {
		p.text(r.Min.X+14, r.Min.Y+58, -1, 17, dim, "Automatic, by the light in the room")
		onOff(p, autoButton(), s.auto, pressed)
	}
	if brightness < 0 {
		p.text(r.Min.X+14, r.Min.Y+92, -1, 18, named["red"], "The backlight can't be controlled")
	} else {
		from, to := sliderEnds()
		x, y := from+int(brightness*float64(to-from)), r.Min.Y+108
		p.box(image.Rect(from, y-5, to, y+5), 5, gridColor)
		if x-from >= 10 {
			p.box(image.Rect(from, y-5, x, y+5), 5, named["blue"])
		}
		p.circle(float64(x), float64(y), 22, bright)
	}
}

func drawTurns(p *Painter, s Settings, pressed int, switchPressed bool) {
	r := turnCard
	p.box(r, 6, card)
	p.text(r.Min.X+14, r.Min.Y+32, -1, 22, bright, "Which way up")
	if s.motion {
		p.text(r.Min.X+14, r.Min.Y+58, -1, 17, dim, "Automatic, or where the connector is")
		onOff(p, turnAutoButton(), s.turning, switchPressed)
	} else {
		p.text(r.Min.X+14, r.Min.Y+58, -1, 17, dim, "Where the connector for the cable is")
	}
	for i, b := range turnButtons() {
		c, base := background, b.Max.Y-16
		if i == pressed {
			c = gridColor
		}
		line := dim
		if turns[i].degrees == turn {
			line = named["blue"]
			p.box(b, 8, line)
			b = b.Inset(3)
		}
		p.box(b, 8, c)
		drawTablet(p, (b.Min.X+b.Max.X)/2, base-106, turns[i].degrees, line)
		p.text((b.Min.X+b.Max.X)/2, base, 0, 20, bright, turns[i].name)
	}
}

// drawTablet: a small one, its connector as a bar at the edge where it is
func drawTablet(p *Painter, x, y, degrees int, c color.RGBA) {
	w, h := 48, 29 // half the sizes
	if degrees == 90 || degrees == 270 {
		w, h = h, w
	}
	r := image.Rect(x-w, y-h, x+w, y+h)
	p.box(r, 7, c)
	p.box(r.Inset(4), 4, card)
	plug := map[int]image.Rectangle{
		270: image.Rect(x-12, r.Max.Y, x+12, r.Max.Y+8), 90: image.Rect(x-12, r.Min.Y-8, x+12, r.Min.Y),
		0: image.Rect(r.Max.X, y-12, r.Max.X+8, y+12), 180: image.Rect(r.Min.X-8, y-12, r.Min.X, y+12),
	}[degrees]
	p.rect(plug, bright)
}

// Brightness as the eye takes it: even steps of the slider, small steps of the light when it is dark.
// Never 0: nobody would find the slider again.
const lowestLevel = 4

func levelOf(brightness float64, highest int) int {
	return lowestLevel + int(math.Round(float64(highest-lowestLevel)*brightness*brightness))
}

func brightnessOf(level, highest int) float64 {
	return math.Sqrt(float64(max(0, min(level, highest)-lowestLevel)) / float64(highest-lowestLevel))
}
