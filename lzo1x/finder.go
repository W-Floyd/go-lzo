// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"encoding/binary"
	"math"
	"math/bits"
)

const (
	hashSize = 1 << 14
	ringSize = 1 << 16 // more than maxDist, and lets uint16 index without checks

	// unsearched stands for the own length of a skipped position: no match is
	// longer.
	unsearched = math.MaxUint16
)

// step is one of the successive best matches of a search.
type step struct{ length, dist int }

// match is the result of a search, zero if nothing was found, with the two
// steps before it: shortening looks no further back.
type match struct {
	step
	last, last2 step
}

func (m match) shortened() match {
	short := m.last.length == m.length-1
	switch {
	case m.length < 4 || m.length > 34 || m.dist <= maxDistNr:
	case m.length <= 9:
		if short && m.last.dist <= maxDistNr {
			return match{step: m.last}
		}
	case m.dist > maxDistMid:
		if m.length == 10 {
			for _, s := range [...]step{m.last, m.last2} {
				if s.length == 8 && s.dist <= maxDistNr {
					return match{step: s}
				}
			}
		}
		if short && m.last.dist <= maxDistMid {
			return match{step: m.last}
		}
	}
	return m
}

// finder holds the search structure. Hash heads are kept as stamps, position
// plus base, and base moves on by the size of each input, so that what earlier
// inputs left behind shows as a distance to before the start and seldom needs
// clearing. 16-bit stamps keep the tables within the processor's fast caches.
// The rings are indexed by position, so that small inputs touch only their
// start.
type finder struct {
	src  []byte
	base int

	heads [hashSize]uint16 // latest stamp by hash
	pairs [1 << 16]uint16  // latest stamp by the first two bytes
	// links holds the distances to the previous position of the same hash, or
	// one that is out of reach if there is none.
	links [ringSize]uint16
	// ranks counts the positions before each one in its chain, modulo 1<<16.
	// Differences tell how many candidates lie between two positions.
	ranks [ringSize]uint16
	own   [ringSize]uint16
}

const (
	lastStamp = math.MaxUint16
	slide     = lastStamp - maxDist
)

func newFinder() *finder { return &finder{base: 1} }

func (f *finder) begin(src []byte) {
	f.src = src
	if f.base+len(src) > lastStamp+1 {
		clear(f.heads[:])
		clear(f.pairs[:])
		f.base = 1
	}
}

func (f *finder) end() {
	f.base += len(f.src)
	f.src = nil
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

func hash3(b0, b1, b2 byte) uint32 {
	h := uint32(b0)<<10 ^ uint32(b1)<<5 ^ uint32(b2)
	return h * 40799 >> 5 & (hashSize - 1)
}

// enter adds position i, with at least 3 bytes left, and returns the distances
// to the previous ones of the same hash and of the same two bytes, which are
// out of reach if there is none.
func (f *finder) enter(i int) (link, pair uint16) {
	s := f.src[i : i+3 : i+3]
	stamp := f.stamp(i)
	h := &f.heads[hash3(s[0], s[1], s[2])]
	two := &f.pairs[uint16(s[0])|uint16(s[1])<<8]
	link, pair = stamp-*h, stamp-*two
	*h, *two = stamp, stamp
	// Without a link the rank read is of no use, but does no harm: no candidate
	// is before this one.
	f.ranks[uint16(i)] = f.ranks[uint16(i)-link] + 1
	f.links[uint16(i)] = link
	return link, pair
}

// skip enters the positions from i up to end without searching them.
func (f *finder) skip(i, end int) {
	end = min(end, len(f.src)-2)
	for ; i < end; i++ {
		f.enter(i)
		f.own[uint16(i)] = unsearched
	}
}

const (
	patience = 8  // candidates to try before looking for a shorter chain
	probes   = 32 // chains to look at after each better match
)

// search enters position i and looks for a match there among at most chain
// candidates.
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
		stamp := f.stamp(i) // first, as it may change the heads
		if d := int(stamp - f.pairs[binary.LittleEndian.Uint16(src[i:])]); d <= reach {
			m.step = step{2, d}
		}
		return m
	}
	link, pair := f.enter(i)
	if int(pair) > reach {
		f.own[uint16(i)] = 1
		return m
	}
	m.step = step{2, int(pair)}
	most := min(left, maxMatch)

	d, rank := int(link), f.ranks[uint16(i)]
	off, size, probed := 0, min(int(rank), chain), 0
	budget := chain
	pause := max(budget-patience, 0) // the budget at which to look for another chain
	// A candidate must agree in the 4 bytes up to the one that makes it longer
	// than the best; at first those are only 3.
	at, mask := 0, uint32(1<<24-1)
	tail := uint32(src[i]) | uint32(src[i+1])<<8 | uint32(src[i+2])<<16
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
					m.last2, m.last = m.last, m.step
					m.step = step{l, d}
					if l == most || l > int(f.own[uint16(c)]) {
						break walk
					}
					at, mask = l-3, math.MaxUint32
					tail = binary.LittleEndian.Uint32(src[i+at:])
					if pause == 0 {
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
			s := src[i+probed:][:3]
			h := f.base + i - int(f.heads[hash3(s[0], s[1], s[2])])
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
	f.own[uint16(i)] = uint16(m.length)
	return m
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
