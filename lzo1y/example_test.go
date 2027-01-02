// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y_test

import (
	"bytes"
	"context"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzo1y"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed, err := lzo1y.Compress(context.Background(), nil, block, 8)
	if err != nil {
		panic(err)
	}
	plain, err := lzo1y.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}

func ExampleCompressDict() {
	dict := []byte("a header that all the blocks have")
	block := []byte("a header that all the blocks have, and more")
	packed, err := lzo1y.CompressDict(context.Background(), nil, block, dict, 8)
	if err != nil {
		panic(err)
	}
	plain, err := lzo1y.DecompressDict(nil, packed, dict, 4096)
	without, err2 := lzo1y.Compress(context.Background(), nil, block, 8)
	fmt.Println(len(packed) < len(without), err2)
	fmt.Printf("%s %v\n", plain, err)
	// Output:
	// true <nil>
	// a header that all the blocks have, and more <nil>
}
