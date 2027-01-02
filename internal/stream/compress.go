// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"context"
	"encoding/binary"
	"math"
	"math/bits"
	"sync"
)

const (
	blockMargin = 20
	minScan     = 32
	maxZeros    = 2051
)

// table is what a hash table may be, offsets from the start of a block. As a type
// parameter its size is a constant to the compiler.
type table interface {
	Table11 | Table12 | Table13 | Table14
}

type (
	Table11 = [1 << 11]uint16
	Table12 = [1 << 12]uint16
	Table13 = [1 << 13]uint16
	Table14 = [1 << 14]uint16
)

// Compress is the kernel's compressor since 3.9, without a header: plain
// LZO1X-1, or LZO-RLE, which also has a different block size. The library's
// LZO1X-1 compressors are the same with other tables, and LZO1Y-1 writes the
// matches of LZO1X-1 in its own way. There is none for LZO1Z.
//
// If ctx is done, it returns dst as given and the context's error.
func Compress[T table](ctx context.Context, dst, src []byte, blockSize int, format Format) ([]byte, error) {
	w := Writer{Out: dst, Src: src, Y: format == LZO1Y}
	pool := &pools[bits.Len(uint(len(*new(T))))-12]
	s, _ := pool.Get().(*stamps[T])
	if s == nil {
		s = new(stamps[T])
	}
	err := ctx.Err()
	for start := 0; err == nil && len(src)-start > blockMargin; err = ctx.Err() {
		n := min(blockSize, len(src)-start)
		if start-w.Done+n < minScan {
			break
		}
		s.block(&w, start, start+n, format == LZORLE)
		start += n
	}
	pool.Put(s)
	if err != nil {
		return dst, err
	}
	return w.Finish(), nil
}

// stamps is a table whose entries are offsets plus base, or if they are below
// base, those of earlier blocks, which count as offset 0. So a large one seldom
// needs clearing, which for small blocks would take long.
type stamps[T table] struct {
	table T
	base  int
}

var pools [4]sync.Pool // by table size

// block writes the matches of Src[start:stop], and the zero runs for LZO-RLE.
func (s *stamps[T]) block(w *Writer, start, stop int, rle bool) {
	if len(s.table) < 1<<13 || s.base+stop-start > math.MaxUint16 {
		s.table = *new(T)
		s.base = 0
	}
	base := s.base
	s.base += stop - start
	shift := 33 - bits.Len(uint(len(s.table)))
	src := w.Src[:stop]
	end := len(src) - blockMargin
	anchor := start
	p := start + max(1, 5-(start-w.Done))
	for p >= 0 && p < end {
		v := load32(src, p)
		var length int
		if rle && v == 0 {
			length = countZeros(src[p : p+max(minMatch, min(maxZeros, end-p))])
			w.Zeros(p, length)
		} else {
			entry := &s.table[v*0x1824429d>>shift]
			offset := int(*entry) - base
			if base > 0 { // which is not so for the largest blocks
				offset &^= offset >> (bits.UintSize - 1)
			}
			q := start + offset
			*entry = uint16(p - start + base)
			if q >= end || load32(src, q) != v {
				p += 1 + (p-anchor)>>5
				continue
			}
			if x := load64(src, p+4) ^ load64(src, q+4); x != 0 {
				length = 4 + bits.TrailingZeros64(x)>>3
			} else {
				most := 12 + (max(end-p-12, 0)+7)>>3<<3
				length = 12 + Common(src[q+12:q+most], src[p+12:p+most])
			}
			dist := p - q
			// lzorle/FORMAT.md, "What is lost": these could read as a zero run.
			if rle && length > 260 && length <= 264 && dist >= 2*maxDistMid && dist&63 == 63 {
				length = 260
			}
			w.Match(p, length, dist)
		}
		p += length
		anchor = p
	}
}

// countZeros counts the zero bytes that b starts with.
func countZeros(b []byte) int {
	n := 0
	for ; len(b)-n >= 8; n += 8 {
		if v := binary.LittleEndian.Uint64(b[n:]); v != 0 {
			return n + bits.TrailingZeros64(v)/8
		}
	}
	for n < len(b) && b[n] == 0 {
		n++
	}
	return n
}
