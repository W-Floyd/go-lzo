// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x_test

import (
	"bytes"
	"context"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzo1x"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed, err := lzo1x.Compress(context.Background(), nil, block, 8)
	if err != nil {
		panic(err)
	}
	plain, err := lzo1x.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}

func ExampleCompressDict() {
	dict := []byte("a header that all the blocks have")
	block := []byte("a header that all the blocks have, and more")
	packed, err := lzo1x.CompressDict(context.Background(), nil, block, dict, 8)
	if err != nil {
		panic(err)
	}
	plain, err := lzo1x.DecompressDict(nil, packed, dict, 4096)
	without, err2 := lzo1x.Compress(context.Background(), nil, block, 8)
	fmt.Println(len(packed) < len(without), err2)
	fmt.Printf("%s %v\n", plain, err)
	// Output:
	// true <nil>
	// a header that all the blocks have, and more <nil>
}

// The limit is the most that Decompress may write.
func ExampleDecompress_limit() {
	packed, err := lzo1x.Compress1(context.Background(), nil, make([]byte, 4096))
	if err != nil {
		panic(err)
	}
	_, err = lzo1x.Decompress(nil, packed, 4095)
	fmt.Println(err == lzo1x.ErrLimit)
	// Output: true
}

func ExampleOptimize() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed, err := lzo1x.Compress(context.Background(), nil, block, 9)
	if err != nil {
		panic(err)
	}
	faster, err := lzo1x.Optimize(context.Background(), nil, packed, len(block))
	fmt.Println(len(faster) == len(packed), err)
	// Output: true <nil>
}

// Blocks of one lzop file go through one encoder, in order.
func ExampleEncoder1Old() {
	var e lzo1x.Encoder1Old
	for _, block := range [][]byte{make([]byte, 4096), make([]byte, 100)} {
		packed, err := e.Compress(context.Background(), nil, block)
		if err != nil {
			panic(err)
		}
		plain, err := lzo1x.Decompress(nil, packed, len(block))
		fmt.Println(bytes.Equal(plain, block), err)
	}
	// Output:
	// true <nil>
	// true <nil>
}
