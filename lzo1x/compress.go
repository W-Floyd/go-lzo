// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzo1x compresses to the LZO1X format, reproducing byte for byte the
// output of all of LZO 2.10's LZO1X compressors, "999" and the faster "1", and
// of either that Linux has had, and decompresses that format from any
// compressor. SPEC.md, SPEC-1.md, SPEC-LINUX.md and SPEC-LINUX-OLD.md describe
// the compressors, FORMAT.md the format.
package lzo1x

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/lzo999"
)

// Compress appends the compressed form of src to dst and returns the extended
// slice. Level is 1 to 9, as in LZO; 8 is what the library's plain "999" entry
// point uses. Any other level panics. The spare capacity of dst must not
// overlap src. Compress is safe for concurrent use.
//
// It stops soon after ctx is done, and then returns dst as given and the context's
// error.
func Compress(ctx context.Context, dst, src []byte, level int) ([]byte, error) {
	return lzo999.Compress(ctx, dst, src, nil, level, lzo999.LZO1X)
}

// CompressDict is Compress with a preset dictionary, which DecompressDict must be
// given too. Only its last 49151 bytes count. Without one, or with an empty one,
// the output is that of Compress.
//
// Nothing in the output tells that it needs a dictionary, or which: with a wrong
// one it may decompress to wrong bytes without an error. So keep a checksum.
// SPEC-DICT.md describes the compressor.
//
// The library's compress_dict is level 8. dict is only read, and the spare capacity
// of dst must not overlap it either.
func CompressDict(ctx context.Context, dst, src, dict []byte, level int) ([]byte, error) {
	return lzo999.Compress(ctx, dst, src, dict, level, lzo999.LZO1X)
}
