package main

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"math"
	"net"
	"sync"
	"time"
)

// The Remote screen: the tablet as the screen of something else (dash/remote has a sender for the PC). It listens
// only while the screen is open, to one sender at a time, without a password: for the home network.
//
// All numbers are 16 bits, low byte first. The sender begins with "P1SCREEN", width and height, then sends frames:
// any number of strips (first row, number of rows, their pixels as RGB565), then 0xffff and the frame's number.
// A frame at least every few seconds, an empty one will do. The tablet answers with four numbers at a time:
//
//	'A', frame, 0, 0  the frame is on the screen. Wait for it before the next one, or they pile up
//	'T', down, x, y   a finger, in pixels of the sender's picture
//
// Or the sender begins with "P1VALUES" and sends the piano's values (Piano in piano.go), which the tablet draws in its own
// way: a line of JSON for each change, null or "none" while there is no piano. The answer is 'A' and the lines so far.
const (
	remotePort   = 21930
	remoteHello  = "P1SCREEN"
	remoteValues = "P1VALUES"
	remoteLine   = 8 << 10 // the longest
	remoteLost   = 5 * time.Second
	remoteAck    = 'A'
	remoteTouch  = 'T'
	remoteFrame  = 0xffff
	remoteLimit  = 1024 // width and height
	remoteAnswer = 8    // bytes

	remoteWaiting = "Waiting for a picture"
)

type RemoteNews struct {
	from     *Remote
	pic      *RemotePic // nil: nobody is sending
	piano    *Piano     // instead of pic
	message  string     // instead of both
	begin    bool       // the first one from this sender
	first, n int        // the rows that changed
	way      string     // it came: Wi-Fi, USB cable
	bytes    int
	sent     PianoWay // what the piano's sender says about it
	lost     string   // why the sender is gone
}

type RemotePic struct {
	w, h int
	px   []uint16
}

// Remote is one opening of the screen
type Remote struct {
	news    chan<- RemoteNews
	shown   chan struct{} // the main loop has drawn the news, the picture may change again
	touches chan Touch
	quit    chan struct{}
	way     string // of the connection. Only for the goroutine that serves it

	mu   sync.Mutex
	open []io.Closer // the listener and the connection. nil after stop
}

func startRemote(address string, news chan<- RemoteNews) (*Remote, error) {
	l, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, err
	}
	r := &Remote{news: news, shown: make(chan struct{}, 1), touches: make(chan Touch, 256), quit: make(chan struct{}), open: []io.Closer{l}}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return // stopped
			}
			if !r.keep(c) {
				return
			}
			r.way = wayOf(c)
			err = r.serve(c)
			c.Close()
			log.Print("remote: ", err)
			if !r.tell(RemoteNews{lost: whyLost(err)}) {
				return
			}
		}
	}()
	return r, nil
}

// keep remembers the connection for stop. false: stopped already
func (r *Remote) keep(c net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.open == nil {
		c.Close()
		return false
	}
	r.open = append(r.open[:1], c)
	return true
}

func (r *Remote) stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.open == nil {
		return
	}
	close(r.quit)
	for _, c := range r.open {
		c.Close()
	}
	r.open = nil
}

// tell waits until the main loop has drawn it. false: stopped
func (r *Remote) tell(n RemoteNews) bool {
	n.from, n.way = r, r.way
	select {
	case r.news <- n:
	case <-r.quit:
		return false
	}
	select {
	case <-r.shown:
		return true
	case <-r.quit:
		return false
	}
}

// touch must not hold up the main loop
func (r *Remote) touch(t Touch) {
	select {
	case r.touches <- t:
	default:
	}
}

func (r *Remote) serve(c net.Conn) error {
	in := bufio.NewReaderSize(c, 64<<10)
	read := func(b []byte) error {
		c.SetReadDeadline(time.Now().Add(remoteLost))
		_, err := io.ReadFull(in, b)
		return err
	}
	number := binary.LittleEndian.Uint16
	var hello [len(remoteHello)]byte
	var size [4]byte
	if err := read(hello[:]); err != nil {
		return err
	}
	switch string(hello[:]) {
	case remoteValues:
		return r.serveValues(c, in)
	case remoteHello:
	default:
		return errors.New("not a sender")
	}
	if err := read(size[:]); err != nil {
		return err
	}
	pic := &RemotePic{w: int(number(size[:])), h: int(number(size[2:]))}
	if pic.w < 1 || pic.h < 1 || pic.w > remoteLimit || pic.h > remoteLimit {
		return errors.New("not a picture")
	}
	pic.px = make([]uint16, pic.w*pic.h)

	answer := func(what, a, b, d uint16) error {
		return remoteSay(c, what, a, b, d)
	}
	for len(r.touches) > 0 { // meant for the sender before
		<-r.touches
	}
	gone := make(chan struct{})
	defer close(gone)
	go func() {
		for {
			select {
			case t := <-r.touches:
				var down uint16
				if t.Down {
					down = 1
				}
				if answer(remoteTouch, down, uint16(t.X), uint16(t.Y)) != nil {
					c.Close()
					return
				}
			case <-gone:
				return
			}
		}
	}()

	if !r.tell(RemoteNews{pic: pic, begin: true, n: pic.h}) {
		return errors.New("closed")
	}
	raw := make([]byte, 2*len(pic.px))
	first, end := pic.h, 0
	for {
		var head [4]byte
		if err := read(head[:]); err != nil {
			return err
		}
		y, n := int(number(head[:])), int(number(head[2:]))
		if y == remoteFrame {
			if first < end && !r.tell(RemoteNews{pic: pic, first: first, n: end - first}) {
				return errors.New("closed")
			}
			first, end = pic.h, 0
			if err := answer(remoteAck, uint16(n), 0, 0); err != nil {
				return err
			}
			continue
		}
		if n < 1 || y+n > pic.h {
			return fmt.Errorf("rows %d to %d of %d", y, y+n, pic.h)
		}
		b := raw[:2*n*pic.w]
		if err := read(b); err != nil {
			return err
		}
		row := pic.px[y*pic.w:]
		for i := range n * pic.w {
			row[i] = number(b[2*i:])
		}
		first, end = min(first, y), max(end, y+n)
	}
}

func remoteSay(c net.Conn, what ...uint16) error {
	var out [remoteAnswer]byte
	for i, v := range what {
		binary.LittleEndian.PutUint16(out[2*i:], v)
	}
	c.SetWriteDeadline(time.Now().Add(remoteLost))
	_, err := c.Write(out[:])
	return err
}

func (r *Remote) serveValues(c net.Conn, in *bufio.Reader) error {
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, remoteLine)
	for n := uint16(1); ; n++ {
		c.SetReadDeadline(time.Now().Add(remoteLost))
		if !lines.Scan() {
			return cmp.Or(lines.Err(), io.EOF)
		}
		var s *Piano
		if err := json.Unmarshal(lines.Bytes(), &s); err != nil {
			return err
		}
		news := RemoteNews{piano: s, bytes: len(lines.Bytes()) + 1}
		if s != nil {
			news.sent = s.Way
		}
		if s == nil || s.None {
			news.piano, news.message = nil, "Waiting for the piano"
		}
		if !r.tell(news) {
			return errors.New("closed")
		}
		if err := remoteSay(c, remoteAck, n); err != nil {
			return err
		}
	}
}

// place: where the picture goes, as large as it fits
func (pic *RemotePic) place() image.Rectangle {
	w, h := W, W*pic.h/pic.w
	if h > bodyH {
		w, h = bodyH*pic.w/pic.h, bodyH
	}
	w, h = max(w, 1), max(h, 1)
	x, y := (W-w)/2, (bodyH-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// at: the picture's pixel under a finger. The nearest one if the finger is beside it.
func (pic *RemotePic) at(t Touch) Touch {
	r := pic.place()
	t.X = max(0, min((t.X-r.Min.X)*pic.w/r.Dx(), pic.w-1))
	t.Y = max(0, min((t.Y-headH-r.Min.Y)*pic.h/r.Dy(), pic.h-1))
	return t
}

// between: for each of the n points on the screen the first of the two pixels it lies between, and how much of the second, of 32
func between(n, pixels int) (first []int, part []uint32) {
	first, part = make([]int, n), make([]uint32, n)
	for i := range n {
		at := max(0, min((float64(i)+.5)*float64(pixels)/float64(n)-.5, float64(pixels-1)))
		first[i] = min(int(at), max(0, pixels-2))
		part[i] = uint32(math.Round((at - float64(first[i])) * 32))
	}
	return
}

// apart spreads a pixel's three colours so that all can be multiplied by up to 32 at once
func apart(c uint16) uint32 { return (uint32(c) | uint32(c)<<16) & 0x07e0f81f }

// drawRemote draws rows of the picture, enlarged. Returns the part it changed.
func drawRemote(p *Painter, pic *RemotePic, row, rows int) image.Rectangle {
	r := pic.place()
	xs, xPart := between(r.Dx(), pic.w)
	ys, yPart := between(r.Dy(), pic.h)
	right, below := min(1, pic.w-1), min(1, pic.h-1)*pic.w
	changed := image.Rectangle{}
	for i, y := range ys {
		if y+1 < row || y >= row+rows {
			continue
		}
		changed = changed.Union(image.Rect(r.Min.X, r.Min.Y+i, r.Max.X, r.Min.Y+i+1))
		a := pic.px[y*pic.w : (y+1)*pic.w]
		b := pic.px[y*pic.w+below:][:pic.w]
		out := p.Pix[p.PixOffset(r.Min.X, r.Min.Y+i):][:4*r.Dx()]
		for j, x := range xs {
			c := apart(a[x])
			if c1, c2, c3 := a[x+right], b[x], b[x+right]; c1 != a[x] || c2 != a[x] || c3 != a[x] { // mostly they are the same
				fx, fy := xPart[j], yPart[i]
				up := (c*(32-fx) + apart(c1)*fx) >> 5 & 0x07e0f81f
				down := (apart(c2)*(32-fx) + apart(c3)*fx) >> 5 & 0x07e0f81f
				c = (up*(32-fy) + down*fy) >> 5 & 0x07e0f81f
			}
			red, green, blue := c>>11&31, c>>21&63, c&31
			o := out[4*j : 4*j+4 : 4*j+4]
			o[0], o[1], o[2], o[3] = uint8(red<<3|red>>2), uint8(green<<2|green>>4), uint8(blue<<3|blue>>2), 255
		}
	}
	return changed
}

// drawRemoteWaits: nobody is sending
func drawRemoteWaits(p *Painter, message string) {
	p.rect(p.Bounds(), background)
	p.text(W/2, bodyH/2, 0, 26, bright, message)
}

func iconRemote(p *Painter, r image.Rectangle) {
	screen := func(x, y, w, h int, c color.RGBA) {
		b := image.Rect(x, y, x+w, y+h).Add(r.Min)
		p.box(b, 8, c)
		p.box(b.Inset(6), 3, card)
	}
	screen(2, 10, 72, 54, dim)
	screen(38, 44, 60, 46, named["orange"])
}
