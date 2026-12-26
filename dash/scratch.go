package main

import (
	"fmt"
	"image"
)

// The Touch screen: a place to draw with a finger, to see where the touchscreen thinks it is.
// On a screen of its own because the System screen's pages are swiped.

const stripH = 76 // the coordinates, above the place to draw

func pad() image.Rectangle { return image.Rect(0, stripH, W, bodyH) }

func clearButton() image.Rectangle { return image.Rect(W-margin-130, margin, W-margin, stripH-margin) }

// drawTouch: an empty one
func drawTouch(p *Painter, pressed int) {
	drawPlace(p, nil, pressed)
	p.rect(pad(), card)
}

// drawPlace: where the finger is, or was last. In pixels of the whole picture, header included, like dash/touch.py.
func drawPlace(p *Painter, t *Touch, pressed int) image.Rectangle {
	strip := image.Rect(0, 0, W, stripH)
	p.rect(strip, background)
	if t == nil {
		p.text(14, 47, -1, 22, dim, "Draw with a finger")
	} else {
		p.text(14, 50, -1, 20, dim, "x")
		p.text(32, 50, -1, -36, bright, fmt.Sprint(t.X))
		p.text(134, 50, -1, 20, dim, "y")
		p.text(152, 50, -1, -36, bright, fmt.Sprint(t.Y))
		p.text(254, 50, -1, 17, dim, fmt.Sprintf("of %d x %d", W, H))
	}
	c := card
	if pressed == 0 {
		c = gridColor
	}
	b := clearButton()
	p.box(b, 8, c)
	p.text((b.Min.X+b.Max.X)/2, 45, 0, 20, bright, "Clear")
	return strip
}

// stroke draws from one place to the next, with a dot at each: the farther apart, the fewer reports. Returns the part it changed.
func stroke(p *Painter, a, b Touch) image.Rectangle {
	from, to := image.Pt(a.X, a.Y-headH), image.Pt(b.X, b.Y-headH)
	r := image.Rectangle{from, to}.Canon()
	r.Max = r.Max.Add(image.Pt(1, 1))
	if r = r.Inset(-7).Intersect(pad()); r.Empty() {
		return r
	}
	at := func(q image.Point) Pt { return Pt{float64(q.X-r.Min.X) + .5, float64(q.Y-r.Min.Y) + .5} }
	p.line(r, []Pt{at(from), at(to)}, 4, named["green"])
	p.ras.Reset(r.Dx(), r.Dy())
	p.dot(at(to), 5, 12)
	if from != to { // the line went over it
		p.dot(at(from), 5, 12)
	}
	p.fill(r, named["yellow"])
	return r
}

func iconTouch(p *Painter, r image.Rectangle) {
	pts := []Pt{{8, 84}, {14, 52}, {28, 30}, {42, 36}, {46, 58}, {58, 72}, {74, 60}, {84, 24}}
	p.line(r, pts, 6, named["purple"])
	p.circle(float64(r.Min.X+84), float64(r.Min.Y+24), 12, bright)
}
