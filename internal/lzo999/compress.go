// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzo999 is the library's "999" compressor for the formats that have
// one, which differ in little but their match classes.
package lzo999

import (
	"context"
	"fmt"
	"sync"
)

const (
	maxMatch   = 2048
	maxDist    = 49151
	maxDistTwo = 1024
	maxDistMid = 16384

	maxFirstRun = 238
)

type Format int

const (
	LZO1X Format = iota
	LZO1Y
	LZO1Z
)

// sized is a Format as a type parameter, the size of the array, so that the
// compiler makes a parse for each, in which the classes are constants.
type sized interface {
	[LZO1X]byte | [LZO1Y]byte | [LZO1Z]byte
}

// classes is what the parse needs to know of a format.
type classes struct {
	near    int  // farthest distance of a near match
	longest int  // longest near match
	triple  int  // farthest distance of a triple, whose nearest is near+1
	repeat  bool // whether a match can name the last distance
}

func classesOf[F sized]() classes {
	switch Format(len(*new(F))) {
	case LZO1Y:
		return classes{1024, 14, 2048, false}
	case LZO1Z:
		return classes{1792, 8, 2816, true}
	}
	return classes{2048, 8, 3072, false}
}

type settings struct {
	chain   int
	tries   int
	lazy    int
	quarter int
	shorten bool
}

const never = maxMatch + 1

// work is about how many candidates may be tried between looks at the context.
const work = 1 << 18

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

// Compress is lzo1x.CompressDict for any of the formats.
func Compress(ctx context.Context, dst, src, dict []byte, level int, format Format) ([]byte, error) {
	if level < 1 || level > 9 {
		panic(fmt.Sprintf("%s: level %d is not in 1..9", [...]string{"lzo1x", "lzo1y", "lzo1z"}[format], level))
	}
	if err := ctx.Err(); err != nil {
		return dst, err
	}
	f := finders.Get().(*finder)
	f.begin(ctx, src, dict)
	var out []byte
	switch set := &levels[level]; format {
	case LZO1X:
		out = parse[[LZO1X]byte](dst, f, set)
	case LZO1Y:
		out = parse[[LZO1Y]byte](dst, f, set)
	case LZO1Z:
		out = parse[[LZO1Z]byte](dst, f, set)
	}
	f.end()
	finders.Put(f)
	if out == nil {
		return dst, ctx.Err()
	}
	return out, nil
}

// parse returns nil if the context was done before the end.
func parse[F sized](dst []byte, f *finder, set *settings) []byte {
	c := classesOf[F]()
	w := writer[F]{out: dst, src: f.src, start: len(dst)}
	n := len(f.src)
	p := f.start
	stop := f.stop(p, set.chain)
	f.ranked = set.chain > 32 // else it does not pay
	f.stepped = set.shorten
	if c.repeat && set.shorten {
		f.search(p, set.chain) // for its own length
	}
	var m match // the first byte is always a literal, even if a dictionary has it
	for {
		if p >= stop {
			if p >= n {
				break
			}
			if f.ctx.Err() != nil {
				return nil
			}
			stop = f.stop(p, set.chain)
		}
		if !c.usable(m, w.run, w.written()) {
			w.run++
			p++
			m = f.search(p, set.chain)
			continue
		}
		held := m

	hold:
		if set.shorten { // for LZO1Z also again
			held = f.shortened(held, c, w.last)
		}
		if held.length < set.lazy {
			c1 := c.cost(held.length, held.dist, w.run)
			chain := set.chain
			if held.length >= set.quarter {
				chain /= 4
			}
			for k := 1; k <= min(set.tries, c1-1); k++ {
				if n-(p+k-1) <= held.length {
					break
				}
				later := f.search(p+k, chain)
				if later.length < held.length || later.length == held.length && later.dist >= held.dist {
					continue
				}
				if c.repeat && held.dist == w.last && held.length >= 3 && held.length <= c.longest && later.dist != w.last {
					continue
				}
				if set.shorten {
					later = f.shortened(later, c, w.last)
				}
				c2 := c.cost(later.length, later.dist, w.run+k)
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
				if c.repeat && set.shorten && held.length >= 4 && held.length <= c.longest+1 && held.dist != w.last &&
					f.remembers(p, chain, held.length-1, w.last) {
					held = match{held.length - 1, w.last}
				}
				goto hold
			}
		}

		w.literals(p)
		w.match(held.length, held.dist)
		p += held.length
		m = f.search(p, set.chain)
	}
	w.literals(n)
	return append(w.out, 17, 0, 0)
}

// stop is where a parse at p is to look at the context again, or the end.
func (f *finder) stop(p, chain int) int { return p + min(len(f.src)-p, work/chain) }

func (c classes) usable(m match, run int, written bool) bool {
	switch m.length {
	case 0:
		return false
	case 2:
		return m.dist <= maxDistTwo && run >= 1 && run <= 3 && written
	case 3:
		return m.dist <= c.triple || run < 4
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
func (c classes) cost(length, dist, run int) int {
	switch {
	case length < 2:
		return 0
	case length == 2:
		if dist <= maxDistTwo && run >= 1 && run <= 3 {
			return 2
		}
		return 0
	case length <= c.longest && dist <= c.near:
		return 2
	case length == 3 && dist <= c.triple && run >= 4:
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
type writer[F sized] struct {
	out   []byte
	src   []byte
	start int
	run   int
	last  int // distance of the last match, 0 at first
	// afterRun is the length of the run before the next match, which decides
	// between the classes near, triple and mid.
	afterRun int
}

func (w *writer[F]) format() Format { return Format(len(*new(F))) }

func (w *writer[F]) written() bool { return len(w.out) > w.start }

func (w *writer[F]) extended(x int) {
	for ; x > 255; x -= 255 {
		w.out = append(w.out, 0)
	}
	w.out = append(w.out, byte(x))
}

func (w *writer[F]) literals(end int) {
	r := w.run
	w.afterRun = r
	if r == 0 {
		return
	}
	switch {
	case !w.written() && r <= maxFirstRun:
		w.out = append(w.out, byte(17+r))
	case w.written() && r <= 3:
		back := 2
		if w.format() == LZO1Z {
			back = 1
		}
		w.out[len(w.out)-back] |= byte(r)
	case w.written() && r <= 18:
		w.out = append(w.out, byte(r-3))
	default:
		w.out = append(w.out, 0)
		w.extended(r - 18)
	}
	w.out = append(w.out, w.src[end-r:end]...)
	w.run = 0
}

func (w *writer[F]) match(length, dist int) {
	c := classesOf[F]()
	again := c.repeat && dist == w.last
	w.last = dist
	d := dist - 1
	switch {
	case length == 2:
		w.distance(d)
	case length <= c.longest && again:
		w.out = append(w.out, byte((length-1)<<5|28))
	case length <= c.longest && dist <= c.near:
		switch w.format() {
		case LZO1X:
			w.out = append(w.out, byte((length-1)<<5|d&7<<2), byte(d>>3))
		case LZO1Y:
			w.out = append(w.out, byte((length+1)<<4|d&3<<2), byte(d>>2))
		case LZO1Z:
			w.out = append(w.out, byte((length-1)<<5|d>>6), byte(d<<2))
		}
	case length == 3 && dist <= c.triple && w.afterRun >= 4:
		w.distance(d - c.near)
	case dist <= maxDistMid:
		w.long(32, 33, length, d)
	default:
		d = dist - maxDistMid
		w.long(16|d>>14<<3, 9, length, d)
	}
}

// distance writes a pair or triple.
func (w *writer[F]) distance(d int) {
	if w.format() == LZO1Z {
		w.out = append(w.out, byte(d>>6), byte(d<<2))
	} else {
		w.out = append(w.out, byte(d&3<<2), byte(d>>2))
	}
}

// long writes a mid or far match, whose opcode holds a length up to most.
func (w *writer[F]) long(op, most, length, d int) {
	p, q := byte(d<<2), byte(d>>6)
	if w.format() == LZO1Z {
		p, q = q, p
	}
	if length <= most {
		w.out = append(w.out, byte(op+length-2), p, q)
		return
	}
	w.out = append(w.out, byte(op))
	w.extended(length - most)
	w.out = append(w.out, p, q)
}
