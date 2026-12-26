// The home dashboard on the tablet's screen, without X and a browser. Draws Grafana's panels itself.
//
//	dash [-url http://host:port/d/UID/...]        on the tablet, until stopped
//	dash [-url ...] -png DIR                      anywhere: the pages as pictures, and their values
package main

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func main() {
	address := flag.String("url", "http://192.168.0.139:34897/d/desk/home", "the dashboard's page in Grafana")
	degrees := flag.Int("turn", 0, "turn the picture clockwise: 0, 90, 180 or 270 degrees. 0 is wide, dock connector on the right; 270 tall, dock connector down")
	dir := flag.String("png", "", "write the pages into this folder and stop")
	flag.Parse()
	if err := setTurn(*degrees); err != nil {
		log.Fatal(err)
	}
	u, err := url.Parse(*address)
	if err != nil {
		log.Fatal(err)
	}
	part := strings.Split(u.Path, "/")
	if len(part) < 3 || part[1] != "d" {
		log.Fatal("not a dashboard's address (http://host/d/UID/name): ", *address)
	}
	g := &Grafana{URL: u.Scheme + "://" + u.Host, UID: part[2]}
	if *dir != "" {
		if err := pictures(g, *dir); err != nil {
			log.Fatal(err)
		}
		return
	}
	run(g)
}

func pictures(g *Grafana, dir string) error {
	d, err := g.Fetch()
	if err != nil {
		return err
	}
	for i, pg := range pages {
		body, head := NewPainter(W, bodyH), NewPainter(W, headH)
		drawPage(body, i, d, func() {})
		drawHeader(head, Header{Now: d.Now, Page: i, Status: d.span()})
		all := image.NewRGBA(image.Rect(0, 0, W, H))
		draw.Draw(all, head.Bounds(), head, image.Point{}, draw.Src)
		draw.Draw(all, image.Rect(0, headH, W, H), body, image.Point{}, draw.Src)
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%d-%s.png", i+1, pg.title)))
		if err != nil {
			return err
		}
		if err := png.Encode(f, all); err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		for _, pl := range pg.panels {
			if p := d.Panels[pl.panel]; p != nil {
				for _, s := range p.Series {
					n, unit, c := p.text(s.Last())
					fmt.Println(pl.panel, s.Ref, s.Labels["level"], n, unit, c, len(s.V))
				}
			}
		}
	}
	fmt.Println("markers", len(d.Markers), "unplaced", unplaced(d))
	return nil
}

// News from the fetching side
type News struct {
	pics [][]uint32 // nil: no answer this time
	now  time.Time
	span string
}

func run(g *Grafana) {
	fb, stride, err := openScreen()
	if err != nil {
		log.Fatal(err)
	}
	restore := takeConsole()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)

	touch := make(chan Touch, 64)
	go func() { log.Print("touch: ", readTouch(touch)) }()
	news, spare := make(chan News), make(chan [][]uint32, 2)
	var moving atomic.Bool // a finger is on the screen: don't take the CPU
	for range 2 {
		pics := make([][]uint32, len(pages))
		for i := range pics {
			pics[i] = make([]uint32, W*bodyH)
		}
		spare <- pics
	}
	go fetch(g, news, spare, &moving)

	// One core: the thread that moves the picture goes first when data is being read or drawn meanwhile
	runtime.GOMAXPROCS(2)
	runtime.LockOSThread()
	if err := syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), -10); err != nil {
		log.Print("priority: ", err)
	}

	head := NewPainter(W, headH)
	turned := make([]uint32, W*headH)
	var shown Header
	header := func(h Header) {
		drawHeader(head, h)
		head.turned(turned)
		copyHeader(fb, stride, turned)
		shown = h
	}
	clear(fb)

	var (
		pics      [][]uint32
		span      string
		pos       float64 // left edge of what is shown, in pixels from the first page's
		clock     time.Time
		clockAt   time.Time // when clock was right, by the tablet's own running time
		good      time.Time // last answer, by clock
		down      bool
		fromX     int
		fromPos   float64
		speed     float64 // pixels per second
		lastX     int
		lastTouch time.Time
		slideFrom float64
		slideTo   float64
		slideAt   time.Time
		sliding   bool
	)
	now := func() time.Time {
		if clockAt.IsZero() {
			return time.Time{}
		}
		return clock.Add(time.Since(clockAt))
	}
	show := func() {
		if pics != nil {
			copyStrip(fb, stride, pics, int(math.Round(pos)))
		}
	}
	refreshHeader := func() {
		h := Header{Now: now().Truncate(time.Minute), Page: int(math.Round(pos / float64(W))), Status: span}
		if pics == nil {
			h.Status = "Waiting for Grafana"
		} else if now().Sub(good) > 150*time.Second {
			h.Status, h.Bad = "No answer since "+good.Format("15:04"), true
		}
		if h != shown {
			header(h)
		}
	}
	w := float64(W)
	const slideTime = 220 * time.Millisecond
	tick := time.NewTicker(time.Second)
	refreshHeader()
	for {
		var frame <-chan time.Time
		if sliding {
			frame = time.After(4 * time.Millisecond)
		}
		select {
		case <-stop:
			restore()
			return
		case <-tick.C:
		case n := <-news:
			if n.pics != nil {
				if pics == nil {
					b, _ := os.ReadFile("/proc/uptime")
					log.Print("first complete picture, seconds since the kernel started: ", strings.Fields(string(b) + " ?")[0])
				} else {
					spare <- pics
				}
				pics, clock, clockAt, good, span = n.pics, n.now, time.Now(), n.now, n.span
				show()
			}
		case t := <-touch:
			for down && t.Down && len(touch) > 0 { // only the newest place counts
				t = <-touch
			}
			at := time.Now()
			switch {
			case t.Down && !down:
				down, sliding, fromX, fromPos, lastX, lastTouch, speed = true, false, t.X, pos, t.X, at, 0
			case t.Down:
				if dt := at.Sub(lastTouch).Seconds(); dt > 0 && t.X != lastX {
					speed = .6*speed + .4*float64(lastX-t.X)/dt
					lastX, lastTouch = t.X, at
				}
				pos = max(0, min(fromPos+float64(fromX-t.X), float64((len(pages)-1)*W)))
				show()
			case down:
				down = false
				if at.Sub(lastTouch) > 100*time.Millisecond {
					speed = 0
				}
				page := math.Round(fromPos / w)
				if moved := pos - fromPos; moved > w/3 || moved > 20 && speed > 300 {
					page++
				} else if moved < -w/3 || moved < -20 && speed < -300 {
					page--
				}
				page = max(0, min(page, float64(len(pages)-1)))
				slideFrom, slideTo, slideAt, sliding = pos, page*w, at, true
			}
			moving.Store(down || sliding)
		case <-frame:
			k := min(1, float64(time.Since(slideAt))/float64(slideTime))
			pos = slideFrom + (slideTo-slideFrom)*(1-(1-k)*(1-k)*(1-k))
			show()
			if k == 1 {
				sliding = false
				moving.Store(false)
			}
		}
		if !down && !sliding {
			refreshHeader()
		}
	}
}

func fetch(g *Grafana, news chan<- News, spare <-chan [][]uint32, moving *atomic.Bool) {
	body := NewPainter(W, bodyH)
	wait := func() {
		for moving.Load() {
			time.Sleep(20 * time.Millisecond)
		}
	}
	var said, missing string
	for {
		start := time.Now()
		d, err := g.Fetch()
		if err != nil {
			if err.Error() != said { // the same one every few seconds would fill the log
				log.Print(err)
				said = err.Error()
			}
			news <- News{}
			time.Sleep(3 * time.Second)
			continue
		}
		if said != "" {
			log.Print("Grafana answers again")
			said = ""
		}
		if m := strings.Join(unplaced(d), ", "); m != missing {
			log.Print("on the dashboard but on no page here: ", m)
			missing = m
		}
		got := time.Now()
		pics := <-spare
		for i := range pages {
			drawPage(body, i, d, wait)
			body.turned(pics[i])
		}
		wait()
		news <- News{pics, d.Now.Add(time.Since(got)), d.span()}
		time.Sleep(max(d.Refresh-time.Since(start), 5*time.Second))
	}
}
