// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
)

// edgePending are numbers of literals to carry into a block. Fewer than 9 can't
// be, but for none.
var edgePending = []int{0, 9, 10, 12, 13, 14, 20, 31, 32, 33, 63, 64, 65, 100, 1000, 5000, 20000, 49000}

// GenerateCarried has literals pending at the end of a block, perhaps a further
// one of nothing else, and then something that compresses, from the start or not,
// where the step decides what is found first.
func GenerateCarried(block, seed, seeds int) (all []Input) {
	for _, pending := range edgePending {
		for s := seed; s < seed+seeds; s++ {
			r := NewRNG(s*1000 + pending)
			b := NonZero(r, make([]byte, block-pending), pending)
			if r.N(4) == 0 {
				b = NonZero(r, b, block)
			}
			b = NonZero(r, b, r.pick([]int{0, 0, 1, 5, 30, 200}))
			k := kinds[r.N(len(kinds))]
			b = append(b, k.make(r, 1+r.pick([]int{30, 60, 300, 4096, 9000}))...)
			all = append(all, Input{Name: fmt.Sprintf("carried-%d-%d", pending, s), Data: b})
		}
	}
	return all
}

// BuildInputs are for what tells the builds of LZO 2.05 to 2.07 apart.
func BuildInputs(block int) []Input {
	all := GenerateCarried(block, 0, 6)
	// Matches that reach the end, at all distances from it.
	for n := 18; n <= 80; n++ {
		all = append(all, Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	for _, blocks := range []int{1, 2} {
		for _, d := range []int{-1, 0, 1, 20, 21, 31, 32, 33} {
			n := blocks*block + d
			all = append(all, Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
			all = append(all, Input{Name: fmt.Sprintf("words-%d", n), Data: Words(NewRNG(n), n)})
		}
	}
	all = append(all, GenerateZeros([]int{40, 100, 1000, 4096}, 0, 3)...)
	all = append(all, GenerateTrigrams([]int{100, 4096, 30000, 60000}, 0, 6)...)
	all = append(all, GenerateCollisions([]int{100, 4096, 20000}, 0, 3)...)
	for _, length := range []int{3, 4, 5, 9} {
		for _, dist := range []int{1023, 1024, 1025, 2047, 2048, 2049, 49150, 49151, 49152} {
			for _, rest := range []int{0, 15, 16, 17, 20} {
				all = append(all, Again(30, length, dist, rest))
			}
		}
	}
	return append(all, ExpandingMid(40000))
}

// ExpandingMid repeats strings of 4 bytes at a distance of 2116 after runs of 19,
// which grows by a byte in 23 if each is found. At first they come again sooner, so
// that the step stays 1.
func ExpandingMid(n int) Input {
	r := NewRNG(n)
	again := make([][]byte, 92)
	b := NonZero(r, nil, 5)
	for i := range again {
		again[i] = NonZero(r, nil, 4)
		b = NonZero(r, append(b, again[i]...), 15)
		b = append(b, again[i]...)
	}
	for i := 0; len(b) < n; i++ {
		b = NonZero(r, append(b, again[i%len(again)]...), 19)
	}
	return Input{Name: fmt.Sprintf("expanding-mid-%d", n), Data: b[:n]}
}

// Distinct checks that for any two of the compressors there is an input where they
// differ.
func Distinct(t *testing.T, compressors []Compressor, all []Input) {
	outs := make([][][]byte, len(compressors))
	for i, c := range compressors {
		for _, in := range all {
			outs[i] = append(outs[i], c.Compress(nil, in.Data))
		}
		for j := range i {
			if slices.EqualFunc(outs[i], outs[j], bytes.Equal) {
				t.Errorf("%s and %s never differ", c.Name, compressors[j].Name)
			}
		}
	}
}
