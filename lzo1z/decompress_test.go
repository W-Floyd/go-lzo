// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1z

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
	{Name: "pair after a first run of 3, distance 3", In: "14 61 62 63 | 00 08 | 11 00 00", Out: "abc ab"},
	{Name: "near, length 3, distance 4", In: "15 61 62 63 64 | 40 0c | 11 00 00", Out: "abcd abc"},
	{Name: "near, length 8, distance 4: overlap", In: "15 61 62 63 64 | e0 0c | 11 00 00", Out: "abcd abcdabcd"},
	{Name: "near, length 3, distance 1792", In: "15 61 62 63 64 | 20 00*6 e1 00 00 | 5b fc | 11 00 00", Out: "abcd d*1788 abc"},
	{Name: "near with a tail of 2, then pair, distance 5", In: "15 61 62 63 64 | 40 0e 78 79 | 00 10 | 11 00 00", Out: "abcd abc xy ab"},
	{Name: "near with no tail, then run of 4", In: "15 61 62 63 64 | 40 0c | 01 77 78 79 7a | 11 00 00", Out: "abcd abc wxyz"},
	{Name: "tail of 1, then pair, distance 1024", In: "15 61 62 63 64 | 20 00*3 dd 00 01 78 | 0f fc | 11 00 00", Out: "abcd d*1019 x ab"},
	{Name: "triple, distance 1793", In: "15 61 62 63 64 | 20 00*6 de 00 00 | 01 77 78 79 7a | 00 00 | 11 00 00", Out: "abcd d*1785 wxyz abc"},
	{Name: "triple, distance 2816, tail of 1", In: "15 61 62 63 64 | 20 00*10 e1 00 00 | 01 77 78 79 7a | 0f fd 78 | 11 00 00", Out: "abcd d*2808 wxyz abc x"},
	{Name: "near at 4 with a tail of 1, repeat of 3", In: "15 61 62 63 64 | 40 0d 78 | 5c | 11 00 00", Out: "abcd abc x abc"},
	{Name: "near at 4, repeat of 8 with a tail of 3, repeat of 3", In: "15 61 62 63 64 | 40 0c | ff 78 79 7a | 5c | 11 00 00", Out: "abcd abc dabcdabc xyz cxy"},
	{Name: "repeat after a pair at 3", In: "14 61 62 63 | 00 08 | 7c | 11 00 00", Out: "abc ab cabc"},
	{Name: "repeat after a triple at 1793", In: "15 61 62 63 64 | 20 00*6 de 00 00 | 01 77 78 79 7a | 00 00 | 5c | 11 00 00", Out: "abcd d*1785 wxyz abc ddd"},
	{Name: "repeat after a mid match at 4, with a run between", In: "15 61 62 63 64 | 22 00 0c | 01 77 78 79 7a | 5c | 11 00 00", Out: "abcd abcd wxyz wxy"},
	{Name: "repeat after a far match at 16385", In: "15 61 62 63 64 | 20 00*64 1c 00 00 | 11 00 04 | 5c | 11 00 00", Out: "abcd d*16381 abc ddd"},
	{Name: "mid, length 4, distance 4, tail of 1", In: "15 61 62 63 64 | 22 00 0d 78 | 11 00 00", Out: "abcd abcd x"},
	{Name: "mid, length 3, distance 65", In: "52 61 62 63 64*62 | 21 01 00 | 11 00 00", Out: "abc d*62 abc"},
	{Name: "mid, length 34, distance 1", In: "12 61 | 20 01 00 00 | 11 00 00", Out: "a a*34"},
	{Name: "mid, length 289, distance 1, tail of 1", In: "12 61 | 20 00 01 00 01 62 | 11 00 00", Out: "a a*289 b"},
	{Name: "far, length 10, distance 16385, tail of 1", In: "15 61 62 63 64 | 20 00*64 1c 00 00 | 10 01 00 05 78 | 11 00 00", Out: "abcd d*16381 abcddddddd x"},
	{Name: "far, length 3, distance 32768, not an end marker", In: "15 61 62 63 64 | 20 00*128 5b 00 00 | 19 00 00 | 11 00 00", Out: "abcd d*32764 abc"},
	{Name: "far, length 3, distance 49151", In: "15 61 62 63 64 | 20 00*192 9a 00 00 | 19 ff fc | 11 00 00", Out: "abcd d*49147 abc"},
	{Name: "empty input", In: "", Err: ErrTruncated},
	{Name: "no end marker", In: "15 61 62 63 64", Err: ErrTruncated},
	{Name: "no end marker after a repeat", In: "15 61 62 63 64 | 40 0c | 5c", Err: ErrTruncated},
	{Name: "end marker cut short", In: "15 61 62 63 64 | 11 00", Err: ErrTruncated},
	{Name: "run cut short", In: "15 61 62 63", Err: ErrTruncated},
	{Name: "extended number cut short", In: "12 61 | 20 00 00 00", Err: ErrTruncated},
	{Name: "repeat's tail cut short", In: "15 61 62 63 64 | 40 0c | 5e 78", Err: ErrTruncated},
	{Name: "match as first instruction", In: "10 01 00 04 | 11 00 00", Err: ErrCorrupt},
	{Name: "repeat before any match", In: "15 61 62 63 64 | 5c | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 5 after 4 bytes", In: "15 61 62 63 64 | 40 10 | 11 00 00", Err: ErrCorrupt},
	{Name: "triple after 4 bytes", In: "15 61 62 63 64 | 00 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "output limit 9, needs 10", In: "15 61 62 63 64 | 40 0c | 5c | 11 00 00", Out: "abcd abc dab", Err: ErrLimit},
	{Name: "byte after the end marker", In: "12 61 | 11 00 00 | 00", Out: "a", Err: ErrTrailing},
	{Name: "start of an LZO-RLE stream", In: "11 01 11 00 00", Err: ErrCorrupt},
	{Name: "LZO1X's bits set: a match, not an end marker", In: "12 61 | 11 03 00", Err: ErrCorrupt},
	{Name: "end marker, other length", In: "12 61 | 12 00 00", Err: ErrCorrupt},
	{Name: "end marker, extended length", In: "12 61 | 10 01 00 00", Err: ErrCorrupt},
	{Name: "end marker, low bits of q set", In: "12 61 | 11 00 03", Err: ErrCorrupt},

	{Name: "no operand", In: "15 61 62 63 64 | 40", Err: ErrTruncated},
	{Name: "a near match one short of a repeat, too far", In: "15 61 62 63 64 | 5b fc | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 16448, not an end marker", In: "15 61 62 63 64 | 20 00*64 5b 00 00 | 11 01 00 | 11 00 00", Out: "abcd d*16444 abc"},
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
	lzotest.DecoderSeeds(f, examples, levels()...)
	f.Fuzz(func(t *testing.T, data []byte, limit int) {
		lzotest.CheckDecoder(t, Decompress, streamtest.LZO1Z, data, limit)
	})
}

// TestDecoderOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestDecoderOracle(t *testing.T) {
	lzotest.CompareDecoder(t, Decompress, streamtest.LZO1Z, levels(), "LZO1Z_DECODER")
}

func BenchmarkDecompress(b *testing.B) {
	for _, c := range levels()[7:8] {
		b.Run(c.Name, func(b *testing.B) { lzotest.BenchmarkDecompress(b, c, Decompress) })
	}
}
