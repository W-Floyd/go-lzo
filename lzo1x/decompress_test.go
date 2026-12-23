// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

var errShort = errors.New("input ends early")

// decompress is strict: it also refuses what the encoder must never write,
// such as a distance beyond the window or bytes after the end marker.
func decompress(in []byte) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			err = errShort
		}
	}()
	next := func() int {
		b := in[0]
		in = in[1:]
		return int(b)
	}
	extended := func(plus int) int {
		x := 0
		for {
			b := next()
			if b != 0 {
				return x + b + plus
			}
			x += 255
		}
	}
	literals := func(r int) {
		out = append(out, in[:r]...)
		in = in[r:]
	}

	run := 0 // literals since the last match
	if in[0] > 17 {
		run = next() - 17
		literals(run)
	}
	for {
		op := next()
		if op < 16 && run == 0 {
			if run = op + 3; op == 0 {
				run = extended(18)
			}
			literals(run)
			continue
		}
		var length, dist, low int
		switch {
		case op < 16:
			length, dist = 2, 1+op>>2+next()<<2
			if run >= 4 {
				length, dist = 3, dist+2048
			}
			low = op
		case op >= 64:
			length, dist = op>>5+1, 1+op>>2&7+next()<<3
			low = op
		default:
			most, base := 31, 1
			if op < 32 {
				most, base = 7, 16384+op&8<<11
			}
			if length = op & most; length == 0 {
				length = extended(most)
			}
			length += 2
			low = next()
			dist = base + low>>2 + next()<<6
			if op < 32 && dist == 16384 {
				if op != 17 || low != 0 || len(in) != 0 {
					return nil, errors.New("bad end marker")
				}
				return out, nil
			}
		}
		if dist > len(out) || dist > maxDist || length > maxMatch {
			return nil, fmt.Errorf("match %d at distance %d after %d bytes", length, dist, len(out))
		}
		for range length {
			out = append(out, out[len(out)-dist])
		}
		run = low & 3
		literals(run)
	}
}

// examples are those of FORMAT.md, in its notation. An example with ErrLimit has
// the output it would need, and is given one byte less.
var examples = []lzotest.Example{
	{Name: "empty", In: "11 00 00"},
	{Name: "first byte 18", In: "12 61 | 11 00 00", Out: "a"},
	{Name: "first byte 20", In: "14 61 62 63 | 11 00 00", Out: "abc"},
	{Name: "first byte 21", In: "15 61 62 63 64 | 11 00 00", Out: "abcd"},
	{Name: "first byte 1, run", In: "01 61 62 63 64 | 11 00 00", Out: "abcd"},
	{Name: "first byte 0, run of 19", In: "00 01 61*19 | 11 00 00", Out: "a*19"},
	{Name: "run of 274, one zero byte in the number", In: "00 00 01 61*274 | 11 00 00", Out: "a*274"},
	{Name: "pair after a first run of 3, distance 3", In: "14 61 62 63 | 08 00 | 11 00 00", Out: "abc ab"},
	{Name: "near, length 3, distance 4", In: "15 61 62 63 64 | 4c 00 | 11 00 00", Out: "abcd abc"},
	{Name: "near, length 8, distance 4: overlap", In: "15 61 62 63 64 | ec 00 | 11 00 00", Out: "abcd abcdabcd"},
	{Name: "near, distance 9", In: "1a 61 62 63 64 65 66 67 68 69 | 40 01 | 11 00 00", Out: "abcdefghi abc"},
	{Name: "near with a tail of 2, then pair, distance 5", In: "15 61 62 63 64 | 4e 00 78 79 | 00 01 | 11 00 00", Out: "abcd abc xy ab"},
	{Name: "near with no tail, then run of 4", In: "15 61 62 63 64 | 4c 00 | 01 77 78 79 7a | 11 00 00", Out: "abcd abc wxyz"},
	{Name: "mid, length 4, distance 4, tail of 1", In: "15 61 62 63 64 | 22 0d 00 78 | 11 00 00", Out: "abcd abcd x"},
	{Name: "mid, length 33, distance 1", In: "12 61 | 3f 00 00 | 11 00 00", Out: "a a*33"},
	{Name: "mid, length 34, distance 1", In: "12 61 | 20 01 00 00 | 11 00 00", Out: "a a*34"},
	{Name: "mid, length 289, distance 1, tail of 1", In: "12 61 | 20 00 01 01 00 62 | 11 00 00", Out: "a a*289 b"},
	{Name: "triple, distance 2049", In: "15 61 62 63 64 | 20 00*7 df 00 00 | 01 77 78 79 7a | 00 00 | 11 00 00", Out: "abcd d*2041 wxyz abc"},
	{Name: "pair after a first run of 3, distance 1", In: "14 61 62 63 | 00 00 | 11 00 00", Out: "abc cc"},
	{Name: "far, length 3, distance 16385", In: "15 61 62 63 64 | 20 00*64 1c 00 00 | 11 04 00 | 11 00 00", Out: "abcd d*16381 abc"},
	{Name: "far, length 10, distance 16385, tail of 1", In: "15 61 62 63 64 | 20 00*64 1c 00 00 | 10 01 05 00 78 | 11 00 00", Out: "abcd d*16381 abcddddddd x"},
	{Name: "far, length 3, distance 32768, not an end marker", In: "15 61 62 63 64 | 20 00*128 5b 00 00 | 19 00 00 | 11 00 00", Out: "abcd d*32764 abc"},
	{Name: "far, length 3, distance 49151", In: "15 61 62 63 64 | 20 00*192 9a 00 00 | 19 fc ff | 11 00 00", Out: "abcd d*49147 abc"},
	{Name: "empty input", In: "", Err: ErrTruncated},
	{Name: "no end marker", In: "15 61 62 63 64", Err: ErrTruncated},
	{Name: "end marker cut short", In: "15 61 62 63 64 | 11 00", Err: ErrTruncated},
	{Name: "run cut short", In: "15 61 62 63", Err: ErrTruncated},
	{Name: "extended number cut short", In: "12 61 | 20 00 00 00", Err: ErrTruncated},
	{Name: "tail cut short", In: "15 61 62 63 64 | 4e 00 78", Err: ErrTruncated},
	{Name: "match as first instruction", In: "10 01 04 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "distance 5 after 4 bytes", In: "15 61 62 63 64 | 50 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "triple after 4 bytes", In: "15 61 62 63 64 | 00 00 | 11 00 00", Err: ErrCorrupt},
	{Name: "output limit 6, needs 7", In: "15 61 62 63 64 | 4c 00 | 11 00 00", Out: "abcd abc", Err: ErrLimit},
	{Name: "byte after the end marker", In: "12 61 | 11 00 00 | 00", Out: "a", Err: ErrTrailing},
	{Name: "LZO-RLE, empty", In: "11 01 11 00 00", Err: ErrCorrupt},
	{Name: "LZO-RLE, starting with a run of 19", In: "11 01 00 01 61*19 11 00 00", Err: ErrCorrupt},
	{Name: "end marker, other length", In: "12 61 | 12 00 00", Err: ErrCorrupt},
	{Name: "end marker, extended length", In: "12 61 | 10 01 00 00", Err: ErrCorrupt},
	{Name: "end marker, low bits of p set", In: "12 61 | 11 03 00", Err: ErrCorrupt},
}

func TestExamples(t *testing.T) { lzotest.Examples(t, Decompress, examples) }

func TestDecompressMemory(t *testing.T) {
	out, err := Decompress(nil, []byte{18, 'a', 17, 0, 0}, math.MaxInt)
	if err != nil || cap(out) > 64 {
		t.Errorf("capacity %d for 1 byte, error %v", cap(out), err)
	}
	// A run that claims more than the limit, and more than the input has.
	long := append(make([]byte, 1<<20), 1)
	if n := testing.AllocsPerRun(10, func() { _, err = Decompress(out[:0], long, 10) }); n > 1 || err != ErrLimit {
		t.Errorf("%v allocations, error %v", n, err)
	}
	src := lzotest.Words(lzotest.NewRNG(0), 4096)
	in := Compress(nil, src, 8)
	if n := testing.AllocsPerRun(100, func() { out, err = Decompress(out[:0], in, len(src)) }); n != 0 || err != nil {
		t.Errorf("%v allocations with room in dst, error %v", n, err)
	}
}

func FuzzDecompress(f *testing.F) {
	for _, e := range examples {
		f.Add(e.Input(f), 1000)
	}
	for _, in := range lzotest.Generate([]int{40, 700}, 0, 1) {
		f.Add(Compress(nil, in.Data, 8), len(in.Data))
	}
	f.Fuzz(func(t *testing.T, data []byte, limit int) {
		prefix := []byte("KEPT")
		out, err := Decompress(prefix, data, limit)
		if !bytes.HasPrefix(out, prefix) || len(out)-len(prefix) > max(limit, 0) {
			t.Fatalf("%d bytes with limit %d", len(out), limit)
		}
		if err != nil && err != ErrTrailing && len(out) != len(prefix) {
			t.Fatalf("output with error %v", err)
		}
		if want, err := decompress(data); err == nil {
			if got, err := Decompress(nil, data, len(want)); err != nil || !bytes.Equal(got, want) {
				t.Fatalf("differs from the strict decoder: %v", err)
			}
		}
		if len(data) > 0 {
			checkRoundTrip(t, lzotest.Input{Name: "fuzz", Data: data}, int(data[0])%9+1)
		}
	})
}

func BenchmarkDecompress(b *testing.B) {
	for _, set := range benchmarkSets(b) {
		for _, level := range []int{1, 8} {
			var packed [][]byte
			longest := 0
			for _, src := range set.all {
				packed = append(packed, Compress(nil, src, level))
				longest = max(longest, len(src))
			}
			b.Run(fmt.Sprintf("%s/%d", set.name, level), func(b *testing.B) {
				b.SetBytes(int64(set.size))
				b.ReportAllocs()
				var dst []byte
				for b.Loop() {
					for _, in := range packed {
						var err error
						if dst, err = Decompress(dst[:0], in, longest); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
}
