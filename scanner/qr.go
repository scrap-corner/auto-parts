package main

import "errors"

// QR versions 1 to 6 at error correction level M: blocks, data bytes per block, check bytes per block.
var qrSizes = [][3]int{{1, 16, 10}, {1, 28, 16}, {1, 44, 26}, {2, 32, 18}, {2, 43, 24}, {4, 27, 16}}

func gfMul(a, b byte) (r byte) {
	for ; b > 0; b >>= 1 {
		if b&1 == 1 {
			r ^= a
		}
		hi := a >> 7
		a = a<<1 ^ hi*0x1D
	}
	return r
}

// qrCheck computes the Reed-Solomon check bytes of one block.
func qrCheck(data []byte, n int) []byte {
	gen := make([]byte, n)
	gen[n-1] = 1
	for i, root := 0, byte(1); i < n; i, root = i+1, gfMul(root, 2) {
		for j := range gen {
			gen[j] = gfMul(gen[j], root)
			if j+1 < n {
				gen[j] ^= gen[j+1]
			}
		}
	}
	rem := make([]byte, n)
	for _, b := range data {
		f := b ^ rem[0]
		copy(rem, rem[1:])
		rem[n-1] = 0
		for j := range rem {
			rem[j] ^= gfMul(gen[j], f)
		}
	}
	return rem
}

// qrCode draws text as a QR code. true is a dark square.
func qrCode(text string) ([][]bool, error) {
	v := 0
	for v < len(qrSizes) && qrSizes[v][0]*qrSizes[v][1] < len(text)+2 {
		v++
	}
	if v == len(qrSizes) {
		return nil, errors.New("too long for a QR code")
	}
	blocks, per, check := qrSizes[v][0], qrSizes[v][1], qrSizes[v][2]
	bits := []bool{}
	put := func(x, n int) {
		for n--; n >= 0; n-- {
			bits = append(bits, x>>n&1 == 1)
		}
	}
	put(4, 4)
	put(len(text), 8)
	for i := 0; i < len(text); i++ {
		put(int(text[i]), 8)
	}
	put(0, 4)
	for pad := 0xEC; len(bits) < blocks*per*8; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	data := make([]byte, blocks*per)
	for i, b := range bits {
		if b {
			data[i/8] |= 0x80 >> (i % 8)
		}
	}
	var all []byte
	for i := 0; i < per; i++ {
		for b := 0; b < blocks; b++ {
			all = append(all, data[b*per+i])
		}
	}
	sums := make([][]byte, blocks)
	for b := range sums {
		sums[b] = qrCheck(data[b*per:(b+1)*per], check)
	}
	for i := 0; i < check; i++ {
		for b := range sums {
			all = append(all, sums[b][i])
		}
	}

	size := 21 + 4*v
	dark, fixed := make([][]bool, size), make([][]bool, size)
	for y := range dark {
		dark[y], fixed[y] = make([]bool, size), make([]bool, size)
	}
	set := func(x, y int, d bool) {
		if x >= 0 && y >= 0 && x < size && y < size {
			dark[y][x], fixed[y][x] = d, true
		}
	}
	ring := func(x, y int) int { // distance from a centre, in squares
		if x < 0 {
			x = -x
		}
		if y < 0 {
			y = -y
		}
		return max(x, y)
	}
	for i := 0; i < size; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	for _, c := range [][2]int{{3, 3}, {size - 4, 3}, {3, size - 4}} {
		for y := -4; y <= 4; y++ {
			for x := -4; x <= 4; x++ {
				r := ring(x, y)
				set(c[0]+x, c[1]+y, r != 2 && r != 4)
			}
		}
	}
	if v > 0 {
		for y := -2; y <= 2; y++ {
			for x := -2; x <= 2; x++ {
				set(size-7+x, size-7+y, ring(x, y) != 1)
			}
		}
	}
	format := func(mask int) { // level M is 00
		rem := mask
		for i := 0; i < 10; i++ {
			rem = rem<<1 ^ rem>>9*0x537
		}
		f := (mask<<10 | rem) ^ 0x5412
		bit := func(i int) bool { return f>>i&1 == 1 }
		for i := 0; i < 6; i++ {
			set(8, i, bit(i))
		}
		set(8, 7, bit(6))
		set(8, 8, bit(7))
		set(7, 8, bit(8))
		for i := 9; i < 15; i++ {
			set(14-i, 8, bit(i))
		}
		for i := 0; i < 8; i++ {
			set(size-1-i, 8, bit(i))
		}
		for i := 8; i < 15; i++ {
			set(8, size-15+i, bit(i))
		}
		set(8, size-8, true)
	}
	format(0)
	i := 0
	for right := size - 1; right > 0; right -= 2 {
		if right == 6 {
			right--
		}
		for n := 0; n < size; n++ {
			y := n
			if (right+1)&2 == 0 {
				y = size - 1 - n
			}
			for x := right; x > right-2; x-- {
				if !fixed[y][x] {
					if i < len(all)*8 {
						dark[y][x] = all[i/8]>>(7-i%8)&1 == 1
					}
					i++
				}
			}
		}
	}
	flip := func(mask int) {
		for y := range dark {
			for x := range dark {
				on := false
				switch mask {
				case 0:
					on = (x+y)%2 == 0
				case 1:
					on = y%2 == 0
				case 2:
					on = x%3 == 0
				case 3:
					on = (x+y)%3 == 0
				case 4:
					on = (x/3+y/2)%2 == 0
				case 5:
					on = x*y%2+x*y%3 == 0
				case 6:
					on = (x*y%2+x*y%3)%2 == 0
				case 7:
					on = ((x+y)%2+x*y%3)%2 == 0
				}
				if on && !fixed[y][x] {
					dark[y][x] = !dark[y][x]
				}
			}
		}
	}
	best, low := 0, 1<<30
	for m := 0; m < 8; m++ {
		flip(m)
		format(m)
		if p := qrPenalty(dark); p < low {
			best, low = m, p
		}
		flip(m)
	}
	flip(best)
	format(best)
	return dark, nil
}

// qrPenalty scores how hard a pattern is to read: long runs, solid squares and uneven colour.
func qrPenalty(d [][]bool) (p int) {
	n, count := len(d), 0
	for _, at := range []func(a, b int) bool{func(a, b int) bool { return d[a][b] }, func(a, b int) bool { return d[b][a] }} {
		for a := 0; a < n; a++ {
			run, last := 0, 0
			for b := 0; b < n; b++ {
				if b > 0 && at(a, b) == at(a, b-1) {
					run++
				} else {
					run = 1
				}
				if run == 5 {
					p += 3
				} else if run > 5 {
					p++
				}
				last = last<<1&0x7FF | map[bool]int{true: 1}[at(a, b)]
				if b >= 10 && (last == 0x5D0 || last == 0x05D) { // looks like a corner mark
					p += 40
				}
			}
		}
	}
	for y := range d {
		for x := range d {
			if d[y][x] {
				count++
			}
			if x > 0 && y > 0 && d[y][x] == d[y-1][x] && d[y][x] == d[y][x-1] && d[y][x] == d[y-1][x-1] {
				p += 3
			}
		}
	}
	off := count*100/(n*n) - 50
	if off < 0 {
		off = -off
	}
	return p + off/5*10
}
