// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y

import (
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

func TestOptimize(t *testing.T) {
	lzotest.Optimize(t, Optimize, Decompress, streamtest.LZO1Y, examples)
}

func TestOptimizeRandom(t *testing.T) {
	lzotest.RandomOptimize(t, Optimize, Decompress, streamtest.LZO1Y)
}

func TestOptimizeOutputs(t *testing.T) {
	lzotest.OptimizeOutputs(t, Optimize, Decompress, streamtest.LZO1Y, compressors())
}

func TestOptimizeMemory(t *testing.T) { lzotest.Memory(t, Optimize) }

// Each line of the golden file is a block's name and the start of the SHA-256 of
// what the real library makes of it.
func TestOptimizeGolden(t *testing.T) {
	lzotest.OptimizeGolden(t, Optimize, streamtest.LZO1Y, levels(), "LZO1Y_OPTIMIZE_ORACLE", "testdata/optimize.txt", *update)
}

// TestOptimizeOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestOptimizeOracle(t *testing.T) {
	lzotest.CompareOptimizer(t, Optimize, streamtest.LZO1Y, append(levels(), compressors()...), "LZO1Y_OPTIMIZE_ORACLE")
}

func FuzzOptimize(f *testing.F) {
	lzotest.OptimizeSeeds(f, streamtest.LZO1Y)
	f.Fuzz(func(t *testing.T, data []byte, limit int) {
		lzotest.CheckOptimize(t, Optimize, Decompress, streamtest.LZO1Y, data, limit)
	})
}

func BenchmarkOptimize(b *testing.B) {
	for _, c := range oneOfEach() {
		b.Run(c.Name, func(b *testing.B) { lzotest.BenchmarkDecompress(b, c, Optimize) })
	}
}
