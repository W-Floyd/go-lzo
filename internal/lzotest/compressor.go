// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Compressor is one that reproduces another, a program of which is named by the
// environment variable Oracle.
type Compressor struct {
	Name     string
	Compress compress
	Block    int // size of the blocks it works in, where inputs should have edges, or 0
	Oracle   string
	Program  string   // its name in Oracle, if that is a directory
	Args     []string // for the oracle

	// CompressDict is instead of Compress, for inputs with a dictionary. The
	// oracle then gets [u32le n][n bytes] of that before each input.
	CompressDict func(ctx context.Context, dst, src, dict []byte) ([]byte, error)
}

// Must is for a compressor whose context is never done.
func Must(out []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return out
}

// Pack is Compress without a context.
func (c Compressor) Pack(dst, src []byte) []byte {
	return Must(c.Compress(context.Background(), dst, src))
}

func (c Compressor) run(dst []byte, in Input) []byte {
	if c.CompressDict != nil {
		return Must(c.CompressDict(context.Background(), dst, in.Data, in.Dict))
	}
	return c.Pack(dst, in.Data)
}

func (c Compressor) ask(t testing.TB, all []Input) [][]byte {
	program := os.Getenv(c.Oracle)
	if c.Program != "" {
		program = filepath.Join(program, c.Program)
	}
	return oracle(t, all, c.CompressDict != nil, program, c.Args...)
}

// GoldenInputs is for a compressor that works in blocks of a size.
func GoldenInputs(block int) []Input {
	all := GenerateZeros([]int{31, 32, 33, 50, 239, 1000}, 0, 3)
	all = append(all, GenerateZeros([]int{4096}, 0, 8)...)
	all = append(all, GenerateZeros([]int{block - 1, block, block + 1, block + 20, block + 21, block + 32, 120000}, 0, 2)...)
	for _, n := range []int{1, 2, 3, 4, 18, 19, 237, 238, 239, 273, 274, 528, 529} {
		all = append(all, Input{Name: fmt.Sprintf("noise-%d", n), Data: NonZero(NewRNG(n), nil, n)})
	}
	all = append(all, ZeroGrid([]int{0, 1, 4, 5, 6}, []int{3, 4, 5, 11, 12, 2050, 2051, 2052, 2054, 2055, 2056, 4106}, []int{0, 16, 17, 20, 40})...)
	for _, length := range []int{4, 9, 10, 260, 261, 264, 265} {
		for _, dist := range []int{16384, 16385, 32767, 32768, 32769, 32830, 32831, 32832, 32895, 48703} {
			for _, rest := range []int{0, 3, 30} {
				all = append(all, Again(20, length, dist, rest))
			}
		}
	}
	for _, j := range []int{0, 1, 2, 3, 4, 11, 12, 13} {
		for _, rest := range []int{0, 20, 21, 22, 23, 24, 31, 32} {
			all = append(all, AtEnd(block, false, j, rest), AtEnd(block, true, j, rest))
		}
	}
	return all
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return fmt.Sprintf("%x", h[:4])
}

// Golden checks the compressors against a file with a line for each input: its
// name, and for each compressor the start of the SHA-256 of what the oracle
// writes. With update it first makes the file.
func Golden(t *testing.T, compressors []Compressor, all []Input, file string, update bool) {
	if update {
		lines := make([]string, len(all))
		for i, in := range all {
			lines[i] = in.Name
		}
		for _, c := range compressors {
			for i, out := range c.ask(t, all) {
				lines[i] += " " + sum(out)
			}
		}
		if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{}
	for line := range strings.Lines(string(golden)) {
		f := strings.Fields(line)
		want[f[0]] = f[1:]
	}
	if len(want) != len(all) {
		t.Errorf("%d golden lines for %d inputs", len(want), len(all))
	}
	for i, c := range compressors {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			for _, in := range all {
				sums := want[in.Name]
				if len(sums) != len(compressors) {
					t.Fatalf("%s: %d sums", in.Name, len(sums))
				}
				if sum(c.run(nil, in)) != sums[i] {
					t.Errorf("%s differs", in.Name)
				}
			}
		})
	}
}

// CompareOracles compares each compressor that has its oracle on many inputs.
// The other two environment variables are the seed and the amount of work. More
// is a group of inputs to add.
func CompareOracles(t *testing.T, compressors []Compressor, seedName, seedsName string, more ...Input) {
	seed, seeds := number(seedName, 1000), number(seedsName, 1)
	for _, c := range compressors {
		t.Run(c.Name, func(t *testing.T) {
			if os.Getenv(c.Oracle) == "" {
				t.Skip(c.Oracle, "is not set")
			}
			for _, g := range append(groups(c, seed, seeds), group{"more", more}) {
				t.Run(g.name, func(t *testing.T) {
					t.Parallel()
					wrong := 0
					for i, want := range c.ask(t, g.all) {
						if !bytes.Equal(c.run(nil, g.all[i]), want) {
							if wrong++; wrong <= 5 {
								t.Errorf("%s differs", g.all[i].Name)
							}
						}
					}
					t.Logf("%s group %s: %d cases, %d wrong", c.Name, g.name, len(g.all), wrong)
				})
			}
		})
	}
}

// Stamps checks that it doesn't matter to a stream.Scanner how many stamps there
// are. With so few they are lowered within inputs, and the table is cleared
// between them.
func Stamps(t *testing.T, name string, all []Input, scanner func(most int) compress) {
	t.Run(name, func(t *testing.T) {
		t.Parallel()
		for _, most := range []int{50000, 70000} {
			few := scanner(most)
			for _, in := range all {
				if !bytes.Equal(Must(few(t.Context(), nil, in.Data)), Must(scanner(1<<30)(t.Context(), nil, in.Data))) {
					t.Errorf("%s: differs with stamps up to %d", in.Name, most)
				}
			}
		}
	})
}

func number(name string, otherwise int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return otherwise
}

type group struct {
	name string
	all  []Input
}

func groups(c Compressor, seed, seeds int) []group {
	block := c.Block
	if c.CompressDict != nil {
		return dictGroups(seed, seeds)
	}
	if block == 0 {
		return levelGroups(seed, seeds)
	}
	var constants, strings, ends []Input
	for n := range 7000 {
		constants = append(constants, Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	for _, length := range []int{3, 4, 5, 8, 9, 10, 11, 33, 34, 259, 260, 261, 262, 263, 264, 265, 266, 516} {
		for _, near := range []int{2048, 16384, 32768, 32831, 32895, 40000, 48511, 49151} {
			for dist := near - 2; dist <= near+2; dist++ {
				for rest := range 24 {
					strings = append(strings, Again(4+rest, length, dist, rest))
				}
			}
		}
	}
	for j := -2; j < 30; j++ {
		for rest := range 40 {
			ends = append(ends, AtEnd(block, false, j, rest), AtEnd(block, true, j, rest))
		}
	}
	var edges []int
	for d := -25; d <= 45; d += 5 {
		edges = append(edges, block+d+seed%5, 2*block+d+seed%5)
	}
	return []group{
		{"tiny", Tiny(map[int]int{2: 13, 3: 9})},
		{"grid", ZeroGrid(UpTo(40), UpTo(40), UpTo(40))},
		{"constants", constants},
		{"small", GenerateZeros(UpTo(700), seed, 6*seeds)},
		{"pages", GenerateZeros([]int{4096}, seed, 500*seeds)},
		{"strings", strings},
		{"trigrams", GenerateTrigrams([]int{100, 3000, 4096, 9000, 30000, 100000}, seed, 40*seeds)},
		{"collisions", GenerateCollisions([]int{40, 100, 300, 4096, 50000}, seed, 300*seeds)},
		{"ends", ends},
		{"edges", GenerateZeros(edges, seed, 2*seeds)},
		{"large", GenerateZeros([]int{17000, 40000, 70000, 200000, 500000}, seed, 2*seeds)},
	}
}

func BenchmarkDecompress(b *testing.B, c Compressor, decompress decompress) {
	for _, set := range BenchmarkSets() {
		var packed [][]byte
		longest := 0
		for _, src := range set.All {
			packed = append(packed, c.Pack(nil, src))
			longest = max(longest, len(src))
		}
		b.Run(set.Name, func(b *testing.B) {
			b.SetBytes(int64(set.Size()))
			b.ReportAllocs()
			var dst []byte
			for b.Loop() {
				for _, in := range packed {
					var err error
					if dst, err = decompress(dst[:0], in, longest); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func Benchmark(b *testing.B, c Compressor) {
	for _, set := range BenchmarkSets() {
		b.Run(set.Name, func(b *testing.B) {
			b.SetBytes(int64(set.Size()))
			b.ReportAllocs()
			var dst []byte
			for b.Loop() {
				for _, src := range set.All {
					dst = c.Pack(dst[:0], src)
				}
			}
		})
	}
}
