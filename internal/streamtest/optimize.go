// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package streamtest

// Rules are those of lzo1x/SPEC-OPTIMIZE.md, and the pairs of which the first
// feeds the second.
var Rules = []string{"P1", "P2", "N1", "G1", "G2", "P1>G2", "G1>G2", "P2>N1", "G2>N1", "N1>N1"}

// item is an instruction. Its first literals are before it if it is a run.
type item struct {
	head    []byte // opcode and operands
	literal []byte
	copied  []byte // what a match copies
	kind    string // of a match, or "run", "first" for one of the first byte, "end"
	rule    string // the last that changed it
}

// items takes apart a stream that Reference accepts, and must not be given others.
func (f Format) items(in []byte) (all []item) {
	r, n := 0, 0
	out, _, _ := f.Reference(in, 1<<30)
	for i := 0; i < len(in); {
		op := int(in[i])
		it := item{}
		size, length := 2, 0
		number := func(n, most int) int {
			size = 1
			if n > 0 {
				return n + 2
			}
			for in[i+size] == 0 {
				size++
			}
			size++
			return most + 2 + 255*(size-2) + int(in[i+size-1])
		}
		tail := op % 4
		switch {
		case i == 0 && op >= 18:
			it.kind, size, tail = "first", 1, op-17
		case op < 16 && r == 0:
			it.kind, size, tail = "run", 1, op+3
			if op == 0 {
				tail = number(0, 16)
			}
		case op < 16 && r < 4:
			it.kind, length = "pair", 2
		case op < 16:
			it.kind, length = "triple", 3
		case op >= 64:
			it.kind, length = "near", op/32+1
			if f == LZO1Y {
				length = op/16 - 1
			}
		case i == len(in)-3:
			it.kind, size, tail = "end", 3, 0
		default:
			it.kind = "long"
			if op >= 32 {
				length = number(op%32, 31)
			} else {
				length = number(op%8, 7)
			}
			size += 2
			tail = int(in[i+size-2]) % 4
		}
		it.head = append(it.head, in[i:i+size]...)
		it.literal = append(it.literal, in[i+size:i+size+tail]...)
		it.copied = out[n : n+length]
		all = append(all, it)
		i += size + tail
		n += length + tail
		r = tail
	}
	return all
}

// Optimized rewrites a valid stream of LZO1X or LZO1Y as SPEC-OPTIMIZE.md says,
// in the plainest form, and counts in hits the Rules used.
func (f Format) Optimized(in []byte, hits map[string]int) (b []byte) {
	all := f.items(in)
	var done []item
	for i := 0; i < len(all); i++ {
		m := all[i]
		if i == 0 || m.kind == "run" || m.kind == "end" || m.kind == "triple" || len(m.literal) > 0 || all[0].kind == "first" && i == 1 {
			done = append(done, m)
			continue
		}
		before := &done[len(done)-1]
		next := all[i+1]
		l, n := len(before.literal), int(next.head[0])
		pair := m.kind == "pair"
		three := m.kind == "long" && len(m.copied) == 3
		near := m.kind == "near" && len(m.copied) == 3
		tail := before.kind != "run"
		rule := ""
		switch {
		case pair && tail && l == 1 && n >= 16:
			rule = "P1"
		case pair && tail && l >= 1 && l <= 3 && n >= 1 && n <= 13-l:
			rule = "P2"
		case near && !tail && l >= 4 && l <= 11 && n >= 1 && n <= 12-l:
			rule = "N1"
		case three && tail && l == 0 && n >= 16:
			rule = "G1"
		case three && tail && l <= 3 && n >= 1 && n <= 12-l:
			rule = "G2"
		default:
			done = append(done, m)
			continue
		}
		hits[rule]++
		if before.rule != "" {
			hits[before.rule+">"+rule]++
		}
		literal := append(append([]byte{}, before.literal...), m.copied...)
		at := 0
		if before.kind == "long" {
			at = len(before.head) - 2
		}
		switch rule {
		case "P1", "G1":
			before.head[at] |= 3
			before.literal, before.rule = literal, rule
			continue
		case "P2", "G2":
			before.head[at] &= 0xfc
			before.literal, before.rule = nil, ""
			done = append(done, item{kind: "run"})
			before = &done[len(done)-1]
		}
		before.literal = append(literal, next.literal...)
		before.head = []byte{byte(len(before.literal) - 3)}
		before.rule = rule
		i++
	}
	for _, it := range done {
		b = append(append(b, it.head...), it.literal...)
	}
	return b
}

// Rewritable makes a valid stream of LZO1X or LZO1Y, rich in what an optimizer
// rewrites and in what is just beyond its rules. intn is as in math/rand.
func (f Format) Rewritable(intn func(int) int, count int) (b []byte) {
	n, r := 0, 0
	literals := func(k int) {
		for range k {
			b = append(b, byte(intn(256)))
		}
		n += k
		r = k
	}
	pick := func(from ...int) int { return from[intn(len(from))] }
	run := func(k int) {
		switch {
		case k <= 18:
			b = append(b, byte(k-3))
		default:
			b = append(b, 0, byte(k-18))
		}
		literals(k)
	}
	if intn(2) == 0 {
		k := pick(1, 2, 3, 4, 5, 8, 11)
		b = append(b, byte(17+k))
		literals(k)
	} else {
		run(pick(4, 5, 8, 11, 12, 18, 19))
	}
	if intn(4) == 0 { // so that triples and far matches are in reach
		zeros := pick(4, 8, 66, 130)
		b = append(append(append(b, 32), make([]byte, zeros)...), 1, 0, 0)
		n += 33 + 255*zeros + 1
		r = 0
	}
	near, _ := f.near()
	for range count {
		if r == 0 && intn(5) < 3 {
			run(pick(4, 4, 4, 4, 5, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20))
			continue
		}
		tail := pick(0, 0, 0, 0, 0, 1, 1, 2, 3)
		reach := pick(4, 40, 1<<16)
		dist := func(most int) int { return intn(min(n, reach, most)) }
		length := 3
		switch k := intn(8); {
		case r > 0 && r < 4 && k < 5:
			d := dist(1024)
			b = append(b, byte(d%4<<2|tail), byte(d/4))
			length = 2
		case r >= 4 && n > near && k < 2:
			d := min(intn(n-near), 1023)
			b = append(b, byte(d%4<<2|tail), byte(d/4))
		case k < 4:
			if intn(4) == 0 {
				length = pick(4, 5, 8)
			}
			d := dist(near)
			if f == LZO1Y {
				b = append(b, byte((length+1)<<4|d%4<<2|tail), byte(d/4))
			} else {
				b = append(b, byte((length-1)<<5|d%8<<2|tail), byte(d/8))
			}
		default:
			d, op, short := dist(16384), 32, 33
			if n > 16384 && k == 7 {
				op, short = 16, 9
				d = 1 + intn(min(n-16384, 32767))
				op |= d >> 14 << 3
				d &= 16383
			}
			if intn(5) == 0 {
				length = pick(4, 9, 10, 33, 34)
			}
			if length <= short {
				b = append(b, byte(op+length-2))
			} else {
				b = append(b, byte(op), byte(length-short))
			}
			b = append(b, byte(d%64<<2|tail), byte(d/64))
		}
		n += length
		literals(tail)
	}
	return append(b, 17, 0, 0)
}
