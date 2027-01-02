// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y

import (
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

// builds have as their oracles the programs enc-1y-1-2.05-amd64 and so on in one
// directory.
func builds() (all []lzotest.Compressor) {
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
		all = append(all, lzotest.Compressor{Name: b.name, Compress: b.Compress1, Block: blockSize, Oracle: "LZO_BUILDS_ORACLE", Program: "enc-1y-1-" + b.name})
	}
	return all
}

func TestBuildsWritten(t *testing.T) {
	short := []lzotest.Example{
		{Name: "nothing", In: "11 00 00"},
		{Name: "31 bytes", In: "30 61*31 | 11 00 00", Out: "a*31"},
	}
	// By where the match may end; the current one's has 12 bytes.
	eight := lzotest.Example{Name: "32 bytes", In: "02 61*5 | 90 01 | 00 01 61*19 | 11 00 00", Out: "a*32"}
	twelve := lzotest.Example{Name: "32 bytes", In: "02 61*5 | d0 01 | 0c 61*15 | 11 00 00", Out: "a*32"}
	seven := lzotest.Example{Name: "32 bytes", In: "02 61*5 | 80 00 | 00 02 61*20 | 11 00 00", Out: "a*32"}
	for i, e := range []lzotest.Example{twelve, eight, eight, eight, eight, seven, twelve} {
		c := builds()[i]
		t.Run(c.Name, func(t *testing.T) { lzotest.Written(t, c, Decompress, append(short, e)) })
	}
}

// Each line of the golden file is an input's name and the starts of the SHA-256
// of the output of each build of LZO1Y-1.
func TestBuildsGolden(t *testing.T) {
	lzotest.Golden(t, builds(), lzotest.BuildInputs(blockSize), "testdata/builds.txt", *update)
}

func TestBuildsRoundTrip(t *testing.T) {
	all := lzotest.BuildInputs(blockSize)
	for _, c := range builds() {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			for _, in := range all {
				lzotest.RoundTrip(t, c, 23, in, reference, Decompress)
			}
			lzotest.Concurrent(t, c, Decompress)
		})
	}
}

func TestBuildsDistinct(t *testing.T) {
	lzotest.Distinct(t, append(builds(), compressors()[0]), lzotest.BuildInputs(blockSize))
}

func TestBuildsAllocations(t *testing.T) {
	for _, c := range builds() {
		lzotest.Allocations(t, c, Decompress)
	}
}

func TestBuildsUnknown(t *testing.T) {
	for _, b := range []Build{-1, 0, Build207BigEndian + 2} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("build %d did not panic", b)
				}
			}()
			b.Compress1(t.Context(), nil, nil)
		}()
	}
}

// TestBuildsOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestBuildsOracle(t *testing.T) {
	more := append(lzotest.BuildInputs(blockSize), lzotest.GenerateCarried(blockSize, 1000, 40)...)
	lzotest.CompareOracles(t, builds(), "LZO_SEED", "LZO_SEEDS", more...)
}
