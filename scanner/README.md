# XProg Scan

برنامج يقرأ أعطال كمبيوترات السيارة ويمسحها عن طريق جهاز J2534 مثل Topdon RLink، على Windows.

## التشغيل
1. ثبّت RLink Platform من موقع Topdon، ونزّل منه تعريف J2534.
2. وصّل الجهاز بالسيارة وبالكمبيوتر، وشغّل الكهرباء (ON) والمكينة مطفية.
3. شغّل `XProgScan-32.exe`. إذا قال إن التعريف لنسخة ثانية، شغّل `XProgScan-64.exe`.
4. تنفتح الصفحة في المتصفح. اضغط «فحص كامل». زر English فوق يغيّر اللغة.

التقارير تنحفظ في مجلد `XProg-Reports` داخل مجلد المستخدم، وفيها رقم الشاصي.

## التقرير على تلفون العميل
اضغط «التقرير بالباركود» والعميل يصوره بكاميرا تلفونه، فينفتح التقرير عنده ويقدر يحفظه.
- الكمبيوتر والتلفون لازم يكونوا على نفس الواي فاي. ينفع نقطة اتصال التلفون.
- أول مرة يسأل Windows عن السماح للبرنامج في الشبكة: اضغط «السماح».
- الرابط سري ويشتغل نص ساعة، وما يفتح غير هذا التقرير.

## إذا رقم الشاصي ما انقرأ
البرنامج يحاول مرتين بنفسه. إذا ما وصل الرقم يعطيك ثلاثة خيارات: أعد الاتصال بالسيارة، أو ادخل الرقم يدوياً، أو كمّل بدونه.
الرقم المدخل يدوياً ينكتب في التقرير أنه يدوي. وإذا السيارة أرسلت رقم مختلف وقت المسح، البرنامج يوقف وما يمسح.

## الحدود
- السيارات القديمة (K-line وJ1850 VPW) فحص مكينة فقط. فورد القديمة (J1850 PWM) غير مدعومة.
- «فحص كامل» يدوّر على كل الكمبيوترات اللي ترد على منفذ OBD ويقرأ أعطالها.
- اسم الكمبيوتر يطلع من عنوانه، أو من رقم القطعة، أو من الاسم اللي يقوله عن نفسه. إذا المصادر مختلفة عليه، يظهر رقمه بدون اسم.
- الأسماء من قوائم وكتالوجات منشورة، مش من أدلة الشركات، وأغلب الشركات لم تُجرب بعد على سيارة حقيقية.
- بعد الفحص الكامل، المسح يشمل كل كمبيوتر فيه أعطال. بدون برمجة. الكمبيوتر اللي يرفض المسح يظهر اسمه.
- دودج وجيب وكرايسلر 2018 وأحدث تمنع المسح بدون جهاز مصرح. مرسيدس الجديدة ومثلها ممكن ما ترد إلا على فحص المكينة.
- السيارات الكهربائية خارج النطاق.
- المسح ما يتم إلا بعد فحص، وحفظ التقرير، والتأكد أن المكينة مطفية وأنها نفس السيارة.
- فحص المكينة والفحص الكامل اشتغلوا بجهاز RLink على سيارة حقيقية. مسح باقي الكمبيوترات لم يُختبر بعد على سيارة حقيقية.
- كل فحص ينحفظ معه سجل الاتصال، حتى لو فشل، عشان نعرف السبب.

## اللايف داتا
- زر «لايف داتا» يعرض قراءات المكينة والجير وهي شغالة، مع رسم وأقل وأعلى رقم. قراءة فقط، ما يغير شي في السيارة.
- قراءات المكينة تستخدم نظام OBD القياسي، فتشتغل على كل الشركات. كل سيارة تعطي اللي تدعمه.
- الجير: نسبة الجير إذا السيارة تعطيها، والدوران مقابل السرعة، وحرارة الزيت في تويوتا وفورد ومازدا وGM وهوندا.
- حرارة الجير في نيسان وفولكس واجن وBMW ومرسيدس وسوبارو من مصدر واحد، فتظهر مع ملاحظة وبدون لون. هيونداي وكيا وكرايسلر وميتسوبيشي: المصادر مختلفة، فما نعرضها.
- لم تُجرب بعد على سيارة حقيقية. الملخص ينحفظ في `XProg-Reports`.

## شرح الأعطال
كل كود له شرح داخل البرنامج: المعنى والأسباب المحتملة ومن وين تبدأ الفحص. يشتغل بدون إنترنت. الشروحات في `guides.txt` و`codes.txt`.
الكود الخاص بالشركة ياخذ شرح عام للنظام، ومعناه الدقيق في دليل الشركة.
أكواد نيسان وBMW الخاصة: جزء منها مشروح بالاسم. مصدرها نتائج بحث عن نشرات الشركات وأدلة الصيانة والمنتديات، ولم تُراجع في الأدلة الأصلية.
أكواد BMW تظهر بأرقامها الأصلية مثل `2A82` و`480A`.

## البناء
    go test ./...
    GOOS=windows GOARCH=386 go build -trimpath -ldflags "-s -w" -o XProgScan-32.exe .
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o XProgScan-64.exe .

## English

Reads and clears fault codes from the car's computers through a J2534 device such as the Topdon RLink, on Windows.

1. Install RLink Platform from Topdon and download its J2534 driver.
2. Connect the device to the car and the computer. Ignition ON, engine off.
3. Run `XProgScan-32.exe`. If it says the driver is for the other version, run `XProgScan-64.exe`.
4. The page opens in your browser. Press English, then Full scan.

The full scan finds every computer that answers on the OBD port and reads its faults. After
it, clearing covers every computer that reported faults. Older K-line and J1850 VPW cars get an engine scan only. No programming. The engine scan
worked with an RLink on a real Toyota, and the full scan ran on a real car. Clearing the other computers has not been tried on a real car yet.

The report goes to the customer's phone by QR code. The computer and the phone must be on the same Wi-Fi, and Windows asks
once to allow the program on the network. The link is secret, opens only that report and works for half an hour.

If the car does not send its chassis number, the program offers to reconnect, to enter the number by hand, or to go on without it.
A number entered by hand is marked in the report. If the car sends a different one when clearing, nothing is cleared.

Live data shows engine and gearbox values while the engine runs. It only reads. Engine values use the standard OBD list, so they
work for every maker, as far as each car supports them. Gearbox temperature has no standard number; `gearbox.go` holds what
published lists give. Values from one source carry a warning and no colour. None of this has been tried on a real car yet.

Every code has a built-in explanation: meaning, likely causes and what to check first. It works offline. The texts are
in `guides.txt` and `codes.txt`. Manufacturer-specific codes get a general explanation of the system.
Some Nissan and BMW codes are named exactly; those come from search results for bulletins, service manuals and forums and were
not checked against the original manuals. BMW codes are shown in BMW's own hex form. No Mercedes address list was found, so
most Mercedes computers show only their address and part number.

A computer is named in three ways: by its address (`modules.go`), by the part number it reports, or by a plain system name it
reports, such as ACC or TPMS (`parts.txt`). The last one works for every maker. Numbers that sources disagree on are left out, and
such a computer shows its address and own number instead. The names come from public lists and parts catalogues, not from the
makers' service manuals. `cars_test.go` scans virtual cars of eleven kinds; most makes have not been tried on a real car.

Module addresses come from the opendbc project (MIT licence) and from lists published by car owners.
