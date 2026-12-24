// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"encoding/binary"
	"fmt"
)

var (
	edgeZeros = []int{1, 2, 3, 4, 5, 7, 8, 11, 12, 13, 19, 20, 27, 28, 260, 2050, 2051, 2052, 2054, 2055, 2056, 4102, 4106, 6153}
	edgeGap   = []int{1, 1, 2, 3, 4, 5, 6, 18, 19, 31, 32, 33, 64, 238, 239, 273, 274}
	edgeCopy  = []int{3, 4, 5, 8, 9, 10, 12, 20, 33, 34, 260, 261, 264, 265, 288, 289}
)

// NonZero adds bytes that hold no zero run.
func NonZero(r *RNG, b []byte, n int) []byte {
	for range n {
		b = append(b, byte(1+r.N(255)))
	}
	return b
}

// ZeroRuns alternates zero runs, which leave the table alone and cancel the
// step, with literals and copies that are therefore found.
func ZeroRuns(r *RNG, n int) (b []byte) {
	most := 1 + r.N(len(edgeZeros))
	copies := r.N(4)
	var starts []int
	for len(b) < n {
		b = append(b, make([]byte, r.pick(edgeZeros[:most]))...)
		if len(starts) > 0 && r.N(4) < copies {
			from := starts[len(starts)-1-r.N(min(len(starts), 1+r.N(500)))]
			b = CopyBack(b, len(b)-from, r.pick(edgeCopy))
			b = NonZero(r, b, r.N(5))
			continue
		}
		starts = append(starts, len(b))
		b = NonZero(r, b, r.pick(edgeGap))
	}
	return b[:n]
}

// dotted has few nonzero bytes, at any distance from each other.
func dotted(r *RNG, n int) []byte {
	b := make([]byte, n)
	every := r.pick([]int{3, 6, 10, 30, 300, 5000})
	for i := r.N(every); i < n; i += 1 + r.N(2*every) {
		b[i] = byte(1 + r.N(2))
	}
	return b
}

// Fields is like a page of small structures, partly unused.
func Fields(r *RNG, n int) []byte {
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

// GenerateZeros adds to what Generate makes inputs with many zeros.
func GenerateZeros(sizes []int, seed, seeds int) []Input {
	all := Generate(sizes, seed, seeds)
	for _, k := range []struct {
		name string
		make func(*RNG, int) []byte
	}{{"zeroruns", ZeroRuns}, {"dotted", dotted}, {"fields", Fields}} {
		for _, n := range sizes {
			for s := seed; s < seed+seeds; s++ {
				all = append(all, Input{Name: fmt.Sprintf("%s-%d-%d", k.name, n, s), Data: k.make(NewRNG(s*1000+n), n)})
			}
		}
	}
	return all
}

// Again has a string of a length twice at a distance, both times where it is
// probed, and rest bytes after it.
func Again(before, length, dist, rest int) Input {
	r := NewRNG(length)
	b := append(NonZero(r, nil, 5), make([]byte, before)...)
	b = NonZero(r, b, length)
	b = append(b, make([]byte, dist-length)...)
	b = CopyBack(b, dist, length)
	b = NonZero(r, b, rest)
	return Input{Name: fmt.Sprintf("again-%d-%d-%d-%d", before, length, dist, rest), Data: b}
}

// AtEnd starts a match or zero run j bytes before the last place for one in the
// first block, and has rest bytes after that block.
func AtEnd(block int, zeros bool, j, rest int) Input {
	end := block - 20
	name := "match"
	in := Again(20, 100, end-j-25, 0)
	if zeros {
		name = "zeros"
		in.Data = append(in.Data[:end-j-1], 'x')
		in.Data = append(in.Data, make([]byte, 40)...)
	}
	b := in.Data[:min(len(in.Data), block)]
	b = NonZero(NewRNG(rest), b, block+rest-len(b))
	return Input{Name: fmt.Sprintf("atend-%s-%d-%d", name, j, rest), Data: b}
}

// trigrams repeats strings of 3 bytes, with fourth bytes that differ only in
// the bits that the hash of Linux before 3.9 drops.
func trigrams(r *RNG, n int) (b []byte) {
	all := make([][]byte, r.pick([]int{3, 50, 400, 1500, 7000}))
	for i := range all {
		all[i] = r.Noise(nil, 4, 256)
	}
	fourths, gap := 1+r.N(4), r.N(6)
	for len(b) < n {
		s := all[r.N(len(all))]
		b = append(b, s[0], s[1], s[2], s[3]+byte(8*r.N(fourths)))
		b = r.Noise(b, r.N(gap+1), 256)
	}
	return b[:n]
}

func GenerateTrigrams(sizes []int, seed, seeds int) (all []Input) {
	for _, n := range sizes {
		for s := seed; s < seed+seeds; s++ {
			all = append(all, Input{Name: fmt.Sprintf("trigrams-%d-%d", n, s), Data: trigrams(NewRNG(s*1000+n), n)})
		}
	}
	return all
}

// Expanding repeats four strings of 3 bytes after runs of 19, which grows by a
// byte in 22 if each is found, and not already a byte before with what precedes,
// which is new up to 22440 bytes.
func Expanding(n int) Input {
	r := NewRNG(n)
	var b []byte
	for i := 0; len(b) < n; i++ {
		b = append(b, 0, byte(i%4), 0, byte(1+i%255))
		b = append(NonZero(r, b, 17), byte(1+i%255))
	}
	return Input{Name: fmt.Sprintf("expanding-%d", n), Data: b[:n]}
}

// collisions has strings of 4 bytes met again after another one that has the
// same entry only in tables of up to a certain size.
func collisions(r *RNG, n int) (b []byte) {
	const factor = 0x1824429d
	inverse := uint32(1)
	for range 5 {
		inverse *= 2 - factor*inverse
	}
	gap := 1 + r.N(6)
	for len(b) < n {
		hash := uint32(r.next())
		other := hash ^ 1<<(32-9-r.N(8)) // differs in bit 9 to 16 from the top
		for _, h := range []uint32{hash, other, hash} {
			b = binary.LittleEndian.AppendUint32(b, h*inverse)
			b = NonZero(r, b, r.N(gap))
		}
	}
	return b[:n]
}

func GenerateCollisions(sizes []int, seed, seeds int) (all []Input) {
	for _, n := range sizes {
		for s := seed; s < seed+seeds; s++ {
			all = append(all, Input{Name: fmt.Sprintf("collisions-%d-%d", n, s), Data: collisions(NewRNG(s*1000+n), n)})
		}
	}
	return all
}

// ZeroGrid has zeros between nonzero bytes at every alignment.
func ZeroGrid(before, zeros, after []int) (all []Input) {
	for _, x := range before {
		for _, z := range zeros {
			for _, y := range after {
				r := NewRNG(x)
				b := NonZero(r, append(NonZero(r, nil, x), make([]byte, z)...), y)
				all = append(all, Input{Name: fmt.Sprintf("grid-%d-%d-%d", x, z, y), Data: b})
			}
		}
	}
	return all
}

func UpTo(n int) (all []int) {
	for i := range n + 1 {
		all = append(all, i)
	}
	return all
}

func Pages() (all [][]byte) {
	for s := range 64 {
		all = append(all, Fields(NewRNG(s), 4096))
	}
	return all
}

type BenchmarkSet struct {
	Name string
	All  [][]byte
}

func (s BenchmarkSet) Size() (n int) {
	for _, b := range s.All {
		n += len(b)
	}
	return n
}

func BenchmarkSets() []BenchmarkSet {
	var blocks [][]byte
	for _, in := range Generate([]int{4096}, 0, 16) {
		blocks = append(blocks, in.Data)
	}
	return []BenchmarkSet{
		{"4K", blocks},
		{"4K-zeros", Pages()},
		{"1M", [][]byte{Mixed(NewRNG(1), 1<<20)}},
	}
}
