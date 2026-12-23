// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle

import (
	"bytes"
	"math"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
	"github.com/W-Floyd/go-lzo/lzo1x"
)

// far is a start of 49151 bytes: abcd and then the last letter repeated.
const far = "11 01 | 15 61 62 63 64 | 20 00*192 9a 00 00 | "

// examples are those of FORMAT.md, and a few more at the end.
var examples = []lzotest.Example{
	{Name: "empty", In: "11 01 | 11 00 00"},
	{Name: "one literal", In: "11 01 | 12 61 | 11 00 00", Out: "a"},
	{Name: "ordinary run first", In: "11 01 | 02 61*5 | 11 00 00", Out: "a*5"},
	{Name: "extended run first", In: "11 01 | 00 01 61*19 | 11 00 00", Out: "a*19"},
	{Name: "24 as byte 2: 7 literals, not a zero run", In: "11 01 | 18 61 62 63 64 65 66 67 | 11 00 00", Out: "abcdefg"},
	{Name: "zero run of 4", In: "11 01 | 15 61 62 63 64 | 18 fc ff 00 | 11 00 00", Out: "abcd _*4"},
	{Name: "zero run of 11", In: "11 01 | 15 61 62 63 64 | 1f fc ff 00 | 11 00 00", Out: "abcd _*11"},
	{Name: "zero run of 12", In: "11 01 | 15 61 62 63 64 | 18 fc ff 01 | 11 00 00", Out: "abcd _*12"},
	{Name: "zero run of 2051", In: "11 01 | 15 61 62 63 64 | 1f fc ff ff | 11 00 00", Out: "abcd _*2051"},
	{Name: "after a run of 1", In: "11 01 | 12 61 | 18 fc ff 00 | 11 00 00", Out: "a _*4"},
	{Name: "two in a row", In: "11 01 | 12 61 | 1f fc ff ff | 19 fc ff 00 | 11 00 00", Out: "a _*2056"},
	{Name: "tail of 2, then pair, distance 3", In: "11 01 | 12 61 | 1a fe ff 02 78 79 | 08 00 | 11 00 00", Out: "a _*22 xy _x"},
	{Name: "no tail, then run of 4", In: "11 01 | 12 61 | 18 fc ff 00 | 01 77 78 79 7a | 11 00 00", Out: "a _*4 wxyz"},
	{Name: "near match into a zero run, distance 5", In: "11 01 | 15 61 62 63 64 | 18 fd ff 00 78 | 50 00 | 11 00 00", Out: "abcd _*4 x _*3"},
	{Name: "far, length 3, distance 49150", In: far + "19 f8 ff | 11 00 00", Out: "abcd d*49147 bcd"},
	{Name: "far, length 10, distance 49151", In: far + "18 01 fc ff | 11 00 00", Out: "abcd d*49147 abcddddddd"},
	{Name: "far, length 260, distance 49151, tail of 3", In: far + "18 fb ff ff 78 79 7a | 11 00 00", Out: "abcd d*49147 abcd d*256 xyz"},
	{Name: "far, length 261, distance 49151, tail of 2", In: far + "18 fc fe ff 78 79 | 11 00 00", Out: "abcd d*49147 abcd d*257 xy"},
	{Name: "far, length 265, distance 49151, tail of 3", In: far + "18 00 01 ff ff 78 79 7a | 11 00 00", Out: "abcd d*49147 abcd d*261 xyz"},
	{Name: "empty input", In: "", Err: ErrTruncated},
	{Name: "header only", In: "11 01", Err: ErrTruncated},
	{Name: "3 bytes", In: "11 01 00", Err: ErrTruncated},
	{Name: "empty plain stream", In: "11 00 00", Err: ErrTruncated},
	{Name: "no header", In: "12 61 | 11 00 00", Err: ErrHeader},
	{Name: "version 0", In: "11 00 | 12 61 | 11 00 00", Err: ErrVersion},
	{Name: "version 2", In: "11 02 | 12 61 | 18 fc ff 00 | 11 00 00", Err: ErrVersion},
	{Name: "zero run in version 0", In: "11 00 | 12 61 | 18 fc ff 00 | 11 00 00", Err: ErrVersion},
	{Name: "zero run with no header", In: "12 61 | 18 fc ff 00 | 11 00 00", Err: ErrHeader},
	{Name: "second header", In: "11 01 | 11 01 | 11 00 00", Err: ErrCorrupt},
	{Name: "no end marker", In: "11 01 | 12 61 | 18 fc ff 00", Err: ErrTruncated},
	{Name: "zero run cut before v", In: "11 01 | 12 61 | 18 fc", Err: ErrTruncated},
	{Name: "zero run cut before X", In: "11 01 | 12 61 | 18 fc ff", Err: ErrTruncated},
	{Name: "zero run's tail cut short", In: "11 01 | 12 61 | 18 fe ff 00 78", Err: ErrTruncated},
	{Name: "output limit 4, needs 5", In: "11 01 | 12 61 | 18 fc ff 00 | 11 00 00", Out: "a _*4", Err: ErrLimit},
	{Name: "output limit 5, needs 6 with the tail", In: "11 01 | 12 61 | 18 fd ff 00 78 | 11 00 00", Out: "a _*4 x", Err: ErrLimit},
	{Name: "almost a zero run: u too small", In: "11 01 | 12 61 | 19 fb ff | 11 00 00", Err: ErrCorrupt},
	{Name: "almost a zero run: v too small", In: "11 01 | 12 61 | 19 fc fe | 11 00 00", Err: ErrCorrupt},
	{Name: "plain far match, length 3, distance 49151, taken for a zero run", In: far + "19 fc ff | 11 00 00", Err: ErrTruncated},
	{Name: "byte after the end marker", In: "11 01 | 12 61 | 11 00 00 | 00", Out: "a", Err: ErrTrailing},
	{Name: "end marker, low bits of p set", In: "11 01 | 12 61 | 11 03 00", Err: ErrCorrupt},
	{Name: "end marker, other length", In: "11 01 | 12 61 | 12 00 00", Err: ErrCorrupt},
	{Name: "end marker, extended length", In: "11 01 | 12 61 | 10 01 00 00", Err: ErrCorrupt},

	{Name: "zero run cut before u", In: "11 01 | 12 61 | 18", Err: ErrTruncated},
	{Name: "zero run after a tail", In: "11 01 | 12 61 | 18 ff ff 00 78 79 7a | 18 fd ff 00 77 | 11 00 00", Out: "a _*4 xyz _*4 w"},
	{Name: "far, length 3, distance 32768, not an end marker", In: far + "19 00 00 | 11 00 00", Out: "abcd d*49150"},
	{Name: "far, length 10, distance 16385", In: far + "10 01 04 00 | 11 00 00", Out: "abcd d*49157"},
}

func TestExamples(t *testing.T) { lzotest.Examples(t, Decompress, examples) }

func TestErrorsShared(t *testing.T) {
	for _, pair := range [][2]error{
		{ErrCorrupt, lzo1x.ErrCorrupt},
		{ErrTruncated, lzo1x.ErrTruncated},
		{ErrLimit, lzo1x.ErrLimit},
		{ErrTrailing, lzo1x.ErrTrailing},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%v is not %v", pair[0], pair[1])
		}
	}
}

func TestDecompressMemory(t *testing.T) {
	out, err := Decompress(nil, []byte{17, 1, 18, 'a', 17, 0, 0}, math.MaxInt)
	if err != nil || cap(out) > 64 {
		t.Errorf("capacity %d for 1 byte, error %v", cap(out), err)
	}
	for _, src := range [][]byte{lzotest.Pages()[0], make([]byte, 4096)} {
		in := Compress(nil, src)
		out = make([]byte, 0, len(src))
		if n := testing.AllocsPerRun(100, func() { out, err = Decompress(out[:0], in, len(src)) }); n != 0 || err != nil {
			t.Errorf("%v allocations with room in dst, error %v", n, err)
		}
	}
}

func FuzzDecompress(f *testing.F) {
	for _, e := range examples {
		f.Add(e.Input(f), 1000)
	}
	for _, in := range lzotest.GenerateZeros([]int{40, 700}, 0, 1) {
		f.Add(Compress(nil, in.Data), len(in.Data))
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
		if want, ok := reference(data, 1<<20); ok {
			if got, err := Decompress(nil, data, len(want)); err != nil || !bytes.Equal(got, want) {
				t.Fatalf("differs from the reference: %v", err)
			}
		} else if _, err := Decompress(nil, data, 1<<20); err == nil {
			t.Fatal("accepted what the reference refuses")
		}
	})
}

// reference is FORMAT.md in the plainest form, and says only whether the whole
// of in is one good stream of at most limit bytes.
func reference(in []byte, limit int) (out []byte, ok bool) {
	i := 0
	next := func() int {
		i++
		if i > len(in) {
			return 0
		}
		return int(in[i-1])
	}
	number := func(n, most, base int) int { // a length whose opcode has the bits n
		if n > 0 {
			return n + 2
		}
		for base += most; i < len(in); base += 255 {
			if v := next(); v > 0 {
				return base + v
			}
		}
		return base
	}
	if len(in) < 5 || next() != 17 || next() != 1 {
		return nil, false
	}
	run := 0
	if in[2] > 17 {
		run = next() - 17
	}
	for {
		if i+run > len(in) || len(out)+run > limit {
			return nil, false
		}
		out = append(out, in[i:i+run]...)
		i += run
		op := next()
		if i > len(in) {
			return nil, false
		}
		if op < 16 && run == 0 {
			if run = op + 3; op == 0 {
				run = number(0, 18, 0)
			}
			continue
		}
		if op>>3 == 3 && i+1 < len(in) && in[i] >= 252 && in[i+1] == 255 {
			run = next() & 3
			next()
			out = append(out, make([]byte, 4+op&7+8*next())...)
			continue
		}
		var length, dist int
		switch {
		case op >= 64:
			length, dist = op/32+1, 1+op/4%8+8*next()
		case op >= 32:
			length = number(op&31, 31, 2)
			run = next()
			dist = 1 + run/4 + 64*next()
		case op >= 16:
			length = number(op&7, 7, 2)
			run = next()
			dist = 16384 + op&8*2048 + run/4 + 64*next()
			if dist == 16384 {
				return out, op == 17 && run == 0 && i == len(in)
			}
		case run >= 4:
			length, dist = 3, 2049+op/4+4*next()
		default:
			length, dist = 2, 1+op/4+4*next()
		}
		if op < 16 || op >= 64 {
			run = op
		}
		run &= 3
		if dist > len(out) || len(out)+length > limit {
			return nil, false
		}
		for range length {
			out = append(out, out[len(out)-dist])
		}
	}
}

func BenchmarkDecompress(b *testing.B) {
	for _, set := range lzotest.BenchmarkSets() {
		var packed [][]byte
		longest := 0
		for _, src := range set.All {
			packed = append(packed, Compress(nil, src))
			longest = max(longest, len(src))
		}
		b.Run(set.Name, func(b *testing.B) {
			b.SetBytes(int64(set.Size()))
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
