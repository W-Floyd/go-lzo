// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"sync"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/stream"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

type decompressDict = func(dst, src, dict []byte, limit int) ([]byte, error)

// Dict is what a package has for preset dictionaries, to be tested.
type Dict struct {
	Format          streamtest.Format
	Compress        func(ctx context.Context, dst, src, dict []byte, level int) ([]byte, error)
	Decompress      decompressDict
	Plain           func(ctx context.Context, dst, src []byte, level int) ([]byte, error)
	PlainDecompress decompress
	Oracle, Decoder string // environment variables that name programs
}

func (d Dict) with(dict []byte) decompress {
	return func(dst, src []byte, limit int) ([]byte, error) { return d.Decompress(dst, src, dict, limit) }
}

func (d Dict) reference(dict []byte) decompress {
	return func(dst, src []byte, limit int) ([]byte, error) {
		out, rest, end := d.Format.ReferenceDict(src, dict, limit)
		if end != streamtest.Good || len(rest) > 0 {
			return dst, stream.ErrCorrupt
		}
		return append(bytes.Clone(dst), out...), nil
	}
}

func (d Dict) levels() []Compressor {
	all := Levels(d.Plain, d.Oracle)
	for i := range all {
		all[i].CompressDict = func(ctx context.Context, dst, src, dict []byte) ([]byte, error) {
			return d.Compress(ctx, dst, src, dict, i+1)
		}
	}
	return all
}

func split(b []byte, m int) Input { return Input{Dict: b[:m:m], Data: b[m:]} }

// GenerateDicts makes one input of each kind for each pair of the sizes of a
// dictionary and of the data, which go on from one another.
func GenerateDicts(sizes [][2]int, seed, seeds int) (all []Input) {
	for _, k := range append(kinds, kind{"classes", classes}, kind{"again", again}, kind{"descending", descending}) {
		for _, size := range sizes {
			for s := seed; s < seed+seeds; s++ {
				n := size[0] + size[1]
				in := split(k.make(NewRNG(s*1000+n), n), size[0])
				in.Name = fmt.Sprintf("%s-%d-%d-%d", k.name, size[0], size[1], s)
				all = append(all, in)
			}
		}
	}
	return all
}

// farthest has data that a dictionary holds at a distance of 49151, or that and
// back bytes more.
func farthest(n, back int) Input {
	b := Symbols(256)(NewRNG(n+back), 49151+back)
	return Input{Name: fmt.Sprintf("farthest-%d-%d", n, back), Dict: b, Data: append([]byte(nil), b[:n]...)}
}

func dictInputs() []Input {
	all := GenerateDicts([][2]int{{0, 300}, {1, 60}, {2, 60}, {3, 1000}, {12, 1000}, {700, 4096}, {20000, 4096}, {49150, 300}, {49151, 4096}, {49152, 4096}, {60000, 4096}}, 0, 1)
	all = append(all, Quick(GenerateDicts([][2]int{{49151, 60000}}, 0, 1))...)
	for _, back := range []int{0, 1, 2} {
		all = append(all, farthest(4, back), farthest(3000, back))
	}
	return append(all, GenerateRemembered(0, 60, true)...)
}

func dictGroups(seed, seeds int) []group {
	var tiny, short, edges, far []Input
	for _, in := range Tiny(map[int]int{2: 11, 3: 7}) {
		for m := range len(in.Data) + 1 {
			part := split(in.Data, m)
			part.Name = fmt.Sprintf("%s-%d", in.Name, m)
			tiny = append(tiny, part)
		}
	}
	for m := range 13 {
		short = append(short, GenerateDicts([][2]int{{m, 4}, {m, 5}, {m, 9}, {m, 30}, {m, 100}, {m, 1000}}, seed, 10*seeds)...)
	}
	for m := 49146; m < 49156; m++ {
		edges = append(edges, GenerateDicts([][2]int{{m, 5}, {m, 60}, {m, 3000}}, seed, 3*seeds)...)
	}
	for n := range 60 {
		for back := range 5 {
			far = append(far, farthest(n, back))
		}
	}
	return []group{
		{"tiny", tiny},
		{"short", short},
		{"edges", edges},
		{"farthest", far},
		{"remembered", GenerateRemembered(seed, 3000*seeds, true)},
		{"blocks", GenerateDicts([][2]int{{100, 4096}, {1000, 4096}, {4096, 4096}, {16384, 4096}, {33000, 4096}, {65536, 4096}, {200000, 4096}}, seed, 10*seeds)},
		{"large", Quick(GenerateDicts([][2]int{{3000, 70000}, {49151, 20000}, {49151, 200000}, {60000, 66000}}, seed, 4*seeds))},
	}
}

func (d Dict) Golden(t *testing.T, update bool) {
	Golden(t, d.levels(), dictInputs(), "testdata/dict.txt", update)
}

// Written checks streams as the compressor writes them, at the levels from low
// to high.
func (d Dict) Written(t *testing.T, low, high int, examples []Example) {
	ExamplesDict(t, d.Decompress, examples)
	for _, c := range d.levels()[low-1 : high] {
		written(t, c, examples)
	}
}

func (d Dict) roundTrip(t *testing.T, c Compressor, in Input) {
	t.Helper()
	RoundTrip(t, c, 16, in, d.reference(in.Dict), d.with(in.Dict))
	out := c.run(nil, in)
	if m := len(in.Dict); m == 0 {
		if !bytes.Equal(out, c.Pack(nil, in.Data)) {
			t.Fatalf("%s: level %s differs with an empty dictionary", in.Name, c.Name)
		}
		RoundTrip(t, c, 16, in, d.with(nil), d.PlainDecompress)
	} else if m >= 49151 {
		long := in
		long.Dict = append([]byte("no effect"), in.Dict...)
		if !bytes.Equal(out, c.run(nil, long)) {
			t.Fatalf("%s: level %s looks more than 49151 bytes back", in.Name, c.Name)
		}
	}
}

func (d Dict) RoundTrip(t *testing.T) {
	all := dictInputs()
	for _, g := range dictGroups(0, 1)[:1] {
		for i := 0; i < len(g.all); i += 7 {
			all = append(all, g.all[i])
		}
	}
	for _, c := range d.levels() {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			for _, in := range all {
				d.roundTrip(t, c, in)
			}
		})
	}
}

// Concurrent shares a dictionary, which the race detector sees any write to.
func (d Dict) Concurrent(t *testing.T) {
	in := split(Words(NewRNG(1), 24000), 20000)
	want := Must(d.Compress(context.Background(), nil, in.Data, in.Dict, 8))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 5 {
				out := Must(d.Compress(context.Background(), nil, in.Data, in.Dict, 8))
				back, err := d.Decompress(nil, out, in.Dict, len(in.Data))
				if !bytes.Equal(out, want) || !bytes.Equal(back, in.Data) || err != nil {
					t.Errorf("differs when run at once, error %v", err)
				}
			}
		})
	}
	wg.Wait()
}

// Memory checks that there are no allocations with room in dst, and that a
// decoder's use follows the size of the output.
func (d Dict) Memory(t *testing.T) {
	in := split(Words(NewRNG(0), 50000), 45904)
	packed := Must(d.Compress(context.Background(), nil, in.Data, in.Dict, 8))
	dst := bytes.Clone(packed)
	if n := testing.AllocsPerRun(200, func() { dst = Must(d.Compress(context.Background(), dst[:0], in.Data, in.Dict, 8)) }); n >= 1 {
		t.Errorf("%v allocations per call", n)
	}
	out := make([]byte, 0, len(in.Data))
	var err error
	if n := testing.AllocsPerRun(100, func() { out, err = d.Decompress(out[:0], packed, in.Dict, len(in.Data)) }); n != 0 || err != nil {
		t.Errorf("%v allocations to decompress, error %v", n, err)
	}
	if out, err = d.Decompress(nil, []byte{18, 'a', 17, 0, 0}, in.Dict, math.MaxInt); err != nil || cap(out) > 64 {
		t.Errorf("capacity %d for 1 byte, error %v", cap(out), err)
	}
}

// OutOfRange checks that levels there are none of panic.
func (d Dict) OutOfRange(t *testing.T) {
	OutOfRange(t, func(ctx context.Context, dst, src []byte, level int) ([]byte, error) {
		return d.Compress(ctx, dst, src, []byte("abc"), level)
	})
}

// CompareOracle takes the seed and the amount of work from LZO_SEED and LZO_SEEDS.
func (d Dict) CompareOracle(t *testing.T) { CompareOracles(t, d.levels(), "LZO_SEED", "LZO_SEEDS") }

// CompareDecoder does too.
func (d Dict) CompareDecoder(t *testing.T) {
	compareDecoder(t, d.Decompress, d.Format, d.levels(), d.Decoder, true)
}

// Fuzz decompresses data with a dictionary, compares that with the reference, and
// takes the data round trip.
func (d Dict) Fuzz(f *testing.F, examples []Example) {
	for _, e := range examples {
		f.Add(e.Input(f), e.Dictionary(f), 1000)
	}
	r := rand.New(rand.NewPCG(1, 1))
	for _, m := range []int{0, 3, 2100, 20000, 49151} {
		for range 4 {
			dict := make([]byte, m)
			for i := range dict {
				dict[i] = byte(r.Uint32())
			}
			in, n := d.Format.InstructionsDict(r, 20, m)
			f.Add(in, dict, n)
		}
	}
	f.Fuzz(func(t *testing.T, data, dict []byte, limit int) {
		was := bytes.Clone(dict)
		checkDecoder(t, d.with(dict), d.Format, data, dict, limit)
		if len(dict) == 0 {
			checkDecoder(t, d.PlainDecompress, d.Format, data, nil, limit)
		}
		level := uint(limit) % 9
		d.roundTrip(t, d.levels()[level], Input{Name: "fuzz " + strconv.Itoa(int(level)+1), Data: data, Dict: dict})
		if !bytes.Equal(dict, was) {
			t.Fatal("wrote to the dictionary")
		}
	})
}

// dictBlocks are the last quarter of data, in blocks, and what is before them.
func dictBlocks(n int) (dict []byte, blocks [][]byte) {
	b := Mixed(NewRNG(3), 1<<18)
	for i := 3 << 16; i < len(b); i += n {
		blocks = append(blocks, b[i:i+n])
	}
	return b[:3<<16], blocks
}

func (d Dict) BenchmarkCompress(b *testing.B) {
	d.benchmark(b, func(dst, src, _, dict []byte) []byte {
		return Must(d.Compress(context.Background(), dst, src, dict, 8))
	})
}

func (d Dict) BenchmarkDecompress(b *testing.B) {
	d.benchmark(b, func(dst, src, packed, dict []byte) []byte {
		dst, err := d.Decompress(dst, packed, dict, len(src))
		if err != nil {
			b.Fatal(err)
		}
		return dst
	})
}

func (d Dict) benchmark(b *testing.B, f func(dst, src, packed, dict []byte) []byte) {
	for _, n := range []int{4096, 65536} {
		dict, blocks := dictBlocks(n)
		packed := make([][]byte, len(blocks))
		for i, src := range blocks {
			packed[i] = Must(d.Compress(context.Background(), nil, src, dict, 8))
		}
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.SetBytes(int64(n * len(blocks)))
			b.ReportAllocs()
			var dst []byte
			for b.Loop() {
				for i, src := range blocks {
					dst = f(dst[:0], src, packed[i], dict)
				}
			}
		})
	}
}
