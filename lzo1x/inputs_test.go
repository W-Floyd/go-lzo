// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import "fmt"

// rng is xorshift64*: golden vectors must not depend on the standard library.
type rng uint64

func newRNG(seed int) *rng {
	r := rng(uint64(seed+1) * 0x9E3779B97F4A7C15)
	return &r
}

func (r *rng) next() uint64 {
	x := uint64(*r)
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	*r = rng(x)
	return x * 0x2545F4914F6CDD1D >> 8
}

func (r *rng) n(n int) int         { return int(r.next() % uint64(n)) }
func (r *rng) pick(from []int) int { return from[r.n(len(from))] }
func (r *rng) near(from []int) int { return max(r.pick(from)+r.n(5)-2, 1) }

func (r *rng) noise(b []byte, n, symbols int) []byte {
	for range n {
		b = append(b, byte(r.n(symbols)))
	}
	return b
}

func copyBack(b []byte, dist, n int) []byte {
	if dist > len(b) {
		return b
	}
	for range n {
		b = append(b, b[len(b)-dist])
	}
	return b
}

var (
	edgeDist = []int{1, 2, 3, 8, 256, 1024, 2048, 3072, 16384, 32768, 49151}
	edgeLen  = []int{2, 3, 4, 5, 8, 9, 10, 16, 33, 34, 64, 128, 264, 288, 289, 2048}
	edgeRun  = []int{1, 2, 3, 4, 5, 18, 19, 20, 238, 239, 273, 274, 528}
)

func constant(_ *rng, n int) []byte { return make([]byte, n) }

func symbols(k int) func(*rng, int) []byte {
	return func(r *rng, n int) []byte { return r.noise(nil, n, k) }
}

// copies alternates literal runs and copies with sizes at the format's limits.
func copies(r *rng, n int) (b []byte) {
	k := r.pick([]int{4, 32, 256})
	for len(b) < n {
		b = r.noise(b, r.near(edgeRun)*r.n(2)+r.n(5), k)
		b = copyBack(b, r.near(edgeDist), r.near(edgeLen))
	}
	return b[:n]
}

// ladders plants ever longer prefixes of a string at ever greater distances,
// so that searches go through many steps.
func ladders(r *rng, n int) (b []byte) {
	for len(b) < n {
		size := r.pick([]int{6, 10, 12, 36, 60, 140})
		s := r.noise(nil, size, 256)
		gap := r.pick([]int{0, 3, 40, 700, 5000, 9000})
		for at := size; at > 1; at -= 1 + r.n(3) {
			b = append(b, s[:at]...)
			b = r.noise(b, r.n(gap+1), r.pick([]int{16, 256}))
		}
		b = append(b, s...)
	}
	return b[:n]
}

// staggered plants, at each of a few offsets into a string, a longer copy than
// at the one before, which is what looking ahead is for.
func staggered(r *rng, n int) (b []byte) {
	for len(b) < n {
		s := r.noise(nil, 48, 256)
		far := r.pick([]int{0, 30, 1000, 2000, 6000, 16000})
		parts := 2 + r.n(4)
		for i := parts - 1; i >= 0; i-- {
			at := i * (1 + r.n(2))
			b = append(b, s[at:min(at+3+i*r.n(4)+r.n(6), len(s))]...)
			b = r.noise(b, r.n(far+4), 256)
		}
		b = r.noise(b, r.pick([]int{0, 1, 2, 3, 4, 16, 17, 18, 19}), 256)
		b = append(b, s[:r.n(len(s))]...)
	}
	return b[:n]
}

// margins sets up single decisions of the parse: a string is met again after a
// literal run of a size at a class limit, with a copy of its start and a copy
// from one or two bytes in planted earlier, close to the gain that is needed.
func margins(r *rng, n int) (b []byte) {
	for len(b) < n {
		all := make([][]byte, 1+r.n(200))
		for i := range all {
			s := r.noise(nil, 60, 256)
			held := r.pick([]int{2, 3, 4, 6, 8, 9, 10, 12, 33})
			late := 1 + r.n(2)
			b = append(b, s[:held]...)
			b = r.noise(b, 1+r.n(3), 256)
			end := late + held + r.n(7) - 1
			b = append(b, s[late:end]...)
			b = r.noise(b, 1+r.n(3), 256)
			all[i] = s[:end] // to end in a match, so that the next run starts from 0
		}
		b = r.noise(b, r.pick([]int{0, 500, 1500, 14000}), 256)
		for _, s := range all {
			b = append(b, s...)
			b = r.noise(b, r.pick([]int{1, 2, 3, 4, 14, 15, 16, 17, 18, 19}), 256)
		}
	}
	return b[:n]
}

// shortcuts plants strings and then, nearer, their starts one or two bytes
// shorter, at lengths where the nearer one may be preferred.
func shortcuts(r *rng, n int) (b []byte) {
	for len(b) < n {
		all := make([][]byte, 1+r.n(300))
		for i := range all {
			all[i] = r.noise(nil, r.pick([]int{4, 5, 8, 9, 10, 11, 12, 33, 34, 35, 36}), 256)
			b = r.noise(append(b, all[i]...), 1+r.n(2), 256)
		}
		b = r.noise(b, r.pick([]int{0, 1000, 9000, 15000}), 256)
		for _, cut := range []int{1 + r.n(2), 1, 0} {
			for _, s := range all {
				b = r.noise(append(b, s[:len(s)-cut]...), 1+r.n(2), 256)
			}
			b = r.noise(b, r.pick([]int{0, 0, 1500}), 256)
		}
	}
	return b[:n]
}

func words(r *rng, n int) (b []byte) {
	var dict [][]byte
	for range 300 {
		w := r.noise(nil, 1+r.n(9), 26)
		for i := range w {
			w[i] += 'a'
		}
		dict = append(dict, append(w, ' '))
	}
	for len(b) < n {
		b = append(b, dict[r.n(1+r.n(len(dict)))]...)
	}
	return b[:n]
}

func records(r *rng, n int) (b []byte) {
	size := 8 + 4*r.n(12)
	row := r.noise(nil, size, 256)
	for len(b) < n {
		row[0]++
		row[r.n(size)] = byte(r.n(8))
		if r.n(20) == 0 {
			b = append(b, make([]byte, r.n(100))...)
		}
		b = append(b, row...)
	}
	return b[:n]
}

// sparse has long hash chains that are not all of one string.
func sparse(r *rng, n int) []byte {
	b := make([]byte, n)
	every := r.pick([]int{4, 12, 40, 200})
	for i := r.n(every); i < n; i += 1 + r.n(2*every) {
		b[i] = byte(1 + r.n(3))
	}
	return b
}

// edited repeats a block with a few bytes changed each time.
func edited(r *rng, n int) (b []byte) {
	block := r.noise(nil, 20+r.n(400), r.pick([]int{2, 5, 64}))
	for len(b) < n {
		for range 1 + r.n(4) {
			block[r.n(len(block))] = byte(r.n(64))
		}
		b = append(b, block[r.n(8):]...)
	}
	return b[:n]
}

// mixed joins pieces of all kinds and copies from anywhere in the window.
func mixed(r *rng, n int) (b []byte) {
	for len(b) < n {
		k := kinds[r.n(len(kinds)-1)]
		b = append(b, k.make(r, 1+r.n(1+n/6))...)
		for range r.n(12) {
			b = copyBack(b, 1+r.n(maxDist), r.near(edgeLen))
			b = r.noise(b, r.n(6), 256)
		}
	}
	return b[:n]
}

type kind struct {
	name string
	make func(r *rng, n int) []byte
}

var kinds []kind

func init() {
	kinds = []kind{
		{"constant", constant},
		{"symbols2", symbols(2)},
		{"symbols3", symbols(3)},
		{"symbols6", symbols(6)},
		{"symbols20", symbols(20)},
		{"symbols256", symbols(256)},
		{"copies", copies},
		{"ladders", ladders},
		{"staggered", staggered},
		{"margins", margins},
		{"shortcuts", shortcuts},
		{"words", words},
		{"records", records},
		{"sparse", sparse},
		{"edited", edited},
		{"mixed", mixed}, // last: it draws on the others
	}
}

type input struct {
	name string
	data []byte
}

// generate makes one input of each kind for each size and seed.
func generate(sizes []int, seed, seeds int) (all []input) {
	for _, k := range kinds {
		for _, n := range sizes {
			for s := seed; s < seed+seeds; s++ {
				all = append(all, input{fmt.Sprintf("%s-%d-%d", k.name, n, s), k.make(newRNG(s*1000+n), n)})
				if k.name == "constant" {
					break
				}
			}
		}
	}
	return all
}

// tiny makes every string over a small alphabet, up to a length for each
// alphabet size.
func tiny(longest map[int]int) (all []input) {
	for k, most := range longest {
		for n := 0; n <= most; n++ {
			b := make([]byte, n)
			for more := true; more; {
				all = append(all, input{fmt.Sprintf("tiny%d-%x", k, b), append([]byte(nil), b...)})
				more = false
				for i := range b {
					if b[i]++; int(b[i]) < k {
						more = true
						break
					}
					b[i] = 0
				}
			}
		}
	}
	return all
}
