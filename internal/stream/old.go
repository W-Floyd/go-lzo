// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"context"
	"math"
	"sync"
)

const (
	maxDist = 49151

	pollEvery = 1 << 16 // bytes of input between looks at the context
)

// OldTable is what the table of a Scanner may be. As a type parameter its size
// is a constant to the compiler.
type OldTable interface{ Old11 | Old12 | Old14 | Old15 }

type (
	Old11 = [1 << 11]int32
	Old12 = [1 << 12]int32
	Old14 = [1 << 14]int32
	Old15 = [1 << 15]int32
)

// OldKind is a type parameter for the same reason.
type OldKind interface {
	Old1X | Old1Y | Generic1X | Generic1Y
}

type (
	Old1X     = [0]byte
	Old1Y     = [1]byte
	Generic1X = [2]byte
	Generic1Y = [3]byte
)

// OldPool is the kernel's compressor before 3.9 and the library's up to 2.04, or
// the generic one of 2.05 and 2.06, with a cleared table for each input.
type OldPool[T OldTable, K OldKind] struct{ scanners sync.Pool }

func (o *OldPool[T, K]) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	s, _ := o.scanners.Get().(*Scanner[T, K])
	if s == nil {
		s = NewScanner[T, K](math.MaxInt32)
	}
	dst, err := s.Compress(ctx, dst, src)
	o.scanners.Put(s)
	return dst, err
}

// Scanner holds the table. Its entries are stamps, position less origin, and the
// stamps of each input follow those of the one before, so that what earlier
// inputs left behind shows as a distance to before the start and need not be
// cleared.
type Scanner[T OldTable, K OldKind] struct {
	table T
	next  int // the first stamp not used yet
	most  int // the largest stamp
}

func NewScanner[T OldTable, K OldKind](most int) *Scanner[T, K] {
	return &Scanner[T, K]{next: 1, most: most}
}

// CompressNext gives all inputs the same stamps, so that those of earlier ones
// count as positions in this one. It is for Old1X and Generic1X. After an error
// the table has part of an input.
func (s *Scanner[T, K]) CompressNext(ctx context.Context, dst, src []byte) ([]byte, error) {
	s.next, s.most = 1, math.MaxInt32
	if n := len(src); len(*new(K)) == len(Old1X{}) && n >= 14 && n < 18 {
		// The one probe, at 4, can't match, but leaves an entry. Compress leaves
		// it out, as minding it there slows the loop.
		var longer [18]byte
		copy(longer[:], src)
		if _, err := s.Compress(ctx, dst, longer[:]); err != nil {
			return dst, err
		}
	}
	return s.Compress(ctx, dst, src)
}

// Compress clears the table, in effect.
func (s *Scanner[T, K]) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	err := ctx.Err()
	if err != nil {
		return dst, err
	}
	y, generic := len(*new(K))&1 != 0, len(*new(K))&2 != 0
	margin, near := 13, maxDistNr
	if y {
		margin, near = 19, maxDistNrY
	}
	if generic {
		margin = blockMargin
	}
	w := Writer{Out: dst, Src: src, Y: y}
	if len(src) > s.most-s.next {
		s.table = *new(T)
		s.next = 1
	}
	// Not in the loop: the race detector takes it to read the whole table.
	size := uint32(len(s.table))
	origin := -s.next
	end := len(src) - margin
	if generic && len(src) < minScan {
		end = 0
	}
	anchor := 0
	limit := min(pollEvery, s.most+origin) // one check in the loop for two things
	for p := 4; p < end; {
		if p > limit {
			if err = ctx.Err(); err != nil {
				break
			}
			if p-origin > s.most {
				// So that stamp 0 stays out of reach.
				origin = s.lower(origin, p-maxDist-1)
			}
			limit = p + min(pollEvery, s.most+origin-p, end-p)
		}
		stamp := p - origin
		v := load32(src, p)
		h := entry(v, size)
		dist, diff := candidate(src, p, stamp-int(s.table[h]), v)
		if poor(dist, diff, near) {
			h = second(h, size)
			dist, diff = candidate(src, p, stamp-int(s.table[h]), v)
		}
		s.table[h] = int32(stamp)
		// With CompressNext an earlier input can have left p itself.
		if diff<<8 != 0 || dist == 0 || poor(dist, diff, near) || generic && diff != 0 {
			if generic {
				p += min((p-anchor)>>5, end-p) // which can't overflow
			}
			p++
			continue
		}
		length := 3 + Common(src[p-dist+3:len(src)-dist], src[p+3:])
		if generic {
			length = min(length, max(5, end-p))
		}
		w.Match(p, length, dist)
		p += length
		anchor = p
	}
	s.next = min(max(end, 0)-origin, s.most)
	if err != nil {
		return dst, err
	}
	return w.Finish(), nil
}

// entry is where to look first for the bytes v, in a table of a size. It must
// stay small enough to be inlined.
func entry(v, size uint32) uint32 {
	if size > 1<<12 {
		v = v&255 ^ v>>8&255<<5 ^ v>>16&255<<10 ^ v>>24<<16
	} else {
		more := size >> 12
		v = v&255 ^ v>>8&255<<(3+more) ^ v>>16&255<<(8+more)
	}
	return 33 * v >> 5 & (size - 1)
}

// second is where to look instead of h if that has a poor candidate.
func second(h, size uint32) uint32 {
	if size <= 1<<12 {
		return size - 1 - h
	}
	return h&2047 ^ (size/2 + 31)
}

// candidate returns a distance and the bits in which the four bytes there differ
// from v, those at p. If it is out of reach or after p, all do.
func candidate(src []byte, p, dist int, v uint32) (int, uint32) {
	if uint(dist) > uint(min(p, maxDist)) {
		return 0, math.MaxUint32
	}
	return dist, load32(src, p-dist) ^ v
}

// poor tells if a candidate is not near and differs in the fourth byte.
func poor(dist int, diff uint32, near int) bool { return dist > near && diff>>24 != 0 }

// lower moves the origin of the stamps up to a position, dropping the entries
// from before it, and returns that position.
func (s *Scanner[T, K]) lower(origin, to int) int {
	for i := range len(s.table) {
		s.table[i] = int32(max(int(s.table[i])-(to-origin), 0))
	}
	return to
}
