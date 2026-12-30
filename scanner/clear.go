package main

import "time"

// Outcome of asking one computer to clear its faults.
const (
	clearDone    = "done"
	clearRefused = "refused"
	clearSilent  = "silent"
)

var errNothing = say("ما فيه أعطال للمسح.", "There are no codes to clear.")

func clearable(cs []Code) bool {
	for _, c := range cs {
		if c.State != "permanent" {
			return true
		}
	}
	return false
}

// stopped reports an error if the car says it is moving.
func stopped(l Link) error {
	rs, err := pid(l, 0x0D, 1)
	if err != nil {
		return err
	}
	for _, r := range rs {
		if r.Data[0] > 0 {
			return errMoving
		}
	}
	return nil
}

func clearEngine(l Link) error {
	rs, err := l.Request([]byte{4})
	if err != nil {
		return errClearUnknown
	}
	if len(positive(rs, 4)) > 0 {
		return nil
	}
	for _, r := range rs {
		if len(r.Data) >= 2 && r.Data[0] == 0x7F && r.Data[1] == 4 {
			return errRejected
		}
	}
	return errClearUnknown
}

// clearModule uses the clear command that belongs to the way the faults were read.
func clearModule(b Bus, m Module) (string, error) {
	q := []byte{0x14, 0xFF, 0} // KWP
	switch m.how {
	case 0x59: // UDS
		q = []byte{0x14, 0xFF, 0xFF, 0xFF}
	case 0x43: // standard OBD
		q = []byte{4}
	}
	ask := func(p []byte) ([]byte, error) {
		d, err := b.Ask(m.addr, p)
		trace("%s > % X < % X", m.ID, p, d)
		return d, err
	}
	d, err := ask(q)
	if err != nil {
		return "", err
	}
	if len(d) >= 3 && d[0] == 0x7F && (d[2] == 0x7E || d[2] == 0x7F) && m.how == 0x59 {
		// Only available in the extended session: open it, clear, and go back.
		if s, err := ask([]byte{0x10, 3}); err != nil {
			return "", err
		} else if len(s) > 0 && s[0] == 0x50 {
			if d, err = ask(q); err != nil {
				return "", err
			}
			if _, err := ask([]byte{0x10, 1}); err != nil {
				return "", err
			}
		}
	}
	switch {
	case len(d) == 0:
		return clearSilent, nil
	case d[0] == q[0]+0x40:
		return clearDone, nil
	}
	return clearRefused, nil
}

// clearAll erases the faults found by the last scan: the engine's and those of every computer
// that reported some. save must succeed with a fresh report before anything is erased.
func clearAll(l Link, seen *FullReport, save func(*FullReport) error, settle time.Duration) (before, after *FullReport, err error) {
	b, _ := l.(Bus)
	typed := ""
	if seen.Engine.VINTyped {
		typed = seen.Engine.VIN
	}
	look := func() (*Report, error) {
		if len(seen.Modules) == 0 {
			return scan(l, typed)
		}
		return scanEngine(l, b, typed)
	}
	eng, err := look()
	if err != nil {
		return nil, nil, err
	}
	if eng.VIN != seen.Engine.VIN {
		return nil, nil, errOtherCar
	}
	if eng.RPM == nil {
		return nil, nil, errRPMUnknown
	}
	if *eng.RPM > 0 {
		return nil, nil, errEngineRunning
	}
	if err := stopped(l); err != nil {
		return nil, nil, err
	}
	brand := seen.Engine.Maker.EN
	before = &FullReport{Engine: eng, Modules: append([]Module{}, seen.Modules...)}
	todo := clearable(eng.Codes)
	asked := false
	for i, m := range before.Modules {
		if b == nil || !clearable(m.Codes) {
			continue
		}
		now, err := readModule(b, m.addr, brand)
		if err != nil {
			return nil, nil, err
		}
		if now.Read {
			before.Modules[i].Codes = now.Codes
		}
		asked, todo = true, true
	}
	if !todo {
		return nil, nil, errNothing
	}
	if err = save(before); err != nil {
		return nil, nil, because("ما قدرنا نحفظ التقرير، فما تم المسح", "The report could not be saved, so nothing was cleared", err)
	}
	after = &FullReport{Modules: append([]Module{}, before.Modules...)}
	if clearable(eng.Codes) {
		if asked {
			if err := b.Functional(); err != nil {
				return before, nil, err
			}
		}
		if err := clearEngine(l); err != nil {
			if !asked {
				return before, nil, err
			}
			after.EngineClear = clearRefused
			if err != error(errRejected) {
				after.EngineClear = clearSilent
			}
		} else {
			after.EngineClear = clearDone
		}
	}
	for i, m := range before.Modules {
		if asked && clearable(m.Codes) {
			if after.Modules[i].Clear, err = clearModule(b, m); err != nil {
				return before, nil, errClearUnknown
			}
		}
	}
	time.Sleep(settle)
	for i, m := range after.Modules {
		if m.Clear == "" {
			continue
		}
		now, err := readModule(b, m.addr, brand)
		if err != nil {
			return before, nil, errClearUnknown
		}
		after.Modules[i].Codes, after.Modules[i].Read = now.Codes, now.Read
	}
	if asked {
		if err := b.Functional(); err != nil {
			return before, nil, errClearUnknown
		}
	}
	if after.Engine, err = look(); err != nil {
		return before, nil, errClearUnknown
	}
	return before, after, nil
}
