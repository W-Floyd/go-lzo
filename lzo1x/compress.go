// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzo1x compresses to the LZO1X format, reproducing byte for byte the
// output of all of LZO 2.10's LZO1X compressors, "999" and the faster "1", and
// of either that Linux has had, and decompresses that format from any
// compressor. SPEC.md, SPEC-1.md, SPEC-LINUX.md and SPEC-LINUX-OLD.md describe
// the compressors, FORMAT.md the format.
package lzo1x

import (
	"fmt"
	"sync"
)

const (
	maxMatch   = 2048
	maxDist    = 49151
	maxDistTwo = 1024
	maxDistNr  = 2048
	maxDistTri = 3072
	maxDistMid = 16384

	maxFirstRun = 238
)

type settings struct {
	chain   int
	tries   int
	lazy    int
	quarter int
	shorten bool
}

const never = maxMatch + 1

var levels = [10]settings{
	1: {4, 0, 0, never, false},
	2: {8, 0, 0, never, false},
	3: {16, 0, 0, never, false},
	4: {16, 1, 4, never, false},
	5: {32, 1, 16, 8, false},
	6: {128, 1, 16, 8, false},
	7: {256, 2, 32, 8, false},
	8: {2048, 2, 128, 32, true},
	9: {4096, 2, 2048, never, true},
}

var finders = sync.Pool{New: func() any { return newFinder() }}

// Compress appends the compressed form of src to dst and returns the extended
// slice. Level is 1 to 9, as in LZO; 8 is what the library's plain "999" entry
// point uses. Any other level panics. The spare capacity of dst must not
// overlap src. Compress is safe for concurrent use.
func Compress(dst, src []byte, level int) []byte {
	if level < 1 || level > 9 {
		panic(fmt.Sprintf("lzo1x: level %d is not in 1..9", level))
	}
	f := finders.Get().(*finder)
	f.begin(src)
	dst = parse(dst, f, &levels[level])
	f.end()
	finders.Put(f)
	return dst
}

func parse(dst []byte, f *finder, set *settings) []byte {
	w := writer{out: dst, src: f.src, start: len(dst)}
	n := len(f.src)
	p := 0
	m := f.search(p, set.chain)
	for p < n {
		if !usable(m, w.run, w.written()) {
			w.run++
			p++
			m = f.search(p, set.chain)
			continue
		}
		held := m
		if set.shorten {
			held = m.shortened()
		}

	hold:
		searched := p
		if held.length < set.lazy {
			c1 := cost(held.length, held.dist, w.run)
			chain := set.chain
			if held.length >= set.quarter {
				chain /= 4
			}
			for k := 1; k <= min(set.tries, c1-1); k++ {
				if n-(p+k-1) <= held.length {
					break
				}
				later := f.search(p+k, chain)
				searched = p + k
				if later.length < held.length || later.length == held.length && later.dist >= held.dist {
					continue
				}
				if set.shorten {
					later = later.shortened()
				}
				c2 := cost(later.length, later.dist, w.run+k)
				if c2 == 0 || later.length < held.length+neededGain(w.run, k, c1, c2) {
					continue
				}
				if k == 2 && held.dist <= maxDistTwo && w.run >= 1 && w.run <= 3 && w.written() {
					w.literals(p)
					w.match(2, held.dist)
				} else {
					w.run += k
				}
				p += k
				held = later
				goto hold
			}
		}

		w.literals(p)
		w.match(held.length, held.dist)
		p += held.length
		f.skip(searched+1, p)
		m = f.search(p, set.chain)
	}
	w.literals(n)
	return append(w.out, 17, 0, 0)
}

func usable(m match, run int, written bool) bool {
	switch m.length {
	case 0:
		return false
	case 2:
		return m.dist <= maxDistTwo && run >= 1 && run <= 3 && written
	case 3:
		return m.dist <= maxDistTri || run < 4
	}
	return true
}

func neededGain(run, k, c1, c2 int) int {
	g := k + 2*(c2-c1)
	switch {
	case run <= 3:
		if run+k > 3 {
			g += 2
		}
	case run <= 18:
		if run+k > 18 {
			g++
		}
	}
	return max(g, 0)
}

// cost is the encoded size of a match after run literals, 0 if it has no
// encoding.
func cost(length, dist, run int) int {
	switch {
	case length < 2:
		return 0
	case length == 2:
		if dist <= maxDistTwo && run >= 1 && run <= 3 {
			return 2
		}
		return 0
	case length <= 8 && dist <= maxDistNr:
		return 2
	case length == 3 && dist <= maxDistTri && run >= 4:
		return 2
	case dist <= maxDistMid:
		if length < 34 {
			return 3
		}
		return 4 + (length-34)/255
	default:
		if length < 10 {
			return 3
		}
		return 4 + (length-10)/255
	}
}

// writer encodes the parse. The run pending literals are those just before the
// position given to literals.
type writer struct {
	out   []byte
	src   []byte
	start int
	run   int
	// afterRun is the length of the run before the next match, which decides
	// between the classes near, triple and mid.
	afterRun int
}

func (w *writer) written() bool { return len(w.out) > w.start }

func (w *writer) extended(x int) {
	for ; x > 255; x -= 255 {
		w.out = append(w.out, 0)
	}
	w.out = append(w.out, byte(x))
}

func (w *writer) literals(end int) {
	r := w.run
	w.afterRun = r
	if r == 0 {
		return
	}
	switch {
	case !w.written() && r <= maxFirstRun:
		w.out = append(w.out, byte(17+r))
	case w.written() && r <= 3:
		w.out[len(w.out)-2] |= byte(r)
	case w.written() && r <= 18:
		w.out = append(w.out, byte(r-3))
	default:
		w.out = append(w.out, 0)
		w.extended(r - 18)
	}
	w.out = append(w.out, w.src[end-r:end]...)
	w.run = 0
}

func (w *writer) match(length, dist int) {
	d := dist - 1
	switch {
	case length == 2:
		w.out = append(w.out, byte(d&3<<2), byte(d>>2))
	case length <= 8 && dist <= maxDistNr:
		w.out = append(w.out, byte((length-1)<<5|d&7<<2), byte(d>>3))
	case length == 3 && dist <= maxDistTri && w.afterRun >= 4:
		d = dist - maxDistNr - 1
		w.out = append(w.out, byte(d&3<<2), byte(d>>2))
	case dist <= maxDistMid:
		if length <= 33 {
			w.out = append(w.out, byte(32+length-2))
		} else {
			w.out = append(w.out, 32)
			w.extended(length - 33)
		}
		w.out = append(w.out, byte(d<<2), byte(d>>6))
	default:
		d = dist - maxDistMid
		head := 16 | d>>14<<3
		if length <= 9 {
			w.out = append(w.out, byte(head+length-2))
		} else {
			w.out = append(w.out, byte(head))
			w.extended(length - 9)
		}
		w.out = append(w.out, byte(d<<2), byte(d>>6))
	}
}
