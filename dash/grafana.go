package main

// What to show comes from Grafana's own dashboard (../esp32-home-dashboard, grafana/make_dashboard.py): titles,
// queries, units, colours, words. Only where a panel goes on our screen is decided here (pages.go).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Step struct {
	Color string
	Value *float64 // nil: from minus infinity
}

type Property struct {
	ID    string
	Value json.RawMessage
}

type Panel struct {
	ID      int
	Type    string
	Title   string
	Targets []struct {
		RefID      string
		Query      string
		Datasource json.RawMessage
	}
	FieldConfig struct {
		Defaults struct {
			Unit       string
			Decimals   int
			NoValue    string
			Color      struct{ Mode string }
			Thresholds struct{ Steps []Step }
			Mappings   []struct {
				Type    string
				Options json.RawMessage
			}
			Custom struct {
				SpanNulls       json.RawMessage
				ThresholdsStyle struct{ Mode string }
			}
		}
		Overrides []struct {
			Matcher struct {
				ID      string
				Options json.RawMessage
			}
			Properties []Property
		}
	}
	Options struct{ ColorMode, GraphMode string }
	Panels  []*Panel // of a collapsed row

	Series []Series
	Err    string
}

type Dashboard struct {
	Refresh, Timezone string
	Time              struct{ From, To string }
	Panels            []*Panel
	Annotations       struct {
		List []struct {
			Name       string
			Enable     bool
			IconColor  string
			Datasource json.RawMessage
			Target     struct{ Query string }
		}
	}
	Templating struct {
		List []struct {
			Name    string
			Current struct{ Value json.RawMessage }
			Options []struct{ Value string }
		}
	}
}

type Series struct {
	Ref    string
	Labels map[string]string
	T      []int64 // ms
	V      []float64
}

// Marker is a moment on every graph: a device restarted
type Marker struct {
	T     int64
	Color string
}

// Data is one complete answer
type Data struct {
	Panels   map[string]*Panel // by "type/title"
	Markers  []Marker
	Now      time.Time // Grafana's clock, in the dashboard's time zone: the tablet's own is wrong after a start
	From, To int64
	Refresh  time.Duration
}

func (d *Data) span() string { return fmt.Sprintf("Last %.0f hours", float64(d.To-d.From)/3.6e6) }

func (s Series) Last() float64 {
	for i := len(s.V) - 1; i >= 0; i-- {
		if !math.IsNaN(s.V[i]) {
			return s.V[i]
		}
	}
	return math.NaN()
}

// present: the places that have a value
func (s Series) present() (out []int) {
	for i, v := range s.V {
		if !math.IsNaN(v) {
			out = append(out, i)
		}
	}
	return
}

// broken: as in Grafana, the line stops before value i if readings are missing there, for longer than gap (ms).
// Far apart but with nothing missing between is not a gap: that is a long time range.
func (s Series) broken(i int, gap int64) bool {
	j := i - 1
	for j >= 0 && math.IsNaN(s.V[j]) {
		j--
	}
	return j >= 0 && j < i-1 && s.T[i]-s.T[j] > gap
}

type Grafana struct {
	URL    string // http://host:port
	UID    string
	client http.Client
	dash   *Dashboard
	read   time.Time
}

func (g *Grafana) do(req *http.Request, into any) (http.Header, error) {
	g.client.Timeout = 20 * time.Second
	r, err := g.client.Do(req)
	if err != nil {
		g.client.CloseIdleConnections()
		return nil, err
	}
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	// When only some queries fail the code is an error too, but the body has the results of the others
	if r.StatusCode >= 300 && !bytes.Contains(body, []byte(`"results"`)) {
		return nil, fmt.Errorf("%s: %s", req.URL.Path, r.Status)
	}
	return r.Header, json.Unmarshal(body, into)
}

// spanOf turns "now-24h" into 24 h
func spanOf(from string) time.Duration {
	s := strings.TrimPrefix(from, "now-")
	if len(s) > 1 {
		n, err := strconv.Atoi(s[:len(s)-1])
		unit := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}[s[len(s)-1]]
		if err == nil && unit > 0 {
			return time.Duration(n) * unit
		}
	}
	return 24 * time.Hour
}

// variables fills in ${name:json}, which Grafana's page does in the browser and its server doesn't
func (d *Dashboard) variables(query string) string {
	for _, v := range d.Templating.List {
		var picked []string
		if json.Unmarshal(v.Current.Value, &picked) != nil {
			var one string
			json.Unmarshal(v.Current.Value, &one)
			picked = []string{one}
		}
		if len(picked) == 1 && picked[0] == "$__all" {
			picked = nil
			for _, o := range v.Options {
				if o.Value != "$__all" {
					picked = append(picked, o.Value)
				}
			}
		}
		b, _ := json.Marshal(picked)
		query = strings.ReplaceAll(query, "${"+v.Name+":json}", string(b))
	}
	return query
}

type frame struct {
	Schema struct {
		Fields []struct {
			Name, Type string
			Labels     map[string]string
		}
	}
	Data struct{ Values []json.RawMessage }
}

func (f frame) series(ref string) (Series, error) {
	s, ti, vi := Series{Ref: ref}, -1, -1
	for i, c := range f.Schema.Fields {
		if c.Type == "time" && (ti < 0 || c.Name == "_time" || c.Name == "Time") {
			ti = i
		}
		if c.Type == "number" && vi < 0 {
			vi, s.Labels = i, c.Labels
		}
	}
	if ti < 0 || ti >= len(f.Data.Values) {
		return s, nil
	}
	if err := json.Unmarshal(f.Data.Values[ti], &s.T); err != nil {
		return s, err
	}
	if vi < 0 || vi >= len(f.Data.Values) {
		return s, nil
	}
	var v []*float64
	if err := json.Unmarshal(f.Data.Values[vi], &v); err != nil {
		return s, err
	}
	if len(v) != len(s.T) {
		return s, fmt.Errorf("%d times, %d values", len(s.T), len(v))
	}
	s.V = make([]float64, len(v))
	for i, p := range v {
		s.V[i] = math.NaN()
		if p != nil {
			s.V[i] = *p
		}
	}
	return s, nil
}

func (g *Grafana) Fetch() (*Data, error) {
	if g.dash == nil || time.Since(g.read) > 10*time.Minute {
		var d struct{ Dashboard *Dashboard }
		req, err := http.NewRequest("GET", g.URL+"/api/dashboards/uid/"+g.UID, nil)
		if err != nil {
			return nil, err
		}
		if _, err = g.do(req, &d); err != nil {
			return nil, err
		}
		if d.Dashboard == nil {
			return nil, fmt.Errorf("no dashboard %s", g.UID)
		}
		g.dash, g.read = d.Dashboard, time.Now()
	}
	d := g.dash
	var panels []*Panel
	for _, p := range d.Panels {
		for _, q := range append([]*Panel{p}, p.Panels...) {
			if q.Type != "row" {
				c := *q // the last answer is still being shown
				c.Series, c.Err = nil, ""
				panels = append(panels, &c)
			}
		}
	}

	type query struct {
		RefID         string          `json:"refId"`
		Datasource    json.RawMessage `json:"datasource"`
		Query         string          `json:"query"`
		IntervalMs    int64           `json:"intervalMs"`
		MaxDataPoints int             `json:"maxDataPoints"`
	}
	span := spanOf(d.Time.From)
	const points = 720 // about one per pixel of the widest graph
	add := func(qs []query, ref string, ds json.RawMessage, q string) []query {
		return append(qs, query{ref, ds, d.variables(q), span.Milliseconds() / points, points})
	}
	var qs []query
	for i, p := range panels {
		for _, t := range p.Targets {
			qs = add(qs, fmt.Sprintf("p%d-%s", i, t.RefID), t.Datasource, t.Query)
		}
	}
	for i, a := range d.Annotations.List {
		if a.Enable && a.Target.Query != "" {
			qs = add(qs, fmt.Sprintf("a%d", i), a.Datasource, a.Target.Query)
		}
	}
	body, err := json.Marshal(map[string]any{"from": d.Time.From, "to": d.Time.To, "queries": qs})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", g.URL+"/api/ds/query", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var res struct {
		Results map[string]struct {
			Error  string
			Frames []frame
		}
	}
	head, err := g.do(req, &res)
	if err != nil {
		return nil, err
	}
	now, err := http.ParseTime(head.Get("Date"))
	if err != nil {
		return nil, fmt.Errorf("no time from Grafana: %w", err)
	}
	loc, err := time.LoadLocation(d.Timezone)
	if err != nil {
		log.Print("time zone: ", err)
		loc = time.UTC
	}
	out := &Data{Panels: map[string]*Panel{}, Now: now.In(loc), To: now.UnixMilli(), From: now.Add(-span).UnixMilli()}
	if out.Refresh, _ = time.ParseDuration(d.Refresh); out.Refresh < 10*time.Second {
		out.Refresh = time.Minute
	}
	for i, p := range panels {
		for _, t := range p.Targets {
			r, ok := res.Results[fmt.Sprintf("p%d-%s", i, t.RefID)]
			if !ok {
				p.Err = "no answer"
			} else if r.Error != "" {
				p.Err = r.Error
			}
			for _, f := range r.Frames {
				s, err := f.series(t.RefID)
				if err != nil {
					p.Err = err.Error()
				} else if len(s.V) > 0 {
					p.Series = append(p.Series, s)
				}
			}
		}
		if p.Err != "" {
			log.Printf("%s: %s", p.Title, p.Err)
		}
		out.Panels[p.Type+"/"+p.Title] = p
	}
	for i, a := range d.Annotations.List {
		for _, f := range res.Results[fmt.Sprintf("a%d", i)].Frames {
			s, err := f.series("")
			if err != nil {
				log.Print(a.Name, ": ", err)
			}
			for _, t := range s.T {
				out.Markers = append(out.Markers, Marker{t, a.IconColor})
			}
		}
	}
	return out, nil
}

// --- the panel's settings ---

// property finds an override for the series with this refId
func (p *Panel) property(ref, id string, into any) bool {
	for _, o := range p.FieldConfig.Overrides {
		var r string
		if o.Matcher.ID != "byFrameRefID" || json.Unmarshal(o.Matcher.Options, &r) != nil || r != ref {
			continue
		}
		for _, q := range o.Properties {
			if q.ID == id {
				return json.Unmarshal(q.Value, into) == nil
			}
		}
	}
	return false
}

func (p *Panel) spanNulls() int64 {
	var ms float64
	if json.Unmarshal(p.FieldConfig.Defaults.Custom.SpanNulls, &ms) != nil {
		return 0
	}
	return int64(ms)
}

func (p *Panel) threshold(v float64) string {
	c := "text"
	for _, s := range p.FieldConfig.Defaults.Thresholds.Steps {
		if s.Value == nil || v >= *s.Value {
			c = s.Color
		}
	}
	return c
}

// text gives the value as Grafana words it: number, unit, colour
func (p *Panel) text(v float64) (num, unit, color string) {
	if math.IsNaN(v) {
		return "–", "", "text"
	}
	f := &p.FieldConfig.Defaults
	color = "text"
	if p.Options.ColorMode == "value" {
		color = p.threshold(v)
	}
	for _, m := range f.Mappings {
		var o struct {
			From, To *float64
			Result   struct{ Text, Color string }
		}
		if m.Type == "range" && json.Unmarshal(m.Options, &o) == nil &&
			(o.From == nil || v >= *o.From) && (o.To == nil || v <= *o.To) {
			return o.Result.Text, "", o.Result.Color
		}
	}
	num, unit = format(v, f.Unit, f.Decimals)
	return
}

func format(v float64, unit string, decimals int) (string, string) {
	if unit == "dtdurations" {
		s := int64(v)
		switch {
		case s >= 86400:
			return fmt.Sprintf("%d d %d h", s/86400, s%86400/3600), ""
		case s >= 3600:
			return fmt.Sprintf("%d h %d min", s/3600, s%3600/60), ""
		case s >= 60:
			return fmt.Sprintf("%d min", s/60), ""
		}
		return fmt.Sprintf("%d s", s), ""
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Trim(s, "-0.") == "" {
		s = strings.TrimPrefix(s, "-")
	}
	u, ok := map[string]string{"celsius": "°C", "percent": "%", "ppm": "ppm", "pressurehpa": "hPa", "dBm": "dBm",
		"velocitykmh": "km/h", "kbytes": "KB", "none": "", "": ""}[unit]
	if !ok {
		u = unit
	}
	return s, u
}
