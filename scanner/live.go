package main

import (
	"errors"
	"math"
	"sort"
	"sync"
	"time"
)

// Live data only ever reads. Engine values use the standard OBD list, which every OBD car shares.

type liveItem struct {
	key    string
	name   Text
	unit   Text
	part   string // engine, gearbox or both
	digits int
	size   int  // data bytes needed
	slow   bool // changes slowly, so it is read less often
	calc   func(d []byte) float64

	addr Addr
	req  []byte
	lo   float64 // for maker-specific values: anything outside is not this value
	hi   float64

	unsure bool // from one source only
}

var (
	uNone  = Text{"", ""}
	uC     = Text{"°م", "°C"}
	uPct   = Text{"%", "%"}
	uRPM   = Text{"دورة/دقيقة", "rpm"}
	uKmh   = Text{"كم/س", "km/h"}
	uKPa   = Text{"كيلوباسكال", "kPa"}
	uV     = Text{"فولت", "V"}
	uGS    = Text{"غرام/ثانية", "g/s"}
	uDeg   = Text{"درجة", "°"}
	uLH    = Text{"لتر/ساعة", "L/h"}
	uRatio = Text{"دورة لكل كم/س", "rpm per km/h"}
)

func word(d []byte) float64 { return float64(int(d[0])<<8 | int(d[1])) }
func pct(d []byte) float64  { return float64(d[0]) / 2.55 }
func trim(d []byte) float64 { return float64(d[0])/1.28 - 100 }
func temp(d []byte) float64 { return float64(d[0]) - 40 }
func cat(d []byte) float64  { return word(d)/10 - 40 }
func lambda(d []byte) float64 {
	return word(d) / 32768
}

// standard lists SAE J1979 service 01 values by their number.
var standard = map[byte]liveItem{
	0x0C: {key: "rpm", name: Text{"دوران المكينة", "Engine speed"}, unit: uRPM, part: "both", size: 2, calc: func(d []byte) float64 { return word(d) / 4 }},
	0x0D: {key: "speed", name: Text{"سرعة السيارة", "Vehicle speed"}, unit: uKmh, part: "both", size: 1, calc: func(d []byte) float64 { return float64(d[0]) }},
	0x05: {key: "coolant", name: Text{"حرارة ماي المكينة", "Coolant temperature"}, unit: uC, part: "engine", size: 1, slow: true, calc: temp},
	0x04: {key: "load", name: Text{"الحمل على المكينة", "Engine load"}, unit: uPct, part: "both", size: 1, calc: pct},
	0x11: {key: "throttle", name: Text{"فتحة الثروتل", "Throttle opening"}, unit: uPct, part: "engine", size: 1, calc: pct},
	0x49: {key: "pedal", name: Text{"دعسة البترول", "Accelerator pedal"}, unit: uPct, part: "both", size: 1, calc: pct},
	0x06: {key: "st1", name: Text{"تعديل البترول السريع، بنك 1", "Short fuel trim, bank 1"}, unit: uPct, part: "engine", digits: 1, size: 1, calc: trim},
	0x07: {key: "lt1", name: Text{"تعديل البترول الثابت، بنك 1", "Long fuel trim, bank 1"}, unit: uPct, part: "engine", digits: 1, size: 1, slow: true, calc: trim},
	0x08: {key: "st2", name: Text{"تعديل البترول السريع، بنك 2", "Short fuel trim, bank 2"}, unit: uPct, part: "engine", digits: 1, size: 1, calc: trim},
	0x09: {key: "lt2", name: Text{"تعديل البترول الثابت، بنك 2", "Long fuel trim, bank 2"}, unit: uPct, part: "engine", digits: 1, size: 1, slow: true, calc: trim},
	0x10: {key: "maf", name: Text{"كمية الهواء (MAF)", "Air flow (MAF)"}, unit: uGS, part: "engine", digits: 1, size: 2, calc: func(d []byte) float64 { return word(d) / 100 }},
	0x0B: {key: "map", name: Text{"ضغط الهواء في الثلاجة (MAP)", "Manifold pressure (MAP)"}, unit: uKPa, part: "engine", size: 1, calc: func(d []byte) float64 { return float64(d[0]) }},
	0x0F: {key: "iat", name: Text{"حرارة الهواء الداخل", "Intake air temperature"}, unit: uC, part: "engine", size: 1, slow: true, calc: temp},
	0x0E: {key: "timing", name: Text{"توقيت الشرارة", "Ignition timing"}, unit: uDeg, part: "engine", digits: 1, size: 1, calc: func(d []byte) float64 { return float64(d[0])/2 - 64 }},
	0x44: {key: "target", name: Text{"خلطة البترول المطلوبة (لامدا)", "Target mixture (lambda)"}, unit: uNone, part: "engine", digits: 2, size: 2, calc: lambda},
	0x0A: {key: "fuelp", name: Text{"ضغط البترول", "Fuel pressure"}, unit: uKPa, part: "engine", size: 1, calc: func(d []byte) float64 { return float64(d[0]) * 3 }},
	0x23: {key: "rail", name: Text{"ضغط البترول العالي", "Fuel rail pressure"}, unit: uKPa, part: "engine", size: 2, calc: func(d []byte) float64 { return word(d) * 10 }},
	0x5C: {key: "oil", name: Text{"حرارة زيت المكينة", "Engine oil temperature"}, unit: uC, part: "engine", size: 1, slow: true, calc: temp},
	0x5E: {key: "rate", name: Text{"صرف البترول الحالي", "Fuel use now"}, unit: uLH, part: "engine", digits: 1, size: 2, calc: func(d []byte) float64 { return word(d) / 20 }},
	0x3C: {key: "cat1", name: Text{"حرارة دبة التلوث، بنك 1", "Catalyst temperature, bank 1"}, unit: uC, part: "engine", size: 2, slow: true, calc: cat},
	0x3D: {key: "cat2", name: Text{"حرارة دبة التلوث، بنك 2", "Catalyst temperature, bank 2"}, unit: uC, part: "engine", size: 2, slow: true, calc: cat},
	0x33: {key: "baro", name: Text{"ضغط الجو", "Air pressure outside"}, unit: uKPa, part: "engine", size: 1, slow: true, calc: func(d []byte) float64 { return float64(d[0]) }},
	0x46: {key: "ambient", name: Text{"حرارة الجو", "Outside temperature"}, unit: uC, part: "engine", size: 1, slow: true, calc: temp},
	0x2F: {key: "fuel", name: Text{"مستوى البترول", "Fuel level"}, unit: uPct, part: "engine", size: 1, slow: true, calc: pct},
}

// order is how the values are asked for and shown.
var order = []byte{0x0C, 0x0D, 0x05, 0x04, 0x11, 0x49, 0x06, 0x07, 0x08, 0x09, 0x10, 0x0B, 0x0F, 0x0E, 0x44, 0x0A, 0x23, 0x5C, 0x5E, 0x3C, 0x3D, 0x33, 0x46, 0x2F}

// oxygen adds the oxygen sensors. The numbers mean different positions on cars that list them with 0x1D.
func oxygen(has map[byte]bool) (items []liveItem, pids []byte) {
	for i := byte(0); i < 8; i++ {
		bank, n := i/4+1, i%4+1
		if has[0x1D] && !has[0x13] {
			bank, n = i/2+1, i%2+1
		}
		at := string('0' + rune(n))
		b := string('0' + rune(bank))
		it := liveItem{key: "o2" + b + at, name: Text{"حساس الأكسجين " + at + "، بنك " + b, "Oxygen sensor " + at + ", bank " + b}, part: "engine", digits: 2}
		switch {
		case has[0x34+i]:
			it.size, it.calc = 4, lambda
			it.name = Text{it.name.AR + " (لامدا)", it.name.EN + " (lambda)"}
			pids = append(pids, 0x34+i)
		case has[0x24+i]:
			it.size, it.calc = 4, lambda
			it.name = Text{it.name.AR + " (لامدا)", it.name.EN + " (lambda)"}
			pids = append(pids, 0x24+i)
		case has[0x14+i]:
			it.unit, it.size, it.calc = uV, 2, func(d []byte) float64 { return float64(d[0]) / 200 }
			pids = append(pids, 0x14+i)
		default:
			continue
		}
		items = append(items, it)
	}
	return items, pids
}

var gearRatio = liveItem{key: "ratio", name: Text{"نسبة الجير", "Gear ratio"}, part: "gearbox", digits: 2, size: 4, calc: func(d []byte) float64 {
	if d[0]&2 == 0 {
		return math.NaN()
	}
	return word(d[2:]) / 1000
}}

// reading is one value as the page shows it.
type reading struct {
	Key    string   `json:"key"`
	Name   Text     `json:"name"`
	Unit   Text     `json:"unit"`
	Part   string   `json:"part"`
	Digits int      `json:"digits"`
	Value  *float64 `json:"value"`
	Min    *float64 `json:"min"`
	Max    *float64 `json:"max"`
	Level  string   `json:"level,omitempty"` // green, yellow or red; empty when there is no general limit
	Note   *Text    `json:"note,omitempty"`

	misses int
	unsure bool
}

type liveView struct {
	VIN     string    `json:"vin"`
	Typed   bool      `json:"vinTyped,omitempty"`
	Maker   Text      `json:"maker"`
	Demo    bool      `json:"demo"`
	Seconds int       `json:"seconds"`
	Items   []reading `json:"items"`
	Ended   bool      `json:"ended"`
	Error   *Text     `json:"error,omitempty"`
}

type liveSession struct {
	mu    sync.Mutex
	view  liveView
	start time.Time
	seen  time.Time // when the page last asked
	stop  chan struct{}
	once  sync.Once
	done  chan struct{}

	link     Link
	items    []liveItem
	ask      func(it liveItem) ([]byte, error)
	series   [][]*float64
	lastS    time.Time
	voltAt   Addr
	hasVolts bool               // the engine computer reports the voltage too
	mix      map[string]float64 // smoothed fuel correction by bank
}

var (
	errNoLive   = say("كمبيوتر المكينة ما أعطى بيانات مباشرة. تأكد أن الكهرباء ON، وحاول مرة ثانية.", "The engine computer gave no live data. Check that the ignition is ON and try again.")
	errLiveGone = say("السيارة وقفت عن الرد. تأكد أن الكهرباء ON والقطعة ثابتة.", "The car stopped answering. Check that the ignition is ON and the plug is seated.")

	pageGone  = 15 * time.Second
	liveLimit = 30 * time.Minute
	liveRest  = 20 * time.Millisecond
)

// engineAddr gives the address pair behind an answer to a question sent to all computers.
func engineAddr(rx uint32) Addr {
	if rx > 0x7FF { // 18DAF1xx answers for 18DAxxF1
		return Addr{0x18DA00F1 | rx&255<<8, rx, -1, -1, true}
	}
	return Addr{rx - 8, rx, -1, -1, false}
}

// supported reads which standard values a computer offers.
func supported(ask func(p []byte) ([]byte, error)) (map[byte]bool, error) {
	has := map[byte]bool{}
	for base := 0; base <= 0xA0; base += 0x20 {
		if base > 0 && !has[byte(base)] {
			break
		}
		d, err := ask([]byte{1, byte(base)})
		if err != nil {
			return nil, err
		}
		if len(d) < 6 || d[0] != 0x41 || d[1] != byte(base) {
			break
		}
		for i := 0; i < 32; i++ {
			if d[2+i/8]>>(7-i%8)&1 == 1 {
				has[byte(base+i+1)] = true
			}
		}
	}
	return has, nil
}

func newLive(l Link, typed string, noVIN bool) (*liveSession, error) {
	s := &liveSession{link: l, stop: make(chan struct{}), done: make(chan struct{}), start: time.Now(), seen: time.Now(), mix: map[string]float64{}}
	rs, err := l.Request([]byte{1, 0})
	if err != nil {
		return nil, err
	}
	var engine, gearbox *Reply
	for _, r := range positive(rs, 1, 0) {
		if len(r.Data) < 4 {
			continue
		}
		r := r
		if r.Data[1]&0x10 != 0 && engine == nil { // it knows the engine speed
			engine = &r
		} else if r.ECU == 0x7E9 || r.ECU == 0x18DAF118 || r.ECU == 0x18DAF11D || r.ECU == 0x18DAF11E {
			gearbox = &r
		}
	}
	if engine == nil {
		return nil, errNoLive
	}
	var id Report
	if err := id.identify(l, typed); err != nil {
		return nil, err
	}
	if id.VIN == "" && !noVIN {
		return nil, errNeedVIN
	}
	s.view.VIN, s.view.Typed, s.view.Maker = id.VIN, id.VINTyped, id.Maker

	// One computer answers a direct question much faster than a question to all of them.
	b, ok := l.(Bus)
	direct := ok && b.CAN()
	at := engineAddr(engine.ECU)
	if direct {
		d, err := b.Ask(at, []byte{1, 0})
		if err != nil {
			return nil, err
		}
		if direct = len(d) >= 6 && d[0] == 0x41; !direct {
			if err := b.Functional(); err != nil {
				return nil, err
			}
		}
	}
	from := func(ecu uint32, a Addr, p []byte) ([]byte, error) {
		if direct {
			return b.Ask(a, p)
		}
		rs, err := l.Request(p)
		for _, r := range rs {
			if r.ECU == ecu {
				return r.Data, err
			}
		}
		return nil, err
	}
	s.ask = func(it liveItem) ([]byte, error) { return from(it.addr.Rx, it.addr, it.req) }
	has, err := supported(func(p []byte) ([]byte, error) { return from(engine.ECU, at, p) })
	if err != nil {
		return nil, err
	}
	add := func(it liveItem, a Addr, p byte) {
		it.addr, it.req = a, []byte{1, p}
		s.items = append(s.items, it)
	}
	for _, p := range order {
		if has[p] {
			add(standard[p], at, p)
		}
	}
	o2, pids := oxygen(has)
	for i, it := range o2 {
		add(it, at, pids[i])
	}
	if len(s.items) == 0 {
		return nil, errNoLive
	}
	gearAt, gearHas := at, has[0xA4]
	if gearbox != nil && !gearHas {
		a := engineAddr(gearbox.ECU)
		h, err := supported(func(p []byte) ([]byte, error) { return from(gearbox.ECU, a, p) })
		if err != nil {
			return nil, err
		}
		gearAt, gearHas = a, h[0xA4]
	}
	if gearHas {
		d, err := from(gearAt.Rx, gearAt, []byte{1, 0xA4})
		if err != nil {
			return nil, err
		}
		if len(d) >= 6 && d[0] == 0x41 && d[1] == 0xA4 {
			if !math.IsNaN(gearRatio.calc(d[2:])) {
				add(gearRatio, gearAt, 0xA4)
			}
		}
	}
	if direct { // maker-specific gearbox values: keep only those this car answers sensibly
		have := map[string]bool{}
		for _, it := range gearboxItems[family(s.view.Maker.EN)] {
			if have[it.key] {
				continue
			}
			d, err := b.Ask(it.addr, it.req)
			if err != nil {
				return nil, err
			}
			trace("gearbox %X > % X < % X", it.addr.Tx, it.req, d)
			if v, ok := value(it, d); ok && v >= it.lo && v <= it.hi {
				have[it.key] = true
				s.items = append(s.items, it)
			}
		}
	}
	for _, it := range s.items {
		s.view.Items = append(s.view.Items, reading{Key: it.key, Name: it.name, Unit: it.unit, Part: it.part, Digits: it.digits, unsure: it.unsure})
	}
	extra := []reading{{Key: "volts", Name: Text{"كهرباء السيارة", "Battery and alternator"}, Unit: uV, Part: "engine", Digits: 1}}
	if has[0x0C] && has[0x0D] {
		extra = append(extra, reading{Key: "perkm", Name: Text{"دوران المكينة مقابل السرعة", "Engine speed against road speed"}, Unit: uRatio, Part: "gearbox"})
	}
	for _, k := range []string{"1", "2"} {
		if s.find("st"+k) != nil && s.find("lt"+k) != nil {
			extra = append(extra, reading{Key: "mix" + k, Name: Text{"خلطة البترول، بنك " + k, "Fuel mixture, bank " + k}, Unit: uPct, Part: "engine", Digits: 1})
		}
	}
	// The judged values come first, after engine speed, road speed and temperature.
	s.view.Items = append(s.view.Items, extra...)
	rank := map[string]int{"rpm": 1, "speed": 2, "coolant": 3, "volts": 4, "mix1": 5, "mix2": 6, "gearoil": 7, "gearconv": 8, "ratio": 9, "perkm": 10}
	sort.SliceStable(s.view.Items, func(i, j int) bool {
		a, b := rank[s.view.Items[i].Key], rank[s.view.Items[j].Key]
		return a > 0 && (b == 0 || a < b)
	})
	s.hasVolts = has[0x42]
	s.voltAt = at
	return s, nil
}

// value takes a positive answer apart. The answer repeats the question, then carries the data.
func value(it liveItem, d []byte) (float64, bool) {
	if len(d) < len(it.req)+it.size || d[0] != it.req[0]+0x40 {
		return 0, false
	}
	for i := 1; i < len(it.req); i++ {
		if d[i] != it.req[i] {
			return 0, false
		}
	}
	v := it.calc(d[len(it.req):])
	return v, !math.IsNaN(v) && !math.IsInf(v, 0)
}

func (s *liveSession) find(key string) *reading {
	for i := range s.view.Items {
		if s.view.Items[i].Key == key {
			return &s.view.Items[i]
		}
	}
	return nil
}

// put stores a value, or a missed answer. One missed answer does not blank the screen.
func (s *liveSession) put(key string, v float64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.find(key)
	if r == nil {
		return
	}
	if !ok {
		if r.misses++; r.misses >= 3 {
			r.Value, r.Level, r.Note = nil, "", nil
		}
		return
	}
	r.misses, r.Value = 0, &v
	if r.Min == nil || v < *r.Min {
		r.Min = &v
	}
	if r.Max == nil || v > *r.Max {
		r.Max = &v
	}
}

func (s *liveSession) get(key string) (float64, bool) {
	if r := s.find(key); r != nil && r.Value != nil {
		return *r.Value, true
	}
	return 0, false
}

func (s *liveSession) end() { s.once.Do(func() { close(s.stop) }) }

// run reads values in turn until the page stops it, closes, or the car goes quiet.
func (s *liveSession) run() error {
	var fast, slow []liveItem
	for _, it := range s.items {
		if it.slow {
			slow = append(slow, it)
		} else {
			fast = append(fast, it)
		}
	}
	quiet := 0
	for turn := 0; ; turn++ {
		round := append([]liveItem{}, fast...)
		for i := 0; i < 2 && i < len(slow); i++ {
			round = append(round, slow[(turn*2+i)%len(slow)])
		}
		for _, it := range round {
			select {
			case <-s.stop:
				return nil
			default:
			}
			s.mu.Lock()
			gone := time.Since(s.seen) > pageGone
			s.mu.Unlock()
			if gone || time.Since(s.start) > liveLimit {
				return nil
			}
			d, err := s.ask(it)
			if err != nil {
				return err
			}
			if len(d) == 0 { // cranking the engine can silence the computer for a few seconds
				if quiet++; quiet >= 12 {
					return errLiveGone
				}
			} else {
				quiet = 0
			}
			v, ok := value(it, d)
			if ok && it.hi > it.lo && (v < it.lo || v > it.hi) {
				ok = false
			}
			s.put(it.key, v, ok)
			s.judge()
		}
		if turn%4 == 0 {
			v, ok := s.link.Voltage()
			if !ok && s.hasVolts {
				d, err := s.ask(liveItem{addr: s.voltAt, req: []byte{1, 0x42}})
				if err != nil {
					return err
				}
				if len(d) >= 4 && d[0] == 0x41 && d[1] == 0x42 {
					v, ok = word(d[2:])/1000, true
				}
			}
			s.put("volts", v, ok)
			s.judge()
		}
		s.sample()
		time.Sleep(liveRest)
	}
}

// sample keeps one row a second for the saved report.
func (s *liveSession) sample() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.lastS) < time.Second {
		return
	}
	s.lastS = time.Now()
	var row []*float64
	for _, r := range s.view.Items {
		row = append(row, r.Value)
	}
	s.series = append(s.series, row)
}

func (s *liveSession) snapshot() liveView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.view
	v.Items = append([]reading{}, s.view.Items...)
	if !v.Ended {
		v.Seconds = int(time.Since(s.start).Seconds())
	}
	return v
}

// judge works out the calculated values and marks those that have a limit true for most cars.
func (s *liveSession) judge() {
	s.mu.Lock()
	defer s.mu.Unlock()
	rpm, _ := s.get("rpm")
	running := rpm > 300
	coolant, hasTemp := s.get("coolant")
	warm := hasTemp && coolant >= 75

	mark := func(key, level, ar, en string) {
		if r := s.find(key); r != nil && r.Value != nil {
			r.Level, r.Note = level, nil
			if ar != "" {
				r.Note = &Text{ar, en}
			}
		}
	}
	set := func(key string, v float64, ok bool) {
		r := s.find(key)
		if r == nil {
			return
		}
		if !ok {
			r.Value, r.Level, r.Note = nil, "", nil
			return
		}
		r.Value = &v
		if r.Min == nil || v < *r.Min {
			r.Min = &v
		}
		if r.Max == nil || v > *r.Max {
			r.Max = &v
		}
	}

	switch {
	case !hasTemp:
	case coolant > 118:
		mark("coolant", "red", "حرارة عالية. طفّ المكينة وخلها تبرد، ولا تفتح غطاء الراديتر.", "Overheating. Switch the engine off and let it cool. Do not open the radiator cap.")
	case coolant > 110:
		mark("coolant", "yellow", "أعلى من المعتاد. راقبها، وشيك الماي ومراوح التبريد.", "Higher than usual. Watch it, and check the coolant level and fans.")
	case coolant < 70:
		mark("coolant", "", "المكينة لسه باردة.", "The engine is still cold.")
	default:
		mark("coolant", "green", "", "")
	}
	if v, ok := s.get("oil"); ok {
		switch {
		case v > 145:
			mark("oil", "red", "زيت المكينة حار جداً.", "The engine oil is too hot.")
		case v > 130:
			mark("oil", "yellow", "الزيت أحر من المعتاد.", "The oil is hotter than usual.")
		default:
			mark("oil", "", "", "")
		}
	}
	if v, ok := s.get("volts"); ok {
		switch {
		case running && v > 15.5:
			mark("volts", "red", "الدينمو يشحن زيادة. ممكن يحرق البطارية والكمبيوترات.", "The alternator is overcharging. This can damage the battery and computers.")
		case running && v < 12.2:
			mark("volts", "red", "الدينمو غالباً ما يشحن. شيك السير والدينمو.", "The alternator is probably not charging. Check the belt and alternator.")
		case running && v < 13:
			mark("volts", "yellow", "الشحن ضعيف. بعض السيارات الجديدة تخفضه بنفسها: شغّل الأنوار والمكيف وشوف هل يرتفع.", "Low charging. Some newer cars lower it on purpose: switch on the lights and AC and see if it rises.")
		case running:
			mark("volts", "green", "", "")
		case v < 11.8:
			mark("volts", "red", "البطارية فاضية. اشحنها أو افحصها.", "The battery is flat. Charge or test it.")
		case v < 12.2:
			mark("volts", "yellow", "البطارية ضعيفة.", "The battery is weak.")
		default:
			mark("volts", "green", "", "")
		}
	}
	for _, k := range []string{"1", "2"} {
		st, a := s.get("st" + k)
		lt, b := s.get("lt" + k)
		if !a || !b || !running {
			delete(s.mix, k)
			set("mix"+k, 0, false)
			continue
		}
		old, ok := s.mix[k]
		if !ok {
			old = st + lt
		}
		s.mix[k] = old + (st+lt-old)*0.03 // the fast part swings all the time, so follow it slowly
		v := s.mix[k]
		set("mix"+k, v, true)
		switch {
		case !warm:
			mark("mix"+k, "", "الحكم على الخلطة بعد ما تسخن المكينة.", "The mixture is judged once the engine is warm.")
		case v > 25:
			mark("mix"+k, "red", "البترول قليل أو الهواء زايد: شيك تهريب الهواء وضغط البترول.", "Too little fuel or too much air: check for air leaks and fuel pressure.")
		case v > 12:
			mark("mix"+k, "yellow", "الخلطة تميل للضعف. شيك تهريب الهواء وحساس الهواء.", "Running slightly lean. Check for air leaks and the air flow sensor.")
		case v < -25:
			mark("mix"+k, "red", "البترول زايد: شيك البخاخات وضغط البترول وحساس الهواء.", "Too much fuel: check the injectors, fuel pressure and air flow sensor.")
		case v < -12:
			mark("mix"+k, "yellow", "البترول أزيد من المطلوب. شيك فلتر الهواء والبخاخات.", "Running slightly rich. Check the air filter and injectors.")
		default:
			mark("mix"+k, "green", "", "")
		}
	}
	speed, okSpeed := s.get("speed")
	set("perkm", 0, false)
	if okSpeed && speed >= 10 && running {
		set("perkm", rpm/speed, true)
	}
	if v, ok := s.get("gearoil"); ok {
		switch {
		case s.find("gearoil").unsure:
			mark("gearoil", "", "هذي القراءة من مصدر واحد. قارنها بجهاز ثاني قبل ما تعتمد عليها.", "This reading comes from one source. Compare it with another tool before relying on it.")
		case v > 130:
			mark("gearoil", "red", "زيت الجير حار جداً. وقّف السيارة وخله يبرد.", "The gearbox oil is too hot. Stop and let it cool.")
		case v > 115:
			mark("gearoil", "yellow", "زيت الجير أحر من المعتاد. خفف الحمل وشيك مستوى الزيت والتبريد.", "The gearbox oil is hotter than usual. Ease off, and check its level and cooler.")
		case v < 40:
			mark("gearoil", "", "الجير لسه بارد.", "The gearbox is still cold.")
		default:
			mark("gearoil", "green", "", "")
		}
	}
}

func (a *app) stopLive() {
	a.liveMu.Lock()
	s := a.live
	a.liveMu.Unlock()
	if s != nil {
		s.end()
		<-s.done
	}
}

// take waits for the car to be free, ending live data left running by a page that was closed.
func (a *app) take() {
	for a.stopLive(); !a.mu.TryLock(); a.stopLive() {
		time.Sleep(20 * time.Millisecond)
	}
}

func (a *app) liveStart(q request) (any, error) {
	a.take()
	traceLog = nil
	if q.Demo {
		a.sim = newSim()
		a.sim.running = true
	}
	l, err := a.link(q.Demo)
	var s *liveSession
	if err == nil {
		if s, err = newLive(l, q.VIN, q.NoVIN); err != nil {
			l.Close()
		}
	}
	if err != nil {
		if len(traceLog) > 0 {
			a.write("failed", q.Demo, map[string]any{"path": "/api/live/start", "error": err.Error(), "log": traceLog})
		}
		a.mu.Unlock()
		return nil, err
	}
	s.view.Demo = q.Demo
	a.liveMu.Lock()
	a.live = s
	a.liveMu.Unlock()
	go func() { // keeps app.mu, so nothing else talks to the car meanwhile
		defer a.mu.Unlock()
		defer close(s.done)
		err := s.run()
		l.Close()
		v := s.snapshot()
		v.Ended = true
		var t Text
		if err != nil {
			if !errors.As(err, &t) {
				t = Text{err.Error(), err.Error()}
			}
			v.Error = &t
		}
		if werr := a.write("live", q.Demo, map[string]any{"summary": v, "everySecond": s.series, "log": append([]string{}, traceLog...)}); werr != nil && v.Error == nil {
			t = because("انتهت القراءة لكن ما قدرنا نحفظ التقرير", "Reading ended but the report could not be saved", werr).(Text)
			v.Error = &t
		}
		s.mu.Lock()
		s.view = v
		s.mu.Unlock()
	}()
	return s.snapshot(), nil
}

func (a *app) liveData(request) (any, error) {
	a.liveMu.Lock()
	s := a.live
	a.liveMu.Unlock()
	if s == nil {
		return nil, errNoLive
	}
	s.mu.Lock()
	s.seen = time.Now()
	s.mu.Unlock()
	return s.snapshot(), nil
}

func (a *app) liveStop(q request) (any, error) {
	a.stopLive()
	return a.liveData(q)
}
