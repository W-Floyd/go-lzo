// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"context"
	"fmt"
	"math/bits"
)

// Build is one of LZO 2.05 to 2.07 whose fast compressors differ from the
// current ones. Zero is none.
type Build int

const (
	Build205AMD64 Build = 1 + iota
	Build205I386
	Build205PPC
	Build206I386
	Build206PPC
	Build207BigEndian
	BuildGeneric // which is not for CompressBuild but an OldPool
)

// CompressBuild is Compress as a build has it, with a table of 1<<size entries.
// It is apart from Compress to keep that fast.
func CompressBuild(ctx context.Context, dst, src []byte, build Build, size, blockSize int, format Format) ([]byte, error) {
	if build < Build205AMD64 || build > Build207BigEndian {
		panic(fmt.Sprintf("lzo: there is no build %d", build))
	}
	w := Writer{Out: dst, Src: src, Y: format == LZO1Y}
	err := ctx.Err()
	for start := 0; err == nil && len(src)-start > blockMargin; err = ctx.Err() {
		n := min(blockSize, len(src)-start)
		if start-w.Done+n < minScan {
			break
		}
		build.block(&w, start, start+n, size)
		start += n
	}
	if err != nil {
		return dst, err
	}
	return w.Finish(), nil
}

func (b Build) block(w *Writer, start, stop, size int) {
	carry := b <= Build205PPC
	swapped := b == Build205PPC || b == Build206PPC || b == Build207BigEndian
	unit := 4 // of the length of a match that reaches the end
	if b == Build205AMD64 || b == Build207BigEndian {
		unit = 8
	}
	var table [1 << 14]uint16
	src := w.Src[:stop]
	end := stop - blockMargin
	pending := start - w.Done
	p, anchor := start+max(1, 5-pending), start
	if carry {
		p += pending >> 5
		anchor -= pending
	}
	for p >= 0 && p < end { // it can overflow
		v := load32(src, p)
		h := v
		if swapped {
			h = bits.ReverseBytes32(v)
		}
		entry := &table[h*0x1824429d>>(32-size)]
		q := start + int(*entry)
		*entry = uint16(p - start)
		if load32(src, q) != v {
			p += 1 + (p-anchor)>>5
			continue
		}
		most := 4 + unit
		most += (max(end-p-most, 0) + unit - 1) / unit * unit
		length := Common(src[q:q+most], src[p:p+most])
		w.Match(p, length, p-q)
		p += length
		anchor = p
	}
}
