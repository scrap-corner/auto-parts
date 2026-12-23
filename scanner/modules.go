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
	kEngine  = kind{Text{"المكينة", "Engine"}, false}
	kTrans   = kind{Text{"القير", "Transmission"}, false}
	kHybrid  = kind{Text{"نظام الهايبرد", "Hybrid system"}, false}
	kBattery = kind{Text{"بطارية الهايبرد", "Hybrid battery"}, false}
	kMotor   = kind{Text{"المحرك الكهربائي", "Electric motor"}, false}
	kABS     = kind{Text{"الفرامل ABS", "Brakes (ABS)"}, true}
	kPark    = kind{Text{"فرامل الوقوف", "Parking brake"}, true}
	kSRS     = kind{Text{"الإيرباق", "Airbag (SRS)"}, true}
	kEPS     = kind{Text{"الدركسون الكهربائي", "Power steering"}, true}
	kAngle   = kind{Text{"حساس زاوية الدركسون", "Steering angle sensor"}, false}
	kMeter   = kind{Text{"الطبلون", "Instrument cluster"}, false}
	kAC      = kind{Text{"المكيف", "Air conditioning"}, false}
	kRadar   = kind{Text{"الرادار الأمامي", "Front radar"}, false}
	kCamera  = kind{Text{"الكاميرا الأمامية", "Front camera"}, false}
	kAssist  = kind{Text{"مساعدة السائق", "Driver assistance"}, false}
	kBody    = kind{Text{"كمبيوتر الهيكل", "Body computer"}, false}
	kGate    = kind{Text{"البوابة المركزية", "Central gateway"}, false}
	kTele    = kind{Text{"نظام الاتصال", "Telematics"}, false}
)

type place struct {
	tx  uint32
	ext int
}

// Addresses published in the opendbc project (MIT licence).
var toyotaModules = map[place]kind{
	{0x700, -1}: kEngine, {0x701, -1}: kTrans, {0x713, -1}: kBattery, {0x747, -1}: kBattery,
	{0x716, -1}: kMotor, {0x724, -1}: kMotor, {0x730, -1}: kPark, {0x780, -1}: kSRS, {0x784, -1}: kSRS,
	{0x791, -1}: kAssist, {0x7A0, -1}: kEPS, {0x7A1, -1}: kEPS, {0x7B0, -1}: kABS, {0x7B3, -1}: kAngle,
	{0x7C0, -1}: kMeter, {0x7C4, -1}: kAC, {0x7D2, -1}: kHybrid, {0x7E2, -1}: kHybrid,
	{0x750, 0x0F}: kRadar, {0x750, 0x6D}: kCamera, {0x750, 0x2C}: kPark, {0x750, 0x40}: kBody,
	{0x750, 0x5F}: kGate, {0x750, 0xC7}: kTele,
}

var hyundaiModules = map[place]kind{
	{0x7D0, -1}: kRadar, {0x7D1, -1}: kABS, {0x7D4, -1}: kEPS, {0x7C4, -1}: kCamera,
	{0x730, -1}: kAssist, {0x7B1, -1}: kAssist, {0x7B7, -1}: kAssist, {0x7B3, -1}: kAC, {0x7C6, -1}: kMeter,
}

func moduleName(brand string, a Addr) (Text, bool) {
	var m map[place]kind
	switch {
	case strings.HasPrefix(brand, "Toyota"):
		m = toyotaModules
	case brand == "Hyundai" || brand == "Kia":
		m = hyundaiModules
	}
	if k, ok := m[place{a.Tx, a.Ext}]; ok {
		return k.Text, k.critical
	}
	switch a.Tx {
	case 0x7E0, 0x18DA10F1:
		return kEngine.Text, false
	case 0x7E1, 0x18DA18F1:
		return kTrans.Text, false
	}
	id := fmt.Sprintf("%X", a.Tx)
	if a.Ext >= 0 {
		id += fmt.Sprintf("/%02X", a.Ext)
	}
	return Text{"كمبيوتر " + id, "Computer " + id}, false
}
