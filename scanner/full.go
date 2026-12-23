package main

import (
	"fmt"
	"strings"
	"time"
)

// Addr is one car computer's diagnostic address pair. Ext is the extra address byte, or -1.
type Addr struct {
	Tx, Rx uint32
	Ext    int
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
	Wide() bool
	Raw(func(rawCAN) error) error
	Ask(a Addr, payload []byte) ([]byte, error)
}

type Module struct {
	ID    string `json:"id"`
	Name  Text   `json:"name"`
	Read  bool   `json:"read"`
	Codes []Code `json:"codes"`
}

type FullReport struct {
	Engine  *Report  `json:"engine"`
	Modules []Module `json:"modules"`
	Log     []string `json:"log"` // raw answers, for improving the program
}

var (
	errMoving = say("السيارة تتحرك. وقّفها على P وحاول مرة ثانية.", "The car is moving. Stop in P and try again.")
	errNoFull = say("هذا الجهاز ما يدعم الفحص الكامل.", "This device does not support the full scan.")
)

var (
	probeWait  = 35 * time.Millisecond
	verifyWait = 120 * time.Millisecond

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
func probe(c rawCAN, tx uint32, ext int, msg []byte, wait time.Duration, busy map[uint32]bool) ([]uint32, error) {
	if err := c.Send(tx, pad(ext, msg)); err != nil {
		return nil, err
	}
	var out []uint32
	for end := time.Now().Add(wait); time.Now().Before(end); {
		fs, err := c.Recv(5 * time.Millisecond)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			if f.ID != tx && !busy[f.ID] && answered(f, ext) {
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
func discover(c rawCAN, wide, toyota bool, progress func(int)) ([]Addr, error) {
	busy := map[uint32]bool{}
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); {
		fs, err := c.Recv(10 * time.Millisecond)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			busy[f.ID] = true
		}
	}
	type q struct {
		tx  uint32
		ext int
	}
	var qs []q
	if wide {
		for e := uint32(0); e < 256; e++ {
			if e != 0xF1 {
				qs = append(qs, q{0x18DA00F1 | e<<8, -1})
			}
		}
	} else {
		for id := uint32(0x700); id < 0x800; id++ {
			if id != 0x7DF && !(toyota && id == 0x750) {
				qs = append(qs, q{id, -1})
			}
		}
		if toyota { // body computers share 0x750 and are told apart by an extra byte
			for e := 1; e < 256; e++ {
				qs = append(qs, q{0x750, e})
			}
		}
	}
	var found []Addr
	done, isRx := map[q]bool{}, map[uint32]bool{}
	for pass, msg := range [][]byte{presentLong, presentShort} {
		for i, x := range qs {
			if i%8 == 0 {
				progress((pass*len(qs) + i) * 100 / (2 * len(qs)))
			}
			if done[x] || busy[x.tx] || x.ext < 0 && isRx[x.tx] {
				continue
			}
			rs, err := probe(c, x.tx, x.ext, msg, probeWait, busy)
			if err != nil {
				return nil, err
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
				again, err := probe(c, y.tx, y.ext, msg, verifyWait, busy)
				if err != nil {
					return nil, err
				}
				if len(again) == 1 { // several answers mean a broadcast address
					done[y], isRx[again[0]] = true, true
					found = append(found, Addr{y.tx, again[0], y.ext})
					break
				}
			}
		}
	}
	progress(100)
	return found, nil
}

// Fault type byte from ISO 15031-6 / SAE J2012-DA.
var faultType = map[byte]Text{
	0x11: {"قصر مع الأرضي في الدائرة", "Circuit short to ground"},
	0x12: {"قصر مع البطارية في الدائرة", "Circuit short to battery"},
	0x13: {"قطع في الدائرة", "Circuit open"},
	0x14: {"قصر مع الأرضي أو قطع في الدائرة", "Circuit short to ground or open"},
	0x15: {"قصر مع البطارية أو قطع في الدائرة", "Circuit short to battery or open"},
	0x16: {"جهد الدائرة أقل من الحد", "Circuit voltage below limit"},
	0x17: {"جهد الدائرة أعلى من الحد", "Circuit voltage above limit"},
	0x1C: {"جهد الدائرة خارج الحدود", "Circuit voltage out of range"},
	0x31: {"ما فيه إشارة", "No signal"},
	0x49: {"عطل إلكتروني داخلي", "Internal electronic failure"},
	0x54: {"المعايرة ناقصة", "Missing calibration"},
	0x62: {"إشارات ما تتطابق", "Signals do not match"},
	0x87: {"رسالة مفقودة من كمبيوتر ثاني", "Missing message from another computer"},
}

func moduleCode(a, b byte, ftb int, status int, critical bool) Code {
	base := decodeDTC(a, b)
	state := "stored"
	if status >= 0 {
		switch {
		case status&1 != 0:
			state = "active"
		case status&8 == 0:
			state = "pending"
		}
	}
	c := describe(base, state)
	if ftb > 0 {
		c.Code = fmt.Sprintf("%s-%02X", base, ftb)
		if t, ok := faultType[byte(ftb)]; ok {
			c.Hint = t
		}
	}
	if critical && state == "active" {
		c.Severity = "red"
	}
	return c
}

// parseModule decodes a fault list. ok is false when the layout is not one we know.
func parseModule(d []byte, critical bool) (codes []Code, ok bool) {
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
				codes = append(codes, moduleCode(b[0], b[1], int(b[2]), int(b[3]), critical))
			}
		}
		return codes, true
	case 0x58: // KWP: 58 count, then two code bytes and a status byte
		if len(d) != 2+3*int(d[1]) {
			return codes, false
		}
		for b := d[2:]; len(b) >= 3; b = b[3:] {
			if b[0] != 0 || b[1] != 0 {
				codes = append(codes, moduleCode(b[0], b[1], -1, -1, critical))
			}
		}
		return codes, true
	case 0x53, 0x43: // count, then two code bytes
		if len(d) != 2+2*int(d[1]) {
			return codes, false
		}
		for b := d[2:]; len(b) >= 2; b = b[2:] {
			if b[0] != 0 || b[1] != 0 {
				codes = append(codes, moduleCode(b[0], b[1], -1, -1, critical))
			}
		}
		return codes, true
	}
	return codes, false
}

// Read-only ways to ask for a fault list, newest first.
var faultQueries = [][]byte{{0x19, 2, 0x0D}, {0x18, 0, 0xFF, 0}, {0x13, 0x80}}

func readModule(b Bus, a Addr, brand string, log func(string, ...any)) (Module, error) {
	name, critical := moduleName(brand, a)
	m := Module{ID: fmt.Sprintf("%X", a.Tx), Name: name, Codes: []Code{}}
	if a.Ext >= 0 {
		m.ID += fmt.Sprintf("/%02X", a.Ext)
	}
	qs := faultQueries
	if a.Tx >= 0x7E0 && a.Tx <= 0x7E7 {
		qs = append(append([][]byte{}, qs...), []byte{3})
	}
	for _, q := range qs {
		d, err := b.Ask(a, q)
		if err != nil {
			return m, err
		}
		log("%s > % X < % X", m.ID, q, d)
		if codes, ok := parseModule(d, critical); ok {
			m.Codes, m.Read = codes, true
			break
		}
	}
	return m, nil
}

func fullScan(l Link, progress func(string, int)) (*FullReport, error) {
	b, ok := l.(Bus)
	if !ok {
		return nil, errNoFull
	}
	progress("engine", 0)
	eng, err := scan(l)
	if err != nil {
		return nil, err
	}
	if eng.RPM != nil && *eng.RPM > 0 {
		return nil, errEngineRunning
	}
	if rs, err := pid(l, 0x0D, 1); err != nil {
		return nil, err
	} else {
		for _, r := range rs {
			if r.Data[0] > 0 {
				return nil, errMoving
			}
		}
	}
	brand := eng.Maker.EN
	rep := &FullReport{Engine: eng, Modules: []Module{}, Log: []string{}}
	log := func(f string, v ...any) { rep.Log = append(rep.Log, fmt.Sprintf(f, v...)) }
	var found []Addr
	if err := b.Raw(func(c rawCAN) (err error) {
		found, err = discover(c, b.Wide(), strings.HasPrefix(brand, "Toyota"), func(p int) { progress("search", p) })
		return err
	}); err != nil {
		return nil, err
	}
	for i, a := range found {
		progress("read", i*100/len(found))
		log("found tx=%X rx=%X ext=%d", a.Tx, a.Rx, a.Ext)
		m, err := readModule(b, a, brand, log)
		if err != nil {
			return nil, err
		}
		rep.Modules = append(rep.Modules, m)
	}
	return rep, nil
}
