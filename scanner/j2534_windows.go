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
	protoISO15765 = 6
	flag29bit     = 0x100
	flagPad       = 0x40
	filterFlow    = 3
	ioctlVbatt    = 3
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
	for _, n := range []string{"Open", "Close", "Connect", "Disconnect", "ReadMsgs", "WriteMsgs", "StartMsgFilter", "Ioctl", "GetLastError"} {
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
		j.wide = c.wide
		if last = j.connect(c.baud); last == nil {
			rs, err := j.Request([]byte{1, 0})
			if err == nil && len(positive(rs, 1, 0)) > 0 {
				return nil
			}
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

func (j *j2534) connect(baud uint32) error {
	flags := j.tx() &^ flagPad
	if r := j.call("PassThruConnect", uintptr(j.dev), protoISO15765, uintptr(flags), uintptr(baud), uintptr(unsafe.Pointer(&j.ch))); r != 0 {
		j.ch = 0
		return j.fail("ما قدرنا نفتح الاتصال بالسيارة", "Could not open the connection to the car", r)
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

func (j *j2534) Request(p []byte) ([]Reply, error) {
	to := uint32(0x7DF)
	if j.wide {
		to = 0x18DB33F1
	}
	j.call("PassThruIoctl", uintptr(j.ch), ioctlClearRx, 0, 0)
	m, n := newMsg(j.tx(), append(id(to), p...)...), uint32(1)
	if r := j.call("PassThruWriteMsgs", uintptr(j.ch), uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&n)), 500); r != 0 {
		return nil, j.fail("انقطع الإرسال للسيارة", "Sending to the car failed", r)
	}
	var out []Reply
	end := time.Now().Add(time.Second)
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
		if in.RxStatus&0x0B != 0 || in.Size < 5 || in.Size > 4128 {
			if in.RxStatus&2 != 0 { // a long answer has started
				end = time.Now().Add(2 * time.Second)
			}
			continue
		}
		d := append([]byte(nil), in.Data[4:in.Size]...)
		if len(d) >= 3 && d[0] == 0x7F && d[1] == p[0] && d[2] == 0x78 { // ECU asks us to wait
			end = time.Now().Add(6 * time.Second)
			continue
		}
		if d[0] != p[0]+0x40 && !(d[0] == 0x7F && len(d) > 1 && d[1] == p[0]) {
			continue
		}
		ecu := uint32(in.Data[0])<<24 | uint32(in.Data[1])<<16 | uint32(in.Data[2])<<8 | uint32(in.Data[3])
		out = append(out, Reply{ecu, d})
		if e := time.Now().Add(300 * time.Millisecond); len(out) == 1 || e.After(end) {
			end = e
		}
	}
	return out, nil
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
