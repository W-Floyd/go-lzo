// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzorle compresses to LZO-RLE, the Linux kernel's variant of LZO1X,
// reproducing byte for byte the output of Linux 5.8 to 7.4, and of the stable
// releases from 5.4.47, 5.6.19 and 5.7.3, and decompresses that format from any
// compressor. SPEC.md describes the one, FORMAT.md the other.
package lzorle

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

const blockSize = 49151

// Compress appends the compressed form of src to dst and returns the extended
// slice. The spare capacity of dst must not overlap src. Compress is safe for
// concurrent use.
//
// It stops soon after ctx is done, and then returns dst as given and the context's
// error.
func Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	out, err := stream.Compress[stream.Table13](ctx, append(dst, 17, 1), src, blockSize, stream.LZORLE)
	if err != nil {
		return dst, err
	}
	return out, nil
}
