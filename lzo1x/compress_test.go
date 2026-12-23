// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

var update = flag.Bool("update", false, "rewrite the golden files with what the programs named by LZO_ORACLE, LZO_LINUX_ORACLE and LZO_LINUX_OLD_ORACLE say")

const goldenFile = "testdata/golden.txt"

func goldenInputs() []lzotest.Input {
	all := lzotest.Generate([]int{3, 50, 239, 1000}, 0, 4)
	all = append(all, lzotest.Generate([]int{4096}, 0, 16)...)
	all = append(all, lzotest.Generate([]int{20000}, 0, 2)...)
	all = append(all, quick(lzotest.Generate([]int{120000}, 0, 2))...)
	all = append(all, lastPair(65536), lastPair(65537), lastPair(65538))
	// Input that is one literal run, at the limits of its encoding.
	for _, n := range []int{1, 2, 3, 4, 18, 19, 237, 238, 239, 273, 274, 528, 529} {
		all = append(all, lzotest.Input{Name: fmt.Sprintf("noise-%d", n), Data: lzotest.Symbols(256)(lzotest.NewRNG(n), n)})
	}
	return all
}

// quick leaves out the kinds with the longest chains, which when large would
// take most of the time.
func quick(all []lzotest.Input) []lzotest.Input {
	return slices.DeleteFunc(all, func(in lzotest.Input) bool {
		return strings.HasPrefix(in.Name, "symbols") || strings.HasPrefix(in.Name, "sparse")
	})
}

// lastPair ends in a match of 2 bytes. At 65537 bytes the search for it is the
// first to need the stamps brought down.
func lastPair(n int) lzotest.Input {
	r := lzotest.NewRNG(n)
	b := lzotest.CopyBack(r.Noise(nil, n-9, 256), 100, 6)
	b = lzotest.CopyBack(r.Noise(b, 1, 256), 50, 2)
	return lzotest.Input{Name: fmt.Sprintf("lastpair-%d", n), Data: b}
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return fmt.Sprintf("%x", h[:4])
}

// Each line of the golden file is an input's name and the start of the SHA-256
// of the real library's output at levels 1 to 9.
func TestGolden(t *testing.T) {
	all := goldenInputs()
	if *update {
		writeGolden(t, all)
	}
	file, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{}
	for line := range strings.Lines(string(file)) {
		f := strings.Fields(line)
		want[f[0]] = f[1:]
	}
	if len(want) != len(all) {
		t.Errorf("%d golden lines for %d inputs", len(want), len(all))
	}
	eachLevel(t, func(t *testing.T, level int) {
		for _, in := range all {
			sums := want[in.Name]
			if len(sums) != 9 {
				t.Fatalf("%s: %d sums", in.Name, len(sums))
			}
			if sum(Compress(nil, in.Data, level)) != sums[level-1] {
				t.Errorf("%s: level %d differs", in.Name, level)
			}
		}
	})
}

func eachLevel(t *testing.T, test func(t *testing.T, level int)) {
	for level := 1; level <= 9; level++ {
		t.Run(strconv.Itoa(level), func(t *testing.T) {
			t.Parallel()
			test(t, level)
		})
	}
}

func writeGolden(t *testing.T, all []lzotest.Input) {
	lines := make([]string, len(all))
	for i, in := range all {
		lines[i] = in.Name
	}
	for level := 1; level <= 9; level++ {
		for i, out := range oracle(t, level, all) {
			lines[i] += " " + sum(out)
		}
	}
	if err := os.WriteFile(goldenFile, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTrip(t *testing.T) {
	all := append(goldenInputs(), lzotest.Tiny(map[int]int{2: 9, 3: 6})...)
	for n := range 600 {
		all = append(all, lzotest.Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	eachLevel(t, func(t *testing.T, level int) {
		for _, in := range all {
			checkRoundTrip(t, in, level)
		}
	})
}

func checkRoundTrip(t *testing.T, in lzotest.Input, level int) {
	t.Helper()
	prefix := []byte("kept")
	out := Compress(prefix, in.Data, level)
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

// Results must not depend on what the finder did before.
func TestReuse(t *testing.T) {
	f := newFinder()
	for _, in := range quick(lzotest.Generate([]int{2, 300, 4096, 30000, 65534, 65535, 65536, 65537, 100000}, 50, 1)) {
		for _, level := range []int{1, 5, 8, 9} {
			if !bytes.Equal(parseWith(f, in.Data, level), parseWith(newFinder(), in.Data, level)) {
				t.Errorf("%s: level %d differs with a used finder", in.Name, level)
			}
		}
	}
}

func parseWith(f *finder, src []byte, level int) []byte {
	f.begin(src)
	defer f.end()
	return parse(nil, f, &levels[level])
}

func TestConcurrent(t *testing.T) {
	all := lzotest.Generate([]int{4096}, 70, 2)
	for _, c := range oneOfEach() {
		t.Run(c.Name, func(t *testing.T) {
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					for _, in := range all {
						back, err := Decompress(nil, c.Compress(nil, in.Data), len(in.Data))
						if err != nil || !bytes.Equal(back, in.Data) {
							t.Errorf("%s: does not round trip: %v", in.Name, err)
						}
					}
				})
			}
			wg.Wait()
		})
	}
}

func TestAllocations(t *testing.T) {
	src := lzotest.Words(lzotest.NewRNG(0), 4096)
	for _, c := range oneOfEach() {
		dst := c.Compress(nil, src)
		// The pool may be emptied by a collection, so allow for a rare one.
		if n := testing.AllocsPerRun(1000, func() { dst = c.Compress(dst[:0], src) }); n >= 1 {
			t.Errorf("%s: %v allocations per call", c.Name, n)
		}
	}
}

func oneOfEach() []lzotest.Compressor {
	level8 := func(dst, src []byte) []byte { return Compress(dst, src, 8) }
	return append(linux(), lzotest.Compressor{Name: "8", Compress: level8})
}

func TestLevelOutOfRange(t *testing.T) {
	for _, level := range []int{-1, 0, 10} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("level %d did not panic", level)
				}
			}()
			Compress(nil, nil, level)
		}()
	}
}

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
	if os.Getenv("LZO_ORACLE") == "" {
		t.Skip("LZO_ORACLE is not set")
	}
	number := func(name string, otherwise int) int {
		if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
			return n
		}
		return otherwise
	}
	seed, seeds := number("LZO_SEED", 1000), number("LZO_SEEDS", 1)

	runs := lzotest.Generate([]int{0}, 0, 1)
	for n := range 700 {
		runs = append(runs, lzotest.Input{Name: fmt.Sprintf("noise-%d", n), Data: lzotest.Symbols(256)(lzotest.NewRNG(seed+n), n)})
	}
	for n := range 6500 {
		runs = append(runs, lzotest.Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	groups := []struct {
		name string
		all  []lzotest.Input
	}{
		{"tiny", lzotest.Tiny(map[int]int{2: 14, 3: 9, 4: 7})},
		{"runs", runs},
		{"short", lzotest.Generate([]int{10, 30, 100, 300, 1000}, seed, 60*seeds)},
		{"blocks", lzotest.Generate([]int{4096}, seed, 200*seeds)},
		{"large", lzotest.Generate([]int{17000, 40000, 70000, 200000}, seed, 4*seeds)},
		{"huge", lzotest.Generate([]int{500000}, seed, seeds)},
		{"pairs", pairBlocks(t)},
	}
	for _, g := range groups {
		for level := 1; level <= 9; level++ {
			t.Run(fmt.Sprintf("%s/%d", g.name, level), func(t *testing.T) {
				t.Parallel()
				wrong := 0
				for i, want := range oracle(t, level, g.all) {
					if !bytes.Equal(Compress(nil, g.all[i].Data, level), want) {
						if wrong++; wrong <= 5 {
							t.Errorf("%s differs", g.all[i].Name)
						}
					}
				}
				t.Logf("group %s level %d: %d cases, %d wrong", g.name, level, len(g.all), wrong)
			})
		}
	}
}

// oracle runs the real library, one process for all inputs of a level.
func oracle(t *testing.T, level int, all []lzotest.Input) [][]byte {
	t.Helper()
	return lzotest.Oracle(t, all, os.Getenv("LZO_ORACLE"), strconv.Itoa(level))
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
		if !bytes.Equal(Compress(nil, p.plain, 8), p.packed) {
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
						dst = Compress(dst[:0], src, level)
					}
				}
			})
		}
	}
}
