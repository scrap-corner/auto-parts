package main

import (
	"fmt"
	"strings"
	"time"
)

// Reply is one ECU's answer to an OBD request, starting at the service byte.
type Reply struct {
	ECU  uint32
	Data []byte
}

// Link sends one OBD request to every emissions ECU and collects the answers.
type Link interface {
	Request(payload []byte) ([]Reply, error)
	Voltage() (float64, bool)
	Name() string
	Close()
}

type Code struct {
	Code     string  `json:"code"`
	State    string  `json:"state"` // stored, pending, permanent
	Title    Text    `json:"title"`
	Severity string  `json:"severity"` // red, yellow
	Explain  Explain `json:"explain"`
}

// Text is shown in the language the user picked.
type Text struct {
	AR string `json:"ar"`
	EN string `json:"en"`
}

func (t Text) Error() string { return t.EN }

func say(ar, en string) error { return Text{ar, en} }

// because adds a technical reason to both languages.
func because(ar, en string, why any) error {
	return Text{fmt.Sprintf("%s (%v)", ar, why), fmt.Sprintf("%s (%v)", en, why)}
}

type Report struct {
	Time       string   `json:"time"`
	Adapter    string   `json:"adapter"`
	VIN        string   `json:"vin"`
	VINTyped   bool     `json:"vinTyped,omitempty"` // a person entered it, because the car did not send it
	Maker      Text     `json:"maker"`
	MIL        bool     `json:"mil"`
	Codes      []Code   `json:"codes"`
	Unread     []string `json:"unread"`     // code lists the car did not answer for
	Incomplete int      `json:"incomplete"` // self-tests not finished since the last clear
	KmCleared  *int     `json:"kmCleared"`
	Coolant    *int     `json:"coolant"`
	RPM        *int     `json:"rpm"`
	Volts      *float64 `json:"volts"`
	NoEngine   bool     `json:"noEngine"` // the engine computer gave no standard answers
	Demo       bool     `json:"demo"`
}

var (
	errNoCar         = say("السيارة ما ردت. تأكد أن القطعة ثابتة والكهرباء شغالة (ON).", "The car did not answer. Check that the plug is seated and the ignition is ON.")
	errEngineRunning = say("المكينة شغالة. طفّها، وخلّ الكهرباء على ON، ثم حاول مرة ثانية.", "The engine is running. Turn it off, leave the ignition ON, then try again.")
	errRPMUnknown    = say("ما قدرنا نتأكد أن المكينة مطفية، فما تم المسح.", "We could not confirm the engine is off, so nothing was cleared.")
	errOtherCar      = say("السيارة الموصولة غير السيارة اللي فحصتها. افحصها أولاً.", "This is not the car you scanned. Scan it first.")
	errRejected      = say("السيارة رفضت المسح. خلّ المكينة مطفية والكهرباء على ON، وحاول مرة ثانية. دودج وجيب وكرايسلر 2018 وأحدث، وبعض السيارات الجديدة، تمنع المسح إلا بجهاز مصرح.", "The car refused to clear. Keep the engine off and the ignition ON, then try again. Dodge, Jeep and Chrysler from 2018, and some other new cars, only allow clearing with an authorised tool.")
	errClearUnknown  = say("أرسلنا أمر المسح، لكن السيارة ما أكدته. افحص مرة ثانية عشان تعرف النتيجة.", "The clear command was sent but the car did not confirm it. Scan again to see the result.")
)

// positive keeps answers that match the service (and PID, if given), with the echo removed.
func positive(rs []Reply, svc byte, pid ...byte) []Reply {
	var out []Reply
	for _, r := range rs {
		n := 1 + len(pid)
		if len(r.Data) < n || r.Data[0] != svc+0x40 || (len(pid) > 0 && r.Data[1] != pid[0]) {
			continue
		}
		out = append(out, Reply{r.ECU, r.Data[n:]})
	}
	return out
}

func pid(l Link, p byte, size int) ([]Reply, error) {
	rs, err := l.Request([]byte{1, p})
	if err != nil {
		return nil, err
	}
	var out []Reply
	for _, r := range positive(rs, 1, p) {
		if len(r.Data) >= size {
			out = append(out, r)
		}
	}
	return out, nil
}

func decodeDTC(a, b byte) string {
	return fmt.Sprintf("%c%d%X%02X", "PCBU"[a>>6], a>>4&3, a&15, b)
}

// parseDTCs reads a CAN answer body: a count byte, then two bytes per code.
func parseDTCs(body []byte) []string {
	if len(body) == 0 {
		return nil
	}
	n, body := int(body[0]), body[1:]
	var out []string
	for i := 0; i < n && 2*i+1 < len(body); i++ {
		if a, b := body[2*i], body[2*i+1]; a != 0 || b != 0 {
			out = append(out, decodeDTC(a, b))
		}
	}
	return out
}

func validVIN(b []byte) string {
	v := strings.Trim(string(b), "\x00 ")
	if len(v) == 17 && strings.IndexFunc(v, func(c rune) bool {
		return !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z')
	}) < 0 {
		return v
	}
	return ""
}

// errNeedVIN makes the page ask for the number, or for another try.
var errNeedVIN = say("السيارة ما أرسلت رقم الشاصي.", "The car did not send its chassis number.")

// typedVIN cleans a number that a person entered. The letters I, O and Q are never used.
func typedVIN(s string) (string, error) {
	v := validVIN([]byte(strings.ToUpper(strings.Join(strings.Fields(s), ""))))
	if v == "" || strings.ContainsAny(v, "IOQ") {
		return "", say("رقم الشاصي 17 خانة، أرقام وحروف إنجليزية، وما فيه الحروف I و O و Q.", "A chassis number has 17 letters and digits, and never I, O or Q.")
	}
	return v, nil
}

// identify reads the chassis number. The typed one is used only when the car sends none.
func (r *Report) identify(l Link, typed string) (err error) {
	r.VIN, err = readVIN(l)
	if r.VIN == "" && typed != "" {
		r.VIN, r.VINTyped = typed, true
	}
	r.Maker = maker(r.VIN)
	return err
}

// readVIN asks twice, because some cars miss the first question.
func readVIN(l Link) (string, error) {
	v, err := askVIN(l)
	if v == "" && err == nil {
		v, err = askVIN(l)
	}
	return v, err
}

func askVIN(l Link) (string, error) {
	rs, err := l.Request([]byte{9, 2})
	if err != nil {
		return "", err
	}
	trace("vin > 09 02 < %X", rs)
	for _, r := range positive(rs, 9, 2) {
		if len(r.Data) > 1 {
			if v := validVIN(r.Data[1:]); v != "" {
				return v, nil
			}
		}
	}
	// Newer cars may only answer the UDS form.
	if rs, err = l.Request([]byte{0x22, 0xF1, 0x90}); err != nil {
		return "", err
	}
	trace("vin > 22 F1 90 < %X", rs)
	for _, r := range positive(rs, 0x22, 0xF1) {
		if len(r.Data) > 1 && r.Data[0] == 0x90 {
			if v := validVIN(r.Data[1:]); v != "" {
				return v, nil
			}
		}
	}
	return "", nil
}

// legacy turns the answers of pre-CAN cars (K-line, J1850) into the CAN layout, so the
// rest of the program has one format to read.
func legacy(svc byte, msgs []Reply) []Reply {
	var out []Reply
	at := map[uint32]int{}
	for _, m := range msgs {
		if len(m.Data) == 0 {
			continue
		}
		i, seen := at[m.ECU]
		switch {
		case m.Data[0] == svc+0x40 && (svc == 3 || svc == 7): // three codes per message, no count
			if !seen {
				i = len(out)
				at[m.ECU] = i
				out = append(out, Reply{m.ECU, []byte{svc + 0x40, 0}})
			}
			for b := m.Data[1:]; len(b) >= 2; b = b[2:] {
				if b[0] != 0 || b[1] != 0 {
					out[i].Data = append(out[i].Data, b[0], b[1])
					out[i].Data[1]++
				}
			}
		case m.Data[0] == 0x49 && len(m.Data) > 3 && m.Data[1] == 2: // VIN, four letters at a time
			if !seen {
				i = len(out)
				at[m.ECU] = i
				out = append(out, Reply{m.ECU, []byte{0x49, 2, 1}})
			}
			out[i].Data = append(out[i].Data, m.Data[3:]...)
		default:
			out = append(out, m)
		}
	}
	return out
}

func readRPM(l Link) (*int, error) {
	rs, err := pid(l, 0x0C, 2)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	max := 0
	for _, r := range rs {
		if v := (int(r.Data[0])<<8 | int(r.Data[1])) / 4; v > max {
			max = v
		}
	}
	return &max, nil
}

var errNoList = say("السيارة اتصلت، لكنها ما أرسلت قائمة الأعطال. حاول مرة ثانية.", "The car connected but did not send its fault list. Try again.")

// scan reads the engine computer. typed is a chassis number entered by hand, or empty.
func scan(l Link, typed string) (*Report, error) {
	rep := &Report{Time: time.Now().Format("2006-01-02 15:04"), Adapter: l.Name(), Codes: []Code{}, Unread: []string{}}
	st, err := pid(l, 1, 4)
	if err != nil {
		return nil, err
	}
	if len(st) == 0 {
		return nil, errNoCar
	}
	for _, r := range st {
		d := r.Data
		rep.MIL = rep.MIL || d[0]&0x80 != 0
		// Byte B: bits 0-2 supported, bits 4-6 not complete. C supported, D not complete.
		for i := 0; i < 3; i++ {
			if d[1]>>i&1 == 1 && d[1]>>(i+4)&1 == 1 {
				rep.Incomplete++
			}
		}
		for i := 0; i < 8; i++ {
			if d[2]>>i&1 == 1 && d[3]>>i&1 == 1 {
				rep.Incomplete++
			}
		}
	}
	if err = rep.identify(l, typed); err != nil {
		return nil, err
	}
	for _, m := range []struct {
		svc   byte
		state string
	}{{3, "stored"}, {7, "pending"}, {0x0A, "permanent"}} {
		rs, err := l.Request([]byte{m.svc})
		if err != nil {
			return nil, err
		}
		ok := positive(rs, m.svc)
		if len(ok) == 0 {
			rep.Unread = append(rep.Unread, m.state)
			// Without the main list a report would look clean when it is only unread.
			if m.svc == 3 {
				return rep, errNoList
			}
		}
		seen := map[string]bool{}
		for _, r := range ok {
			for _, c := range parseDTCs(r.Data) {
				if !seen[c] {
					seen[c] = true
					rep.Codes = append(rep.Codes, describe(source{brand: rep.Maker.EN}, c, m.state, 0))
				}
			}
		}
	}
	if rep.RPM, err = readRPM(l); err != nil {
		return nil, err
	}
	if rs, _ := pid(l, 5, 1); len(rs) > 0 {
		v := int(rs[0].Data[0]) - 40
		rep.Coolant = &v
	}
	if rs, _ := pid(l, 0x31, 2); len(rs) > 0 {
		v := int(rs[0].Data[0])<<8 | int(rs[0].Data[1])
		rep.KmCleared = &v
	}
	if v, ok := l.Voltage(); ok {
		rep.Volts = &v
	} else if rs, _ := pid(l, 0x42, 2); len(rs) > 0 {
		v := float64(int(rs[0].Data[0])<<8|int(rs[0].Data[1])) / 1000
		rep.Volts = &v
	}
	return rep, nil
}
