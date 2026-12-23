// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"bytes"
	"math"
	"math/rand/v2"
	"testing"
)

func TestStamps(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	for range 300 {
		src := make([]byte, 21+r.IntN(5000))
		for i := range src {
			src[i] = byte(r.IntN(1 + r.IntN(4)))
		}
		run := func(s *stamps[Table13], rle bool) []byte {
			w := Writer{Src: src}
			s.block(&w, 0, len(src), rle)
			return w.Finish()
		}
		for _, base := range []int{1, 5000, math.MaxUint16 - len(src), math.MaxUint16 - len(src) + 1} {
			for _, rle := range []bool{false, true} {
				s := &stamps[Table13]{base: base}
				for i := range s.table {
					s.table[i] = uint16(r.IntN(base))
				}
				if !bytes.Equal(run(s, rle), run(new(stamps[Table13]), rle)) {
					t.Fatalf("%d bytes, base %d: what earlier blocks left matters", len(src), base)
				}
			}
		}
	}
}
