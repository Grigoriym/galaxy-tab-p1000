// The home dashboard on the tablet's screen, without X and a browser. Draws Grafana's panels itself.
//
//	dash [-url http://host:port/d/UID/...]        on the tablet, until stopped
//	dash [-url ...] -png DIR                      anywhere: the pages as pictures, and their values
package main

import (
	"cmp"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func main() {
	address := flag.String("url", "http://192.168.0.139:34897/d/desk/home", "the dashboard's page in Grafana")
	degrees := flag.Int("turn", -1, "turn the picture clockwise: 0, 90, 180 or 270 degrees, else what "+turnFile+" says, else 0. 0 is wide, dock connector on the right; 270 tall, dock connector down")
	first := flag.Int("screen", screenDashboard, "begin with this screen, by its number in screens.go")
	page := flag.Int("page", 0, "and with this page of it")
	dir := flag.String("png", "", "write the pages into this folder and stop")
	flag.Parse()
	if *degrees >= 0 {
		if err := setTurn(*degrees); err != nil {
			log.Fatal(err)
		}
	} else if n, err := number(turnFile); err == nil {
		if err := setTurn(n); err != nil { // a wrong file must not keep the screen dark
			log.Print(turnFile, ": ", err)
		}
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
	if *first < 0 || *first >= screenCount || *first == screenCamera {
		*first = screenDashboard
	}
	run(g, *address, *first, max(0, min(*page, len(swiped(*first))-1)))
}

func pictures(g *Grafana, dir string) error {
	d, err := g.Fetch()
	if err != nil {
		return err
	}
	body := NewPainter(W, bodyH)
	save := func(name string, h Header) error {
		head := NewPainter(W, headH)
		drawHeader(head, h)
		all := image.NewRGBA(image.Rect(0, 0, W, H))
		draw.Draw(all, head.Bounds(), head, image.Point{}, draw.Src)
		draw.Draw(all, image.Rect(0, headH, W, H), body, image.Point{}, draw.Src)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			return err
		}
		if err := png.Encode(f, all); err != nil {
			return err
		}
		return f.Close()
	}
	drawHome(body, -1)
	if err := save("home", Header{Now: d.Now, Screen: screenHome}); err != nil {
		return err
	}
	drawSettings(body, Settings{.56, true, true, true, true, Night{true, 23 * 60, 7 * 60}, 1, usualIdle, false, WifiView{read: true, connected: true}}, -1)
	if err := save("settings", Header{Now: d.Now, Screen: screenSettings}); err != nil {
		return err
	}
	wifi := exampleWifi()
	for _, name := range []string{"wifi", "wifi-one", "wifi-password"} {
		switch name {
		case "wifi-one":
			wifi.tapped(wifiButton{do: doNetwork})
		case "wifi-password":
			wifi.toList()
			wifi.tapped(wifiButton{do: doNetwork, what: 3})
			wifi.typed = "example"
		}
		drawWifiScreen(body, wifi, -1)
		if err := save(name, Header{Now: d.Now, Screen: screenWifi}); err != nil {
			return err
		}
	}
	drawTouch(body, -1)
	last := Touch{X: W / 4, Y: H / 2}
	for i := range 30 {
		at := Touch{X: W/4 + i*W/60, Y: H/2 + int(90*math.Sin(float64(i)/4))}
		stroke(body, last, at)
		last = at
	}
	drawPlace(body, &last, -1)
	if err := save("touch", Header{Now: d.Now, Screen: screenTouch}); err != nil {
		return err
	}
	drawCamera(body, CameraView{message: "Saved", count: 12, free: 300 << 20}, -1)
	if err := save("camera", Header{Now: d.Now, Screen: screenCamera}); err != nil {
		return err
	}
	drawRemoteWaits(body, remoteWaiting)
	if err := save("remote", Header{Now: d.Now, Screen: screenRemote}); err != nil {
		return err
	}
	drawPiano(body, nil, examplePiano())
	if err := save("piano", Header{Now: d.Now, Screen: screenRemote}); err != nil {
		return err
	}
	drawPianoDebug(body, exampleLink(d.Now), examplePiano(), "", d.Now)
	if err := save("piano-debug", Header{Now: d.Now, Screen: screenRemote, Page: remoteDebug}); err != nil {
		return err
	}
	for i, title := range systemPages {
		drawSystem(body, i, exampleSystem(), func() {})
		if err := save("system-"+title, Header{Now: d.Now, Screen: screenSystem, Page: i}); err != nil {
			return err
		}
	}
	for i, pg := range pages {
		drawPage(body, i, d, func() {})
		if err := save(fmt.Sprintf("%d-%s", i+1, pg.title), Header{Now: d.Now, Screen: screenDashboard, Page: i, Status: d.span()}); err != nil {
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
	read time.Time // when Grafana answered
	span string
}

func run(g *Grafana, address string, first, page int) {
	fb, stride, err := openScreen()
	if err != nil {
		log.Fatal(err)
	}
	restore := takeConsole()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)

	touch := make(chan Touch, 64)
	keys := make(chan int, 8)
	go func() { log.Print("touch: ", readTouch(touch, keys)) }()
	news, spare := make(chan News), make(chan [][]uint32, 2)
	var moving atomic.Bool // a finger is on the screen: don't take the CPU
	for range 2 {
		pics := make([][]uint32, len(pages))
		for i := range pics {
			pics[i] = make([]uint32, W*bodyH)
		}
		spare <- pics
	}
	var fetched atomic.Pointer[Fetched]
	var answer atomic.Pointer[Answer] // the latest one, Age is not set
	var answered atomic.Int64         // when, by time.Since(began)
	began := time.Now()
	go fetch(g, news, spare, &moving, &fetched, func(d *Data, at time.Time) {
		answered.Store(int64(at.Sub(began)))
		answer.Store(&Answer{Data: d})
	})

	systemNews, systemSpare := make(chan [][]uint32), make(chan [][]uint32, 2)
	var systemOpen atomic.Bool
	opened := make(chan struct{}, 1)
	for range 2 {
		pics := make([][]uint32, len(systemPages))
		for i := range pics {
			pics[i] = make([]uint32, W*bodyH)
		}
		systemSpare <- pics
	}
	go watch(&Monitor{started: time.Now(), fetchState: &fetched}, systemNews, systemSpare, &systemOpen, &moving, opened)

	remoteNews := make(chan RemoteNews)
	wifiCommands, wifiNews := make(chan WifiCommand, 1), make(chan WifiView)
	var wifiOpen, wifiScanning atomic.Bool
	wifiOpened := make(chan struct{}, 1)
	go newWifi().serve(wifiCommands, wifiNews, &wifiOpen, &wifiScanning, wifiOpened)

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
	body, bodyPic := NewPainter(W, bodyH), make([]uint32, W*bodyH) // of the screens besides the dashboard
	// The program before this one may have ended in the dark
	if err := blank(false); err != nil {
		log.Print("screen on: ", err)
	}
	light, brightness := openBacklight()
	keyLight := openKeyLight("/sys/class/leds/button-backlight")
	night, err := readNight(nightFile)
	if err != nil {
		log.Print(nightFile, ": ", err)
	}
	idle, err := readIdle(idleFile)
	if err != nil {
		log.Print(idleFile, ": ", err)
	}
	auto, err := readAuto(autoFile)
	if err != nil {
		log.Print(autoFile, ": ", err)
	}
	sensor := findSensor("")
	if sensor == "" || brightness < 0 {
		auto.on = false
	}
	var sensing atomic.Bool
	sensing.Store(auto.on)
	lux := make(chan float64)
	if sensor != "" {
		go sense(sensor, &sensing, lux)
	}
	motionSensor := findMotion("")
	turning := motionSensor != "" && readSwitch(turnAutoFile)
	var feeling atomic.Bool
	feeling.Store(turning)
	gravity := make(chan Gravity)
	if motionSensor != "" {
		go feel(motionSensor, &feeling, gravity)
	}

	var (
		screen     = screenDashboard
		motion     Motion
		pics       [][]uint32 // the dashboard's pages
		system     [][]uint32 // the System screen's
		span       string
		pos        float64              // left edge of what is shown, in pixels from the first page's
		left       [screenCount]float64 // pos of the screens that aren't shown
		clock      time.Time
		clockAt    time.Time // when clock was right, by the tablet's own running time
		good       time.Time // last answer, by clock
		down       bool
		moved      bool // since the finger came down, too far for a tap
		from       Touch
		pressed    = -1 // the tile or button under the finger
		dragging   bool // the brightness
		room       Room
		want       = brightness // automatic: where the brightness is going
		steppedAt  time.Time    // zero: it is there
		drawing    bool         // on the Touch screen
		drawn      Touch
		fromPos    float64
		speed      float64 // pixels per second
		lastX      int
		lastTouch  time.Time
		slideFrom  float64
		slideTo    float64
		slideAt    time.Time
		sliding    bool
		sure       = -1 // the button that waits for a second tap
		sureAt     time.Time
		cable      bool // in the dock connector. Only looked at while "Switch off" waits
		dark       bool // the panel is off
		waking     bool // the finger that woke it is still down
		used       = time.Now()
		leaving    bool // the tablet stops
		camera     = newCamera()
		view       CameraView
		wifi       WifiScreen
		wifiLater  *WifiView // came while a finger was on the list
		remote     *Remote
		remotePic  *RemotePic // nil: nobody is sending one
		piano      *Piano     // what is on the Remote screen, nil: no piano
		remoteSays string     // instead of both
		reaching   bool       // the finger is on the sender's picture
		link       = newLink()
		pianoDrawn *Piano // in body
		debugBody  = NewPainter(W, bodyH)
		debugPic   = make([]uint32, W*bodyH)
		remotePics = [][]uint32{bodyPic, debugPic}
	)
	now := func() time.Time {
		if clockAt.IsZero() {
			return time.Time{}
		}
		return clock.Add(time.Since(clockAt))
	}
	show := func() {
		switch {
		case leaving:
			return
		case screen == screenHome:
			drawHome(body, pressed)
		case screen == screenSettings:
			drawSettings(body, Settings{brightness, auto.on, sensor != "", turning, motionSensor != "", night, sure, idle, cable, wifi.WifiView}, pressed)
		case screen == screenWifi:
			drawWifiScreen(body, &wifi, pressed)
		case screen == screenTouch:
			drawTouch(body, pressed)
		case screen == screenRemote:
			copyStrip(fb, stride, remotePics, int(math.Round(pos)))
			return
		case screen == screenCamera:
			drawCamera(body, view, pressed)
			if view.live {
				body.turned(bodyPic)
				copyAround(fb, stride, bodyPic, livePanel())
				return
			}
		case screen == screenSystem && system != nil:
			copyStrip(fb, stride, system, int(math.Round(pos)))
			return
		case screen == screenDashboard && pics != nil:
			copyStrip(fb, stride, pics, int(math.Round(pos)))
			return
		default: // the header says what it waits for
			body.rect(body.Bounds(), background)
		}
		body.turned(bodyPic)
		copyStrip(fb, stride, [][]uint32{bodyPic}, 0)
	}
	remotePage := func() int { return int(math.Round(pos / float64(W))) }
	still := func() bool { return !sliding && pos == float64(remotePage()*W) }
	canSwipe := func() bool { return swiped(screen) != nil && !(screen == screenRemote && remotePic != nil) }
	// paintRemote brings a page of the Remote screen up to date, not yet on the screen. Returns the places it changed.
	paintRemote := func(page int) []image.Rectangle {
		switch {
		case page == remoteDebug:
			drawPianoDebug(debugBody, link, piano, remoteSays, time.Now())
			debugBody.turned(debugPic)
		case remotePic != nil: // drawn as it comes
			return nil
		case piano == nil:
			pianoDrawn = nil
			drawRemoteWaits(body, cmp.Or(remoteSays, remoteWaiting))
			body.turned(bodyPic)
		default:
			changed := drawPiano(body, pianoDrawn, piano)
			for _, r := range changed {
				body.turnedPart(bodyPic, r)
			}
			pianoDrawn = piano
			return changed
		}
		return []image.Rectangle{body.Bounds()}
	}
	updateRemote := func() {
		if still() { // else when it is again
			for _, r := range paintRemote(remotePage()) {
				copyPart(fb, stride, remotePics[remotePage()], r)
			}
		}
	}
	press := func(i int) {
		if i == pressed {
			return
		}
		was := pressed
		pressed = i
		if screen != screenWifi {
			show()
			return
		}
		// only these two, to keep up with someone typing
		bs := wifi.buttons()
		for _, n := range []int{was, i} {
			if n >= 0 && n < len(bs) {
				drawWifiButton(body, &wifi, bs[n], n == i)
				body.turnedPart(bodyPic, bs[n].r)
			}
		}
		copyStrip(fb, stride, [][]uint32{bodyPic}, 0)
	}
	setLight := func(b float64) {
		if b == brightness {
			return
		}
		if levelOf(b, light.highest) != levelOf(brightness, light.highest) {
			light.set(b)
		}
		if brightness = b; screen == screenSettings && !leaving {
			// only this card, to keep up with the finger
			drawBrightness(body, Settings{brightness: b, auto: auto.on, sensor: sensor != ""}, pressed == len(settingsButtons())-1)
			body.turnedPart(bodyPic, brightnessCard)
			copyStrip(fb, stride, [][]uint32{bodyPic}, 0)
		}
	}
	sketch := func(path []Touch) {
		for _, t := range path {
			body.turnedPart(bodyPic, stroke(body, drawn, t))
			drawn = t
		}
		body.turnedPart(bodyPic, drawPlace(body, &drawn, -1))
		copyStrip(fb, stride, [][]uint32{bodyPic}, 0)
	}
	drop := func() { // the slider is let go
		if dragging {
			dragging = false
			want = brightness
			if auto.on && room.known {
				auto.curve = auto.curve.taught(room.lux, brightness)
			}
			level, a := levelOf(brightness, light.highest), auto
			go func() { // the card can take a while
				if err := keep(levelFile, level); err != nil {
					log.Print(err)
				}
				if a.on {
					if err := keep(autoFile, a); err != nil {
						log.Print(err)
					}
				}
			}()
		}
	}
	wifiSeen := func(s int, lit bool) {
		wifiScanning.Store(lit && s == screenWifi)
		wifiOpen.Store(lit && (s == screenWifi || s == screenSettings))
		if wifiOpen.Load() {
			select {
			case wifiOpened <- struct{}{}:
			default:
			}
		}
	}
	tapWifi := func(i int) {
		pressed = -1
		bs := wifi.buttons()
		if i >= len(bs) {
			show()
			return
		}
		b, keys, line := bs[i], wifi.keys, ""
		line, _ = wifi.line()
		if c := wifi.tapped(b); c != nil {
			wifiCommands <- *c // there is room: only one at a time
		}
		if now, _ := wifi.line(); wifi.part == wifiType && (b.do == doKey || b.do == doDelete) && wifi.keys == keys && now == line {
			drawWifiButton(body, &wifi, b, false)
			body.turnedPart(bodyPic, b.r)
			drawField(body, &wifi)
			body.turnedPart(bodyPic, fieldPlace())
			copyStrip(fb, stride, [][]uint32{bodyPic}, 0)
			return
		}
		show()
	}
	open := func(s int) {
		drop()
		if screen == screenCamera {
			camera.stop() // before anything else is drawn
		}
		if s == screenCamera {
			view = CameraView{}
			view.count, view.free = photosIn(photoDir)
			camera.start(livePanel())
		}
		remote.stop()
		link.closed()
		remote, remotePic, piano, pianoDrawn, remoteSays, reaching = nil, nil, nil, nil, "", false
		if s == screenRemote {
			var err error
			if remote, err = startRemote(fmt.Sprint(":", remotePort), remoteNews); err != nil {
				remoteSays = err.Error()
			}
		}
		drawing, sure = false, -1
		wifi.toList()
		wifiSeen(s, true)
		left[screen] = math.Round(pos/float64(W)) * float64(W)
		screen, pos, pressed, sliding = s, left[s], -1, false
		if s == screenRemote {
			paintRemote(remotePage())
		}
		if systemOpen.Store(s == screenSystem); s == screenSystem {
			select {
			case opened <- struct{}{}:
			default:
			}
		}
		show()
	}
	refreshHeader := func() {
		h := Header{Now: now().Truncate(time.Minute), Screen: screen, Page: int(math.Round(pos / float64(W))), Status: span}
		if pics == nil {
			h.Status = "Waiting for Grafana"
		} else if now().Sub(good) > 150*time.Second {
			h.Status, h.Bad = "No answer since "+good.Format("15:04"), true
		}
		if screen != screenDashboard {
			if swiped(screen) == nil {
				h.Page = 0
			}
			if !h.Bad {
				h.Status = ""
			}
		}
		if h != shown {
			header(h)
		}
	}
	shoot := func() {
		pressed = -1
		if view.live && !view.busy {
			if view.free >= 0 && view.free < leaveFree {
				view.message, view.bad = "The card is full", true
			} else {
				t := now()
				if t.IsZero() {
					t = time.Now()
				}
				view.busy, view.message, view.bad = true, "Hold still", false
				camera.now.shoot <- photoName(t)
			}
		}
		show()
	}
	// turnTo keeps the new direction and starts the program again, where it was: every picture gets another shape.
	// Returns only if that failed.
	turnTo := func(degrees int) {
		if wifi.busy() { // a network half joined would stay like that
			return
		}
		if err := keep(turnFile, degrees); err != nil {
			log.Print(err)
			return
		}
		if auto.on { // as bright as now, not as the slider was left
			if err := keep(levelFile, levelOf(brightness, light.highest)); err != nil {
				log.Print(err)
			}
		}
		if a := answer.Load(); a != nil {
			if err := (Answer{a.Data, time.Since(began) - time.Duration(answered.Load())}).write(answerFile); err != nil {
				log.Print(err)
			}
		}
		self, err := os.Executable()
		if err != nil {
			log.Print(err)
			return
		}
		// The new one gets this thread's priority, for all its threads
		syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), 0)
		log.Print("turning to ", degrees)
		log.Print(syscall.Exec(self, []string{self, "-url", address, "-screen", strconv.Itoa(screen),
			"-page", strconv.Itoa(int(math.Round(pos / float64(W))))}, os.Environ()))
	}
	turnBySelf := func(on bool) {
		turning, motion = on, Motion{}
		feeling.Store(on)
		if err := keep(turnAutoFile, onOrOff(on)); err != nil {
			log.Print(err)
		}
	}
	settle := func(i int) { // a button of the settings was tapped
		pressed = -1
		t, n, o, q, wi, ta, a := inCard(i)
		if wi {
			open(screenWifi)
			return
		}
		if o == switchOff {
			cable = cableIn("")
		}
		if o >= 0 && o == sure && !(o == switchOff && cable) {
			leaving, sure = true, -1
			log.Print(powerButton[o].now)
			drawLeaving(body, powerButton[o].now)
			body.turned(bodyPic)
			copyStrip(fb, stride, [][]uint32{bodyPic}, 0)
			if out, err := exec.Command(powerButton[o].command).CombinedOutput(); err != nil {
				log.Print(powerButton[o].command, ": ", err, " ", string(out))
				leaving = false
				show()
			}
			return
		}
		sure, sureAt = o, time.Now()
		if n >= 0 {
			night = night.tapped(n)
			if err := keep(nightFile, night); err != nil {
				log.Print(err)
			}
		}
		if q >= 0 {
			idle = idle.tapped(q)
			if err := keep(idleFile, idle.seconds()); err != nil {
				log.Print(err)
			}
		}
		if a && sensor != "" && brightness >= 0 {
			auto.on = !auto.on
			room, want, steppedAt = Room{}, brightness, time.Time{}
			sensing.Store(auto.on)
			if err := keep(autoFile, auto); err != nil {
				log.Print(err)
			}
			if !auto.on { // it stays as bright as it is now
				if err := keep(levelFile, levelOf(brightness, light.highest)); err != nil {
					log.Print(err)
				}
			}
		}
		if ta && motionSensor != "" {
			turnBySelf(!turning)
		} else if t >= 0 && turning { // the finger is right
			turnBySelf(false)
		}
		show()
		if t >= 0 && turns[t].degrees != turn {
			turnTo(turns[t].degrees)
		}
	}
	sleep := func() { // or wake
		untouched := time.Since(used)
		watched := screen == screenRemote && (piano != nil || remotePic != nil) // someone plays, without touching it
		atNight := !watched && night.at(now()) && untouched > nightWait
		off := atNight || !watched && idle.over(untouched)
		if off == dark || leaving || off && (down || sliding) {
			return
		}
		if off && atNight && screen != screenDashboard {
			open(screenDashboard)
			refreshHeader()
		} else if off && screen == screenCamera { // it has power only while someone looks
			open(screenHome)
			refreshHeader()
		}
		if err := blank(off); err != nil {
			log.Print("screen: ", err)
		}
		dark = off
		wifiSeen(screen, !off)
		if screen == screenSystem { // drawn only while someone sees it
			if systemOpen.Store(!off); !off {
				select {
				case opened <- struct{}{}:
				default:
				}
			}
		}
	}
	w := float64(W)
	var path []Touch
	const slideTime = 220 * time.Millisecond
	tick := time.NewTicker(time.Second)
	left[first] = float64(page * W)
	if first == screenDashboard {
		pos = left[first]
		show()
	} else {
		open(first)
	}
	refreshHeader()
	for {
		var frame <-chan time.Time
		if sliding {
			frame = time.After(4 * time.Millisecond)
		}
		var step <-chan time.Time
		if want != brightness && !dragging && !sliding {
			if steppedAt.IsZero() {
				steppedAt = time.Now()
			}
			step = time.After(40 * time.Millisecond)
		} else {
			steppedAt = time.Time{}
		}
		select {
		case <-stop:
			keyLight.set(false)
			camera.off()
			if dark {
				blank(false)
			}
			if !leaving { // else the last picture stays
				restore()
			}
			return
		case <-tick.C:
			if remote != nil {
				if link.second(); remotePage() == remoteDebug && !dark {
					updateRemote()
				}
			}
			if sure == switchOff && !down {
				if in := cableIn(""); in != cable {
					cable, sureAt = in, time.Now()
					show()
				}
			}
			wait := sureWait
			if sure == switchOff && cable {
				wait = cableWait
			}
			if sure >= 0 && !down && time.Since(sureAt) > wait {
				sure = -1
				show()
			}
			if screen == screenCamera && !down && time.Since(used) > cameraWait {
				open(screenHome)
			}
		case l := <-lux:
			if auto.on && room.read(l, time.Now()) && !dragging {
				want = auto.curve.at(room.lux)
			}
		case g := <-gravity:
			// Not in the dark: starting again switches the screen on. Touch and Camera would lose what is on them
			if way := motion.read(g, time.Now()); turning && way >= 0 && way != turn && !dark && !down && !sliding && !leaving &&
				screen != screenTouch && screen != screenCamera && screen != screenWifi && !wifi.busy() {
				turnTo(way)
				turning = false // it failed, and would fail five times a second
				feeling.Store(false)
			}
		case <-step:
			b := want
			if !dark { // else nobody sees it
				b = towards(brightness, want, min(time.Since(steppedAt), 100*time.Millisecond))
			}
			steppedAt = time.Now()
			setLight(b)
		case n := <-camera.news:
			if n.from != camera.now { // left meanwhile. A picture was saved all the same
				break
			}
			switch {
			case n.live:
				view.live = true
			case n.shot:
				view.message = "Saving"
			case n.saved != "":
				view.busy, view.message = false, "Saved"
				view.count, view.free = photosIn(photoDir)
			case n.err != nil:
				view.busy, view.message, view.bad = false, n.err.Error(), true
				if n.fatal {
					view.live = false
				}
			}
			show()
		case n := <-news:
			if n.pics != nil {
				if pics == nil {
					b, _ := os.ReadFile("/proc/uptime")
					log.Print("first complete picture, seconds since the kernel started: ", strings.Fields(string(b) + " ?")[0])
				} else {
					spare <- pics
				}
				pics, clock, clockAt, good, span = n.pics, n.now, time.Now(), n.read, n.span
				if screen == screenDashboard {
					show()
				}
			}
		case p := <-systemNews:
			if system != nil {
				systemSpare <- system
			}
			system = p
			if screen == screenSystem {
				show()
			}
		case n := <-remoteNews:
			if n.from != remote { // left meanwhile
				break
			}
			came := time.Now()
			link.heard(n, came)
			if n.pic != nil {
				if n.begin { // its touches are the sender's, so no swiping to the other page
					remotePic, piano, pianoDrawn, pos, sliding = n.pic, nil, nil, 0, false
					body.rect(body.Bounds(), background)
					body.turned(bodyPic)
				}
				body.turnedPart(bodyPic, drawRemote(body, n.pic, n.first, n.n))
				copyStrip(fb, stride, remotePics, 0)
				remote.shown <- struct{}{}
				break
			}
			before, had, said := piano, remotePic != nil || piano != nil, remoteSays
			remotePic, piano, remoteSays = nil, n.piano, n.message
			if had && piano == nil { // it stayed on for that: from here on the usual time
				used, reaching = came, false
			}
			switch news := had != (piano != nil) || said != remoteSays || n.lost != ""; {
			case !still():
			case news:
				updateRemote()
			case piano == nil:
			case remotePage() != remoteDebug:
				updateRemote()
				link.drew(time.Since(came))
			case before.controls() != piano.controls(): // at once, the rest every second
				r := debugCards()[debugControls]
				drawDebugControls(debugBody, r, piano)
				debugBody.turnedPart(debugPic, r)
				copyPart(fb, stride, debugPic, r)
			}
			remote.shown <- struct{}{}
		case v := <-wifiNews:
			wifiLater = &v
		case t := <-touch:
			path = append(path[:0], t)
			for down && t.Down && len(touch) > 0 { // only the newest place counts, except for drawing
				t = <-touch
				path = append(path, t)
			}
			at := time.Now()
			used = at
			if leaving {
				break
			}
			if dark || waking { // this touch only wakes it
				waking = t.Down
				break
			}
			if t.Down && !down {
				down, moved, from = true, false, t
				inBody := t.Y - headH
				switch screen {
				case screenDashboard, screenSystem:
					sliding, fromPos, lastX, lastTouch, speed = false, pos, t.X, at, 0
				case screenHome:
					press(hit(homeTiles(), t.X, inBody))
				case screenSettings:
					if dragging = brightness >= 0 && image.Pt(t.X, inBody).In(sliderPlace()); dragging {
						setLight(sliderAt(t.X))
					}
					press(hit(settingsButtons(), t.X, inBody))
				case screenTouch:
					if drawing = image.Pt(t.X, inBody).In(pad()); drawing {
						drawn = t
						sketch(path)
					}
					press(hit([]image.Rectangle{clearButton()}, t.X, inBody)) // clears at once
				case screenRemote:
					sliding, fromPos, lastX, lastTouch, speed = false, pos, t.X, at, 0
					if reaching = remotePic != nil && image.Pt(t.X, inBody).In(remotePic.place()); reaching {
						remote.touch(remotePic.at(t))
					} else if remotePic == nil {
						paintRemote(len(remotePages) - 1 - remotePage()) // the one it may be swiped to
					}
				case screenWifi:
					press(wifi.at(t.X, inBody))
				case screenCamera:
					press(hit([]image.Rectangle{shutter()}, t.X, inBody))
				}
			} else if down { // also when it goes up: the last moves may have been skipped above
				if max(t.X-from.X, from.X-t.X, t.Y-from.Y, from.Y-t.Y) > 20 {
					moved = true
					press(-1)
				}
				if dragging {
					setLight(sliderAt(t.X))
				}
				if drawing {
					sketch(path)
				}
				if reaching {
					remote.touch(remotePic.at(t))
				}
				if canSwipe() && t.X != lastX {
					if dt := at.Sub(lastTouch).Seconds(); dt > 0 {
						speed = .6*speed + .4*float64(lastX-t.X)/dt
					}
					lastX, lastTouch = t.X, at
					pos = max(0, min(fromPos+float64(from.X-t.X), float64((len(swiped(screen))-1)*W)))
					show()
				}
			}
			if down && !t.Down {
				down, drawing, reaching = false, false, false
				drop()
				if !moved && from.Y < headH && screen != screenHome {
					open(screenHome)
				} else if screen == screenHome && pressed >= 0 {
					open(apps[pressed].screen)
				} else if screen == screenSettings && pressed >= 0 {
					settle(pressed)
				} else if screen == screenWifi && pressed >= 0 {
					tapWifi(pressed)
				} else if screen == screenTouch {
					press(-1)
				} else if screen == screenCamera && pressed >= 0 {
					shoot()
				} else if canSwipe() {
					if at.Sub(lastTouch) > 100*time.Millisecond {
						speed = 0
					}
					page := math.Round(fromPos / w)
					if moved := pos - fromPos; moved > w/3 || moved > 20 && speed > 300 {
						page++
					} else if moved < -w/3 || moved < -20 && speed < -300 {
						page--
					}
					page = max(0, min(page, float64(len(swiped(screen))-1)))
					slideFrom, slideTo, slideAt, sliding = pos, page*w, at, true
				}
			}
			moving.Store(down || sliding)
		case k := <-keys:
			used = time.Now()
			if !dark && !leaving && (k == keyHome || k == keyBack) && screen != screenHome {
				if k == keyBack && screen == screenWifi && !down {
					if wifi.busy() {
						break
					}
					if wifi.back() {
						show()
					} else {
						open(screenSettings)
					}
					break
				}
				open(screenHome)
				moving.Store(down)
			}
		case <-frame:
			k := min(1, float64(time.Since(slideAt))/float64(slideTime))
			pos = slideFrom + (slideTo-slideFrom)*(1-(1-k)*(1-k)*(1-k))
			show()
			if k == 1 {
				sliding = false
				moving.Store(false)
				if screen == screenRemote {
					updateRemote()
				}
			}
		}
		if !down && wifiLater != nil { // the list must not move under a finger
			wifi.news(*wifiLater)
			wifiLater = nil
			if screen == screenWifi && !dark || screen == screenSettings && !dragging {
				show()
			}
		}
		if !down && !sliding && !leaving {
			refreshHeader()
		}
		sleep()
		keyLight.set(!dark && !leaving && (down || time.Since(used) < keyLightWait))
	}
}

func fetch(g *Grafana, news chan<- News, spare <-chan [][]uint32, moving *atomic.Bool, state *atomic.Pointer[Fetched], got func(*Data, time.Time)) {
	body := NewPainter(W, bodyH)
	wait := func() {
		for moving.Load() {
			time.Sleep(20 * time.Millisecond)
		}
	}
	var said, missing string
	var how Fetched
	show := func(d *Data, at time.Time) { // at: when it came
		got(d, at)
		pics := <-spare
		for i := range pages {
			drawPage(body, i, d, wait)
			body.turned(pics[i])
		}
		wait()
		news <- News{pics, d.Now.Add(time.Since(at)), d.Now, d.span()}
	}
	if a := takeAnswer(answerFile); a != nil { // from before the picture was turned
		show(a.Data, time.Now().Add(-a.Age))
	}
	for {
		start := time.Now()
		d, err := g.Fetch()
		if err != nil {
			if err.Error() != said { // the same one every few seconds would fill the log
				log.Print(err)
				said = err.Error()
			}
			how.failed++
			state.Store(&Fetched{how.at, how.took, how.drew, how.failed})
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
		at := time.Now()
		show(d, at)
		how.at, how.took, how.drew = at, at.Sub(start), time.Since(at)
		state.Store(&Fetched{how.at, how.took, how.drew, how.failed})
		time.Sleep(max(d.Refresh-time.Since(start), 5*time.Second))
	}
}
