// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"math"
	"testing"
)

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
