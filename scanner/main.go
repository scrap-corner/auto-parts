// XProg scanner: reads and clears engine fault codes through a J2534 interface.
package main

import (
	"crypto/rand"
	"embed"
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

//go:embed fonts/*.woff2
var fonts embed.FS

//go:embed logo.webp
var logo []byte

type app struct {
	mu     sync.Mutex // one conversation with the car at a time
	token  string
	dir    string
	open   func() (Link, error)
	sim    *simCar
	last   *FullReport
	settle time.Duration

	liveMu sync.Mutex // guards live
	live   *liveSession

	shareMu sync.Mutex // guards shares and phones
	shares  map[string]*share
	phones  net.Listener  // serves reports to phones on the same Wi-Fi
	lan     func() string // this computer's address there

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
	rep, err := fullScan(l, q.VIN, q.NoVIN, a.progress)
	if err != nil {
		return nil, err
	}
	rep.Engine.Demo = q.Demo
	rep.Log = append([]string{}, traceLog...)
	if err := a.write("full-scan", q.Demo, rep); err != nil {
		return nil, because("تم الفحص لكن ما قدرنا نحفظ التقرير", "The scan finished but the report could not be saved", err)
	}
	a.last = rep
	return rep, nil
}

func (a *app) link(demo bool) (Link, error) {
	if demo {
		return a.sim, nil
	}
	return a.open()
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

	VIN   string `json:"vin"`   // entered by hand, for a car that does not send its own
	NoVIN bool   `json:"noVin"` // go on without a chassis number

	Lang string `json:"lang"` // for the report on the phone
	Live bool   `json:"live"` // share the live data summary
	ID   string `json:"id"`
}

// car wraps work that talks to the car: one job at a time, with its conversation logged.
func (a *app) car(path string, do func(request) (any, error)) func(request) (any, error) {
	return func(q request) (any, error) {
		a.take()
		defer a.mu.Unlock()
		traceLog = nil
		out, err := do(q)
		if err != nil && len(traceLog) > 0 { // keep the conversation, to find out why
			a.write("failed", q.Demo, map[string]any{"path": path, "error": err.Error(), "log": traceLog})
		}
		return out, err
	}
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
		var out any
		var err error
		if q.VIN != "" {
			q.VIN, err = typedVIN(q.VIN)
		}
		if err == nil {
			out, err = do(q)
		}
		if err == errNeedVIN {
			out, err = map[string]bool{"needVIN": true}, nil
		}
		if err != nil {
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
	rep, err := scan(l, q.VIN)
	if err != nil {
		return nil, err
	}
	if rep.VIN == "" && !q.NoVIN {
		return nil, errNeedVIN
	}
	rep.Demo = q.Demo
	if err := a.write("scan", q.Demo, rep); err != nil {
		return nil, because("تم الفحص لكن ما قدرنا نحفظ التقرير", "The scan finished but the report could not be saved", err)
	}
	a.last = &FullReport{Engine: rep, Modules: []Module{}}
	return rep, nil
}

func (a *app) clear(q request) (any, error) {
	if a.last == nil || a.last.Engine.Demo != q.Demo {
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
	before, after, err := clearAll(l, a.last, func(r *FullReport) error {
		r.Engine.Demo = q.Demo
		return a.write("before-clear", q.Demo, r)
	}, a.settle)
	if err != nil {
		return nil, err
	}
	after.Engine.Demo = q.Demo
	after.Log = append([]string{}, traceLog...)
	a.last = after
	if err := a.write("after-clear", q.Demo, after); err != nil {
		return nil, because("تم المسح، لكن ما قدرنا نحفظ التقرير الأخير", "Codes were cleared, but the last report could not be saved", err)
	}
	return map[string]any{"before": before, "after": after}, nil
}

func (a *app) routes(host string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/api/share", a.api(a.share))
	m.HandleFunc("/api/share/seen", a.api(a.shareSeen))
	m.HandleFunc("/api/vin", a.api(func(q request) (any, error) { return map[string]any{"vin": q.VIN, "maker": maker(q.VIN)}, nil }))
	m.HandleFunc("/api/scan", a.api(a.car("/api/scan", a.scan)))
	m.HandleFunc("/api/full", a.api(a.car("/api/full", a.full)))
	m.HandleFunc("/api/clear", a.api(a.car("/api/clear", a.clear)))
	m.HandleFunc("/api/live/start", a.api(a.liveStart))
	m.HandleFunc("/api/live/data", a.api(a.liveData))
	m.HandleFunc("/api/live/stop", a.api(a.liveStop))
	m.HandleFunc("/api/progress", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != a.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		a.stepMu.Lock()
		defer a.stepMu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"step": a.step, "pct": a.pct})
	})
	m.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		http.ServeFileFS(w, r, fonts, r.URL.Path)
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
	// Version 4 could store an AI key. It is no longer used, so do not leave it behind.
	if conf, err := os.UserConfigDir(); err == nil {
		os.Remove(filepath.Join(conf, "XProgScan", "ai-key.txt"))
		os.Remove(filepath.Join(conf, "XProgScan"))
	}
	a := &app{token: hex.EncodeToString(b), dir: filepath.Join(home, "XProg-Reports"), open: openCar, lan: lanAddress, sim: newSim(), settle: 2 * time.Second}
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
