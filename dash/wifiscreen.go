package main

import (
	"fmt"
	"image"
	"strings"
)

// The Wi-Fi screen, opened from the Settings: the networks, what can be done with one, and a keyboard for its password

const (
	wifiList = iota
	wifiOne  // one network and its buttons
	wifiType // the keyboard
)

const (
	keysSmall = iota
	keysBig   // for one letter
	keysSigns
)

// WifiScreen is what the finger did there
type WifiScreen struct {
	WifiView
	part    int
	chosen  Network
	typed   string
	visible bool // the password
	keys    int
	hint    string // instead of the message
	sure    bool   // "Forget" was tapped once
	sent    int    // commands
	doing   string // the one that runs
	since   int    // commands sent when the list was opened: older messages are out of date
}

func (s *WifiScreen) busy() bool { return s.done < s.sent }

const (
	doNetwork = iota // and what: its number
	doKey
	doShift
	doSigns
	doDelete
	doShow
	doCancel
	doJoin
	doForget
	doNewPassword
)

type wifiButton struct {
	r    image.Rectangle // where a finger counts. Drawn a little smaller, so keys need no gaps
	do   int
	what int
	name string
}

// passwords have 8 to 63 of the characters from space to ~
const shortest, longest = 8, 63

var keyRows = [][]string{
	keysSmall: {"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm"},
	keysBig:   {"1234567890", "QWERTYUIOP", "ASDFGHJKL", "ZXCVBNM"},
	keysSigns: {"!@#$%^&*()", "-_=+[]{}\\|", ";:'\"`~,.<>", "/?"},
}

const wifiTop, wifiRow = 56, 72 // the line above the list, and a network's height

func wifiFits() (columns, rows int) {
	if columns = 1; W > H {
		columns = 2
	}
	return columns, (bodyH - wifiTop) / wifiRow
}

func fieldPlace() image.Rectangle { return image.Rect(margin, 52, W-margin-120, 112) }

func (s *WifiScreen) buttons() (out []wifiButton) {
	switch s.part {
	case wifiList:
		columns, rows := wifiFits()
		w := W / columns
		for i, n := range s.networks[:min(len(s.networks), columns*rows)] {
			x, y := i/rows*w, wifiTop+i%rows*wifiRow
			out = append(out, wifiButton{image.Rect(x, y, x+w, y+wifiRow), doNetwork, i, n.name})
		}
	case wifiOne:
		add := func(do int, name string) {
			y := 130 + len(out)*90
			out = append(out, wifiButton{image.Rect(margin, y, min(W-margin, 600), y+80), do, 0, name})
		}
		if !s.chosen.current && s.chosen.level < 0 {
			add(doJoin, "Connect")
		}
		if s.chosen.saved {
			if s.chosen.lock == lockPassword && s.chosen.level < 0 {
				add(doNewPassword, "Type the password again")
			}
			if s.sure {
				add(doForget, "Really forget?")
			} else {
				add(doForget, "Forget")
			}
		}
		add(doCancel, "Back to the list")
	case wifiType:
		const high = 80
		show := "Show"
		if s.visible {
			show = "Hide"
		}
		f := fieldPlace()
		out = append(out, wifiButton{image.Rect(f.Max.X+4, f.Min.Y-3, W, f.Max.Y+3), doShow, 0, show})
		y := bodyH - 5*high
		at := func(from, to float64) image.Rectangle { // in tenths of the width
			return image.Rect(int(from*float64(W)/10), y, int(to*float64(W)/10), y+high)
		}
		for i, row := range keyRows[s.keys] {
			from := float64(10-len(row)) / 2
			for j, c := range row {
				out = append(out, wifiButton{at(from+float64(j), from+float64(j+1)), doKey, int(c), string(c)})
			}
			if i == 3 {
				if s.keys != keysSigns {
					out = append(out, wifiButton{at(0, 1.5), doShift, 0, "Shift"})
				}
				out = append(out, wifiButton{at(8.5, 10), doDelete, 0, "Delete"})
			}
			y += high
		}
		signs := "#+="
		if s.keys == keysSigns {
			signs = "abc"
		}
		out = append(out, wifiButton{at(0, 2), doCancel, 0, "Cancel"}, wifiButton{at(2, 3.5), doSigns, 0, signs},
			wifiButton{at(3.5, 7.5), doKey, ' ', "Space"}, wifiButton{at(7.5, 10), doJoin, 0, "Connect"})
	}
	return
}

func (s *WifiScreen) at(x, y int) int {
	if s.busy() {
		return -1
	}
	for i, b := range s.buttons() {
		if image.Pt(x, y).In(b.r) {
			return i
		}
	}
	return -1
}

// toList leaves a network and forgets what was typed, and the last message
func (s *WifiScreen) toList() {
	s.part, s.chosen, s.typed, s.visible, s.keys, s.hint, s.sure = wifiList, Network{}, "", false, keysSmall, "", false
	s.since = s.sent
}

// back is the key below the screen. False: there is nothing left to go back to.
func (s *WifiScreen) back() bool {
	if s.part == wifiList {
		return false
	}
	s.toList()
	return true
}

func (s *WifiScreen) send(c WifiCommand, doing string) *WifiCommand {
	c.name, c.lock = s.chosen.name, s.chosen.lock
	s.sent++
	s.doing, s.hint = doing, ""
	return &c
}

// tapped does what a button says. The command that comes back, if any, is for Wifi.serve.
func (s *WifiScreen) tapped(b wifiButton) *WifiCommand {
	if s.busy() {
		return nil
	}
	sure := s.sure
	s.sure = false
	if b.do != doShow {
		s.hint = ""
	}
	switch b.do {
	case doNetwork:
		n := s.networks[b.what]
		s.toList()
		switch {
		case n.lock == lockOther && !n.saved:
			s.hint = "This tablet can't join that kind of network"
		case n.saved || n.lock == lockNone:
			s.part, s.chosen = wifiOne, n
		default:
			s.part, s.chosen = wifiType, n
		}
	case doNewPassword:
		s.part, s.typed = wifiType, ""
	case doKey:
		if len(s.typed) < longest {
			s.typed += string(rune(b.what))
		}
		if s.keys == keysBig {
			s.keys = keysSmall
		}
	case doShift:
		s.keys = keysBig - s.keys // from one to the other
	case doSigns:
		if s.keys == keysSigns {
			s.keys = keysSmall
		} else {
			s.keys = keysSigns
		}
	case doDelete:
		s.typed = s.typed[:max(0, len(s.typed)-1)]
	case doShow:
		s.visible = !s.visible
	case doCancel:
		s.toList()
	case doJoin:
		if s.part == wifiType && len(s.typed) < shortest {
			s.hint = fmt.Sprintf("A password has at least %d characters", shortest)
			return nil
		}
		return s.send(WifiCommand{password: s.typed}, "Connecting")
	case doForget:
		if !sure {
			s.sure = true
			return nil
		}
		return s.send(WifiCommand{forget: true}, "Forgetting")
	}
	return nil
}

// news takes what Wifi.serve saw
func (s *WifiScreen) news(v WifiView) {
	was := s.busy()
	s.WifiView = v
	if was && !s.busy() && !v.bad { // done: the list shows it. After a mistake what was typed stays
		since := s.since
		s.toList()
		s.since = since
	}
	if s.part == wifiOne {
		for _, n := range v.networks {
			if n.name == s.chosen.name {
				s.chosen = n
			}
		}
	}
}

// line: what the screen says besides the networks
func (s *WifiScreen) line() (text string, bad bool) {
	switch {
	case s.busy():
		return s.doing + "...", false
	case s.hint != "":
		return s.hint, true
	case !s.read:
		return "Looking for networks", false
	case s.broken:
		return "The Wi-Fi service doesn't answer", true
	case s.message != "" && s.sent > s.since:
		return s.message, s.bad
	case s.part == wifiList && len(s.networks) == 0:
		return "No networks found yet", false
	case s.part == wifiList && !s.connected:
		return "Not connected", false
	}
	return "", false
}

func (p *Painter) clipped(size, width int, s string) string {
	if p.width(size, s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && p.width(size, string(r)+"…") > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func drawWifiScreen(p *Painter, s *WifiScreen, pressed int) {
	p.rect(p.Bounds(), background)
	line, bad := s.line()
	c := dim
	if bad {
		c = named["red"]
	}
	bs := s.buttons()
	switch s.part {
	case wifiList:
		room := W - 28
		if more := len(s.networks) - len(bs); more > 0 {
			room -= p.text(W-14, 35, 1, 17, dim, fmt.Sprint(more, " more, weaker")) + 14
		}
		p.text(14, 35, -1, 18, c, p.clipped(18, room, line))
	case wifiOne:
		p.text(14, 44, -1, -26, bright, p.clipped(-26, W-28, s.chosen.name))
		if line == "" {
			line = s.chosen.state()
		}
		p.text(14, 84, -1, 18, c, line)
	case wifiType:
		p.text(14, 34, -1, 20, bright, p.clipped(20, W-28, "Password for "+s.chosen.name))
		drawField(p, s)
		p.text(14, 142, -1, 18, c, line)
	}
	for i := range bs {
		drawWifiButton(p, s, bs[i], i == pressed)
	}
}

func drawField(p *Painter, s *WifiScreen) {
	f := fieldPlace()
	p.rect(f, background)
	p.box(f, 8, card)
	text := s.typed
	if !s.visible {
		text = strings.Repeat("•", len(text))
	}
	for p.width(24, text) > f.Dx()-40 { // the end is what is being typed
		text = string([]rune(text)[1:])
	}
	w := p.text(f.Min.X+14, f.Min.Y+38, -1, 24, bright, text)
	p.rect(image.Rect(f.Min.X+17+w, f.Min.Y+14, f.Min.X+19+w, f.Max.Y-14), named["blue"])
}

func (n Network) state() string {
	switch {
	case n.current:
		return "Connected"
	case n.saved && n.level == 0:
		return "Saved, not in range"
	case n.saved:
		return "Saved"
	case n.lock == lockNone:
		return "Open, no password"
	case n.lock == lockOther:
		return "Not possible"
	}
	return ""
}

func drawWifiButton(p *Painter, s *WifiScreen, b wifiButton, pressed bool) {
	r := b.r.Inset(3)
	p.rect(b.r, background)
	if b.do != doNetwork {
		size, c := 22, card
		if b.do == doKey && b.what != ' ' {
			size = 28
		}
		if b.do == doForget && s.sure {
			p.box(r, 8, named["red"])
			r = r.Inset(3)
		} else if b.do == doJoin || b.do == doShift && s.keys == keysBig {
			p.box(r, 8, named["blue"])
			r = r.Inset(3)
		}
		if pressed {
			c = gridColor
		}
		p.box(r, 8, c)
		ink := bright
		if s.busy() {
			ink = dim
		}
		p.text((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2+size/3, 0, size, ink, b.name)
		return
	}
	n, c := s.networks[b.what], card
	if pressed {
		c = gridColor
	}
	p.box(r, 6, c)
	drawBars(p, r.Min.X+16, r.Max.Y-20, n.level)
	ink := bright
	if n.lock == lockOther && !n.saved {
		ink = dim
	}
	w := 0
	if state := n.state(); state != "" {
		c := dim
		if n.current {
			c = named["green"]
		}
		w = p.text(r.Max.X-14, r.Min.Y+40, 1, 17, c, state) + 14
	}
	p.text(r.Min.X+64, r.Min.Y+41, -1, 22, ink, p.clipped(22, r.Dx()-64-14-w, n.name))
}

func drawBars(p *Painter, x, y, level int) {
	n := 0
	for _, least := range []int{-200, -80, -70, -60} {
		if level < 0 && level >= least {
			n++
		}
	}
	for i := range 4 {
		c := gridColor
		if i < n {
			c = named["blue"]
		}
		p.rect(image.Rect(x+i*9, y-8-i*6, x+i*9+6, y), c)
	}
}

// The card in the Settings. No name on it: the user films this screen.

func wifiCardButton() image.Rectangle {
	x, y := wifiCard.Max.X-14, wifiCard.Min.Y+(wifiCard.Dy()-60)/2
	return image.Rect(x-150, y, x, y+60)
}

func drawWifiCard(p *Painter, v WifiView, pressed bool) {
	r, middle := wifiCard, (wifiCard.Min.Y+wifiCard.Max.Y)/2
	p.box(r, 6, card)
	p.text(r.Min.X+14, middle-6, -1, 22, bright, "Wi-Fi")
	state, c := "", dim
	switch {
	case v.broken:
		state, c = "Doesn't answer", named["red"]
	case v.connected:
		state = "Connected"
	case v.read:
		state = "Not connected"
	}
	p.text(r.Min.X+14, middle+20, -1, 17, c, state)
	button(p, wifiCardButton(), 20, "Networks", pressed)
}

// exampleWifi is for pictures on a PC
func exampleWifi() *WifiScreen {
	return &WifiScreen{WifiView: WifiView{read: true, connected: true, networks: []Network{
		{"At home", -52, lockPassword, true, true}, {"Phone", -61, lockPassword, true, false}, {"Grandma's", 0, lockPassword, true, false},
		{"A neighbour with a very long name", -66, lockPassword, false, false}, {"Printer setup", -72, lockNone, false, false},
		{"Office", -84, lockOther, false, false}}}}
}
