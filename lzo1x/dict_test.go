// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

var dict = lzotest.Dict{
	Format:          streamtest.LZO1X,
	Compress:        CompressDict,
	Decompress:      DecompressDict,
	Plain:           Compress,
	PlainDecompress: Decompress,
	Oracle:          "LZO1X_DICT_ORACLE",
	Decoder:         "LZO1X_DICT_DECODER",
}

// dictExamples are those of SPEC-DICT.md, and a few more at the end.
var dictExamples = []lzotest.Example{
	{Name: "empty stream", Dict: "abc", In: "11 00 00"},
	{Name: "from the first byte into the output, distance 4", Dict: "xyz", In: "12 61 | 6c 00 | 11 00 00", Out: "a xyza"},
	{Name: "the same over itself, length 8", Dict: "xyz", In: "12 61 | ec 00 | 11 00 00", Out: "a xyzaxyza"},
	{Name: "one byte too far", Dict: "yz", In: "12 61 | 6c 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "no dictionary", In: "12 61 | 6c 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "pair from the last byte", Dict: "z", In: "14 61 62 63 | 0c 00 | 11 00 00", Out: "abc za"},
	{Name: "first byte 17, a match", Dict: "abc e*16382", In: "11 04 00 | 11 00 00", Out: "abc"},
	{Name: "the same with a tail of 1", Dict: "abc e*16382", In: "11 05 00 78 | 11 00 00", Out: "abc x"},
	{Name: "first byte 17, one byte too far", Dict: "bc e*16382", In: "11 04 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "first bytes 17, 1", Dict: "abc e*16445", In: "11 01 01 78 | 11 00 00", Out: "abc x"},
	{Name: "triple after the first run", Dict: "abc e*2042", In: "15 77 78 79 7a | 00 00 | 11 00 00", Out: "wxyz abc"},

	{Name: "triple, one byte too far", Dict: "bc e*2042", In: "15 77 78 79 7a | 00 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "first byte 16, length 10", Dict: "abc e*16382", In: "10 01 04 00 | 11 00 00", Out: "abc e*7"},
	{Name: "first byte 16, longer than its distance", Dict: "abc e*16382", In: "10 00*65 14 04 00 | 11 00 00", Out: "abc e*16382 abc e*216"},
	{Name: "17, 1 without a dictionary to reach", Dict: "abc", In: "11 01 01 78 | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 49151", Dict: "q abc e*49147", In: "12 61 | 19 fc ff | 11 00 00", Out: "a abc"},
	{Name: "distance 49151, one byte too far", Dict: "bc e*49147", In: "12 61 | 19 fc ff | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 32768, not an end marker", Dict: "abc e*32764", In: "12 61 | 19 00 00 | 11 00 00", Out: "a abc"},
	{Name: "huge length across the seam", Dict: "xyz", In: "12 61 | 20 00*300 01 0c 00 | 11 00 00", Out: "a xyza*19133 xy"},
	{Name: "the same over the limit", Dict: "xyz", In: "12 61 | 20 00*300 01 0c 00 | 11 00 00", Out: "a xyza*19133 xy", Err: ErrLimit},
	{Name: "end marker, other length", Dict: "abc", In: "12 61 | 12 00 00", Err: ErrCorrupt},
	{Name: "end marker, low bits set", Dict: "abc", In: "12 61 | 11 03 00", Err: ErrCorrupt},
	{Name: "match from the dictionary cut short", Dict: "xyz", In: "12 61 | 6c", Err: ErrTruncated},
	{Name: "byte after the end marker", Dict: "xyz", In: "12 61 | 6c 00 | 11 00 00 | 00", Out: "a xyza", Err: ErrTrailing},
}

func TestDictExamples(t *testing.T) {
	lzotest.ExamplesDict(t, DecompressDict, append(dictExamples, examples...))
}

func TestDictWritten(t *testing.T) {
	dict.Written(t, 1, 9, []lzotest.Example{
		{Name: "nothing", Dict: "abcd", In: "11 00 00"},
		{Name: "1 byte", Dict: "abcd", In: "12 61 | 11 00 00", Out: "a"},
		{Name: "3 bytes", Dict: "abc", In: "14 61 62 63 | 11 00 00", Out: "abc"},
		{Name: "4 bytes", Dict: "abcd", In: "12 61 | 4c 00 | 11 00 00", Out: "abcd"},
		{Name: "from its last two bytes into the input", Dict: "xyab", In: "13 63 64 | 6c 00 | 11 00 00", Out: "cdabcd"},
		{Name: "length 9 at distance 3, over itself", Dict: "..ab", In: "12 63 | 27 08 00 | 11 00 00", Out: "cabcabcabc"},
		{Name: "then a pair in it", Dict: "pqrstuvw+abc", In: "12 2d | d1 01 2e | 0d 02 21 | 11 00 00", Out: "-pqrstuv.ab!"},
		{Name: "one distance three times", Dict: "abcdefghijklmnopqrstuvwxyz", In: "12 2d | a9 03 3d | a9 03 2b | a8 03 | 11 00 00", Out: "-abcdef=hijklm+opqrst"},
		{Name: "distance 16385", Dict: "abcd e*16381", In: "12 61 | 11 04 00 | 11 00 00", Out: "abcd"},
		{Name: "distance 49151", Dict: "abcd e*49147", In: "12 61 | 19 fc ff | 11 00 00", Out: "abcd"},
		{Name: "one too far", Dict: "abcd e*49148", In: "15 61 62 63 64 | 11 00 00", Out: "abcd"},
	})
	dict.Written(t, 1, 7, []lzotest.Example{
		{Name: "not shortened", Dict: "mnopqrs e*2050 mnopqr e*30", In: "12 2d | 25 b4 20 | 11 00 00", Out: "-mnopqrs"},
	})
	dict.Written(t, 8, 9, []lzotest.Example{
		{Name: "shortened", Dict: "mnopqrs e*2050 mnopqr e*30", In: "12 2d | b1 04 73 | 11 00 00", Out: "-mnopqrs"},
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
