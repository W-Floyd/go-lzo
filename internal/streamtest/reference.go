// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package streamtest

// Ending is how a stream ends.
type Ending int

const (
	Bad      Ending = iota
	Good            // with 17, 0, 0
	OtherEnd        // with one of the other forms of the end marker
	NoLast          // Bad for a repeat before any match, which the library accepts with a dictionary
)

// Reference decodes LZO1X, LZO1Y or LZO1Z as their FORMAT.md say, in the plainest
// form. It returns the output, if at most limit bytes, and what follows the end
// marker.
func (f Format) Reference(in []byte, limit int) (out, rest []byte, end Ending) {
	return f.ReferenceDict(in, nil, limit)
}

// ReferenceDict decodes with a preset dictionary, as lzo1x/SPEC-DICT.md says.
func (f Format) ReferenceDict(in, dict []byte, limit int) (out, rest []byte, end Ending) {
	out = append(out, dict[max(len(dict)-49151, 0):]...)
	start := len(out)
	limit += start
	i := 0
	next := func() int {
		i++
		if i > len(in) {
			return 0
		}
		return int(in[i-1])
	}
	number := func(n, most int) int { // a length whose opcode has the bits n
		if n > 0 {
			return n + 2
		}
		for base := most + 2; i < len(in); base += 255 {
			if v := next(); v > 0 {
				return base + v
			}
		}
		return 0
	}
	run, last := 0, 0
	if len(in) > 0 && in[0] > 17 {
		run = next() - 17
	}
	for {
		if i+run > len(in) || len(out)+run > limit {
			return nil, nil, Bad
		}
		out = append(out, in[i:i+run]...)
		i += run
		op := next()
		if i > len(in) {
			return nil, nil, Bad
		}
		if op < 16 && run == 0 {
			if run = op + 3; op == 0 {
				run = number(0, 16)
			}
			continue
		}
		var length, dist, far int
		switch {
		case op >= 64 && f == LZO1Y:
			length = op/16 - 1
		case op >= 64:
			length = op/32 + 1
		case op >= 32:
			length = number(op&31, 31)
		case op >= 16:
			length = number(op&7, 7)
			far = 16383 + op&8*2048
		case run >= 4:
			length = 3
			far, _ = f.near()
		default:
			length = 2
		}
		long := op >= 16 && op < 64
		switch {
		case f == LZO1Z && op >= 64 && op/4%8 == 7:
			dist = last
			run = op % 4
		case f == LZO1Z:
			high := op
			if long {
				high = next()
			} else if op >= 64 {
				high = op % 32
			}
			low := next()
			dist = 1 + 64*high + low/4
			run = low % 4
		case long:
			low := next()
			dist = 1 + low/4 + 64*next()
			run = low % 4
		case op >= 64 && f == LZO1X:
			dist = 1 + op/4%8 + 8*next()
			run = op % 4
		default:
			dist = 1 + op/4%4 + 4*next()
			run = op % 4
		}
		dist += far
		if i > len(in) {
			return nil, nil, Bad
		}
		if op < 32 && dist == 16384 && op >= 16 {
			end = OtherEnd
			if i >= 3 && op == 17 && in[i-1] == 0 && in[i-2] == 0 {
				end = Good
			}
			return out[start:], in[i:], end
		}
		if dist == 0 {
			return nil, nil, NoLast
		}
		if dist > len(out) || len(out)+length > limit {
			return nil, nil, Bad
		}
		for range length {
			out = append(out, out[len(out)-dist])
		}
		last = dist
	}
}
