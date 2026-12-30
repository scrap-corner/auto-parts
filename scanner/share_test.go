package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestShare(t *testing.T) {
	a := &app{token: "t", dir: t.TempDir(), sim: newSim(), open: openCar, lan: func() string { return "" }}
	h := a.routes("local")
	do := func(path, body string) (r struct {
		ID, URL string
		Code    []string
		Seen    bool
		Error   *Text
	}) {
		q := httptest.NewRequest("POST", path, strings.NewReader(body))
		q.Host = "local"
		q.Header.Set("X-Token", "t")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(path, w.Body)
		}
		return r
	}
	if r := do("/api/share", `{}`); r.Error == nil || r.Error.EN != errNoReport.Error() {
		t.Fatal("shared nothing", r)
	}
	do("/api/scan", `{"demo":true}`)
	if r := do("/api/share", `{}`); r.Error == nil || r.Error.EN != errNoNetwork.Error() {
		t.Fatal("no network, but no message", r)
	}
	a.lan = func() string { return "127.0.0.1" }
	r := do("/api/share", `{"lang":"en"}`)
	if r.Error != nil || len(r.Code) < 21 || len(r.Code) != len(r.Code[0]) {
		t.Fatalf("%+v", r)
	}
	defer func() { a.phones.Close() }()
	get := func(url string) (int, string) {
		w, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Body.Close()
		b, _ := io.ReadAll(w.Body)
		return w.StatusCode, string(b)
	}
	base := r.URL[:strings.Index(r.URL, "/r/")]
	for _, p := range []string{"/", "/r/", "/r/0123", "/api/scan", "/api/share/seen", "/fonts/changa-latin.woff2"} {
		if c, _ := get(base + p); c != 404 {
			t.Errorf("%s is open to the network: %d", p, c)
		}
	}
	if do("/api/share/seen", `{"id":"`+r.ID+`"}`).Seen {
		t.Error("seen too early")
	}
	if c, b := get(r.URL); c != 200 || !strings.Contains(b, "P0301") || !strings.Contains(b, "Misfire") || strings.Contains(b, "ZgotmplZ") {
		t.Errorf("%d %.300s", c, b)
	}
	if _, b := get(r.URL + "?l=ar"); !strings.Contains(b, "لقينا 3 كود") {
		t.Errorf("%.300s", b)
	}
	if _, b := get(r.URL + "?l=en"); strings.IndexFunc(strings.Replace(b, "عربي", "", 1), func(c rune) bool { return c >= 0x600 && c < 0x700 }) >= 0 {
		t.Error("Arabic left in the English report")
	}
	if !do("/api/share/seen", `{"id":"`+r.ID+`"}`).Seen {
		t.Error("not marked as seen")
	}
	a.shareMu.Lock()
	a.shares[r.ID].until = time.Now().Add(-time.Second)
	a.shareMu.Unlock()
	if c, _ := get(r.URL); c != 404 {
		t.Error("the link never ends", c)
	}
}
