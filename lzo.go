// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzo has all compressors of the packages lzo1x, lzo1y, lzo1z and lzorle as
// values of one type, and finds which of them made some data.
package lzo

import (
	"context"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzo1x"
	"github.com/W-Floyd/go-lzo/lzo1y"
	"github.com/W-Floyd/go-lzo/lzo1z"
	"github.com/W-Floyd/go-lzo/lzorle"
)

// Format is what a decompressor needs to know. The values will not change.
type Format int

const (
	LZO1X  Format = 0
	LZO1Y  Format = 1
	LZO1Z  Format = 2
	LZORLE Format = 3 // Linux's lzo-rle
)

func (f Format) String() string {
	switch f {
	case LZO1X:
		return "LZO1X"
	case LZO1Y:
		return "LZO1Y"
	case LZO1Z:
		return "LZO1Z"
	case LZORLE:
		return "LZO-RLE"
	}
	return fmt.Sprintf("Format(%d)", int(f))
}

// Variant is one of the compressors for a format. The values will not change.
type Variant int

const (
	Variant999  Variant = 0 // not for LZORLE
	Variant1    Variant = 1 // not for LZO1Z
	Variant1v11 Variant = 2 // LZO1X-1(11), only for LZO1X, as the next two
	Variant1v12 Variant = 3
	Variant1v15 Variant = 4
)

func (v Variant) String() string {
	switch v {
	case Variant999:
		return "999"
	case Variant1:
		return "1"
	case Variant1v11:
		return "1(11)"
	case Variant1v12:
		return "1(12)"
	case Variant1v15:
		return "1(15)"
	}
	return fmt.Sprintf("Variant(%d)", int(v))
}

// Build is the release and machine, for all variants but 999. The values will not change.
type Build int

const (
	// BuildCurrent is release 2.07 and later, and 2.06 on x86-64. With Variant1v15 it is
	// also "lzo" in Linux since 3.9.
	BuildCurrent Build = 0
	// BuildOld is releases 1.08 and 2.00 to 2.04. With Variant1 it is also "lzo" in Linux
	// up to 3.8.
	BuildOld Build = -1

	// These are as in lzo1x.

	Build205AMD64     = Build(lzo1x.Build205AMD64)
	Build205I386      = Build(lzo1x.Build205I386)
	Build205PPC       = Build(lzo1x.Build205PPC)
	Build206I386      = Build(lzo1x.Build206I386)
	Build206PPC       = Build(lzo1x.Build206PPC)
	Build207BigEndian = Build(lzo1x.Build207BigEndian)
	BuildGeneric      = Build(lzo1x.BuildGeneric)
)

func (b Build) String() string {
	switch b {
	case BuildCurrent:
		return "current"
	case BuildOld:
		return "old"
	case Build205AMD64:
		return "2.05 amd64"
	case Build205I386:
		return "2.05 i386"
	case Build205PPC:
		return "2.05 ppc"
	case Build206I386:
		return "2.06 i386"
	case Build206PPC:
		return "2.06 ppc"
	case Build207BigEndian:
		return "2.07 big-endian"
	case BuildGeneric:
		return "2.05 or 2.06 generic"
	}
	return fmt.Sprintf("Build(%d)", int(b))
}

// Encoder is a compressor with its settings. Those of Encoders and StreamEncoders exist.
// Others may not, and then Compress and Stream panic.
type Encoder struct {
	Format  Format
	Variant Variant
	// Level is 1 to 9 for Variant999, else 0.
	Level int
	// Build is BuildCurrent for Variant999 and LZORLE, whose output never changed.
	Build Build
	// Optimized says that Optimize follows, as at levels 7 to 9 of lzop 1.04. It is for
	// Variant999 of LZO1X and LZO1Y.
	Optimized bool
	// Kept says that the table is not cleared between the blocks of a Stream, as in lzop.
	// It is for LZO1X with Variant1 or Variant1v15, and BuildOld or BuildGeneric.
	Kept bool
}

// String is a description, which may change.
func (e Encoder) String() string {
	s := fmt.Sprintf("%v-%v", e.Format, e.Variant)
	if e.Format == LZORLE && e.Variant == Variant1 {
		s = e.Format.String()
	}
	if e.Level != 0 {
		s += fmt.Sprintf(" level %d", e.Level)
	}
	if e.Build != BuildCurrent {
		s += fmt.Sprintf(", %v", e.Build)
	}
	if e.Optimized {
		s += ", optimized"
	}
	if e.Kept {
		s += ", kept table"
	}
	return s
}

// Compress appends the compressed form of src to dst and returns the extended slice. With
// Kept it is that of a Stream's first block. The spare capacity of dst must not overlap
// src. Compress is safe for concurrent use.
//
// It stops soon after ctx is done, and then returns dst as given and the context's error.
func (e Encoder) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	return e.compressor()(ctx, dst, src)
}

// Decompress is that of the format's package, whose errors it returns. Only Format matters.
func (e Encoder) Decompress(dst, src []byte, limit int) ([]byte, error) {
	switch e.Format {
	case LZO1X:
		return lzo1x.Decompress(dst, src, limit)
	case LZO1Y:
		return lzo1y.Decompress(dst, src, limit)
	case LZO1Z:
		return lzo1z.Decompress(dst, src, limit)
	case LZORLE:
		return lzorle.Decompress(dst, src, limit)
	}
	panic(fmt.Sprintf("lzo: there is no %v", e.Format))
}

type compressFunc = func(ctx context.Context, dst, src []byte) ([]byte, error)

// Stream compresses blocks that one caller compressed in turn. It is not safe for
// concurrent use.
type Stream struct {
	compress compressFunc
}

// Stream returns one that is ready for the first block. Without Kept, it does the same as
// Encoder.Compress for every block.
func (e Encoder) Stream() *Stream { return &Stream{e.compressor()} }

// Compress is Encoder.Compress for the next block. With Kept it needs all of them, also
// those that were then stored uncompressed, and after an error only a new Stream will do,
// from the first block on.
func (s *Stream) Compress(ctx context.Context, dst, src []byte) ([]byte, error) {
	return s.compress(ctx, dst, src)
}

// compressor returns a function that is safe for concurrent use unless e is Kept.
func (e Encoder) compressor() compressFunc {
	if f := e.find(); f != nil {
		return f
	}
	panic(fmt.Sprintf("lzo: there is no encoder %v", e))
}

func (e Encoder) find() compressFunc {
	if e.Variant == Variant999 {
		if e.Level < 1 || e.Level > 9 || e.Build != BuildCurrent || e.Kept {
			return nil
		}
		return e.find999()
	}
	switch {
	case e.Level != 0 || e.Optimized:
	case e.Kept:
		return e.findKept()
	case e.Format == LZO1X:
		return e.find1X()
	case e.Variant != Variant1:
	case e.Format == LZO1Y:
		switch {
		case e.Build == BuildCurrent:
			return lzo1y.Compress1
		case e.Build == BuildOld:
			return lzo1y.Compress1Old
		case e.Build.numbered():
			return lzo1y.Build(e.Build).Compress1
		}
	case e.Format == LZORLE && e.Build == BuildCurrent:
		return lzorle.Compress
	}
	return nil
}

func (b Build) numbered() bool { return b >= Build205AMD64 && b <= BuildGeneric }

func (e Encoder) find999() compressFunc {
	var compress func(ctx context.Context, dst, src []byte, level int) ([]byte, error)
	var optimize func(dst, src []byte, limit int) ([]byte, error)
	switch e.Format {
	case LZO1X:
		compress, optimize = lzo1x.Compress, lzo1x.Optimize
	case LZO1Y:
		compress, optimize = lzo1y.Compress, lzo1y.Optimize
	case LZO1Z:
		compress = lzo1z.Compress
	}
	switch {
	case compress == nil || e.Optimized && optimize == nil:
		return nil
	case e.Optimized:
		return func(ctx context.Context, dst, src []byte) ([]byte, error) {
			packed, err := compress(ctx, nil, src, e.Level)
			if err != nil {
				return dst, err
			}
			dst, err = optimize(dst, packed, len(src))
			if err != nil {
				panic(err) // it is our own output
			}
			return dst, nil
		}
	}
	return func(ctx context.Context, dst, src []byte) ([]byte, error) { return compress(ctx, dst, src, e.Level) }
}

func (e Encoder) findKept() compressFunc {
	e.Kept = false
	switch e {
	case Encoder{Variant: Variant1, Build: BuildOld}:
		return new(lzo1x.Encoder1Old).Compress
	case Encoder{Variant: Variant1v15, Build: BuildOld}:
		return new(lzo1x.Encoder1v15Old).Compress
	case Encoder{Variant: Variant1, Build: BuildGeneric}:
		return new(lzo1x.Encoder1Generic).Compress
	case Encoder{Variant: Variant1v15, Build: BuildGeneric}:
		return new(lzo1x.Encoder1v15Generic).Compress
	}
	return nil
}

func (e Encoder) find1X() compressFunc {
	var current, old compressFunc
	var build func(b lzo1x.Build, ctx context.Context, dst, src []byte) ([]byte, error)
	switch e.Variant {
	case Variant1:
		current, old, build = lzo1x.Compress1, lzo1x.CompressLinuxOld, lzo1x.Build.Compress1
	case Variant1v11:
		current, old, build = lzo1x.Compress1v11, lzo1x.Compress1v11Old, lzo1x.Build.Compress1v11
	case Variant1v12:
		current, old, build = lzo1x.Compress1v12, lzo1x.Compress1v12Old, lzo1x.Build.Compress1v12
	case Variant1v15:
		current, old, build = lzo1x.Compress1v15, lzo1x.Compress1v15Old, lzo1x.Build.Compress1v15
	default:
		return nil
	}
	switch {
	case e.Build == BuildCurrent:
		return current
	case e.Build == BuildOld:
		return old
	case e.Build.numbered():
		return func(ctx context.Context, dst, src []byte) ([]byte, error) {
			return build(lzo1x.Build(e.Build), ctx, dst, src)
		}
	}
	return nil
}
