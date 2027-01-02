// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

const blockSize = 49152

// CompressLinux is Compress with the output of LZO1X-1 ("lzo") in Linux 3.9 to
// 7.4, and in the stable releases from 2.6.32.64, 3.2.61 and 3.4.95. The spare
// capacity of dst must not overlap src. It is safe for concurrent use.
//
// The version number of a vendor's kernel does not settle which of
// CompressLinux and CompressLinuxOld applies, so try both.
func CompressLinux(ctx context.Context, dst, src []byte) ([]byte, error) {
	return stream.Compress[stream.Table13](ctx, dst, src, blockSize, stream.LZO1X)
}

// CompressLinuxOld is Compress with the output of LZO1X-1 ("lzo") in Linux
// 2.6.23 to 3.8. The spare capacity of dst must not overlap src. It is safe for
// concurrent use.
//
// The version number of a vendor's kernel does not settle which of
// CompressLinux and CompressLinuxOld applies, so try both.
//
// A device's own output can differ on some blocks, because the kernel uses its
// table again without clearing it. This is the output with a cleared table.
//
// It is also the output of LZO1X-1 in the LZO library up to 2.04, which does
// the same; for lzop's blocks there is Encoder1Old.
func CompressLinuxOld(ctx context.Context, dst, src []byte) ([]byte, error) {
	return old14.Compress(ctx, dst, src)
}

var (
	old11 stream.OldPool[stream.Old11, stream.Old1X]
	old12 stream.OldPool[stream.Old12, stream.Old1X]
	old14 stream.OldPool[stream.Old14, stream.Old1X]
	old15 stream.OldPool[stream.Old15, stream.Old1X]
)
