package main

import (
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"
	"strconv"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// Grafana's dark theme
var named = map[string]color.RGBA{
	"text": {204, 204, 220, 255}, "green": {115, 191, 105, 255}, "yellow": {250, 222, 42, 255},
	"orange": {255, 152, 48, 255}, "red": {242, 73, 92, 255}, "blue": {87, 148, 242, 255},
	"purple": {184, 119, 217, 255}, "transparent": {},
}
var palette = []string{"green", "yellow", "blue", "orange", "red", "purple"}

var (
	background = color.RGBA{17, 18, 23, 255}
	card       = color.RGBA{26, 28, 34, 255}
	gridColor  = color.RGBA{48, 51, 60, 255}
	dim        = color.RGBA{142, 144, 160, 255}
	bright     = color.RGBA{232, 232, 240, 255}
)

func colorOf(s string) color.RGBA {
	if len(s) == 7 && s[0] == '#' {
		if n, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
		}
	}
	if c, ok := named[s]; ok {
		return c
	}
	return named["text"]
}

// fade makes a colour see-through; color.RGBA holds it multiplied already
func fade(c color.RGBA, a float64) color.RGBA {
	m := func(v uint8) uint8 { return uint8(float64(v) * a) }
	return color.RGBA{m(c.R), m(c.G), m(c.B), m(c.A)}
}

type Pt struct{ X, Y float64 }

// Painter draws on one picture. Not for two goroutines at once.
type Painter struct {
	*image.RGBA
	ras   vector.Rasterizer
	faces map[int]font.Face
}

func NewPainter(w, h int) *Painter {
	return &Painter{RGBA: image.NewRGBA(image.Rect(0, 0, w, h)), faces: map[int]font.Face{}}
}

// face: sizes in pixels, negative for the bolder one
func (p *Painter) face(size int) font.Face {
	if f := p.faces[size]; f != nil {
		return f
	}
	ttf := goregular.TTF
	if size < 0 {
		ttf = gomedium.TTF
	}
	f, err := opentype.Parse(ttf)
	if err != nil {
		log.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: math.Abs(float64(size)), DPI: 72})
	if err != nil {
		log.Fatal(err)
	}
	p.faces[size] = face
	return face
}

func (p *Painter) width(size int, s string) int { return font.MeasureString(p.face(size), s).Ceil() }

// text draws from x (align -1), around it (0) or up to it (1), y is the baseline. Returns the width.
func (p *Painter) text(x, y, align, size int, c color.RGBA, s string) int {
	w := p.width(size, s)
	x -= w * (align + 1) / 2
	d := font.Drawer{Dst: p.RGBA, Src: image.NewUniform(c), Face: p.face(size), Dot: fixed.P(x, y)}
	d.DrawString(s)
	return w
}

func (p *Painter) rect(r image.Rectangle, c color.RGBA) {
	op := draw.Over
	if c.A == 255 {
		op = draw.Src
	}
	draw.Draw(p.RGBA, r, image.NewUniform(c), image.Point{}, op)
}

func (p *Painter) fill(r image.Rectangle, c color.RGBA) {
	p.ras.DrawOp = draw.Over
	p.ras.Draw(p.RGBA, r, image.NewUniform(c), image.Point{})
}

func (p *Painter) circle(cx, cy, radius float64, c color.RGBA) {
	r := image.Rect(int(cx-radius)-1, int(cy-radius)-1, int(cx+radius)+2, int(cy+radius)+2)
	p.ras.Reset(r.Dx(), r.Dy())
	p.dot(Pt{cx - float64(r.Min.X), cy - float64(r.Min.Y)}, radius, max(24, int(radius*1.5)))
	p.fill(r, c)
}

func (p *Painter) dot(c Pt, radius float64, corners int) {
	for i := range corners {
		s, k := math.Sincos(2 * math.Pi * float64(i) / float64(corners))
		x, y := float32(c.X+radius*k), float32(c.Y+radius*s)
		if i == 0 {
			p.ras.MoveTo(x, y)
		} else {
			p.ras.LineTo(x, y)
		}
	}
	p.ras.ClosePath()
}

// box is a rectangle with round corners. Only the corners go through the rasterizer: it is slow on a large area.
func (p *Painter) box(r image.Rectangle, radius float64, c color.RGBA) {
	n := int(math.Ceil(radius))
	p.rect(image.Rect(r.Min.X+n, r.Min.Y, r.Max.X-n, r.Max.Y), c)
	p.rect(image.Rect(r.Min.X, r.Min.Y+n, r.Min.X+n, r.Max.Y-n), c)
	p.rect(image.Rect(r.Max.X-n, r.Min.Y+n, r.Max.X, r.Max.Y-n), c)
	for i, at := range []image.Point{{r.Max.X - n, r.Max.Y - n}, {r.Min.X, r.Max.Y - n}, r.Min, {r.Max.X - n, r.Min.Y}} {
		var in Pt // the corner of this square that lies inside the box, the arc's centre is there or near it
		if i == 1 || i == 2 {
			in.X = float64(n)
		}
		if i >= 2 {
			in.Y = float64(n)
		}
		mid := Pt{math.Abs(in.X - (float64(n) - radius)), math.Abs(in.Y - (float64(n) - radius))}
		p.ras.Reset(n, n)
		p.ras.MoveTo(float32(in.X), float32(in.Y))
		for j := range 7 {
			s, co := math.Sincos(math.Pi / 2 * (float64(i) + float64(j)/6))
			p.ras.LineTo(float32(mid.X+radius*co), float32(mid.Y+radius*s))
		}
		p.ras.ClosePath()
		p.fill(image.Rectangle{at, at.Add(image.Pt(n, n))}, c)
	}
}

// line draws through pts (relative to r's corner), cut off at r. All pieces turn the same way round: the rasterizer
// adds overlapping pieces up, and would cancel opposite ones.
func (p *Painter) line(r image.Rectangle, pts []Pt, width float64, c color.RGBA) {
	p.ras.Reset(r.Dx(), r.Dy())
	h := width / 2
	for i, a := range pts {
		p.dot(a, h, 6)
		if i == 0 {
			continue
		}
		b := pts[i-1]
		dx, dy := a.X-b.X, a.Y-b.Y
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		nx, ny := dy/l*h, -dx/l*h
		p.ras.MoveTo(float32(b.X+nx), float32(b.Y+ny))
		p.ras.LineTo(float32(a.X+nx), float32(a.Y+ny))
		p.ras.LineTo(float32(a.X-nx), float32(a.Y-ny))
		p.ras.LineTo(float32(b.X-nx), float32(b.Y-ny))
		p.ras.ClosePath()
	}
	p.fill(r, c)
}

// area fills between pts and r's lower edge
func (p *Painter) area(r image.Rectangle, pts []Pt, c color.RGBA) {
	if len(pts) < 2 {
		return
	}
	p.ras.Reset(r.Dx(), r.Dy())
	p.ras.MoveTo(float32(pts[0].X), float32(r.Dy()))
	for _, a := range pts {
		p.ras.LineTo(float32(a.X), float32(a.Y))
	}
	p.ras.LineTo(float32(pts[len(pts)-1].X), float32(r.Dy()))
	p.ras.ClosePath()
	p.fill(r, c)
}
