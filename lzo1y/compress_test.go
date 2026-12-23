// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y

import (
	"bytes"
	"flag"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
	"github.com/W-Floyd/go-lzo/lzo1x"
)

var update = flag.Bool("update", false, "rewrite the golden files with what the programs named by LZO1Y_ORACLE and LZO1Y_1_ORACLE say")

func levels() []lzotest.Compressor { return lzotest.Levels(Compress, "LZO1Y_ORACLE") }

func compressors() []lzotest.Compressor {
	return []lzotest.Compressor{{Name: "LZO1Y-1", Compress: Compress1, Block: blockSize, Oracle: "LZO1Y_1_ORACLE"}}
}

func oneOfEach() []lzotest.Compressor { return append(compressors(), levels()[7]) }

func TestWritten(t *testing.T) {
	both := []lzotest.Example{
		{Name: "nothing", In: "11 00 00"},
		{Name: "1 byte", In: "12 61 | 11 00 00", Out: "a"},
		{Name: "3 bytes", In: "14 61 62 63 | 11 00 00", Out: "abc"},
	}
	for _, c := range levels() {
		lzotest.Written(t, c, Decompress, append(both, []lzotest.Example{
			{Name: "32 equal bytes", In: "12 61 | 3d 00 00 | 11 00 00", Out: "a*32"},
			{Name: "near, length 14", In: "12 61 | f0 00 | 11 00 00", Out: "a*15"},
			{Name: "length 15 is mid", In: "12 61 | 2d 00 00 | 11 00 00", Out: "a*16"},
		}...))
	}
	lzotest.Written(t, compressors()[0], Decompress, append(both, []lzotest.Example{
		{Name: "31 bytes", In: "30 61*31 | 11 00 00", Out: "a*31"},
		{Name: "32 equal bytes", In: "02 61*5 | d0 01 | 0c 61*15 | 11 00 00", Out: "a*32"},
	}...))
}

// Each line of the golden file is an input's name and the start of the SHA-256
// of the real library's output at levels 1 to 9.
func TestGolden(t *testing.T) {
	all := append(lzotest.LevelInputs(3), lzotest.GenerateClasses([]int{4096, 60000}, 0, 12)...)
	lzotest.Golden(t, levels(), all, "testdata/golden.txt", *update)
}

// The same for LZO1Y-1.
func TestGolden1(t *testing.T) {
	all := append(lzotest.GoldenInputs(blockSize), lzotest.GenerateClasses([]int{4096, 60000}, 0, 4)...)
	lzotest.Golden(t, compressors(), all, "testdata/library.txt", *update)
}

func TestRoundTrip(t *testing.T) {
	for _, c := range levels() {
		lzotest.RoundTrips(t, c, 22, reference, Decompress)
	}
	lzotest.RoundTrips(t, compressors()[0], 23, reference, Decompress)
	for _, in := range lzotest.GoldenInputs(blockSize) {
		lzotest.RoundTrip(t, compressors()[0], 23, in, reference, Decompress)
	}
}

func reference(dst, src []byte, limit int) ([]byte, error) {
	out, rest, end := streamtest.LZO1Y.Reference(src, limit)
	if end != streamtest.Good || len(rest) > 0 {
		return dst, ErrCorrupt
	}
	return append(bytes.Clone(dst), out...), nil
}

// Every LZO1X stream is a valid LZO1Y stream too, of no smaller an output, as the
// documentation warns.
func TestAcceptsLZO1X(t *testing.T) {
	for _, in := range lzotest.LevelInputs(1) {
		out, err := Decompress(nil, lzo1x.Compress(nil, in.Data, 8), 20*len(in.Data))
		if err != nil || len(out) < len(in.Data) {
			t.Errorf("%s: %d bytes from %d, error %v", in.Name, len(out), len(in.Data), err)
		}
	}
}

func TestConcurrent(t *testing.T) {
	for _, c := range oneOfEach() {
		lzotest.Concurrent(t, c, Decompress)
	}
}

func TestAllocations(t *testing.T) {
	for _, c := range oneOfEach() {
		lzotest.Allocations(t, c, Decompress)
	}
}

func TestLevelOutOfRange(t *testing.T) { lzotest.OutOfRange(t, Compress) }

func FuzzRoundTrip(f *testing.F) {
	for _, in := range append(lzotest.Generate([]int{40, 700}, 0, 1), lzotest.GenerateClasses([]int{3000}, 0, 4)...) {
		f.Add(in.Data, 8)
	}
	f.Fuzz(func(t *testing.T, data []byte, level int) {
		in := lzotest.Input{Name: "fuzz", Data: data}
		lzotest.RoundTrip(t, levels()[uint(level)%9], 22, in, reference, Decompress)
		lzotest.RoundTrip(t, compressors()[0], 23, in, reference, Decompress)
	})
}

// TestOracle takes the seed and the amount of work from LZO_SEED and LZO_SEEDS.
func TestOracle(t *testing.T) {
	lzotest.CompareOracles(t, append(levels(), compressors()...), "LZO_SEED", "LZO_SEEDS")
}

func BenchmarkCompress(b *testing.B) {
	for _, c := range append(compressors(), levels()[0], levels()[7]) {
		b.Run(c.Name, func(b *testing.B) { lzotest.Benchmark(b, c) })
	}
}
