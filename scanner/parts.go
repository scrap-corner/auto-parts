package main

import (
	_ "embed"
	"regexp"
	"strings"
)

// parts.txt says what each maker's part numbers stand for: "family code kind", one per line.
//
//go:embed parts.txt
var partsFile string

var partKinds = func() map[string]kind {
	m := map[string]kind{}
	for _, l := range strings.Split(partsFile, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || f[0][0] == '#' {
			continue
		}
		k, ok := kinds[f[len(f)-1]]
		if !ok || len(f) < 3 {
			panic("parts.txt: " + l)
		}
		for _, c := range f[1 : len(f)-1] {
			if _, twice := m[f[0]+" "+c]; twice {
				panic("parts.txt twice: " + l)
			}
			m[f[0]+" "+c] = k
		}
	}
	return m
}()

// partCode finds, for each maker, the piece of a part number that says what the part is.
var partCode = map[string]*regexp.Regexp{
	"nissan":     regexp.MustCompile(`^(\w{5})-?\w{5}$`),
	"toyota":     regexp.MustCompile(`\b([0-9F][0-9A-Z]{4})-?[0-9A-Z]{5}(?:[0-9A-Z]{2})?\b`),
	"honda":      regexp.MustCompile(`\b([0-9][0-9A-Z]{4})-[0-9A-Z]{3}[-,][0-9A-Z]{4}\b`),
	"hyundai":    regexp.MustCompile(`\b(\d{3}[0-9A-Z]\d)[-/]?[A-Z][0-9A-Z]{4}\b`),
	"ford":       regexp.MustCompile(`\b[0-9A-Z]{4}-([0-9A-Z]{4,6})-[0-9A-Z]{1,3}\b`),
	"mazda":      regexp.MustCompile(`\b[0-9A-Z]{4}-([0-9A-Z]{5})(?:-[0-9A-Z]{1,2})*\b`),
	"vw":         regexp.MustCompile(`\b[0-9][0-9A-Z]{2} ?(\d{3} ?\d{3})(?: ?[A-Z]{1,2})?\b`),
	"mercedes":   regexp.MustCompile(`\bA?\d{3} ?(\d{3}) ?\d{2} ?\d{2}\b`),
	"mitsubishi": regexp.MustCompile(`\b(\d{4}[A-Z]\d{3})(?:[A-Z]{2})?\b`),
	"subaru":     regexp.MustCompile(`\b(\d{5})[A-Z]{2}\d{3}\b`),
}

// System names at the start of a word: EPS, ACC2, Airbag. Short ones count only in capitals, because
// three stray letters in a binary answer mean nothing.
var systemName = regexp.MustCompile(`\b(?:[A-Za-z]{5,}|[A-Z]{3,})`)

// partFamily adds the makers that use Volkswagen part numbers but not always its addresses.
func partFamily(brand string) string {
	for _, b := range []string{"Porsche", "Bentley", "Lamborghini"} {
		if strings.HasPrefix(brand, b) {
			return "vw"
		}
	}
	return family(brand)
}

// partName recognises a computer by the part number, or the short system name, it gives for itself.
func partName(brand, reports string) (kind, bool) {
	f := partFamily(brand)
	if n := strings.ReplaceAll(reports, "-", ""); f == "nissan" && len(n) == 10 { // the last two only mark the version
		if k, ok := partKinds[f+" "+n[:8]]; ok {
			return k, true
		}
	}
	if re := partCode[f]; re != nil {
		for _, m := range re.FindAllStringSubmatch(reports, -1) {
			if k, ok := partKinds[f+" "+strings.ReplaceAll(m[1], " ", "")]; ok {
				return k, true
			}
		}
	}
	for _, w := range systemName.FindAllString(strings.ReplaceAll(reports, "_", " "), -1) {
		for _, who := range []string{f, "any"} {
			if k, ok := partKinds[who+" ="+strings.ToUpper(w)]; ok {
				return k, k.EN != ""
			}
		}
	}
	return kind{}, false
}

// partQuestions lists where each maker keeps the number, most useful first. All only read.
func partQuestions(brand string, old bool) [][]byte {
	id := func(ids ...byte) (qs [][]byte) {
		for _, i := range ids {
			qs = append(qs, []byte{0x22, 0xF1, i})
		}
		return qs
	}
	f := partFamily(brand)
	if old {
		qs := [][]byte{{0x1A, 0x97}, {0x1A, 0x87}}
		if f == "toyota" {
			qs = append(qs, []byte{0x1A, 0x88, 1})
		}
		return qs
	}
	qs := id(0x97, 0x87, 0x91, 0x88)
	switch f {
	case "hyundai":
		qs = append(id(0x00, 0x10), qs...)
	case "honda", "toyota":
		qs = append(id(0x81, 0x12), qs...)
	case "mercedes":
		qs = append(qs, id(0x11)...)
	case "ford":
		qs = append(qs, id(0x13, 0x11)...)
	case "chrysler":
		qs = append(qs, id(0x32)...)
	}
	return qs
}
