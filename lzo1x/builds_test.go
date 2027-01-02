// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"context"
	"slices"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

type compress = func(ctx context.Context, dst, src []byte) ([]byte, error)

// builds are the seven of each compressor in turn. Their oracles are the programs
// enc-1-2.05-amd64, enc-1-11-2.05-amd64 and so on in one directory.
func builds() (all [4][]lzotest.Compressor) {
	for i, variant := range []string{"1", "1-11", "1-12", "1-15"} {
		for _, b := range []struct {
			Build
			name string
		}{
			{Build205AMD64, "2.05-amd64"},
			{Build205I386, "2.05-i386"},
			{Build205PPC, "2.05-ppc"},
			{Build206I386, "2.06-i386"},
			{Build206PPC, "2.06-ppc"},
			{BuildGeneric, "2.06-generic"},
			{Build207BigEndian, "2.07-be"},
		} {
			f := [...]compress{b.Compress1, b.Compress1v11, b.Compress1v12, b.Compress1v15}[i]
			name := variant + "-" + b.name
			all[i] = append(all[i], lzotest.Compressor{Name: name, Compress: f, Block: blockSize, Oracle: "LZO_BUILDS_ORACLE", Program: "enc-" + name})
		}
	}
	return all
}

func allBuilds() []lzotest.Compressor { b := builds(); return slices.Concat(b[:]...) }

func TestBuildsWritten(t *testing.T) {
	short := []lzotest.Example{
		{Name: "nothing", In: "11 00 00"},
		{Name: "31 bytes", In: "30 61*31 | 11 00 00", Out: "a*31"},
	}
	// By where the match may end; the current one's has 12 bytes.
	eight := lzotest.Example{Name: "32 bytes", In: "02 61*5 | f0 00 | 00 01 61*19 | 11 00 00", Out: "a*32"}
	twelve := lzotest.Example{Name: "32 bytes", In: "02 61*5 | 2a 10 00 | 0c 61*15 | 11 00 00", Out: "a*32"}
	seven := lzotest.Example{Name: "32 bytes", In: "02 61*5 | c0 00 | 00 02 61*20 | 11 00 00", Out: "a*32"}
	for _, of := range builds() {
		for i, e := range []lzotest.Example{twelve, eight, eight, eight, eight, seven, twelve} {
			t.Run(of[i].Name, func(t *testing.T) { lzotest.Written(t, of[i], Decompress, append(short, e)) })
		}
	}
}

// Each line of the golden file is an input's name and the starts of the SHA-256
// of the output of each build of LZO1X-1, then of each of 1(11), 1(12) and 1(15).
func TestBuildsGolden(t *testing.T) {
	lzotest.Golden(t, allBuilds(), lzotest.BuildInputs(blockSize), "testdata/builds.txt", *update)
}

func TestBuildsRoundTrip(t *testing.T) {
	all := lzotest.BuildInputs(blockSize)
	for _, c := range allBuilds() {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			for _, in := range all {
				lzotest.RoundTrip(t, c, 23, in, Decompress)
			}
			lzotest.Concurrent(t, c, Decompress)
		})
	}
}

func TestBuildsDistinct(t *testing.T) {
	for i, of := range builds() {
		lzotest.Distinct(t, append(of, library()[i]), lzotest.BuildInputs(blockSize))
	}
}

func TestBuildsAllocations(t *testing.T) {
	for _, c := range allBuilds() {
		lzotest.Allocations(t, c, Decompress)
	}
}

func TestBuildsUnknown(t *testing.T) {
	for _, b := range []Build{-1, 0, Build207BigEndian + 2} {
		for i, f := range []compress{b.Compress1, b.Compress1v11, b.Compress1v12, b.Compress1v15} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("method %d of build %d did not panic", i, b)
					}
				}()
				f(t.Context(), nil, nil)
			}()
		}
	}
}

// TestBuildsOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestBuildsOracle(t *testing.T) {
	more := append(lzotest.BuildInputs(blockSize), lzotest.GenerateCarried(blockSize, 1000, 40)...)
	lzotest.CompareOracles(t, allBuilds(), "LZO_SEED", "LZO_SEEDS", more...)
}

func BenchmarkBuilds(b *testing.B) {
	for _, c := range allBuilds() {
		b.Run(c.Name, func(b *testing.B) { lzotest.Benchmark(b, c) })
	}
}
