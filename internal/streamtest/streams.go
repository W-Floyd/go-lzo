// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package streamtest makes compressed streams to test decoders with. It is apart
// from lzotest, which package stream's own tests cannot import.
package streamtest

import "math/rand/v2"

// Format is numbered as in package stream.
type Format int

const (
	LZO1X Format = iota
	LZORLE
	LZO1Y
	LZO1Z
	Formats
)

// near returns the farthest distance and the greatest length of a near match.
func (f Format) near() (dist, length int) {
	switch f {
	case LZO1Y:
		return 1024, 14
	case LZO1Z:
		return 1792, 8
	}
	return 2048, 8
}

// Instructions makes a stream of random instructions, most of them valid, with
// the sizes and distances where the code differs, and the size of its output.
func (f Format) Instructions(r *rand.Rand, count int) (b []byte, n int) {
	run, last := 0, 0
	near, longest := f.near()
	if r.IntN(4) == 0 { // enough for far matches, or what reads as a zero run
		zeros := 64 + r.IntN(2)*r.IntN(2)*128
		b = append(append(b, 18, 'a', 32), make([]byte, zeros)...)
		b = append(b, byte(1+r.IntN(255)), 0, 0)
		n = 1 + 33 + zeros*255 + int(b[len(b)-3])
		last = 1
	}
	tail := func() {
		for range run {
			b = append(b, byte(r.Uint32()))
		}
		n += run
	}
	number := func(x int) {
		for ; x > 255; x -= 255 {
			b = append(b, 0)
		}
		b = append(b, byte(x))
	}
	// two adds a pair's or triple's bytes, or after a head a long match's.
	two := func(d int, long bool) {
		switch {
		case f == LZO1Z:
			b = append(b, byte(d>>6), byte(d<<2|run))
		case long:
			b = append(b, byte(d<<2|run), byte(d>>6))
		default:
			b = append(b, byte(d&3<<2|run), byte(d>>2))
		}
	}
	for range count {
		if run == 0 && r.IntN(3) == 0 || n == 0 {
			run = 4 + r.IntN(20)
			if r.IntN(4) == 0 {
				run = 19 + r.IntN(600)
			}
			if run <= 18 {
				b = append(b, byte(run-3))
			} else {
				b = append(b, 0)
				number(run - 18)
			}
			tail()
			continue
		}
		dist := 1 + r.IntN(n)
		if r.IntN(2) == 0 {
			dist = 1 + r.IntN(min(n, 40))
		}
		was := run
		run = r.IntN(4)
		length := 3 + r.IntN(longest-2)
		switch d := dist - 1; {
		case f == LZORLE && r.IntN(4) == 0:
			length = 4 + r.IntN(8)
			if r.IntN(3) == 0 {
				length = 4 + r.IntN(2048)
			}
			b = append(b, byte(24|(length-4)&7), byte(252|run), 255, byte((length-4)>>3))
			dist = last
		case f == LZO1Z && (last > 0 || r.IntN(50) == 0) && r.IntN(4) == 0:
			b = append(b, byte((length-1)<<5|28|run))
			dist = last
		case was >= 1 && was <= 3 && dist <= 1024 && r.IntN(2) == 0:
			length = 2
			two(d, false)
		case was >= 4 && dist > near && dist <= near+1024 && r.IntN(2) == 0:
			length = 3
			two(d-near, false)
		case dist <= near && r.IntN(2) == 0:
			switch f {
			case LZO1Y:
				b = append(b, byte((length+1)<<4|d&3<<2|run), byte(d>>2))
			case LZO1Z:
				b = append(b, byte((length-1)<<5|d>>6), byte(d<<2|run))
			default:
				b = append(b, byte((length-1)<<5|d&7<<2|run), byte(d>>3))
			}
		default:
			length = 3 + r.IntN(40)
			if r.IntN(4) == 0 {
				length = 3 + r.IntN(700)
			}
			op, short := 32, 33
			if dist > 16384 {
				if dist > 49151 {
					dist = 49150
				}
				d = dist - 16384
				op, short = 16|d>>14<<3, 9
			}
			if length <= short {
				b = append(b, byte(op+length-2))
			} else {
				b = append(b, byte(op))
				number(length - short)
			}
			two(d, true)
		}
		last = dist
		n += length
		tail()
	}
	return append(b, 17, 0, 0), n
}

// Damage changes one byte, or drops it or all from it on.
func Damage(r *rand.Rand, b []byte) []byte {
	i := r.IntN(len(b))
	switch r.IntN(5) {
	case 0:
		return b[:i]
	case 1:
		b[i] = byte(r.IntN(256))
	case 2:
		b[i] = byte(r.IntN(32))
	case 3:
		return append(b[:i], b[i+1:]...)
	case 4:
		b[i] = 0
	}
	return b
}
