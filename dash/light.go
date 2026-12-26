package main

import (
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Automatic brightness, as phones do it: a curve says how bright the screen is in which light. The slider goes on
// working, and moving it changes the curve: this bright in this light. Far from that light the curve stays.

const autoFile = "/etc/dash-auto"

var curveLux = [...]float64{0, 10, 50, 200, 1000, 3000}

type Curve [len(curveLux)]float64 // the brightness, 0 to 1 as on the slider, at each of curveLux. Never falls

type Auto struct {
	on    bool
	curve Curve
}

var usualCurve = Curve{.1, .3, .45, .65, .85, 1}

// decades: the eye takes light in ratios. +1 so that dark has a place
func decades(lux float64) float64 { return math.Log10(1 + max(0, lux)) }

func (c Curve) at(lux float64) float64 {
	for i := 1; i < len(c); i++ {
		if lux < curveLux[i] {
			from, to := decades(curveLux[i-1]), decades(curveLux[i])
			return c[i-1] + (c[i]-c[i-1])*(decades(lux)-from)/(to-from)
		}
	}
	return c[len(c)-1]
}

// taught: the curve that gives this brightness in this light
func (c Curve) taught(lux, brightness float64) Curve {
	const reach = 1.5 // decades from there, nothing changes any more
	i := 1            // the light is between i-1 and i, or above the last
	for i < len(c)-1 && lux >= curveLux[i] {
		i++
	}
	for range 20 { // more than once: a neighbour that is at its end leaves the rest to the other one
		by := brightness - c.at(lux)
		for k := range c {
			weight := 1.
			if k < i-1 {
				weight = 1 - (decades(curveLux[i-1])-decades(curveLux[k]))/reach
			} else if k > i {
				weight = 1 - (decades(curveLux[k])-decades(curveLux[i]))/reach
			}
			c[k] = max(0, min(c[k]+by*max(0, weight), 1))
		}
		for k := i - 2; k >= 0; k-- {
			c[k] = min(c[k], c[k+1])
		}
		for k := i + 1; k < len(c); k++ {
			c[k] = max(c[k], c[k-1])
		}
	}
	return c
}

func (a Auto) String() string { // what the file holds
	word := "off"
	if a.on {
		word = "on"
	}
	for _, b := range a.curve {
		word += " " + strconv.FormatFloat(b, 'f', 3, 64)
	}
	return word
}

// readAuto: without a file, or with a wrong one, it is off
func readAuto(file string) (Auto, error) {
	usual := Auto{false, usualCurve}
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return usual, nil
	} else if err != nil {
		return usual, err
	}
	f := strings.Fields(string(b))
	if len(f) != 1+len(curveLux) || f[0] != "on" && f[0] != "off" {
		return usual, fmt.Errorf("not a curve: %q", b)
	}
	a := Auto{on: f[0] == "on"}
	for i := range a.curve {
		v, err := strconv.ParseFloat(f[i+1], 64)
		if err != nil || !(v >= 0 && v <= 1) {
			return usual, fmt.Errorf("not a curve: %q", b)
		}
		a.curve[i] = v
	}
	if !slices.IsSorted(a.curve[:]) {
		return usual, fmt.Errorf("a curve that falls: %q", b)
	}
	return a, nil
}

// Room is the light the brightness follows: only changes that are large enough and last count
type Room struct {
	known  bool
	lux    float64
	way    int // of the change that is going on: 1 brighter, -1 darker
	since  time.Time
	latest []float64
}

const (
	brighterWait = 2 * time.Second
	darkerWait   = 5 * time.Second // longer: a hand or a head in front of it is no evening
)

// read takes a reading and tells whether the light counts as changed
func (r *Room) read(lux float64, at time.Time) bool {
	if !r.known {
		r.known, r.lux, r.way = true, lux, 0
		return true
	}
	way, wait := 0, brighterWait
	if lux > r.lux*1.2+3 {
		way = 1
	} else if lux < r.lux*.75-1 {
		way, wait = -1, darkerWait
	}
	if way != r.way {
		r.way, r.since, r.latest = way, at, nil
	}
	if way == 0 {
		return false
	}
	if r.latest = append(r.latest, lux); len(r.latest) > 3 {
		r.latest = r.latest[1:]
	}
	if at.Sub(r.since) < wait {
		return false
	}
	r.lux = 0
	for _, l := range r.latest {
		r.lux += l / float64(len(r.latest))
	}
	r.way = 0
	return true
}

// towards: the next brightness on the way to the wanted one. Brighter goes faster, as the eye does
func towards(is, want float64, took time.Duration) float64 {
	if want > is {
		return min(want, is+.5*took.Seconds())
	}
	return max(want, is-.2*took.Seconds())
}

// findSensor: the folder of the light sensor, "" without one, as with a kernel older than #39
func findSensor(root string) string {
	if files, _ := filepath.Glob(root + "/sys/bus/iio/devices/*/in_illuminance_raw"); len(files) > 0 {
		return filepath.Dir(files[0])
	}
	return ""
}

func readLux(dir string) (float64, error) {
	raw, err := number(dir + "/in_illuminance_raw") // takes 0.15 s
	if err != nil {
		return 0, err
	}
	b, err := os.ReadFile(dir + "/in_illuminance_scale")
	if err != nil {
		return 0, err
	}
	scale, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	return float64(raw) * scale, err
}

// sense reports the light in lux twice a second while it is wanted
func sense(dir string, wanted *atomic.Bool, out chan<- float64) {
	said := ""
	for ; ; time.Sleep(350 * time.Millisecond) {
		if !wanted.Load() {
			continue
		}
		lux, err := readLux(dir)
		if err != nil {
			if err.Error() != said {
				log.Print("light sensor: ", err)
				said = err.Error()
			}
			continue
		}
		said = ""
		out <- lux
	}
}

func autoButton() image.Rectangle {
	x, y := brightnessCard.Max.X-14, brightnessCard.Min.Y+10
	return image.Rect(x-100, y, x, y+60)
}

// sliderPlace: where a finger moves the slider
func sliderPlace() image.Rectangle {
	r := brightnessCard
	r.Min.Y = autoButton().Max.Y
	return r
}
