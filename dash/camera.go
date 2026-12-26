package main

import (
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The front camera. The camera interface (FIMC) scales and turns the live picture and writes it into the screen's memory
// by itself, so the processor has nothing to do with it. It has power only between start and stop.
//
// The kernel's structures are arrays of 32-bit words here, as a 32-bit ARM kernel lays them out: this runs on the tablet only.

const (
	sensorW, sensorH = 1280, 960 // 4:3, the chip's 1280x1024 without the edges above and below
	// cameraMount: degrees clockwise from the camera's picture to the panel's memory. How the chip is built in, so it never changes.
	cameraMount = 90

	cameraBuffers = 4 // FIMC stops with fewer than two waiting
	warmUp        = 6 // pictures to skip after switching over to the large ones

	v4lCapture = 9 // V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE
	v4lMmap    = 1
	v4lDmabuf  = 4
	bgr4       = 'B' | 'G'<<8 | 'R'<<16 | '4'<<24
	yu12       = 'Y' | 'U'<<8 | '1'<<16 | '2'<<24
)

type CameraNews struct {
	from  *session
	live  bool   // the picture is on the screen from now on
	shot  bool   // the large picture is taken, the live one is back
	saved string // a file was written
	err   error
	fatal bool // the camera is off after this error
}

// Camera is what the main loop holds. One session at a time.
type Camera struct {
	news chan CameraNews
	now  *session
	last *session // may still be switching off
}

type session struct {
	news   chan<- CameraNews
	view   image.Rectangle // on the panel
	shoot  chan string     // the file to write
	quit   chan struct{}
	still  chan struct{} // closed: nothing writes to the screen any more
	closed chan struct{} // closed: no power
}

func newCamera() *Camera { return &Camera{news: make(chan CameraNews, 16)} }

func (c *Camera) start(view image.Rectangle) {
	before := c.last
	s := &session{c.news, view, make(chan string, 1), make(chan struct{}), make(chan struct{}), make(chan struct{})}
	c.now, c.last = s, s
	go func() {
		defer close(s.closed)
		if before != nil {
			<-before.closed
		}
		if err := s.run(); err != nil {
			log.Print("camera: ", err)
			s.tell(CameraNews{err: err, fatal: true})
		}
	}()
}

// stop returns as soon as the screen can be drawn on; the power goes off right after that
func (c *Camera) stop() {
	if c.now != nil {
		close(c.now.quit)
		<-c.now.still
		c.now = nil
	}
}

// off waits until it has no power
func (c *Camera) off() {
	c.stop()
	if c.last != nil {
		<-c.last.closed
	}
}

func (s *session) tell(n CameraNews) {
	n.from = s
	select {
	case s.news <- n:
	default: // nobody has looked for a long time
		log.Print("camera news lost: ", n)
	}
}

func (s *session) over() bool {
	select {
	case <-s.quit:
		return true
	default:
		return false
	}
}

func (s *session) run() (err error) {
	still := false
	quiet := func() {
		if !still {
			still = true
			close(s.still)
		}
	}
	defer quiet()
	if s.over() {
		return nil
	}
	node, err := videoNode("fimc.0.capture")
	if err != nil {
		return err
	}
	fb, err := exportScreen()
	if err != nil {
		return fmt.Errorf("the screen's memory: %w", err)
	}
	defer syscall.Close(fb)
	fd, err := syscall.Open(node, syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0) // switches it on
	if err != nil {
		return fmt.Errorf("%s: %w", node, err)
	}
	defer syscall.Close(fd)
	v := &video{fd: fd}
	defer func() { // before Close: that takes 0.2 s
		if e := v.stop(); err == nil {
			err = e
		}
		quiet()
	}()
	if err := cameraFormat(); err != nil {
		return err
	}
	live := func() error { return v.startLive(fb, s.view) }
	if err := live(); err != nil {
		return err
	}
	told := false
	for !s.over() {
		select {
		case file := <-s.shoot:
			pic, err := v.photo()
			if err != nil {
				return err
			}
			if s.over() {
				return s.save(pic, file)
			}
			if err := live(); err != nil {
				return errors.Join(err, s.save(pic, file))
			}
			s.tell(CameraNews{shot: true})
			go func() {
				if err := s.save(pic, file); err != nil {
					log.Print(err)
					s.tell(CameraNews{err: err})
				}
			}()
		default:
		}
		i, err := v.next()
		if err != nil {
			return err
		}
		if err := v.queue(i); err != nil {
			return err
		}
		if !told {
			told = true
			s.tell(CameraNews{live: true})
		}
	}
	return nil
}

func (s *session) save(pic *image.YCbCr, file string) error {
	start := time.Now()
	if err := savePhoto(pic, file); err != nil {
		return err
	}
	log.Printf("picture %s, %dx%d, written in %d ms", file, pic.Rect.Dx(), pic.Rect.Dy(), time.Since(start).Milliseconds())
	s.tell(CameraNews{saved: file})
	return nil
}

// savePhoto: the file appears only when it is complete. Only root can read it.
func savePhoto(pic image.Image, file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = jpeg.Encode(f, pic, &jpeg.Options{Quality: 92})
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(file+".new", file)
	}
	if err != nil {
		os.Remove(file + ".new")
	}
	return err
}

// photoTurn: degrees clockwise from the camera's picture to what is upright for the eye
func photoTurn() int { return (cameraMount + 540 - turn) % 360 }

// videoNode finds a device by the name its driver gives it
func videoNode(name string) (string, error) {
	files, _ := filepath.Glob("/sys/class/video4linux/*/name")
	for _, f := range files {
		if b, _ := os.ReadFile(f); strings.HasPrefix(string(b), name) {
			return "/dev/" + filepath.Base(filepath.Dir(f)), nil
		}
	}
	return "", fmt.Errorf("no %s: this kernel has no camera, #38 or newer has", name)
}

// words are for a structure another one has the address of. Always on the heap, because Go may move what is on the stack:
// that's what noinline is for.
//
//go:noinline
func words(n int) []uint32 { return make([]uint32, n) }

// call is an ioctl on a structure of words
func call(fd int, req uintptr, arg []uint32) error {
	for {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(&arg[0])))
		runtime.KeepAlive(arg)
		if e == 0 {
			return nil
		} else if e != syscall.EINTR {
			return e
		}
	}
}

// exportScreen gives the screen's memory as a buffer other devices can write to
func exportScreen() (int, error) {
	card, err := syscall.Open("/dev/dri/card0", syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	defer syscall.Close(card) // while it is open, switching the screen off by /sys fails
	ids, res := words(8), make([]uint32, 16)
	res[2], res[9] = uint32(uintptr(unsafe.Pointer(&ids[0]))), uint32(len(ids)) // crtc_id_ptr, count_crtcs
	err = call(card, 0xc04064a0, res)                                           // GETRESOURCES
	runtime.KeepAlive(ids)
	if err != nil {
		return -1, fmt.Errorf("display: %w", err)
	}
	for _, id := range ids[:min(res[9], 8)] {
		crtc := make([]uint32, 26)
		crtc[3] = id
		if err := call(card, 0xc06864a1, crtc); err != nil || crtc[4] == 0 { // GETCRTC
			continue
		}
		buf := make([]uint32, 7)
		buf[0] = crtc[4]
		if err := call(card, 0xc01c64ad, buf); err != nil { // GETFB
			return -1, fmt.Errorf("its buffer: %w", err)
		}
		if buf[1] != panelW || buf[2] != panelH || buf[3] != panelW*4 {
			return -1, fmt.Errorf("it is %dx%d with %d bytes a line", buf[1], buf[2], buf[3])
		}
		prime := []uint32{buf[6], syscall.O_CLOEXEC, 0}
		if err := call(card, 0xc00c642d, prime); err != nil { // PRIME_HANDLE_TO_FD
			return -1, fmt.Errorf("sharing it: %w", err)
		}
		return int(int32(prime[2])), nil
	}
	return -1, errors.New("nothing is shown on it")
}

// cameraFormat sets what the chip sends and FIMC takes; both have to say the same. The driver wants it done by hand on each part.
func cameraFormat() error {
	const yuyv8, jpegColors, crop = 0x2008, 7, 0
	set := func(name string, do func(fd int) error) error {
		node, err := videoNode(name)
		if err != nil {
			return err
		}
		fd, err := syscall.Open(node, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		defer syscall.Close(fd)
		if err := do(fd); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	format := func(fd, pad int) error {
		f := make([]uint32, 22)
		f[0], f[1], f[2], f[3], f[4], f[5], f[6] = 1, uint32(pad), sensorW, sensorH, yuyv8, 1, jpegColors
		if err := call(fd, 0xc0585605, f); err != nil { // SUBDEV_S_FMT
			return fmt.Errorf("format: %w", err)
		}
		if f[2] != sensorW || f[3] != sensorH || f[4] != yuyv8 {
			return fmt.Errorf("format: it wants %dx%d, %x", f[2], f[3], f[4])
		}
		return nil
	}
	err := set("s5k6aa", func(fd int) error {
		if err := format(fd, 0); err != nil {
			return err
		}
		c := make([]uint32, 16)
		c[0], c[2], c[5], c[6], c[7] = 1, crop, 32, sensorW, sensorH
		if err := call(fd, 0xc040563e, c); err != nil { // SUBDEV_S_SELECTION
			return fmt.Errorf("crop: %w", err)
		}
		i := make([]uint32, 12)
		i[1], i[2] = 1, 15
		if err := call(fd, 0xc0305616, i); err != nil { // SUBDEV_S_FRAME_INTERVAL
			return fmt.Errorf("pictures per second: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return set("FIMC.0", func(fd int) error {
		if err := format(fd, 0); err != nil {
			return err
		}
		return format(fd, 2)
	})
}

// video is FIMC's side that writes pictures into memory
type video struct {
	fd      int
	buffers int
	memory  uint32 // whose buffers
	fb      int
	sizes   []uint32 // of each buffer
	maps    [][]byte
	running bool
}

// setUp: the output's size and format, and which way it is turned and mirrored
func (v *video) setUp(w, h, format, degrees int, across, down bool) error {
	flag := map[bool]uint32{true: 1}
	for _, c := range [][2]uint32{{0x980922, uint32(degrees)}, {0x980914, flag[across]}, {0x980915, flag[down]}} { // ROTATE, HFLIP, VFLIP
		if err := call(v.fd, 0xc008561c, []uint32{c[0], c[1]}); err != nil { // S_CTRL
			return fmt.Errorf("turning, %x: %w", c[0], err)
		}
	}
	f := make([]uint32, 51)
	f[0], f[1], f[2], f[3], f[4], f[5] = v4lCapture, uint32(w), uint32(h), uint32(format), 1, 7
	f[46] = 1                                         // planes
	if err := call(v.fd, 0xc0cc5605, f); err != nil { // S_FMT
		return fmt.Errorf("output: %w", err)
	}
	if f[1] != uint32(w) || f[2] != uint32(h) || f[3] != uint32(format) {
		return fmt.Errorf("output: it wants %dx%d, %x", f[1], f[2], f[3])
	}
	return nil
}

func (v *video) request(n int, memory uint32) error {
	r := []uint32{uint32(n), v4lCapture, memory, 0, 0}
	if err := call(v.fd, 0xc0145608, r); err != nil { // REQBUFS
		return fmt.Errorf("buffers: %w", err)
	}
	v.buffers, v.memory = int(r[0]), memory
	return nil
}

// buffer calls QUERYBUF, QBUF or DQBUF, on both structures it needs
func (v *video) buffer(req uintptr, i int, length, m uint32) (b, plane []uint32, err error) {
	b, plane = make([]uint32, 20), words(15)
	b[0], b[1], b[15], b[16], b[17] = uint32(i), v4lCapture, v.memory, uint32(uintptr(unsafe.Pointer(&plane[0]))), 1
	plane[1], plane[2] = length, m
	err = call(v.fd, req, b)
	runtime.KeepAlive(plane)
	return
}

func (v *video) queue(i int) error {
	var length, m uint32
	if v.memory == v4lDmabuf {
		length, m = panelW*panelH*4, uint32(v.fb)
	}
	if _, _, err := v.buffer(0xc050560f, i, length, m); err != nil {
		return fmt.Errorf("giving a buffer: %w", err)
	}
	return nil
}

func (v *video) begin() error {
	for i := range v.buffers {
		if err := v.queue(i); err != nil {
			return err
		}
	}
	v.running = true
	if err := call(v.fd, 0x40045612, []uint32{v4lCapture}); err != nil { // STREAMON
		return fmt.Errorf("starting: %w", err)
	}
	return nil
}

// next waits for a picture and returns its buffer
func (v *video) next() (int, error) {
	p := struct {
		fd              int32
		events, revents int16
	}{int32(v.fd), 1, 0}
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		p.revents = 0
		n, _, e := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&p)), 1, 500)
		if e != 0 && e != syscall.EINTR {
			return 0, e
		}
		if e != 0 || n == 0 {
			continue
		}
		b, _, err := v.buffer(0xc0505611, 0, 0, 0)
		if err == syscall.EAGAIN {
			continue
		} else if err != nil {
			return 0, fmt.Errorf("taking a picture: %w", err)
		}
		return int(b[0]), nil
	}
	return 0, errors.New("no picture for 3 seconds")
}

func (v *video) stop() error {
	if v.running {
		v.running = false
		if err := call(v.fd, 0x40045613, []uint32{v4lCapture}); err != nil { // STREAMOFF
			return fmt.Errorf("stopping: %w", err)
		}
	}
	for _, m := range v.maps {
		syscall.Munmap(m)
	}
	v.maps = nil
	if v.buffers == 0 {
		return nil
	}
	return v.request(0, v.memory)
}

// startLive: the output is as large as the panel, the picture goes into a part of it. All buffers are the same memory.
func (v *video) startLive(fb int, view image.Rectangle) error {
	if err := v.stop(); err != nil {
		return err
	}
	// Like in a mirror. FIMC turns first, clockwise, then it mirrors: left and right for the eye are the memory's rows if it is held wide, its columns if tall
	if err := v.setUp(panelW, panelH, bgr4, cameraMount, alongMemory, !alongMemory); err != nil {
		return err
	}
	s := make([]uint32, 16)
	s[0], s[1] = 1, 0x100 // compose
	s[3], s[4], s[5], s[6] = uint32(view.Min.X), uint32(view.Min.Y), uint32(view.Dx()), uint32(view.Dy())
	if err := call(v.fd, 0xc040565f, s); err != nil { // S_SELECTION
		return fmt.Errorf("place on the screen: %w", err)
	}
	if got := image.Rect(int(s[3]), int(s[4]), int(s[3]+s[5]), int(s[4]+s[6])); got != view {
		return fmt.Errorf("place on the screen: it wants %v, not %v", got, view)
	}
	v.fb = fb
	if err := v.request(cameraBuffers, v4lDmabuf); err != nil {
		return err
	}
	return v.begin()
}

// photo takes one in full size, upright and not mirrored. The live picture has stopped then.
func (v *video) photo() (*image.YCbCr, error) {
	if err := v.stop(); err != nil {
		return nil, err
	}
	w, h := sensorW, sensorH
	if photoTurn()%180 != 0 {
		w, h = h, w
	}
	if err := v.setUp(w, h, yu12, photoTurn(), false, false); err != nil {
		return nil, err
	}
	if err := v.request(cameraBuffers, v4lMmap); err != nil {
		return nil, err
	}
	for i := range v.buffers {
		_, p, err := v.buffer(0xc0505609, i, 0, 0) // QUERYBUF
		if err != nil {
			return nil, err
		}
		m, err := syscall.Mmap(v.fd, int64(p[2]), int(p[1]), syscall.PROT_READ, syscall.MAP_SHARED)
		if err != nil {
			return nil, fmt.Errorf("buffer %d: %w", i, err)
		}
		v.maps = append(v.maps, m)
	}
	if err := v.begin(); err != nil {
		return nil, err
	}
	for n := 0; ; n++ {
		i, err := v.next()
		if err != nil {
			return nil, err
		}
		if n < warmUp {
			if err := v.queue(i); err != nil {
				return nil, err
			}
			continue
		}
		pic := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
		if len(v.maps[i]) < w*h*3/2 {
			return nil, fmt.Errorf("a picture of %d bytes", len(v.maps[i]))
		}
		copy(pic.Y, v.maps[i])
		copy(pic.Cb, v.maps[i][w*h:])
		copy(pic.Cr, v.maps[i][w*h*5/4:])
		return pic, v.stop()
	}
}
