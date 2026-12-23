// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzo1x compresses to the LZO1X format, reproducing byte for byte the
// output of all of LZO 2.10's LZO1X compressors, "999" and the faster "1", and
// of either that Linux has had, and decompresses that format from any
// compressor. SPEC.md, SPEC-1.md, SPEC-LINUX.md and SPEC-LINUX-OLD.md describe
// the compressors, FORMAT.md the format.
package lzo1x

import "github.com/W-Floyd/go-lzo/internal/lzo999"

// Compress appends the compressed form of src to dst and returns the extended
// slice. Level is 1 to 9, as in LZO; 8 is what the library's plain "999" entry
// point uses. Any other level panics. The spare capacity of dst must not
// overlap src. Compress is safe for concurrent use.
func Compress(dst, src []byte, level int) []byte {
	return lzo999.Compress(dst, src, level, lzo999.LZO1X)
}
