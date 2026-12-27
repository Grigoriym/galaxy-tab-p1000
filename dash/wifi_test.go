package main

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeSupplicant holds a list of networks as wpa_supplicant does, and joins those whose key is right
type fakeSupplicant struct {
	nets    []*fakeNet
	current string // id
	right   map[string]string
	onCard  string
	renewed int
	next    int
}
type fakeNet struct {
	id, ssid, psk, priority string
	disabled, failed        bool
}

func (f *fakeSupplicant) net(id string) *fakeNet {
	for _, n := range f.nets {
		if n.id == id {
			return n
		}
	}
	return nil
}

func (f *fakeSupplicant) list() string {
	var out []string
	for _, n := range f.nets {
		out = append(out, fmt.Sprint(n.ssid, " ", n.psk, " ", n.priority, " ", n.disabled))
	}
	return strings.Join(out, "\n")
}

func (f *fakeSupplicant) try(id string) {
	f.current = ""
	if n := f.net(id); n != nil {
		if key, ok := f.right[n.ssid]; ok && key == n.psk {
			f.current = id
		} else {
			n.failed = true
		}
	}
}

func (f *fakeSupplicant) ask(command string) (string, error) {
	c := strings.Fields(command)
	switch c[0] {
	case "STATUS":
		if f.current == "" {
			return "wpa_state=SCANNING\n", nil
		}
		return "id=" + f.current + "\nwpa_state=COMPLETED\nip_address=10.0.0.2\n", nil
	case "LIST_NETWORKS":
		out := "network id / ssid / bssid / flags\n"
		for _, n := range f.nets {
			flags := ""
			if n.id == f.current {
				flags += "[CURRENT]"
			}
			if n.failed {
				flags += "[TEMP-DISABLED]"
			}
			out += n.id + "\t" + n.ssid + "\tany\t" + flags + "\n"
		}
		return out, nil
	case "ADD_NETWORK":
		f.next++
		id := fmt.Sprint(f.next + 10)
		f.nets = append(f.nets, &fakeNet{id: id, disabled: true})
		return id + "\n", nil
	case "SET_NETWORK":
		n := f.net(c[1])
		switch c[2] {
		case "ssid":
			fmt.Sscanf(c[3], "%x", &n.ssid)
		case "psk":
			n.psk = c[3]
		case "key_mgmt":
			n.psk = ""
		case "priority":
			n.priority = c[3]
		}
	case "SELECT_NETWORK":
		for _, n := range f.nets {
			n.disabled = n.id != c[1]
		}
		f.try(c[1])
	case "ENABLE_NETWORK":
		f.net(c[1]).disabled = false
	case "REMOVE_NETWORK":
		f.nets = slices.DeleteFunc(f.nets, func(n *fakeNet) bool { return n.id == c[1] })
		if f.current == c[1] {
			f.current = ""
		}
	case "SAVE_CONFIG":
		f.onCard = f.list()
	case "SET", "REASSOCIATE":
	default:
		return "UNKNOWN COMMAND\n", nil
	}
	return "OK\n", nil
}

func TestJoinAndForget(t *testing.T) {
	const key = "f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e" // of the standard's example, "password" and "IEEE"
	start := func() (*fakeSupplicant, *Wifi) {
		f := &fakeSupplicant{nets: []*fakeNet{{id: "0", ssid: "Home", psk: "k"}, {id: "1", ssid: "Phone", psk: "p"}}, current: "0",
			right: map[string]string{"Home": "k", "Phone": "p", "IEEE": key, "Open": ""}}
		return f, &Wifi{f.ask, func() { f.renewed++ }, func(time.Duration) {}}
	}

	f, w := start()
	if m, bad := w.obey(WifiCommand{name: "IEEE", lock: lockPassword, password: "password"}); bad || f.renewed != 1 {
		t.Error(m)
	}
	if want := "Home k 0 false\nPhone p 0 false\nIEEE " + key + " 1 false"; f.onCard != want {
		t.Error(f.onCard)
	}

	for _, c := range []WifiCommand{{name: "IEEE", lock: lockPassword, password: "a wrong one"}, {name: "Home", lock: lockPassword, password: "a wrong one"}} {
		f, w = start()
		before := f.list()
		if m, bad := w.obey(c); !bad || !strings.Contains(m, "password") {
			t.Error(m)
		}
		if f.list() != before || f.current != "0" || f.onCard != "" || f.renewed != 0 {
			t.Errorf("not as before: %s, on %q, saved %q", f.list(), f.current, f.onCard)
		}
	}

	f, w = start()
	if m, bad := w.obey(WifiCommand{name: "Phone", lock: lockPassword}); bad || f.current != "1" || len(f.nets) != 2 {
		t.Error("a saved one", m, f.current)
	}
	f, w = start()
	if m, bad := w.obey(WifiCommand{name: "Open"}); bad || len(f.nets) != 3 {
		t.Error("an open one", m)
	}
	f, w = start()
	f.nets[0].psk = "old"
	f.right["Home"] = "fd0000"
	f.current = ""
	if _, bad := w.obey(WifiCommand{name: "Home", lock: lockPassword, password: "password"}); !bad || f.nets[0].psk != "old" || len(f.nets) != 2 {
		t.Error("the old password must stay while the new one is wrong")
	}
	f, w = start()
	if m, bad := w.obey(WifiCommand{forget: true, name: "Home"}); bad || f.onCard != "Phone p  false" || f.renewed != 1 {
		t.Error("forget", m, f.onCard)
	}
}

func TestSupplicantSpeaks(t *testing.T) {
	if got := plainName(`B\xc3\xa4r \"1\" \\ \e\x`); got != "Bär \"1\" \\ \x1bx" {
		t.Errorf("%q", got)
	}
	got := parseScan("bssid / frequency / signal level / flags / ssid\n" +
		"a\t2412\t-80\t[WPA2-PSK-CCMP][ESS]\tHome\nb\t2412\t-50\t[WPA2-PSK+SAE-CCMP][ESS]\tHome\nc\t2412\t-60\t[ESS]\tFree \nd\t2412\t-61\t[WPA2-SAE-CCMP][ESS]\tNew\n" +
		"e\t2412\t-62\t[WPA2-EAP-CCMP][ESS]\tWork\nf\t2412\t-63\t[WEP][ESS]\tOld\ng\t2412\t-64\t[ESS]\t\nh\t2412\t-64\t[ESS]\t\\x00\\x00\n")
	want := []Network{{"Home", -50, lockPassword, false, false}, {"Free ", -60, lockNone, false, false}, {"New", -61, lockOther, false, false},
		{"Work", -62, lockOther, false, false}, {"Old", -63, lockOther, false, false}}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
	// A key must not get into the log
	w := &Wifi{ask: func(string) (string, error) { return "FAIL\n", nil }}
	if err := w.do("SET_NETWORK 1 psk 0123456789"); err == nil || strings.Contains(err.Error(), "0123") {
		t.Error(err)
	}
	w.ask = func(string) (string, error) { return "", errors.New("nobody there") }
	if v := w.look(); !v.broken || v.connected {
		t.Error(v)
	}
}

func TestWifiScreen(t *testing.T) {
	eachTurn(t, func(t *testing.T) {
		s := exampleWifi()
		tap := func(name string) *WifiCommand {
			t.Helper()
			for _, b := range s.buttons() {
				if b.name == name {
					return s.tapped(b)
				}
			}
			t.Fatal("no button ", name)
			return nil
		}
		check := func() {
			t.Helper()
			bs := s.buttons()
			for i, b := range bs {
				if !b.r.In(image.Rect(0, 0, W, bodyH)) || b.r.Dx() < 60 || b.r.Dy() < 60 {
					t.Error(b)
				}
				for _, o := range bs[:i] {
					if b.r.Overlaps(o.r) {
						t.Error(b, o)
					}
				}
			}
			drawWifiScreen(NewPainter(W, bodyH), s, 0)
		}
		check()
		tap("Office")
		if s.part != wifiList || s.hint == "" {
			t.Error("a kind it can't join")
		}
		tap("At home")
		check()
		if tap("Forget") != nil {
			t.Error("must ask first")
		}
		check()
		if c := tap("Really forget?"); c == nil || !c.forget || c.name != "At home" || !s.busy() || s.at(20, 140) != -1 {
			t.Error(c)
		}
		v := s.WifiView
		v.done++
		v.message = "Forgotten"
		s.news(v)
		if line, _ := s.line(); s.part != wifiList || s.busy() || line != v.message {
			t.Error("done")
		}

		const stranger = "A neighbour with a very long name"
		tap(stranger)
		if tap("Connect") != nil || s.hint == "" {
			t.Error("too short")
		}
		// Every character a password can have has a key
		var all string
		for keys := range keyRows {
			s.keys = keys
			check()
			for _, b := range s.buttons() {
				if b.do == doKey {
					all += string(rune(b.what))
				}
			}
		}
		for c := ' '; c <= '~'; c++ {
			if !strings.ContainsRune(all, c) {
				t.Errorf("no key for %c", c)
			}
		}
		s.keys = keysSmall
		for _, k := range []string{"Shift", "A", "b", "1", "#+=", "!", "abc", "Space", "x", "Delete", "c", "d", "e"} {
			tap(k)
		}
		if s.typed != "Ab1! cde" {
			t.Errorf("%q", s.typed)
		}
		check()
		c := tap("Connect")
		if c == nil || c.password != "Ab1! cde" || c.name != stranger || c.lock != lockPassword || c.forget {
			t.Error(c)
		}
		v.message, v.bad = "Couldn't connect", true
		s.news(v) // from before
		if !s.busy() {
			t.Error("an old look must not end it")
		}
		v.done++
		s.news(v)
		if line, bad := s.line(); s.part != wifiType || s.typed == "" || !bad || line != v.message {
			t.Error("what was typed must stay after a mistake")
		}
		s.typed = strings.Repeat("W", longest)
		s.visible = true
		tap("a")
		if check(); len(s.typed) != longest {
			t.Error("too long")
		}
		if !s.back() || s.typed != "" || s.back() {
			t.Error("back")
		}
		if line, _ := s.line(); line != "" {
			t.Error("an old message: ", line)
		}
	})
}
