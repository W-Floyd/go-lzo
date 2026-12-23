// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.txt with what the program named by LZORLE_ORACLE says")

const goldenFile = "testdata/golden.txt"

// written are streams as the compressor writes them.
var written = []lzotest.Example{
	{Name: "nothing", In: "11 01 | 11 00 00"},
	{Name: "1 byte", In: "11 01 | 12 61 | 11 00 00", Out: "a"},
	{Name: "31 bytes", In: "11 01 | 30 61*31 | 11 00 00", Out: "a*31"},
	{Name: "31 zeros", In: "11 01 | 30 00*31 | 11 00 00", Out: "_*31"},
	{Name: "32 zeros", In: "11 01 | 02 00*5 | 1b fc ff 00 | 00 02 00*20 | 11 00 00", Out: "_*32"},
	{Name: "run of 2 before a zero run", In: "11 01 | 02 61*5 | 1a fe ff 00 62 63 | 1b fc ff 00 | 00 02 61*20 | 11 00 00", Out: "a*5 _*6 bc _*7 a*20"},
	{Name: "match of length 4, distance 7, with a tail of 1", In: "11 01 | 05 61 62 63 64 65 66 67 68 | 1a fe ff 00 69 6a | 18 fd ff 00 6b | 79 00 6c | 18 fc ff 00 | 00 02 61*20 | 11 00 00", Out: "abcdefgh _*6 ij _*4 k ij__ l _*4 a*20"},
}

func TestWritten(t *testing.T) {
	lzotest.Examples(t, Decompress, written)
	for _, e := range written {
		if got, want := Compress(nil, e.Output(t)), e.Input(t); !bytes.Equal(got, want) {
			t.Errorf("%s: % x, want % x", e.Name, got, want)
		}
	}
}

func TestLiteralSize(t *testing.T) {
	for n := range 1100 {
		want := n + 6
		switch {
		case n == 0:
			want = 5
		case n > 238:
			want = n + 7 + (n-19)/255
		}
		if got := len(Compress(nil, nonzero(lzotest.NewRNG(1), nil, n))); got != want {
			t.Errorf("%d literals take %d bytes, want %d", n, got, want)
		}
	}
}

func goldenInputs() []lzotest.Input {
	all := inputs([]int{31, 32, 33, 50, 239, 1000}, 0, 3)
	all = append(all, inputs([]int{4096}, 0, 8)...)
	all = append(all, inputs([]int{blockSize - 1, blockSize, blockSize + 1, blockSize + 20, blockSize + 21, blockSize + 32, 120000}, 0, 2)...)
	for _, n := range []int{1, 2, 3, 4, 18, 19, 237, 238, 239, 273, 274, 528, 529} {
		all = append(all, lzotest.Input{Name: fmt.Sprintf("noise-%d", n), Data: nonzero(lzotest.NewRNG(n), nil, n)})
	}
	all = append(all, zeroGrid([]int{0, 1, 4, 5, 6}, []int{3, 4, 5, 11, 12, 2050, 2051, 2052, 2054, 2055, 2056, 4106}, []int{0, 16, 17, 20, 40})...)
	for _, length := range []int{4, 9, 10, 260, 261, 264, 265} {
		for _, dist := range []int{16384, 16385, 32767, 32768, 32769, 32830, 32831, 32832, 32895, 48703} {
			for _, rest := range []int{0, 3, 30} {
				all = append(all, again(20, length, dist, rest))
			}
		}
	}
	for _, j := range []int{0, 1, 2, 3, 4, 11, 12, 13} {
		for _, rest := range []int{0, 20, 21, 22, 23, 24, 31, 32} {
			all = append(all, atEnd(false, j, rest), atEnd(true, j, rest))
		}
	}
	return all
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return fmt.Sprintf("%x", h[:4])
}

// Each line of the golden file is an input's name and the start of the SHA-256
// of the kernel's output.
func TestGolden(t *testing.T) {
	all := goldenInputs()
	if *update {
		var lines strings.Builder
		for i, out := range lzotest.Oracle(t, all, os.Getenv("LZORLE_ORACLE")) {
			fmt.Fprintln(&lines, all[i].Name, sum(out))
		}
		if err := os.WriteFile(goldenFile, []byte(lines.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for line := range strings.Lines(string(file)) {
		name, s, _ := strings.Cut(strings.TrimSpace(line), " ")
		want[name] = s
	}
	if len(want) != len(all) {
		t.Errorf("%d golden lines for %d inputs", len(want), len(all))
	}
	for _, in := range all {
		if sum(Compress(nil, in.Data)) != want[in.Name] {
			t.Errorf("%s differs", in.Name)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	all := goldenInputs()
	for n := range 600 {
		all = append(all, lzotest.Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	all = append(all, lzotest.Input{Name: "worst", Data: bytes.Repeat([]byte("abcd\x00\x00\x00\x00"), 1000)})
	for _, in := range all {
		checkRoundTrip(t, in)
	}
}

func checkRoundTrip(t *testing.T, in lzotest.Input) {
	t.Helper()
	prefix := []byte("kept")
	out := Compress(prefix, in.Data)
	if !bytes.HasPrefix(out, prefix) {
		t.Fatalf("%s: lost the start of dst", in.Name)
	}
	out = out[len(prefix):]
	if n := len(in.Data); len(out) > n+n/8+6 {
		t.Fatalf("%s: %d bytes from %d", in.Name, len(out), n)
	}
	if back, ok := reference(out, len(in.Data)); !ok || !bytes.Equal(back, in.Data) {
		t.Fatalf("%s: does not round trip", in.Name)
	}
	if back, err := Decompress(prefix, out, len(in.Data)); err != nil || !bytes.Equal(back[len(prefix):], in.Data) {
		t.Fatalf("%s: does not round trip with Decompress: %v", in.Name, err)
	}
}

func TestConcurrent(t *testing.T) {
	all := inputs([]int{4096}, 70, 2)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for _, in := range all {
				back, err := Decompress(nil, Compress(nil, in.Data), len(in.Data))
				if err != nil || !bytes.Equal(back, in.Data) {
					t.Errorf("%s: does not round trip: %v", in.Name, err)
				}
			}
		})
	}
	wg.Wait()
}

func TestAllocations(t *testing.T) {
	src := zeroRuns(lzotest.NewRNG(0), 60000)
	dst := Compress(nil, src)
	if n := testing.AllocsPerRun(100, func() { dst = Compress(dst[:0], src) }); n != 0 {
		t.Errorf("%v allocations per call", n)
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, in := range inputs([]int{40, 700}, 0, 1) {
		f.Add(in.Data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkRoundTrip(t, lzotest.Input{Name: "fuzz", Data: data})
	})
}

// TestOracle takes the seed and the amount of work from LZORLE_SEED and
// LZORLE_SEEDS.
func TestOracle(t *testing.T) {
	program := os.Getenv("LZORLE_ORACLE")
	if program == "" {
		t.Skip("LZORLE_ORACLE is not set")
	}
	number := func(name string, otherwise int) int {
		if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
			return n
		}
		return otherwise
	}
	seed, seeds := number("LZORLE_SEED", 1000), number("LZORLE_SEEDS", 1)

	runs := []lzotest.Input{}
	for n := range 7000 {
		runs = append(runs, lzotest.Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	var strings, ends []lzotest.Input
	for _, length := range []int{3, 4, 5, 8, 9, 10, 11, 33, 34, 259, 260, 261, 262, 263, 264, 265, 266, 516} {
		for _, near := range []int{2048, 16384, 32768, 32831, 32895, 40000, 48511} {
			for dist := near - 2; dist <= near+2; dist++ {
				for rest := range 24 {
					strings = append(strings, again(4+rest, length, dist, rest))
				}
			}
		}
	}
	for j := -2; j < 30; j++ {
		for rest := range 40 {
			ends = append(ends, atEnd(false, j, rest), atEnd(true, j, rest))
		}
	}
	edges := []int{}
	for d := -25; d <= 45; d += 5 {
		edges = append(edges, blockSize+d+seed%5, 2*blockSize+d+seed%5)
	}
	for _, g := range []struct {
		name string
		all  []lzotest.Input
	}{
		{"tiny", lzotest.Tiny(map[int]int{2: 13, 3: 6})},
		{"grid", zeroGrid(upTo(40), upTo(40), upTo(40))},
		{"runs", runs},
		{"small", inputs(upTo(700), seed, 6*seeds)},
		{"pages", inputs([]int{4096}, seed, 500*seeds)},
		{"strings", strings},
		{"ends", ends},
		{"edges", inputs(edges, seed, 2*seeds)},
		{"large", inputs([]int{17000, 40000, 70000, 200000, 500000}, seed, 2*seeds)},
	} {
		t.Run(g.name, func(t *testing.T) {
			t.Parallel()
			wrong := 0
			for i, want := range lzotest.Oracle(t, g.all, program) {
				if !bytes.Equal(Compress(nil, g.all[i].Data), want) {
					if wrong++; wrong <= 5 {
						t.Errorf("%s differs", g.all[i].Name)
					}
				}
			}
			t.Logf("group %s: %d cases, %d wrong", g.name, len(g.all), wrong)
		})
	}
}

func BenchmarkCompress(b *testing.B) {
	for _, set := range benchmarkSets() {
		b.Run(set.name, func(b *testing.B) {
			b.SetBytes(int64(set.size()))
			b.ReportAllocs()
			var dst []byte
			for b.Loop() {
				for _, src := range set.all {
					dst = Compress(dst[:0], src)
				}
			}
		})
	}
}
