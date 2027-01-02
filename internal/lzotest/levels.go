// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type (
	compress   = func(ctx context.Context, dst, src []byte) ([]byte, error)
	decompress = func(dst, src []byte, limit int) ([]byte, error)
)

// Levels are the nine compressors that a "999" one is. The oracle takes the
// level as its argument.
func Levels(compress func(ctx context.Context, dst, src []byte, level int) ([]byte, error), oracle string) (all []Compressor) {
	for level := 1; level <= 9; level++ {
		all = append(all, Compressor{
			Name: strconv.Itoa(level),
			Compress: func(ctx context.Context, dst, src []byte) ([]byte, error) {
				return compress(ctx, dst, src, level)
			},
			Oracle: oracle,
			Args:   []string{strconv.Itoa(level)},
		})
	}
	return all
}

// LevelInputs are the golden inputs for Levels, with some number of the kind that
// is the most telling, blocks of 4096 bytes.
func LevelInputs(blocks int) []Input {
	all := Generate([]int{3, 50, 239, 1000}, 0, 4)
	all = append(all, Generate([]int{4096}, 0, blocks)...)
	all = append(all, Generate([]int{20000}, 0, 2)...)
	all = append(all, Quick(Generate([]int{120000}, 0, 2))...)
	all = append(all, lastPair(65536), lastPair(65537), lastPair(65538), firstPair(), deep())
	// Input that is one literal run, at the limits of its encoding.
	for _, n := range []int{1, 2, 3, 4, 18, 19, 237, 238, 239, 273, 274, 528, 529} {
		all = append(all, Input{Name: fmt.Sprintf("noise-%d", n), Data: Symbols(256)(NewRNG(n), n)})
	}
	return all
}

// Quick leaves out the kinds with the longest chains, which when large would
// take most of the time.
func Quick(all []Input) []Input {
	return slices.DeleteFunc(all, func(in Input) bool {
		return strings.HasPrefix(in.Name, "symbols") || strings.HasPrefix(in.Name, "sparse")
	})
}

// lastPair ends in a match of 2 bytes. At 65537 bytes the search for it is the
// first to need the stamps brought down.
func lastPair(n int) Input {
	r := NewRNG(n)
	b := CopyBack(r.Noise(nil, n-9, 256), 100, 6)
	b = CopyBack(r.Noise(b, 1, 256), 50, 2)
	return Input{Name: fmt.Sprintf("lastpair-%d", n), Data: b}
}

// firstPair ends in a match of 2 bytes with the start of the input.
func firstPair() Input {
	b := NewRNG(0).Noise(nil, 40, 256)
	b = append(b, b[10:30]...)
	b = append(b, ^b[30], b[0], b[1])
	return Input{Name: "firstpair", Data: b}
}

// deep holds a match of 1101 bytes when a longer one starts a byte later, behind
// 1500 other candidates: more than a quarter of level 9's chain.
func deep() Input {
	r := NewRNG(0)
	s := r.Noise(nil, 1500, 256)
	b := append([]byte{1, 2, 3, 4, 5}, s...)
	for range 1500 {
		b = r.Noise(append(b, s[:3]...), 1, 256)
	}
	b = append(append(b, 99), s[:1100]...)
	b = append(append(b, ^s[1100], 7, 8, 9, 99), s...)
	return Input{Name: "deep", Data: append(b, 1, 2, 3)}
}

var classDist = []int{1024, 1792, 2048, 2816, 3072, 16384, 32768, 49151}

// classes copies from the limits of the match classes, after runs of the
// lengths that matter to them, and often from the last distance again.
func classes(r *RNG, n int) (b []byte) {
	b = r.Noise(b, min(n, r.pick([]int{1100, 3000, 17000, 50000})), 256)
	most := 1
	for most < len(classDist) && classDist[most] < len(b) {
		most++
	}
	dist := 1
	for len(b) < n {
		if r.N(3) > 0 {
			dist = r.near(classDist[:most])
		}
		b = CopyBack(b, dist, r.pick([]int{2, 3, 3, 3, 4, 5, 7, 8, 9, 10, 13, 14, 15, 16, 17, 34}))
		b = r.Noise(b, r.pick([]int{0, 1, 2, 3, 4, 5, 17, 18, 19}), 256)
	}
	return b[:n]
}

// again meets a string whose starts were planted before, longer ones farther
// back, one of them at the distance of the match just before, perhaps after a
// short match that looking ahead may drop for it.
func again(r *RNG, n int) (b []byte) {
	gap := func() { b = r.Noise(b, r.pick([]int{1, 5, 40, 300, 900, 1700, 2700, 9000, 15000}), 256) }
	for len(b) < n {
		size := r.pick([]int{4, 5, 6, 7, 8, 9, 10, 11, 12, 16, 17, 18, 34})
		s := r.Noise(nil, size, 256)
		t := r.Noise(nil, 5+r.N(5), 256)
		between := r.Noise(nil, r.N(5), 256)
		at := r.N(3) // of the starts, which one has the last distance
		for i := range 3 {
			part := s[:max(size-i*(1+r.N(2)), 2)]
			if i == at {
				b = append(b, t...)
				b = r.Noise(b, len(between), 256)
			}
			b = r.Noise(append(b, part...), 1+r.N(2), 256)
			gap()
		}
		if len(between) > 0 && r.N(2) == 0 {
			held := append(between[len(between)-1-r.N(min(len(between), 2)):], s[:2+r.N(3)]...)
			b = r.Noise(append(b, held...), 1+r.N(2), 256)
			gap()
		}
		b = append(append(append(b, t...), between...), s...)
		b = r.Noise(b, r.N(5), 256)
	}
	return b[:n]
}

// descending meets strings of which starts 3, 2, 1 and 0 bytes short were planted,
// each farther back than the one before and the shortest at the distance of the
// match just before. A short match a byte earlier leaves them to looking ahead.
func descending(r *RNG, n int) (b []byte) {
	for len(b) < n {
		type item struct{ s, before, between []byte }
		size := r.pick([]int{8, 9, 10, 10, 10, 11, 15, 16, 16, 17, 17, 18})
		all := make([]item, 4+r.N(8))
		for i := range all {
			all[i] = item{r.Noise(nil, size, 256), r.Noise(nil, 6, 256), r.Noise(nil, 1+r.N(4), 256)}
		}
		for short, gap := range []int{r.pick([]int{16500, 33000}), r.pick([]int{0, 1000, 2000}), 0} {
			for _, x := range all {
				b = r.Noise(append(b, x.s[:size-short]...), 1, 256)
			}
			b = r.Noise(b, gap, 256)
		}
		held := r.N(4)
		for _, x := range all {
			if held > 0 {
				b = append(append(b, x.between[len(x.between)-1]), x.s[:1+held]...)
				b = r.Noise(b, 1, 256)
			}
		}
		for _, x := range all {
			b = r.Noise(append(b, x.before...), len(x.between), 256)
			b = r.Noise(append(b, x.s[:size-3]...), 1, 256)
		}
		for _, x := range all {
			b = append(append(append(b, x.before...), x.between...), x.s...)
			b = r.Noise(b, 1, 256)
		}
	}
	return b[:n]
}

// remembered meets strings of which a search has a step far off, one a byte
// shorter near, and at the distance of the match just before one 2 bytes shorter
// that agrees again where the far one ends, in some with one of these details
// wrong. Cut is where one of the far ones starts.
func remembered(r *RNG, n int) (b []byte, cut int) {
	k := r.pick([]int{4, 16, 256, 256})
	for len(b) < n {
		type item struct {
			s, t       []byte
			size, held int
		}
		all := make([]item, 1+r.N(6))
		for i := range all {
			all[i] = item{r.Noise(nil, 14, k), r.Noise(nil, 4+r.N(3), k), 5 + r.N(5), 1 + r.N(2)}
		}
		lesser := func(x item) []byte {
			c := append([]byte(nil), x.s...)
			c[x.size-2]++
			if r.N(4) == 0 {
				c[x.size-1+r.N(2)]++
			}
			return c[:x.size+1+r.N(3)]
		}
		for _, x := range all {
			if r.N(4) == 0 {
				b = append(b, lesser(x)...)
			}
			b = append(append(b, x.t...), lesser(x)...)
			if r.N(4) == 0 {
				b = append(b, lesser(x)...)
			}
		}
		for _, x := range all {
			if r.N(4) > 0 { // so that the next is not searched
				b = append(b, x.t[len(x.t)-2:]...)
			}
			if cut == 0 || r.N(4) == 0 {
				cut = len(b)
			}
			b = r.Noise(append(b, x.s[:x.size]...), 1, 256)
		}
		b = append(b, make([]byte, r.pick([]int{1500, 1780, 1800, 1900}))...)
		for _, x := range all {
			b = r.Noise(append(b, x.s[:x.size-1]...), 1, 256)
		}
		between := r.Noise(nil, len(all), 256)
		for i, x := range all {
			b = r.Noise(append(append(b, between[i]), x.s[:x.held+1]...), 1, 256)
		}
		for i, x := range all {
			b = append(append(append(b, x.t[:len(x.t)-1]...), between[i]), x.s[:x.size+r.N(4)]...)
			b = r.Noise(b, r.N(3), 256)
		}
	}
	return b, min(cut, len(b))
}

// GenerateRemembered makes inputs for lzo1z/SPEC.md, "Remembered matches", with
// part of each as its dictionary if dicts is set.
func GenerateRemembered(seed, seeds int, dicts bool) (all []Input) {
	for s := seed; s < seed+seeds; s++ {
		r := NewRNG(s)
		b, cut := remembered(r, 1+r.N(4)*r.N(4000))
		in := Input{Data: b}
		if dicts {
			if r.N(3) == 0 {
				cut = r.N(len(b))
			}
			in = split(b, cut)
		}
		in.Name = fmt.Sprintf("remembered-%d", s)
		all = append(all, in)
	}
	return all
}

// RememberedChains has the match to remember as the last candidate within the
// chain limits of levels 8 and 9, and as the first beyond.
func RememberedChains() (all []Input) {
	for _, n := range []int{2045, 2046, 4093, 4094} {
		b := append([]byte("PQRS!abcZef"), bytes.Repeat([]byte("abcX"), n)...)
		b = append(append(b, "RS!abcde1"...), make([]byte, 1774)...)
		all = append(all, Input{Name: fmt.Sprintf("remembered-chain-%d", n), Data: append(b, "abcd2xab3PQRSxabcdef"...)})
	}
	return all
}

// GenerateClasses makes inputs for what LZO1Y and LZO1Z do in their own way.
func GenerateClasses(sizes []int, seed, seeds int) (all []Input) {
	for _, k := range []kind{{"classes", classes}, {"again", again}, {"descending", descending}} {
		for _, n := range sizes {
			for s := seed; s < seed+seeds; s++ {
				all = append(all, Input{Name: fmt.Sprintf("%s-%d-%d", k.name, n, s), Data: k.make(NewRNG(s*1000+n), n)})
			}
		}
	}
	return all
}

func levelGroups(seed, seeds int) []group {
	runs := Generate([]int{0}, 0, 1)
	for n := range 700 {
		runs = append(runs, Input{Name: fmt.Sprintf("noise-%d", n), Data: Symbols(256)(NewRNG(seed+n), n)})
	}
	for n := range 6500 {
		runs = append(runs, Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	return []group{
		{"tiny", Tiny(map[int]int{2: 14, 3: 9, 4: 7})},
		{"runs", runs},
		{"short", Generate([]int{10, 30, 100, 300, 1000}, seed, 60*seeds)},
		{"blocks", Generate([]int{4096}, seed, 200*seeds)},
		{"classes", GenerateClasses([]int{4096, 9000, 25000, 70000}, seed, 200*seeds)},
		{"remembered", GenerateRemembered(seed, 3000*seeds, false)},
		{"large", Generate([]int{17000, 40000, 70000, 200000}, seed, 4*seeds)},
		{"huge", Generate([]int{500000}, seed, seeds)},
	}
}

// Written checks streams as the compressor writes them.
func Written(t *testing.T, c Compressor, decompress decompress, examples []Example) {
	Examples(t, decompress, examples)
	written(t, c, examples)
}

func written(t *testing.T, c Compressor, examples []Example) {
	for _, e := range examples {
		if got, want := c.run(nil, Input{Data: e.Output(t), Dict: e.Dictionary(t)}), e.Input(t); !bytes.Equal(got, want) {
			t.Errorf("%s: %s gives % x, want % x", e.Name, c.Name, got, want)
		}
	}
}

// RoundTrip also checks that dst is kept and that at most n + n/per + 5 bytes are
// written.
func RoundTrip(t *testing.T, c Compressor, per int, in Input, decompressors ...decompress) {
	t.Helper()
	prefix := []byte("kept")
	out := c.run(prefix, in)
	if !bytes.HasPrefix(out, prefix) {
		t.Fatalf("%s: %s lost the start of dst", in.Name, c.Name)
	}
	out = out[len(prefix):]
	if n := len(in.Data); len(out) > n+n/per+5 {
		t.Fatalf("%s: %s makes %d bytes from %d", in.Name, c.Name, len(out), n)
	}
	for _, d := range decompressors {
		back, err := d(prefix, out, len(in.Data))
		if err != nil || !bytes.Equal(back, append(bytes.Clone(prefix), in.Data...)) {
			t.Fatalf("%s: %s does not round trip: %v", in.Name, c.Name, err)
		}
	}
}

// RoundTrips does so for golden and tiny inputs and runs of a byte.
func RoundTrips(t *testing.T, c Compressor, per int, decompressors ...decompress) {
	all := append(LevelInputs(2), GenerateClasses([]int{4096, 60000}, 0, 3)...)
	all = append(all, Tiny(map[int]int{2: 9, 3: 6})...)
	for n := range 600 {
		all = append(all, Input{Name: fmt.Sprintf("constant-%d", n), Data: make([]byte, n)})
	}
	t.Run(c.Name, func(t *testing.T) {
		t.Parallel()
		for _, in := range all {
			RoundTrip(t, c, per, in, decompressors...)
		}
	})
}

// Concurrent uses a compressor from several goroutines.
func Concurrent(t *testing.T, c Compressor, decompress decompress) {
	all := Generate([]int{4096}, 70, 2)
	t.Run(c.Name, func(t *testing.T) {
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				for _, in := range all {
					back, err := decompress(nil, c.Pack(nil, in.Data), len(in.Data))
					if err != nil || !bytes.Equal(back, in.Data) {
						t.Errorf("%s: does not round trip: %v", in.Name, err)
					}
				}
			})
		}
		wg.Wait()
	})
}

// Allocations checks that there are none with room in dst.
func Allocations(t *testing.T, c Compressor, decompress decompress) {
	src := Words(NewRNG(0), 4096)
	in := c.Pack(nil, src)
	dst := bytes.Clone(in)
	// The pool may be emptied by a collection, so allow for a rare one.
	if n := testing.AllocsPerRun(1000, func() { dst = c.Pack(dst[:0], src) }); n >= 1 {
		t.Errorf("%s: %v allocations per call", c.Name, n)
	}
	out := make([]byte, 0, len(src))
	var err error
	if n := testing.AllocsPerRun(100, func() { out, err = decompress(out[:0], in, len(src)) }); n != 0 || err != nil {
		t.Errorf("%s: %v allocations to decompress, error %v", c.Name, n, err)
	}
}

// OutOfRange checks that levels there are none of panic.
func OutOfRange(t *testing.T, compress func(ctx context.Context, dst, src []byte, level int) ([]byte, error)) {
	for _, level := range []int{-1, 0, 10} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("level %d did not panic", level)
				}
			}()
			compress(t.Context(), nil, nil, level)
		}()
	}
}
