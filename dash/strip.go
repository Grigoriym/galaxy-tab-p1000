package main

import (
	"fmt"
	"image"
)

// The panel's own memory. For someone holding the tablet wide with the dock connector on the right it is upside down.
const panelW, panelH = 1024, 600

// The picture as the eye sees it, set by setTurn
var (
	turn        int
	W, H        int
	headH       int
	bodyH       int
	rows        int // of a page's grid
	pages       []page
	alongMemory bool // the picture's rows are the memory's rows
)

func init() { setTurn(0) }

// setTurn: degrees clockwise, 0 is wide with the dock connector on the right. Call it before anything else.
func setTurn(degrees int) error {
	switch degrees {
	case 0, 180:
		W, H, headH, rows, pages, alongMemory = panelW, panelH, 44, 12, wide, true
	case 90, 270:
		W, H, headH, rows, pages, alongMemory = panelH, panelW, 80, 20, tall, false
	default:
		return fmt.Errorf("turn %d: only 0, 90, 180 or 270", degrees)
	}
	turn, bodyH = degrees, H-headH
	layoutSettings()
	return nil
}

// headFirst: the header lies at the start of the memory (its first rows or columns), not at the end
func headFirst() bool { return turn == 90 || turn == 180 }

// eye: which point of the picture is at a place of the panel
func eye(x, y int) (int, int) {
	switch turn {
	case 90:
		return panelH - 1 - y, x
	case 180:
		return x, y
	case 270:
		return y, panelW - 1 - x
	}
	return panelW - 1 - x, panelH - 1 - y
}

// turned writes the picture the way it goes into the panel's memory, BGRX. A tall one has its columns as rows there.
func (p *Painter) turned(dst []uint32) { p.turnedPart(dst, p.Rect) }

// turnedPart does it for a part of the picture only
func (p *Painter) turnedPart(dst []uint32, part image.Rectangle) {
	w, h := p.Rect.Dx(), p.Rect.Dy()
	at, right, down := 0, 1, w // where the first point goes, and the steps from there
	switch turn {
	case 0:
		at, right, down = w*h-1, -1, -w
	case 90:
		at, right, down = (w-1)*h, -h, 1
	case 270:
		at, right, down = h-1, h, -1
	}
	for y := part.Min.Y; y < part.Max.Y; y++ {
		row := p.Pix[y*p.Stride : y*p.Stride+w*4]
		for x := part.Min.X; x < part.Max.X; x++ {
			s := row[x*4 : x*4+4 : x*4+4]
			dst[at+y*down+x*right] = uint32(s[0])<<16 | uint32(s[1])<<8 | uint32(s[2])
		}
	}
}

func copyHeader(fb []uint32, stride int, pic []uint32) {
	n, long, at := headH, W, bodyH*stride
	if !alongMemory {
		n, long, at = W, headH, bodyH
	}
	if headFirst() {
		at = 0
	}
	for y := range n {
		copy(fb[at+y*stride:at+y*stride+long], pic[y*long:])
	}
}

// The pages lie side by side, turned for the panel (Painter.turned), so moving sideways is copying two pieces of
// each row, or for tall pages whole rows.
func copyStrip(fb []uint32, stride int, pics [][]uint32, pos int) {
	pos = max(0, min(pos, (len(pics)-1)*W))
	at := 0
	if headFirst() {
		at = headH
		if alongMemory {
			at *= stride
		}
	}
	if !alongMemory {
		for y := range W {
			x := y
			if turn == 90 {
				x = W - 1 - y
			}
			from := (pos + x) % W
			if turn == 90 {
				from = W - 1 - from
			}
			copy(fb[at+y*stride:at+y*stride+bodyH], pics[(pos+x)/W][from*bodyH:])
		}
		return
	}
	page, f := pos/W, pos%W
	for y := range bodyH {
		row := fb[at+y*stride : at+y*stride+W]
		this := pics[page][y*W : y*W+W]
		if turn == 0 { // what is right for the eye comes first
			if f > 0 {
				copy(row[:f], pics[page+1][y*W+W-f:y*W+W])
			}
			copy(row[f:], this)
		} else {
			copy(row, this[f:])
			if f > 0 {
				copy(row[W-f:], pics[page+1][y*W:])
			}
		}
	}
}

// copyPart copies only a part of a page (Painter.turnedPart) to the screen, given as the eye sees it
func copyPart(fb []uint32, stride int, pic []uint32, part image.Rectangle) {
	r, long, at := part, W, 0 // the part in the page's memory, and the length of a row there
	switch turn {
	case 0:
		r = image.Rect(W-part.Max.X, bodyH-part.Max.Y, W-part.Min.X, bodyH-part.Min.Y)
	case 90:
		r, long = image.Rect(part.Min.Y, W-part.Max.X, part.Max.Y, W-part.Min.X), bodyH
	case 270:
		r, long = image.Rect(bodyH-part.Max.Y, part.Min.X, bodyH-part.Min.Y, part.Max.X), bodyH
	}
	if headFirst() {
		at = headH
		if alongMemory {
			at *= stride
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(fb[at+y*stride+r.Min.X:at+y*stride+r.Max.X], pic[y*long+r.Min.X:])
	}
}
