# XProg Scan

برنامج يقرأ أعطال المكينة ويمسحها عن طريق جهاز J2534 مثل Topdon RLink، على Windows.

## التشغيل
1. ثبّت RLink Platform من موقع Topdon، ونزّل منه تعريف J2534.
2. وصّل الجهاز بالسيارة وبالكمبيوتر، وشغّل الكهرباء (ON) والمكينة مطفية.
3. شغّل `XProgScan-32.exe`. إذا قال إن التعريف لنسخة ثانية، شغّل `XProgScan-64.exe`.
4. تنفتح الصفحة في المتصفح. اضغط «فحص كامل». زر English فوق يغيّر اللغة.

التقارير تنحفظ في مجلد `XProg-Reports` داخل مجلد المستخدم، وفيها رقم الشاصي.

## الحدود
- السيارات القديمة (K-line وJ1850 VPW) فحص مكينة فقط. فورد القديمة (J1850 PWM) غير مدعومة.
- «فحص كامل» يدوّر على كل الكمبيوترات اللي ترد على منفذ OBD ويقرأ أعطالها. للقراءة فقط.
- المسح لأعطال المكينة فقط، وبدون برمجة.
- دودج وجيب وكرايسلر 2018 وأحدث تمنع المسح بدون جهاز مصرح. مرسيدس الجديدة ومثلها ممكن ما ترد إلا على فحص المكينة.
- السيارات الكهربائية خارج النطاق.
- المسح ما يتم إلا بعد فحص، وحفظ التقرير، والتأكد أن المكينة مطفية وأنها نفس السيارة.
- فحص المكينة نجح بجهاز RLink على تويوتا. الفحص الكامل لم يُختبر بعد على سيارة حقيقية.
- كل فحص ينحفظ معه سجل الاتصال، حتى لو فشل، عشان نعرف السبب.

## البناء
    go test ./...
    GOOS=windows GOARCH=386 go build -trimpath -ldflags "-s -w" -o XProgScan-32.exe .
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o XProgScan-64.exe .

## English

Reads and clears engine fault codes through a J2534 device such as the Topdon RLink, on Windows.

1. Install RLink Platform from Topdon and download its J2534 driver.
2. Connect the device to the car and the computer. Ignition ON, engine off.
3. Run `XProgScan-32.exe`. If it says the driver is for the other version, run `XProgScan-64.exe`.
4. The page opens in your browser. Press English, then Full scan.

The full scan finds every computer that answers on the OBD port and reads its faults. It is
read-only; clearing covers engine codes only. Older K-line and J1850 VPW cars get an engine scan only. No programming. The engine scan
worked with an RLink on a real Toyota; the full scan has not been tried on a real car yet.

Module addresses come from the opendbc project (MIT licence).
