// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

// Encoder1Old gives the blocks of an lzop file made with release 1.08 or 2.00 to
// 2.04 of the LZO library at levels 2 to 6, which are LZO1X-1. The zero value is
// ready for the first block.
//
// lzop reads every block into the same buffer, and these releases don't clear
// their table, so a block's output depends on all the blocks before it. Give it
// the blocks in the file's order, from the first, also those that lzop then
// stored uncompressed. The address of src plays no role.
//
// After an error, as when ctx is done, the table has part of a block. Then Reset it
// and start from the first block again.
//
// It holds for blocks of less than 2 GiB. It is not safe for concurrent use.
type Encoder1Old struct {
	s stream.Scanner[stream.Old14, stream.Old1X]
}

// Compress is CompressLinuxOld for the next block. The spare capacity of dst must
// not overlap src.
func (e *Encoder1Old) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	return e.s.CompressNext(ctx, dst, src)
}

// Reset prepares for the first block of another file.
func (e *Encoder1Old) Reset() { *e = Encoder1Old{} }

// Encoder1v15Old is Encoder1Old for LZO1X-1(15), which is lzop's level 1.
type Encoder1v15Old struct {
	s stream.Scanner[stream.Old15, stream.Old1X]
}

// Compress is Compress1v15Old for the next block. The spare capacity of dst must
// not overlap src.
func (e *Encoder1v15Old) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	return e.s.CompressNext(ctx, dst, src)
}

// Reset prepares for the first block of another file.
func (e *Encoder1v15Old) Reset() { *e = Encoder1v15Old{} }

// Encoder1Generic is Encoder1Old for releases 2.05 and 2.06 where BuildGeneric
// applies.
type Encoder1Generic struct {
	s stream.Scanner[stream.Old14, stream.Generic1X]
}

// Compress is BuildGeneric.Compress1 for the next block. The spare capacity of dst
// must not overlap src.
func (e *Encoder1Generic) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	return e.s.CompressNext(ctx, dst, src)
}

// Reset prepares for the first block of another file.
func (e *Encoder1Generic) Reset() { *e = Encoder1Generic{} }

// Encoder1v15Generic is Encoder1Generic for LZO1X-1(15), which is lzop's level 1.
type Encoder1v15Generic struct {
	s stream.Scanner[stream.Old15, stream.Generic1X]
}

// Compress is BuildGeneric.Compress1v15 for the next block. The spare capacity of
// dst must not overlap src.
func (e *Encoder1v15Generic) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	return e.s.CompressNext(ctx, dst, src)
}

// Reset prepares for the first block of another file.
func (e *Encoder1v15Generic) Reset() { *e = Encoder1v15Generic{} }
