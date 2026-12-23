// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y

import (
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
	"github.com/W-Floyd/go-lzo/lzo1x"
)

// examples are those of FORMAT.md, and a few more at the end.
var examples = []lzotest.Example{
	{Name: "empty", In: "11 00 00"},
	{Name: "first byte 18", In: "12 61 | 11 00 00", Out: "a"},
	{Name: "first byte 21", In: "15 61 62 63 64 | 11 00 00", Out: "abcd"},
	{Name: "first byte 1, run", In: "01 61 62 63 64 | 11 00 00", Out: "abcd"},
	{Name: "run of 274, one zero byte in the number", In: "00 00 01 61*274 | 11 00 00", Out: "a*274"},
	{Name: "pair after a first run of 3, distance 3", In: "14 61 62 63 | 08 00 | 11 00 00", Out: "abc ab"},
	{Name: "near, length 3, distance 4", In: "15 61 62 63 64 | 4c 00 | 11 00 00", Out: "abcd abc"},
	{Name: "near, length 4, distance 4 (in LZO1X length 3, distance 8)", In: "15 61 62 63 64 | 5c 00 | 11 00 00", Out: "abcd abcd"},
	{Name: "near, length 9, distance 4: overlap", In: "15 61 62 63 64 | ac 00 | 11 00 00", Out: "abcd abcdabcda"},
	{Name: "near, length 14, distance 1", In: "12 61 | f0 00 | 11 00 00", Out: "a a*14"},
	{Name: "near, length 3, distance 9", In: "1a 61 62 63 64 65 66 67 68 69 | 40 02 | 11 00 00", Out: "abcdefghi abc"},
	{Name: "near, length 3, distance 1024", In: "15 61 62 63 64 | 20 00*3 de 00 00 | 4c ff | 11 00 00", Out: "abcd d*1020 abc"},
	{Name: "near with a tail of 2, then pair, distance 5", In: "15 61 62 63 64 | 4e 00 78 79 | 00 01 | 11 00 00", Out: "abcd abc xy ab"},
	{Name: "near with no tail, then run of 4", In: "15 61 62 63 64 | 4c 00 | 01 77 78 79 7a | 11 00 00", Out: "abcd abc wxyz"},
	{Name: "tail of 1, then pair, distance 1024", In: "15 61 62 63 64 | 20 00*3 dd 01 00 78 | 0c ff | 11 00 00", Out: "abcd d*1019 x ab"},
	{Name: "triple, distance 1025", In: "15 61 62 63 64 | 20 00*3 db 00 00 | 01 77 78 79 7a | 00 00 | 11 00 00", Out: "abcd d*1017 wxyz abc"},
	{Name: "triple, distance 2048, tail of 1", In: "15 61 62 63 64 | 20 00*7 de 00 00 | 01 77 78 79 7a | 0d ff 78 | 11 00 00", Out: "abcd d*2040 wxyz abc x"},
	{Name: "mid, length 4, distance 4, tail of 1", In: "15 61 62 63 64 | 22 0d 00 78 | 11 00 00", Out: "abcd abcd x"},
	{Name: "mid, length 34, distance 1", In: "12 61 | 20 01 00 00 | 11 00 00", Out: "a a*34"},
	{Name: "far, length 3, distance 16385", In: "15 61 62 63 64 | 20 00*64 1c 00 00 | 11 04 00 | 11 00 00", Out: "abcd d*16381 abc"},
	{Name: "far, length 10, distance 16385, tail of 1", In: "15 61 62 63 64 | 20 00*64 1c 00 00 | 10 01 05 00 78 | 11 00 00", Out: "abcd d*16381 abcddddddd x"},
	{Name: "far, length 3, distance 32768, not an end marker", In: "15 61 62 63 64 | 20 00*128 5b 00 00 | 19 00 00 | 11 00 00", Out: "abcd d*32764 abc"},
	{Name: "far, length 3, distance 49151", In: "15 61 62 63 64 | 20 00*192 9a 00 00 | 19 fc ff | 11 00 00", Out: "abcd d*49147 abc"},
	{Name: "empty input", In: "", Err: ErrTruncated},
	{Name: "no end marker", In: "15 61 62 63 64", Err: ErrTruncated},
	{Name: "end marker cut short", In: "15 61 62 63 64 | 11 00", Err: ErrTruncated},
	{Name: "run cut short", In: "15 61 62 63", Err: ErrTruncated},
	{Name: "extended number cut short", In: "12 61 | 20 00 00 00", Err: ErrTruncated},
	{Name: "tail cut short", In: "15 61 62 63 64 | 4e 00 78", Err: ErrTruncated},
	{Name: "match as first instruction", In: "10 01 04 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 5 after 4 bytes", In: "15 61 62 63 64 | 50 01 | 11 00 00", Err: ErrCorrupt},
	{Name: "triple after 4 bytes", In: "15 61 62 63 64 | 00 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "triple, distance 1025 after 1024 bytes", In: "15 61 62 63 64 | 20 00*3 da 00 00 | 01 77 78 79 7a | 00 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "output limit 17, needs 18", In: "15 61 62 63 64 | fc 00 | 11 00 00", Out: "abcd abcdabcdabcdab", Err: ErrLimit},
	{Name: "byte after the end marker", In: "12 61 | 11 00 00 | 00", Out: "a", Err: ErrTrailing},
	{Name: "start of an LZO-RLE stream", In: "11 01 11 00 00", Err: ErrCorrupt},
	{Name: "end marker, other length", In: "12 61 | 12 00 00", Err: ErrCorrupt},
	{Name: "end marker, extended length", In: "12 61 | 10 01 00 00", Err: ErrCorrupt},
	{Name: "end marker, low bits of p set", In: "12 61 | 11 03 00", Err: ErrCorrupt},

	{Name: "LZO1X's near, length 8, distance 4: here length 13", In: "15 61 62 63 64 | ec 00 | 11 00 00", Out: "abcd abcdabcdabcda"},
	{Name: "no operand", In: "15 61 62 63 64 | 4c", Err: ErrTruncated},
}

func TestExamples(t *testing.T) { lzotest.Examples(t, Decompress, examples) }

func TestErrorsShared(t *testing.T) {
	for _, pair := range [][2]error{
		{ErrCorrupt, lzo1x.ErrCorrupt},
		{ErrTruncated, lzo1x.ErrTruncated},
		{ErrLimit, lzo1x.ErrLimit},
		{ErrTrailing, lzo1x.ErrTrailing},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%v is not %v", pair[0], pair[1])
		}
	}
}

func TestDecompressMemory(t *testing.T) { lzotest.Memory(t, Decompress) }

func FuzzDecompress(f *testing.F) {
	lzotest.DecoderSeeds(f, examples, append(levels(), compressors()...)...)
	f.Fuzz(func(t *testing.T, data []byte, limit int) {
		lzotest.CheckDecoder(t, Decompress, streamtest.LZO1Y, data, limit)
	})
}

// TestDecoderOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestDecoderOracle(t *testing.T) {
	lzotest.CompareDecoder(t, Decompress, streamtest.LZO1Y, append(levels(), compressors()...), "LZO1Y_DECODER")
}

func BenchmarkDecompress(b *testing.B) {
	for _, c := range oneOfEach() {
		b.Run(c.Name, func(b *testing.B) { lzotest.BenchmarkDecompress(b, c, Decompress) })
	}
}
