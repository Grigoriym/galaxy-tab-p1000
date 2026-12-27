package main

import (
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Night: the hours in which the screen is off. A touch wakes it until nobody has touched it for a while.
type Night struct {
	on       bool
	from, to int // minutes since midnight. The same: never dark
}

const (
	nightFile = "/etc/dash-night"
	nightStep = 30          // minutes, for each tap in the settings
	nightWait = time.Minute // without a touch, before it goes dark
	sureWait  = 5 * time.Second
	cableWait = 20 * time.Second // the same, to unplug the cable
	day       = 24 * 60
)

func (n Night) String() string { // what the file holds
	word := "off"
	if n.on {
		word = "on"
	}
	return hourText(n.from) + " " + hourText(n.to) + " " + word
}

func hourText(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

func parseNight(s string) (Night, error) {
	var h1, m1, h2, m2 int
	var word string
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d:%d %d:%d %s", &h1, &m1, &h2, &m2, &word); err != nil {
		return Night{}, err
	}
	n := Night{word == "on", h1*60 + m1, h2*60 + m2}
	if n.from < 0 || n.from >= day || n.to < 0 || n.to >= day || word != "on" && word != "off" {
		return Night{}, fmt.Errorf("not a night: %q", s)
	}
	return n, nil
}

// readNight: without a file, or with a wrong one, it is off
func readNight(file string) (Night, error) {
	usual := Night{false, 23 * 60, 7 * 60}
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return usual, nil
	} else if err != nil {
		return usual, err
	}
	n, err := parseNight(string(b))
	if err != nil {
		return usual, err
	}
	return n, nil
}

// at: is it night? Not if the time isn't known yet
func (n Night) at(t time.Time) bool {
	if !n.on || t.IsZero() {
		return false
	}
	m := t.Hour()*60 + t.Minute()
	if n.from <= n.to {
		return n.from <= m && m < n.to
	}
	return n.from <= m || m < n.to
}

// The night card's buttons
const (
	nightSwitch = iota
	fromEarlier
	fromLater
	toEarlier
	toLater
)

func (n Night) tapped(button int) Night {
	move := func(m, by int) int { return (m + by + day) % day }
	switch button {
	case nightSwitch:
		n.on = !n.on
	case fromEarlier:
		n.from = move(n.from, -nightStep)
	case fromLater:
		n.from = move(n.from, nightStep)
	case toEarlier:
		n.to = move(n.to, -nightStep)
	case toLater:
		n.to = move(n.to, nightStep)
	}
	return n
}

func nightButtons() []image.Rectangle {
	x, y := nightCard.Max.X-14, nightCard.Min.Y+14
	out := []image.Rectangle{image.Rect(x-100, y, x, y+60)}
	for i := range 2 {
		y := y + (i+1)*72
		out = append(out, image.Rect(x-264, y, x-192, y+60), image.Rect(x-72, y, x, y+60))
	}
	return out
}

func drawNight(p *Painter, n Night, pressed int) {
	r := nightCard
	p.box(r, 6, card)
	p.text(r.Min.X+14, r.Min.Y+32, -1, 22, bright, "Dark at night")
	p.text(r.Min.X+14, r.Min.Y+58, -1, 17, dim, "A touch wakes it for a minute")
	bs := nightButtons()
	onOff(p, bs[0], n.on, pressed == nightSwitch)
	c := bright
	if !n.on {
		c = dim
	}
	for i, m := range []int{n.from, n.to} {
		less, more := bs[1+2*i], bs[2+2*i]
		p.text(r.Min.X+14, less.Min.Y+37, -1, 20, c, []string{"From", "Until"}[i])
		p.text((less.Max.X+more.Min.X)/2, less.Min.Y+40, 0, -28, c, hourText(m))
		button(p, less, -32, "–", pressed == 1+2*i)
		button(p, more, -32, "+", pressed == 2+2*i)
	}
}

// Off and restart: both ask once more

var powerButton = []struct{ name, sure, now, command string }{
	{"Restart", "Really restart?", "Restarting", "reboot"},
	{"Switch off", "Really switch off?", "Switching off", "poweroff"},
}

const switchOff = 1 // of powerButton

// cableIn: is there something in the dock connector that may give power? Switched off like that, the tablet doesn't
// start again with its Power button until the cable is out. Samsung's kernel doesn't switch off then either.
func cableIn(root string) bool {
	files, _ := filepath.Glob(root + "/sys/class/extcon/*/state")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			log.Print("cable: ", err)
		}
		for _, line := range strings.Fields(string(b)) {
			if name, is, _ := strings.Cut(line, "="); is == "1" && name != "USB-HOST" { // that one takes power
				return true
			}
		}
	}
	return false
}

func powerButtons() (out []image.Rectangle) {
	w, edge := (powerCard.Dx()-2*14-12)/2, min(14, (powerCard.Dy()-60)/2)
	for i := range powerButton {
		x := powerCard.Min.X + 14 + i*(w+12)
		out = append(out, image.Rect(x, powerCard.Min.Y+edge, x+w, powerCard.Max.Y-edge))
	}
	return
}

// drawOff: sure is the button that was tapped once, -1 for none; cable: it is in
func drawOff(p *Painter, sure, pressed int, cable bool) {
	p.box(powerCard, 6, card)
	for i, b := range powerButtons() {
		name := powerButton[i].name
		if i == sure {
			if name = powerButton[i].sure; cable && i == switchOff {
				name = "Unplug the cable"
			}
			p.box(b, 8, named["red"])
			b = b.Inset(3)
		}
		button(p, b, 20, name, i == pressed)
	}
}

func onOff(p *Painter, r image.Rectangle, on, pressed bool) {
	word, c := "Off", dim
	if on {
		word, c = "On", named["blue"]
	}
	p.box(r, 8, c)
	in := background
	if pressed {
		in = gridColor
	}
	p.box(r.Inset(3), 8, in)
	p.text((r.Min.X+r.Max.X)/2, r.Min.Y+37, 0, 20, bright, word)
}

func button(p *Painter, r image.Rectangle, size int, name string, pressed bool) {
	c := background
	if pressed {
		c = gridColor
	}
	p.box(r, 8, c)
	p.text((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2+max(size, -size)/3, 0, size, bright, name)
}

// drawLeaving: the last picture before the tablet stops
func drawLeaving(p *Painter, what string) {
	p.rect(p.Bounds(), background)
	p.text(W/2, bodyH/2, 0, -28, bright, what)
}
