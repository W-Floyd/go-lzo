// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

// Optimize appends the block src to dst as lzo1x_optimize rewrites it, and
// returns the extended slice. The result has the same size and expands to the
// same data, but decodes faster. SPEC-OPTIMIZE.md describes it.
//
// lzop 1.04 applies it at its levels 7 to 9, to what Compress gives at the same level.
//
// To match the library use it once, on the compressor's own output: a second
// pass can change the block again.
//
// It refuses what Decompress does with that limit, with the same error, and then
// returns dst as given, for ErrTrailing too. The spare capacity of dst must not
// overlap src. Memory use follows the size of the data. Optimize is safe for
// concurrent use.
//
// It stops soon after ctx is done, and then returns dst as given and the context's
// error. It does not look at ctx while it decodes src, which Decompress does first.
func Optimize(ctx context.Context, dst, src []byte, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return dst, err
	}
	plain, err := Decompress(nil, src, limit)
	if err != nil {
		return dst, err
	}
	return stream.Optimize(ctx, dst, src, plain, stream.LZO1X)
}
