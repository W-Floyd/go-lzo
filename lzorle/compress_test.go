// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"sync"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.txt with what the program named by LZORLE_ORACLE says")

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
		if got, want := lzotest.Must(Compress(context.Background(), nil, e.Output(t))), e.Input(t); !bytes.Equal(got, want) {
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
		if got := len(lzotest.Must(Compress(context.Background(), nil, lzotest.NonZero(lzotest.NewRNG(1), nil, n)))); got != want {
			t.Errorf("%d literals take %d bytes, want %d", n, got, want)
		}
	}
}

func compressors() []lzotest.Compressor {
	return []lzotest.Compressor{{Name: "Compress", Compress: Compress, Block: blockSize, Oracle: "LZORLE_ORACLE"}}
}

// Each line of the golden file is an input's name and the start of the SHA-256
// of the kernel's output.
func TestGolden(t *testing.T) {
	lzotest.Golden(t, compressors(), lzotest.GoldenInputs(blockSize), "testdata/golden.txt", *update)
}

func TestRoundTrip(t *testing.T) {
	all := lzotest.GoldenInputs(blockSize)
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
	out := lzotest.Must(Compress(context.Background(), prefix, in.Data))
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
	all := lzotest.GenerateZeros([]int{4096}, 70, 2)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for _, in := range all {
				back, err := Decompress(nil, lzotest.Must(Compress(context.Background(), nil, in.Data)), len(in.Data))
				if err != nil || !bytes.Equal(back, in.Data) {
					t.Errorf("%s: does not round trip: %v", in.Name, err)
				}
			}
		})
	}
	wg.Wait()
}

func TestAllocations(t *testing.T) {
	src := lzotest.ZeroRuns(lzotest.NewRNG(0), 60000)
	dst := lzotest.Must(Compress(context.Background(), nil, src))
	if n := testing.AllocsPerRun(100, func() { dst = lzotest.Must(Compress(context.Background(), dst[:0], src)) }); n != 0 {
		t.Errorf("%v allocations per call", n)
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, in := range lzotest.GenerateZeros([]int{40, 700}, 0, 1) {
		f.Add(in.Data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkRoundTrip(t, lzotest.Input{Name: "fuzz", Data: data})
	})
}

// TestOracle takes the seed and the amount of work from LZORLE_SEED and
// LZORLE_SEEDS.
func TestOracle(t *testing.T) {
	lzotest.CompareOracles(t, compressors(), "LZORLE_SEED", "LZORLE_SEEDS")
}

func BenchmarkCompress(b *testing.B) { lzotest.Benchmark(b, compressors()[0]) }
