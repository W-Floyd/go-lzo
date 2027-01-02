// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo999

import (
	"context"
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
)

const (
	hashSize = 1 << 14
	ringSize = 1 << 16 // more than maxDist, and lets uint16 index without checks

	// unsearched stands for the own length of a skipped position: no match is
	// longer.
	unsearched = math.MaxUint16
)

// match is a length and a distance, zero if there is none. The successive best
// matches of a search are its steps.
type match struct{ length, dist int }

// shortened may swap m for one of the steps before it, in the latest search.
// Last is the distance of the last match written, 0 if there is none.
func (f *finder) shortened(m match, c classes, last int) match {
	if m.length < 4 || m.length > 34 || m.dist <= c.near && !c.repeat {
		return m
	}
	one, two := f.step(m.length-1), f.step(m.length-2)
	switch {
	case c.repeat && m.length <= c.longest && m.dist == last:
	case c.repeat && m.length <= c.longest+1 && one.dist == last:
		return one
	case m.length <= c.longest+1 && m.dist > c.near && one.dist <= c.near:
		return one
	case m.length >= 10 && m.length <= c.longest+2 && m.dist > maxDistMid && two.dist <= c.near:
		return two
	case m.length >= 10 && m.dist > maxDistMid && one.dist <= maxDistMid:
		return one
	}
	return m
}

// step returns the step of a length in the latest search. If there is none its
// distance is out of reach.
func (f *finder) step(length int) match {
	for _, s := range [...]match{f.last, f.last2, f.last3} {
		if s.length == length {
			return s
		}
	}
	return match{0, math.MaxInt}
}

// finder holds the search structure. Hash heads are kept as stamps, position
// plus base, and base moves on by the size of each input, so that what earlier
// inputs left behind shows as a distance to before the start and seldom needs
// clearing. 16-bit stamps keep the tables within the processor's fast caches.
// The rings are indexed by position, so that small inputs touch only their
// start.
type finder struct {
	src     []byte // the input, after what is in reach of the dictionary
	base    int
	next    int  // the first position not entered
	ranked  bool // whether ranks is kept, for searches that leave their chain
	stepped bool // whether steps are kept, for shortening
	// The steps before the result of the latest search, the last one first, if
	// stepped is set. Shortening twice looks no further back.
	last, last2, last3 match

	heads [hashSize]uint16 // latest stamp by hash
	pairs [1 << 16]uint16  // latest stamp by the first two bytes
	// links holds the distances to the previous position of the same hash, or
	// one that is out of reach if there is none.
	links [ringSize]uint16
	// ranks counts the positions before each one in its chain, modulo 1<<16.
	// Differences tell how many candidates lie between two positions.
	ranks [ringSize]uint16
	own   [ringSize]uint16

	ctx    context.Context
	start  int    // of the input in src
	joined []byte // backs src if there is a dictionary
}

const (
	lastStamp = math.MaxUint16
	slide     = lastStamp - maxDist

	maxJoined = 1 << 20 // a larger buffer is not kept for the next input
)

func newFinder() *finder { return &finder{base: 1} }

func (f *finder) begin(ctx context.Context, src, dict []byte) {
	f.ctx = ctx
	f.start = 0
	if len(dict) > 0 {
		dict = dict[max(len(dict)-maxDist, 0):]
		f.start = len(dict)
		f.joined = append(append(slices.Grow(f.joined[:0], len(dict)+len(src)), dict...), src...)
		src = f.joined
	}
	f.src = src
	f.next = 0
	if f.base+len(src) > lastStamp+1 {
		clear(f.heads[:])
		clear(f.pairs[:])
		f.base = 1
	}
}

func (f *finder) end() {
	f.base += len(f.src)
	f.src, f.ctx = nil, nil
	if cap(f.joined) > maxJoined {
		f.joined = nil
	}
}

// stamp gives the stamp of position i, the latest so far, making room for it if
// need be. A stamp that falls to 0 is more than maxDist before it.
func (f *finder) stamp(i int) uint16 {
	if f.base+i > lastStamp {
		f.lower()
	}
	return uint16(f.base + i)
}

func (f *finder) lower() {
	f.base -= slide
	for j, s := range &f.heads {
		f.heads[j] = max(s, slide) - slide
	}
	for j, s := range &f.pairs {
		f.pairs[j] = max(s, slide) - slide
	}
}

// hash3 hashes the low three bytes of w.
func hash3(w uint32) uint32 {
	h := w&255<<10 ^ w>>3&0x1fe0 ^ w>>16&255
	return h * 40799 >> 5 & (hashSize - 1)
}

// enter adds the positions up to i, which has at least 3 bytes left, and counts
// them as skipped. It returns the distances from i to the previous positions of
// the same hash and of the same two bytes, which are out of reach if there is
// none, and the rank of i if ranked is set.
func (f *finder) enter(i int) (link, pair, rank int) {
	src := f.src
	for p := f.next; p <= i; p++ {
		w := first(src[p:])
		stamp := f.stamp(p)
		h, two := &f.heads[hash3(w)], &f.pairs[uint16(w)]
		l := stamp - *h
		link, pair = int(l), int(stamp-*two)
		*h, *two = stamp, stamp
		if f.ranked {
			// Out of reach there may be an earlier input's rank, which would
			// make a short chain look long.
			r := (f.ranks[uint16(p)-l] + 1) &^ uint16((min(p, maxDist)-link)>>(bits.UintSize-1))
			f.ranks[uint16(p)] = r
			rank = int(r)
		}
		f.links[uint16(p)] = l
		f.own[uint16(p)] = unsearched
	}
	f.next = i + 1
	return link, pair, rank
}

// first returns the first bytes of b, which has at least 3.
func first(b []byte) uint32 {
	if len(b) >= 4 {
		return binary.LittleEndian.Uint32(b)
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
}

func load32(b []byte, i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }

const (
	patience = 8  // candidates to try before looking for a shorter chain
	probes   = 32 // chains to look at after each better match
)

// search looks for a match at position i, which must be after those searched
// before, among at most chain candidates.
//
// A match longer than the best so far, of length L, agrees with position i in
// the 3 bytes at every offset up to L-2 as well. So any of those offsets'
// chains leads past all candidates that matter, in the same order, and the
// shortest is used. The chain limit then comes from ranks.
func (f *finder) search(i, chain int) (m match) {
	src := f.src
	left := len(src) - i
	if left < 2 {
		return m
	}
	reach := min(i, maxDist)
	if left == 2 {
		f.enter(i - 1)
		stamp := f.stamp(i) // first, as it may change the heads
		if d := int(stamp - f.pairs[binary.LittleEndian.Uint16(src[i:])]); d <= reach {
			return match{2, d}
		}
		return m
	}
	d, pair, r := f.enter(i)
	if pair > reach {
		f.own[uint16(i)] = 1
		return m
	}
	m = match{2, pair}
	var last, last2 match
	most := min(left, maxMatch)

	rank := uint16(r)
	off, size, probed := 0, min(r, chain), 0
	budget := chain
	pause := 0 // the budget at which to look for another chain
	if f.ranked {
		pause = max(budget-patience, 0)
	}
	// A candidate must agree in the 4 bytes up to the one that makes it longer
	// than the best; at first those are only 3.
	at, mask := 0, uint32(1<<24-1)
	tail := first(src[i:])
walk:
	for {
		for ; budget > pause; budget-- {
			if d > reach {
				break walk
			}
			c := i - d
			if (binary.LittleEndian.Uint32(src[c+at:])^tail)&mask == 0 {
				if l := common(src, c, i, most); l > m.length {
					if off > 0 && int(rank-f.ranks[uint16(c)]) > chain {
						break walk
					}
					f.last3, last2, last = last2, last, m
					m = match{l, d}
					if l == most || l > int(f.own[uint16(c)]) {
						break walk
					}
					at, mask = l-3, math.MaxUint32
					tail = binary.LittleEndian.Uint32(src[i+at:])
					if pause == 0 && f.ranked {
						pause = budget - 1
					}
				}
			}
			d += int(f.links[uint16(c+off)])
		}
		if budget <= 0 || d > reach {
			break
		}
		pause = 0
		// Offsets over d have positions not entered yet.
		was, head := off, 0
		for end := min(m.length-2, d, probed+probes); probed < end; {
			probed++
			h := f.base + i - int(f.heads[hash3(load32(src, i+probed-1)>>8)])
			if h > reach {
				break walk
			}
			if r := int(f.ranks[uint16(i-h)]); r < size {
				off, size, head = probed, r, h
			}
		}
		if off != was {
			budget = math.MaxInt
			from := d
			for d = head + off; d < from; {
				d += int(f.links[uint16(i-d+off)])
			}
		}
	}
	if f.stepped {
		f.last, f.last2 = last, last2
	}
	f.own[uint16(i)] = uint16(m.length)
	return m
}

// remembers tells whether the latest search, at i, kept a match of some length
// at a distance though it was no improvement (lzo1z/SPEC.md, "Remembered
// matches"). It repeats the search, which is seldom needed.
func (f *finder) remembers(i, chain, length, dist int) bool {
	src := f.src
	most := min(len(src)-i, maxMatch)
	if length < 3 || dist == 0 || f.step(length).length > 0 || common(src, i-dist, i, min(most, length+1)) != length {
		return false
	}
	best := 2
	for d := int(f.links[uint16(i)]); d <= dist && chain > 0; chain-- {
		c := i - d
		l := common(src, c, i, most)
		if l > best {
			if l == most || l > int(f.own[uint16(c)]) {
				return false
			}
			best = l
		} else if l == length && l < best && src[c+best-1] == src[i+best-1] && src[c+best] == src[i+best] {
			return d == dist // the nearest wins
		}
		d += int(f.links[uint16(c)])
	}
	return false
}

// common is the length, up to most, of what the strings at a and b share.
func common(src []byte, a, b, most int) int {
	x, y := src[a:a+most], src[b:b+most]
	n := 0
	for ; len(x)-n >= 8 && len(y)-n >= 8; n += 8 {
		if v := binary.LittleEndian.Uint64(x[n:]) ^ binary.LittleEndian.Uint64(y[n:]); v != 0 {
			return n + bits.TrailingZeros64(v)/8
		}
	}
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	return n
}
