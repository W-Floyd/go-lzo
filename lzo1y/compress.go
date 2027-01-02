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
	"context"

	"github.com/W-Floyd/go-lzo/internal/lzo999"
	"github.com/W-Floyd/go-lzo/internal/stream"
)

const blockSize = 49152

// Compress appends the compressed form of src to dst and returns the extended
// slice. Level is 1 to 9, as in LZO; 8 is what the library's plain "999" entry
// point uses. Any other level panics. The spare capacity of dst must not
// overlap src. Compress is safe for concurrent use.
//
// It stops soon after ctx is done, and then returns dst as given and the context's
// error.
func Compress(ctx context.Context, dst, src []byte, level int) ([]byte, error) {
	return lzo999.Compress(ctx, dst, src, nil, level, lzo999.LZO1Y)
}

// CompressDict is Compress with a preset dictionary, which DecompressDict must be
// given too. Only its last 49151 bytes count. Without one, or with an empty one,
// the output is that of Compress.
//
// Nothing in the output tells that it needs a dictionary, or which: with a wrong
// one it may decompress to wrong bytes without an error. So keep a checksum.
// SPEC-DICT.md in lzo1x describes the compressor.
//
// The library's compress_dict is level 8. dict is only read, and the spare capacity
// of dst must not overlap it either.
func CompressDict(ctx context.Context, dst, src, dict []byte, level int) ([]byte, error) {
	return lzo999.Compress(ctx, dst, src, dict, level, lzo999.LZO1Y)
}

// Compress1 is Compress with the output of LZO1Y-1 in the LZO library. The spare
// capacity of dst must not overlap src. It is safe for concurrent use.
//
// This is the output of release 2.07 and later, and of 2.06 on x86-64.
func Compress1(ctx context.Context, dst, src []byte) ([]byte, error) {
	return stream.Compress[stream.Table14](ctx, dst, src, blockSize, stream.LZO1Y)
}

// Compress1Old is Compress1 with the output of releases 1.08 and 2.00 to 2.04.
//
// A caller's later blocks can differ, because these releases use their table
// again without clearing it. This is the output with a cleared table.
func Compress1Old(ctx context.Context, dst, src []byte) ([]byte, error) {
	return old14.Compress(ctx, dst, src)
}

var old14 stream.OldPool[stream.Old14, stream.Old1Y]
