package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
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
	X, Y int
}

// The keys below the screen, which belong to the touchscreen
const keyBack, keyHome = 158, 172

// readTouch reports the finger's place on the picture, for the eye, and the keys below the screen
func readTouch(out chan<- Touch, keys chan<- int) error {
	names, _ := filepath.Glob("/sys/class/input/event*/device/name")
	for _, n := range names {
		if b, _ := os.ReadFile(n); !strings.Contains(string(b), "maXTouch") {
			continue
		}
		f, err := os.Open("/dev/input/" + filepath.Base(filepath.Dir(filepath.Dir(n))))
		if err != nil {
			return err
		}
		var last, highest [2]int // the kernel reports only what changes, also since before we started
		for i := range highest {
			var abs [6]int32
			if err := ioctl(f, 0x80184540+uintptr(i), uintptr(unsafe.Pointer(&abs))); err != nil || abs[2] <= 0 { // EVIOCGABS
				return fmt.Errorf("touch range %d: %v", abs[2], err)
			}
			last[i], highest[i] = int(abs[0]), int(abs[2])
		}
		return decodeTouch(f, last, highest, out, keys)
	}
	return fmt.Errorf("no touchscreen")
}

func decodeTouch(f io.Reader, last, highest [2]int, out chan<- Touch, keys chan<- int) error {
	const evSyn, evKey, evAbs, btnTouch, synReport = 0, 1, 3, 0x14a, 0
	var down, changed bool
	x, y := last[0]*panelW/(highest[0]+1), last[1]*panelH/(highest[1]+1) // on the panel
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
				down, changed = v != 0, true
			case kind == evKey && v == 1:
				keys <- int(code)
			case kind == evAbs && code == 0:
				x, changed = v*panelW/(highest[0]+1), true
			case kind == evAbs && code == 1:
				y, changed = v*panelH/(highest[1]+1), true
			case kind == evSyn && code == synReport && changed:
				t := Touch{Down: down}
				t.X, t.Y = eye(x, y)
				out <- t
				changed = false
			}
		}
	}
}

// The backlight. Its level is kept for the next start.
const levelFile, turnFile = "/etc/dash-brightness", "/etc/dash-turn"

type Backlight struct {
	dir     string // "": none
	highest int
}

func number(file string) (n int, err error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

func openBacklight() (b Backlight, brightness float64) {
	dirs, _ := filepath.Glob("/sys/class/backlight/*")
	if len(dirs) == 0 {
		log.Print("no backlight")
		return b, -1
	}
	highest, err := number(dirs[0] + "/max_brightness")
	if err != nil || highest <= lowestLevel {
		log.Print("backlight, highest level ", highest, ": ", err)
		return b, -1
	}
	b = Backlight{dirs[0], highest}
	if level, err := number(levelFile); err == nil {
		brightness = brightnessOf(level, highest)
		b.set(brightness)
	} else if level, err := number(b.dir + "/brightness"); err == nil {
		brightness = brightnessOf(level, highest)
	}
	return
}

func (b Backlight) set(brightness float64) {
	if err := os.WriteFile(b.dir+"/brightness", []byte(strconv.Itoa(levelOf(brightness, b.highest))), 0); err != nil {
		log.Print(err)
	}
}

// KeyLight is the light behind the keys below the screen, which can't be seen in the dark without it
type KeyLight struct {
	file string // "": none, as with a kernel older than build #30
	full string
	lit  bool
}

const keyLightWait = 10 * time.Second // after the last touch

func openKeyLight(dir string) *KeyLight {
	n, err := number(dir + "/max_brightness")
	if err != nil {
		log.Print("no light behind the keys: ", err)
		return &KeyLight{}
	}
	k := &KeyLight{file: dir + "/brightness", full: strconv.Itoa(n)}
	k.write("0") // the program before this one may have left it on
	return k
}

func (k *KeyLight) write(level string) {
	if k.file == "" {
		return
	}
	if err := os.WriteFile(k.file, []byte(level), 0); err != nil {
		log.Print("light behind the keys: ", err)
	}
}

// set is called all the time and writes only what changes
func (k *KeyLight) set(lit bool) {
	if lit == k.lit {
		return
	}
	if k.lit = lit; lit {
		k.write(k.full)
	} else {
		k.write("0")
	}
}

// blank switches the whole panel off and on, with its backlight. Takes about 0.3 s. Drawing goes on meanwhile.
func blank(off bool) error {
	n := "0"
	if off {
		n = "4"
	}
	return os.WriteFile("/sys/class/graphics/fb0/blank", []byte(n), 0)
}

var keeping sync.Mutex

// keep writes a setting so that a power cut leaves the old or the new one, never half of it
func keep(file string, what any) error {
	keeping.Lock()
	defer keeping.Unlock()
	f, err := os.Create(file + ".new")
	if err != nil {
		return err
	}
	fmt.Fprintln(f, what)
	err = f.Sync()
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(file+".new", file)
	}
	return err
}
