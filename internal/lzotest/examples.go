// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

// Example is a row of a FORMAT.md, in its notation. One with ErrLimit has the
// output it would need, and is given one byte less.
type Example struct {
	Name, In, Out string
	Err           error
	Dict          string // in the notation of Out
}

func (e Example) Input(t testing.TB) []byte {
	t.Helper()
	return expand(t, e.In, hex.DecodeString)
}

func (e Example) Output(t testing.TB) []byte {
	t.Helper()
	return expand(t, e.Out, text)
}

func (e Example) Dictionary(t testing.TB) []byte {
	t.Helper()
	return expand(t, e.Dict, text)
}

func text(s string) ([]byte, error) { return []byte(strings.ReplaceAll(s, "_", "\x00")), nil }

// expand reads the notation of FORMAT.md: x*3 stands for xxx, _ for a zero byte.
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

// Examples checks a decoder, which is to refuse any part of a good stream with
// ErrTruncated.
func Examples(t *testing.T, decompress decompress, examples []Example) {
	ExamplesDict(t, func(dst, src, _ []byte, limit int) ([]byte, error) { return decompress(dst, src, limit) }, examples)
}

// ExamplesDict does so with the examples' dictionaries.
func ExamplesDict(t *testing.T, decompress decompressDict, examples []Example) {
	for _, e := range examples {
		t.Run(e.Name, func(t *testing.T) {
			in := e.Input(t)
			dict := e.Dictionary(t)
			want := e.Output(t)
			check := func(in []byte, limit int, want []byte, wantErr error) {
				t.Helper()
				for _, dst := range [][]byte{nil, []byte("KEPT"), append(make([]byte, 0, 1<<17), "KEPT"...)} {
					out, err := decompress(dst, in, dict, limit)
					if !errors.Is(err, wantErr) {
						t.Fatalf("%d bytes, limit %d: error %v, want %v", len(in), limit, err, wantErr)
					}
					if !bytes.Equal(out, append(bytes.Clone(dst), want...)) {
						t.Fatalf("%d bytes, limit %d: wrong output of %d bytes", len(in), limit, len(out))
					}
					if !bytes.Equal(dict, e.Dictionary(t)) {
						t.Fatal("wrote to the dictionary")
					}
					if spare := dst[len(dst):cap(dst)]; limit >= 0 && limit < len(spare) && slices.Max(spare[limit:]) != 0 {
						t.Fatalf("%d bytes, limit %d: wrote beyond the limit", len(in), limit)
					}
				}
			}
			switch e.Err {
			case stream.ErrLimit:
				check(in, len(want)-1, nil, stream.ErrLimit)
				return
			case nil, stream.ErrTrailing:
			default:
				check(in, 1<<20, nil, e.Err)
				return
			}
			for _, limit := range []int{len(want), len(want) + 1, len(want) + 8, math.MaxInt} {
				check(in, limit, want, e.Err)
			}
			check(in, len(want)-1, nil, stream.ErrLimit)
			if e.Err == nil {
				check(append(bytes.Clone(in), 0), len(want), want, stream.ErrTrailing)
				for n := range in {
					check(in[:n], len(want), nil, stream.ErrTruncated)
				}
			}
		})
	}
}
