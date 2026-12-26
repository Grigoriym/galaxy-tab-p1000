package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"slices"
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
		highest := panelW - 1
		if !alongMemory {
			highest = panelH - 1
		}
		ev(1, 0x14a, 1)
		for _, x := range []int{0, 100, W - 1} {
			fx, fy := spot(x, H/2)
			ev(3, 0, fx)
			ev(3, 1, fy)
			ev(0, 0, 0)
		}
		ev(1, 0x14a, 0)
		ev(0, 0, 0)
		out := make(chan Touch, 9)
		decodeTouch(&b, highest, out)
		for _, want := range []Touch{{true, 0}, {true, 100}, {true, W - 1}, {false, W - 1}} {
			if got := <-out; got != want {
				t.Errorf("%v, want %v", got, want)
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
