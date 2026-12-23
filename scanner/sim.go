package main

// simCar is a pretend car that answers at the same level as a real one.
type simCar struct {
	vin                        string
	rpm                        int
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
