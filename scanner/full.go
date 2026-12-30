package main

import (
	"fmt"
	"strings"
	"time"
)

// Addr is one car computer's diagnostic address pair. Ext is the extra address byte of the
// request and RxExt that of the answer, or -1. Wide means 29-bit addresses.
type Addr struct {
	Tx, Rx     uint32
	Ext, RxExt int
	Wide       bool
}

type canFrame struct {
	ID   uint32
	Data []byte
}

// rawCAN sends and receives single frames.
type rawCAN interface {
	Send(id uint32, data []byte) error
	Recv(d time.Duration) ([]canFrame, error)
}

// Bus is a Link that can also reach each computer on its own.
type Bus interface {
	Link
	CAN() bool
	Wide() bool        // the car answered on 29-bit addresses
	Functional() error // go back to talking to all emissions computers, as Request needs
	Raw(wide bool, use func(rawCAN) error) error
	Ask(a Addr, payload []byte) ([]byte, error)
}

type Module struct {
	ID    string `json:"id"`
	Name  Text   `json:"name"`
	Read  bool   `json:"read"`
	Codes []Code `json:"codes"`

	Unknown bool   `json:"unknown,omitempty"` // Name is only an address
	Reports string `json:"reports,omitempty"` // the name the computer gave for itself
	Clear   string `json:"clear,omitempty"`
	Refusal string `json:"refusal,omitempty"` // what it answered instead of a fault list

	addr Addr
	how  byte // first byte of the answer that listed the faults
}

type FullReport struct {
	Engine  *Report  `json:"engine"`
	Modules []Module `json:"modules"`
	Log     []string `json:"log"` // raw answers, for improving the program

	EngineClear string `json:"engineClear,omitempty"`
}

var (
	errMoving = say("السيارة تتحرك. وقّفها على P وحاول مرة ثانية.", "The car is moving. Stop in P and try again.")
	errNoFull = say("هذا الجهاز ما يدعم الفحص الكامل.", "This device does not support the full scan.")
)

var (
	probeWait  = 35 * time.Millisecond
	verifyWait = 120 * time.Millisecond
	listenTime = 1200 * time.Millisecond

	presentLong  = []byte{2, 0x3E, 0} // UDS "are you there"
	presentShort = []byte{1, 0x3E}    // the older KWP form
)

func pad(ext int, p []byte) []byte {
	b := make([]byte, 0, 8)
	if ext >= 0 {
		b = append(b, byte(ext))
	}
	b = append(b, p...)
	return b[:8]
}

// answered reports whether a frame is a reply to "are you there".
func answered(f canFrame, ext int) bool {
	d := f.Data
	if ext >= 0 {
		if len(d) == 0 || d[0] != byte(ext) {
			return false
		}
		d = d[1:]
	}
	return len(d) >= 2 && (d[0] == 1 || d[0] == 2) && d[1] == 0x7E ||
		len(d) >= 4 && d[0] == 3 && d[1] == 0x7F && d[2] == 0x3E
}

// probe sends one question and lists the addresses that answered within the window.
func probe(c rawCAN, tx uint32, ext, rxExt int, msg []byte, wait time.Duration, busy map[uint32]bool) ([]uint32, error) {
	if err := c.Send(tx, pad(ext, msg)); err != nil {
		return nil, err
	}
	var out []uint32
	for end, first := time.Now().Add(wait), true; first || time.Now().Before(end); first = false {
		fs, err := c.Recv(5 * time.Millisecond)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			if f.ID != tx && !busy[f.ID] && answered(f, rxExt) {
				dup := false
				for _, o := range out {
					dup = dup || o == f.ID
				}
				if !dup {
					out = append(out, f.ID)
				}
			}
		}
	}
	return out, nil
}

// discover finds the computers that answer on the diagnostic bus. It only ever asks
// "are you there", and never transmits on an address another computer is using.
func discover(c rawCAN, wide bool, brand string, progress func(int)) ([]Addr, bool, error) {
	busy := map[uint32]bool{}
	for end, first := time.Now().Add(listenTime), true; first || time.Now().Before(end); first = false {
		fs, err := c.Recv(10 * time.Millisecond)
		if err != nil {
			return nil, false, err
		}
		for _, f := range fs {
			busy[f.ID] = true
		}
	}
	qs := questions(wide, brand, len(busy) == 0)
	var found []Addr
	done, isRx := map[question]bool{}, map[uint32]bool{}
	for pass, msg := range [][]byte{presentLong, presentShort} {
		for i, x := range qs {
			if i%8 == 0 {
				progress((pass*len(qs) + i) * 100 / (2 * len(qs)))
			}
			if done[x] || busy[x.tx] || x.ext < 0 && isRx[x.tx] {
				continue
			}
			rs, err := probe(c, x.tx, x.ext, x.rxExt, msg, probeWait, busy)
			if err != nil {
				return nil, false, err
			}
			if len(rs) == 0 {
				continue
			}
			// A slow answer may belong to an earlier question, so ask again to confirm.
			for back := 0; back < 3 && i-back >= 0; back++ {
				y := qs[i-back]
				if done[y] || busy[y.tx] || y.ext < 0 && isRx[y.tx] {
					continue
				}
				again, err := probe(c, y.tx, y.ext, y.rxExt, msg, verifyWait, busy)
				if err != nil {
					return nil, false, err
				}
				if len(again) == 1 { // several answers mean a broadcast address
					done[y], isRx[again[0]] = true, true
					found = append(found, Addr{y.tx, again[0], y.ext, y.rxExt, wide})
					break
				}
			}
		}
	}
	progress(100)
	return found, len(busy) == 0, nil
}

type question struct {
	tx         uint32
	ext, rxExt int
}

// questions lists the addresses to try. quiet means a gateway keeps the car's own traffic
// off the port, so a wider search cannot disturb other computers.
func questions(wide bool, brand string, quiet bool) (qs []question) {
	add := func(from, to uint32) {
		for id := from; id <= to; id++ {
			if id != 0x7DF {
				qs = append(qs, question{id, -1, -1})
			}
		}
	}
	if wide {
		for e := uint32(0); e < 256; e++ {
			if e != 0xF1 {
				qs = append(qs, question{0x18DA00F1 | e<<8, -1, -1})
			}
		}
		return qs
	}
	switch family(brand) {
	case "toyota": // body computers share 0x750 and are told apart by an extra byte
		add(0x700, 0x74F)
		add(0x751, 0x7FF)
		for e := 1; e < 256; e++ {
			qs = append(qs, question{0x750, e, e})
		}
	case "bmw": // every computer shares 0x6F1; the extra byte is its address
		add(0x7E0, 0x7E7)
		for e := 0; e < 256; e++ {
			if e != 0xF1 && e != 0xDF && e != 0xEF {
				qs = append(qs, question{0x6F1, e, 0xF1})
			}
		}
	case "gm":
		add(0x700, 0x7FF)
		add(0x241, 0x25F)
	default:
		add(0x700, 0x7FF)
		if quiet {
			add(0x600, 0x6FF)
			break
		}
		for id := uint32(0x600); id < 0x700; id++ { // on a busy bus, only the ones known for this maker
			if _, ok := brandModules[family(brand)][place{id, -1}]; ok {
				add(id, id)
			}
		}
	}
	return qs
}

// from describes where a code was read.
func from(brand string, a Addr, k kind) source {
	s := source{brand: brand, guide: moduleGuide[k.EN], critical: k.critical, name: k.Text}
	if family(brand) == "bmw" && a.Tx == 0x6F1 {
		s.place = fmt.Sprintf("%02X", a.Ext)
	}
	return s
}

func moduleCode(a, b byte, ftb int, status int, src source) Code {
	base := decodeDTC(a, b)
	if src.place != "" { // BMW numbers its codes in plain hex, all bytes included
		base = fmt.Sprintf("%02X%02X", a, b)
		if ftb >= 0 {
			base += fmt.Sprintf("%02X", ftb)
		}
		ftb = -1
	}
	state := "stored"
	if status >= 0 {
		switch {
		case status&1 != 0:
			state = "active"
		case status&8 == 0:
			state = "pending"
		}
	}
	return describe(src, base, state, ftb)
}

// parseModule decodes a fault list. ok is false when the layout is not one we know.
func parseModule(d []byte, src source) (codes []Code, ok bool) {
	codes = []Code{}
	if len(d) < 2 {
		return codes, false
	}
	switch d[0] {
	case 0x59: // UDS: 59 02 mask, then three code bytes and a status byte
		if len(d) < 3 || d[1] != 2 || (len(d)-3)%4 != 0 {
			return codes, false
		}
		for b := d[3:]; len(b) >= 4; b = b[4:] {
			if b[3]&0x0D != 0 && (b[0] != 0 || b[1] != 0) {
				codes = append(codes, moduleCode(b[0], b[1], int(b[2]), int(b[3]), src))
			}
		}
		return codes, true
	case 0x58: // KWP: 58 count, then two code bytes and a status byte
		if len(d) != 2+3*int(d[1]) {
			return codes, false
		}
		for b := d[2:]; len(b) >= 3; b = b[3:] {
			if b[0] != 0 || b[1] != 0 {
				codes = append(codes, moduleCode(b[0], b[1], -1, -1, src))
			}
		}
		return codes, true
	case 0x53, 0x43: // count, then two code bytes
		if len(d) != 2+2*int(d[1]) {
			return codes, false
		}
		for b := d[2:]; len(b) >= 2; b = b[2:] {
			if b[0] != 0 || b[1] != 0 {
				codes = append(codes, moduleCode(b[0], b[1], -1, -1, src))
			}
		}
		return codes, true
	}
	return codes, false
}

// Read-only ways to ask for a fault list, newest first.
var faultQueries = [][]byte{{0x19, 2, 0x0D}, {0x19, 2, 0xFF}, {0x18, 0, 0xFF, 0}, {0x18, 2, 0xFF, 0}, {0x13, 0x80}}

func readModule(b Bus, a Addr, brand string) (Module, error) {
	name, critical, known := moduleName(brand, a)
	m := Module{ID: fmt.Sprintf("%X", a.Tx), Name: name, Unknown: !known, Codes: []Code{}, addr: a}
	if a.Ext >= 0 {
		m.ID += fmt.Sprintf("/%02X", a.Ext)
	}
	qs := faultQueries
	if a.Tx >= 0x7E0 && a.Tx <= 0x7E7 {
		qs = append(append([][]byte{}, qs...), []byte{3})
	}
	var list []byte
	extended := false
	missing := map[byte]bool{} // services this computer does not have
	locked := false            // it lists its faults only in the extended session
	for i := 0; i < len(qs) || locked; i++ {
		if i == len(qs) {
			// This only unlocks more questions. A full scan has already stopped if the engine is running.
			if d, err := b.Ask(a, []byte{0x10, 3}); err != nil {
				return m, err
			} else if trace("%s > 10 03 < % X", m.ID, d); len(d) == 0 || d[0] != 0x50 {
				break
			}
			i, qs, locked, extended = 0, qs[:2], false, true
		}
		q := qs[i]
		if missing[q[0]] {
			continue
		}
		d, err := b.Ask(a, q)
		if err != nil {
			return m, err
		}
		trace("%s > % X < % X", m.ID, q, d)
		if len(d) >= 3 && d[0] == 0x7F && q[0] == 0x19 && (d[2] == 0x7E || d[2] == 0x7F) && !extended {
			locked = true
		}
		if d == nil || len(d) >= 3 && d[0] == 0x7F && d[2] == 0x11 {
			missing[q[0]] = true
		}
		if len(d) > 0 && d[0] == 0x7F && !m.Read {
			if s := fmt.Sprintf("% X", d); !strings.Contains(m.Refusal, s) {
				m.Refusal = strings.TrimSpace(m.Refusal + "  " + s)
			}
		}
		if codes, ok := parseModule(d, from(brand, a, kind{name, critical})); ok {
			m.Codes, m.Read, m.how, list = codes, true, d[0], d
			break
		}
	}
	if m.Read {
		m.Refusal = ""
	}
	if extended { // back to normal
		if _, err := b.Ask(a, []byte{0x10, 1}); err != nil {
			return m, err
		}
	}
	if known {
		return m, nil
	}
	k, ok, err := ownName(b, &m, brand)
	if err != nil {
		return m, err
	}
	if ok {
		m.Name, m.Unknown = k.Text, false
		if m.Read { // the name decides how serious the faults are and how they are explained
			m.Codes, _ = parseModule(list, from(brand, a, k))
		}
	}
	return m, nil
}

// ownName asks a computer what it is called, until an answer says what the computer does.
// Without one it keeps the first readable answer.
func ownName(b Bus, m *Module, brand string) (kind, bool, error) {
	for _, q := range partQuestions(brand, m.how == 0x58) {
		d, err := b.Ask(m.addr, q)
		if err != nil {
			return kind{}, false, err
		}
		trace("%s > % X < % X", m.ID, q, d)
		if len(d) == 0 {
			break
		}
		if d[0] != q[0]+0x40 || len(d) <= len(q) {
			continue
		}
		s := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if r < 32 || r > 126 {
				return ' '
			}
			return r
		}, string(d[len(q):]))), " ")
		if len(s) < 3 || len(s) > 64 || strings.Trim(s, "0 ") == "" { // a blank number is all zeros
			continue
		}
		k, ok := partName(brand, s)
		if ok || m.Reports == "" {
			m.Reports = s
		}
		if ok {
			return k, true, nil
		}
	}
	return kind{}, false, nil
}

// scanEngine reads the engine, and still succeeds on cars whose engine computer keeps its
// standard data to itself, because the other computers can be read anyway.
func scanEngine(l Link, b Bus, typed string) (*Report, error) {
	eng, err := scan(l, typed)
	if err == errNoCar && b != nil && b.CAN() {
		eng = &Report{Time: time.Now().Format("2006-01-02 15:04"), Adapter: l.Name(), Codes: []Code{}, Unread: []string{}, NoEngine: true}
		err = eng.identify(l, typed)
	}
	if err == errNoList && b != nil && b.CAN() {
		eng.NoEngine = true
		eng.RPM, err = readRPM(l)
	}
	if err != nil {
		return nil, err
	}
	return eng, nil
}

// fullScan asks for the chassis number before the long search, because the maker decides where to
// look. noVIN goes on without it.
func fullScan(l Link, typed string, noVIN bool, progress func(string, int)) (*FullReport, error) {
	b, ok := l.(Bus)
	if !ok {
		return nil, errNoFull
	}
	progress("engine", 0)
	eng, err := scanEngine(l, b, typed)
	if err != nil {
		return nil, err
	}
	if eng.RPM != nil && *eng.RPM > 0 {
		return nil, errEngineRunning
	}
	if err := stopped(l); err != nil {
		return nil, err
	}
	if eng.VIN == "" && !noVIN {
		return nil, errNeedVIN
	}
	rep := &FullReport{Engine: eng, Modules: []Module{}}
	if !b.CAN() {
		return rep, nil
	}
	brand, wide := eng.Maker.EN, b.Wide()
	var found []Addr
	quiet := false
	search := func(wide bool, from, to int) error {
		return b.Raw(wide, func(c rawCAN) error {
			fs, q, err := discover(c, wide, brand, func(p int) { progress("search", from+p*(to-from)/100) })
			found, quiet = append(found, fs...), q
			return err
		})
	}
	if err := search(false, 0, 65); err != nil {
		return nil, err
	}
	trace("11-bit: %d found, quiet %v", len(found), quiet)
	if wide || family(brand) != "toyota" && family(brand) != "bmw" {
		if err := search(true, 65, 100); err != nil {
			return nil, err
		}
	}
	trace("total: %d found", len(found))
	for i, a := range found {
		progress("read", i*100/len(found))
		trace("found tx=%X rx=%X ext=%d/%d", a.Tx, a.Rx, a.Ext, a.RxExt)
		m, err := readModule(b, a, brand)
		if err != nil {
			return nil, err
		}
		rep.Modules = append(rep.Modules, m)
	}
	return rep, nil
}

// traceLog keeps what was said to the car, so a real scan can be examined afterwards.
// Only the goroutine holding app.mu uses it.
var traceLog []string

func trace(f string, v ...any) {
	if len(traceLog) < 4000 {
		traceLog = append(traceLog, fmt.Sprintf(f, v...))
	}
}
