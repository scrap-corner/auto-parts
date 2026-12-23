// XProg scanner: reads and clears engine fault codes through a J2534 interface.
package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var page string

//go:embed logo.webp
var logo []byte

type app struct {
	mu     sync.Mutex // one conversation with the car at a time
	token  string
	dir    string
	open   func() (Link, error)
	sim    *simCar
	last   *Report
	settle time.Duration

	stepMu sync.Mutex
	step   string // what a full scan is doing now
	pct    int
}

func (a *app) progress(step string, pct int) {
	a.stepMu.Lock()
	defer a.stepMu.Unlock()
	a.step, a.pct = step, pct
}

func (a *app) full(q request) (any, error) {
	a.last = nil
	a.progress("engine", 0)
	if q.Demo {
		a.sim = newSim()
	}
	l, err := a.link(q.Demo)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	rep, err := fullScan(l, a.progress)
	if err != nil {
		return nil, err
	}
	rep.Engine.Demo = q.Demo
	rep.Log = append([]string{}, traceLog...)
	if err := a.write("full-scan", q.Demo, rep); err != nil {
		return nil, because("تم الفحص لكن ما قدرنا نحفظ التقرير", "The scan finished but the report could not be saved", err)
	}
	if !rep.Engine.NoEngine {
		a.last = rep.Engine
	}
	return rep, nil
}

func (a *app) link(demo bool) (Link, error) {
	if demo {
		return a.sim, nil
	}
	return a.open()
}

func (a *app) save(kind string) func(*Report) error {
	return func(r *Report) error { return a.write(kind, r.Demo, r) }
}

func (a *app) write(kind string, demo bool, v any) error {
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	name := time.Now().Format("20060102-150405.000") + "-" + kind
	if demo {
		name += "-demo"
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(a.dir, name+".json"), b, 0o600)
}

type request struct {
	Demo    bool `json:"demo"`
	Confirm bool `json:"confirm"`
}

func (a *app) api(do func(request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q request
		// The token stops other web pages from sending commands to the car.
		if r.Method != "POST" || r.Header.Get("X-Token") != a.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		traceLog = nil
		out, err := do(q)
		if err != nil {
			if len(traceLog) > 0 { // keep the conversation with the car, to find out why
				a.write("failed", q.Demo, map[string]any{"path": r.URL.Path, "error": err.Error(), "log": traceLog})
			}
			var t Text
			if !errors.As(err, &t) {
				t = Text{err.Error(), err.Error()}
			}
			out = map[string]Text{"error": t}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}

func (a *app) scan(q request) (any, error) {
	a.last = nil
	if q.Demo {
		a.sim = newSim()
	}
	l, err := a.link(q.Demo)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	rep, err := scan(l)
	if err != nil {
		return nil, err
	}
	rep.Demo = q.Demo
	if err := a.save("scan")(rep); err != nil {
		return nil, because("تم الفحص لكن ما قدرنا نحفظ التقرير", "The scan finished but the report could not be saved", err)
	}
	a.last = rep
	return rep, nil
}

func (a *app) clear(q request) (any, error) {
	if a.last == nil || a.last.Demo != q.Demo {
		return nil, say("افحص السيارة أولاً قبل المسح.", "Scan the car before clearing.")
	}
	if !q.Confirm {
		return nil, say("لازم توافق قبل المسح.", "You must agree before clearing.")
	}
	l, err := a.link(q.Demo)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	before, after, err := clearCodes(l, a.last, func(r *Report) error { r.Demo = q.Demo; return a.save("before-clear")(r) }, a.settle)
	if err != nil {
		return nil, err
	}
	after.Demo = q.Demo
	a.last = after
	if err := a.save("after-clear")(after); err != nil {
		return nil, because("تم المسح، لكن ما قدرنا نحفظ التقرير الأخير", "Codes were cleared, but the last report could not be saved", err)
	}
	return map[string]any{"before": before, "after": after}, nil
}

func (a *app) routes(host string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/api/scan", a.api(a.scan))
	m.HandleFunc("/api/full", a.api(a.full))
	m.HandleFunc("/api/clear", a.api(a.clear))
	m.HandleFunc("/api/progress", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != a.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		a.stepMu.Lock()
		defer a.stepMu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"step": a.step, "pct": a.pct})
	})
	m.HandleFunc("/logo.webp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/webp")
		w.Write(logo)
	})
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		fmt.Fprint(w, strings.Replace(page, "{{TOKEN}}", a.token, 1))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host { // blocks DNS-rebinding pages from reading the token
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		m.ServeHTTP(w, r)
	})
}

func main() {
	addr := flag.String("addr", "127.0.0.1:47820", "local address")
	quiet := flag.Bool("no-browser", false, "do not open a browser")
	flag.Parse()
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	a := &app{token: hex.EncodeToString(b), dir: filepath.Join(home, "XProg-Reports"), open: openCar, sim: newSim(), settle: 2 * time.Second}
	ln, err := net.Listen("tcp", *addr)
	if err != nil { // port taken: any free one will do
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	url := "http://" + ln.Addr().String()
	fmt.Println("XProg Scan:", url)
	fmt.Println("Reports:", a.dir)
	fmt.Println("Keep this window open. Close it to stop.")
	if !*quiet {
		switch runtime.GOOS {
		case "windows":
			exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		case "darwin":
			exec.Command("open", url).Start()
		}
	}
	fmt.Println(http.Serve(ln, a.routes(ln.Addr().String())))
}
