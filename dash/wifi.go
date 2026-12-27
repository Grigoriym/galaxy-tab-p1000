package main

import (
	"cmp"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Wi-Fi: what the Settings do with it. wpa_supplicant does the work, this talks to its socket.

const supplicantSocket = "/run/wpa_supplicant/wlan0"

// How a network is locked
const (
	lockNone = iota
	lockPassword
	lockOther // needs what this chip's firmware or this screen can't do: WPA3 alone, a login with a name, WEP
)

type Network struct {
	name           string
	level          int // dBm, 0: not in range
	lock           int
	saved, current bool // current: connected to it
}

// WifiView is what the screen shows. Never changed once it was sent.
type WifiView struct {
	read      bool // was looked at
	broken    bool // no answer from wpa_supplicant
	connected bool
	networks  []Network
	message   string // how the last command ended
	bad       bool
	done      int // commands finished so far
}

type WifiCommand struct {
	forget   bool // else join
	name     string
	lock     int
	password string // "": with what is saved, or an open one
}

// Wifi's functions are fields for the test
type Wifi struct {
	ask   func(command string) (string, error)
	renew func()              // asks the router for an address again
	pause func(time.Duration) // waits
}

func newWifi() *Wifi {
	return &Wifi{askSupplicant, func() {
		// It doesn't notice another network. /etc/inittab starts it again, and then it drops the old address
		if out, err := exec.Command("pkill", "-x", "udhcpc").CombinedOutput(); err != nil {
			log.Print("udhcpc: ", err, " ", string(out))
		}
	}, time.Sleep}
}

// askSupplicant sends one command. The command may hold a key: it never goes into an error or the log.
func askSupplicant(command string) (string, error) {
	mine := fmt.Sprintf("/run/dash-wifi-%d", os.Getpid()) // it answers to this
	os.Remove(mine)
	c, err := net.DialUnix("unixgram", &net.UnixAddr{Name: mine, Net: "unixgram"}, &net.UnixAddr{Name: supplicantSocket, Net: "unixgram"})
	if err != nil {
		return "", err
	}
	defer os.Remove(mine)
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte(command)); err != nil {
		return "", err
	}
	b := make([]byte, 16<<10)
	n, err := c.Read(b)
	return string(b[:n]), err
}

// do is for commands that say only OK or FAIL
func (w *Wifi) do(format string, a ...any) error {
	command := fmt.Sprintf(format, a...)
	out, err := w.ask(command)
	if err == nil && strings.TrimSpace(out) != "OK" {
		err = errors.New(strings.TrimSpace(out))
	}
	if err != nil {
		f := strings.Fields(command)
		if f[0] == "SET_NETWORK" && len(f) > 2 {
			f[0] += " " + f[2]
		}
		return fmt.Errorf("%s: %w", f[0], err)
	}
	return nil
}

// plainName undoes how wpa_supplicant writes names: \xc3\xa4, \", \\ and so on
func plainName(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			out = append(out, s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'e':
			out = append(out, 27)
		case 'x':
			if i+2 < len(s) {
				if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
					out = append(out, byte(n))
					i += 2
					continue
				}
			}
			out = append(out, 'x')
		default:
			out = append(out, s[i])
		}
	}
	return string(out)
}

func lockOf(flags string) int {
	switch {
	case strings.Contains(flags, "PSK"):
		return lockPassword
	case strings.Contains(flags, "WPA"), strings.Contains(flags, "RSN"), strings.Contains(flags, "WEP"),
		strings.Contains(flags, "SAE"), strings.Contains(flags, "EAP"), strings.Contains(flags, "OWE"):
		return lockOther
	}
	return lockNone
}

// parseScan: one entry for each name, the strongest. Networks that hide their name are left out.
func parseScan(out string) (list []Network) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(line, "\t", 5)
		if len(f) < 5 {
			continue
		}
		level, err := strconv.Atoi(f[2])
		n := Network{name: plainName(f[4]), level: min(level, -1), lock: lockOf(f[3])}
		if err != nil || strings.Trim(n.name, "\x00") == "" {
			continue
		}
		if i := slices.IndexFunc(list, func(o Network) bool { return o.name == n.name }); i < 0 {
			list = append(list, n)
		} else if n.level > list[i].level {
			list[i] = n
		}
	}
	return
}

// Saved is a network in wpa_supplicant's list
type Saved struct {
	id, name           string
	current, setsAside bool // setsAside: it failed, wpa_supplicant leaves it alone for a while
}

func parseSaved(out string) (list []Saved) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 4 {
			continue
		}
		if _, err := strconv.Atoi(f[0]); err != nil {
			continue
		}
		list = append(list, Saved{f[0], plainName(f[1]), strings.Contains(f[3], "[CURRENT]"), strings.Contains(f[3], "[TEMP-DISABLED]")})
	}
	return
}

// parseStatus: "wpa_state=COMPLETED" and so on, by name
func parseStatus(out string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			m[k] = v
		}
	}
	return m
}

func (w *Wifi) status() (map[string]string, error) {
	out, err := w.ask("STATUS")
	return parseStatus(out), err
}

func (w *Wifi) saved() ([]Saved, error) {
	out, err := w.ask("LIST_NETWORKS")
	return parseSaved(out), err
}

func (w *Wifi) look() (v WifiView) {
	v.read = true
	status, err := w.status()
	saved, err2 := w.saved()
	scan, err3 := w.ask("SCAN_RESULTS")
	if errors.Join(err, err2, err3) != nil {
		v.broken = true
		return
	}
	v.connected = status["wpa_state"] == "COMPLETED"
	v.networks = parseScan(scan)
	for _, s := range saved {
		i := slices.IndexFunc(v.networks, func(n Network) bool { return n.name == s.name })
		if i < 0 {
			i = len(v.networks)
			v.networks = append(v.networks, Network{name: s.name, lock: lockPassword})
		}
		v.networks[i].saved = true
		v.networks[i].current = v.networks[i].current || s.current && v.connected
	}
	rank := func(n Network) int {
		switch {
		case n.current:
			return 0
		case n.saved && n.level < 0:
			return 1
		case n.saved:
			return 2 // before the strangers: it must not fall off the list
		}
		return 3
	}
	slices.SortStableFunc(v.networks, func(a, b Network) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.level, a.level), cmp.Compare(a.name, b.name))
	})
	return
}

// save writes wpa_supplicant's list to the card, so that it is there after a restart
func (w *Wifi) save() error {
	return cmp.Or(w.do("SET update_config 1"), w.do("SAVE_CONFIG"))
}

var errNotJoined = errors.New("not joined")

// join connects to a network, and saves it only when that worked. If not, everything is as before.
func (w *Wifi) join(c WifiCommand) error {
	before, err := w.saved()
	if err != nil {
		return err
	}
	id, added := "", false
	if c.password == "" {
		for _, s := range before {
			if s.name == c.name {
				id = s.id
			}
		}
	}
	goBack := func() {
		if added {
			if err := w.do("REMOVE_NETWORK %s", id); err != nil {
				log.Print("Wi-Fi: ", err)
			}
		}
		for _, s := range before { // the one in use first, choosing it switches the others off
			if s.current {
				w.do("SELECT_NETWORK %s", s.id)
			}
		}
		for _, s := range before {
			w.do("ENABLE_NETWORK %s", s.id)
		}
		w.do("REASSOCIATE")
	}
	if id == "" {
		out, err := w.ask("ADD_NETWORK")
		if id = strings.TrimSpace(out); err != nil {
			return err
		} else if _, err := strconv.Atoi(id); err != nil {
			return fmt.Errorf("ADD_NETWORK: %s", id)
		}
		added = true
		err = w.do("SET_NETWORK %s ssid %x", id, c.name)
		if err == nil && c.lock == lockNone {
			err = w.do("SET_NETWORK %s key_mgmt NONE", id)
		} else if err == nil {
			// The key made from the password, as wpa_passphrase does: the card never holds the password itself
			var key []byte
			if key, err = pbkdf2.Key(sha1.New, c.password, []byte(c.name), 4096, 32); err == nil {
				err = w.do("SET_NETWORK %s psk %s", id, hex.EncodeToString(key))
			}
		}
		if err != nil {
			w.do("REMOVE_NETWORK %s", id)
			return err
		}
	}
	if err := w.do("SELECT_NETWORK %s", id); err != nil {
		goBack()
		return err
	}
	joined := false
	for range 50 { // 25 s
		w.pause(500 * time.Millisecond)
		if s, err := w.status(); err == nil && s["wpa_state"] == "COMPLETED" && s["id"] == id {
			joined = true
			break
		}
		if list, err := w.saved(); err == nil && slices.ContainsFunc(list, func(s Saved) bool { return s.id == id && s.setsAside }) {
			break
		}
	}
	if !joined {
		goBack()
		return errNotJoined
	}
	for _, s := range before {
		if s.id == id {
			continue
		}
		if s.name == c.name { // its old password
			err = cmp.Or(err, w.do("REMOVE_NETWORK %s", s.id))
			continue
		}
		err = cmp.Or(err, w.do("SET_NETWORK %s priority 0", s.id), w.do("ENABLE_NETWORK %s", s.id))
	}
	// Where both are in range, the one chosen last
	return cmp.Or(err, w.do("SET_NETWORK %s priority 1", id), w.save())
}

func (w *Wifi) forget(name string) error {
	list, err := w.saved()
	if err != nil {
		return err
	}
	current := false
	for _, s := range list {
		if s.name == name {
			err = cmp.Or(err, w.do("REMOVE_NETWORK %s", s.id))
			current = current || s.current
		}
	}
	if current {
		w.do("REASSOCIATE") // to another saved one
		w.renew()
	}
	return cmp.Or(err, w.save())
}

// address waits for one from the router
func (w *Wifi) address() bool {
	w.renew()
	for range 20 {
		w.pause(time.Second) // first: the old address may still be there
		if s, err := w.status(); err == nil && s["ip_address"] != "" {
			return true
		}
	}
	return false
}

// obey does a command and says how it ended
func (w *Wifi) obey(c WifiCommand) (message string, bad bool) {
	if c.forget {
		if err := w.forget(c.name); err != nil {
			log.Print("Wi-Fi: ", err)
			return "That didn't work, see the log", true
		}
		return "Forgotten", false
	}
	err := w.join(c)
	switch {
	case err == errNotJoined && c.lock == lockPassword:
		return "Couldn't connect. Wrong password?", true
	case err == errNotJoined:
		return "Couldn't connect", true
	case err != nil:
		log.Print("Wi-Fi: ", err)
		return "That didn't work, see the log", true
	case !w.address():
		return "Connected, but the router gives no address", true
	}
	return "Connected", false
}

const scanEvery = 20 * time.Second

// serve looks while someone sees it (open), searches for networks while the list is there (scanning), and does what
// comes in on commands
func (w *Wifi) serve(commands <-chan WifiCommand, news chan<- WifiView, open, scanning *atomic.Bool, opened <-chan struct{}) {
	var last WifiView
	var scanned time.Time
	tick := time.NewTicker(2 * time.Second)
	for {
		select {
		case c := <-commands:
			last.message, last.bad = w.obey(c)
			last.done++
		case <-opened:
		case <-tick.C:
			if !open.Load() {
				continue
			}
		}
		if scanning.Load() && time.Since(scanned) > scanEvery {
			w.ask("SCAN") // "FAIL-BUSY" if one is running already
			scanned = time.Now()
		}
		v := w.look()
		v.message, v.bad, v.done = last.message, last.bad, last.done
		news <- v
	}
}
