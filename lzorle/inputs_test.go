// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle

import (
	"fmt"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

var (
	edgeZeros = []int{1, 2, 3, 4, 5, 7, 8, 11, 12, 13, 19, 20, 27, 28, 260, 2050, 2051, 2052, 2054, 2055, 2056, 4102, 4106, 6153}
	edgeRun   = []int{1, 1, 2, 3, 4, 5, 6, 18, 19, 31, 32, 33, 64, 238, 239, 273, 274}
	edgeLen   = []int{3, 4, 5, 8, 9, 10, 12, 20, 33, 34, 260, 261, 264, 265, 288, 289}
)

func pick(r *lzotest.RNG, from []int) int { return from[r.N(len(from))] }

// nonzero adds bytes that hold no zero run.
func nonzero(r *lzotest.RNG, b []byte, n int) []byte {
	for range n {
		b = append(b, byte(1+r.N(255)))
	}
	return b
}

// zeroRuns alternates zero runs, which leave the table alone and cancel the
// step, with literals and copies that are therefore found.
func zeroRuns(r *lzotest.RNG, n int) (b []byte) {
	most := 1 + r.N(len(edgeZeros))
	copies := r.N(4)
	var starts []int
	for len(b) < n {
		b = append(b, make([]byte, pick(r, edgeZeros[:most]))...)
		if len(starts) > 0 && r.N(4) < copies {
			from := starts[len(starts)-1-r.N(min(len(starts), 1+r.N(500)))]
			b = lzotest.CopyBack(b, len(b)-from, pick(r, edgeLen))
			b = nonzero(r, b, r.N(5))
			continue
		}
		starts = append(starts, len(b))
		b = nonzero(r, b, pick(r, edgeRun))
	}
	return b[:n]
}

// dotted has few nonzero bytes, at any distance from each other.
func dotted(r *lzotest.RNG, n int) []byte {
	b := make([]byte, n)
	every := pick(r, []int{3, 6, 10, 30, 300, 5000})
	for i := r.N(every); i < n; i += 1 + r.N(2*every) {
		b[i] = byte(1 + r.N(2))
	}
	return b
}

// fieldsOf is like a page of small structures, partly unused.
func fieldsOf(r *lzotest.RNG, n int) []byte {
	b := make([]byte, n)
	size := 8 << r.N(5)
	for i := 0; i < n*(1+r.N(8))/8; i += size {
		copy(b[i:], r.Noise(nil, 1+r.N(4), 256))
		if size > 16 && r.N(2) == 0 {
			copy(b[min(i+8, n):], []byte{byte(r.N(4)), 0, 0, 0, 0x80, 0xff, 0xff})
		}
	}
	return b
}

// inputs adds to the shared inputs those with many zeros.
func inputs(sizes []int, seed, seeds int) []lzotest.Input {
	all := lzotest.Generate(sizes, seed, seeds)
	for _, k := range []struct {
		name string
		make func(*lzotest.RNG, int) []byte
	}{{"zeroruns", zeroRuns}, {"dotted", dotted}, {"fields", fieldsOf}} {
		for _, n := range sizes {
			for s := seed; s < seed+seeds; s++ {
				all = append(all, lzotest.Input{Name: fmt.Sprintf("%s-%d-%d", k.name, n, s), Data: k.make(lzotest.NewRNG(s*1000+n), n)})
			}
		}
	}
	return all
}

// again has a string of a length twice at a distance, both times where it is
// probed, and rest bytes after it.
func again(before, length, dist, rest int) lzotest.Input {
	r := lzotest.NewRNG(length)
	b := append(nonzero(r, nil, 5), make([]byte, before)...)
	b = nonzero(r, b, length)
	b = append(b, make([]byte, dist-length)...)
	b = lzotest.CopyBack(b, dist, length)
	b = nonzero(r, b, rest)
	return lzotest.Input{Name: fmt.Sprintf("again-%d-%d-%d-%d", before, length, dist, rest), Data: b}
}

// atEnd starts a match or zero run j bytes before the last place for one in the
// first block, and has rest bytes after that block.
func atEnd(zeros bool, j, rest int) lzotest.Input {
	const end = blockSize - blockMargin
	name := "match"
	in := again(20, 100, end-j-25, 0)
	if zeros {
		name = "zeros"
		in.Data = append(in.Data[:end-j-1], 'x')
		in.Data = append(in.Data, make([]byte, 40)...)
	}
	b := in.Data[:min(len(in.Data), blockSize)]
	b = nonzero(lzotest.NewRNG(rest), b, blockSize+rest-len(b))
	return lzotest.Input{Name: fmt.Sprintf("atend-%s-%d-%d", name, j, rest), Data: b}
}

// zeroGrid has zeros between nonzero bytes at every alignment.
func zeroGrid(before, zeros, after []int) (all []lzotest.Input) {
	for _, x := range before {
		for _, z := range zeros {
			for _, y := range after {
				r := lzotest.NewRNG(x)
				b := nonzero(r, append(nonzero(r, nil, x), make([]byte, z)...), y)
				all = append(all, lzotest.Input{Name: fmt.Sprintf("grid-%d-%d-%d", x, z, y), Data: b})
			}
		}
	}
	return all
}

func upTo(n int) (all []int) {
	for i := range n + 1 {
		all = append(all, i)
	}
	return all
}

func pages() (all [][]byte) {
	for s := range 64 {
		all = append(all, fieldsOf(lzotest.NewRNG(s), 4096))
	}
	return all
}

type benchmarkSet struct {
	name string
	all  [][]byte
}

func (s benchmarkSet) size() (n int) {
	for _, b := range s.all {
		n += len(b)
	}
	return n
}

func benchmarkSets() []benchmarkSet {
	var blocks [][]byte
	for _, in := range lzotest.Generate([]int{4096}, 0, 16) {
		blocks = append(blocks, in.Data)
	}
	return []benchmarkSet{
		{"4K", blocks},
		{"4K-zeros", pages()},
		{"1M", [][]byte{lzotest.Mixed(lzotest.NewRNG(1), 1<<20)}},
	}
}
