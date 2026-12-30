package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const typedOne = "JN1XPR0G0DEM00002"

// A car that keeps its chassis number to itself: the page is asked, then a typed number or
// going on without one gives a report, and clearing still works.
func TestCarWithoutVIN(t *testing.T) {
	p, v, l := probeWait, verifyWait, listenTime
	probeWait, verifyWait, listenTime = time.Millisecond, 10*time.Millisecond, 20*time.Millisecond
	defer func() { probeWait, verifyWait, listenTime = p, v, l }()
	car := newSim()
	car.vin = ""
	a := &app{token: "t", dir: t.TempDir(), open: func() (Link, error) { return car, nil }}
	h := a.routes("local")
	do := func(path, body string) map[string]json.RawMessage {
		q := httptest.NewRequest("POST", path, strings.NewReader(body))
		q.Host = "local"
		q.Header.Set("X-Token", "t")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		var r map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(path, w.Body)
		}
		return r
	}
	for _, p := range []string{"/api/scan", "/api/full", "/api/live/start"} {
		car.running = p == "/api/live/start"
		if r := do(p, `{}`); string(r["needVIN"]) != "true" {
			t.Errorf("%s did not ask for the number: %s", p, r)
		}
		if r := do(p, `{"vin":"JN1OOO"}`); r["error"] == nil {
			t.Errorf("%s took a bad number", p)
		}
		if r := do(p, `{"noVin":true}`); r["error"] != nil || r["needVIN"] != nil {
			t.Errorf("%s did not go on: %s", p, r)
		}
		do("/api/live/stop", `{}`)
	}
	car.running = true
	var live liveView
	b, _ := json.Marshal(do("/api/live/start", `{"vin":"`+typedOne+`"}`))
	if json.Unmarshal(b, &live); live.VIN != typedOne || !live.Typed || live.Maker.EN == "" {
		t.Errorf("%+v", live)
	}
	do("/api/live/stop", `{}`)
	car.running = false

	var e Report
	json.Unmarshal(do("/api/full", `{"vin":" jn1xpr0g0 dem00002 "}`)["engine"], &e)
	if e.VIN != typedOne || !e.VINTyped || !strings.Contains(e.Maker.EN, "Nissan") {
		t.Fatalf("%+v", e)
	}
	r := do("/api/clear", `{"confirm":true}`)
	if r["error"] != nil {
		t.Fatalf("not cleared: %s", r)
	}
	var after FullReport
	json.Unmarshal(r["after"], &after)
	if after.Engine.VIN != typedOne || !after.Engine.VINTyped {
		t.Errorf("the number was lost: %+v", after.Engine)
	}
}

func TestTypedVINYieldsToTheCar(t *testing.T) {
	car := newSim()
	car.vin = ""
	seen, err := scan(car, typedOne)
	if err != nil {
		t.Fatal(err)
	}
	car.vin = "JTDXPR0G0DEM00001" // another car, or a mistyped number
	if _, _, err := clearAll(car, &FullReport{Engine: seen}, func(*FullReport) error { return nil }, 0); err != errOtherCar || car.cleared {
		t.Fatal("cleared a car with another number", err)
	}
	if r, _ := scan(car, typedOne); r.VIN != car.vin || r.VINTyped {
		t.Fatalf("%+v", r)
	}
}
