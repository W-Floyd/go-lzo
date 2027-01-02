// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"context"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

// Build is one of the releases 2.05 to 2.07 of the LZO library on a machine where
// LZO1X-1 and its variants give other output than Compress1 and the like, which
// are for all others from 2.06 on. Its methods are those functions with its
// output, and panic if there is no such build, as for the zero value.
//
// SPEC-1.md has the table of releases and machines.
type Build int

const (
	// Build205AMD64 is release 2.05 on x86-64. It differs only for inputs of more
	// than 49152 bytes.
	Build205AMD64 = Build(stream.Build205AMD64)

	// Build205I386 is release 2.05 on 32-bit x86 and little-endian PowerPC. Up to
	// 49152 bytes it is the same as Build206I386.
	Build205I386 = Build(stream.Build205I386)

	// Build205PPC is release 2.05 on big-endian PowerPC. Up to 49152 bytes it is
	// the same as Build206PPC.
	Build205PPC = Build(stream.Build205PPC)

	// Build206I386 is release 2.06 on 32-bit x86 and little-endian PowerPC. It
	// differs only where a match reaches the end of the input or of a block of 49152
	// bytes.
	Build206I386 = Build(stream.Build206I386)

	// Build206PPC is release 2.06 on big-endian PowerPC.
	Build206PPC = Build(stream.Build206PPC)

	// Build207BigEndian is release 2.07 on big-endian machines, except PowerPC if
	// built with GCC, which has the output of Compress1 and the like.
	Build207BigEndian = Build(stream.Build207BigEndian)

	// BuildGeneric is releases 2.05 and 2.06 on all other machines, ARM and MIPS
	// among them, and on any if built not to use unaligned access.
	//
	// A caller's later blocks can differ, because these use their table again
	// without clearing it. This is the output with a cleared table; for lzop's blocks
	// there are Encoder1Generic and Encoder1v15Generic.
	BuildGeneric = Build(stream.BuildGeneric)
)

var (
	generic11 stream.OldPool[stream.Old11, stream.Generic1X]
	generic12 stream.OldPool[stream.Old12, stream.Generic1X]
	generic14 stream.OldPool[stream.Old14, stream.Generic1X]
	generic15 stream.OldPool[stream.Old15, stream.Generic1X]
)

// Compress1 is the package's Compress1 with the output of a build.
func (b Build) Compress1(ctx context.Context, dst, src []byte) ([]byte, error) {
	if b == BuildGeneric {
		return generic14.Compress(ctx, dst, src)
	}
	return b.compress(ctx, dst, src, 14)
}

// Compress1v11 is the package's Compress1v11 with the output of a build.
func (b Build) Compress1v11(ctx context.Context, dst, src []byte) ([]byte, error) {
	if b == BuildGeneric {
		return generic11.Compress(ctx, dst, src)
	}
	return b.compress(ctx, dst, src, 11)
}

// Compress1v12 is the package's Compress1v12 with the output of a build.
func (b Build) Compress1v12(ctx context.Context, dst, src []byte) ([]byte, error) {
	if b == BuildGeneric {
		return generic12.Compress(ctx, dst, src)
	}
	return b.compress(ctx, dst, src, 12)
}

// Compress1v15 is the package's Compress1v15 with the output of a build.
func (b Build) Compress1v15(ctx context.Context, dst, src []byte) ([]byte, error) {
	if b == BuildGeneric {
		return generic15.Compress(ctx, dst, src)
	}
	return b.compress(ctx, dst, src, 13)
}

func (b Build) compress(ctx context.Context, dst, src []byte, size int) ([]byte, error) {
	return stream.CompressBuild(ctx, dst, src, stream.Build(b), size, blockSize, stream.LZO1X)
}
