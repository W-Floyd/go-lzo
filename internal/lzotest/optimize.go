// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/stream"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

// An optimization is a block and what the library makes of it as LZO1X and as
// LZO1Y, in the notation of Example. Without X it stays the same, without Y that
// is as X.
type optimization struct{ name, in, x, y string }

const same = "same"

var optimizations = []optimization{
	{"P1", "01 61 62 63 64 | 4d 00 65 | 00 00 | 11 00 00", "01 61 62 63 64 4f 00 65 65 65 11 00 00", ""},
	{"P2", "01 61 62 63 64 | 4d 00 65 | 00 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 4c 00 04 65 65 65 77 78 79 7a 11 00 00", ""},
	{"N1", "01 61 62 63 64 | 4c 00 | 01 77 78 79 7a | 11 00 00", "08 61 62 63 64 61 62 63 77 78 79 7a 11 00 00", ""},
	{"G1", "01 61 62 63 64 | 4c 00 | 21 08 00 | 11 00 00", "01 61 62 63 64 4f 00 61 62 63 11 00 00", ""},
	{"G1, far", "15 61 62 63 64 | 20 00*64 1c 00 00 | 11 04 00 | 11 00 00", "15 61 62 63 64 20 00*64 1c 03 00 61 62 63 11 00 00", ""},
	{"G2, L = 0", "01 61 62 63 64 | 4c 00 | 21 08 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 4c 00 04 61 62 63 77 78 79 7a 11 00 00", ""},
	{"G2, L = 2", "01 61 62 63 64 | 4e 00 65 66 | 21 08 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 4c 00 06 65 66 63 65 66 77 78 79 7a 11 00 00", ""},
	{"P1, then G2", "01 61 62 63 64 | 6d 00 65 | 00 00 | 21 08 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 6c 00 07 65*6 77 78 79 7a 11 00 00", ""},
	{"G1, then G2", "01 61 62 63 64 | 6c 00 | 21 04 00 | 21 08 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 6c 00 07 63 64 63 63 64 63 77 78 79 7a 11 00 00", "01 61 62 63 64 6c 00 07 64 61 64 64 61 64 77 78 79 7a 11 00 00"},
	{"P2, then N1", "01 61 62 63 64 | 6d 00 65 | 0c 00 | 01 77 78 79 7a | 4c 00 | 01 70 71 72 73 | 11 00 00", "01 61 62 63 64 6c 00 0b 65 62 63 77 78 79 7a 77 78 79 70 71 72 73 11 00 00", "01 61 62 63 64 6c 00 0b 65 63 64 77 78 79 7a 77 78 79 70 71 72 73 11 00 00"},
	{"first-byte run: not N1", "15 61 62 63 64 | 4c 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"first-byte run: not P2", "14 61 62 63 | 08 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"G2, then N1", "01 61 62 63 64 | 4c 00 | 21 08 00 | 01 77 78 79 7a | 4c 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 4c 00 0b 61 62 63 77 78 79 7a 77 78 79 77 78 79 7a 11 00 00", ""},
	{"N1, then N1", "01 61 62 63 64 | 4c 00 | 01 77 78 79 7a | 48 00 | 01 70 71 72 73 | 11 00 00", "0f 61 62 63 64 61 62 63 77 78 79 7a 78 79 7a 70 71 72 73 11 00 00", ""},
	{"one pass of the four that change it", "01 61 62 63 64 | 4d 00 65 | 01 00 66 | 01 00 67 | 01 00 68 | 00 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 4d 00 65 01 00 66 01 00 67 00 00 04 68 68 68 77 78 79 7a 11 00 00", ""},
	{"empty", "11 00 00", same, ""},
	{"first-byte run: not P1", "12 61 | 00 00 | 11 00 00", same, ""},
	{"first-byte run, then a match, then P1", "12 61 | 21 01 00 65 | 00 00 | 11 00 00", "12 61 21 03 00 65 65 65 11 00 00", ""},
	{"first-byte run, then two of G1", "12 61 | 21 00 00 | 21 00 00 | 11 00 00", "12 61 21 03 00 61 61 61 11 00 00", ""},
	{"P1, next opcode 16", "01 61 62 63 64 | 20 00*64 1d 01 00 65 | 00 00 | 10 01 04 00 | 11 00 00", "01 61 62 63 64 20 00*64 1d 03 00 65 65 65 10 01 04 00 11 00 00", ""},
	{"P1 after a mid with an extended length", "01 61 62 63 64 | 20 01 01 00 65 | 04 00 | 11 00 00", "01 61 62 63 64 20 01 03 00 65 64 65 11 00 00", ""},
	{"P1 after a far of length 9", "15 61 62 63 64 | 20 00*128 5b 00 00 | 1f 01 00 65 | 00 00 | 11 00 00", "15 61 62 63 64 20 00*128 5b 00 00 1f 03 00 65 65 65 11 00 00", ""},
	{"P1 after a far with an extended length", "15 61 62 63 64 | 20 00*128 5b 00 00 | 18 01 01 00 65 | 00 00 | 11 00 00", "15 61 62 63 64 20 00*128 5b 00 00 18 01 03 00 65 65 65 11 00 00", ""},
	{"P1, tail count beside distance bits", "01 61 62 63 64 | 21 0d 00 65 | 04 00 | 4c 00 | 11 00 00", "01 61 62 63 64 21 0f 00 65 63 65 4c 00 11 00 00", ""},
	{"P1 after a pair", "01 61 62 63 64 | 4d 00 65 | 01 00 66 | 04 00 | 11 00 00", "01 61 62 63 64 4d 00 65 03 00 66 65 66 11 00 00", ""},
	{"P1 needs a tail of 1", "01 61 62 63 64 | 4e 00 65 66 | 00 00 | 11 00 00", same, ""},
	{"P1 needs a pair without a tail", "01 61 62 63 64 | 4d 00 65 | 01 00 66 | 11 00 00", same, ""},
	{"P2, L = 1, longest", "01 61 62 63 64 | 4d 00 65 | 04 00 | 0c 70*15 | 11 00 00", "01 61 62 63 64 4c 00 0f 65 63 65 70*15 11 00 00", ""},
	{"P2, L = 1, too long", "01 61 62 63 64 | 4d 00 65 | 04 00 | 0d 70*16 | 11 00 00", same, ""},
	{"P2, L = 2, longest", "01 61 62 63 64 | 4e 00 65 66 | 04 00 | 0b 70*14 | 11 00 00", "01 61 62 63 64 4c 00 0f 65 66 65 66 70*14 11 00 00", ""},
	{"P2, L = 2, too long", "01 61 62 63 64 | 4e 00 65 66 | 04 00 | 0c 70*15 | 11 00 00", same, ""},
	{"P2, L = 3, longest", "01 61 62 63 64 | 4f 00 65 66 67 | 04 00 | 0a 70*13 | 11 00 00", "01 61 62 63 64 4c 00 0f 65 66 67 66 67 70*13 11 00 00", ""},
	{"P2, L = 3, too long", "01 61 62 63 64 | 4f 00 65 66 67 | 04 00 | 0b 70*14 | 11 00 00", same, ""},
	{"P2 not before a run of 19", "01 61 62 63 64 | 4d 00 65 | 04 00 | 00 01 70*19 | 11 00 00", same, ""},
	{"P2 after a mid", "01 61 62 63 64 | 22 0d 00 65 | 04 00 | 01 77 78 79 7a | 11 00 00", "01 61 62 63 64 22 0c 00 04 65 64 65 77 78 79 7a 11 00 00", ""},
	{"N1, L = 4, longest", "01 61 62 63 64 | 4c 00 | 08 70*11 | 11 00 00", "0f 61 62 63 64 61 62 63 70*11 11 00 00", ""},
	{"N1, L = 4, too long", "01 61 62 63 64 | 4c 00 | 09 70*12 | 11 00 00", same, ""},
	{"N1, L = 11, longest", "08 61*9 62 63 | 44 00 | 01 77 78 79 7a | 11 00 00", "0f 61*9 62 63 62 63 62 77 78 79 7a 11 00 00", ""},
	{"N1, L = 11, too long", "08 61*9 62 63 | 44 00 | 02 77 78 79 7a 7b | 11 00 00", same, ""},
	{"N1, L = 12, too long", "09 61*10 62 63 | 44 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"N1 not after a run of 19", "00 01 61*19 | 44 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"N1 not before a run of 19", "01 61 62 63 64 | 4c 00 | 00 01 70*19 | 11 00 00", same, ""},
	{"N1 not before a match", "01 61 62 63 64 | 4c 00 | 4c 00 | 11 00 00", same, ""},
	{"N1 needs a near without a tail", "01 61 62 63 64 | 4d 00 65 | 4c 00 | 11 00 00", same, ""},
	{"N1 not after a match", "01 61 62 63 64 | 4d 00 65 | 4c 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"N1, but of length 4 in LZO1Y", "05 61 62 63 64 65 66 67 68 | 5c 00 | 01 77 78 79 7a | 11 00 00", "0c 61 62 63 64 65 66 67 68 61 62 63 77 78 79 7a 11 00 00", same},
	{"near of length 4", "01 61 62 63 64 | 60 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"G1, distance 32768", "15 61 62 63 64 | 20 00*128 5b 00 00 | 19 00 00 | 11 00 00", "15 61 62 63 64 20 00*128 5b 03 00 61 62 63 11 00 00", ""},
	{"G1 needs L = 0", "01 61 62 63 64 | 4d 00 65 | 21 08 00 | 11 00 00", same, ""},
	{"G1 not after a run", "01 61 62 63 64 | 21 08 00 | 11 00 00", same, ""},
	{"G1 of length 4", "01 61 62 63 64 | 4c 00 | 22 08 00 | 11 00 00", same, ""},
	{"G1, far of length 4", "15 61 62 63 64 | 20 00*64 1c 00 00 | 12 04 00 | 11 00 00", same, ""},
	{"G2, L = 0, longest", "01 61 62 63 64 | 4c 00 | 21 08 00 | 0c 70*15 | 11 00 00", "01 61 62 63 64 4c 00 0f 61 62 63 70*15 11 00 00", ""},
	{"G2, L = 0, too long", "01 61 62 63 64 | 4c 00 | 21 08 00 | 0d 70*16 | 11 00 00", same, ""},
	{"G2, L = 3, longest", "01 61 62 63 64 | 4f 00 65 66 67 | 21 08 00 | 09 70*12 | 11 00 00", "01 61 62 63 64 4c 00 0f 65 66 67 65 66 67 70*12 11 00 00", ""},
	{"G2, L = 3, too long", "01 61 62 63 64 | 4f 00 65 66 67 | 21 08 00 | 0a 70*13 | 11 00 00", same, ""},
	{"G2 not before a run of 19", "01 61 62 63 64 | 4c 00 | 21 08 00 | 00 01 70*19 | 11 00 00", same, ""},
	{"G2 not after a run", "01 61 62 63 64 | 21 08 00 | 01 77 78 79 7a | 11 00 00", same, ""},
	{"triple", "01 61 62 63 64 | 20 00*7 df 00 00 | 01 77 78 79 7a | 00 00 | 01 77 78 79 7a | 11 00 00", same, ""},
}

// refusals are blocks with a fault after what would be rewritten.
var refusals = []Example{
	{Name: "distance 14 after 13 bytes, after P1", In: "01 61 62 63 64 | 4d 00 65 | 00 00 | 21 34 00 | 11 00 00", Err: stream.ErrCorrupt},
	{Name: "distance 16 after 15 bytes, after P2", In: "01 61 62 63 64 | 4d 00 65 | 00 00 | 01 77 78 79 7a | 21 3c 00 | 11 00 00", Err: stream.ErrCorrupt},
	{Name: "distance 5 after 4 bytes, at N1", In: "01 61 62 63 64 | 40 01 | 01 77 78 79 7a | 11 00 00", Err: stream.ErrCorrupt},
	{Name: "distance 8 after 7 bytes, at G1", In: "01 61 62 63 64 | 4c 00 | 21 1c 00 | 11 00 00", Err: stream.ErrCorrupt},
	{Name: "distance 9 after 8 bytes, at P1", In: "01 61 62 63 64 | 4d 00 65 | 00 02 | 11 00 00", Err: stream.ErrCorrupt},
	{Name: "distance 2 after 1 byte of a first-byte run", In: "12 61 | 04 00 | 11 00 00", Err: stream.ErrCorrupt},
	{Name: "another end marker, after G1", In: "01 61 62 63 64 | 4c 00 | 21 08 00 | 12 00 00", Err: stream.ErrCorrupt},
	{Name: "a byte too many, after G1", In: "01 61 62 63 64 | 4c 00 | 21 08 00 | 11 00 00 | 11", Err: stream.ErrTrailing},
	{Name: "cut after the pair of P2", In: "01 61 62 63 64 | 4d 00 65 | 00 00", Err: stream.ErrTruncated},
	{Name: "cut after the run of P2", In: "01 61 62 63 64 | 4d 00 65 | 00 00 | 01 77 78 79 7a", Err: stream.ErrTruncated},
}

// NoContext is an optimizer that is never canceled.
func NoContext(optimize func(ctx context.Context, dst, src []byte, limit int) ([]byte, error)) decompress {
	return func(dst, src []byte, limit int) ([]byte, error) {
		return optimize(context.Background(), dst, src, limit)
	}
}

// Optimize checks an optimizer against examples, and that it refuses the faulty
// ones of its decoder.
func Optimize(t *testing.T, optimize, decompress decompress, format streamtest.Format, examples []Example) {
	try := func(t *testing.T, in []byte, limit int, want []byte, wantErr error) {
		t.Helper()
		for _, dst := range [][]byte{nil, []byte("KEPT"), append(make([]byte, 0, 1<<17), "KEPT"...)} {
			src := bytes.Clone(in)
			out, err := optimize(dst, src, limit)
			if !errors.Is(err, wantErr) {
				t.Fatalf("%d bytes, limit %d: error %v, want %v", len(in), limit, err, wantErr)
			}
			if !bytes.Equal(out, append(bytes.Clone(dst), want...)) {
				t.Fatalf("limit %d: % x, want % x", limit, out[min(len(dst), len(out)):], want)
			}
			if !bytes.Equal(src, in) {
				t.Fatal("src modified")
			}
			if len(out) < cap(dst) && slices.Max(dst[len(out):cap(dst)]) != 0 {
				t.Fatal("wrote beyond the block")
			}
		}
	}
	for _, o := range optimizations {
		t.Run(o.name, func(t *testing.T) {
			want := o.x
			if format == streamtest.LZO1Y && o.y != "" {
				want = o.y
			}
			if want == same {
				want = o.in
			}
			in, out := Example{In: o.in}.Input(t), Example{In: want}.Input(t)
			plain, err := decompress(nil, in, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			if back, err := decompress(nil, out, len(plain)); err != nil || !bytes.Equal(back, plain) {
				t.Fatalf("what is wanted decodes to something else, error %v", err)
			}
			for _, limit := range []int{len(plain), len(plain) + 1, math.MaxInt} {
				try(t, in, limit, out, nil)
			}
			try(t, in, len(plain)-1, nil, stream.ErrLimit)
			try(t, in, -1, nil, stream.ErrLimit)
			try(t, append(bytes.Clone(in), 0), len(plain), nil, stream.ErrTrailing)
			for n := range in {
				try(t, in[:n:n], len(plain), nil, stream.ErrTruncated)
			}
		})
	}
	for _, e := range append(refusals, examples...) {
		if e.Err != nil {
			t.Run(e.Name, func(t *testing.T) {
				limit := 1 << 20
				if e.Err == stream.ErrLimit {
					limit = len(e.Output(t)) - 1
				}
				try(t, e.Input(t), limit, nil, e.Err)
			})
		}
	}
}

// CheckOptimize checks an optimizer on any input.
func CheckOptimize(t *testing.T, optimize, decompress decompress, format streamtest.Format, in []byte, limit int) {
	t.Helper()
	src, prefix := bytes.Clone(in), []byte("KEPT")
	got, err := optimize(prefix, src, limit)
	if !bytes.Equal(src, in) || !bytes.HasPrefix(got, prefix) {
		t.Fatalf("src or dst modified: %x", in)
	}
	got = got[len(prefix):]
	plain, wantErr := decompress(nil, in, limit)
	if err != wantErr || err != nil && len(got) > 0 {
		t.Fatalf("%d bytes and error %v, for the decoder %v: %x", len(got), err, wantErr, in)
	}
	if err != nil {
		return
	}
	if back, err := decompress(nil, got, len(plain)); len(got) != len(in) || err != nil || !bytes.Equal(back, plain) {
		t.Fatalf("%x became %x: error %v", in, got, err)
	}
	if len(plain) <= 1<<20 {
		if want := format.Optimized(in, map[string]int{}); !bytes.Equal(got, want) {
			t.Fatalf("%x became %x, for the reference %x", in, got, want)
		}
	}
}

// RandomOptimize does so on random streams, whole and damaged.
func RandomOptimize(t *testing.T, optimize, decompress decompress, format streamtest.Format) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		b := format.Rewritable(r.IntN, 1+r.IntN(30))
		CheckOptimize(t, optimize, decompress, format, b, 1<<20)
		CheckOptimize(t, optimize, decompress, format, streamtest.Damage(r, b), 1<<20)
	}
}

// OptimizeOutputs does so on what the compressors make of strings of 3 bytes.
// Those before LZO 2.05 write matches of 3, some of which N1 changes.
func OptimizeOutputs(t *testing.T, optimize, decompress decompress, format streamtest.Format, compressors []Compressor) {
	for _, c := range compressors {
		changed := false
		for _, in := range GenerateTrigrams([]int{100, 4096, 30000}, 0, 8) {
			b := c.Pack(nil, in.Data)
			CheckOptimize(t, optimize, decompress, format, b, len(in.Data))
			out, _ := optimize(nil, b, len(in.Data))
			changed = changed || !bytes.Equal(out, b)
		}
		if old := strings.HasSuffix(c.Name, "Old"); old != changed {
			t.Errorf("%s: changed: %v", c.Name, changed)
		}
	}
}

func OptimizeSeeds(f *testing.F, format streamtest.Format) {
	for _, o := range optimizations {
		f.Add(Example{In: o.in}.Input(f), 1<<20)
	}
	for _, e := range refusals {
		f.Add(e.Input(f), 1<<20)
	}
	for seed := range 20 {
		f.Add(format.Rewritable(NewRNG(seed).N, 20), 1<<20)
	}
}

func rewritable(format streamtest.Format, seed, count int) (all []Input) {
	for i := range count {
		r := NewRNG(seed + i)
		all = append(all, Input{Name: fmt.Sprintf("rewritable-%d", i), Data: format.Rewritable(r.N, 1+r.N(60))})
	}
	return all
}

func optimizer(optimize decompress, oracle string) Compressor {
	return Compressor{Name: "optimize", Oracle: oracle, Compress: func(_ context.Context, dst, src []byte) ([]byte, error) {
		out, err := optimize(dst, src, 1<<30)
		if err != nil {
			return []byte(err.Error()), nil
		}
		return out, nil
	}}
}

// OptimizeGolden is Golden with blocks as the input: random ones, enough to reach
// all rules, and of the compressors.
func OptimizeGolden(t *testing.T, optimize decompress, format streamtest.Format, compressors []Compressor, oracle, file string, update bool) {
	all := rewritable(format, 0, 300)
	for _, in := range append(Generate([]int{50, 1000, 4096}, 0, 1), GenerateClasses([]int{4096, 60000}, 0, 2)...) {
		for _, c := range compressors {
			all = append(all, Input{Name: in.Name + "/" + c.Name, Data: c.Pack(nil, in.Data)})
		}
	}
	hits := map[string]int{}
	for _, in := range all {
		format.Optimized(in.Data, hits)
	}
	for _, rule := range streamtest.Rules {
		if hits[rule] < 3 {
			t.Errorf("%s is used %d times", rule, hits[rule])
		}
	}
	Golden(t, []Compressor{optimizer(optimize, oracle)}, all, file, update)
}

// CompareOptimizer compares an optimizer with the program named by an environment
// variable, which gets only valid blocks. LZO_SEED and LZO_SEEDS are the seed and
// the amount of work.
func CompareOptimizer(t *testing.T, optimize decompress, format streamtest.Format, compressors []Compressor, oracle string) {
	program := os.Getenv(oracle)
	if program == "" {
		t.Skip(oracle, "is not set")
	}
	seed, seeds := number("LZO_SEED", 1000), number("LZO_SEEDS", 1)
	all := rewritable(format, seed, 50000*seeds)
	for _, in := range append(Generate([]int{100, 1000, 4096}, seed, 20*seeds), GenerateClasses([]int{4096, 60000}, seed, 10*seeds)...) {
		for _, c := range compressors {
			all = append(all, Input{Name: in.Name + "/" + c.Name, Data: c.Pack(nil, in.Data)})
		}
	}
	c := optimizer(optimize, oracle)
	changed := 0
	for i, want := range Oracle(t, all, program) {
		if in := all[i]; !bytes.Equal(c.Pack(nil, in.Data), want) {
			t.Fatalf("%s differs: %x", in.Name, in.Data)
		} else if !bytes.Equal(in.Data, want) {
			changed++
		}
	}
	t.Logf("%d blocks, %d changed", len(all), changed)
}
