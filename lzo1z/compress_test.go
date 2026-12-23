// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1z

import (
	"bytes"
	"flag"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.txt with what the program named by LZO1Z_ORACLE says")

func levels() []lzotest.Compressor { return lzotest.Levels(Compress, "LZO1Z_ORACLE") }

func TestWritten(t *testing.T) {
	for _, c := range levels() {
		lzotest.Written(t, c, Decompress, []lzotest.Example{
			{Name: "nothing", In: "11 00 00"},
			{Name: "1 byte", In: "12 61 | 11 00 00", Out: "a"},
			{Name: "3 bytes", In: "14 61 62 63 | 11 00 00", Out: "abc"},
			{Name: "32 equal bytes", In: "12 61 | 3d 00 00 | 11 00 00", Out: "a*32"},
			{Name: "tail of 1, then repeat", In: "18 61 62 63 64 65 66 67 | 60 19 78 | 7c | 11 00 00", Out: "abcdefg abcd x fgab"},
		})
	}
	for _, c := range levels()[:7] {
		lzotest.Written(t, c, Decompress, []lzotest.Example{
			{Name: "remembered match", In: "1b 50 51 52 21 61 62 63 5a 65 66 80 1c 01 64 65 31 2e 20 00 00 00 00 00 00 d2 00 00 7b ce 32 78 00 15 33 21 1c 20 40 18 21 1c 01 66 11 00 00", Out: "PQR!abcZefR!abcde1 .*1774 abcd2xab3PQRxabcdef"},
		})
	}
	for _, c := range levels()[7:] {
		lzotest.Written(t, c, Decompress, []lzotest.Example{
			{Name: "remembered match", In: "1b 50 51 52 21 61 62 63 5a 65 66 80 1c 01 64 65 31 2e 20 00 00 00 00 00 00 d2 00 00 7b ce 32 78 00 15 33 21 1c 21 78 5f 64 65 66 11 00 00", Out: "PQR!abcZefR!abcde1 .*1774 abcd2xab3PQRxabcdef"},
			{Name: "not remembered, one byte differs", In: "1b 50 51 52 21 61 62 63 5a 65 67 80 1c 01 64 65 31 2e 20 00 00 00 00 00 00 d2 00 00 7b ce 32 78 00 15 33 21 1c 21 78 60 32 65 66 11 00 00", Out: "PQR!abcZegR!abcde1 .*1774 abcd2xab3PQRxabcdef"},
			{Name: "not remembered, the other differs", In: "1b 50 51 52 21 61 62 63 5a 67 66 80 1c 01 64 65 31 2e 20 00 00 00 00 00 00 d2 00 00 7b ce 32 78 00 15 33 21 1c 21 78 60 32 65 66 11 00 00", Out: "PQR!abcZgfR!abcde1 .*1774 abcd2xab3PQRxabcdef"},
			{Name: "not remembered, the search stopped before", In: "1b 50 51 52 21 61 62 63 5a 65 66 40 14 01 64 65 31 2e 20 00 00 00 00 00 00 d2 00 00 7b ce 32 78 00 15 33 21 1c 19 78 60 32 65 66 11 00 00", Out: "PQR!abcZefabcde1 .*1774 abcd2xab3PQRxabcdef"},
		})
	}
}

// Each line of the golden file is an input's name and the start of the SHA-256
// of the real library's output at levels 1 to 9.
func TestGolden(t *testing.T) {
	all := append(lzotest.LevelInputs(3), lzotest.GenerateClasses([]int{4096, 60000}, 0, 12)...)
	all = append(all, lzotest.GenerateRemembered(0, 60, false)...)
	all = append(all, lzotest.RememberedChains()...)
	lzotest.Golden(t, levels(), all, "testdata/golden.txt", *update)
}

func TestRoundTrip(t *testing.T) {
	for _, c := range levels() {
		lzotest.RoundTrips(t, c, 22, reference, Decompress)
	}
}

func reference(dst, src []byte, limit int) ([]byte, error) {
	out, rest, end := streamtest.LZO1Z.Reference(src, limit)
	if end != streamtest.Good || len(rest) > 0 {
		return dst, ErrCorrupt
	}
	return append(bytes.Clone(dst), out...), nil
}

func TestConcurrent(t *testing.T) { lzotest.Concurrent(t, levels()[7], Decompress) }

func TestAllocations(t *testing.T) { lzotest.Allocations(t, levels()[7], Decompress) }

func TestLevelOutOfRange(t *testing.T) { lzotest.OutOfRange(t, Compress) }

func FuzzRoundTrip(f *testing.F) {
	for _, in := range append(lzotest.Generate([]int{40, 700}, 0, 1), lzotest.GenerateClasses([]int{3000}, 0, 4)...) {
		f.Add(in.Data, 8)
	}
	f.Fuzz(func(t *testing.T, data []byte, level int) {
		lzotest.RoundTrip(t, levels()[uint(level)%9], 22, lzotest.Input{Name: "fuzz", Data: data}, reference, Decompress)
	})
}

// TestOracle takes the seed and the amount of work from LZO_SEED and LZO_SEEDS.
func TestOracle(t *testing.T) {
	lzotest.CompareOracles(t, levels(), "LZO_SEED", "LZO_SEEDS")
}

func BenchmarkCompress(b *testing.B) {
	for _, c := range []lzotest.Compressor{levels()[0], levels()[7]} {
		b.Run(c.Name, func(b *testing.B) { lzotest.Benchmark(b, c) })
	}
}
