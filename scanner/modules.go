package main

import (
	"fmt"
	"strings"
)

type kind struct {
	Text
	critical bool
}

var (
	kEngine   = kind{Text{"المكينة", "Engine"}, false}
	kTrans    = kind{Text{"القير", "Transmission"}, false}
	kHybrid   = kind{Text{"نظام الهايبرد", "Hybrid system"}, false}
	kBattery  = kind{Text{"بطارية الهايبرد", "Hybrid battery"}, false}
	kMotor    = kind{Text{"المحرك الكهربائي", "Electric motor"}, false}
	kABS      = kind{Text{"الفرامل ABS", "Brakes (ABS)"}, true}
	kPark     = kind{Text{"فرامل الوقوف", "Parking brake"}, true}
	kSRS      = kind{Text{"الإيرباق", "Airbag (SRS)"}, true}
	kEPS      = kind{Text{"الدركسون الكهربائي", "Power steering"}, true}
	kAngle    = kind{Text{"حساس زاوية الدركسون", "Steering angle sensor"}, false}
	kMeter    = kind{Text{"الطبلون", "Instrument cluster"}, false}
	kAC       = kind{Text{"المكيف", "Air conditioning"}, false}
	kRadar    = kind{Text{"الرادار الأمامي", "Front radar"}, false}
	kCamera   = kind{Text{"الكاميرا الأمامية", "Front camera"}, false}
	kAssist   = kind{Text{"مساعدة السائق", "Driver assistance"}, false}
	kBody     = kind{Text{"كمبيوتر الهيكل", "Body computer"}, false}
	kGate     = kind{Text{"البوابة المركزية", "Central gateway"}, false}
	kKey      = kind{Text{"المفتاح الذكي", "Smart key"}, false}
	kRadio    = kind{Text{"الشاشة والمسجل", "Infotainment"}, false}
	kSeat     = kind{Text{"الكرسي الكهربائي", "Power seat"}, false}
	kColumn   = kind{Text{"أزرار وعمود الدركسون", "Steering column"}, false}
	kTyres    = kind{Text{"ضغط الإطارات", "Tyre pressure"}, false}
	kBlind    = kind{Text{"النقطة العمياء", "Blind spot monitor"}, false}
	kSigns    = kind{Text{"قراءة لوحات الطريق", "Road sign assist"}, false}
	kLane     = kind{Text{"تنبيه المسار", "Lane departure alert"}, false}
	kLights   = kind{Text{"الأنوار العالية التلقائية", "Automatic high beam"}, false}
	kRoof     = kind{Text{"فتحة السقف", "Sliding roof"}, false}
	kDoor     = kind{Text{"الباب الخلفي", "Back door"}, false}
	kPower    = kind{Text{"توزيع الكهرباء", "Power distribution"}, false}
	kRearCam  = kind{Text{"كاميرا الخلف", "Rear camera"}, false}
	kBooster  = kind{Text{"معزز الفرامل", "Brake booster"}, true}
	kImmo     = kind{Text{"نظام حماية المفتاح", "Immobiliser"}, false}
	kTransfer = kind{Text{"الدبل والدفع الرباعي", "Four-wheel drive"}, false}
	kTele     = kind{Text{"نظام الاتصال", "Telematics"}, false}
)

// nissanParts names a Nissan or Infiniti computer from the first five characters of the part
// number it reports, as Nissan's own parts catalogue does.
var nissanParts = map[string]kind{
	"98820": kSRS, "284B1": kBody, "284B2": kBody, "284B7": kPower, "284E7": kAssist, "284U1": kGate, "284Z0": kGate,
	"31036": kTrans, "23703": kEngine, "23710": kEngine,
	"284A1": {Text{"كاميرات الوقوف", "Parking cameras"}, false},
	"28532": {Text{"حساسات الوقوف", "Parking sensors"}, false},
	"47660": kABS, "28500": kEPS, "28501": kEPS, "24810": kMeter, "27760": kAC, "284B6": kPower, "284T1": kGate,
	"28185": kRadio, "25915": kRadio, "28231": kRadio, "28387": kRadio, "285E1": kKey, "28595": kKey,
	"28590": kImmo, "28591": kImmo, "40720": kTyres, "33084": kTransfer, "41650": kTransfer,
	"284K0": kBlind, "284K1": kBlind, "284N0": kBlind, "28565": kSeat, "98800": kSeat,
	"284P1": {Text{"صوت تنبيه المشاة", "Pedestrian warning sound"}, false},
	"237F0": {Text{"توقيت البلوف", "Valve timing"}, false},
}

// partName recognises a computer by its part number. Nissan uses five characters for the kind of
// part, then five for the version. Mercedes uses three digits for the model, then three for the
// group; only the brake group always means one computer.
func partName(brand, part string) (kind, bool) {
	part = strings.NewReplacer("-", "", " ", "").Replace(part)
	if strings.HasPrefix(brand, "Mercedes") {
		part = strings.TrimPrefix(part, "A")
		if len(part) >= 10 && strings.Trim(part[:10], "0123456789") == "" && part[3:6] == "431" {
			return kABS, true
		}
		return kind{}, false
	}
	if family(brand) != "nissan" || len(part) != 10 {
		return kind{}, false
	}
	k, ok := nissanParts[part[:5]]
	return k, ok
}

type place struct {
	tx  uint32
	ext int
}

// Addresses published by the opendbc project (MIT licence) and by owners who mapped their cars.
var toyotaModules = map[place]kind{
	{0x700, -1}: kEngine, {0x701, -1}: kTrans, {0x713, -1}: kBattery, {0x747, -1}: kBattery,
	{0x716, -1}: kMotor, {0x724, -1}: kMotor, {0x730, -1}: kPark, {0x780, -1}: kSRS, {0x784, -1}: kSRS,
	{0x791, -1}: kAssist, {0x7A0, -1}: kEPS, {0x7A1, -1}: kEPS, {0x7B0, -1}: kABS, {0x7B3, -1}: kAngle,
	{0x7C0, -1}: kMeter, {0x7C4, -1}: kAC, {0x7D2, -1}: kHybrid, {0x7E2, -1}: kHybrid,
	{0x750, 0x0F}: kRadar, {0x750, 0x6D}: kCamera, {0x750, 0x2C}: kPark, {0x750, 0x40}: kBody,
	{0x750, 0x5F}: kGate, {0x750, 0xC7}: kTele,
	{0x705, -1}: kMotor, {0x790, -1}: kAssist, {0x7A2, -1}: kRearCam, {0x750, 0x29}: kBooster, {0x750, 0x2A}: kTyres,
	{0x750, 0x41}: kBlind, {0x750, 0x42}: kBlind, {0x750, 0x79}: kSigns, {0x750, 0x7A}: kLane, {0x750, 0x7C}: kLights,
	{0x750, 0xAD}: kRoof, {0x750, 0xB8}: kDoor, {0x750, 0xE9}: kPower,
}

var hyundaiModules = map[place]kind{
	{0x7D0, -1}: kRadar, {0x7D1, -1}: kABS, {0x7D4, -1}: kEPS, {0x7C4, -1}: kCamera,
	{0x730, -1}: kAssist, {0x7B1, -1}: kAssist, {0x7B7, -1}: kAssist, {0x7B3, -1}: kAC, {0x7C6, -1}: kMeter,
	{0x7A0, -1}: kBody, {0x7A3, -1}: kSeat, {0x7A5, -1}: kKey, {0x7D2, -1}: kSRS,
}

var brandModules = map[string]map[place]kind{
	"toyota":  toyotaModules,
	"hyundai": hyundaiModules,
	"chrysler": {
		{0x742, -1}: kMeter, {0x744, -1}: kSRS, {0x747, -1}: kABS, {0x753, -1}: kRadar, {0x75A, -1}: kEPS,
		{0x761, -1}: kEPS, {0x7E2, -1}: kHybrid, {0x18DA28F1, -1}: kABS, {0x18DA30F1, -1}: kEPS,
		{0x18DA60F1, -1}: kMeter, {0x18DAC0F1, -1}: kSRS,
	},
	"honda": {
		{0x18DA1EF1, -1}: kTrans, {0x18DA28F1, -1}: kABS, {0x18DA2BF1, -1}: kABS, {0x18DA30F1, -1}: kEPS,
		{0x18DA53F1, -1}: kSRS, {0x18DA60F1, -1}: kMeter, {0x18DAB0F1, -1}: kRadar, {0x18DAB5F1, -1}: kCamera,
		{0x18DAEFF1, -1}: kGate,
	},
	"ford": {
		{0x706, -1}: kCamera, {0x730, -1}: kEPS, {0x760, -1}: kABS, {0x764, -1}: kRadar,
		{0x720, -1}: kMeter, {0x724, -1}: kColumn, {0x726, -1}: kBody, {0x727, -1}: kRadio, {0x737, -1}: kSRS, {0x7D0, -1}: kRadio,
	},
	"nissan": {
		{0x707, -1}: kCamera, {0x740, -1}: kABS, {0x742, -1}: kEPS, {0x743, -1}: kMeter, {0x18DAD0F1, -1}: kGate,
		{0x744, -1}: kAC, {0x745, -1}: kBody, {0x747, -1}: kRadio, {0x74D, -1}: kPower,
	},
	"subaru": {
		{0x746, -1}: kEPS, {0x787, -1}: kCamera, {0x7A2, -1}: kEngine, {0x7A3, -1}: kTrans, {0x7B0, -1}: kABS,
	},
	"vw": {
		{0x712, -1}: kEPS, {0x715, -1}: kSRS, {0x74F, -1}: kCamera, {0x757, -1}: kRadar,
		{0x70E, -1}: kBody, {0x710, -1}: kGate, {0x713, -1}: kABS, {0x714, -1}: kMeter,
	},
	"gm": {
		{0x241, -1}: kBody, {0x243, -1}: kABS, {0x244, -1}: kRadio, {0x24B, -1}: kCamera, {0x24C, -1}: kMeter, {0x251, -1}: kAC,
	},
	"bmw": {
		{0x6F1, 0x00}: kBody, {0x6F1, 0x01}: kSRS, {0x6F1, 0x06}: kRearCam, {0x6F1, 0x0D}: kDoor, {0x6F1, 0x10}: kGate,
		{0x6F1, 0x12}: kEngine, {0x6F1, 0x18}: kTrans, {0x6F1, 0x29}: kABS, {0x6F1, 0x30}: kEPS, {0x6F1, 0x5D}: kCamera,
		{0x6F1, 0x60}: kMeter, {0x6F1, 0x61}: kTele, {0x6F1, 0x63}: kRadio, {0x6F1, 0x56}: kRoof, {0x6F1, 0x78}: kAC,
		{0x6F1, 0x1C}: {Text{"حساسات الثبات ICM", "Stability management (ICM)"}, true},
		{0x6F1, 0x23}: {Text{"موازن الهيكل ARS", "Active anti-roll bars (ARS)"}, true},
		{0x6F1, 0x40}: {Text{"كمبيوتر الهيكل والمفتاح CAS/FEM", "Body and key computer (CAS/FEM)"}, false},
		{0x6F1, 0x67}: {Text{"عجلة تحكم iDrive", "iDrive controller"}, false},
		{0x6F1, 0x72}: {Text{"الأنوار وكهرباء الهيكل FRM/REM", "Lights and body electronics (FRM/REM)"}, false},
	},
}

// family groups brands that share diagnostic addresses.
func family(brand string) string {
	for prefix, f := range map[string]string{
		"Toyota": "toyota", "Hyundai": "hyundai", "Kia": "hyundai", "Genesis": "hyundai", "Chrysler": "chrysler",
		"Honda": "honda", "Ford": "ford", "Mazda": "ford", "Nissan": "nissan", "Subaru": "subaru",
		"Volkswagen": "vw", "Audi": "vw", "Skoda": "vw", "SEAT": "vw", "General Motors": "gm", "BMW": "bmw", "MINI": "bmw",
	} {
		if strings.HasPrefix(brand, prefix) {
			return f
		}
	}
	return ""
}

func moduleName(brand string, a Addr) (name Text, critical, known bool) {
	if k, ok := brandModules[family(brand)][place{a.Tx, a.Ext}]; ok {
		return k.Text, k.critical, true
	}
	switch a.Tx {
	case 0x7E0, 0x18DA10F1:
		return kEngine.Text, false, true
	case 0x7E1, 0x18DA18F1:
		return kTrans.Text, false, true
	}
	id := fmt.Sprintf("%X", a.Tx)
	if a.Ext >= 0 {
		id += fmt.Sprintf("/%02X", a.Ext)
	}
	return Text{"كمبيوتر " + id, "Computer " + id}, false, false
}
