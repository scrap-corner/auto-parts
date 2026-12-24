package main

// Gearbox temperature has no standard OBD number, so every maker uses its own question. These
// come from published lists (ScanGauge, OBDb, owners' forums), not from the makers' manuals.
// A value is shown only if the car answers with the right length and a possible temperature.

func gearboxTemp(tx uint32, req []byte, size int, calc func([]byte) float64) liveItem {
	return liveItem{key: "gearoil", name: Text{"حرارة زيت الجير", "Gearbox oil temperature"}, unit: uC, part: "gearbox",
		size: size, slow: true, calc: calc, addr: Addr{tx, tx + 8, -1, -1, false}, req: req, lo: -35, hi: 170}
}

// unsure marks a question found in one source only: the value is shown with a warning and no colour.
func unsure(it liveItem) liveItem {
	it.unsure = true
	return it
}

func at(it liveItem, a Addr) liveItem {
	it.addr = a
	return it
}

func minus(i int, by float64) func([]byte) float64 {
	return func(d []byte) float64 { return float64(d[i]) - by }
}

func sixteenth(d []byte) float64 { return float64(int16(uint16(d[0])<<8|uint16(d[1]))) / 16 }

var (
	toyotaPan  = func(d []byte) float64 { return word(d)/256 - 40 }
	toyotaConv = func() liveItem {
		it := gearboxTemp(0x7E0, []byte{0x21, 0x82}, 4, func(d []byte) float64 { return word(d[2:])/256 - 40 })
		it.key, it.name = "gearconv", Text{"حرارة زيت التورك كنفرتر", "Torque converter oil temperature"}
		return it
	}()
)

// gearboxItems lists, for each family of makers, what to try. The first that works is used.
var gearboxItems = map[string][]liveItem{
	"toyota": {gearboxTemp(0x7E0, []byte{0x21, 0x82}, 2, toyotaPan), toyotaConv, unsure(gearboxTemp(0x7E1, []byte{0x21, 0x82}, 2, toyotaPan))},
	"ford":   {gearboxTemp(0x7E1, []byte{0x22, 0x1E, 0x1C}, 2, sixteenth)},
	"mazda":  {gearboxTemp(0x7E1, []byte{0x22, 0x1E, 0x1C}, 2, sixteenth)},
	"gm":     {gearboxTemp(0x7E2, []byte{0x22, 0x19, 0x40}, 1, minus(0, 40))},
	"honda":  {at(gearboxTemp(0, []byte{0x22, 0x22, 0x01}, 27, minus(26, 40)), Addr{0x18DA1DF1, 0x18DAF11D, -1, -1, true})},
	"subaru": {unsure(gearboxTemp(0x7E1, []byte{0x22, 0x10, 0xD2}, 1, minus(0, 50))), unsure(gearboxTemp(0x7E1, []byte{0x22, 0x10, 0x17}, 1, minus(0, 50)))},
	"nissan": {unsure(gearboxTemp(0x7E1, []byte{0x22, 0x30, 0x48}, 1, minus(0, 40))), unsure(gearboxTemp(0x7E1, []byte{0x22, 0x11, 0x0C}, 1, minus(0, 40)))},
	"vw":     {unsure(gearboxTemp(0x7E1, []byte{0x22, 0xA0, 0x08}, 1, minus(0, 40)))},
	"bmw": {unsure(at(gearboxTemp(0, []byte{0x22, 0x57, 0x12}, 2, func(d []byte) float64 { return word(d) - 40 }),
		Addr{0x6F1, 0x618, 0x18, 0xF1, false}))},
	"mercedes": {unsure(gearboxTemp(0x7E1, []byte{0x21, 0x30}, 12, minus(11, 50)))},
}
