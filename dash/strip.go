package main

import "fmt"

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
	return nil
}

// headFirst: the header lies at the start of the memory (its first rows or columns), not at the end
func headFirst() bool { return turn == 90 || turn == 180 }

// touchAxis: which of the touchscreen's axes runs across the picture, and whether backwards
func touchAxis() (axis uint16, mirrored bool) {
	if alongMemory {
		return 0, turn == 0
	}
	return 1, turn == 90
}

// turned writes the picture the way it goes into the panel's memory, BGRX. A tall one has its columns as rows there.
func (p *Painter) turned(dst []uint32) {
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
	for y := range h {
		row := p.Pix[y*p.Stride : y*p.Stride+w*4]
		for x := range w {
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
