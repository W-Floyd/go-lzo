// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

var update = flag.Bool("update", false, "rewrite the golden files with what the programs named by LZO_ORACLE, LZO_LINUX_ORACLE and so on say")

func levels() []lzotest.Compressor { return lzotest.Levels(Compress, "LZO_ORACLE") }

// Each line of the golden file is an input's name and the start of the SHA-256
// of the real library's output at levels 1 to 9.
func TestGolden(t *testing.T) {
	lzotest.Golden(t, levels(), lzotest.LevelInputs(16), "testdata/golden.txt", *update)
}

func TestRoundTrip(t *testing.T) {
	all := append(lzotest.LevelInputs(16), lzotest.Tiny(map[int]int{2: 9, 3: 6})...)
	for n := range 600 {
		all = append(all, lzotest.Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	for level := 1; level <= 9; level++ {
		t.Run(strconv.Itoa(level), func(t *testing.T) {
			t.Parallel()
			for _, in := range all {
				checkRoundTrip(t, in, level)
			}
		})
	}
}

func checkRoundTrip(t *testing.T, in lzotest.Input, level int) {
	t.Helper()
	prefix := []byte("kept")
	out := lzotest.Must(Compress(context.Background(), prefix, in.Data, level))
	if !bytes.HasPrefix(out, prefix) {
		t.Fatalf("%s: level %d lost the start of dst", in.Name, level)
	}
	back, err := decompress(out[len(prefix):])
	if err != nil || !bytes.Equal(back, in.Data) {
		t.Fatalf("%s: level %d does not round trip: %v", in.Name, level, err)
	}
	if back, err = Decompress(prefix, out[len(prefix):], len(in.Data)); err != nil || !bytes.Equal(back[len(prefix):], in.Data) {
		t.Fatalf("%s: level %d does not round trip with Decompress: %v", in.Name, level, err)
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

func oneOfEach() []lzotest.Compressor { return append(fast(), levels()[7]) }

func TestLevelOutOfRange(t *testing.T) { lzotest.OutOfRange(t, Compress) }

func FuzzRoundTrip(f *testing.F) {
	for _, in := range lzotest.Generate([]int{40, 700}, 0, 1) {
		f.Add(in.Data, 8)
	}
	f.Fuzz(func(t *testing.T, data []byte, level int) {
		checkRoundTrip(t, lzotest.Input{Name: "fuzz", Data: data}, int(uint(level)%9)+1)
	})
}

// TestOracle takes the seed and the amount of work from LZO_SEED and LZO_SEEDS.
func TestOracle(t *testing.T) {
	lzotest.CompareOracles(t, levels(), "LZO_SEED", "LZO_SEEDS", pairBlocks(t)...)
}

type pair struct{ plain, packed []byte }

func readPairs(t testing.TB) (all []pair) {
	names, err := filepath.Glob(os.Getenv("LZO_PAIRS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for r := bytes.NewReader(b); r.Len() > 0; {
			plain, err := lzotest.Record(r)
			if err != nil {
				t.Fatal(err)
			}
			packed, err := lzotest.Record(r)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, pair{plain, packed})
		}
	}
	return all
}

func pairBlocks(t *testing.T) (all []lzotest.Input) {
	for i, p := range readPairs(t) {
		if i%7 == 0 {
			all = append(all, lzotest.Input{Name: fmt.Sprintf("pair-%d", i), Data: p.plain})
		}
	}
	return all
}

func TestPairs(t *testing.T) {
	all := readPairs(t)
	if len(all) == 0 {
		t.Skip("LZO_PAIRS is not set")
	}
	wrong := 0
	for i, p := range all {
		if !bytes.Equal(lzotest.Must(Compress(context.Background(), nil, p.plain, 8)), p.packed) {
			if wrong++; wrong <= 5 {
				t.Errorf("pair %d differs", i)
			}
		}
	}
	t.Logf("%d pairs, %d wrong", len(all), wrong)
}

type benchmarkSet struct {
	name string
	all  [][]byte
	size int
}

func benchmarkSets(b *testing.B) (sets []benchmarkSet) {
	var blocks, pairs [][]byte
	for _, in := range lzotest.Generate([]int{4096}, 0, 16) {
		blocks = append(blocks, in.Data)
	}
	for _, p := range readPairs(b) {
		pairs = append(pairs, p.plain)
	}
	large := [][]byte{lzotest.Mixed(lzotest.NewRNG(1), 1<<20)}
	for _, set := range []benchmarkSet{{"4K", blocks, 0}, {"1M", large, 0}, {"pairs", pairs, 0}} {
		if len(set.all) == 0 {
			continue
		}
		for _, src := range set.all {
			set.size += len(src)
		}
		sets = append(sets, set)
	}
	return sets
}

func BenchmarkCompress(b *testing.B) {
	for _, set := range benchmarkSets(b) {
		for _, level := range []int{1, 8, 9} {
			b.Run(fmt.Sprintf("%s/%d", set.name, level), func(b *testing.B) {
				b.SetBytes(int64(set.size))
				b.ReportAllocs()
				var dst []byte
				for b.Loop() {
					for _, src := range set.all {
						dst = lzotest.Must(Compress(context.Background(), dst[:0], src, level))
					}
				}
			})
		}
	}
}
