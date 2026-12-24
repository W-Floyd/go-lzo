// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle_test

import (
	"bytes"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzorle"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed := lzorle.Compress(nil, block)
	plain, err := lzorle.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}
