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
	kDoor     = kind{Text{"باب الشنطة", "Tailgate"}, false}
	kPower    = kind{Text{"توزيع الكهرباء", "Power distribution"}, false}
	kRearCam  = kind{Text{"كاميرا الخلف", "Rear camera"}, false}
	kBooster  = kind{Text{"معزز الفرامل", "Brake booster"}, true}
	kImmo     = kind{Text{"نظام حماية المفتاح", "Immobiliser"}, false}
	kTransfer = kind{Text{"الدبل والدفع الرباعي", "Four-wheel drive"}, false}
	kTele     = kind{Text{"نظام الاتصال", "Telematics"}, false}
	kBlindL   = kind{Text{"النقطة العمياء يسار", "Blind spot monitor, left"}, false}
	kBlindR   = kind{Text{"النقطة العمياء يمين", "Blind spot monitor, right"}, false}
	kFront    = kind{Text{"الرادار أو الكاميرا الأمامية", "Front radar or camera"}, false}
	kSonar    = kind{Text{"حساسات الوقوف", "Parking sensors"}, false}
	kParking  = kind{Text{"مساعد الوقوف", "Parking assist"}, false}
	kAround   = kind{Text{"كاميرات الوقوف", "Parking cameras"}, false}
	kParkCam  = kind{Text{"كاميرا الوقوف", "Parking camera"}, false}
	kNight    = kind{Text{"الرؤية الليلية", "Night vision"}, false}
	kDoorD    = kind{Text{"باب السائق", "Driver door"}, false}
	kDoorP    = kind{Text{"باب الراكب الأمامي", "Front passenger door"}, false}
	kDoors    = kind{Text{"كمبيوتر باب", "Door module"}, false}
	kLamps    = kind{Text{"الأنوار الأمامية", "Headlights"}, false}
	kTrailer  = kind{Text{"وصلة المقطورة", "Trailer module"}, false}
	kDamping  = kind{Text{"نظام التعليق", "Suspension"}, false}
	kShifter  = kind{Text{"عصا القير الإلكترونية", "Electronic gear selector"}, false}
	kAmp      = kind{Text{"مضخم الصوت", "Sound amplifier"}, false}
	kHUD      = kind{Text{"شاشة العرض على الزجاج", "Head-up display"}, false}
	kCharger  = kind{Text{"شاحن الهاتف اللاسلكي", "Wireless phone charger"}, false}
	kSound    = kind{Text{"صوت تنبيه المشاة", "Pedestrian warning sound"}, false}
	kValves   = kind{Text{"توقيت البلوف", "Valve timing"}, false}
)

// kinds gives each name the word that parts.txt uses for it.
var kinds = map[string]kind{
	"none": {}, "engine": kEngine, "gearbox": kTrans, "hybrid": kHybrid, "hybridbattery": kBattery, "motor": kMotor, "abs": kABS,
	"parkbrake": kPark, "booster": kBooster, "srs": kSRS, "eps": kEPS, "angle": kAngle, "column": kColumn, "meter": kMeter,
	"climate": kAC, "radar": kRadar, "camera": kCamera, "frontassist": kFront, "assist": kAssist, "blind": kBlind,
	"blindleft": kBlindL, "blindright": kBlindR, "parksens": kSonar, "parkassist": kParking, "around": kAround,
	"parkcam": kParkCam, "rearcam": kRearCam, "night": kNight, "body": kBody, "gateway": kGate, "power": kPower, "key": kKey,
	"immo": kImmo, "driverdoor": kDoorD, "passengerdoor": kDoorP, "door": kDoors, "tailgate": kDoor, "roof": kRoof, "seat": kSeat,
	"tyres": kTyres, "headlights": kLamps, "trailer": kTrailer, "awd": kTransfer, "suspension": kDamping, "shifter": kShifter,
	"radio": kRadio, "amplifier": kAmp, "telematics": kTele, "hud": kHUD, "charger": kCharger, "sound": kSound, "valves": kValves,
}

type place struct {
	tx  uint32
	ext int
}

// Addresses published by the opendbc project (MIT licence) and by owners who mapped their cars.
var toyotaModules = map[place]kind{
	{0x700, -1}: kEngine, {0x701, -1}: kTrans, {0x713, -1}: kBattery, {0x747, -1}: kBattery,
	{0x716, -1}: kMotor, {0x724, -1}: kMotor, {0x730, -1}: kPark, {0x780, -1}: kSRS, {0x784, -1}: kSRS,
	{0x791, -1}: kAssist, {0x7D1, -1}: kABS, {0x7A0, -1}: kEPS, {0x7A1, -1}: kEPS, {0x7B0, -1}: kABS, {0x7B3, -1}: kAngle,
	{0x7C0, -1}: kMeter, {0x7C4, -1}: kAC, {0x7D2, -1}: kHybrid, {0x7E2, -1}: kHybrid,
	{0x750, 0x0F}: kRadar, {0x750, 0x6D}: kCamera, {0x750, 0x2C}: kPark, {0x750, 0x40}: kBody,
	{0x750, 0x5F}: kGate, {0x750, 0xC7}: kTele,
	{0x705, -1}: kMotor, {0x790, -1}: kAssist, {0x7A2, -1}: kRearCam, {0x750, 0x29}: kBooster, {0x750, 0x2A}: kTyres,
	{0x750, 0x41}: kBlind, {0x750, 0x42}: kBlind, {0x750, 0x79}: kSigns, {0x750, 0x7A}: kLane, {0x750, 0x7C}: kLights,
	{0x750, 0xAD}: kRoof, {0x750, 0xB8}: kDoor, {0x750, 0xE9}: kPower,
}

var hyundaiModules = map[place]kind{
	{0x7D0, -1}: kRadar, {0x7D1, -1}: kABS, {0x7D4, -1}: kEPS, {0x7C4, -1}: kCamera,
	{0x730, -1}: kAssist, {0x7B1, -1}: kParking, {0x7B7, -1}: kBlind, {0x755, -1}: kBlindR, {0x7B3, -1}: kAC, {0x7C6, -1}: kMeter,
	{0x7A0, -1}: kBody, {0x7A3, -1}: kSeat, {0x7A5, -1}: kKey, {0x7D2, -1}: kSRS,
	{0x770, -1}: kBody, {0x725, -1}: kCharger, {0x736, -1}: kSound,
}

var brandModules = map[string]map[place]kind{
	"toyota":  toyotaModules,
	"hyundai": hyundaiModules,
	"chrysler": {
		{0x742, -1}: kMeter, {0x744, -1}: kSRS, {0x747, -1}: kABS, {0x753, -1}: kRadar, {0x75A, -1}: kEPS,
		{0x761, -1}: kEPS, {0x7E2, -1}: kHybrid, {0x18DA28F1, -1}: kABS, {0x18DA30F1, -1}: kEPS,
		{0x18DA40F1, -1}: kBody, {0x18DA60F1, -1}: kMeter, {0x18DAC0F1, -1}: kSRS,
	},
	"honda": {
		{0x18DA1EF1, -1}: kTrans, {0x18DA28F1, -1}: kABS, {0x18DA2BF1, -1}: kBooster, {0x18DA30F1, -1}: kEPS,
		{0x18DA53F1, -1}: kSRS, {0x18DA60F1, -1}: kMeter, {0x18DAB0F1, -1}: kRadar, {0x18DAB5F1, -1}: kCamera,
		{0x18DAEFF1, -1}: kGate, {0x18DA0BF1, -1}: kShifter, {0x18DA61F1, -1}: kHUD,
	},
	"mazda": {
		{0x706, -1}: kCamera, {0x730, -1}: kEPS, {0x760, -1}: kABS, {0x764, -1}: kRadar,
		{0x720, -1}: kMeter, {0x724, -1}: kColumn, {0x726, -1}: kBody, {0x727, -1}: kRadio, {0x737, -1}: kSRS, {0x7D0, -1}: kRadio,
	},
	"ford": {
		{0x706, -1}: kCamera, {0x730, -1}: kEPS, {0x760, -1}: kABS, {0x764, -1}: kRadar,
		{0x720, -1}: kMeter, {0x724, -1}: kColumn, {0x726, -1}: kBody, {0x727, -1}: kRadio, {0x737, -1}: kSRS, {0x7D0, -1}: kRadio,
		{0x7C4, -1}: kBlindL, {0x7C6, -1}: kBlindR, {0x736, -1}: kSonar, {0x716, -1}: kGate, {0x732, -1}: kShifter,
		{0x733, -1}: kAC, {0x734, -1}: kLamps, {0x740, -1}: kDoorD, {0x741, -1}: kDoorP, {0x754, -1}: kTele,
		{0x775, -1}: kDoor, {0x791, -1}: kTrailer, {0x6F0, -1}: kPower,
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
		{0x74E, -1}: kBlind, {0x70A, -1}: kSonar, {0x769, -1}: kRearCam, {0x746, -1}: kAC, {0x74A, -1}: kDoorD, {0x74B, -1}: kDoorP,
		{0x73E, -1}: kDoors, {0x73F, -1}: kDoors, {0x74C, -1}: kSeat, {0x74D, -1}: kSeat, {0x732, -1}: kKey, {0x752, -1}: kPark,
		{0x70F, -1}: kTransfer, {0x70C, -1}: kColumn, {0x747, -1}: kTrailer, {0x772, -1}: kDamping, {0x773, -1}: kRadio,
	},
	"gm": {
		{0x241, -1}: kBody, {0x243, -1}: kABS, {0x244, -1}: kRadio, {0x24B, -1}: kAssist, {0x24C, -1}: kMeter,
	},
	"mitsubishi": { // these answer on unrelated addresses
		{0x620, -1}: kBody, {0x6A0, -1}: kMeter, {0x6E0, -1}: kSRS, {0x688, -1}: kAC, {0x784, -1}: kABS, {0x796, -1}: kEPS, {0x773, -1}: kKey,
	},
	"psa":     {{0x6B6, -1}: kRadar, {0x764, -1}: kRadio},
	"renault": {{0x745, -1}: kBody},
	"bmw": {
		{0x6F1, 0x00}: kBody, {0x6F1, 0x01}: kSRS, {0x6F1, 0x06}: kAround, {0x6F1, 0x37}: kAmp, {0x6F1, 0x6D}: kSeat, {0x6F1, 0x6E}: kSeat, {0x6F1, 0x0D}: kDoor, {0x6F1, 0x10}: kGate,
		{0x6F1, 0x12}: kEngine, {0x6F1, 0x18}: kTrans, {0x6F1, 0x29}: kABS, {0x6F1, 0x30}: kEPS, {0x6F1, 0x5D}: kCamera,
		{0x6F1, 0x60}: kMeter, {0x6F1, 0x61}: kTele, {0x6F1, 0x63}: kRadio, {0x6F1, 0x56}: kRoof, {0x6F1, 0x78}: kAC,
		{0x6F1, 0x1C}: {Text{"حساسات الثبات ICM", "Stability management (ICM)"}, true},
		{0x6F1, 0x23}: {Text{"موازن الهيكل ARS", "Active anti-roll bars (ARS)"}, true},
		{0x6F1, 0x40}: {Text{"كمبيوتر الهيكل والمفتاح CAS/FEM", "Body and key computer (CAS/FEM)"}, false},
		{0x6F1, 0x67}: {Text{"عجلة تحكم iDrive", "iDrive controller"}, false},
		{0x6F1, 0x72}: {Text{"الأنوار وكهرباء الهيكل FRM/REM", "Lights and body electronics (FRM/REM)"}, false},
	},
}

// family groups brands that share diagnostic addresses and part numbers.
func family(brand string) string {
	for prefix, f := range map[string]string{
		"Toyota": "toyota", "Hyundai": "hyundai", "Kia": "hyundai", "Genesis": "hyundai", "Chrysler": "chrysler",
		"Honda": "honda", "Ford": "ford", "Mazda": "mazda", "Mitsubishi": "mitsubishi", "Mercedes": "mercedes",
		"Peugeot": "psa", "Citroen": "psa", "Renault": "renault", "Volvo": "volvo", "Nissan": "nissan", "Subaru": "subaru",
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
