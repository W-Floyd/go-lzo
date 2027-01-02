// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

// optimize is Optimize without a context.
var optimize = lzotest.NoContext(Optimize)

func TestOptimize(t *testing.T) {
	lzotest.Optimize(t, optimize, Decompress, streamtest.LZO1X, examples)
}

func TestOptimizeRandom(t *testing.T) {
	lzotest.RandomOptimize(t, optimize, Decompress, streamtest.LZO1X)
}

func TestOptimizeOutputs(t *testing.T) {
	lzotest.OptimizeOutputs(t, optimize, Decompress, streamtest.LZO1X, fast())
}

func TestOptimizeMemory(t *testing.T) { lzotest.Memory(t, optimize) }

// Each line of the golden file is a block's name and the start of the SHA-256 of
// what the real library makes of it.
func TestOptimizeGolden(t *testing.T) {
	lzotest.OptimizeGolden(t, optimize, streamtest.LZO1X, levels(), "LZO1X_OPTIMIZE_ORACLE", "testdata/optimize.txt", *update)
}

// TestOptimizeOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestOptimizeOracle(t *testing.T) {
	lzotest.CompareOptimizer(t, optimize, streamtest.LZO1X, append(levels(), fast()...), "LZO1X_OPTIMIZE_ORACLE")
}

func FuzzOptimize(f *testing.F) {
	lzotest.OptimizeSeeds(f, streamtest.LZO1X)
	f.Fuzz(func(t *testing.T, data []byte, limit int) {
		lzotest.CheckOptimize(t, optimize, Decompress, streamtest.LZO1X, data, limit)
	})
}

func BenchmarkOptimize(b *testing.B) {
	for _, c := range oneOfEach() {
		b.Run(c.Name, func(b *testing.B) { lzotest.BenchmarkDecompress(b, c, optimize) })
	}
}
