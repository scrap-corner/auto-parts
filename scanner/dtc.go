package main

import "strings"

var makers = map[string]Text{"JT": {"تويوتا / لكزس", "Toyota / Lexus"}, "4T": {"تويوتا", "Toyota"}, "5T": {"تويوتا", "Toyota"}, "2T": {"تويوتا", "Toyota"}, "JN": {"نيسان / إنفينيتي", "Nissan / Infiniti"}, "1N": {"نيسان", "Nissan"}, "5N": {"نيسان", "Nissan"}, "JH": {"هوندا", "Honda"}, "1H": {"هوندا", "Honda"}, "2H": {"هوندا", "Honda"}, "KMH": {"هيونداي", "Hyundai"}, "KM8": {"هيونداي", "Hyundai"}, "KNA": {"كيا", "Kia"}, "KND": {"كيا", "Kia"}, "JM": {"مازدا", "Mazda"}, "JA": {"ميتسوبيشي", "Mitsubishi"}, "JM8": {"مازدا", "Mazda"}, "JS": {"سوزوكي", "Suzuki"}, "JF": {"سوبارو", "Subaru"}, "1FA": {"فورد", "Ford"}, "1FT": {"فورد", "Ford"}, "1FM": {"فورد", "Ford"}, "1G": {"جنرال موتورز", "General Motors"}, "2G": {"جنرال موتورز", "General Motors"}, "3G": {"جنرال موتورز", "General Motors"}, "1C": {"كرايسلر / دودج / جيب", "Chrysler / Dodge / Jeep"}, "2C": {"كرايسلر / دودج", "Chrysler / Dodge"}, "WBA": {"بي إم دبليو", "BMW"}, "WBS": {"بي إم دبليو", "BMW"}, "WDB": {"مرسيدس", "Mercedes-Benz"}, "WDD": {"مرسيدس", "Mercedes-Benz"}, "W1K": {"مرسيدس", "Mercedes-Benz"}, "WAU": {"أودي", "Audi"}, "WVW": {"فولكس واجن", "Volkswagen"}, "WP0": {"بورش", "Porsche"}, "WP1": {"بورش", "Porsche"}, "SAL": {"لاند روفر", "Land Rover"}}

func maker(vin string) Text {
	for n := 3; n >= 2; n-- {
		if len(vin) == 17 {
			if m := makers[vin[:n]]; m.EN != "" {
				return m
			}
		}
	}
	return Text{}
}

// code -> title | likely causes. A leading ! marks a fault that should stop the driver.
var dtcText = map[string]string{
	"P0100": "خلل في حساس كمية الهواء|حساس الهواء MAF أو الفيش",
	"P0101": "قراءة حساس الهواء غير منطقية|حساس هواء متسخ أو تهريب هواء أو فلتر",
	"P0102": "إشارة حساس الهواء منخفضة|الحساس أو الأسلاك",
	"P0113": "إشارة حساس حرارة الهواء مرتفعة|الحساس أو فيش مفصول",
	"P0117": "إشارة حساس حرارة الماء منخفضة|الحساس أو الأسلاك",
	"P0118": "إشارة حساس حرارة الماء مرتفعة|الحساس أو فيش مفصول",
	"P0121": "قراءة حساس الدعسة/الثروتل غير منطقية|بوابة الهواء أو حساسها",
	"P0125": "المكينة ما توصل حرارة التشغيل|بلف الحرارة أو حساس الحرارة",
	"P0128": "حرارة المكينة أقل من الطبيعي|بلف الحرارة عالق مفتوح أو نقص ماء",
	"P0131": "جهد حساس الأكسجين منخفض (بنك 1)|حساس الأكسجين أو تهريب عادم",
	"P0133": "حساس الأكسجين بطيء (بنك 1)|حساس الأكسجين أو تهريب",
	"P0135": "سخان حساس الأكسجين (بنك 1)|الحساس أو الفيوز أو الأسلاك",
	"P0141": "سخان حساس الأكسجين الخلفي (بنك 1)|الحساس أو الفيوز أو الأسلاك",
	"P0171": "خليط الوقود فقير (بنك 1)|تهريب هواء أو حساس هواء متسخ أو ضعف ضغط البترول",
	"P0172": "خليط الوقود غني (بنك 1)|بخاخ يهرب أو حساس هواء أو ضغط بترول عالي",
	"P0174": "خليط الوقود فقير (بنك 2)|تهريب هواء أو حساس هواء متسخ أو ضعف ضغط البترول",
	"P0175": "خليط الوقود غني (بنك 2)|بخاخ يهرب أو حساس هواء أو ضغط بترول عالي",
	"P0201": "دائرة البخاخ 1|البخاخ أو الأسلاك", "P0202": "دائرة البخاخ 2|البخاخ أو الأسلاك",
	"P0203": "دائرة البخاخ 3|البخاخ أو الأسلاك", "P0204": "دائرة البخاخ 4|البخاخ أو الأسلاك",
	"P0217": "!ارتفاع حرارة المكينة|نقص ماء أو مروحة أو طرمبة ماء. وقّف المكينة",
	"P0299": "ضغط التيربو أقل من المطلوب|تهريب هوز أو بلف التيربو أو التيربو",
	"P0325": "حساس الطرق (بنك 1)|حساس الطرق أو الأسلاك",
	"P0335": "حساس الكرنك|الحساس أو الأسلاك. ممكن تطفي السيارة فجأة",
	"P0340": "حساس الكامة|الحساس أو الأسلاك أو توقيت المكينة",
	"P0401": "تدفق EGR غير كافي|بلف EGR أو كربون في المجاري",
	"P0420": "كفاءة دبة التلوث منخفضة (بنك 1)|دبة التلوث أو حساس الأكسجين أو تهريب عادم",
	"P0430": "كفاءة دبة التلوث منخفضة (بنك 2)|دبة التلوث أو حساس الأكسجين أو تهريب عادم",
	"P0440": "نظام أبخرة البترول|غطا التانكي أو تهريب في النظام",
	"P0442": "تهريب صغير في أبخرة البترول|غطا التانكي أو هوز",
	"P0455": "تهريب كبير في أبخرة البترول|غطا التانكي مفتوح أو هوز مفصول",
	"P0500": "حساس سرعة السيارة|الحساس أو الأسلاك",
	"P0505": "نظام السلنسيه|بوابة الهواء أو تهريب هواء",
	"P0507": "السلنسيه أعلى من الطبيعي|تهريب هواء أو بوابة هواء متسخة",
	"P0520": "!دائرة حساس ضغط الزيت|افحص مستوى الزيت فوراً، ثم الحساس",
	"P0524": "!ضغط زيت المكينة منخفض|نقص زيت أو طرمبة الزيت. وقّف المكينة",
	"P0560": "جهد كهرباء السيارة غير طبيعي|البطارية أو الدينمو",
	"P0562": "جهد الكهرباء منخفض|البطارية أو الدينمو أو التوصيلات",
	"P0563": "جهد الكهرباء مرتفع|منظم الدينمو",
	"P0601": "خلل في ذاكرة كمبيوتر المكينة|يحتاج فحص الكمبيوتر عند فني",
	"P0606": "خلل في معالج كمبيوتر المكينة|يحتاج فحص الكمبيوتر عند فني",
	"P0700": "كمبيوتر القير سجل عطل|يحتاج جهاز يقرأ نظام القير",
	"P0730": "نسبة تعشيق القير غير صحيحة|زيت القير أو أعطال داخلية",
	"P0740": "كلتش محول القير|زيت القير أو البلف أو المحول",
	"U0100": "انقطع الاتصال بكمبيوتر المكينة|الأسلاك أو الفيوز أو الكمبيوتر",
	"U0101": "انقطع الاتصال بكمبيوتر القير|الأسلاك أو الفيوز أو الكمبيوتر",
	"U0121": "انقطع الاتصال بنظام ABS|الأسلاك أو الفيوز أو وحدة ABS",
}

// dtcEN holds the same codes in English.
var dtcEN = map[string]string{
	"P0100": "Mass air flow sensor fault|MAF sensor or its connector",
	"P0101": "Mass air flow reading out of range|Dirty MAF sensor, air leak or clogged filter",
	"P0102": "Mass air flow signal low|Sensor or wiring",
	"P0113": "Intake air temperature signal high|Sensor or unplugged connector",
	"P0117": "Coolant temperature signal low|Sensor or wiring",
	"P0118": "Coolant temperature signal high|Sensor or unplugged connector",
	"P0121": "Throttle or pedal sensor out of range|Throttle body or its sensor",
	"P0125": "Engine does not reach working temperature|Thermostat or temperature sensor",
	"P0128": "Engine cooler than normal|Thermostat stuck open or low coolant",
	"P0131": "Oxygen sensor voltage low (bank 1)|Oxygen sensor or exhaust leak",
	"P0133": "Oxygen sensor slow (bank 1)|Oxygen sensor or a leak",
	"P0135": "Oxygen sensor heater (bank 1)|Sensor, fuse or wiring",
	"P0141": "Rear oxygen sensor heater (bank 1)|Sensor, fuse or wiring",
	"P0171": "Fuel mixture too lean (bank 1)|Air leak, dirty MAF sensor or low fuel pressure",
	"P0172": "Fuel mixture too rich (bank 1)|Leaking injector, MAF sensor or high fuel pressure",
	"P0174": "Fuel mixture too lean (bank 2)|Air leak, dirty MAF sensor or low fuel pressure",
	"P0175": "Fuel mixture too rich (bank 2)|Leaking injector, MAF sensor or high fuel pressure",
	"P0201": "Injector 1 circuit|Injector or wiring",
	"P0202": "Injector 2 circuit|Injector or wiring",
	"P0203": "Injector 3 circuit|Injector or wiring",
	"P0204": "Injector 4 circuit|Injector or wiring",
	"P0217": "Engine overheating|Low coolant, fan or water pump. Stop the engine",
	"P0299": "Turbo boost lower than expected|Hose leak, turbo valve or the turbo",
	"P0325": "Knock sensor (bank 1)|Knock sensor or wiring",
	"P0335": "Crankshaft position sensor|Sensor or wiring. The car may stall suddenly",
	"P0340": "Camshaft position sensor|Sensor, wiring or engine timing",
	"P0401": "EGR flow too low|EGR valve or carbon in the passages",
	"P0420": "Catalytic converter efficiency low (bank 1)|Catalytic converter, oxygen sensor or exhaust leak",
	"P0430": "Catalytic converter efficiency low (bank 2)|Catalytic converter, oxygen sensor or exhaust leak",
	"P0440": "Fuel vapour system|Fuel cap or a leak in the system",
	"P0442": "Small fuel vapour leak|Fuel cap or a hose",
	"P0455": "Large fuel vapour leak|Fuel cap open or hose disconnected",
	"P0500": "Vehicle speed sensor|Sensor or wiring",
	"P0505": "Idle control system|Throttle body or air leak",
	"P0507": "Idle speed higher than normal|Air leak or dirty throttle body",
	"P0520": "Oil pressure sensor circuit|Check the oil level now, then the sensor",
	"P0524": "Engine oil pressure too low|Low oil or oil pump. Stop the engine",
	"P0560": "System voltage abnormal|Battery or alternator",
	"P0562": "System voltage low|Battery, alternator or connections",
	"P0563": "System voltage high|Alternator regulator",
	"P0601": "Engine computer memory fault|Engine computer needs checking by a technician",
	"P0606": "Engine computer processor fault|Engine computer needs checking by a technician",
	"P0700": "Transmission computer stored a fault|Needs a tool that reads the transmission",
	"P0730": "Wrong gear ratio|Transmission fluid or internal fault",
	"P0740": "Torque converter clutch|Transmission fluid, valve or converter",
	"U0100": "Lost communication with the engine computer|Wiring, fuse or the computer",
	"U0101": "Lost communication with the transmission computer|Wiring, fuse or the computer",
	"U0121": "Lost communication with ABS|Wiring, fuse or the ABS module",
}

func init() {
	dtcText["P0300"] = "!احتراق غير منتظم في أكثر من سلندر|بوجيات أو كويلات أو ضعف بترول"
	dtcEN["P0300"] = "Misfire in more than one cylinder|Spark plugs, coils or low fuel"
	for i := '1'; i <= '8'; i++ {
		dtcText["P030"+string(i)] = "!احتراق غير منتظم في السلندر " + string(i) + "|بوجي أو كويل أو بخاخ. إذا اللمبة ترمش لا تكمل القيادة"
		dtcEN["P030"+string(i)] = "Misfire in cylinder " + string(i) + "|Spark plug, coil or injector. Do not keep driving if the light flashes"
	}
}

func describe(code, state string) Code {
	c := Code{Code: code, State: state, Severity: "yellow"}
	t, ok := dtcText[code]
	en := dtcEN[code]
	if !ok {
		switch {
		case code[1] == '1' || code[1] == '3' && code[0] != 'U' && code[0] != 'P' || code[:2] == "P3" && code[2] < '4' || code[1] == '2' && code[0] != 'P' && code[0] != 'U':
			t = "كود خاص بالشركة المصنّعة|معناه يختلف من شركة لشركة. راجعه بجهاز الورشة"
			en = "Manufacturer-specific code|Its meaning differs by brand. Check it with the workshop tool"
		default:
			t = "عطل مسجل، وشرحه غير متوفر عندنا بعد|ابحث عن الكود بجهاز الورشة"
			en = "Fault stored, no explanation available yet|Look the code up with the workshop tool"
		}
	}
	if strings.HasPrefix(t, "!") {
		t, c.Severity = t[1:], "red"
	}
	c.Title.AR, c.Hint.AR, _ = strings.Cut(t, "|")
	c.Title.EN, c.Hint.EN, _ = strings.Cut(en, "|")
	return c
}
