package main

import (
	"image"
	"log"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// The kernel's log, for the System screen's third page

type KernelLine struct {
	level   int     // 0 to 7, 3 is an error
	seconds float64 // since the start
	text    string
}

const kernelLines = 60 // more than fit on the screen

// The screen gets filmed: no network names and no addresses, also not who built the kernel on which computer
var private = []struct {
	what *regexp.Regexp
	then string
}{
	{regexp.MustCompile(`(?i)(ssid\b\W*).+`), "$1…"},
	{regexp.MustCompile(`(?i)\b[0-9a-f]{2}([:-][0-9a-f]{2}){5}\b`), "…"},
	{regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`), "…"},
	{regexp.MustCompile(`(?i)\b[0-9a-f]{1,4}(:[0-9a-f]{1,4}){7}\b|\b[0-9a-f]{1,4}(:[0-9a-f]{1,4})*::([0-9a-f]{1,4}(:[0-9a-f]{1,4})*)?`), "…"},
	{regexp.MustCompile(`[\w.-]+@[\w.-]+`), "…"},
}

// kernelLine reads a record of /dev/kmsg: "level and facility,number,microseconds,flags;text", then lines with details
func kernelLine(record string) (l KernelLine, ok bool) {
	head, text, ok := strings.Cut(record, ";")
	f := strings.Split(head, ",")
	if !ok || len(f) < 4 {
		return l, false
	}
	n, err := strconv.Atoi(f[0])
	if err != nil {
		return l, false
	}
	text, _, _ = strings.Cut(text, "\n")
	text = strings.ReplaceAll(text, `\x0a`, " ")
	for _, p := range private {
		text = p.what.ReplaceAllString(text, p.then)
	}
	return KernelLine{n & 7, parse(f[2], 1e-6), text}, true
}

// readKernel adds what is new. True if there was something.
func (m *Monitor) readKernel() (news bool) {
	if m.kmsg == 0 {
		fd, err := syscall.Open(m.root+"/dev/kmsg", syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err != nil {
			log.Print("kernel log: ", err)
			fd = -1
		}
		m.kmsg = fd
	}
	if m.kmsg < 0 {
		return
	}
	b := make([]byte, 8192) // one record at a time
	for {
		n, err := syscall.Read(m.kmsg, b)
		if err == syscall.EPIPE || err == syscall.EINTR { // EPIPE: the oldest ones are gone, it goes on with the next
			continue
		}
		if err != nil || n <= 0 { // EAGAIN: that was all
			return
		}
		if l, ok := kernelLine(string(b[:n])); ok {
			if len(m.log) == kernelLines {
				m.log = m.log[:copy(m.log, m.log[1:])]
			}
			m.log, news = append(m.log, l), true
		}
	}
}

// wrap cuts a text into lines that fit, between words where it can
func (p *Painter) wrap(size, width int, s string) (out []string) {
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" {
			if p.width(size, line+" "+word) <= width {
				line += " " + word
				continue
			}
			out, line = append(out, line), ""
		}
		for _, c := range word {
			if line != "" && p.width(size, line+string(c)) > width {
				out, line = append(out, line), ""
			}
			line += string(c)
		}
	}
	return append(out, line)
}

// drawKernel: the newest at the bottom, as many as fit. wait is called between them.
func drawKernel(p *Painter, r image.Rectangle, s *System, wait func()) {
	const size, step, column = 15, 20, 76
	p.text(r.Min.X+14, r.Min.Y+26, -1, 18, dim, "Kernel log")
	x, y := r.Min.X+14+column, r.Max.Y-14
	for i := len(s.log) - 1; i >= 0; i-- {
		wait()
		l := s.log[i]
		c := bright
		if l.level <= 3 {
			c = named["red"]
		}
		lines := p.wrap(size, r.Max.X-14-x, l.text)
		y -= (len(lines) - 1) * step // now where its first line goes
		if y < r.Min.Y+50 {
			break
		}
		p.text(x-12, y, 1, size, dim, say(l.seconds, 2))
		for j, t := range lines {
			p.text(x, y+j*step, -1, size, c, t)
		}
		y -= step
	}
}
