package main

import (
	_ "embed"
	"fmt"
	"strings"
)

// The explanations are part of the program: no internet, account or key is needed.
var (
	//go:embed guides.txt
	guidesTxt string
	//go:embed codes.txt
	codesTxt string

	guides = parseGuides(guidesTxt)
	titles = parseTitles(codesTxt)
)

type guide struct {
	urgency        string // stop, soon, watch
	meaning        Text
	causes, checks []Text
}

type title struct {
	guide string
	Text
}

// Explain tells the owner and the technician what a code means and where to start.
type Explain struct {
	Exact   bool   `json:"exact"` // false: only the affected system is known, not the exact meaning
	Meaning Text   `json:"meaning"`
	Type    *Text  `json:"type,omitempty"` // how the part failed, when the car says so
	Causes  []Text `json:"causes"`
	Checks  []Text `json:"checks"`
	Advice  Text   `json:"advice"`
}

func pair(s string) Text {
	ar, en, _ := strings.Cut(s, "|")
	return Text{strings.TrimSpace(ar), strings.TrimSpace(en)}
}

func pairs(s string) []Text {
	t := pair(s)
	ar, en := strings.Split(t.AR, " ; "), strings.Split(t.EN, " ; ")
	if len(ar) != len(en) {
		panic("guides.txt: languages differ in " + s)
	}
	out := make([]Text, len(ar))
	for i := range ar {
		out[i] = Text{ar[i], en[i]}
	}
	return out
}

func lines(s string) (out []string) {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
			out = append(out, l)
		}
	}
	return out
}

func parseGuides(s string) map[string]*guide {
	out := map[string]*guide{}
	var g *guide
	for _, l := range lines(s) {
		switch rest := l[1:]; l[0] {
		case '@':
			f := strings.Fields(rest)
			g = &guide{urgency: f[1]}
			out[f[0]] = g
		case '?':
			g.meaning = pair(rest)
		case '-':
			g.causes = pairs(rest)
		case '+':
			g.checks = pairs(rest)
		}
	}
	return out
}

func parseTitles(s string) map[string]title {
	out := map[string]title{}
	for _, l := range lines(s) {
		f := strings.SplitN(l, " ", 3)
		out[f[0]] = title{f[1], pair(f[2])}
	}
	return out
}

var advice = map[string]Text{
	"stop":  {"لا تسوق السيارة لين ينفحص السبب.", "Do not drive until the cause has been checked."},
	"now":   {"أصلحه الآن. سوقها بهدوء للورشة فقط.", "Repair now. Drive gently, and only to the workshop."},
	"soon":  {"أصلحه قريب، ولا تأجله لسفر طويل.", "Repair soon, before any long trip."},
	"watch": {"مو عاجل. أصلحه في أقرب صيانة.", "Not urgent. Fix it at the next service."},
}

// source says where a code was read, which helps when the code itself is not in the list.
type source struct {
	brand    string
	guide    string // entry in guides.txt for this computer, if there is one
	critical bool
	name     Text   // the computer, if known
	place    string // its own address on brands that number codes per computer (BMW)
}

// moduleGuide links a computer's name to its entry in guides.txt.
var moduleGuide = map[string]string{
	kTrans.EN: "gearbox", kHybrid.EN: "hybrid", kBattery.EN: "hybridbattery", kMotor.EN: "hybrid", kABS.EN: "abs",
	kPark.EN: "abs", kBooster.EN: "abs", kSRS.EN: "airbag", kEPS.EN: "eps", kAngle.EN: "steerangle", kKey.EN: "immob",
	kImmo.EN: "immob", kCamera.EN: "camera", kRadar.EN: "assist", kFront.EN: "assist", kAssist.EN: "assist",
	kBlind.EN: "blindspot", kBlindL.EN: "blindspot", kBlindR.EN: "blindspot", kSonar.EN: "parksensor", kParking.EN: "parksensor",
	kAround.EN: "camera", kParkCam.EN: "camera", kRearCam.EN: "camera", kDoor.EN: "door", kDoorD.EN: "door", kDoorP.EN: "door",
	kDoors.EN: "door", kLamps.EN: "headlight", kDamping.EN: "chassis", kTyres.EN: "tyresensor",
	"Stability management (ICM)": "abs", "Active anti-roll bars (ARS)": "chassis",
}

// system names the area a code belongs to, from the code's own numbering.
func system(code string) (string, Text) {
	p := code[:3]
	switch {
	case code[0] == 'U' && (p == "U04" || p == "U05"):
		return "data", Text{"معلومات بين الكمبيوترات", "Data between computers"}
	case code[0] == 'U':
		return "comm", Text{"الاتصال بين الكمبيوترات", "Communication between computers"}
	case p == "B00":
		return "airbag", Text{"الإيرباق والأحزمة", "Airbags and belts"}
	case code[0] == 'B':
		return "body", Text{"كهرباء الهيكل", "Body electrics"}
	case code[0] == 'C':
		return "chassis", Text{"الفرامل أو الدركسون أو التعليق", "Brakes, steering or suspension"}
	case p >= "P0A" && p <= "P0F":
		return "hybrid", Text{"نظام الهايبرد", "Hybrid system"}
	case p >= "P07" && p <= "P09":
		return "gearbox", Text{"القير", "Transmission"}
	case p == "P06":
		return "ecu", Text{"كمبيوتر المكينة", "Engine computer"}
	case p == "P03":
		return "engine", Text{"الشرارة والاحتراق", "Ignition and combustion"}
	case p == "P04":
		return "engine", Text{"التحكم في العادم", "Emission control"}
	case p == "P05":
		return "engine", Text{"السرعة والسلنسيه والكهرباء", "Speed, idle and power supply"}
	case p <= "P02":
		return "engine", Text{"البترول والهواء", "Fuel and air"}
	}
	return "engine", Text{"المكينة", "Engine"}
}

func makerSpecific(c string) bool {
	switch c[0] {
	case 'P':
		return c[1] == '1' || c[1] == '3' && c[2] < '4'
	case 'U':
		return c[1] == '1' || c[1] == '2'
	}
	return c[1] == '1' || c[1] == '2'
}

// describe builds the full entry for a code. ftb is the failure type byte, or below 1 if none.
func describe(src source, code, state string, ftb int) Code {
	c := Code{Code: code, State: state, Severity: "yellow"}
	t, ok := titles[family(src.brand)+"/"+src.place+":"+code]
	if !ok {
		t, ok = titles[family(src.brand)+":"+code]
	}
	if !ok {
		t, ok = titles[code]
	}
	e := Explain{Exact: ok}
	bmw := family(src.brand) == "bmw" && src.place != "" // hex codes say nothing about the system by themselves
	if !ok && bmw {
		if t.guide = src.guide; t.guide == "" {
			t.guide = map[bool]string{true: "engine", false: "body"}[src.place == "12"]
		}
		t.Text = Text{"كود خاص بـ BMW في: " + src.name.AR, "BMW code in: " + src.name.EN}
	} else if !ok {
		var area Text
		t.guide, area = system(code)
		if src.guide != "" && t.guide != "comm" && t.guide != "data" {
			t.guide = src.guide
		}
		if makerSpecific(code) {
			t.Text = Text{"كود خاص بالشركة: " + area.AR, "Manufacturer-specific code: " + area.EN}
		} else {
			t.Text = Text{"عطل في: " + area.AR, "Fault in: " + area.EN}
		}
	}
	g := guides[t.guide]
	c.Title = t.Text
	e.Meaning, e.Causes, e.Checks = g.meaning, g.causes, g.checks
	level := g.urgency
	if level != "stop" && src.critical && state == "active" {
		level = "now"
	}
	if level == "stop" || level == "now" {
		c.Severity = "red"
	}
	e.Advice = advice[level]
	if ftb > 0 {
		c.Code = fmt.Sprintf("%s-%02X", code, ftb)
		if f, ok := faultType[byte(ftb)]; ok {
			e.Type = &f
		}
		if step, ok := faultStep(byte(ftb), t.guide); ok {
			e.Checks = append([]Text{step}, e.Checks...)
		}
	}
	c.Explain = e
	return c
}

// faultStep turns the failure type into the first thing to check.
func faultStep(ftb byte, guide string) (Text, bool) {
	switch {
	case guide == "airbag" || guide == "isolation": // never send anyone probing these circuits
		return Text{}, false
	case ftb >= 0x11 && ftb <= 0x1F:
		return Text{"ابدأ بالفيش والسلك بين القطعة والكمبيوتر", "Start with the connector and wire between the part and the computer"}, true
	case ftb == 0x54:
		return Text{"سوّ المعايرة بجهاز يدعمها قبل تبديل أي قطعة", "Run the calibration with a tool that supports it before replacing parts"}, true
	case ftb == 0x55 || ftb == 0x56:
		return Text{"راجع برمجة الكمبيوتر، خصوصاً إذا تبدّل", "Check the computer's configuration, especially if it was replaced"}, true
	case ftb >= 0x81 && ftb <= 0x88:
		return Text{"اقرأ أعطال الكمبيوترات الثانية أول", "Read the other computers' codes first"}, true
	}
	return Text{}, false
}

// Failure type byte from ISO 15031-6 / SAE J2012-DA.
var faultType = map[byte]Text{
	0x11: {"قصر مع الأرضي في الدائرة", "Circuit short to ground"},
	0x12: {"قصر مع البطارية في الدائرة", "Circuit short to battery"},
	0x13: {"قطع في الدائرة", "Circuit open"},
	0x14: {"قصر مع الأرضي أو قطع في الدائرة", "Circuit short to ground or open"},
	0x15: {"قصر مع البطارية أو قطع في الدائرة", "Circuit short to battery or open"},
	0x16: {"جهد الدائرة أقل من الحد", "Circuit voltage below limit"},
	0x17: {"جهد الدائرة أعلى من الحد", "Circuit voltage above limit"},
	0x18: {"تيار الدائرة أقل من الحد", "Circuit current below limit"},
	0x19: {"تيار الدائرة أعلى من الحد", "Circuit current above limit"},
	0x1A: {"مقاومة الدائرة أقل من الحد", "Circuit resistance below limit"},
	0x1B: {"مقاومة الدائرة أعلى من الحد", "Circuit resistance above limit"},
	0x1C: {"جهد الدائرة خارج الحدود", "Circuit voltage out of range"},
	0x1D: {"تيار الدائرة خارج الحدود", "Circuit current out of range"},
	0x1E: {"مقاومة الدائرة خارج الحدود", "Circuit resistance out of range"},
	0x1F: {"الدائرة تقطع وترجع", "Circuit intermittent"},
	0x29: {"الإشارة غير صحيحة", "Signal invalid"},
	0x31: {"ما فيه إشارة", "No signal"},
	0x49: {"عطل إلكتروني داخلي", "Internal electronic failure"},
	0x4B: {"حرارة زايدة", "Over temperature"},
	0x54: {"المعايرة ناقصة", "Missing calibration"},
	0x55: {"غير مبرمج على هذي السيارة", "Not configured"},
	0x56: {"برمجة غير صحيحة أو غير متوافقة", "Invalid or incompatible configuration"},
	0x62: {"إشارات ما تتطابق", "Signals do not match"},
	0x64: {"الإشارة غير منطقية", "Signal not plausible"},
	0x71: {"القطعة المتحركة عالقة", "Actuator stuck"},
	0x72: {"عالق مفتوح", "Actuator stuck open"},
	0x73: {"عالق مغلق", "Actuator stuck closed"},
	0x81: {"بيانات غير صحيحة من كمبيوتر ثاني", "Invalid data received"},
	0x87: {"رسالة مفقودة من كمبيوتر ثاني", "Missing message from another computer"},
	0x88: {"الشبكة متوقفة", "Network bus off"},
	0x92: {"ما يشتغل بشكل صحيح", "Performance or incorrect operation"},
	0x96: {"عطل داخل القطعة", "Component internal failure"},
	0x98: {"القطعة حارة زيادة", "Component over temperature"},
}
