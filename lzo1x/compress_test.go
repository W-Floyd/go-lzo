// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.txt with what the program named by LZO_ORACLE says")

const goldenFile = "testdata/golden.txt"

func goldenInputs() []input {
	all := generate([]int{3, 50, 239, 1000}, 0, 4)
	all = append(all, generate([]int{4096}, 0, 16)...)
	all = append(all, generate([]int{20000}, 0, 2)...)
	all = append(all, quick(generate([]int{120000}, 0, 2))...)
	all = append(all, lastPair(65536), lastPair(65537), lastPair(65538))
	// Input that is one literal run, at the limits of its encoding.
	for _, n := range []int{1, 2, 3, 4, 18, 19, 237, 238, 239, 273, 274, 528, 529} {
		all = append(all, input{fmt.Sprintf("noise-%d", n), symbols(256)(newRNG(n), n)})
	}
	return all
}

// quick leaves out the kinds with the longest chains, which when large would
// take most of the time.
func quick(all []input) []input {
	return slices.DeleteFunc(all, func(in input) bool {
		return strings.HasPrefix(in.name, "symbols") || strings.HasPrefix(in.name, "sparse")
	})
}

// lastPair ends in a match of 2 bytes. At 65537 bytes the search for it is the
// first to need the stamps brought down.
func lastPair(n int) input {
	r := newRNG(n)
	b := copyBack(r.noise(nil, n-9, 256), 100, 6)
	b = copyBack(r.noise(b, 1, 256), 50, 2)
	return input{fmt.Sprintf("lastpair-%d", n), b}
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
			sums := want[in.name]
			if len(sums) != 9 {
				t.Fatalf("%s: %d sums", in.name, len(sums))
			}
			if sum(Compress(nil, in.data, level)) != sums[level-1] {
				t.Errorf("%s: level %d differs", in.name, level)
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

func writeGolden(t *testing.T, all []input) {
	lines := make([]string, len(all))
	for i, in := range all {
		lines[i] = in.name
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
	all := append(goldenInputs(), tiny(map[int]int{2: 9, 3: 6})...)
	for n := range 600 {
		all = append(all, input{fmt.Sprintf("constant-%d", n), make([]byte, n)})
	}
	eachLevel(t, func(t *testing.T, level int) {
		for _, in := range all {
			checkRoundTrip(t, in, level)
		}
	})
}

func checkRoundTrip(t *testing.T, in input, level int) {
	t.Helper()
	prefix := []byte("kept")
	out := Compress(prefix, in.data, level)
	if !bytes.HasPrefix(out, prefix) {
		t.Fatalf("%s: level %d lost the start of dst", in.name, level)
	}
	back, err := decompress(out[len(prefix):])
	if err != nil || !bytes.Equal(back, in.data) {
		t.Fatalf("%s: level %d does not round trip: %v", in.name, level, err)
	}
	if back, err = Decompress(prefix, out[len(prefix):], len(in.data)); err != nil || !bytes.Equal(back[len(prefix):], in.data) {
		t.Fatalf("%s: level %d does not round trip with Decompress: %v", in.name, level, err)
	}
}

// Results must not depend on what the finder did before.
func TestReuse(t *testing.T) {
	f := newFinder()
	for _, in := range quick(generate([]int{2, 300, 4096, 30000, 65534, 65535, 65536, 65537, 100000}, 50, 1)) {
		for _, level := range []int{1, 5, 8, 9} {
			if !bytes.Equal(parseWith(f, in.data, level), parseWith(newFinder(), in.data, level)) {
				t.Errorf("%s: level %d differs with a used finder", in.name, level)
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
	all := generate([]int{4096}, 70, 2)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for _, in := range all {
				back, err := Decompress(nil, Compress(nil, in.data, 8), len(in.data))
				if err != nil || !bytes.Equal(back, in.data) {
					t.Errorf("%s: does not round trip: %v", in.name, err)
				}
			}
		})
	}
	wg.Wait()
}

func TestAllocations(t *testing.T) {
	src := words(newRNG(0), 4096)
	dst := Compress(nil, src, 8)
	// The pool may be emptied by a collection, so allow for a rare one.
	if n := testing.AllocsPerRun(1000, func() { dst = Compress(dst[:0], src, 8) }); n >= 1 {
		t.Errorf("%v allocations per call", n)
	}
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
	for _, in := range generate([]int{40, 700}, 0, 1) {
		f.Add(in.data, 8)
	}
	f.Fuzz(func(t *testing.T, data []byte, level int) {
		checkRoundTrip(t, input{"fuzz", data}, int(uint(level)%9)+1)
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

	runs := generate([]int{0}, 0, 1)
	for n := range 700 {
		runs = append(runs, input{fmt.Sprintf("noise-%d", n), symbols(256)(newRNG(seed+n), n)})
	}
	for n := range 6500 {
		runs = append(runs, input{fmt.Sprintf("constant-%d", n), make([]byte, n)})
	}
	groups := []struct {
		name string
		all  []input
	}{
		{"tiny", tiny(map[int]int{2: 14, 3: 9, 4: 7})},
		{"runs", runs},
		{"short", generate([]int{10, 30, 100, 300, 1000}, seed, 60*seeds)},
		{"blocks", generate([]int{4096}, seed, 200*seeds)},
		{"large", generate([]int{17000, 40000, 70000, 200000}, seed, 4*seeds)},
		{"huge", generate([]int{500000}, seed, seeds)},
		{"pairs", pairBlocks(t)},
	}
	for _, g := range groups {
		for level := 1; level <= 9; level++ {
			t.Run(fmt.Sprintf("%s/%d", g.name, level), func(t *testing.T) {
				t.Parallel()
				wrong := 0
				for i, want := range oracle(t, level, g.all) {
					if !bytes.Equal(Compress(nil, g.all[i].data, level), want) {
						if wrong++; wrong <= 5 {
							t.Errorf("%s differs", g.all[i].name)
						}
					}
				}
				t.Logf("group %s level %d: %d cases, %d wrong", g.name, level, len(g.all), wrong)
			})
		}
	}
}

// oracle runs the real library, one process for all inputs of a level.
func oracle(t *testing.T, level int, all []input) [][]byte {
	t.Helper()
	cmd := exec.Command(os.Getenv("LZO_ORACLE"), strconv.Itoa(level))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		w := bufio.NewWriter(stdin)
		for _, in := range all {
			binary.Write(w, binary.LittleEndian, uint32(len(in.data)))
			w.Write(in.data)
		}
		w.Flush()
		stdin.Close()
	}()
	r := bufio.NewReader(stdout)
	outs := make([][]byte, len(all))
	for i := range outs {
		if outs[i], err = record(r); err != nil {
			t.Fatalf("answer %d of the oracle: %v", i, err)
		}
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	return outs
}

func record(r io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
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
			plain, err := record(r)
			if err != nil {
				t.Fatal(err)
			}
			packed, err := record(r)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, pair{plain, packed})
		}
	}
	return all
}

func pairBlocks(t *testing.T) (all []input) {
	for i, p := range readPairs(t) {
		if i%7 == 0 {
			all = append(all, input{fmt.Sprintf("pair-%d", i), p.plain})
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
	for _, in := range generate([]int{4096}, 0, 16) {
		blocks = append(blocks, in.data)
	}
	for _, p := range readPairs(b) {
		pairs = append(pairs, p.plain)
	}
	large := [][]byte{mixed(newRNG(1), 1<<20)}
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
