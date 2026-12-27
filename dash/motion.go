package main

import (
	"encoding/gob"
	"encoding/json"
	"image"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Which way up, by the motion sensor: at rest it feels what holds the tablet against gravity, so it tells where up is.

const turnAutoFile = "/etc/dash-turn-auto" // on or off

// Gravity in g: X to the right and Y up for someone who holds the tablet wide with the dock connector on the right
// (turn 0), Z out of the screen
type Gravity struct{ X, Y, Z float64 }

// fromSensor: how the chip sits in the tablet. Held tall with the dock connector down it reads -1 g on its y
func fromSensor(x, y, z float64) Gravity { return Gravity{y, -x, z} }

// where up is on the tablet, for each way the picture can be turned
var upwards = map[int][2]float64{0: {0, 1}, 90: {1, 0}, 180: {0, -1}, 270: {-1, 0}}

// Motion says how the picture should be turned. Between two ways, while it is moved or when it lies flat, it says nothing.
type Motion struct {
	way   int // the one it is held in, -1: none
	since time.Time
}

const (
	turnWait   = 800 * time.Millisecond // it must be held like that so long
	turnTilt   = .5                     // g along the screen: 30 degrees up from lying flat
	turnWithin = 30.                    // degrees from upright, to either side
)

// read takes a reading and returns the way it has been held in for long enough, else -1
func (m *Motion) read(g Gravity, at time.Time) int {
	way, flat := -1, math.Hypot(g.X, g.Y)
	if all := math.Hypot(flat, g.Z); flat >= turnTilt && all > .8 && all < 1.2 {
		for degrees, up := range upwards {
			if (g.X*up[0]+g.Y*up[1])/flat >= math.Cos(turnWithin*math.Pi/180) {
				way = degrees
			}
		}
	}
	if way != m.way || m.since.IsZero() {
		m.way, m.since = way, at
	}
	if at.Sub(m.since) < turnWait {
		return -1
	}
	return m.way
}

// findMotion: the folder of the motion sensor, "" without one, as with a kernel older than #44
func findMotion(root string) string {
	if files, _ := filepath.Glob(root + "/sys/bus/iio/devices/*/in_accel_x_raw"); len(files) > 0 {
		return filepath.Dir(files[0])
	}
	return ""
}

func readGravity(dir string) (Gravity, error) {
	b, err := os.ReadFile(dir + "/in_accel_scale")
	if err != nil {
		return Gravity{}, err
	}
	scale, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64) // to m/s²
	if err != nil {
		return Gravity{}, err
	}
	var v [3]float64
	for i, axis := range []string{"x", "y", "z"} {
		raw, err := number(dir + "/in_accel_" + axis + "_raw")
		if err != nil {
			return Gravity{}, err
		}
		v[i] = float64(raw) * scale / 9.80665
	}
	return fromSensor(v[0], v[1], v[2]), nil
}

// feel reports what the sensor says five times a second while it is wanted
func feel(dir string, wanted *atomic.Bool, out chan<- Gravity) {
	said := ""
	for ; ; time.Sleep(200 * time.Millisecond) {
		if !wanted.Load() {
			continue
		}
		g, err := readGravity(dir)
		if err != nil {
			if err.Error() != said {
				log.Print("motion sensor: ", err)
				said = err.Error()
			}
			continue
		}
		said = ""
		out <- g
	}
}

func readSwitch(file string) bool {
	b, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		log.Print(err)
	}
	return strings.TrimSpace(string(b)) == "on"
}

func onOrOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func turnAutoButton() image.Rectangle {
	x, y := turnCard.Max.X-14, turnCard.Min.Y+10
	return image.Rect(x-100, y, x, y+60)
}

// Turning starts the program again. What it hands over, so that the dashboard is there at once:

const answerFile = "/run/dash-answer" // in memory

// Answer is what Grafana said, and how long ago
type Answer struct {
	Data *Data
	Age  time.Duration
}

func (a Answer) write(file string) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = gob.NewEncoder(f).Encode(a)
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// takeAnswer: nil if there is none. It counts only once
func takeAnswer(file string) *Answer {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	os.Remove(file)
	var a Answer
	if err := gob.NewDecoder(f).Decode(&a); err != nil || a.Data == nil {
		log.Print("the answer from before: ", err)
		return nil
	}
	return &a
}

// gob can't tell a pointer to 0 from none: "from 0 on" would become "from minus infinity on"
func (s Step) GobEncode() ([]byte, error) {
	type plain Step
	return json.Marshal(plain(s))
}

func (s *Step) GobDecode(b []byte) error {
	type plain Step
	return json.Unmarshal(b, (*plain)(s))
}
