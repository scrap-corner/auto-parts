# XProg Scan

برنامج يقرأ أعطال المكينة ويمسحها عن طريق جهاز J2534 مثل Topdon RLink، على Windows.

## التشغيل
1. ثبّت RLink Platform من موقع Topdon، ونزّل منه تعريف J2534.
2. وصّل الجهاز بالسيارة وبالكمبيوتر، وشغّل الكهرباء (ON) والمكينة مطفية.
3. شغّل `XProgScan-32.exe`. إذا قال إن التعريف لنسخة ثانية، شغّل `XProgScan-64.exe`.
4. تنفتح الصفحة في المتصفح. اضغط «افحص السيارة». زر English فوق يغيّر اللغة.

التقارير تنحفظ في مجلد `XProg-Reports` داخل مجلد المستخدم، وفيها رقم الشاصي.

## الحدود
- سيارات CAN فقط. الاتصالات الأقدم (K-line وJ1850) غير مدعومة.
- أعطال المكينة والانبعاثات فقط، بدون ABS أو إيرباق، وبدون برمجة.
- المسح ما يتم إلا بعد فحص، وحفظ التقرير، والتأكد أن المكينة مطفية وأنها نفس السيارة.
- مختبر بتعريف J2534 وهمي، ولم يُختبر بعد بجهاز RLink وسيارة حقيقية.

## البناء
    go test ./...
    GOOS=windows GOARCH=386 go build -trimpath -ldflags "-s -w" -o XProgScan-32.exe .
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o XProgScan-64.exe .

## English

Reads and clears engine fault codes through a J2534 device such as the Topdon RLink, on Windows.

1. Install RLink Platform from Topdon and download its J2534 driver.
2. Connect the device to the car and the computer. Ignition ON, engine off.
3. Run `XProgScan-32.exe`. If it says the driver is for the other version, run `XProgScan-64.exe`.
4. The page opens in your browser. Press English, then Scan the car.

Engine and emissions codes on CAN cars only. No ABS, airbag or programming. Tested with a
simulated J2534 driver, not yet with a real RLink and car.
