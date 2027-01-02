// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo999

import (
	"bytes"
	"context"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

// Results must not depend on what the finder did before.
func TestReuse(t *testing.T) {
	f := newFinder()
	for _, in := range lzotest.Quick(lzotest.Generate([]int{2, 300, 4096, 30000, 65534, 65535, 65536, 65537, 100000}, 50, 1)) {
		for _, level := range []int{1, 5, 8, 9} {
			if !bytes.Equal(parseWith(f, in.Data, level), parseWith(newFinder(), in.Data, level)) {
				t.Errorf("%s: level %d differs with a used finder", in.Name, level)
			}
		}
	}
}

func parseWith(f *finder, src []byte, level int) []byte {
	f.begin(context.Background(), src, nil)
	defer f.end()
	return parse[[LZO1Z]byte](nil, f, &levels[level])
}
