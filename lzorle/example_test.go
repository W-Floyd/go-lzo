// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle_test

import (
	"bytes"
	"context"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzorle"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed, err := lzorle.Compress(context.Background(), nil, block)
	if err != nil {
		panic(err)
	}
	plain, err := lzorle.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}
