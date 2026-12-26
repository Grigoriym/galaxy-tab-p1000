package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// The Camera screen: the live picture (camera.go) and a button that saves one

const (
	photoDir   = "/root/photos"
	cameraWait = 2 * time.Minute // without a touch, then it closes and the camera goes off
	leaveFree  = 50 << 20        // the system is on the same card
)

// CameraView is what the screen shows besides the live picture
type CameraView struct {
	live    bool // the live picture is on the screen, don't draw over it
	busy    bool // a picture is being taken
	message string
	bad     bool
	count   int
	free    int64 // on the card, in bytes. Below 0: not known
}

// cameraPlaces: where the live picture and the button's strip go, in the body
func cameraPlaces() (live, strip image.Rectangle) {
	room := image.Rect(0, 0, W-240, bodyH)
	strip = image.Rect(W-240, 0, W, bodyH)
	if W < H {
		room = image.Rect(0, 0, W, bodyH-144)
		strip = image.Rect(0, bodyH-144, W, bodyH)
	}
	w, h := 4, 3
	if photoTurn()%180 != 0 {
		w, h = h, w
	}
	k := min(room.Dx()/w, room.Dy()/h)
	w, h = k*w, k*h
	// FIMC wants the length along the memory's rows in steps of 16, the place there in steps of 8; the other one even, or 16 when it turns
	along, across := &w, &h
	if !alongMemory {
		along, across = across, along
	}
	*along -= *along % 16
	step := 2
	if cameraMount%180 != 0 {
		step = 16
	}
	*across -= *across % step
	x, y := (room.Dx()-w)/2, (room.Dy()-h)/2
	r := onPanel(image.Rect(x, y+headH, x+w, y+headH+h))
	shift := r.Min.X % 8
	switch turn { // move it so that it starts at a step of 8 on the panel, towards its start
	case 0:
		x += shift
	case 90:
		y -= shift
	case 180:
		x -= shift
	case 270:
		y += shift
	}
	return image.Rect(x, y, x+w, y+h), strip
}

// onPanel: where a part of the whole picture lies on the panel, the opposite of eye
func onPanel(r image.Rectangle) image.Rectangle {
	switch turn {
	case 90:
		return image.Rect(r.Min.Y, panelH-r.Max.X, r.Max.Y, panelH-r.Min.X)
	case 180:
		return r
	case 270:
		return image.Rect(panelW-r.Max.Y, r.Min.X, panelW-r.Min.Y, r.Max.X)
	}
	return image.Rect(panelW-r.Max.X, panelH-r.Max.Y, panelW-r.Min.X, panelH-r.Min.Y)
}

// livePanel: the live picture's place on the panel
func livePanel() image.Rectangle {
	live, _ := cameraPlaces()
	return onPanel(live.Add(image.Pt(0, headH)))
}

func shutter() image.Rectangle {
	_, s := cameraPlaces()
	mid := s.Min.Add(s.Size().Div(2))
	if W < H {
		mid.X = s.Min.X + 90
	}
	return image.Rect(mid.X-60, mid.Y-60, mid.X+60, mid.Y+60)
}

func drawCamera(p *Painter, v CameraView, pressed int) {
	p.rect(p.Bounds(), background)
	live, strip := cameraPlaces()
	p.rect(live, card)
	if !v.live && !v.bad {
		p.text((live.Min.X+live.Max.X)/2, (live.Min.Y+live.Max.Y)/2, 0, 22, dim, "Camera starts")
	}
	b := shutter()
	x, y := float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2
	ring, button := bright, bright
	if !v.live || v.busy {
		ring, button = dim, gridColor
	} else if pressed == 0 {
		button = dim
	}
	p.circle(x, y, 52, ring)
	p.circle(x, y, 46, background)
	p.circle(x, y, 40, button)

	// The words: beside the button if tall, below it if wide
	at, align, width := image.Pt(b.Max.X+24, strip.Min.Y+44), -1, strip.Max.X-b.Max.X-38
	if W > H {
		at, align, width = image.Pt((strip.Min.X+strip.Max.X)/2, b.Max.Y+34), 0, strip.Dx()-24
	}
	c := bright
	if v.bad {
		c = named["red"]
	}
	for _, l := range p.wrap(18, width, v.message) {
		p.text(at.X, at.Y, align, 18, c, l)
		at.Y += 24
	}
	if !v.bad {
		p.text(at.X, at.Y+4, align, 17, dim, photosSay(v.count))
		if v.free >= 0 {
			p.text(at.X, at.Y+28, align, 17, dim, fmt.Sprintf("%d MB free", v.free>>20))
		}
	}
}

func photosSay(n int) string {
	if n == 1 {
		return "1 picture"
	}
	return fmt.Sprintf("%d pictures", n)
}

func iconCamera(p *Painter, r image.Rectangle) {
	x, y := r.Min.X, r.Min.Y
	p.box(image.Rect(x+30, y+14, x+70, y+40), 6, dim)
	p.box(image.Rect(x+2, y+26, x+98, y+88), 10, dim)
	p.circle(float64(x+50), float64(y+57), 24, card)
	p.circle(float64(x+50), float64(y+57), 17, named["orange"])
}

// photosIn counts the saved pictures and asks the card for its free space
func photosIn(dir string) (n int, free int64) {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".jpg") {
			n++
		}
	}
	free = -1
	var s syscall.Statfs_t
	for _, d := range []string{dir, "/"} { // the folder comes with the first picture
		if syscall.Statfs(d, &s) == nil {
			return n, int64(s.Bavail) * int64(s.Bsize)
		}
	}
	return
}

func photoName(t time.Time) string {
	return filepath.Join(photoDir, "photo-"+t.Format("2006-01-02-150405")+".jpg")
}

// copyAround puts the body on the screen, except for one part of the panel that something else writes to
func copyAround(fb []uint32, stride int, pic []uint32, skip image.Rectangle) {
	body := onPanel(image.Rect(0, headH, W, H))
	long := body.Dx()
	for y := range body.Dy() {
		row, from := fb[(body.Min.Y+y)*stride+body.Min.X:], pic[y*long:y*long+long]
		if at := body.Min.Y + y; at < skip.Min.Y || at >= skip.Max.Y {
			copy(row, from)
			continue
		}
		a, b := skip.Min.X-body.Min.X, skip.Max.X-body.Min.X
		copy(row, from[:a])
		copy(row[b:], from[b:])
	}
}
