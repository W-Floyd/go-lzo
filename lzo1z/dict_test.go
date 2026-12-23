// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1z

import (
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

var dict = lzotest.Dict{
	Format:          streamtest.LZO1Z,
	Compress:        CompressDict,
	Decompress:      DecompressDict,
	Plain:           Compress,
	PlainDecompress: Decompress,
	Oracle:          "LZO1Z_DICT_ORACLE",
	Decoder:         "LZO1Z_DICT_DECODER",
}

// dictExamples are those of lzo1x/SPEC-DICT.md, and a few more at the end.
var dictExamples = []lzotest.Example{
	{Name: "empty stream", Dict: "abc", In: "11 00 00"},
	{Name: "from the first byte into the output, distance 4", Dict: "xyz", In: "12 61 | 60 0c | 11 00 00", Out: "a xyza"},
	{Name: "the same over itself, length 8", Dict: "xyz", In: "12 61 | e0 0c | 11 00 00", Out: "a xyzaxyza"},
	{Name: "one byte too far", Dict: "yz", In: "12 61 | 60 0c | 11 00 00", Err: ErrCorrupt},
	{Name: "no dictionary", In: "12 61 | 60 0c | 11 00 00", Err: ErrCorrupt},
	{Name: "pair from the last byte", Dict: "z", In: "14 61 62 63 | 00 0c | 11 00 00", Out: "abc za"},
	{Name: "first byte 17, a match", Dict: "abc e*16382", In: "11 00 04 | 11 00 00", Out: "abc"},
	{Name: "the same with a tail of 1", Dict: "abc e*16382", In: "11 00 05 78 | 11 00 00", Out: "abc x"},
	{Name: "first byte 17, one byte too far", Dict: "bc e*16382", In: "11 00 04 | 11 00 00", Err: ErrCorrupt},
	{Name: "first bytes 17, 1", Dict: "abc e*16445", In: "11 01 01 78 | 11 00 00", Out: "abc x"},
	{Name: "triple after the first run", Dict: "abc e*1786", In: "15 77 78 79 7a | 00 00 | 11 00 00", Out: "wxyz abc"},
	{Name: "repeat before any match", Dict: "abc", In: "12 61 | 7c | 11 00 00", Err: ErrCorrupt},

	{Name: "triple, one byte too far", Dict: "bc e*1786", In: "15 77 78 79 7a | 00 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "first byte 16, length 10", Dict: "abc e*16382", In: "10 01 00 04 | 11 00 00", Out: "abc e*7"},
	{Name: "first byte 16, longer than its distance", Dict: "abc e*16382", In: "10 00*65 14 00 04 | 11 00 00", Out: "abc e*16382 abc e*216"},
	{Name: "17, 1 without a dictionary to reach", Dict: "abc", In: "11 01 01 78 | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 49151", Dict: "q abc e*49147", In: "12 61 | 19 ff fc | 11 00 00", Out: "a abc"},
	{Name: "distance 49151, one byte too far", Dict: "bc e*49147", In: "12 61 | 19 ff fc | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 32768, not an end marker", Dict: "abc e*32764", In: "12 61 | 19 00 00 | 11 00 00", Out: "a abc"},
	{Name: "huge length across the seam", Dict: "xyz", In: "12 61 | 20 00*300 01 00 0c | 11 00 00", Out: "a xyza*19133 xy"},
	{Name: "the same over the limit", Dict: "xyz", In: "12 61 | 20 00*300 01 00 0c | 11 00 00", Out: "a xyza*19133 xy", Err: ErrLimit},
	{Name: "end marker, other length", Dict: "abc", In: "12 61 | 12 00 00", Err: ErrCorrupt},
	{Name: "end marker, low bits set", Dict: "abc", In: "12 61 | 11 00 03", Err: ErrCorrupt},
	{Name: "match from the dictionary cut short", Dict: "xyz", In: "12 61 | 60", Err: ErrTruncated},
	{Name: "byte after the end marker", Dict: "xyz", In: "12 61 | 60 0c | 11 00 00 | 00", Out: "a xyza", Err: ErrTrailing},
	{Name: "repeat of a distance into the dictionary", Dict: "wxyz", In: "12 61 | 40 10 | 5c | 11 00 00", Out: "a wxy zaw"},
	{Name: "repeat before any match, empty dictionary", In: "12 61 | 7c | 11 00 00", Err: ErrCorrupt},
	{Name: "repeat before any match, after a run", Dict: "abc", In: "01 61 62 63 64 | 7c | 11 00 00", Err: ErrCorrupt},
}

func TestDictExamples(t *testing.T) {
	lzotest.ExamplesDict(t, DecompressDict, append(dictExamples, examples...))
}

func TestDictWritten(t *testing.T) {
	dict.Written(t, 1, 9, []lzotest.Example{
		{Name: "nothing", Dict: "abcd", In: "11 00 00"},
		{Name: "1 byte", Dict: "abcd", In: "12 61 | 11 00 00", Out: "a"},
		{Name: "3 bytes", Dict: "abc", In: "14 61 62 63 | 11 00 00", Out: "abc"},
		{Name: "4 bytes", Dict: "abcd", In: "12 61 | 40 0c | 11 00 00", Out: "abcd"},
		{Name: "from its last two bytes into the input", Dict: "xyab", In: "13 63 64 | 60 0c | 11 00 00", Out: "cdabcd"},
		{Name: "length 9 at distance 3, over itself", Dict: "..ab", In: "12 63 | 27 00 08 | 11 00 00", Out: "cabcabcabc"},
		{Name: "then a pair in it", Dict: "pqrstuvw+abc", In: "12 2d | c0 31 2e | 00 2d 21 | 11 00 00", Out: "-pqrstuv.ab!"},
		{Name: "one distance three times", Dict: "abcdefghijklmnopqrstuvwxyz", In: "12 2d | a0 69 3d | bd 2b | bc | 11 00 00", Out: "-abcdef=hijklm+opqrst"},
		{Name: "distance 16385", Dict: "abcd e*16381", In: "12 61 | 11 00 04 | 11 00 00", Out: "abcd"},
		{Name: "distance 49151", Dict: "abcd e*49147", In: "12 61 | 19 ff fc | 11 00 00", Out: "abcd"},
		{Name: "one too far", Dict: "abcd e*49148", In: "15 61 62 63 64 | 11 00 00", Out: "abcd"},
	})
	dict.Written(t, 8, 9, []lzotest.Example{
		{Name: "remembered match", Dict: "PQR!abcZefabcde1 .*1773 abcd2xab3", In: "12 3f 21 1c 19 78 5f 64 65 66 11 00 00", Out: "?PQRxabcdef"},
		{Name: "not remembered, a byte differs", Dict: "PQR!abcZegabcde1 .*1773 abcd2xab3", In: "12 3f 21 1c 19 78 60 36 65 66 11 00 00", Out: "?PQRxabcdef"},
		{Name: "not remembered, as the search stopped at the first byte", Dict: "PQR!abcZef", In: "18 61 62 63 64 65 31 2e 20 00 00 00 00 00 00 d2 00 00 7b ce 32 78 00 15 33 21 1c 19 78 60 32 65 66 11 00 00", Out: "abcde1 .*1774 abcd2xab3PQRxabcdef"},
	})
}

func TestDictGolden(t *testing.T) { dict.Golden(t, *update) }

func TestDictRoundTrip(t *testing.T) { dict.RoundTrip(t) }

func TestDictConcurrent(t *testing.T) { dict.Concurrent(t) }

func TestDictMemory(t *testing.T) { dict.Memory(t) }

func TestDictLevelOutOfRange(t *testing.T) { dict.OutOfRange(t) }

func FuzzDict(f *testing.F) { dict.Fuzz(f, dictExamples) }

func TestDictOracle(t *testing.T) { dict.CompareOracle(t) }

func TestDictDecoderOracle(t *testing.T) { dict.CompareDecoder(t) }

func BenchmarkCompressDict(b *testing.B) { dict.BenchmarkCompress(b) }

func BenchmarkDecompressDict(b *testing.B) { dict.BenchmarkDecompress(b) }
