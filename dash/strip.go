package main

// The pages lie side by side. A picture is W wide, turned for the panel (Painter.turned), so moving
// sideways is copying two pieces of each row.
func copyStrip(fb []uint32, stride int, pics [][]uint32, pos int) {
	pos = max(0, min(pos, (len(pics)-1)*W))
	page, f := pos/W, pos%W
	// Turned: the body is above the header in the panel's memory, and what is right for the eye comes first
	for y := range bodyH {
		row := fb[y*stride : y*stride+W]
		if f > 0 {
			copy(row[:f], pics[page+1][y*W+W-f:y*W+W])
		}
		copy(row[f:], pics[page][y*W:y*W+W-f])
	}
}
