package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func liveCar(change func(v *virtual)) *virtual {
	v := car("JTDXPR0G0DEM00001", uds(0x7E0, 0x7E8, ""), uds(0x7E1, 0x7E9, ""))
	v.running = true
	eng := &v.ecus[0]
	for p := 0; p < 256; p++ {
		if d := v.simCar.live(Addr{Tx: 0x7E0}, []byte{1, byte(p)}); d[0] == 0x41 {
			eng.ask["01"+hexed([]byte{byte(p)})] = hexed(d)
		}
		if d := v.simCar.live(Addr{Tx: 0x7E1}, []byte{1, byte(p)}); d[0] == 0x41 {
			v.ecus[1].ask["01"+hexed([]byte{byte(p)})] = hexed(d)
		}
	}
	if change != nil {
		change(v)
	}
	return v
}

// watch runs live data for a short time and returns what the page would show.
func watch(t *testing.T, v Link) (map[string]reading, error) {
	t.Helper()
	s, err := newLive(v, "", false)
	if err != nil {
		return nil, err
	}
	time.AfterFunc(150*time.Millisecond, s.end)
	err = s.run()
	out := map[string]reading{}
	for _, r := range s.snapshot().Items {
		out[r.Key] = r
	}
	b, jerr := json.Marshal(s.snapshot())
	if jerr != nil || strings.Contains(string(b), "NaN") {
		t.Fatal(jerr)
	}
	return out, err
}

func TestLiveFormulas(t *testing.T) {
	for _, c := range []struct {
		pid  byte
		data []byte
		want float64
	}{
		{0x04, []byte{255}, 100}, {0x05, []byte{0}, -40}, {0x06, []byte{0}, -100}, {0x06, []byte{128}, 0}, {0x07, []byte{255}, 99.22},
		{0x0A, []byte{255}, 765}, {0x0C, []byte{0x1A, 0xF8}, 1726}, {0x0E, []byte{0}, -64}, {0x10, []byte{255, 255}, 655.35},
		{0x23, []byte{255, 255}, 655350}, {0x3C, []byte{255, 255}, 6513.5}, {0x44, []byte{0x80, 0}, 1}, {0x5E, []byte{255, 255}, 3276.75},
	} {
		if got := standard[c.pid].calc(c.data); math.Abs(got-c.want) > 0.01 {
			t.Errorf("%02X % X = %v, want %v", c.pid, c.data, got, c.want)
		}
	}
	for _, p := range order {
		if it := standard[p]; it.calc == nil || it.size == 0 || it.key == "" || it.name.AR == "" || it.name.EN == "" {
			t.Errorf("%02X is incomplete", p)
		}
	}
	if len(order) != len(standard) {
		t.Error("a value is missing from the order")
	}
}

func TestOxygenPositions(t *testing.T) {
	a, _ := oxygen(map[byte]bool{0x13: true, 0x18: true})
	b, _ := oxygen(map[byte]bool{0x1D: true, 0x16: true})
	c, p := oxygen(map[byte]bool{0x13: true, 0x14: true, 0x34: true})
	if a[0].key != "o221" || b[0].key != "o221" || len(c) != 1 || p[0] != 0x34 {
		t.Error(a, b, c, p)
	}
}

func TestLiveLevels(t *testing.T) {
	set := func(p, d string) func(*virtual) {
		return func(v *virtual) { v.ecus[0].ask["01"+p] = "41" + p + d }
	}
	for name, c := range map[string]struct {
		change     func(*virtual)
		key, level string
	}{
		"overheating":     {set("05", "A5"), "coolant", "red"},
		"warm":            {set("05", "82"), "coolant", "green"},
		"cold":            {set("05", "50"), "coolant", ""},
		"lean":            {func(v *virtual) { set("05", "82")(v); set("07", "A8")(v) }, "mix1", "red"},
		"lean while cold": {func(v *virtual) { set("05", "50")(v); set("07", "A8")(v) }, "mix1", ""},
		"normal mixture":  {func(v *virtual) { set("05", "82")(v); set("07", "82")(v) }, "mix1", "green"},
		"charging":        {nil, "volts", "green"},
	} {
		got, err := watch(t, liveCar(c.change))
		if err != nil {
			t.Fatal(name, err)
		}
		if r := got[c.key]; r.Value == nil || r.Level != c.level {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestLiveGearbox(t *testing.T) {
	got, err := watch(t, liveCar(nil))
	if err != nil || got["ratio"].Value == nil || math.Abs(*got["ratio"].Value-3.1) > 0.01 {
		t.Fatalf("%v %+v", err, got["ratio"])
	}
	if got["perkm"].Value != nil {
		t.Error("engine speed against road speed shown while standing")
	}
	got, _ = watch(t, liveCar(func(v *virtual) { v.ecus[1].ask["01A4"] = "41A400000000" }))
	if _, ok := got["ratio"]; ok {
		t.Error("a ratio the car does not report was shown")
	}
	got, _ = watch(t, liveCar(func(v *virtual) { v.ecus[0].ask["010D"] = "410D32"; v.ecus[0].ask["010C"] = "410C1F40" }))
	if r := got["perkm"]; r.Value == nil || *r.Value != 40 {
		t.Errorf("%+v", r)
	}
}

func TestGearboxTemperature(t *testing.T) {
	long := func(n int, last string) string { return strings.Repeat("00", n-1) + last }
	for name, c := range map[string]struct {
		vin    string
		a      Addr
		q, d   string
		want   float64
		level  string
		absent bool
	}{
		"toyota":                {"JTDXPR0G0DEM00001", Addr{0x7E0, 0x7E8, -1, -1, false}, "2182", "7D007F00", 85, "green", false},
		"toyota hot":            {"JTDXPR0G0DEM00001", Addr{0x7E0, 0x7E8, -1, -1, false}, "2182", "B4007F00", 140, "red", false},
		"toyota, other address": {"JTDXPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "2182", "B400", 140, "", false},
		"ford":                  {"1FTXPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "221E1C", "0780", 120, "yellow", false},
		"ford in frost":         {"1FTXPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "221E1C", "FF60", -10, "", false},
		"gm":                    {"1G1XPR0G0DEM00001", Addr{0x7E2, 0x7EA, -1, -1, false}, "221940", "78", 80, "green", false},
		"honda":                 {"1HGXPR0G0DEM00001", Addr{0x18DA1DF1, 0x18DAF11D, -1, -1, true}, "222201", long(27, "82"), 90, "green", false},
		"honda, short":          {"1HGXPR0G0DEM00001", Addr{0x18DA1DF1, 0x18DAF11D, -1, -1, true}, "222201", long(20, "82"), 0, "", true},
		"subaru":                {"4S3XPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "221017", "8C", 90, "", false},
		"nissan":                {"1N4XPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "223048", "B4", 140, "", false},
		"bmw":                   {"WBAXPR0G0DEM00001", Addr{0x6F1, 0x618, 0x18, 0xF1, false}, "225712", "007D", 85, "", false},
		"mercedes":              {"WDDXPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "2130", long(12, "82"), 80, "", false},
		"mercedes, empty":       {"WDDXPR0G0DEM00001", Addr{0x7E1, 0x7E9, -1, -1, false}, "2130", long(12, "00"), 0, "", true},
	} {
		got, err := watch(t, liveCar(func(v *virtual) {
			v.vin = c.vin
			answer := fmt.Sprintf("%X", unhex(c.q)[0]+0x40) + c.q[2:] + c.d
			for i := range v.ecus {
				if v.ecus[i].Addr == c.a {
					v.ecus[i].ask[c.q] = answer
					return
				}
			}
			v.ecus = append(v.ecus, ecu{Addr: c.a, ask: map[string]string{c.q: answer}})
		}))
		r, ok := got["gearoil"]
		if err != nil || ok == c.absent {
			t.Errorf("%s: %v %+v", name, err, r)
			continue
		}
		if ok && (r.Value == nil || math.Abs(*r.Value-c.want) > 0.01 || r.Level != c.level) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// Every maker-specific value must be complete, and must only read.
func TestGearboxItems(t *testing.T) {
	for f, items := range gearboxItems {
		for _, it := range items {
			if it.addr.Rx == 0 || it.size == 0 || it.hi <= it.lo || it.name.AR == "" || it.part != "gearbox" || (it.req[0] != 0x22 && it.req[0] != 0x21) {
				t.Errorf("%s %s % X", f, it.key, it.req)
			}
		}
	}
}

func TestLiveCableOut(t *testing.T) {
	probe := liveCar(nil)
	if _, err := newLive(probe, "", false); err != nil {
		t.Fatal(err)
	}
	for n := 1; n < probe.calls+30; n++ {
		v := liveCar(nil)
		v.cutAt = n
		if _, err := watch(t, v); err == nil {
			t.Fatal("cut at", n, "was not noticed")
		}
	}
}

func TestLiveCarGoesQuiet(t *testing.T) {
	v := liveCar(nil)
	s, err := newLive(v, "", false)
	if err != nil {
		t.Fatal(err)
	}
	v.ecus = nil
	if err := s.run(); err != errLiveGone {
		t.Fatal(err)
	}
	v.wide = false
	if _, err := newLive(&virtual{simCar: &simCar{}}, "", false); err != errNoLive {
		t.Fatal("a car without live data:", err)
	}
}

// Live data must never clear, write or change a session.
func TestLiveOnlyReads(t *testing.T) {
	v := liveCar(nil)
	v.watch = func(p []byte) []byte {
		if p[0] != 1 && p[0] != 0x21 && p[0] != 0x22 {
			t.Errorf("sent % X", p)
		}
		return nil
	}
	if _, err := watch(t, v); err != nil {
		t.Fatal(err)
	}
}

func TestLiveAPI(t *testing.T) {
	dir := t.TempDir()
	a := &app{token: "t", dir: dir, sim: newSim(), open: openCar}
	h := a.routes("local")
	do := func(path string) (r liveView) {
		q := httptest.NewRequest("POST", path, strings.NewReader(`{"demo":true}`))
		q.Host = "local"
		q.Header.Set("X-Token", "t")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(path, w.Body)
		}
		return r
	}
	if r := do("/api/live/start"); r.Error != nil || len(r.Items) < 15 {
		t.Fatalf("%+v", r)
	}
	time.Sleep(300 * time.Millisecond)
	if r := do("/api/live/data"); r.Ended || r.Items[0].Value == nil {
		t.Fatalf("%+v", r)
	}
	do("/api/live/start") // a reloaded page starts again without waiting
	time.Sleep(5 * time.Millisecond)
	do("/api/scan") // and a scan ends live data by itself
	if r := do("/api/live/data"); !r.Ended || r.Error != nil {
		t.Fatalf("%+v", r)
	}
	if r := do("/api/live/stop"); !r.Ended {
		t.Fatal("still running")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*-live-demo.json"))
	if len(files) != 2 {
		t.Fatal(files)
	}
	if b, _ := os.ReadFile(files[0]); !strings.Contains(string(b), `"everySecond"`) {
		t.Error("no series saved")
	}

	old := pageGone
	pageGone = 30 * time.Millisecond
	defer func() { pageGone = old }()
	do("/api/live/start")
	a.liveMu.Lock()
	s := a.live
	a.liveMu.Unlock()
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
		t.Error("kept reading after the page closed")
	}
}
