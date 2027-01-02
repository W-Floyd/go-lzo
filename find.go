// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo

import (
	"bytes"
	"context"
	"errors"
	"slices"

	"github.com/W-Floyd/go-lzo/internal/parallel"
)

// ErrNotFound means that no known encoder writes the data.
var ErrNotFound = errors.New("lzo: no known encoder writes this")

// Encoders are those to try for blocks by themselves, the likelier ones first. No two are
// the same for all blocks, but many are for most small ones.
//
// Optimized is there for what lzop does with it only: LZO1X at levels 7 to 9.
func Encoders() (list []Encoder) {
	add := func(e Encoder) { list = append(list, e) }
	for _, b := range []Build{BuildCurrent, BuildOld} {
		add(Encoder{Variant: Variant1, Build: b})
		add(Encoder{Variant: Variant1v15, Build: b})
	}
	levels := []int{8, 9, 7, 6, 5, 4, 3, 2, 1}
	for _, l := range levels {
		add(Encoder{Level: l})
	}
	for _, l := range levels[:3] {
		add(Encoder{Level: l, Optimized: true})
	}
	add(Encoder{Format: LZORLE, Variant: Variant1})
	for _, b := range []Build{BuildCurrent, BuildOld} {
		add(Encoder{Variant: Variant1v12, Build: b})
		add(Encoder{Variant: Variant1v11, Build: b})
	}
	builds := []Build{
		Build206I386, BuildGeneric, Build205AMD64, Build205I386, Build206PPC, Build205PPC, Build207BigEndian,
	}
	for _, b := range builds {
		for _, v := range []Variant{Variant1, Variant1v15, Variant1v12, Variant1v11} {
			add(Encoder{Variant: v, Build: b})
		}
	}
	for _, b := range append([]Build{BuildCurrent, BuildOld}, builds...) {
		add(Encoder{Format: LZO1Y, Variant: Variant1, Build: b})
	}
	for _, f := range []Format{LZO1Y, LZO1Z} {
		for _, l := range levels {
			add(Encoder{Format: f, Level: l})
		}
	}
	return list
}

// StreamEncoders is Encoders and then those with Kept.
func StreamEncoders() []Encoder {
	list := Encoders()
	for _, b := range []Build{BuildOld, BuildGeneric} {
		for _, v := range []Variant{Variant1, Variant1v15} {
			list = append(list, Encoder{Variant: v, Build: b, Kept: true})
		}
	}
	return list
}

// Pair is a block, compressed and expanded.
type Pair struct {
	// Packed is the compressed form, without a container's padding. If it is nil, as for
	// a block that was stored uncompressed, nothing is compared, but Plain still counts
	// as one of the blocks before the next in FindStream.
	Packed []byte
	Plain  []byte
}

// Match is an encoder, and how many blocks it writes.
type Match struct {
	Encoder Encoder
	Blocks  int
}

// Search finds what compressed some data. The zero value is ready to use.
//
// Its methods stop early if the context is done, but not while decompressing a block, and
// then return the context's error. They don't try preset dictionaries.
type Search struct {
	// Workers is the most goroutines at work. 0 is one for each processor.
	Workers int
}

// Find returns those of Encoders that write every one of the blocks, in that order, or
// ErrNotFound. Each block is one by itself.
//
// To have several is normal, above all with short or simple blocks. All of them are right
// for these blocks, and none need be what made them.
//
// Encoders with BuildOld and BuildGeneric did not clear their table between blocks, which
// can change some of them. FindStream is for that in lzop files, and Rank otherwise.
func (s Search) Find(ctx context.Context, blocks ...Pair) ([]Encoder, error) {
	return s.every(ctx, Encoders(), blocks)
}

// FindStream is Find for the blocks of one lzop file, all from the first on and in order.
// It tries StreamEncoders. Use Encoder.Stream to compress with those it returns.
//
// Those with Kept come last, so if any are found, look there for BuildOld and
// BuildGeneric: without Kept they are right for these blocks only.
func (s Search) FindStream(ctx context.Context, blocks ...Pair) ([]Encoder, error) {
	return s.every(ctx, StreamEncoders(), blocks)
}

// Rank returns those of Encoders that write any of the blocks, the ones that write most
// first, or ErrNotFound. Those with as many are in the order of Encoders. It takes longer
// than Find.
//
// It is for blocks of which some have no encoder, as those of Linux up to 3.8, whose table
// held what earlier blocks left, or which more than one encoder made.
func (s Search) Rank(ctx context.Context, blocks ...Pair) ([]Match, error) {
	list, err := s.count(ctx, Encoders(), blocks, false)
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(m Match) bool { return m.Blocks == 0 })
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	slices.SortStableFunc(list, func(a, b Match) int { return b.Blocks - a.Blocks })
	return list, nil
}

func (s Search) every(ctx context.Context, encoders []Encoder, blocks []Pair) (found []Encoder, err error) {
	list, err := s.count(ctx, encoders, blocks, true)
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		if m.Blocks >= 0 {
			found = append(found, m.Encoder)
		}
	}
	if len(found) == 0 {
		return nil, ErrNotFound
	}
	return found, nil
}

// count finds how many blocks each encoder writes. With every it is -1 for those that
// don't write all, and finds that out early.
func (s Search) count(ctx context.Context, encoders []Encoder, blocks []Pair, every bool) ([]Match, error) {
	// Decompressing is much faster, and mostly leaves one format.
	const formats = int(LZORLE) + 1
	fits := make([]bool, formats*len(blocks))
	parallel.Each(ctx, s.Workers, len(fits), func(i int) bool {
		b := blocks[i%len(blocks)]
		if b.Packed == nil {
			fits[i] = true
			return true
		}
		e := Encoder{Format: Format(i / len(blocks))}
		plain, err := e.Decompress(nil, b.Packed, len(b.Plain))
		fits[i] = err == nil && bytes.Equal(plain, b.Plain)
		return true
	})

	list := make([]Match, len(encoders))
	parallel.Each(ctx, s.Workers, len(encoders), func(i int) bool {
		e := encoders[i]
		list[i].Encoder = e
		fits := fits[int(e.Format)*len(blocks):][:len(blocks)]
		if every && slices.Contains(fits, false) {
			list[i].Blocks = -1
			return true
		}
		stream := e.Stream()
		var out []byte
		for j, b := range blocks {
			if !fits[j] || b.Packed == nil && !e.Kept {
				continue
			}
			var err error
			if out, err = stream.Compress(ctx, out[:0], b.Plain); err != nil {
				return false
			}
			switch {
			case b.Packed == nil:
			case bytes.Equal(out, b.Packed):
				list[i].Blocks++
			case every:
				list[i].Blocks = -1
				return true
			}
		}
		return true
	})
	return list, ctx.Err()
}
