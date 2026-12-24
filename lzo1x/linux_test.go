// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/internal/stream"
)

func linux() []lzotest.Compressor {
	return []lzotest.Compressor{
		{Name: "Linux", Compress: CompressLinux, Block: blockSize, Oracle: "LZO_LINUX_ORACLE"},
		{Name: "LinuxOld", Compress: CompressLinuxOld, Block: blockSize, Oracle: "LZO_LINUX_OLD_ORACLE"},
	}
}

func library() []lzotest.Compressor {
	return []lzotest.Compressor{
		{Name: "1", Compress: Compress1, Block: blockSize, Oracle: "LZO_1_ORACLE"},
		{Name: "1(11)", Compress: Compress1v11, Block: blockSize, Oracle: "LZO_1_11_ORACLE"},
		{Name: "1(12)", Compress: Compress1v12, Block: blockSize, Oracle: "LZO_1_12_ORACLE"},
		{Name: "1(15)", Compress: Compress1v15, Block: blockSize, Oracle: "LZO_1_15_ORACLE"},
	}
}

func libraryOld() []lzotest.Compressor {
	return []lzotest.Compressor{
		{Name: "1(15)Old", Compress: Compress1v15Old, Block: blockSize, Oracle: "LZO_1_15_OLD_ORACLE"},
		{Name: "1(11)Old", Compress: Compress1v11Old, Block: blockSize, Oracle: "LZO_1_11_OLD_ORACLE"},
		{Name: "1(12)Old", Compress: Compress1v12Old, Block: blockSize, Oracle: "LZO_1_12_OLD_ORACLE"},
	}
}

func fast() []lzotest.Compressor { return slices.Concat(linux(), library(), libraryOld()) }

const (
	current = "Linux 1 1(11) 1(12) 1(15)"
	old     = "LinuxOld 1(15)Old " + small
	small   = "1(11)Old 1(12)Old" // these hash three bytes, not four
)

// linuxWritten are streams as the kernel's and the library's fast compressors
// write them, by the names of those that do.
var linuxWritten = []struct {
	lzotest.Example
	by string
}{
	{lzotest.Example{Name: "nothing", In: "11 00 00"}, old + " " + current},
	{lzotest.Example{Name: "1 byte", In: "12 61 | 11 00 00", Out: "a"}, old + " " + current},
	{lzotest.Example{Name: "18 bytes", In: "23 61*18 | 11 00 00", Out: "a*18"}, old + " " + current},
	{lzotest.Example{Name: "19 bytes", In: "02 61*5 | 2c 00 00 | 11 00 00", Out: "a*19"}, old},
	{lzotest.Example{Name: "31 bytes", In: "30 61*31 | 11 00 00", Out: "a*31"}, current},
	{lzotest.Example{Name: "32 bytes", In: "02 61*5 | 2a 10 00 | 0c 61*15 | 11 00 00", Out: "a*32"}, current},
	{lzotest.Example{Name: "32 zeros", In: "02 00*5 | 2a 10 00 | 0c 00*15 | 11 00 00", Out: "_*32"}, current},
	{lzotest.Example{Name: "32 bytes, old", In: "02 61*5 | 39 00 00 | 11 00 00", Out: "a*32"}, old},
	{lzotest.Example{Name: "last run of 2", In: "02 61*5 | 2d 02 00 62 63 | 11 00 00", Out: "a*20 bc"}, old},
	{lzotest.Example{
		Name: "length 3, where the fourth byte differs by 8",
		In:   "06 61 62 63 64 65 66 67 68 78 | 50 00 | 08 70 71 72 73 74 75 76 77 79 7a 30 | 11 00 00",
		Out:  "abcdefghx efg pqrstuvwyz0",
	}, "LinuxOld " + small},
	{lzotest.Example{
		Name: "length 3, where the fourth byte differs by 16",
		In:   "06 61 62 63 64 65 66 67 68 7a | 50 00 | 08 78 71 72 73 74 75 76 77 79 7a 30 | 11 00 00",
		Out:  "abcdefghz efg xqrstuvwyz0",
	}, old},
	{lzotest.Example{
		Name: "length 3, where the fourth byte differs by 1",
		In:   "06 61 62 63 64 65 66 67 68 7a | 50 00 | 08 69 71 72 73 74 75 76 77 79 7a 30 | 11 00 00",
		Out:  "abcdefghz efg iqrstuvwyz0",
	}, small},
}

func TestLinuxWritten(t *testing.T) {
	for _, row := range linuxWritten {
		lzotest.Examples(t, Decompress, []lzotest.Example{row.Example})
		for _, c := range fast() {
			same := bytes.Equal(c.Compress(nil, row.Output(t)), row.Input(t))
			if listed := bytes.Contains([]byte(" "+row.by+" "), []byte(" "+c.Name+" ")); same != listed {
				t.Errorf("%s: written by %s: %v", row.Name, c.Name, same)
			}
		}
	}
}

func TestLinuxLiteralSize(t *testing.T) {
	for n := range 1100 {
		want := n + 4
		switch {
		case n == 0:
			want = 3
		case n > 238:
			want = n + 5 + (n-19)/255
		}
		for _, c := range fast() {
			if got := len(c.Compress(nil, lzotest.NonZero(lzotest.NewRNG(1), nil, n))); got != want {
				t.Errorf("%s: %d literals take %d bytes, want %d", c.Name, n, got, want)
			}
		}
	}
}

func linuxInputs() []lzotest.Input {
	all := lzotest.GoldenInputs(blockSize)
	all = append(all, lzotest.GenerateTrigrams([]int{100, 4096, 30000, 100000}, 0, 8)...)
	all = append(all, lzotest.ZeroGrid([]int{2, 7}, lzotest.UpTo(20), []int{0, 1, 2, 3, 12, 13, 14})...)
	for _, length := range []int{3, 4, 8, 9, 33, 34} {
		for _, dist := range []int{2047, 2048, 2049, 49150, 49151, 49152} {
			for _, rest := range []int{0, 1, 9, 10, 11, 20} {
				all = append(all, lzotest.Again(30, length, dist, rest))
			}
		}
	}
	return all
}

// Each line of the golden file is an input's name and the starts of the SHA-256
// of the output of Linux since 3.9 and before.
func TestLinuxGolden(t *testing.T) {
	lzotest.Golden(t, linux(), linuxInputs(), "testdata/linux.txt", *update)
}

func libraryInputs() []lzotest.Input {
	return append(linuxInputs(), lzotest.GenerateCollisions([]int{40, 100, 300, 4096, 50000}, 0, 8)...)
}

func smallInputs() []lzotest.Input { return append(libraryInputs(), lzotest.Expanding(22000)) }

// The same for LZO1X-1, 1(11), 1(12) and 1(15) of LZO 2.10, 1(15) of 2.04, and
// 1(11) and 1(12) of that.
func TestLibraryGolden(t *testing.T) {
	lzotest.Golden(t, library(), libraryInputs(), "testdata/library.txt", *update)
	lzotest.Golden(t, libraryOld()[:1], libraryInputs(), "testdata/library-old.txt", *update)
	lzotest.Golden(t, libraryOld()[1:], smallInputs(), "testdata/library-old-small.txt", *update)
}

func TestLinuxRoundTrip(t *testing.T) {
	for _, in := range smallInputs() {
		checkLinux(t, in)
	}
}

// These two come close to the bound that checkLinux has.
func TestExpansion(t *testing.T) {
	for i, want := range []int{22936, 22971} {
		c := libraryOld()[1+i]
		if got := len(c.Compress(nil, lzotest.Expanding(22000).Data)); got != want {
			t.Errorf("%s: 22000 bytes become %d, want %d", c.Name, got, want)
		}
	}
}

func checkLinux(t *testing.T, in lzotest.Input) {
	t.Helper()
	prefix := []byte("kept")
	for _, c := range fast() {
		out := c.Compress(prefix, in.Data)
		if !bytes.HasPrefix(out, prefix) {
			t.Fatalf("%s: %s lost the start of dst", in.Name, c.Name)
		}
		out = out[len(prefix):]
		per := 23
		if strings.HasSuffix(c.Name, "Old") {
			per = 22
		}
		if n := len(in.Data); len(out) > n+n/per+5 {
			t.Fatalf("%s: %s makes %d bytes from %d", in.Name, c.Name, len(out), n)
		}
		if back, err := Decompress(prefix, out, len(in.Data)); err != nil || !bytes.Equal(back[len(prefix):], in.Data) {
			t.Fatalf("%s: %s does not round trip: %v", in.Name, c.Name, err)
		}
	}
}

func TestScannerStamps(t *testing.T) {
	all := linuxInputs()
	lzotest.Stamps(t, "1(11)Old", all, func(most int) func(dst, src []byte) []byte {
		return stream.NewScanner[stream.Old11, [stream.LZO1X]byte](most).Compress
	})
	lzotest.Stamps(t, "1(12)Old", all, func(most int) func(dst, src []byte) []byte {
		return stream.NewScanner[stream.Old12, [stream.LZO1X]byte](most).Compress
	})
	lzotest.Stamps(t, "LinuxOld", all, func(most int) func(dst, src []byte) []byte {
		return stream.NewScanner[stream.Old14, [stream.LZO1X]byte](most).Compress
	})
	lzotest.Stamps(t, "1(15)Old", all, func(most int) func(dst, src []byte) []byte {
		return stream.NewScanner[stream.Old15, [stream.LZO1X]byte](most).Compress
	})
}

func FuzzLinux(f *testing.F) {
	for _, in := range lzotest.GenerateZeros([]int{40, 700}, 0, 1) {
		f.Add(in.Data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkLinux(t, lzotest.Input{Name: "fuzz", Data: data})
	})
}

// TestLinuxOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestLinuxOracle(t *testing.T) {
	lzotest.CompareOracles(t, fast(), "LZO_SEED", "LZO_SEEDS")
}

func BenchmarkCompressLinux(b *testing.B) {
	for _, c := range fast() {
		b.Run(c.Name, func(b *testing.B) { lzotest.Benchmark(b, c) })
	}
}
