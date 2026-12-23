// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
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
var examples = []struct {
	name, in, out string
	err           error
}{
	{"empty", "11 00 00", "", nil},
	{"first byte 18", "12 61 | 11 00 00", "a", nil},
	{"first byte 20", "14 61 62 63 | 11 00 00", "abc", nil},
	{"first byte 21", "15 61 62 63 64 | 11 00 00", "abcd", nil},
	{"first byte 1, run", "01 61 62 63 64 | 11 00 00", "abcd", nil},
	{"first byte 0, run of 19", "00 01 61*19 | 11 00 00", "a*19", nil},
	{"run of 274, one zero byte in the number", "00 00 01 61*274 | 11 00 00", "a*274", nil},
	{"pair after a first run of 3, distance 3", "14 61 62 63 | 08 00 | 11 00 00", "abc ab", nil},
	{"near, length 3, distance 4", "15 61 62 63 64 | 4c 00 | 11 00 00", "abcd abc", nil},
	{"near, length 8, distance 4: overlap", "15 61 62 63 64 | ec 00 | 11 00 00", "abcd abcdabcd", nil},
	{"near, distance 9", "1a 61 62 63 64 65 66 67 68 69 | 40 01 | 11 00 00", "abcdefghi abc", nil},
	{"near with a tail of 2, then pair, distance 5", "15 61 62 63 64 | 4e 00 78 79 | 00 01 | 11 00 00", "abcd abc xy ab", nil},
	{"near with no tail, then run of 4", "15 61 62 63 64 | 4c 00 | 01 77 78 79 7a | 11 00 00", "abcd abc wxyz", nil},
	{"mid, length 4, distance 4, tail of 1", "15 61 62 63 64 | 22 0d 00 78 | 11 00 00", "abcd abcd x", nil},
	{"mid, length 33, distance 1", "12 61 | 3f 00 00 | 11 00 00", "a a*33", nil},
	{"mid, length 34, distance 1", "12 61 | 20 01 00 00 | 11 00 00", "a a*34", nil},
	{"mid, length 289, distance 1, tail of 1", "12 61 | 20 00 01 01 00 62 | 11 00 00", "a a*289 b", nil},
	{"triple, distance 2049", "15 61 62 63 64 | 20 00*7 df 00 00 | 01 77 78 79 7a | 00 00 | 11 00 00", "abcd d*2041 wxyz abc", nil},
	{"pair after a first run of 3, distance 1", "14 61 62 63 | 00 00 | 11 00 00", "abc cc", nil},
	{"far, length 3, distance 16385", "15 61 62 63 64 | 20 00*64 1c 00 00 | 11 04 00 | 11 00 00", "abcd d*16381 abc", nil},
	{"far, length 10, distance 16385, tail of 1", "15 61 62 63 64 | 20 00*64 1c 00 00 | 10 01 05 00 78 | 11 00 00", "abcd d*16381 abcddddddd x", nil},
	{"far, length 3, distance 32768, not an end marker", "15 61 62 63 64 | 20 00*128 5b 00 00 | 19 00 00 | 11 00 00", "abcd d*32764 abc", nil},
	{"far, length 3, distance 49151", "15 61 62 63 64 | 20 00*192 9a 00 00 | 19 fc ff | 11 00 00", "abcd d*49147 abc", nil},
	{"empty input", "", "", ErrTruncated},
	{"no end marker", "15 61 62 63 64", "", ErrTruncated},
	{"end marker cut short", "15 61 62 63 64 | 11 00", "", ErrTruncated},
	{"run cut short", "15 61 62 63", "", ErrTruncated},
	{"extended number cut short", "12 61 | 20 00 00 00", "", ErrTruncated},
	{"tail cut short", "15 61 62 63 64 | 4e 00 78", "", ErrTruncated},
	{"match as first instruction", "10 01 04 00 | 11 00 00", "", ErrCorrupt},
	{"distance 5 after 4 bytes", "15 61 62 63 64 | 50 00 | 11 00 00", "", ErrCorrupt},
	{"triple after 4 bytes", "15 61 62 63 64 | 00 00 | 11 00 00", "", ErrCorrupt},
	{"output limit 6, needs 7", "15 61 62 63 64 | 4c 00 | 11 00 00", "abcd abc", ErrLimit},
	{"byte after the end marker", "12 61 | 11 00 00 | 00", "a", ErrTrailing},
	{"LZO-RLE, empty", "11 01 11 00 00", "", ErrCorrupt},
	{"LZO-RLE, starting with a run of 19", "11 01 00 01 61*19 11 00 00", "", ErrCorrupt},
	{"end marker, other length", "12 61 | 12 00 00", "", ErrCorrupt},
	{"end marker, extended length", "12 61 | 10 01 00 00", "", ErrCorrupt},
	{"end marker, low bits of p set", "12 61 | 11 03 00", "", ErrCorrupt},
}

// expand reads the notation of FORMAT.md: x*3 stands for xxx.
func expand(t testing.TB, s string, decode func(string) ([]byte, error)) (b []byte) {
	t.Helper()
	for _, f := range strings.Fields(strings.ReplaceAll(s, "|", " ")) {
		unit, times, repeated := strings.Cut(f, "*")
		n := 1
		var err error
		if repeated {
			if n, err = strconv.Atoi(times); err != nil {
				t.Fatal(err)
			}
		}
		one, err := decode(unit)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, bytes.Repeat(one, n)...)
	}
	return b
}

func TestExamples(t *testing.T) {
	for _, e := range examples {
		t.Run(e.name, func(t *testing.T) {
			in := expand(t, e.in, hex.DecodeString)
			want := expand(t, e.out, func(s string) ([]byte, error) { return []byte(s), nil })
			check := func(in []byte, limit int, want []byte, wantErr error) {
				t.Helper()
				for _, dst := range [][]byte{nil, []byte("KEPT"), append(make([]byte, 0, 1<<17), "KEPT"...)} {
					out, err := Decompress(dst, in, limit)
					if !errors.Is(err, wantErr) {
						t.Fatalf("%d bytes, limit %d: error %v, want %v", len(in), limit, err, wantErr)
					}
					if !bytes.Equal(out, append(bytes.Clone(dst), want...)) {
						t.Fatalf("%d bytes, limit %d: wrong output of %d bytes", len(in), limit, len(out))
					}
					if spare := dst[len(dst):cap(dst)]; limit >= 0 && limit < len(spare) && slices.Max(spare[limit:]) != 0 {
						t.Fatalf("%d bytes, limit %d: wrote beyond the limit", len(in), limit)
					}
				}
			}
			switch e.err {
			case ErrLimit:
				check(in, len(want)-1, nil, ErrLimit)
				return
			case ErrCorrupt, ErrTruncated:
				check(in, 1<<20, nil, e.err)
				return
			}
			for _, limit := range []int{len(want), len(want) + 1, len(want) + 8, math.MaxInt} {
				check(in, limit, want, e.err)
			}
			check(in, len(want)-1, nil, ErrLimit)
			if e.err == nil {
				check(append(bytes.Clone(in), 0), len(want), want, ErrTrailing)
				for n := range in {
					check(in[:n], len(want), nil, ErrTruncated)
				}
			}
		})
	}
}

// The sums are those that would pass the largest int where it has 32 bits.
func TestExtendedOverflow(t *testing.T) {
	for _, in := range [][]byte{{255}, {0, 1}, {0, 0, 0, 0}} {
		if _, _, err := extended(in, 0, math.MaxInt-200, math.MaxInt); err != ErrLimit {
			t.Errorf("%v: error %v", in, err)
		}
	}
	if sum, next, err := extended([]byte{0, 45}, 0, math.MaxInt-300, math.MaxInt); sum != math.MaxInt || next != 2 || err != nil {
		t.Errorf("largest sum: %d, %d, %v", sum, next, err)
	}
}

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
	src := words(newRNG(0), 4096)
	in := Compress(nil, src, 8)
	if n := testing.AllocsPerRun(100, func() { out, err = Decompress(out[:0], in, len(src)) }); n != 0 || err != nil {
		t.Errorf("%v allocations with room in dst, error %v", n, err)
	}
}

func FuzzDecompress(f *testing.F) {
	for _, e := range examples {
		f.Add(expand(f, e.in, hex.DecodeString), 1000)
	}
	for _, in := range generate([]int{40, 700}, 0, 1) {
		f.Add(Compress(nil, in.data, 8), len(in.data))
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
			checkRoundTrip(t, input{"fuzz", data}, int(data[0])%9+1)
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
