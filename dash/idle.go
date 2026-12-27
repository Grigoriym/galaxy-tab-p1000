package main

import (
	"fmt"
	"image"
	"os"
	"slices"
	"time"
)

// Idle: the screen goes off when nobody has touched it for so long, at any time of the day. 0: never.
type Idle time.Duration

const (
	idleFile  = "/etc/dash-idle" // in seconds
	usualIdle = Idle(2 * time.Minute)
)

// what the settings offer, from left to right
var idleChoices = []Idle{Idle(30 * time.Second), Idle(time.Minute), usualIdle, Idle(5 * time.Minute), Idle(10 * time.Minute), Idle(30 * time.Minute), 0}

func (i Idle) seconds() int { return int(time.Duration(i) / time.Second) }

func (i Idle) String() string {
	switch s := i.seconds(); {
	case s == 0:
		return "Never"
	case s < 60:
		return fmt.Sprint(s, " s")
	default:
		return fmt.Sprint(s/60, " min")
	}
}

func (i Idle) over(untouched time.Duration) bool { return i > 0 && untouched > time.Duration(i) }

// readIdle: without a file, or with a wrong one, the usual time
func readIdle(file string) (Idle, error) {
	n, err := number(file)
	if os.IsNotExist(err) {
		return usualIdle, nil
	} else if err != nil {
		return usualIdle, err
	}
	i := Idle(time.Duration(n) * time.Second)
	if !slices.Contains(idleChoices, i) {
		return usualIdle, fmt.Errorf("not one of the choices: %d s", n)
	}
	return i, nil
}

// tapped: 0 is the button for shorter, 1 for longer. It stops at both ends
func (i Idle) tapped(button int) Idle {
	at := slices.Index(idleChoices, i) + 2*button - 1
	return idleChoices[max(0, min(at, len(idleChoices)-1))]
}

func idleButtons() []image.Rectangle {
	x, y := idleCard.Max.X-14, idleCard.Min.Y+(idleCard.Dy()-60)/2
	return []image.Rectangle{image.Rect(x-264, y, x-192, y+60), image.Rect(x-72, y, x, y+60)}
}

func drawIdle(p *Painter, i Idle, pressed int) {
	r, bs, middle := idleCard, idleButtons(), (idleCard.Min.Y+idleCard.Max.Y)/2
	p.box(r, 6, card)
	p.text(r.Min.X+14, middle-6, -1, 22, bright, "Screen off")
	p.text(r.Min.X+14, middle+20, -1, 17, dim, "without a touch")
	p.text((bs[0].Max.X+bs[1].Min.X)/2, bs[0].Min.Y+40, 0, -28, bright, i.String())
	button(p, bs[0], -32, "–", pressed == 0)
	button(p, bs[1], -32, "+", pressed == 1)
}
