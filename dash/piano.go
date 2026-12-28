package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// The piano's values (../esp32-piano, main/ui.h) in the tablet's own layout. Nothing to touch here.
// Each part of it is drawn on its own, so that a key costs only the keys and the chord.

type PianoLayer struct {
	Sound   string
	Muted   bool
	Pending bool // changes at the next bar
}

// Piano comes as JSON from dash/remote/piano.c, one line for each change
type Piano struct {
	Chord       string
	Keys, Held  uint32 // bit 0 is key 1, an F. Held: pressed, but maybe a ghost
	Sound, Beat string // Beat "": off
	BPM         int    // 0: none
	Flash       int    // the metronome's dot: 0 dark, 1 a click, 2 a beat 1
	Volume      int    // %
	Octave      int    // -2 to 2
	Loop        string
	Recording   bool
	Layers      [4]PianoLayer // Sound "": there is none
	Hits, Loud  [10]uint32    // a bit for each of 16 steps
	Step        int           // -1: none
	Knobs       [10]int       // 0 to 127
	Radio       bool          // the last knob is the beat's tempo
	Effects     uint8
	Spectrum    [32]int // 0 to 63
	Live        bool    // the spectrum is
}

var (
	pianoLit     = color.RGBA{245, 197, 24, 255}
	pianoLayers  = [4]color.RGBA{{0, 200, 220, 255}, {230, 70, 220, 255}, {240, 220, 40, 255}, {255, 140, 30, 255}} // as its LED strip
	pianoDrums   = [10]string{"Kick", "Snare", "Clap", "Hat", "Open", "Tom", "Tamb", "Cowbell", "Claves", "Rumble"}
	pianoKnobs   = [10]string{"Beat", "Keys", "Filter", "Reverb", "Pluck", "Glide", "Release", "Tremolo", "Drive", "Phaser"}
	pianoEffects = [8]string{"Echo", "Chord", "Octave", "Arp", "Pump", "Gate", "Sub", "Wide"}
)

type pianoPart struct {
	r    image.Rectangle
	draw func(p *Painter, r image.Rectangle, s *Piano)
	of   func(s *Piano) any // what it shows: drawn again when that changes
}

func pianoParts() []pianoPart {
	type top struct {
		chord, sound, beat         string
		bpm, flash, volume, octave int
	}
	type loop struct {
		text      string
		recording bool
		layers    [4]PianoLayer
	}
	type grid struct {
		hits, loud [10]uint32
		step       int
	}
	type knobs struct {
		values [10]int
		radio  bool
	}
	type spectrum struct {
		values [32]int
		live   bool
	}
	parts := []pianoPart{
		{draw: drawPianoTop, of: func(s *Piano) any { return top{s.Chord, s.Sound, s.Beat, s.BPM, s.Flash, s.Volume, s.Octave} }},
		{draw: drawPianoKeys, of: func(s *Piano) any { return [2]uint32{s.Keys, s.Held} }},
		{draw: drawPianoLoop, of: func(s *Piano) any { return loop{s.Loop, s.Recording, s.Layers} }},
		{draw: drawPianoGrid, of: func(s *Piano) any { return grid{s.Hits, s.Loud, s.Step} }},
		{draw: drawPianoKnobs, of: func(s *Piano) any { return knobs{s.Knobs, s.Radio} }},
		{draw: drawPianoSpectrum, of: func(s *Piano) any { return spectrum{s.Spectrum, s.Live} }},
		{draw: drawPianoEffects, of: func(s *Piano) any { return s.Effects }},
	}
	l, r, m := margin, W-margin, 432
	places := []image.Rectangle{
		image.Rect(l, 0, r, 88), image.Rect(l, 96, r, 200), image.Rect(l, 208, m, 352), image.Rect(m+margin, 208, r, 412),
		image.Rect(l, 360, m, 504), image.Rect(m+margin, 420, r, 504), image.Rect(l, 512, r, 550)}
	if W < H {
		places = []image.Rectangle{
			image.Rect(l, 0, r, 136), image.Rect(l, 144, r, 264), image.Rect(l, 272, r, 420), image.Rect(l, 428, r, 636),
			image.Rect(l, 644, r, 788), image.Rect(l, 796, r, 884), image.Rect(l, 892, r, 936)}
	}
	for i := range parts {
		parts[i].r = places[i]
	}
	return parts
}

// drawPiano draws what differs from before, or all if that is nil. Returns the places it changed.
func drawPiano(p *Painter, before, s *Piano) (changed []image.Rectangle) {
	if before == nil {
		p.rect(p.Bounds(), background)
		changed = append(changed, p.Bounds())
	}
	for _, part := range pianoParts() {
		if before == nil {
			part.draw(p, part.r, s)
		} else if part.of(before) != part.of(s) {
			p.rect(part.r, background) // else the round corners add up
			part.draw(p, part.r, s)
			changed = append(changed, part.r)
		}
	}
	return
}

// fitting: the size, or the largest below it at which the text is not wider than room
func (p *Painter) fitting(size, room int, s string) int {
	for size < -12 && p.width(size, s) > room {
		size++
	}
	return size
}

func drawPianoTop(p *Painter, r image.Rectangle, s *Piano) {
	p.box(r, 6, card)
	x, y := r.Min.X+16, r.Min.Y
	if s.Chord != "" {
		p.text(x, y+66, -1, p.fitting(-64, 180, s.Chord), bright, s.Chord)
	} else {
		p.text(x, y+62, -1, -48, gridColor, "–")
	}
	// name above, value below: two in a row on a tall screen
	beat, beatColor := "Off", dim
	if s.Beat != "" {
		beat, beatColor = s.Beat, pianoLit
	}
	room := 180
	if W > H {
		room = 210
	}
	field := func(x, y int, name, value string, c color.RGBA) {
		p.text(x, y, -1, 16, dim, name)
		p.text(x, y+27, -1, p.fitting(-23, room, value), c, value)
	}
	volume := fmt.Sprintf("%d %%", s.Volume)
	octave := strings.Replace(fmt.Sprintf("%+d", s.Octave), "-", "–", 1)
	if s.Octave == 0 {
		octave = "0"
	}
	tempo := func(x, y int) {
		value := "–"
		if s.BPM > 0 {
			value = fmt.Sprint(s.BPM, " bpm")
		}
		field(x, y, "Tempo", value, bright)
		c := gridColor
		if s.Flash == 2 {
			c = named["red"]
		} else if s.Flash == 1 {
			c = pianoLit
		}
		p.circle(float64(x+72), float64(y-5), 7, c)
	}
	if W < H {
		field(x+200, y+28, "Sound", s.Sound, bright)
		field(x+390, y+28, "Beat", beat, beatColor)
		tempo(x+200, y+88)
		field(x+390, y+88, "Volume", volume, bright)
		field(x+490, y+88, "Octave", octave, bright)
		return
	}
	field(x+210, y+34, "Sound", s.Sound, bright)
	field(x+430, y+34, "Beat", beat, beatColor)
	tempo(x+640, y+34)
	field(x+790, y+34, "Volume", volume, bright)
	field(x+900, y+34, "Octave", octave, bright)
}

func pianoBlack(key int) bool {
	switch (key + 5) % 12 { // 0 is a C
	case 1, 3, 6, 8, 10:
		return true
	}
	return false
}

func drawPianoKeys(p *Painter, r image.Rectangle, s *Piano) {
	p.rect(r, background)
	whites := 0
	for k := range 32 {
		if !pianoBlack(k) {
			whites++
		}
	}
	colour := func(k int, c color.RGBA) color.RGBA {
		if s.Keys>>k&1 != 0 {
			return pianoLit
		} else if s.Held>>k&1 != 0 {
			return named["red"]
		}
		return c
	}
	edge := func(n int) int { return r.Min.X + n*r.Dx()/whites }
	n := 0
	for k := range 32 {
		if !pianoBlack(k) {
			p.box(image.Rect(edge(n)+1, r.Min.Y, edge(n+1)-1, r.Max.Y), 4, colour(k, color.RGBA{205, 207, 218, 255}))
			n++
		}
	}
	n = 0
	wide := r.Dx() / whites * 3 / 10
	for k := range 32 {
		if !pianoBlack(k) {
			n++
			continue
		}
		b := image.Rect(edge(n)-wide, r.Min.Y, edge(n)+wide, r.Min.Y+r.Dy()*6/10)
		p.rect(b, background)
		b.Min.X, b.Max.X, b.Max.Y = b.Min.X+2, b.Max.X-2, b.Max.Y-2
		p.rect(b, colour(k, color.RGBA{44, 47, 58, 255}))
	}
}

func drawPianoLoop(p *Painter, r image.Rectangle, s *Piano) {
	p.box(r, 6, card)
	p.text(r.Min.X+14, r.Min.Y+24, -1, 17, dim, "Loop")
	c := bright
	if s.Recording {
		c = named["red"]
	}
	p.text(r.Max.X-14, r.Min.Y+24, 1, -18, c, s.Loop)
	for i := range 4 {
		y := r.Min.Y + 36 + i*(r.Dy()-42)/4
		mark, name, state, ink, right := gridColor, "", "", dim, dim
		if l := s.Layers[i]; l.Sound != "" {
			name, state = l.Sound, "On"
			if l.Muted {
				state = "Muted"
			} else {
				mark, ink, right = pianoLayers[i], bright, named["green"]
			}
			if l.Pending {
				state, right = map[bool]string{true: "On at the bar", false: "Muted at the bar"}[l.Muted], pianoLit
			}
		}
		p.rect(image.Rect(r.Min.X+14, y+1, r.Min.X+20, y+22), mark)
		p.text(r.Min.X+32, y+18, -1, 19, dim, fmt.Sprint(i+1))
		p.text(r.Min.X+54, y+18, -1, -p.fitting(-19, r.Dx()-78-p.width(17, state), name), ink, name)
		p.text(r.Max.X-14, y+18, 1, 17, right, state)
	}
}

func drawPianoGrid(p *Painter, r image.Rectangle, s *Piano) {
	p.box(r, 6, card)
	left, top := r.Min.X+90, r.Min.Y+12
	w, h := (r.Max.X-10-left)/16, (r.Dy()-20)/10
	for d, name := range pianoDrums {
		y := top + d*h
		c := dim
		if s.Hits[d] != 0 {
			c = bright
		}
		p.text(r.Min.X+14, y+h-5, -1, 16, c, name)
		for i := range 16 {
			c := color.RGBA{38, 41, 50, 255}
			switch on := s.Hits[d]>>i&1 != 0; {
			case on && i == s.Step:
				c = bright
			case on && s.Loud[d]>>i&1 != 0:
				c = pianoLit
			case on:
				c = color.RGBA{160, 128, 24, 255}
			case i == s.Step:
				c = color.RGBA{92, 97, 114, 255}
			case i%4 == 0:
				c = color.RGBA{56, 60, 73, 255}
			}
			p.rect(image.Rect(left+i*w, y, left+(i+1)*w-3, y+h-3), c)
		}
	}
}

func drawPianoKnobs(p *Painter, r image.Rectangle, s *Piano) {
	p.box(r, 6, card)
	const radius = 19.
	arc := func(cx, cy float64, to float64, c color.RGBA) {
		b := image.Rect(int(cx)-24, int(cy)-24, int(cx)+24, int(cy)+24)
		var pts []Pt
		n := 1 + int(math.Ceil(to*18))
		for i := range n + 1 {
			sin, cos := math.Sincos((135 + 270*to*float64(i)/float64(n)) * math.Pi / 180)
			pts = append(pts, Pt{24 + radius*cos, 24 + radius*sin})
		}
		p.line(b, pts, 5, c)
	}
	for i, value := range s.Knobs {
		name := pianoKnobs[i]
		if i == 9 && s.Radio {
			name = "Tempo"
		}
		w := r.Dx() / 5
		cx, y := r.Min.X+w*(i%5)+w/2, r.Min.Y+4+i/5*(r.Dy()/2-1)
		arc(float64(cx), float64(y+25), 1, gridColor)
		if value > 0 {
			arc(float64(cx), float64(y+25), float64(value)/127, named["blue"])
		}
		p.text(cx, y+31, 0, 16, bright, fmt.Sprint(value))
		p.text(cx, y+61, 0, 15, dim, name)
	}
}

func drawPianoSpectrum(p *Painter, r image.Rectangle, s *Piano) {
	p.box(r, 6, card)
	in := image.Rect(r.Min.X+14, r.Min.Y+8, r.Max.X-10, r.Max.Y-8)
	for i, v := range s.Spectrum {
		c := named["orange"]
		if i >= 20 {
			c = named["blue"]
		} else if i >= 8 {
			c = named["green"]
		}
		h := 2 + v*(in.Dy()-2)/63
		if !s.Live {
			h, c = 2, gridColor
		}
		p.rect(image.Rect(in.Min.X+i*in.Dx()/32, in.Max.Y-h, in.Min.X+(i+1)*in.Dx()/32-3, in.Max.Y), c)
	}
}

func drawPianoEffects(p *Painter, r image.Rectangle, s *Piano) {
	p.rect(r, background)
	for i, name := range pianoEffects {
		b := image.Rect(r.Min.X+i*(r.Dx()+margin)/8, r.Min.Y, r.Min.X+(i+1)*(r.Dx()+margin)/8-margin, r.Max.Y)
		c, ink := card, dim
		if s.Effects>>i&1 != 0 {
			c, ink = named["blue"], background
		}
		p.box(b, 6, c)
		p.text((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2+6, 0, -17, ink, name)
	}
}

// examplePiano: made up, for pictures and tests
func examplePiano() *Piano {
	s := &Piano{Chord: "Am", Keys: 1<<4 | 1<<7 | 1<<11, Sound: "Dubstep bass", Beat: "Breakbeat", BPM: 100, Flash: 1, Volume: 79,
		Loop: "Playing, 3 layers", Layers: [4]PianoLayer{{Sound: "Dubstep bass"}, {Sound: "Synth", Muted: true}, {Sound: "Piano", Pending: true}},
		Hits: [10]uint32{0x0505, 0x1010, 0, 0xffff, 0x4000}, Loud: [10]uint32{0x0001, 0x1010, 0, 0x1111}, Step: 8,
		Knobs: [10]int{127, 110, 90, 88, 45, 45, 61, 0, 70, 20}, Effects: 1 | 1<<4, Live: true}
	for i := range s.Spectrum {
		s.Spectrum[i] = max(0, min(63, int(44-float64(i)+14*math.Sin(float64(i)*.9))))
	}
	return s
}
