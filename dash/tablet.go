package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func ioctl(f *os.File, req, arg uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, arg); e != 0 {
		return e
	}
	return nil
}

func openScreen() (fb []uint32, stride int, err error) {
	var w, h, bits, bytes int
	for f, v := range map[string][]any{"virtual_size": {&w, &h}, "bits_per_pixel": {&bits}, "stride": {&bytes}} {
		b, err := os.ReadFile("/sys/class/graphics/fb0/" + f)
		if err != nil {
			return nil, 0, err
		}
		fmt.Sscan(strings.ReplaceAll(string(b), ",", " "), v...)
	}
	if w != panelW || h != panelH || bits != 32 {
		return nil, 0, fmt.Errorf("the screen is %dx%d with %d bits, not %dx%d with 32", w, h, bits, panelW, panelH)
	}
	f, err := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
	if err != nil {
		return nil, 0, err
	}
	m, err := syscall.Mmap(int(f.Fd()), 0, bytes*h, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, 0, err
	}
	return unsafe.Slice((*uint32)(unsafe.Pointer(&m[0])), len(m)/4), bytes / 4, nil
}

// takeConsole keeps the kernel's text console off the screen. The returned function gives it back.
func takeConsole() func() {
	const (
		vtActivate, vtWaitActive = 0x5606, 0x5607
		kdSetMode                = 0x4b3a
		text, graphics           = 0, 1
	)
	t, err := os.OpenFile("/dev/tty2", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		log.Print("console: ", err)
		return func() {}
	}
	try := func(req, arg uintptr) {
		if err := ioctl(t, req, arg); err != nil {
			log.Printf("console, %x: %v", req, err)
		}
	}
	try(vtActivate, 2)
	try(vtWaitActive, 2)
	try(kdSetMode, graphics)
	return func() {
		try(kdSetMode, text)
		try(vtActivate, 1)
	}
}

type Touch struct {
	Down bool
	X    int
}

// readTouch reports the finger's place across the picture, for the eye
func readTouch(out chan<- Touch) error {
	names, _ := filepath.Glob("/sys/class/input/event*/device/name")
	for _, n := range names {
		if b, _ := os.ReadFile(n); !strings.Contains(string(b), "maXTouch") {
			continue
		}
		f, err := os.Open("/dev/input/" + filepath.Base(filepath.Dir(filepath.Dir(n))))
		if err != nil {
			return err
		}
		var abs [6]int32
		axis, _ := touchAxis()
		if err := ioctl(f, 0x80184540+uintptr(axis), uintptr(unsafe.Pointer(&abs))); err != nil || abs[2] <= 0 { // EVIOCGABS
			return fmt.Errorf("touch range %d: %v", abs[2], err)
		}
		return decodeTouch(f, int(abs[2]), out)
	}
	return fmt.Errorf("no touchscreen")
}

func decodeTouch(f io.Reader, highest int, out chan<- Touch) error {
	const evSyn, evKey, evAbs, btnTouch, synReport = 0, 1, 3, 0x14a, 0
	axis, mirrored := touchAxis()
	var t Touch
	b := make([]byte, 16*64)
	for {
		n, err := f.Read(b)
		if err != nil {
			return err
		}
		for e := b[:n-n%16]; len(e) > 0; e = e[16:] { // 32-bit struct input_event
			kind, code := binary.LittleEndian.Uint16(e[8:]), binary.LittleEndian.Uint16(e[10:])
			v := int(int32(binary.LittleEndian.Uint32(e[12:])))
			switch {
			case kind == evKey && code == btnTouch:
				t.Down = v != 0
			case kind == evAbs && code == axis:
				if mirrored {
					v = highest - v
				}
				t.X = v * W / (highest + 1)
			case kind == evSyn && code == synReport:
				out <- t
			}
		}
	}
}
