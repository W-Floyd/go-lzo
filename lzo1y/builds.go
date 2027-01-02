// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

// Build is one of the releases 2.05 to 2.07 of the LZO library on a machine where
// LZO1Y-1 gives other output than Compress1, which is for all others from 2.06
// on. The method panics if there is no such build, as for the zero value.
//
// lzo1x.Build says more of each, which holds here too.
type Build int

const (
	Build205AMD64     = Build(stream.Build205AMD64)     // 2.05 on x86-64
	Build205I386      = Build(stream.Build205I386)      // 2.05 on 32-bit x86 and little-endian PowerPC
	Build205PPC       = Build(stream.Build205PPC)       // 2.05 on big-endian PowerPC
	Build206I386      = Build(stream.Build206I386)      // 2.06 on 32-bit x86 and little-endian PowerPC
	Build206PPC       = Build(stream.Build206PPC)       // 2.06 on big-endian PowerPC
	Build207BigEndian = Build(stream.Build207BigEndian) // 2.07 on big-endian machines, except PowerPC with GCC
	BuildGeneric      = Build(stream.BuildGeneric)      // 2.05 and 2.06 on all others, with a cleared table
)

var generic14 stream.OldPool[stream.Old14, stream.Generic1Y]

// Compress1 is the package's Compress1 with the output of a build.
func (b Build) Compress1(ctx context.Context, dst, src []byte) ([]byte, error) {
	if b == BuildGeneric {
		return generic14.Compress(ctx, dst, src)
	}
	return stream.CompressBuild(ctx, dst, src, stream.Build(b), 14, blockSize, stream.LZO1Y)
}
