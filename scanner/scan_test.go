package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func init() {
	probeWait, verifyWait, listenTime = 8*time.Millisecond, 20*time.Millisecond, 100*time.Millisecond
}

func ok(*FullReport) error { return nil }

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
	before, after, err := clearAll(s, &FullReport{Engine: seen}, func(*FullReport) error { saved = !has(s.sent, 4); return nil }, 0)
	if err != nil || !saved || len(before.Engine.Codes) != 4 {
		t.Fatal(before, saved, err)
	}
	if e := after.Engine; len(e.Codes) != 1 || e.Codes[0].State != "permanent" || e.MIL || e.Incomplete == 0 {
		t.Fatalf("%+v", after)
	}
}

func TestClearRefused(t *testing.T) {
	bad := func(*FullReport) error { return errors.New("disk") }
	for name, c := range map[string]struct {
		change func(*simCar)
		save   func(*FullReport) error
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
		_, after, err := clearAll(s, &FullReport{Engine: seen}, c.save, 0)
		if err == nil || after != nil || has(s.sent, 4) != c.sent || len(s.stored) != 2 {
			t.Error(name, err, s.sent)
		}
	}
}

func TestAPI(t *testing.T) {
	a := &app{token: "t", dir: t.TempDir(), conf: t.TempDir(), sim: newSim(), open: openCar}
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

func TestParseModule(t *testing.T) {
	for name, c := range map[string]struct {
		in   []byte
		want string
		ok   bool
	}{
		"uds":           {[]byte{0x59, 2, 0xFF, 0x40, 0x35, 0x13, 9}, "C0035-13 active", true},
		"uds pending":   {[]byte{0x59, 2, 0xFF, 0xC1, 0, 0x87, 4}, "U0100-87 pending", true},
		"uds not run":   {[]byte{0x59, 2, 0xFF, 0x40, 0x35, 0x13, 0x50}, "", true},
		"uds clean":     {[]byte{0x59, 2, 0xFF}, "", true},
		"uds cut":       {[]byte{0x59, 2, 0xFF, 0x40, 0x35}, "", false},
		"kwp":           {[]byte{0x58, 1, 0x91, 0x23, 0x60}, "B1123 stored", true},
		"count":         {[]byte{0x53, 1, 0x55, 1}, "C1501 stored", true},
		"count clean":   {[]byte{0x53, 0}, "", true},
		"count unknown": {[]byte{0x53, 0x80, 0, 0}, "", false},
		"refused":       {[]byte{0x7F, 0x19, 0x7F}, "", false},
		"silent":        {nil, "", false},
	} {
		codes, ok := parseModule(c.in, false)
		got := ""
		for _, k := range codes {
			got += k.Code + " " + k.State
		}
		if ok != c.ok || got != c.want {
			t.Errorf("%s: %q %v", name, got, ok)
		}
	}
}

func TestDiscover(t *testing.T) {
	t.Parallel()
	c := &simCAN{sent: map[uint32]int{}}
	got, _, err := discover(c, false, "Toyota", func(int) {})
	if err != nil || len(got) != len(simModules) {
		t.Fatal(got, err)
	}
	for _, a := range got {
		if _, ok := simModules[a]; !ok {
			t.Errorf("wrong pair %+v", a)
		}
	}
	if c.sent[0x720] != 0 || c.sent[0x7DF] != 0 {
		t.Error("spoke on an address in use")
	}
}

func TestFullScan(t *testing.T) {
	t.Parallel()
	s := newSim()
	r, err := fullScan(s, func(string, int) {})
	if err != nil {
		t.Fatal(err)
	}
	read, n := 0, 0
	for _, m := range r.Modules {
		if m.Read {
			read++
		}
		n += len(m.Codes)
		if m.ID == "7B0" && (m.Name.EN != "Brakes (ABS)" || m.Codes[0].Severity != "red") {
			t.Errorf("%+v", m)
		}
	}
	if len(r.Modules) != 6 || read != 5 || n != 5 || has(s.sent, 4) {
		t.Error(len(r.Modules), read, n)
	}
	s.speed = 5
	if _, err := fullScan(s, func(string, int) {}); err != errMoving {
		t.Error(err)
	}
}

func TestLegacy(t *testing.T) {
	got := legacy(3, []Reply{{0x10, []byte{0x43, 3, 1, 4, 0x20, 1, 0x71}}, {0x10, []byte{0x43, 5, 0x62, 0, 0, 0, 0}}, {0x18, []byte{0x43, 0, 0, 0, 0, 0, 0}}})
	if len(got) != 2 || len(parseDTCs(got[0].Data[1:])) != 4 || len(parseDTCs(got[1].Data[1:])) != 0 {
		t.Error(got)
	}
	var ms []Reply
	for i, p := range []string{"\x00\x00\x00J", "TDXP", "R0G0", "DEM0", "0001"} {
		ms = append(ms, Reply{0x10, append([]byte{0x49, 2, byte(i + 1)}, p...)})
	}
	if v := legacy(9, ms); len(v) != 1 || validVIN(v[0].Data[3:]) != "JTDXPR0G0DEM00001" {
		t.Error(v)
	}
}

func TestQuestions(t *testing.T) {
	has := func(qs []question, q question) bool {
		for _, x := range qs {
			if x == q {
				return true
			}
		}
		return false
	}
	if !has(questions(false, "BMW", true), question{0x6F1, 0x12, 0xF1}) || !has(questions(false, "General Motors", false), question{0x24B, -1, -1}) {
		t.Error("brand addresses missing")
	}
	if has(questions(false, "", false), question{0x640, -1, -1}) || !has(questions(false, "", true), question{0x640, -1, -1}) {
		t.Error("wide search must need a quiet bus")
	}
	for _, b := range []string{"", "BMW", "Toyota"} {
		if has(questions(false, b, true), question{0x7DF, -1, -1}) {
			t.Error("broadcast address probed")
		}
	}
}

func TestMakers(t *testing.T) {
	for v, want := range map[string]string{"1C4": "chrysler", "2C3": "chrysler", "WBA": "bmw", "KNA": "hyundai", "JN1": "nissan", "1G1": "gm", "WVW": "vw", "WDD": "", "6T1": "toyota"} {
		if m := maker(v + "00000000000000"); m.EN == "" || family(m.EN) != want {
			t.Error(v, m, family(m.EN))
		}
	}
}

func TestClearEveryComputer(t *testing.T) {
	t.Parallel()
	s := newSim()
	seen, err := fullScan(s, func(string, int) {})
	if err != nil {
		t.Fatal(err)
	}
	s.asked = nil
	saved := false
	before, after, err := clearAll(s, seen, func(*FullReport) error {
		for _, p := range s.asked {
			if p[0] == 0x14 || p[0] == 4 {
				t.Error("cleared before saving")
			}
		}
		saved = !has(s.sent, 4)
		return nil
	}, 0)
	if err != nil || !saved || len(before.Modules) != 6 {
		t.Fatal(err, saved)
	}
	for _, m := range after.Modules {
		want, codes := "", 0
		switch m.ID {
		case "7B0", "7E0", "750/40": // the first only clears in the extended session
			want = clearDone
		case "7A1":
			want, codes = clearRefused, 1
		}
		if m.Clear != want || len(m.Codes) != codes {
			t.Errorf("%s: %q %d", m.ID, m.Clear, len(m.Codes))
		}
	}
	if s.session != 1 || after.EngineClear != clearDone {
		t.Error(s.session, after.EngineClear)
	}
	for _, p := range s.asked {
		if (p[0] == 0x14 || p[0] == 4) && saved == false {
			t.Error("not saved")
		}
	}
	s.speed = 5
	n := len(s.asked)
	if _, _, err := clearAll(s, seen, ok, 0); err != errMoving || len(s.asked) != n {
		t.Error("cleared while moving", err)
	}
}

func TestExplain(t *testing.T) {
	var sent, auth string
	status, stop := 200, "end_turn"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent, auth = string(b), r.Header.Get("Authorization")
		if status != 200 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			w.Write([]byte(`{"type":"error","error":{"type":"x","message":"no"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		ans, _ := json.Marshal(`{"summary":"S","faults":[{"code":"P0301","module":"engine","meaning":"M","causes":["a"],"checks":["b"],"urgency":"soon","sure":true}],"names":[]}`)
		for _, e := range []string{
			`{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"x","content":[],"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":` + string(ans) + `}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"` + stop + `"},"usage":{"output_tokens":5}}`,
			`{"type":"message_stop"}`,
		} {
			var k struct{ Type string }
			json.Unmarshal([]byte(e), &k)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", k.Type, e)
		}
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_API_KEY", "")
	a := &app{conf: t.TempDir(), aiOpts: []option.RequestOption{option.WithBaseURL(srv.URL), option.WithMaxRetries(0)}}
	if _, err := a.explain(request{}); err == nil {
		t.Error("explained nothing")
	}
	eng, _ := scan(newSim())
	m := Module{ID: "7B0", Name: Text{"x", "Brakes (ABS)"}, Codes: []Code{moduleCode(0x40, 0x35, 0x13, 9, true)}}
	a.last = &FullReport{Engine: eng, Modules: []Module{m}}
	if _, err := a.explain(request{}); err != errNoKey {
		t.Error(err)
	}
	if _, err := a.setKey(request{Key: "short"}); err == nil {
		t.Error("bad key saved")
	}
	if _, err := a.setKey(request{Key: " sk-ant-test-000000000000 "}); err != nil {
		t.Fatal(err)
	}
	out, err := a.explain(request{Lang: "en"})
	if err != nil || out.(*Explanation).Faults[0].Code != "P0301" {
		t.Fatal(out, err)
	}
	if auth != "Bearer sk-ant-test-000000000000" || strings.Contains(sent, a.last.Engine.VIN) || !strings.Contains(sent, "C0035-13") || !strings.Contains(sent, `"json_schema"`) || !strings.Contains(sent, "simple English") {
		t.Error("wrong request", auth, a.last.Engine.VIN, sent)
	}
	stop = "max_tokens"
	if _, err := a.explain(request{}); err != errNoAnswer {
		t.Error("used a cut answer", err)
	}
	for code, want := range map[int]error{401: errBadKey, 402: errCredit, 429: errBusyAI, 529: errBusyAI} {
		status = code
		if _, err := a.explain(request{}); err != want {
			t.Error(code, err)
		}
	}
	srv.Close()
	if _, err := a.explain(request{}); err != errOffline {
		t.Error(err)
	}
}
