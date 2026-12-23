// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import "math/bits"

const (
	// What decodeFast needs from i and n on.
	fastIn  = 8
	fastOut = 48
)

// matchOps gives for each opcode from 16 the length, 0 if extended, and from
// bit 8 the distance that the operand adds to.
var (
	matchOps  = makeMatchOps(func(op uint32) uint32 { return op>>5 + 1 })
	matchOpsY = makeMatchOps(func(op uint32) uint32 { return op>>4 - 1 })
)

func makeMatchOps(near func(op uint32) uint32) (t [256]uint32) {
	for op := range uint32(256) {
		switch {
		case op >= 64:
			t[op] = 1<<8 | near(op)
		case op >= 32:
			t[op] = 1 << 8
			if op&31 != 0 {
				t[op] |= op&31 + 2
			}
		case op >= 16:
			t[op] = (16384 + op&8<<11) << 8
			if op&7 != 0 {
				t[op] |= op&7 + 2
			}
		}
	}
	return t
}

// period is for filling with a pattern of less than 8 bytes.
type period struct {
	ones uint64 // repeats the bytes that mask leaves, as a factor
	mask uint64
	step int // the largest multiple of the period up to 8
}

var periods = [8]period{
	{step: 8}, // never used
	{0x0101010101010101, 1<<8 - 1, 8},
	{0x0001000100010001, 1<<16 - 1, 8},
	{0x0001000001000001, 1<<24 - 1, 6},
	{0x0000000100000001, 1<<32 - 1, 8},
	{0x0000010000000001, 1<<40 - 1, 5},
	{0x0001000000000001, 1<<48 - 1, 6},
	{0x0100000000000001, 1<<56 - 1, 7},
}

// decodeFast decodes instructions while it is far from the ends of buf and src
// and nothing is unusual or wrong. It starts and stops before an opcode, src[i],
// that follows run literals; n is the end of the output, which began at base,
// and last the last distance, which only LZO1Z needs.
func decodeFast[F sized, D dictionary](buf, src []byte, base, n, i, run, last int, dict D) (int, int, int, int) {
	f := Format(len(*new(F)))
	if f != LZO1Z {
		last = 0 // so that it takes no register
	}
	ops := &matchOps
	if f == LZO1Y {
		ops = &matchOpsY
	}
	lastIn, lastOut := len(src)-fastIn, len(buf)-fastOut
	for i <= lastIn && n <= lastOut {
		w := load64(src, i)
		op := int(w & 255)
		var length, dist, tail, next int
		var v uint64 // its third byte is where the tail starts
		if op >= 16 {
			if f == LZORLE && w&0xfffcf8 == 0xfffc18 {
				length := 4 + op&7 + int(w>>24&255)<<3
				if n+length > lastOut {
					return n, i, run, last
				}
				clear(buf[n : n+length])
				n += length
				store32(buf, n, uint32(w>>32))
				run = int(w >> 8 & 3)
				n += run
				i += 4 + run
				continue
			}
			// Near and long matches alternate too irregularly for a branch, and
			// the compiler makes one of any condition here.
			long := uint64(int64(w&255) - 64)
			v = w >> (long >> 60 & 8)
			next = i + 2 + int(long>>63)
			var operand uint64
			switch f {
			case LZO1Z:
				operand = swapped(v) >> 2 & (0x7ff | long&0x3800)
			case LZO1Y:
				near := w>>2&3 | w>>6&0x3fc
				operand = near ^ (near^w>>10&0x3fff)&uint64(int64(long)>>63)
			default:
				near := w>>2&7 | w>>5&0x7f8
				operand = near ^ (near^w>>10&0x3fff)&uint64(int64(long)>>63)
			}
			e := ops[op]
			length = int(e & 255)
			if length == 0 {
				length = int(w >> 8 & 255)
				if length == 0 || n+length+33 > lastOut {
					return n, i, run, last
				}
				length += 9
				if op >= 32 {
					length += 24
				}
				v = w >> 16
				operand = v >> 2 & 0x3fff
				if f == LZO1Z {
					operand = swapped(v) >> 2
				}
				next = i + 4
			}
			dist = int(e>>8) + int(operand)
			tail = int(v & 3)
			if f == LZO1Z {
				tail = int(v >> 8 & 3)
				if op >= 64 && op&28 == 28 {
					if last == 0 {
						return n, i, run, last
					}
					dist = last
					tail = op & 3
					v = w << 8
					next = i + 1
				}
			}
			next += tail
			if dist == 16384 && op < 32 {
				return n, i, run, last
			}
		} else if run == 0 {
			length = op + 3
			at := i + 1
			if op == 0 {
				length = int(w>>8&255) + 18
				at++
				if length == 18 {
					return n, i, run, last
				}
			}
			if at+length > lastIn-32 || n+length > lastOut {
				return n, i, run, last
			}
			copy16(buf, n, src, at)
			copy16(buf, n+16, src, at+16)
			for k := 32; k < length; k += 16 {
				copy16(buf, n+k, src, at+k)
			}
			n += length
			i = at + length
			run = length
			continue
		} else {
			v = w
			tail = op & 3
			dist = 1 + int(w>>2&3|w>>6&0x3fc)
			if f == LZO1Z {
				tail = int(w >> 8 & 3)
				dist = 1 + int(swapped(w)>>2)
			}
			length = 2
			if run >= 4 {
				length = 3
				dist += tripleBase(f) - 1
			}
			next = i + 2 + tail
		}
		if dist > n-base {
			before, d := dist-(n-base), bytesOf(dict)
			if len(dict) == 0 || before > len(d) {
				return n, i, run, last
			}
			if before < length+31 {
				copySeam(buf, n, base, d, before, length)
				goto copied
			}
			from := len(d) - before
			copy16(buf, n, d, from)
			copy16(buf, n+16, d, from+16)
			for k := 32; k < length; k += 16 {
				copy16(buf, n+k, d, from+k)
			}
			goto copied
		}
		switch {
		case dist >= 16:
			copy16(buf, n, buf, n-dist)
			copy16(buf, n+16, buf, n+16-dist)
			for k := 32; k < length; k += 16 {
				copy16(buf, n+k, buf, n+k-dist)
			}
		case dist >= 8:
			for k := 0; k < length; k += 8 {
				copy8(buf, n+k, buf, n+k-dist)
			}
		default:
			p := &periods[dist&7]
			v := load64(buf, n-dist) & p.mask * p.ones
			for k := 0; k < length; k += p.step {
				store64(buf, n+k, v)
			}
		}
	copied:
		n += length
		store32(buf, n, uint32(v>>16))
		n += tail
		i = next
		run = tail
		if f == LZO1Z {
			last = dist
		}
	}
	return n, i, run, last
}

// copySeam copies a match that starts before bytes from the end of dict and may
// run on into the output, which starts at buf[base], and over itself.
//
//go:noinline
func copySeam(buf []byte, n, base int, dict []byte, before, length int) {
	end := n + length
	n += copy(buf[n:end], dict[len(dict)-before:])
	for n < end {
		n += copy(buf[n:end], buf[base:n])
	}
}

// swapped gives the first two bytes of w as a number, high byte first.
func swapped(w uint64) uint64 { return uint64(bits.ReverseBytes16(uint16(w))) }
