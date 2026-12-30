package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// ecu is one computer of a virtual car. ask maps the start of a request, in hex, to its answer.
type ecu struct {
	Addr
	old  bool // knows only the short "are you there"
	deny bool // answers "are you there" with a refusal
	ask  map[string]string
}

func hexed(b []byte) string { return fmt.Sprintf("%X", b) }

func unhex(s string) []byte {
	var b []byte
	fmt.Sscanf(strings.ReplaceAll(s, " ", ""), "%X", &b)
	return b
}

// uds builds a computer that lists faults and gives identification numbers.
func uds(tx, rx uint32, faults string, ids ...string) ecu {
	e := ecu{Addr: Addr{tx, rx, -1, -1, tx > 0x7FF}, ask: map[string]string{"1902": "5902FF" + faults, "14": "54"}}
	for i := 0; i+1 < len(ids); i += 2 {
		e.ask["22"+ids[i]] = "62" + ids[i] + hexed([]byte(ids[i+1]))
	}
	return e
}

// virtual is a whole car: standard engine data from simCar, plus any set of computers.
type virtual struct {
	*simCar
	ecus   []ecu
	wide   bool     // answers the emissions questions on 29-bit addresses
	noise  []uint32 // addresses the car uses for its own traffic
	calls  int
	cutAt  int // the cable comes out after this many exchanges
	muddle *rand.Rand
	watch  func(p []byte) []byte            // answers first, when set
	reply  func(a Addr, p, d []byte) []byte // changes an answer
}

var errCable = say("انقطع", "cable out")

func (v *virtual) step() error {
	if v.calls++; v.cutAt > 0 && v.calls >= v.cutAt {
		return errCable
	}
	return nil
}

func (v *virtual) damage(b []byte) []byte {
	if v.muddle == nil || len(b) == 0 || v.muddle.Intn(3) > 0 {
		return b
	}
	b = append([]byte{}, b...)
	switch v.muddle.Intn(3) {
	case 0:
		return b[:v.muddle.Intn(len(b))]
	case 1:
		b[v.muddle.Intn(len(b))] = byte(v.muddle.Intn(256))
		return b
	}
	return append(b, byte(v.muddle.Intn(256)))
}

func (v *virtual) Wide() bool { return v.wide }

func (v *virtual) Request(p []byte) ([]Reply, error) {
	if err := v.step(); err != nil {
		return nil, err
	}
	rs, err := v.simCar.Request(p)
	for i := range rs {
		rs[i].Data = v.damage(rs[i].Data)
	}
	return rs, err
}

func (v *virtual) Ask(a Addr, p []byte) ([]byte, error) {
	if err := v.step(); err != nil {
		return nil, err
	}
	for _, e := range v.ecus {
		if e.Addr != a {
			continue
		}
		if v.watch != nil {
			if d := v.watch(p); d != nil {
				return d, nil
			}
		}
		h := hexed(p)
		for n := len(h); n > 0; n -= 2 {
			if r, ok := e.ask[h[:n]]; ok {
				d := unhex(r)
				if v.reply != nil {
					d = v.reply(a, p, d)
				}
				return v.damage(d), nil
			}
		}
		return v.damage([]byte{0x7F, p[0], 0x11}), nil
	}
	return nil, nil
}

func (v *virtual) Raw(wide bool, use func(rawCAN) error) error {
	return use(&virtualCAN{v: v, wide: wide})
}

type virtualCAN struct {
	v    *virtual
	wide bool
	in   []canFrame
}

func (c *virtualCAN) Send(id uint32, d []byte) error {
	if err := c.v.step(); err != nil {
		return err
	}
	for _, n := range c.v.noise {
		if n == id {
			return errors.New("sent on an address the car is using")
		}
	}
	for _, e := range c.v.ecus {
		b := d
		if e.Tx != id || e.Wide != c.wide || e.Ext >= 0 && d[0] != byte(e.Ext) {
			continue
		}
		if e.Ext >= 0 {
			b = d[1:]
		}
		switch {
		case b[0] == 2 && b[1] == 0x3E && e.deny:
			c.in = append(c.in, canFrame{e.Rx, pad(e.RxExt, []byte{3, 0x7F, 0x3E, 0x12})})
		case b[0] == 2 && b[1] == 0x3E && !e.old, b[0] == 1 && b[1] == 0x3E && e.old:
			c.in = append(c.in, canFrame{e.Rx, pad(e.RxExt, []byte{b[0], 0x7E})})
		}
	}
	return nil
}

func (c *virtualCAN) Recv(time.Duration) ([]canFrame, error) {
	f := c.in
	c.in = nil
	for _, n := range c.v.noise {
		f = append(f, canFrame{n, []byte{2, 0x7E, 0, 0, 0, 0, 0, 0}})
	}
	return f, nil
}

func fast(t *testing.T) {
	p, v, l := probeWait, verifyWait, listenTime
	probeWait, verifyWait, listenTime = time.Nanosecond, 20*time.Microsecond, 50*time.Microsecond
	t.Cleanup(func() { probeWait, verifyWait, listenTime = p, v, l })
}

func car(vin string, ecus ...ecu) *virtual {
	s := newSim()
	s.vin = vin
	return &virtual{simCar: s, ecus: ecus}
}

func drive(v *virtual) (*FullReport, error) { return fullScan(v, "", false, func(string, int) {}) }

// altima is the car in the workshop: these part numbers were read from it on a real scan.
func altima() *virtual {
	v := car("1N4XPR0G0DEM00001",
		uds(0x7E0, 0x7E8, ""), uds(0x7E1, 0x7E9, ""), uds(0x747, 0x767, "", "F187", "0000000000"), uds(0x74D, 0x76D, ""),
		uds(0x74E, 0x76E, ""), uds(0x752, 0x772, "90011309", "F187", "988209HF5A"), uds(0x758, 0x778, "", "F187", "284B24BAA0"),
		uds(0x7C3, 0x7CB, "", "F187", "284P19HG2A"), uds(0x71D, 0x73D, "", "F187", "284B29HF1A"),
		uds(0x18DA12F1, 0x18DAF112, "", "F187", "237F09HF0B"), uds(0x18DAD1F1, 0x18DAF1D1, "", "F187", "0000000000"),
	)
	v.ecus[8].ask["1902"] = "7F1922" // this one would not list its faults
	v.noise = []uint32{0x180, 0x355, 0x60D}
	return v
}

// f30 is a newer BMW: UDS, six-digit codes, two computers this program has no name for.
func f30() *virtual {
	e := func(at int, faults string) ecu {
		x := uds(0x6F1, 0x600+uint32(at), faults, "F150", "\x0f\x01\x02\x03")
		x.Ext, x.RxExt = at, 0xF1
		return x
	}
	return car("WBAXPR0G0DEM00001", e(0x10, ""), e(0x12, "13010809"), e(0x18, ""), e(0x01, "93094909"), e(0x29, "48076609"),
		e(0x30, ""), e(0x40, "8041B608"), e(0x5D, "800ABF09"), e(0x60, ""), e(0x63, ""), e(0x72, "ABCDEF08"), e(0x78, ""), e(0x77, "1234560"+"9"))
}

// e90 is an older BMW: KWP, four-digit codes.
func e90() *virtual {
	e := func(at int, faults string) ecu {
		n := len(faults) / 6
		return ecu{Addr: Addr{0x6F1, 0x600 + uint32(at), at, 0xF1, false}, old: true,
			ask: map[string]string{"18": fmt.Sprintf("58%02X", n) + faults, "14": "54FF00"}}
	}
	return car("WBAXPR0G0DEM00002", e(0x00, "A6CF24"), e(0x12, "2A8224480A24"), e(0x29, "5DE024"), e(0x40, "A0B224"), e(0x60, ""), e(0x72, "9CAC24E59424"))
}

// w205 stands for a newer Mercedes behind a gateway. Mercedes publishes no address list, so only
// the engine and gearbox are named by address; the part number names the brakes.
func w205() *virtual {
	v := car("WDDXPR0G0DEM00001", uds(0x7E0, 0x7E8, "01000009"), uds(0x7E1, 0x7E9, ""),
		uds(0x6A0, 0x6A8, "C1000009", "F111", "2054314712"), uds(0x6B0, 0x6B8, "", "F111", "2059014103"), uds(0x6C0, 0x6C8, "1FFFFF09"))
	v.ecus[4].deny = true
	return v
}

// kia, golf and the others below carry computers known by address, by part number or by neither.
func kia() *virtual {
	return car("KNAXPR0G0DEM00001", uds(0x7D0, 0x7D8, ""), uds(0x7B7, 0x7BF, "C1100009"), uds(0x7B1, 0x7B9, ""),
		uds(0x7A2, 0x7AA, "", "F100", "\x00\x00DL3 PTG  1.00 1.01 95470-L2000   "), uds(0x7A6, 0x7AE, "", "F187", "99150-L3000"),
		uds(0x7A8, 0x7B0, "", "F187", "95420-L2000"))
}

func golf() *virtual {
	return car("WVWXPR0G0DEM00001", uds(0x757, 0x7C1, ""), uds(0x74E, 0x7B8, "C1100009"), uds(0x70A, 0x774, ""), uds(0x74A, 0x7B4, ""),
		uds(0x769, 0x7D3, ""), uds(0x75B, 0x7C5, "", "F197", "MODULE X", "F187", "5Q0 907 556 B"), uds(0x75C, 0x7C6, "", "F197", "Airbag VW20"),
		uds(0x75D, 0x7C7, "", "F187", "5Q0907951"))
}

func ford() *virtual {
	return car("1FTXPR0G0DEM00001", uds(0x7C4, 0x7CC, "C1100009"), uds(0x7C6, 0x7CE, ""), uds(0x736, 0x73E, ""), uds(0x764, 0x76C, ""),
		uds(0x751, 0x759, "", "F113", "ML3T-14B673-AB"))
}

func accord() *virtual {
	return car("1HGXPR0G0DEM00001", uds(0x18DAB0F1, 0x18DAF1B0, ""), uds(0x18DA77F1, 0x18DAF177, "", "F181", "36936-TVA-A010\x00\x00"),
		uds(0x18DA78F1, 0x18DAF178, "", "F181", "39670-TVA-A110\x00\x00"))
}

func camry() *virtual {
	x := uds(0x750, 0x758, "", "F181", "\x01881624702100\x00\x00")
	x.Ext, x.RxExt = 0x55, 0x55
	return car("4T1XPR0G0DEM00001", uds(0x7D1, 0x7D9, ""), x)
}

// outlander answers on unrelated addresses, and its bus is not quiet.
func outlander() *virtual {
	v := car("JA4XPR0G0DEM00001", uds(0x620, 0x504, ""), uds(0x784, 0x785, ""), uds(0x7A8, 0x7B0, "", "F187", "8638A289"))
	v.noise = []uint32{0x180, 0x6A1}
	return v
}

// Makers without a table: a computer that states its system in plain letters still gets a name.
func volvo() *virtual {
	return car("YV1XPR0G0DEM00001", uds(0x7A8, 0x7B0, "", "F197", "ACC_RADAR"), uds(0x7A9, 0x7B1, "", "F197", "BCM"),
		uds(0x7AA, 0x7B2, "", "F197", "TRAILER2"), uds(0x7AB, 0x7B3, "", "F197", "\x01q afs \x90"))
}

func TestVirtualCars(t *testing.T) {
	fast(t)
	for name, c := range map[string]struct {
		car  *virtual
		want string // computer=name[code: title; ...]
	}{
		"nissan altima": {altima(), `7E0=Engine[] 7E1=Transmission[] 747=Infotainment[] 74D=Power distribution[] 74E=Computer 74E[] ` +
			`752=Airbag (SRS)[B1001-13: Manufacturer-specific code: Body electrics] 758=Body computer[] 7C3=Pedestrian warning sound[] ` +
			`71D=Body computer[?] 18DA12F1=Valve timing[] 18DAD1F1=Computer 18DAD1F1[]`},
		"bmw f30": {f30(), `6F1/10=Central gateway[] 6F1/12=Engine[130108: Intake VANOS position not reached] 6F1/18=Transmission[] ` +
			`6F1/01=Airbag (SRS)[930949: Driver knee airbag, short circuit] 6F1/29=Brakes (ABS)[480766: Parking brake motor, short circuit] ` +
			`6F1/30=Power steering[] 6F1/40=Body and key computer (CAS/FEM)[8041B6: Headlight levelling] ` +
			`6F1/5D=Front camera[800ABF: Camera view temporarily blocked] 6F1/60=Instrument cluster[] 6F1/63=Infotainment[] ` +
			`6F1/72=Lights and body electronics (FRM/REM)[ABCDEF: BMW code in: Lights and body electronics (FRM/REM)] 6F1/78=Air conditioning[] ` +
			`6F1/77=Computer 6F1/77[123456: BMW code in: Computer 6F1/77]`},
		"bmw e90": {e90(), `6F1/00=Body computer[A6CF: Air quality sensor (AUC)] 6F1/12=Engine[2A82: Intake VANOS stiff or jammed; 480A: Diesel particulate filter blocked] ` +
			`6F1/29=Brakes (ABS)[5DE0: Front brake pad wear sensor] 6F1/40=Body and key computer (CAS/FEM)[A0B2: CAS computer power supply] ` +
			`6F1/60=Instrument cluster[] 6F1/72=Lights and body electronics (FRM/REM)[9CAC: Brake light switch; E594: Steering angle message missing]`},
		"kia": {kia(), `7D0=Front radar[] 7B7=Blind spot monitor[U0110: Lost communication with the electric drive motor] 7B1=Parking assist[] ` +
			`7A2=Tailgate[] 7A6=Blind spot monitor, right[] 7A8=Computer 7A8[]`},
		"golf": {golf(), `757=Front radar[] 74E=Blind spot monitor[U0110: Lost communication with the electric drive motor] 70A=Parking sensors[] ` +
			`74A=Driver door[] 769=Rear camera[] 75B=Parking cameras[] 75C=Airbag (SRS)[] 75D=Computer 75D[]`},
		"ford": {ford(), `7C4=Blind spot monitor, left[U0110: Lost communication with the electric drive motor] 7C6=Blind spot monitor, right[] ` +
			`736=Parking sensors[] 764=Front radar[] 751=Tailgate[]`},
		"accord":    {accord(), `18DAB0F1=Front radar[] 18DA77F1=Blind spot monitor, left[] 18DA78F1=Parking sensors[]`},
		"camry":     {camry(), `7D1=Brakes (ABS)[] 750/55=Blind spot monitor[]`},
		"outlander": {outlander(), `620=Body computer[] 784=Brakes (ABS)[] 7A8=Blind spot monitor[]`},
		"volvo":     {volvo(), `7A8=Front radar[] 7A9=Computer 7A9[] 7AA=Trailer module[] 7AB=Computer 7AB[]`},
		"mercedes w205": {w205(), `7E0=Engine[P0100: Mass air flow sensor circuit fault] 7E1=Transmission[] ` +
			`6A0=Brakes (ABS)[U0100: Lost communication with the engine] 6B0=Computer 6B0[] 6C0=Computer 6C0[P1FFF-FF: Manufacturer-specific code: Engine]`},
	} {
		r, err := drive(c.car)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		got := map[string]string{}
		for _, m := range r.Modules {
			s := m.ID + "=" + m.Name.EN + "["
			for i, k := range m.Codes {
				if i > 0 {
					s += "; "
				}
				s += k.Code + ": " + k.Title.EN
			}
			if !m.Read {
				s += "?"
			}
			got[m.ID] = s + "]"
		}
		for _, e := range c.car.ecus {
			id := fmt.Sprintf("%X", e.Tx)
			if e.Ext >= 0 {
				id += fmt.Sprintf("/%02X", e.Ext)
			}
			if got[id] == "" || !strings.Contains(c.want, got[id]) {
				t.Errorf("%s: %s: got %q", name, id, got[id])
			}
			delete(got, id)
		}
		if len(got) > 0 {
			t.Errorf("%s: computers that do not exist: %v", name, got)
		}
	}
}

// A computer that lists its faults only in the extended session, like some gateways' neighbours.
func TestLockedList(t *testing.T) {
	v := car("1N4XPR0G0DEM00001", uds(0x745, 0x765, "40351309"))
	open := false
	v.watch = func(p []byte) []byte {
		switch {
		case p[0] == 0x10:
			open = p[1] == 3
			return []byte{0x50, p[1]}
		case p[0] == 0x19 && !open:
			return []byte{0x7F, 0x19, 0x7F}
		}
		return nil
	}
	m, err := readModule(v, v.ecus[0].Addr, "Nissan")
	if err != nil || !m.Read || len(m.Codes) != 1 || open {
		t.Fatalf("%+v %v, session left open: %v", m, err, open)
	}
}

// The altima's 71D refuses to list its faults; the answer is kept so the cause can be seen.
func TestRefusalShown(t *testing.T) {
	v := altima()
	m, err := readModule(v, v.ecus[8].Addr, "Nissan")
	if err != nil || m.Read || !strings.Contains(m.Refusal, "7F 19 22") {
		t.Fatalf("%+v %v", m, err)
	}
	if m, _ = readModule(v, v.ecus[5].Addr, "Nissan"); m.Refusal != "" {
		t.Error("refusal shown on a computer that was read:", m.Refusal)
	}
}

// clearing a virtual car empties every computer, and a cable pulled out on the way never reports success.
func TestClearVirtualCars(t *testing.T) {
	fast(t)
	save := func(*FullReport) error { return nil }
	for name, build := range map[string]func() *virtual{"altima": altima, "f30": f30, "e90": e90, "w205": w205, "kia": kia, "golf": golf, "ford": ford, "outlander": outlander} {
		ready := func() (*virtual, *FullReport) {
			v := build()
			r, err := drive(v)
			if err != nil {
				t.Fatal(name, err)
			}
			wiped := map[Addr]bool{}
			v.reply = func(a Addr, p, d []byte) []byte {
				if p[0] == 0x14 {
					wiped[a] = true
				}
				if wiped[a] && p[0] == 0x19 {
					return []byte{0x59, 2, 0xFF}
				}
				if wiped[a] && p[0] == 0x18 {
					return []byte{0x58, 0}
				}
				return d
			}
			v.calls = 0
			return v, r
		}
		v, r := ready()
		_, after, err := clearAll(v, r, save, 0)
		if err != nil {
			t.Fatal(name, err)
		}
		for i, m := range after.Modules {
			if len(m.Codes) > 0 || (len(r.Modules[i].Codes) > 0) != (m.Clear == clearDone) {
				t.Errorf("%s %s: %+v", name, m.ID, m)
			}
		}
		for n, all := 1, v.calls; n <= all-4; n++ { // the last few reads are only extra information
			v, r := ready()
			v.cutAt = n
			if _, after, err := clearAll(v, r, save, 0); err == nil {
				t.Errorf("%s: cut at %d of %d reported success: %v", name, n, all, after.Modules)
			}
		}
	}
}

func names(r *FullReport) string {
	var b strings.Builder
	for _, m := range r.Modules {
		fmt.Fprintf(&b, "%s=%s;", m.ID, m.Name.EN)
	}
	return b.String()
}

// A cable pulled out at any moment must give an error, never a report that looks clean.
func TestCableOutAnywhere(t *testing.T) {
	fast(t)
	whole := altima()
	if _, err := drive(whole); err != nil {
		t.Fatal(err)
	}
	for n := 1; n < whole.calls; n += 1 + whole.calls/400*(n&1) {
		v := altima()
		v.cutAt = n
		if r, err := drive(v); err == nil {
			t.Fatalf("cut at %d of %d gave a report: %s", n, whole.calls, names(r))
		}
	}
}

// Damaged answers must not crash the scan or make the report impossible to show.
func TestDamagedAnswers(t *testing.T) {
	fast(t)
	for seed := int64(0); seed < 40; seed++ {
		v := altima()
		v.muddle = rand.New(rand.NewSource(seed))
		r, err := drive(v)
		if err != nil {
			continue
		}
		b, err := json.Marshal(r)
		if err != nil || !bytes.Contains(b, []byte(`"modules"`)) {
			t.Fatal(seed, err)
		}
	}
}

// These numbers were read from real cars and are listed by the opendbc project.
func TestRealPartNumbers(t *testing.T) {
	for _, c := range [][3]string{
		{"Honda", "36802-TYF-E050", "Front radar"}, {"Honda", "8S102-TYA-A020", "Front radar or camera"}, {"Honda", "77959-TYF-G430", "Airbag (SRS)"},
		{"Toyota", "8821FF410500", "Front radar"}, {"Toyota", "8646FV201000 8646G2601400", "Front camera"}, {"Toyota", "F1526K007500", "Brakes (ABS)"},
		{"Hyundai", "YG MFC AT KOR LHD 1.00 1.01 95740-F6100 161129", "Front camera"}, {"Kia", "YG__ SCC FNCUP 1.01 1.01 96400-F6000", "Front radar"},
		{"Mazda", "TC3M-3210X-A-00", "Power steering"}, {"Nissan", "284385FA6A", "Front radar"}, {"Nissan", "284386CA2B", ""}, {"Nissan", "284T26MM0A", "Central gateway"}, {"Nissan", "476606WK9B", "Brakes (ABS)"}, {"Nissan", "284U29HF0A", "Central gateway"},
		{"Porsche", "95B907567J", "Front radar"}, {"Volkswagen", "95B959655G", "Airbag (SRS)"}, {"Ford", "RJ6T-14H102-BBC", "Front camera"},
		{"Chrysler", "68728727AA", ""}, {"Subaru", "afs", ""}, {"Honda", "8821FF410500", ""}, {"", "0ABC1234", ""},
	} {
		if k, _ := partName(c[0], c[1]); k.EN != c[2] {
			t.Errorf("%s %s: %q, want %q", c[0], c[1], k.EN, c[2])
		}
	}
}

func TestEveryKindIsComplete(t *testing.T) {
	seen := map[string]string{}
	for w, k := range kinds {
		if w == "none" {
			continue
		}
		if k.AR == "" || k.EN == "" || seen[k.EN] != "" || seen[k.AR] != "" {
			t.Error(w, k, seen[k.EN], seen[k.AR])
		}
		seen[k.EN], seen[k.AR] = w, w
	}
	for n, g := range moduleGuide {
		if guides[g].meaning.AR == "" || guides[g].meaning.EN == "" {
			t.Error(n, "has no guide", g)
		}
	}
}
