package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// SAE J2534-1 (04.04) constants. "unsigned long" is 32-bit on Windows in every build.
const (
	protoVPW      = 1
	protoISO9141  = 3
	protoISO14230 = 4
	protoCAN      = 5
	protoISO15765 = 6
	flag29bit     = 0x100
	flagPad       = 0x40
	flagExt       = 0x80 // one extra address byte
	filterPass    = 1
	filterFlow    = 3
	ioctlVbatt    = 3
	ioctlFiveBaud = 4
	ioctlFastInit = 5
	ioctlClearRx  = 8
	errTimeout    = 0x09
	errEmpty      = 0x10
)

type ptMsg struct {
	Protocol, RxStatus, TxFlags, Timestamp, Size, Extra uint32
	Data                                                [4128]byte
}

func newMsg(tx uint32, data ...byte) *ptMsg {
	m := &ptMsg{Protocol: protoISO15765, TxFlags: tx, Size: uint32(len(data))}
	copy(m.Data[:], data)
	return m
}

type driver struct{ name, dll string }

// drivers lists J2534 interfaces registered for this program's bitness.
func drivers(view uint32) []driver {
	var root syscall.Handle
	path, _ := syscall.UTF16PtrFromString(`SOFTWARE\PassThruSupport.04.04`)
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, path, 0, syscall.KEY_READ|view, &root) != nil {
		return nil
	}
	defer syscall.RegCloseKey(root)
	var out []driver
	for i := uint32(0); ; i++ {
		buf := make([]uint16, 256)
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(root, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			return out
		}
		var k syscall.Handle
		if syscall.RegOpenKeyEx(root, &buf[0], 0, syscall.KEY_READ|view, &k) != nil {
			continue
		}
		d := driver{regStr(k, "Name"), regStr(k, "FunctionLibrary")}
		syscall.RegCloseKey(k)
		if d.name == "" {
			d.name = syscall.UTF16ToString(buf)
		}
		if d.dll != "" {
			out = append(out, d)
		}
	}
}

func regStr(k syscall.Handle, name string) string {
	p, _ := syscall.UTF16PtrFromString(name)
	buf := make([]uint16, 1024)
	n := uint32(len(buf) * 2)
	var typ uint32
	if syscall.RegQueryValueEx(k, p, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil || typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

type j2534 struct {
	drv     driver
	dll     *syscall.DLL
	fn      map[string]*syscall.Proc
	dev, ch uint32
	proto   uint32
	baud    uint32
	solo    bool // the channel is set up for Ask, without the emissions filters
	home    bool // the emissions computers use 29-bit addressing
	wide    bool // 29-bit addressing
}

// Callers pass pointers as uintptr; the directive keeps that memory alive and in place.
//
//go:uintptrescapes
func (j *j2534) call(name string, args ...uintptr) uint32 {
	r, _, _ := j.fn[name].Call(args...)
	return uint32(r)
}

func (j *j2534) fail(ar, en string, code uint32) error {
	buf := make([]byte, 256)
	j.call("PassThruGetLastError", uintptr(unsafe.Pointer(&buf[0])))
	s, _, _ := strings.Cut(string(buf), "\x00")
	return because(ar, en, fmt.Sprintf("J2534 %#x %s", code, s))
}

func openCar() (Link, error) {
	ds := drivers(0)
	if len(ds) == 0 {
		if len(drivers(0x100))+len(drivers(0x200)) > 0 {
			return nil, say("تعريف الجهاز موجود لكنه لنسخة ثانية. شغّل ملف البرنامج الثاني (32 أو 64).", "The driver is installed for the other version. Run the other program file (32 or 64).")
		}
		return nil, say("ما لقينا تعريف J2534. ثبّت RLink Platform ونزّل منه تعريف J2534، ثم حاول.", "No J2534 driver was found. Install RLink Platform, download the J2534 driver from it, then try again.")
	}
	// Try Topdon first when several interfaces are installed.
	for i, d := range ds {
		if s := strings.ToLower(d.name + d.dll); strings.Contains(s, "rlink") || strings.Contains(s, "topdon") {
			ds[0], ds[i] = ds[i], ds[0]
			break
		}
	}
	var last error
	for _, d := range ds {
		j, err := openDriver(d)
		if err != nil {
			last = err
			continue
		}
		if err := j.findCar(); err != nil {
			j.Close()
			return nil, err
		}
		return j, nil
	}
	return nil, last
}

func openDriver(d driver) (*j2534, error) {
	dll, err := syscall.LoadDLL(d.dll)
	if err != nil {
		return nil, because("ما قدرنا نشغّل تعريف "+d.name, "Could not load the driver for "+d.name, err)
	}
	j := &j2534{drv: d, dll: dll, fn: map[string]*syscall.Proc{}}
	for _, n := range []string{"Open", "Close", "Connect", "Disconnect", "ReadMsgs", "WriteMsgs", "StartMsgFilter", "StopMsgFilter", "Ioctl", "GetLastError"} {
		p, err := dll.FindProc("PassThru" + n)
		if err != nil {
			dll.Release()
			return nil, because("تعريف ناقص: "+d.name, "Incomplete driver: "+d.name, err)
		}
		j.fn["PassThru"+n] = p
	}
	if r := j.call("PassThruOpen", 0, uintptr(unsafe.Pointer(&j.dev))); r != 0 {
		err := j.fail("ما قدرنا نتصل بـ "+d.name+". تأكد من كيبل USB وأن ما فيه برنامج ثاني يستخدم الجهاز", "Could not connect to "+d.name+". Check the USB cable and close other programs using the device", r)
		dll.Release()
		return nil, err
	}
	return j, nil
}

// findCar tries each CAN speed and address size until an ECU answers.
func (j *j2534) findCar() error {
	var last error
	for _, c := range []struct {
		baud uint32
		wide bool
	}{{500000, false}, {500000, true}, {250000, false}, {250000, true}} {
		j.home, j.wide, j.baud = c.wide, c.wide, c.baud
		if last = j.connect(); last == nil {
			for _, q := range [][]byte{{1, 0}, {0x3E, 0}} { // engine data, then any computer at all
				rs, err := j.Request(q)
				if err == nil && len(positive(rs, q[0])) > 0 {
					return nil
				}
			}
		}
		j.disconnect()
	}
	j.wide = false
	for _, p := range []uint32{protoISO14230, protoISO9141, protoVPW} {
		if err := j.connectLegacy(p); err == nil {
			rs, err := j.Request([]byte{1, 0})
			if err == nil && len(positive(rs, 1, 0)) > 0 {
				return nil
			}
		} else {
			trace("protocol %d: %v", p, err)
		}
		j.disconnect()
	}
	if last != nil {
		return last
	}
	return errNoCar
}

func id(v uint32) []byte { return []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)} }

func (j *j2534) tx() uint32 {
	if j.wide {
		return flagPad | flag29bit
	}
	return flagPad
}

// channel replaces the current channel with a new one for the given protocol.
func (j *j2534) channel(proto uint32) error {
	j.disconnect()
	if r := j.call("PassThruConnect", uintptr(j.dev), uintptr(proto), uintptr(j.tx()&^flagPad), uintptr(j.baud), uintptr(unsafe.Pointer(&j.ch))); r != 0 {
		j.ch = 0
		trace("connect protocol %d at %d: error %#x", proto, j.baud, r)
		return j.fail("ما قدرنا نفتح الاتصال بالسيارة", "Could not open the connection to the car", r)
	}
	j.proto, j.solo = proto, false
	trace("connected protocol %d at %d, 29-bit %v", proto, j.baud, j.wide)
	return nil
}

// connectLegacy opens a channel for cars older than CAN and wakes the engine computer.
func (j *j2534) connectLegacy(proto uint32) error {
	j.baud = 10400
	if err := j.channel(proto); err != nil {
		return err
	}
	mask, pat := newMsg(0, 0), newMsg(0, 0)
	mask.Protocol, pat.Protocol = proto, proto
	var fid uint32
	if r := j.call("PassThruStartMsgFilter", uintptr(j.ch), filterPass, uintptr(unsafe.Pointer(mask)), uintptr(unsafe.Pointer(pat)), 0, uintptr(unsafe.Pointer(&fid))); r != 0 {
		return j.fail("ما قدرنا نجهّز الاتصال", "Could not prepare the connection", r)
	}
	var r uint32
	switch proto {
	case protoISO14230:
		in, out := newMsg(0, 0xC1, 0x33, 0xF1, 0x81), &ptMsg{}
		in.Protocol, out.Protocol = proto, proto
		r = j.call("PassThruIoctl", uintptr(j.ch), ioctlFastInit, uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(out)))
	case protoISO9141:
		type byteArray struct {
			n uint32
			p *byte
		}
		target, keys := []byte{0x33}, make([]byte, 8)
		in, out := &byteArray{1, &target[0]}, &byteArray{2, &keys[0]}
		r = j.call("PassThruIoctl", uintptr(j.ch), ioctlFiveBaud, uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(out)))
	}
	if r != 0 {
		return j.fail("ما قدرنا نجهّز الاتصال", "Could not prepare the connection", r)
	}
	return nil
}

// requestLegacy asks a pre-CAN car. Messages carry a three-byte header.
func (j *j2534) requestLegacy(p []byte) ([]Reply, error) {
	head := []byte{0x68, 0x6A, 0xF1}
	if j.proto == protoISO14230 {
		head = []byte{0xC0 | byte(len(p)), 0x33, 0xF1}
	}
	m, n := newMsg(0, append(head, p...)...), uint32(1)
	m.Protocol = j.proto
	j.call("PassThruIoctl", uintptr(j.ch), ioctlClearRx, 0, 0)
	if r := j.call("PassThruWriteMsgs", uintptr(j.ch), uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&n)), 1000); r != 0 {
		return nil, j.fail("انقطع الإرسال للسيارة", "Sending to the car failed", r)
	}
	var got []Reply
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		in, n := &ptMsg{Protocol: j.proto}, uint32(1)
		r := j.call("PassThruReadMsgs", uintptr(j.ch), uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(&n)), 50)
		if r != 0 && r != errEmpty && r != errTimeout {
			return nil, j.fail("انقطع الاتصال بالسيارة", "The connection to the car was lost", r)
		}
		if n == 0 || r != 0 {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		size, h := in.Size, uint32(3)
		if j.proto == protoVPW && in.Extra > 0 && in.Extra < size { // checksum follows the data
			size = in.Extra
		}
		if j.proto == protoISO14230 && in.Data[0]&0x3F == 0 { // length sits in its own byte
			h = 4
		}
		if in.RxStatus&3 != 0 || size <= h || size > 4128 {
			continue
		}
		d := append([]byte(nil), in.Data[h:size]...)
		if len(d) >= 3 && d[0] == 0x7F && d[1] == p[0] && d[2] == 0x78 {
			end = time.Now().Add(6 * time.Second)
			continue
		}
		if d[0] != p[0]+0x40 && !(d[0] == 0x7F && len(d) > 1 && d[1] == p[0]) {
			continue
		}
		got = append(got, Reply{uint32(in.Data[2]), d})
		end = time.Now().Add(300 * time.Millisecond)
	}
	return legacy(p[0], got), nil
}

// connect opens a channel that talks to all emissions computers.
func (j *j2534) connect() error {
	if err := j.channel(protoISO15765); err != nil {
		return err
	}
	var pairs [][2]uint32 // answer address, request address
	if j.wide {
		for _, e := range []uint32{0x10, 0x11, 0x17, 0x18, 0x1D, 0x28, 0x0E, 0x40} {
			pairs = append(pairs, [2]uint32{0x18DAF100 | e, 0x18DA00F1 | e<<8})
		}
	} else {
		for e := uint32(0); e < 8; e++ {
			pairs = append(pairs, [2]uint32{0x7E8 + e, 0x7E0 + e})
		}
	}
	for _, p := range pairs {
		mask, pat, flow := newMsg(j.tx(), 255, 255, 255, 255), newMsg(j.tx(), id(p[0])...), newMsg(j.tx(), id(p[1])...)
		var fid uint32
		if r := j.call("PassThruStartMsgFilter", uintptr(j.ch), filterFlow, uintptr(unsafe.Pointer(mask)), uintptr(unsafe.Pointer(pat)), uintptr(unsafe.Pointer(flow)), uintptr(unsafe.Pointer(&fid))); r != 0 {
			return j.fail("ما قدرنا نجهّز الاتصال", "Could not prepare the connection", r)
		}
	}
	return nil
}

func (j *j2534) disconnect() {
	if j.ch != 0 {
		j.call("PassThruDisconnect", uintptr(j.ch))
		j.ch = 0
	}
}

func (j *j2534) Request(p []byte) (rs []Reply, err error) {
	defer func() {
		for _, r := range rs {
			trace("%X > % X < % X", r.ECU, p, r.Data)
		}
		if len(rs) == 0 {
			trace("all > % X < nothing %v", p, err)
		}
	}()
	if !j.CAN() {
		return j.requestLegacy(p)
	}
	to := uint32(0x7DF)
	if j.wide {
		to = 0x18DB33F1
	}
	return j.exchange(newMsg(j.tx(), append(id(to), p...)...), 4, p[0], false)
}

// exchange sends one request and collects the answers. head is the address length in bytes.
func (j *j2534) exchange(m *ptMsg, head uint32, svc byte, single bool) ([]Reply, error) {
	j.call("PassThruIoctl", uintptr(j.ch), ioctlClearRx, 0, 0)
	n := uint32(1)
	if r := j.call("PassThruWriteMsgs", uintptr(j.ch), uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&n)), 500); r != 0 {
		return nil, j.fail("انقطع الإرسال للسيارة", "Sending to the car failed", r)
	}
	var out []Reply
	end := time.Now().Add(time.Second)
	if svc == 0x14 || svc == 4 { // clearing can take a while
		end = time.Now().Add(5 * time.Second)
	}
	for time.Now().Before(end) {
		in, n := &ptMsg{Protocol: protoISO15765}, uint32(1)
		r := j.call("PassThruReadMsgs", uintptr(j.ch), uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(&n)), 50)
		if r != 0 && r != errEmpty && r != errTimeout {
			return nil, j.fail("انقطع الاتصال بالسيارة", "The connection to the car was lost", r)
		}
		if n == 0 || r != 0 {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		// Skip our own echo, "first frame" and "sent" notices: they carry no answer.
		if in.RxStatus&0x0B != 0 || in.Size <= head || in.Size > 4128 {
			if in.RxStatus&2 != 0 { // a long answer has started
				end = time.Now().Add(2 * time.Second)
			}
			continue
		}
		d := append([]byte(nil), in.Data[head:in.Size]...)
		if len(d) >= 3 && d[0] == 0x7F && d[1] == svc && d[2] == 0x78 { // ECU asks us to wait
			end = time.Now().Add(6 * time.Second)
			continue
		}
		if d[0] != svc+0x40 && !(d[0] == 0x7F && len(d) > 1 && d[1] == svc) {
			continue
		}
		ecu := uint32(in.Data[0])<<24 | uint32(in.Data[1])<<16 | uint32(in.Data[2])<<8 | uint32(in.Data[3])
		out = append(out, Reply{ecu, d})
		if single {
			return out, nil
		}
		if e := time.Now().Add(300 * time.Millisecond); len(out) == 1 || e.After(end) {
			end = e
		}
	}
	return out, nil
}

func (j *j2534) Wide() bool { return j.wide }

func (j *j2534) Functional() error {
	j.wide = j.home
	return j.connect()
}

func (j *j2534) CAN() bool { return j.proto == protoCAN || j.proto == protoISO15765 }

// Raw opens a plain CAN channel that hears only addresses diagnostics can use.
func (j *j2534) Raw(wide bool, use func(rawCAN) error) error {
	j.wide = wide
	if err := j.channel(protoCAN); err != nil {
		return err
	}
	fl := j.tx() &^ flagPad
	// Mask and pattern: 0x400-0x7FF, then 0x200-0x2FF where GM keeps some computers.
	pairs := [][2][]byte{{{0, 0, 4, 0}, {0, 0, 4, 0}}, {{0, 0, 7, 0}, {0, 0, 2, 0}}}
	if j.wide {
		pairs = [][2][]byte{{{0x1F, 0xFF, 0xFF, 0}, {0x18, 0xDA, 0xF1, 0}}}
	}
	for _, p := range pairs {
		mask, pat := newMsg(fl, p[0]...), newMsg(fl, p[1]...)
		mask.Protocol, pat.Protocol = protoCAN, protoCAN
		var fid uint32
		if r := j.call("PassThruStartMsgFilter", uintptr(j.ch), filterPass, uintptr(unsafe.Pointer(mask)), uintptr(unsafe.Pointer(pat)), 0, uintptr(unsafe.Pointer(&fid))); r != 0 {
			return j.fail("ما قدرنا نجهّز الاتصال", "Could not prepare the connection", r)
		}
	}
	return use(rawChannel{j})
}

type rawChannel struct{ j *j2534 }

func (c rawChannel) Send(to uint32, data []byte) error {
	m, n := newMsg(c.j.tx()&^flagPad, append(id(to), data...)...), uint32(1)
	m.Protocol = protoCAN
	if r := c.j.call("PassThruWriteMsgs", uintptr(c.j.ch), uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&n)), 100); r != 0 {
		return c.j.fail("انقطع الإرسال للسيارة", "Sending to the car failed", r)
	}
	return nil
}

func (c rawChannel) Recv(d time.Duration) ([]canFrame, error) {
	in, n := make([]ptMsg, 16), uint32(16)
	r := c.j.call("PassThruReadMsgs", uintptr(c.j.ch), uintptr(unsafe.Pointer(&in[0])), uintptr(unsafe.Pointer(&n)), uintptr(d.Milliseconds()))
	if r != 0 && r != errEmpty && r != errTimeout {
		return nil, c.j.fail("انقطع الاتصال بالسيارة", "The connection to the car was lost", r)
	}
	if r == errEmpty || n > 16 {
		n = 0
	}
	if n == 0 {
		time.Sleep(time.Millisecond)
	}
	var out []canFrame
	for _, m := range in[:n] {
		if m.RxStatus&0x09 == 0 && m.Size > 4 && m.Size <= 12 {
			ecu := uint32(m.Data[0])<<24 | uint32(m.Data[1])<<16 | uint32(m.Data[2])<<8 | uint32(m.Data[3])
			out = append(out, canFrame{ecu, append([]byte(nil), m.Data[4:m.Size]...)})
		}
	}
	return out, nil
}

// Ask sends one request to one computer. A nil answer means it stayed silent.
func (j *j2534) Ask(a Addr, p []byte) ([]byte, error) {
	if !j.solo || j.wide != a.Wide {
		j.wide = a.Wide
		if err := j.channel(protoISO15765); err != nil {
			return nil, err
		}
		j.solo = true
	}
	fl, tx, rx, mask := j.tx(), id(a.Tx), id(a.Rx), []byte{255, 255, 255, 255}
	if a.Ext >= 0 {
		fl |= flagExt
		tx, rx, mask = append(tx, byte(a.Ext)), append(rx, byte(a.RxExt)), append(mask, 255)
	}
	mm, mp, mf := newMsg(fl, mask...), newMsg(fl, rx...), newMsg(fl, tx...)
	var fid uint32
	if r := j.call("PassThruStartMsgFilter", uintptr(j.ch), filterFlow, uintptr(unsafe.Pointer(mm)), uintptr(unsafe.Pointer(mp)), uintptr(unsafe.Pointer(mf)), uintptr(unsafe.Pointer(&fid))); r != 0 {
		return nil, j.fail("ما قدرنا نجهّز الاتصال", "Could not prepare the connection", r)
	}
	defer j.call("PassThruStopMsgFilter", uintptr(j.ch), uintptr(fid))
	rs, err := j.exchange(newMsg(fl, append(tx, p...)...), uint32(len(tx)), p[0], true)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0].Data, nil
}

func (j *j2534) Voltage() (float64, bool) {
	var mv uint32
	r := j.call("PassThruIoctl", uintptr(j.dev), ioctlVbatt, 0, uintptr(unsafe.Pointer(&mv)))
	return float64(mv) / 1000, r == 0 && mv > 0
}

func (j *j2534) Name() string { return j.drv.name }

func (j *j2534) Close() {
	j.disconnect()
	j.call("PassThruClose", uintptr(j.dev))
	j.dll.Release()
}
