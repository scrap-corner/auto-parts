package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"html/template"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "embed"
)

// The customer takes the report on their phone: the screen shows a QR code, and the phone opens
// the report from this computer over the same Wi-Fi. Only that one page can be reached from the
// network, at an address nobody can guess, for half an hour.

//go:embed phone.html
var phonePage string

const shareLife = 30 * time.Minute

type share struct {
	page  map[string][]byte // by language
	first string
	until time.Time
	seen  bool
}

var (
	errNoReport  = say("ما فيه تقرير. افحص السيارة أولاً.", "There is no report yet. Scan the car first.")
	errNoNetwork = say("الكمبيوتر مش موصول بالواي فاي. وصّله بنفس الواي فاي اللي عليه التلفون، وحاول مرة ثانية.", "This computer is not on a Wi-Fi network. Connect it to the same Wi-Fi as the phone, then try again.")
)

// lanAddress is this computer's own address on the local network, or empty.
func lanAddress() string {
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil { // picks a route, sends nothing
		ip := c.LocalAddr().(*net.UDPAddr).IP
		c.Close()
		if ip.IsPrivate() {
			return ip.String()
		}
	}
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

// phoneAddress starts the small server for phones when it is first needed.
func (a *app) phoneAddress() (string, error) {
	ip := a.lan()
	if ip == "" {
		return "", errNoNetwork
	}
	if a.phones != nil {
		if at := a.phones.Addr().String(); strings.HasPrefix(at, ip+":") {
			return at, nil
		}
		a.phones.Close() // the computer moved to another network
		a.phones = nil
	}
	ln, err := net.Listen("tcp4", ip+":47821")
	if err != nil {
		ln, err = net.Listen("tcp4", ip+":0")
	}
	if err != nil {
		return "", because("ما قدرنا نفتح التقرير للتلفون", "The report could not be opened for phones", err)
	}
	a.phones = ln
	s := &http.Server{Handler: http.HandlerFunc(a.servePhone), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second}
	go s.Serve(ln)
	return ln.Addr().String(), nil
}

func (a *app) servePhone(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutPrefix(r.URL.Path, "/r/")
	a.shareMu.Lock()
	s := a.shares[id]
	if !ok || s == nil || time.Now().After(s.until) || r.Method != "GET" {
		a.shareMu.Unlock()
		http.NotFound(w, r)
		return
	}
	s.seen = true
	page, found := s.page[r.URL.Query().Get("l")]
	if !found {
		page = s.page[s.first]
	}
	a.shareMu.Unlock()
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:")
	if r.URL.Query().Has("save") {
		h.Set("Content-Disposition", `attachment; filename="XProg-Report.html"`)
	}
	w.Write(page)
}

// share makes the page for phones and its QR code.
func (a *app) share(q request) (any, error) {
	a.take()
	defer a.mu.Unlock()
	var full *FullReport
	var live *liveView
	if q.Live {
		a.liveMu.Lock()
		s := a.live
		a.liveMu.Unlock()
		if s != nil {
			v := s.snapshot()
			live = &v
		}
	} else {
		full = a.last
	}
	if full == nil && live == nil {
		return nil, errNoReport
	}
	s := &share{page: map[string][]byte{}, first: "ar", until: time.Now().Add(shareLife)}
	if q.Lang == "en" {
		s.first = "en"
	}
	for _, l := range []string{"ar", "en"} {
		b, err := phoneReport(l, full, live)
		if err != nil {
			return nil, err
		}
		s.page[l] = b
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(b)
	a.shareMu.Lock()
	defer a.shareMu.Unlock()
	at, err := a.phoneAddress()
	if err != nil {
		return nil, err
	}
	for k, old := range a.shares {
		if time.Now().After(old.until) {
			delete(a.shares, k)
		}
	}
	if a.shares == nil {
		a.shares = map[string]*share{}
	}
	a.shares[id] = s
	url := "http://" + at + "/r/" + id
	code, err := qrCode(url)
	if err != nil {
		return nil, err
	}
	rows := make([]string, len(code))
	for y, row := range code {
		for _, d := range row {
			rows[y] += map[bool]string{true: "1", false: "0"}[d]
		}
	}
	return map[string]any{"id": id, "url": url, "code": rows}, nil
}

// shareSeen tells the screen that a phone has opened the report.
func (a *app) shareSeen(q request) (any, error) {
	a.shareMu.Lock()
	defer a.shareMu.Unlock()
	s := a.shares[q.ID]
	return map[string]bool{"seen": s != nil && s.seen}, nil
}

func fixed(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) }

type phoneCode struct {
	Code, Title, State, Level, Tag, Meaning, Type, Advice string
	Causes, Checks                                        []string
	General                                               bool
}

type phoneSystem struct {
	Name, ID, Note string
	Codes          []phoneCode
}

type phoneValue struct{ Name, Value, Unit, Min, Max, Level, Tag, Note string }

func phoneReport(lang string, full *FullReport, live *liveView) ([]byte, error) {
	t := func(x Text) string {
		if lang == "en" {
			return x.EN
		}
		return x.AR
	}
	level := map[string]Text{"red": {"أصلح الآن", "Fix now"}, "yellow": {"انتبه", "Attention"}, "green": {"طبيعي", "Normal"}}
	state := map[string]Text{"active": {"موجود الآن", "Active now"}, "stored": {"مسجل", "Stored"}, "pending": {"مبدئي، لم يتأكد", "Pending, not confirmed"}, "permanent": {"دائم", "Permanent"}}
	d := map[string]any{"L": func(ar, en string) string { return t(Text{ar, en}) }}
	list := func(cs []Code) (out []phoneCode) {
		at := map[string]int{}
		for _, c := range cs {
			if i, ok := at[c.Code]; ok { // stored and permanent at once
				out[i].State += t(Text{"، ", ", "}) + t(state[c.State])
				continue
			}
			at[c.Code] = len(out)
			p := phoneCode{Code: c.Code, Title: t(c.Title), State: t(state[c.State]), Level: c.Severity, Tag: t(level[c.Severity]), Meaning: t(c.Explain.Meaning), Advice: t(c.Explain.Advice), General: !c.Explain.Exact}
			if c.Explain.Type != nil {
				p.Type = t(*c.Explain.Type)
			}
			for _, x := range c.Explain.Causes {
				p.Causes = append(p.Causes, t(x))
			}
			for _, x := range c.Explain.Checks {
				p.Checks = append(p.Checks, t(x))
			}
			out = append(out, p)
		}
		return out
	}
	v := struct {
		Lang, Other, Dir, Title, VIN, Maker, Time string
		Typed, Demo, Scan, Battery                bool
		Systems, Fine                             []phoneSystem
		Values                                    []phoneValue
		Arabic, Latin                             template.URL
		Logo                                      template.URL
	}{Lang: lang, Other: "en", Dir: "rtl"}
	if lang == "en" {
		v.Other, v.Dir = "ar", "ltr"
	}
	if live != nil {
		v.Title = t(Text{"ملخص القراءات المباشرة", "Live data summary"})
		v.VIN, v.Typed, v.Maker, v.Demo, v.Time = live.VIN, live.Typed, t(live.Maker), live.Demo, time.Now().Format("2006-01-02 15:04")
		for _, i := range live.Items {
			if i.Min == nil {
				continue
			}
			p := phoneValue{Name: t(i.Name), Unit: t(i.Unit), Level: i.Level, Tag: t(level[i.Level]), Value: "–", Min: fixed(*i.Min, i.Digits), Max: fixed(*i.Max, i.Digits)}
			if i.Value != nil {
				p.Value = fixed(*i.Value, i.Digits)
			}
			if i.Note != nil {
				p.Note = t(*i.Note)
			}
			v.Values = append(v.Values, p)
		}
	} else {
		e := full.Engine
		v.Scan, v.VIN, v.Typed, v.Maker, v.Demo, v.Time = true, e.VIN, e.VINTyped, t(e.Maker), e.Demo, e.Time
		count := map[string]bool{}
		read := !e.NoEngine
		add := func(name, id string, cs []Code, ok bool) {
			s := phoneSystem{Name: name, ID: id, Codes: list(cs)}
			for _, c := range cs {
				count[c.Code] = true
				v.Battery = v.Battery || len(c.Code) == 5 && c.Code >= "P0560" && c.Code <= "P0563"
			}
			switch {
			case !ok:
				s.Note = t(Text{"ما قدرنا نقرأ أعطاله", "Its faults could not be read"})
				v.Systems = append(v.Systems, s)
			case len(cs) == 0:
				v.Fine = append(v.Fine, s)
			default:
				v.Systems = append(v.Systems, s)
			}
		}
		add(t(Text{"المكينة والانبعاثات", "Engine and emissions"}), "", e.Codes, !e.NoEngine)
		for _, want := range []bool{true, false} { // computers with faults first
			for _, m := range full.Modules {
				if (len(m.Codes) > 0) == want {
					id := m.ID
					if m.Unknown {
						id = ""
					}
					add(t(m.Name), id, m.Codes, m.Read)
					read = read || m.Read
				}
			}
		}
		n := len(count)
		switch {
		case n == 0 && !read:
			v.Title = t(Text{"ما قدرنا نقرأ الأعطال", "Faults could not be read"})
		case n == 0:
			v.Title = t(Text{"لا توجد أعطال مسجلة", "No fault codes stored"})
		case n == 1:
			v.Title = t(Text{"لقينا كود واحد", "1 code found"})
		default:
			v.Title = t(Text{"لقينا ", ""}) + fixed(float64(n), 0) + t(Text{" كود", " codes found"})
		}
	}
	url := func(kind string, b []byte) template.URL {
		return template.URL("data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(b))
	}
	ar, _ := fonts.ReadFile("fonts/changa-arabic.woff2")
	la, _ := fonts.ReadFile("fonts/changa-latin.woff2")
	v.Arabic, v.Latin, v.Logo = url("font/woff2", ar), url("font/woff2", la), url("image/webp", logo)
	p, err := template.New("").Funcs(d).Parse(phonePage)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = p.Execute(&b, v)
	return b.Bytes(), err
}
