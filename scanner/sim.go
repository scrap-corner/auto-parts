package main

import "time"

// simCar is a pretend car that answers at the same level as a real one.
type simCar struct {
	vin                        string
	rpm, speed                 int
	asked                      [][]byte
	session                    byte
	wiped                      map[Addr]bool
	stored, pending, permanent []uint16
	reject                     bool
	cleared                    bool
	sent                       []byte // services requested, for tests
}

func newSim() *simCar {
	return &simCar{vin: "JTDXPR0G0DEM00001", stored: []uint16{0x0301, 0x0562}, pending: []uint16{0x0171}, permanent: []uint16{0x0301}}
}

func (s *simCar) Name() string             { return "سيارة وهمية" }
func (s *simCar) Close()                   {}
func (s *simCar) Voltage() (float64, bool) { return 12.1, true }

func (s *simCar) Request(p []byte) ([]Reply, error) {
	s.sent = append(s.sent, p[0])
	ans := func(b ...byte) ([]Reply, error) { return []Reply{{0x7E8, b}}, nil }
	list := func(l []uint16) ([]Reply, error) {
		b := []byte{p[0] + 0x40, byte(len(l))}
		for _, c := range l {
			b = append(b, byte(c>>8), byte(c))
		}
		return ans(b...)
	}
	switch p[0] {
	case 1:
		switch p[1] {
		case 1:
			a, d := byte(len(s.stored)), byte(0)
			if a > 0 {
				a |= 0x80
			}
			if s.cleared {
				d = 0x65
			}
			return ans(0x41, 1, a, 7, 0x65, d)
		case 0x0D:
			return ans(0x41, 0x0D, byte(s.speed))
		case 0x0C:
			return ans(0x41, 0x0C, byte(s.rpm*4>>8), byte(s.rpm*4))
		case 5:
			return ans(0x41, 5, 88+40)
		case 0x31:
			if s.cleared {
				return ans(0x41, 0x31, 0, 0)
			}
			return ans(0x41, 0x31, 4210>>8, 4210&255)
		}
	case 3:
		return list(s.stored)
	case 7:
		return list(s.pending)
	case 0x0A:
		return list(s.permanent)
	case 9:
		return ans(append([]byte{0x49, 2, 1}, s.vin...)...)
	case 4:
		if s.reject || s.rpm > 0 {
			return ans(0x7F, 4, 0x22)
		}
		s.stored, s.pending, s.cleared = nil, nil, true
		return ans(0x44)
	}
	return ans(0x7F, p[0], 0x12)
}

type simModule struct {
	long    bool // understands the newer "are you there"
	delay   int  // answers this many questions late
	answers map[byte][]byte
}

var simModules = map[Addr]simModule{
	{0x7B0, 0x7B8, -1, -1, false}:     {true, 0, map[byte][]byte{0x19: {0x59, 2, 0xFF, 0x40, 0x35, 0x13, 0x09, 0xC1, 0x00, 0x87, 0x08, 0x40, 0x36, 0x11, 0x50}}},
	{0x780, 0x788, -1, -1, false}:     {true, 1, map[byte][]byte{0x19: {0x59, 2, 0xFF}}},
	{0x7A1, 0x7A9, -1, -1, false}:     {false, 0, map[byte][]byte{0x18: {0x7F, 0x18, 0x11}, 0x13: {0x53, 1, 0x55, 0x01}}},
	{0x7C0, 0x7C8, -1, -1, false}:     {true, 0, map[byte][]byte{0x19: {0x7F, 0x19, 0x7F}}},
	{0x7E0, 0x7E8, -1, -1, false}:     {true, 0, map[byte][]byte{3: {0x43, 1, 3, 1}}},
	{0x750, 0x758, 0x40, 0x40, false}: {false, 0, map[byte][]byte{0x18: {0x58, 1, 0x91, 0x23, 0x60}}},
}

func (s *simCar) CAN() bool { return true }

func (s *simCar) Wide() bool { return false }

func (s *simCar) Raw(_ bool, use func(rawCAN) error) error {
	return use(&simCAN{sent: map[uint32]int{}})
}

func (s *simCar) Functional() error { return nil }

func (s *simCar) Ask(a Addr, p []byte) ([]byte, error) {
	s.asked = append(s.asked, p)
	empty := map[byte][]byte{0x19: {0x59, 2, 0xFF}, 0x18: {0x58, 0}, 0x13: {0x53, 0}, 3: {0x43, 0}}
	switch {
	case p[0] == 0x10:
		s.session = p[1]
		return []byte{0x50, p[1]}, nil
	case p[0] == 0x14 && a.Tx == 0x7A1:
		return []byte{0x7F, 0x14, 0x22}, nil
	case p[0] == 0x14 && a.Tx == 0x7B0 && s.session != 3:
		return []byte{0x7F, 0x14, 0x7F}, nil
	case p[0] == 0x14 || p[0] == 4:
		if s.wiped == nil {
			s.wiped = map[Addr]bool{}
		}
		s.wiped[a] = true
		return []byte{p[0] + 0x40}, nil
	}
	d := simModules[a].answers[p[0]]
	if len(d) > 0 && d[0] != 0x7F && s.wiped[a] {
		d = empty[p[0]]
	}
	return d, nil
}

type simCAN struct {
	sent    map[uint32]int
	now     []canFrame
	waiting []canFrame
	tick    int
}

func (c *simCAN) Send(id uint32, d []byte) error {
	c.sent[id]++
	c.now, c.waiting = append(c.now, c.waiting...), nil
	for a, m := range simModules {
		b := d
		if a.Tx != id {
			continue
		}
		if a.Ext >= 0 {
			if d[0] != byte(a.Ext) {
				continue
			}
			b = d[1:]
		}
		if b[0] == 2 && !m.long || b[1] != 0x3E {
			continue
		}
		f := canFrame{a.Rx, pad(a.Ext, []byte{b[0], 0x7E})}
		if m.delay > 0 && c.sent[id] == 1 {
			c.waiting = append(c.waiting, f)
		} else {
			c.now = append(c.now, f)
		}
	}
	return nil
}

func (c *simCAN) Recv(d time.Duration) ([]canFrame, error) {
	time.Sleep(time.Millisecond)
	f := c.now
	c.now = nil
	if c.tick++; c.tick%5 == 0 { // another computer talking for its own reasons
		f = append(f, canFrame{0x720, []byte{2, 0x7E, 0, 0, 0, 0, 0, 0}})
	}
	return f, nil
}
