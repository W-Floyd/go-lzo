// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

// Compress1 is Compress with the output of LZO1X-1 in the LZO library and
// miniLZO. The spare capacity of dst must not overlap src. It is safe for
// concurrent use.
//
// This is the output of release 2.07 and later, and of 2.06 on x86-64.
func Compress1(ctx context.Context, dst, src []byte) ([]byte, error) {
	return stream.Compress[stream.Table14](ctx, dst, src, blockSize, stream.LZO1X)
}

// Compress1v11 is Compress1 for LZO1X-1(11), which has a smaller table.
//
// This is the output of release 2.07 and later, and of 2.06 on x86-64.
func Compress1v11(ctx context.Context, dst, src []byte) ([]byte, error) {
	return stream.Compress[stream.Table11](ctx, dst, src, blockSize, stream.LZO1X)
}

// Compress1v12 is Compress1 for LZO1X-1(12), which has a smaller table.
//
// This is the output of release 2.07 and later, and of 2.06 on x86-64.
func Compress1v12(ctx context.Context, dst, src []byte) ([]byte, error) {
	return stream.Compress[stream.Table12](ctx, dst, src, blockSize, stream.LZO1X)
}

// Compress1v15 is Compress1 for LZO1X-1(15). It is the same as CompressLinux.
//
// This is the output of release 2.07 and later, and of 2.06 on x86-64.
func Compress1v15(ctx context.Context, dst, src []byte) ([]byte, error) {
	return CompressLinux(ctx, dst, src)
}

// Compress1v11Old is Compress1v11 with the output of releases 1.08 and 2.00 to
// 2.04. For LZO1X-1 of the same releases there is CompressLinuxOld.
//
// A caller's later blocks can differ, because these releases use their table
// again without clearing it. This is the output with a cleared table.
func Compress1v11Old(ctx context.Context, dst, src []byte) ([]byte, error) {
	return old11.Compress(ctx, dst, src)
}

// Compress1v12Old is Compress1v11Old for LZO1X-1(12), whose later blocks can
// differ as well.
func Compress1v12Old(ctx context.Context, dst, src []byte) ([]byte, error) {
	return old12.Compress(ctx, dst, src)
}

// Compress1v15Old is Compress1v15 with the output of releases 1.08 and 2.00 to
// 2.04. For LZO1X-1 of the same releases there is CompressLinuxOld.
//
// A caller's later blocks can differ, because these releases use their table
// again without clearing it. This is the output with a cleared table; for lzop's
// blocks there is Encoder1v15Old.
func Compress1v15Old(ctx context.Context, dst, src []byte) ([]byte, error) {
	return old15.Compress(ctx, dst, src)
}
