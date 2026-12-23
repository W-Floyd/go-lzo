// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzo1y compresses to the LZO1Y format, reproducing byte for byte the
// output of both of LZO 2.10's LZO1Y compressors, "999" and the faster "1", and
// decompresses that format from any compressor. SPEC.md and SPEC-1.md describe
// the compressors, FORMAT.md the format.
//
// LZO1X data given to Decompress yields wrong output without an error.
package lzo1y

import (
	"github.com/W-Floyd/go-lzo/internal/lzo999"
	"github.com/W-Floyd/go-lzo/internal/stream"
)

const blockSize = 49152

// Compress appends the compressed form of src to dst and returns the extended
// slice. Level is 1 to 9, as in LZO; 8 is what the library's plain "999" entry
// point uses. Any other level panics. The spare capacity of dst must not
// overlap src. Compress is safe for concurrent use.
func Compress(dst, src []byte, level int) []byte {
	return lzo999.Compress(dst, src, level, lzo999.LZO1Y)
}

// Compress1 is Compress with the output of LZO1Y-1 in the LZO library. The spare
// capacity of dst must not overlap src. It is safe for concurrent use.
//
// This is the output of release 2.07 and later, and of 2.06 on x86-64.
func Compress1(dst, src []byte) []byte {
	return stream.Compress[stream.Table14](dst, src, blockSize, stream.LZO1Y)
}
