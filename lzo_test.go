// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/lzo1x"
	"github.com/W-Floyd/go-lzo/lzo1y"
	"github.com/W-Floyd/go-lzo/lzo1z"
	"github.com/W-Floyd/go-lzo/lzorle"
)

type compress = func(dst, src []byte) []byte

func level(f func(dst, src []byte, level int) []byte, level int) compress {
	return func(dst, src []byte) []byte { return f(dst, src, level) }
}

// want has what each of Encoders is to give.
func want() map[Encoder]compress {
	m := map[Encoder]compress{
		{Variant: Variant1}:                          lzo1x.Compress1,
		{Variant: Variant1v11}:                       lzo1x.Compress1v11,
		{Variant: Variant1v12}:                       lzo1x.Compress1v12,
		{Variant: Variant1v15}:                       lzo1x.CompressLinux,
		{Variant: Variant1, Build: BuildOld}:         lzo1x.CompressLinuxOld,
		{Variant: Variant1v11, Build: BuildOld}:      lzo1x.Compress1v11Old,
		{Variant: Variant1v12, Build: BuildOld}:      lzo1x.Compress1v12Old,
		{Variant: Variant1v15, Build: BuildOld}:      lzo1x.Compress1v15Old,
		{Format: LZO1Y, Variant: Variant1}:           lzo1y.Compress1,
		{LZO1Y, Variant1, 0, BuildOld, false, false}: lzo1y.Compress1Old,
		{Format: LZORLE, Variant: Variant1}:          lzorle.Compress,
	}
	for l := 1; l <= 9; l++ {
		m[Encoder{Format: LZO1X, Level: l}] = level(lzo1x.Compress, l)
		m[Encoder{Format: LZO1Y, Level: l}] = level(lzo1y.Compress, l)
		m[Encoder{Format: LZO1Z, Level: l}] = level(lzo1z.Compress, l)
	}
	for l := 7; l <= 9; l++ {
		m[Encoder{Level: l, Optimized: true}] = func(dst, src []byte) []byte {
			out, err := lzo1x.Optimize(dst, lzo1x.Compress(nil, src, l), len(src))
			if err != nil {
				panic(err)
			}
			return out
		}
	}
	for _, b := range []struct {
		build Build
		x     lzo1x.Build
		y     lzo1y.Build
	}{
		{Build205AMD64, lzo1x.Build205AMD64, lzo1y.Build205AMD64},
		{Build205I386, lzo1x.Build205I386, lzo1y.Build205I386},
		{Build205PPC, lzo1x.Build205PPC, lzo1y.Build205PPC},
		{Build206I386, lzo1x.Build206I386, lzo1y.Build206I386},
		{Build206PPC, lzo1x.Build206PPC, lzo1y.Build206PPC},
		{Build207BigEndian, lzo1x.Build207BigEndian, lzo1y.Build207BigEndian},
		{BuildGeneric, lzo1x.BuildGeneric, lzo1y.BuildGeneric},
	} {
		m[Encoder{Variant: Variant1, Build: b.build}] = b.x.Compress1
		m[Encoder{Variant: Variant1v11, Build: b.build}] = b.x.Compress1v11
		m[Encoder{Variant: Variant1v12, Build: b.build}] = b.x.Compress1v12
		m[Encoder{Variant: Variant1v15, Build: b.build}] = b.x.Compress1v15
		m[Encoder{Format: LZO1Y, Variant: Variant1, Build: b.build}] = b.y.Compress1
	}
	return m
}

// inputs tell all of Encoders apart.
func inputs() [][]byte {
	return [][]byte{
		lzotest.Mixed(lzotest.NewRNG(5), 130000),
		lzotest.Words(lzotest.NewRNG(6), 70000),
		lzotest.Fields(lzotest.NewRNG(7), 60000),
		lzotest.Symbols(3)(lzotest.NewRNG(8), 5000),
	}
}

func TestEncoders(t *testing.T) {
	want, all := want(), Encoders()
	if len(all) != len(want) {
		t.Errorf("%d encoders, not %d", len(all), len(want))
	}
	outputs, names := map[string]Encoder{}, map[string]bool{}
	for _, e := range all {
		f := want[e]
		if f == nil {
			t.Errorf("%v is not expected", e)
			continue
		}
		var joined []byte
		for _, src := range inputs() {
			packed := e.Compress([]byte("before"), src)
			if !bytes.Equal(packed, f([]byte("before"), src)) {
				t.Errorf("%v gives other output", e)
			}
			if plain, err := e.Decompress(nil, packed[6:], len(src)); err != nil || !bytes.Equal(plain, src) {
				t.Errorf("%v: Decompress: %v", e, err)
			}
			joined = append(joined, packed...)
		}
		if x, ok := outputs[string(joined)]; ok {
			t.Errorf("%v gives the same as %v", e, x)
		}
		outputs[string(joined)] = e
		if names[e.String()] {
			t.Errorf("two are named %v", e)
		}
		names[e.String()] = true
	}
}

func TestValues(t *testing.T) {
	got := []Build{BuildOld, BuildCurrent, Build205AMD64, Build205I386, Build205PPC, Build206I386, Build206PPC, Build207BigEndian, BuildGeneric}
	if !slices.Equal(got, []Build{-1, 0, 1, 2, 3, 4, 5, 6, 7}) {
		t.Errorf("the values of Build changed: %d", got)
	}
}

func TestNoEncoder(t *testing.T) {
	for _, e := range []Encoder{
		{},
		{Level: 10},
		{Level: -1},
		{Level: 8, Build: BuildOld},
		{Level: 8, Kept: true},
		{Format: LZO1Z, Level: 8, Optimized: true},
		{Format: LZORLE, Level: 8},
		{Format: 4, Level: 8},
		{Format: -1, Variant: Variant1},
		{Variant: Variant1, Level: 1},
		{Variant: Variant1, Optimized: true},
		{Variant: Variant1, Build: 8},
		{Variant: Variant1, Build: -2},
		{Variant: 5},
		{Variant: -1},
		{Format: LZO1Y, Variant: Variant1v15},
		{Format: LZO1Y, Variant: Variant1, Build: 8},
		{Format: LZO1Z, Variant: Variant1},
		{Format: LZORLE, Variant: Variant1, Build: BuildOld},
		{Format: LZORLE, Variant: Variant1v15},
		{Variant: Variant1, Kept: true},
		{Variant: Variant1v11, Build: BuildOld, Kept: true},
		{Format: LZO1Y, Variant: Variant1, Build: BuildOld, Kept: true},
	} {
		for name, f := range map[string]func(){
			"Compress": func() { e.Compress(nil, nil) },
			"Stream":   func() { e.Stream() },
		} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("%s of %v does not panic", name, e)
					}
				}()
				f()
			}()
		}
	}
}

func pairs(f compress, blocks [][]byte) (list []Pair) {
	for _, b := range blocks {
		list = append(list, Pair{f(nil, b), b})
	}
	return list
}

func TestFind(t *testing.T) {
	ctx := context.Background()
	all := inputs()
	for e, f := range want() {
		// All of the inputs leave one, and a short block several.
		found, err := Search{}.Find(ctx, pairs(f, all)...)
		if err != nil || !slices.Equal(found, []Encoder{e}) {
			t.Errorf("%v: found %v, %v", e, found, err)
		}
		short := pairs(f, [][]byte{all[0][:300]})
		found, err = Search{Workers: 1}.Find(ctx, short...)
		if err != nil || !slices.Contains(found, e) {
			t.Errorf("%v: found %v, %v for a short block", e, found, err)
		}
		for _, x := range found {
			if !bytes.Equal(x.Compress(nil, short[0].Plain), short[0].Packed) {
				t.Errorf("%v: %v is wrong", e, x)
			}
		}
	}
}

func TestNotFound(t *testing.T) {
	src := lzotest.Words(lzotest.NewRNG(1), 5000)
	good := Pair{lzo1x.Compress1(nil, src), src}
	other := bytes.Clone(src)
	other[4000] ^= 1
	// A valid block that no encoder writes: one literal run for all.
	literals := []byte{0}
	n := len(src) - 18
	for ; n > 255; n -= 255 {
		literals = append(literals, 0)
	}
	literals = append(append(append(literals, byte(n)), src...), 17, 0, 0)
	if plain, err := lzo1x.Decompress(nil, literals, len(src)); err != nil || !bytes.Equal(plain, src) {
		t.Fatal(err)
	}
	for name, bad := range map[string]Pair{
		"other data":  {good.Packed, other},
		"longer data": {good.Packed, append(bytes.Clone(src), 0)},
		"less data":   {good.Packed, src[:4999]},
		"padding":     {append(bytes.Clone(good.Packed), 0), src},
		"truncated":   {good.Packed[:len(good.Packed)-1], src},
		"empty":       {[]byte{}, src},
		"no encoder":  {literals, src},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			for _, blocks := range [][]Pair{{bad}, {good, bad}, {bad, good}} {
				if found, err := (Search{}).Find(ctx, blocks...); err != ErrNotFound || found != nil {
					t.Errorf("Find: %v, %v", found, err)
				}
				if found, err := (Search{}).FindStream(ctx, blocks...); err != ErrNotFound || found != nil {
					t.Errorf("FindStream: %v, %v", found, err)
				}
				list, err := Search{}.Rank(ctx, blocks...)
				if len(blocks) == 1 {
					if err != ErrNotFound || list != nil {
						t.Errorf("Rank: %v, %v", list, err)
					}
				} else if err != nil || list[0] != (Match{Encoder{Variant: Variant1}, 1}) {
					t.Errorf("Rank: %v, %v", list, err)
				}
			}
		})
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := Pair{lzo1x.Compress1(nil, nil), nil}
	_, err1 := Search{}.Find(ctx, b)
	_, err2 := Search{}.FindStream(ctx, b)
	_, err3 := Search{}.Rank(ctx, b)
	for _, err := range []error{err1, err2, err3} {
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}
}

// similar has blocks that an entry of an earlier one changes.
func similar() (blocks [][]byte) {
	r := lzotest.NewRNG(3)
	for range 8 {
		blocks = append(blocks, lzotest.Words(r, 20000), lzotest.Symbols(4)(r, 9000))
	}
	return blocks
}

func TestFindStream(t *testing.T) {
	ctx := context.Background()
	blocks := similar()
	for _, c := range []struct {
		Encoder
		compress
	}{
		{Encoder{Variant: Variant1, Build: BuildOld, Kept: true}, new(lzo1x.Encoder1Old).Compress},
		{Encoder{Variant: Variant1v15, Build: BuildOld, Kept: true}, new(lzo1x.Encoder1v15Old).Compress},
		{Encoder{Variant: Variant1, Build: BuildGeneric, Kept: true}, new(lzo1x.Encoder1Generic).Compress},
		{Encoder{Variant: Variant1v15, Build: BuildGeneric, Kept: true}, new(lzo1x.Encoder1v15Generic).Compress},
	} {
		t.Run(fmt.Sprint(c.Encoder), func(t *testing.T) {
			file := pairs(c.compress, blocks)
			stream := c.Encoder.Stream()
			for i, b := range file {
				if !bytes.Equal(stream.Compress(nil, b.Plain), b.Packed) {
					t.Errorf("Stream gives another block %d", i)
				}
			}
			if !bytes.Equal(c.Encoder.Compress(nil, blocks[0]), file[0].Packed) {
				t.Error("Compress is not as for the first block")
			}
			stored := slices.Clone(file)
			stored[0].Packed, stored[5].Packed = nil, nil
			for _, blocks := range [][]Pair{file, stored} {
				if found, err := (Search{}).FindStream(ctx, blocks...); err != nil || !slices.Equal(found, []Encoder{c.Encoder}) {
					t.Errorf("found %v, %v", found, err)
				}
			}
			if found, err := (Search{}).Find(ctx, file...); err != ErrNotFound {
				t.Errorf("Find gives %v, %v", found, err)
			}
			// Without the first block, the history is missing.
			if found, err := (Search{}).FindStream(ctx, file[1:]...); err != ErrNotFound {
				t.Errorf("found %v, %v without the first block", found, err)
			}
		})
	}
	e := Encoder{Level: 7, Optimized: true}
	if found, err := (Search{}).FindStream(ctx, pairs(e.Compress, blocks)...); err != nil || !slices.Equal(found, []Encoder{e}) {
		t.Errorf("found %v, %v for %v", found, err, e)
	}
}

func TestRank(t *testing.T) {
	blocks := inputs()
	list := pairs(lzo1x.CompressLinuxOld, blocks[:3])
	list = append(list, pairs(lzorle.Compress, blocks[3:])...)
	list = append(list, Pair{nil, blocks[0]})
	got, err := Search{}.Rank(context.Background(), list...)
	want := []Match{
		{Encoder{Variant: Variant1, Build: BuildOld}, 3},
		{Encoder{Format: LZORLE, Variant: Variant1}, 1},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v, %v", got, err)
	}
}
