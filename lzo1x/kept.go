// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import "math"

// Encoder1Old gives the blocks of an lzop file made with release 1.08 or 2.00 to
// 2.04 of the LZO library at levels 2 to 6, which are LZO1X-1. The zero value is
// ready for the first block.
//
// lzop reads every block into the same buffer, and these releases don't clear
// their table, so a block's output depends on all the blocks before it. Give it
// the blocks in the file's order, from the first, also those that lzop then
// stored uncompressed. The address of src plays no role.
//
// It holds for blocks of less than 2 GiB. It is not safe for concurrent use.
type Encoder1Old struct{ s scanner[stamps14] }

// Compress is CompressLinuxOld for the next block. The spare capacity of dst must
// not overlap src.
func (e *Encoder1Old) Compress(dst, src []byte) []byte { return e.s.compressNext(dst, src) }

// Reset prepares for the first block of another file.
func (e *Encoder1Old) Reset() { *e = Encoder1Old{} }

// Encoder1v15Old is Encoder1Old for LZO1X-1(15), which is lzop's level 1.
type Encoder1v15Old struct{ s scanner[stamps15] }

// Compress is Compress1v15Old for the next block. The spare capacity of dst must
// not overlap src.
func (e *Encoder1v15Old) Compress(dst, src []byte) []byte { return e.s.compressNext(dst, src) }

// Reset prepares for the first block of another file.
func (e *Encoder1v15Old) Reset() { *e = Encoder1v15Old{} }

// compressNext gives all inputs the same stamps, so that those of earlier ones
// count as positions in this one.
func (s *scanner[T]) compressNext(dst, src []byte) []byte {
	s.next, s.most = 1, math.MaxInt32
	if n := len(src); n >= 14 && n < 18 {
		// The one probe, at 4, can't match, but leaves an entry. compress leaves
		// it out, as minding it there slows the loop.
		var longer [18]byte
		copy(longer[:], src)
		s.compress(dst, longer[:])
	}
	return s.compress(dst, src)
}
