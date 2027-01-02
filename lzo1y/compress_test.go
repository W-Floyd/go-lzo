// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y

import (
	"bytes"
	"context"
	"flag"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/stream"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
	"github.com/W-Floyd/go-lzo/lzo1x"
)

var update = flag.Bool("update", false, "rewrite the golden files with what the programs named by LZO1Y_ORACLE, LZO1Y_1_ORACLE and LZO1Y_1_OLD_ORACLE say")

func levels() []lzotest.Compressor { return lzotest.Levels(Compress, "LZO1Y_ORACLE") }

func compressors() []lzotest.Compressor {
	return []lzotest.Compressor{
		{Name: "LZO1Y-1", Compress: Compress1, Block: blockSize, Oracle: "LZO1Y_1_ORACLE"},
		{Name: "LZO1Y-1Old", Compress: Compress1Old, Block: blockSize, Oracle: "LZO1Y_1_OLD_ORACLE"},
	}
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
	lzotest.Written(t, compressors()[1], Decompress, append(both, []lzotest.Example{
		{Name: "24 bytes", In: "29 61*24 | 11 00 00", Out: "a*24"},
		{Name: "25 equal bytes", In: "02 61*5 | 32 00 00 | 11 00 00", Out: "a*25"},
		{Name: "near, length 14", In: "02 61*5 | f0 00 | 08 62 63 64 65 66 67 68 69 6a 6b 6c | 11 00 00", Out: "a*19 bcdefghijkl"},
		{Name: "near, length 3", In: "06 61 62 63 64 65 66 67 68 7a | 40 01 | 0e 78 71 72 73 74 75 76 77 79 7a 30 31 32 33 34 35 36 | 11 00 00", Out: "abcdefghz efg xqrstuvwyz0123456"},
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
	lzotest.Golden(t, compressors()[:1], all, "testdata/library.txt", *update)
	lzotest.Golden(t, compressors()[1:], oldInputs(), "testdata/library-old.txt", *update)
}

func oldInputs() []lzotest.Input {
	all := append(lzotest.GoldenInputs(blockSize), lzotest.GenerateClasses([]int{4096, 60000}, 0, 4)...)
	all = append(all, lzotest.GenerateTrigrams([]int{100, 4096, 30000, 100000}, 0, 8)...)
	all = append(all, lzotest.ZeroGrid([]int{2, 7}, lzotest.UpTo(20), []int{0, 1, 2, 3, 12, 13, 14, 18, 19, 20})...)
	for _, length := range []int{3, 4, 14, 15, 33, 34} {
		for _, dist := range []int{1023, 1024, 1025, 2048, 2049, 49150, 49151, 49152} {
			for _, rest := range []int{0, 1, 15, 16, 17, 20} {
				all = append(all, lzotest.Again(30, length, dist, rest))
			}
		}
	}
	return all
}

func TestScannerStamps(t *testing.T) {
	lzotest.Stamps(t, "LZO1Y-1Old", oldInputs(), func(most int) func(ctx context.Context, dst, src []byte) ([]byte, error) {
		return stream.NewScanner[stream.Old14, stream.Old1Y](most).Compress
	})
}

func TestRoundTrip(t *testing.T) {
	for _, c := range levels() {
		lzotest.RoundTrips(t, c, 22, reference, Decompress)
	}
	for i, per := range []int{23, 22} {
		c := compressors()[i]
		lzotest.RoundTrips(t, c, per, reference, Decompress)
		for _, in := range oldInputs() {
			lzotest.RoundTrip(t, c, per, in, reference, Decompress)
		}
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
		out, err := Decompress(nil, lzotest.Must(lzo1x.Compress(context.Background(), nil, in.Data, 8)), 20*len(in.Data))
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
		lzotest.RoundTrip(t, compressors()[1], 22, in, reference, Decompress)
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
