package main

import (
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// remoteLoop does what the main loop does with the news, on the PC
func remoteLoop(t *testing.T, address string) (r *Remote, body *Painter, news chan RemoteNews) {
	news = make(chan RemoteNews)
	r, err := startRemote(address, news)
	if err != nil {
		t.Fatal(err)
	}
	return r, NewPainter(W, bodyH), news
}

func TestRemote(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		r, body, news := remoteLoop(t, "127.0.0.1:0")
		defer r.stop()
		c, err := net.Dial("tcp", r.open[0].(net.Listener).Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		send := func(v ...uint16) { binary.Write(c, binary.LittleEndian, v) }
		answer := func() (a [4]uint16) {
			if err := binary.Read(c, binary.LittleEndian, &a); err != nil {
				t.Fatal(err)
			}
			return
		}
		next := func() RemoteNews {
			select {
			case n := <-news:
				if n.pic != nil {
					drawRemote(body, n.pic, n.first, n.n)
				}
				r.shown <- struct{}{}
				return n
			case <-time.After(5 * time.Second):
				t.Fatal("no news")
			}
			panic("")
		}
		io.WriteString(c, remoteHello)
		send(4, 3)
		n := next()
		if !n.begin || n.pic.w != 4 || n.pic.h != 3 {
			t.Fatal(n)
		}
		send(1, 1, 0xf800, 0xf800, 0xf800, 0xf800, remoteFrame, 7)
		if n = next(); n.first != 1 || n.n != 1 {
			t.Error(n)
		}
		if a := answer(); a != [4]uint16{remoteAck, 7} {
			t.Error(a)
		}
		p := n.pic.place()
		middle := p.Min.Add(p.Size().Div(2))
		if got := body.RGBAAt(middle.X, middle.Y); got != (color.RGBA{255, 0, 0, 255}) {
			t.Error("middle", got)
		}
		if got := body.RGBAAt(middle.X, p.Min.Y); got != (color.RGBA{0, 0, 0, 255}) {
			t.Error("top", got)
		}
		r.touch(n.pic.at(Touch{true, p.Max.X - 1, p.Max.Y - 1 + headH}))
		if a := answer(); a != [4]uint16{remoteTouch, 1, 3, 2} {
			t.Error(a)
		}
		send(remoteFrame, 8) // nothing new: nothing to draw, but an answer
		if a := answer(); a != [4]uint16{remoteAck, 8} {
			t.Error(a)
		}
		send(2, 2) // more rows than there are
		if n = next(); n.pic != nil {
			t.Error("still sending")
		}
	})
}

func TestPianoValues(t *testing.T) {
	r, _, news := remoteLoop(t, "127.0.0.1:0")
	defer r.stop()
	c, err := net.Dial("tcp", r.open[0].(net.Listener).Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	want := examplePiano()
	b, _ := json.Marshal(want)
	io.WriteString(c, remoteValues+string(b)+"\nnull\nnonsense\n")
	for i := range 3 {
		n := <-news
		r.shown <- struct{}{}
		if i == 0 && (n.piano == nil || *n.piano != *want) || i == 1 && (n.piano != nil || n.message == "") || i == 2 && n.message != "" {
			t.Error(i, n)
		}
		if i < 2 {
			var a [4]uint16
			if err := binary.Read(c, binary.LittleEndian, &a); err != nil || a != [4]uint16{remoteAck, uint16(i + 1)} {
				t.Error(a, err)
			}
		}
	}
}

// Every value has its place, drawing only what changed gives the same as drawing all, and nothing leaves its part
func TestPianoParts(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		for i, part := range pianoParts() {
			for _, other := range pianoParts()[:i] {
				if !part.r.In(image.Rect(0, 0, W, bodyH)) || part.r.Overlaps(other.r) {
					t.Error(part.r, other.r)
				}
			}
		}
		for i, change := range []func(s *Piano){
			func(s *Piano) { s.Chord = "C#m7b5/G# or longer" }, func(s *Piano) { s.Keys = 1<<31 | 1 }, func(s *Piano) { s.Held = 2 },
			func(s *Piano) { s.Sound = "A sound with a much too long name" }, func(s *Piano) { s.Beat = "" }, func(s *Piano) { s.BPM = 0 },
			func(s *Piano) { s.Flash = 2 }, func(s *Piano) { s.Volume = 100 }, func(s *Piano) { s.Octave = -2 }, func(s *Piano) { s.Loop = "Empty" },
			func(s *Piano) { s.Recording = true }, func(s *Piano) { s.Layers[2] = PianoLayer{"A sound with a much too long name", true, true} },
			func(s *Piano) { s.Hits[9] = 1 }, func(s *Piano) { s.Loud[0] = 4 }, func(s *Piano) { s.Step = -1 }, func(s *Piano) { s.Knobs[7] = 127 },
			func(s *Piano) { s.Radio = true }, func(s *Piano) { s.Effects = 255 }, func(s *Piano) { s.Spectrum[31] = 63 }, func(s *Piano) { s.Live = false },
		} {
			before, after := examplePiano(), examplePiano()
			change(after)
			parts, whole := NewPainter(W, bodyH), NewPainter(W, bodyH)
			drawPiano(parts, nil, before)
			old := string(parts.Pix)
			changed := drawPiano(parts, before, after)
			drawPiano(whole, nil, after)
			if len(changed) != 1 || string(parts.Pix) != string(whole.Pix) || string(parts.Pix) == old {
				t.Error(i, changed)
				continue
			}
			was := &image.RGBA{Pix: []byte(old), Stride: parts.Stride, Rect: parts.Rect}
			for y := range bodyH {
				for x := range W {
					if !image.Pt(x, y).In(changed[0]) && was.RGBAAt(x, y) != parts.RGBAAt(x, y) {
						t.Fatal(i, "outside its part", x, y)
					}
				}
			}
		}
	})
}

func TestRemoteStops(t *testing.T) {
	r, _, _ := remoteLoop(t, "127.0.0.1:0")
	address := r.open[0].(net.Listener).Addr().String()
	c, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, remoteHello+"\x04\x00\x03\x00") // nobody takes the news
	time.Sleep(50 * time.Millisecond)
	r.stop()
	r.stop()
	(*Remote)(nil).stop()
	if again, err := startRemote(address, nil); err != nil {
		t.Error(err)
	} else {
		again.stop()
	}
}

// Drawing a part gives the same as drawing all of it
func TestRemoteParts(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		pic := &RemotePic{w: 320, h: 240, px: make([]uint16, 320*240)}
		parts, whole := NewPainter(W, bodyH), NewPainter(W, bodyH)
		drawRemote(parts, pic, 0, 240)
		for i := range pic.px {
			pic.px[i] = uint16(i * 40503)
		}
		for y := 0; y < 240; y += 20 {
			if r := drawRemote(parts, pic, y, 20); !r.In(pic.place()) {
				t.Error(r)
			}
		}
		if r := drawRemote(whole, pic, 0, 240); r != pic.place() {
			t.Error(r)
		}
		if string(parts.Pix) != string(whole.Pix) {
			t.Error("different")
		}
	})
}

func BenchmarkRemoteFrame(b *testing.B) {
	pic, p, out := &RemotePic{w: 320, h: 240, px: make([]uint16, 320*240)}, NewPainter(W, bodyH), make([]uint32, W*bodyH)
	for i := range pic.px {
		pic.px[i] = uint16(i * 40503)
	}
	for b.Loop() {
		p.turnedPart(out, drawRemote(p, pic, 0, 240))
	}
}

// By hand, with a real sender: REMOTE_TRY=DIR go test -run RemoteTry, then dash/remote/piano.sh 127.0.0.1. It touches some
// places and writes a picture after each.
func TestRemoteTry(t *testing.T) {
	dir := os.Getenv("REMOTE_TRY")
	if dir == "" {
		t.Skip()
	}
	r, body, news := remoteLoop(t, "127.0.0.1:21930")
	defer r.stop()
	var pic *RemotePic
	run := func(d time.Duration) {
		for end := time.After(d); ; {
			select {
			case n := <-news:
				if pic = n.pic; pic != nil {
					drawRemote(body, pic, n.first, n.n)
				}
				r.shown <- struct{}{}
			case <-end:
				return
			}
		}
	}
	for pic == nil {
		run(100 * time.Millisecond)
	}
	for i, at := range []image.Point{{300, 60}, {100, 110}, {300, 60}, {300, 60}, {300, 60}, {300, 60}, {300, 60}} {
		r.touch(Touch{true, at.X, at.Y})
		run(500 * time.Millisecond)
		f, err := os.Create(dir + "/" + string(rune('a'+i)) + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, body); err != nil {
			t.Fatal(err)
		}
		f.Close()
		r.touch(Touch{false, at.X, at.Y})
		run(200 * time.Millisecond)
	}
}
