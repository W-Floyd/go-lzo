// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"encoding/binary"
	"math"
	"sync"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

const (
	blockSize = 49152
	maxDist   = 49151
	maxDistNr = 2048
)

// CompressLinux is Compress with the output of LZO1X-1 ("lzo") in Linux 3.9 and
// later. The spare capacity of dst must not overlap src. It is safe for
// concurrent use.
//
// The version number of a vendor's kernel does not settle which of
// CompressLinux and CompressLinuxOld applies, so try both.
func CompressLinux(dst, src []byte) []byte {
	return stream.Compress[stream.Table13](dst, src, blockSize, stream.LZO1X)
}

// CompressLinuxOld is Compress with the output of LZO1X-1 ("lzo") in Linux
// 2.6.23 to 3.8. The spare capacity of dst must not overlap src. It is safe for
// concurrent use.
//
// The version number of a vendor's kernel does not settle which of
// CompressLinux and CompressLinuxOld applies, so try both.
//
// A device's own output can differ on some blocks, because the kernel uses its
// table again without clearing it. This is the output with a cleared table.
//
// It is also the output of LZO1X-1 in the LZO library up to 2.04, which does
// the same; for lzop's blocks there is Encoder1Old.
func CompressLinuxOld(dst, src []byte) []byte {
	return scan[stamps14](dst, src, &scanners14)
}

func scan[T stamps](dst, src []byte, pool *sync.Pool) []byte {
	s, _ := pool.Get().(*scanner[T])
	if s == nil {
		s = newScanner[T](math.MaxInt32)
	}
	dst = s.compress(dst, src)
	pool.Put(s)
	return dst
}

var scanners14, scanners15 sync.Pool

// stamps is a type parameter so that the size is a constant to the compiler.
type stamps interface{ stamps14 | stamps15 }

type (
	stamps14 = [1 << 14]int32
	stamps15 = [1 << 15]int32
)

// scanner holds the table of CompressLinuxOld and the like. Its entries are
// stamps, position less origin, and the stamps of each input follow those of the
// one before, so that what earlier inputs left behind shows as a distance to
// before the start and need not be cleared.
type scanner[T stamps] struct {
	table T
	next  int // the first stamp not used yet
	most  int // the largest stamp
}

func newScanner[T stamps](most int) *scanner[T] { return &scanner[T]{next: 1, most: most} }

func (s *scanner[T]) compress(dst, src []byte) []byte {
	w := stream.Writer{Out: dst, Src: src}
	if len(src) > s.most-s.next {
		s.table = *new(T)
		s.next = 1
	}
	// Not in the loop: the race detector takes it to read the whole table.
	size := uint32(len(s.table))
	origin := -s.next
	end := len(src) - 13
	for p := 4; p < end; {
		if p-origin > s.most {
			// So that stamp 0 stays out of reach.
			origin = s.lower(origin, p-maxDist-1)
		}
		stamp := p - origin
		v := binary.LittleEndian.Uint32(src[p:])
		h := 33 * (v&255 ^ v>>8&255<<5 ^ v>>16&255<<10 ^ v>>24<<16) >> 5 & (size - 1)
		dist, diff := candidate(src, p, stamp-int(s.table[h]), v)
		if poor(dist, diff) {
			h = h&2047 ^ (size/2 + 31)
			dist, diff = candidate(src, p, stamp-int(s.table[h]), v)
		}
		s.table[h] = int32(stamp)
		// With compressNext an earlier input can have left p itself.
		if diff<<8 != 0 || dist == 0 || poor(dist, diff) {
			p++
			continue
		}
		length := 3 + stream.Common(src[p-dist+3:len(src)-dist], src[p+3:])
		w.Match(p, length, dist)
		p += length
	}
	s.next = min(max(end, 0)-origin, s.most)
	return w.Finish()
}

// candidate returns a distance and the bits in which the four bytes there differ
// from v, those at p. If it is out of reach or after p, all do.
func candidate(src []byte, p, dist int, v uint32) (int, uint32) {
	if uint(dist) > uint(min(p, maxDist)) {
		return 0, math.MaxUint32
	}
	return dist, binary.LittleEndian.Uint32(src[p-dist:]) ^ v
}

// poor tells if a candidate is far and differs in the fourth byte.
func poor(dist int, diff uint32) bool { return dist > maxDistNr && diff>>24 != 0 }

// lower moves the origin of the stamps up to a position, dropping the entries
// from before it, and returns that position.
func (s *scanner[T]) lower(origin, to int) int {
	for i := range len(s.table) {
		s.table[i] = int32(max(int(s.table[i])-(to-origin), 0))
	}
	return to
}
