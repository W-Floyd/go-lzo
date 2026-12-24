// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"

	anchore "github.com/anchore/go-lzo"
	buengese "github.com/buengese/go-lzo"
	gocomp "github.com/go-compressions/lzo"
	rasky "github.com/rasky/go-lzo"
	xcomsave "github.com/scottvail/go-xcomsave/lzo"
	woozymasta "github.com/woozymasta/lzo"

	"github.com/W-Floyd/go-lzo/lzo1x"
	"github.com/W-Floyd/go-lzo/lzo1y"
	"github.com/W-Floyd/go-lzo/lzo1z"
	"github.com/W-Floyd/go-lzo/lzorle"
)

// compressor.f may use dst, which has room for any output, or allocate as the
// package's API demands.
type compressor struct {
	name string
	f    func(dst, src []byte) []byte
}

// decompressor.f gets a dst of the output's size.
type decompressor struct {
	name string
	f    func(dst, src []byte) ([]byte, error)
}

func ours(level int) func(dst, src []byte) []byte {
	return func(dst, src []byte) []byte { return lzo1x.Compress(dst[:0], src, level) }
}

func raskyLevel(level int) func(dst, src []byte) []byte {
	return func(_, src []byte) []byte { return rasky.Compress1X999Level(src, level) }
}

func woozymastaLevel(level int) func(dst, src []byte) []byte {
	var e woozymasta.Encoder
	return func(dst, src []byte) []byte {
		out, err := e.CompressInto(src, dst, &woozymasta.CompressOptions{Level: level})
		if err != nil {
			panic(err)
		}
		return out
	}
}

var compressors = []compressor{
	{"ours 999/1", ours(1)},
	{"ours 999/8", ours(8)},
	{"ours 1", func(dst, src []byte) []byte { return lzo1x.Compress1(dst[:0], src) }},
	{"ours 1(11)", func(dst, src []byte) []byte { return lzo1x.Compress1v11(dst[:0], src) }},
	{"ours 1(12)", func(dst, src []byte) []byte { return lzo1x.Compress1v12(dst[:0], src) }},
	{"ours 1(15)", func(dst, src []byte) []byte { return lzo1x.Compress1v15(dst[:0], src) }},
	{"ours Linux", func(dst, src []byte) []byte { return lzo1x.CompressLinux(dst[:0], src) }},
	{"ours LinuxOld", func(dst, src []byte) []byte { return lzo1x.CompressLinuxOld(dst[:0], src) }},
	{"ours 1(11)Old", func(dst, src []byte) []byte { return lzo1x.Compress1v11Old(dst[:0], src) }},
	{"ours 1(12)Old", func(dst, src []byte) []byte { return lzo1x.Compress1v12Old(dst[:0], src) }},
	{"ours 1(15)Old", func(dst, src []byte) []byte { return lzo1x.Compress1v15Old(dst[:0], src) }},
	{"rasky 1", func(_, src []byte) []byte { return rasky.Compress1X(src) }},
	{"rasky 999/1", raskyLevel(1)},
	{"rasky 999/8", raskyLevel(8)},
	{"woozymasta 1", woozymastaLevel(1)},
	{"woozymasta 8", woozymastaLevel(8)},
	{"go-compressions", func(dst, src []byte) []byte { return gocomp.Compress(dst[:0], src) }},
	{"buengese", func(dst, src []byte) []byte { return buengese.Compress(dst[:0], src) }},
	{"xcomsave", func(_, src []byte) []byte { return xcomsave.Compress(src) }},
	{"liblzo2 1", liblzo2(0)},
	{"liblzo2 1(15)", liblzo2(15)},
	{"liblzo2 999/1", liblzo2(-1)},
	{"liblzo2 999/8", liblzo2(-8)},
}

var references = []compressor{
	{"1", liblzo2(0)},
	{"1(11)", liblzo2(11)},
	{"1(12)", liblzo2(12)},
	{"1(15)", liblzo2(15)},
	{"999/1", liblzo2(-1)},
	{"999/8", liblzo2(-8)},
	{"999/9", liblzo2(-9)},
}

func filled(dst []byte, n int, err error) ([]byte, error) { return dst[:max(0, min(n, len(dst)))], err }

var decompressors = []decompressor{
	{"ours", func(dst, src []byte) ([]byte, error) { return lzo1x.Decompress(dst[:0], src, len(dst)) }},
	{"go-compressions", func(dst, src []byte) ([]byte, error) {
		n, err := gocomp.DecodeBlock(dst, src)
		return filled(dst, n, err)
	}},
	{"buengese", buengese.Decompress},
	{"woozymasta", func(dst, src []byte) ([]byte, error) { return woozymasta.DecompressInto(src, dst) }},
	{"anchore", func(dst, src []byte) ([]byte, error) {
		n, err := anchore.Decompress(src, dst)
		return filled(dst, n, err)
	}},
	{"rasky", func(dst, src []byte) ([]byte, error) {
		return rasky.Decompress1X(bytes.NewReader(src), len(src), len(dst))
	}},
	// Refuses a stream whose output is smaller than dst.
	{"xcomsave", func(dst, src []byte) ([]byte, error) { return xcomsave.Decompress(src, len(dst)) }},
	{"liblzo2", liblzo2Decompress},
}

// format is one of the others, with what we have for it and what liblzo2 has, if
// anything, under the same names.
type format struct {
	name          string
	ours, theirs  []compressor
	decompressors []decompressor // ours first
}

func formats() []format {
	into := func(f func(dst, src []byte, limit int) ([]byte, error)) func(dst, src []byte) ([]byte, error) {
		return func(dst, src []byte) ([]byte, error) { return f(dst[:0], src, len(dst)) }
	}
	rle := format{name: "LZO-RLE",
		ours:          []compressor{{"rle", func(dst, src []byte) []byte { return lzorle.Compress(dst[:0], src) }}},
		decompressors: []decompressor{{"ours", into(lzorle.Decompress)}}}
	y := format{name: "LZO1Y",
		ours:          []compressor{{"1", func(dst, src []byte) []byte { return lzo1y.Compress1(dst[:0], src) }}},
		theirs:        []compressor{{"1", liblzo2Other('y', 0)}},
		decompressors: []decompressor{{"ours", into(lzo1y.Decompress)}, {"liblzo2", liblzo2DecompressOther('y')}}}
	z := format{name: "LZO1Z",
		decompressors: []decompressor{{"ours", into(lzo1z.Decompress)}, {"liblzo2", liblzo2DecompressOther('z')}}}
	for level := 1; level <= 9; level++ {
		name := fmt.Sprintf("999/%d", level)
		y.ours = append(y.ours, compressor{name, func(dst, src []byte) []byte { return lzo1y.Compress(dst[:0], src, level) }})
		z.ours = append(z.ours, compressor{name, func(dst, src []byte) []byte { return lzo1z.Compress(dst[:0], src, level) }})
		y.theirs = append(y.theirs, compressor{name, liblzo2Other('y', level)})
		z.theirs = append(z.theirs, compressor{name, liblzo2Other('z', level)})
	}
	return []format{rle, y, z}
}

var dictFormats = []struct {
	name       string
	letter     byte
	compress   func(dst, src, dict []byte, level int) []byte
	decompress func(dst, src, dict []byte, limit int) ([]byte, error)
}{
	{"LZO1X", 'x', lzo1x.CompressDict, lzo1x.DecompressDict},
	{"LZO1Y", 'y', lzo1y.CompressDict, lzo1y.DecompressDict},
	{"LZO1Z", 'z', lzo1z.CompressDict, lzo1z.DecompressDict},
}
