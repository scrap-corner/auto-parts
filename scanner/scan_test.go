package main

import (
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func ok(*Report) error { return nil }

func has(b []byte, v byte) bool { return strings.IndexByte(string(b), v) >= 0 }

func TestDecode(t *testing.T) {
	for in, want := range map[uint16]string{0x0301: "P0301", 0x0562: "P0562", 0x4123: "C0123", 0x9234: "B1234", 0xC100: "U0100", 0x1ABC: "P1ABC", 0x2463: "P2463"} {
		if got := decodeDTC(byte(in>>8), byte(in)); got != want {
			t.Errorf("%#x: %s, want %s", in, got, want)
		}
	}
	if got := parseDTCs([]byte{2, 3, 1, 0, 0}); len(got) != 1 {
		t.Error("padding read as a code", got)
	}
	if parseDTCs([]byte{5, 3}) != nil {
		t.Error("truncated answer")
	}
}

func TestScan(t *testing.T) {
	r, err := scan(newSim())
	if err != nil || r.VIN == "" || !r.MIL || len(r.Codes) != 4 || *r.KmCleared != 4210 || *r.Coolant != 88 || r.Incomplete != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if r.Codes[0].Severity != "red" || r.Codes[1].Severity != "yellow" {
		t.Error(r.Codes)
	}
}

func TestClear(t *testing.T) {
	s := newSim()
	seen, _ := scan(s)
	saved := false
	before, after, err := clearCodes(s, seen, func(*Report) error { saved = !has(s.sent, 4); return nil }, 0)
	if err != nil || !saved || len(before.Codes) != 4 {
		t.Fatal(before, saved, err)
	}
	if len(after.Codes) != 1 || after.Codes[0].State != "permanent" || after.MIL || after.Incomplete == 0 {
		t.Fatalf("%+v", after)
	}
}

func TestClearRefused(t *testing.T) {
	bad := func(*Report) error { return errors.New("disk") }
	for name, c := range map[string]struct {
		change func(*simCar)
		save   func(*Report) error
		sent   bool
	}{
		"engine running": {func(s *simCar) { s.rpm = 800 }, ok, false},
		"other car":      {func(s *simCar) { s.vin = "JTDXPR0G0DEM00002" }, ok, false},
		"save failed":    {func(s *simCar) {}, bad, false},
		"car rejects":    {func(s *simCar) { s.reject = true }, ok, true},
	} {
		s := newSim()
		seen, _ := scan(s)
		c.change(s)
		_, after, err := clearCodes(s, seen, c.save, 0)
		if err == nil || after != nil || has(s.sent, 4) != c.sent || len(s.stored) != 2 {
			t.Error(name, err, s.sent)
		}
	}
}

func TestAPI(t *testing.T) {
	a := &app{token: "t", dir: t.TempDir(), sim: newSim(), open: openCar}
	h := a.routes("local")
	do := func(path, tok, host, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = host
		r.Header.Set("X-Token", tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if do("/api/scan", "bad", "local", `{"demo":true}`).Code != 403 || do("/api/scan", "t", "evil", `{"demo":true}`).Code != 403 {
		t.Fatal("not protected")
	}
	if b := do("/api/clear", "t", "local", `{"demo":true,"confirm":true}`).Body.String(); !strings.Contains(b, "error") {
		t.Fatal("cleared before a scan", b)
	}
	do("/api/scan", "t", "local", `{"demo":true}`)
	if b := do("/api/clear", "t", "local", `{"demo":true}`).Body.String(); !strings.Contains(b, "error") {
		t.Fatal("cleared without consent", b)
	}
	if b := do("/api/clear", "t", "local", `{"demo":true,"confirm":true}`).Body.String(); !strings.Contains(b, "after") {
		t.Fatal(b)
	}
	if f, _ := os.ReadDir(a.dir); len(f) != 3 {
		t.Fatal("reports saved:", len(f))
	}
}

func TestEveryCodeInBothLanguages(t *testing.T) {
	if len(dtcText) != len(dtcEN) {
		t.Error(len(dtcText), len(dtcEN))
	}
	codes := []string{"P1ABC", "P2463", "B1234"}
	for c := range dtcText {
		codes = append(codes, c)
	}
	for _, k := range codes {
		if c := describe(k, "stored"); c.Title.AR == "" || c.Title.EN == "" || c.Hint.AR == "" || c.Hint.EN == "" || strings.HasPrefix(c.Title.AR, "!") {
			t.Errorf("%s: %+v", k, c)
		}
	}
	var x Text
	if !errors.As(errNoCar, &x) || x.AR == "" || x.EN == "" {
		t.Error("error text")
	}
}
