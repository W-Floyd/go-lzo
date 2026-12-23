// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"encoding/binary"
	"math/bits"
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
// LZO1X-1 compressors are the same with other tables.
func Compress[T table](dst, src []byte, blockSize int, rle bool) []byte {
	w := Writer{Out: dst, Src: src}
	for start := 0; len(src)-start > blockMargin; {
		n := min(blockSize, len(src)-start)
		if start-w.Done+n < minScan {
			break
		}
		block[T](&w, start, start+n, rle)
		start += n
	}
	return w.Finish()
}

// block writes the matches of Src[start:stop], and the zero runs for LZO-RLE.
func block[T table](w *Writer, start, stop int, rle bool) {
	var table T
	shift := 33 - bits.Len(uint(len(table)))
	src := w.Src[:stop]
	end := stop - blockMargin
	anchor := start
	p := start + max(1, 5-(start-w.Done))
	for p < end {
		v := binary.LittleEndian.Uint32(src[p:])
		var length int
		if rle && v == 0 {
			length = countZeros(src[p : p+max(minMatch, min(maxZeros, end-p))])
			w.Zeros(p, length)
		} else {
			entry := &table[v*0x1824429d>>shift]
			q := start + int(*entry)
			*entry = uint16(p - start)
			if binary.LittleEndian.Uint32(src[q:]) != v {
				p += 1 + (p-anchor)/32
				continue
			}
			most := 12 + (max(end-p-12, 0)+7)/8*8
			length = Common(src[q:q+most], src[p:p+most])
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
