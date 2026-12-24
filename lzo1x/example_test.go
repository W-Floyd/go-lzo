// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x_test

import (
	"bytes"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzo1x"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed := lzo1x.Compress(nil, block, 8)
	plain, err := lzo1x.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}

func ExampleCompressDict() {
	dict := []byte("a header that all the blocks have")
	block := []byte("a header that all the blocks have, and more")
	packed := lzo1x.CompressDict(nil, block, dict, 8)
	plain, err := lzo1x.DecompressDict(nil, packed, dict, 4096)
	fmt.Println(len(packed) < len(lzo1x.Compress(nil, block, 8)))
	fmt.Printf("%s %v\n", plain, err)
	// Output:
	// true
	// a header that all the blocks have, and more <nil>
}

// The limit is the most that Decompress may write.
func ExampleDecompress_limit() {
	packed := lzo1x.Compress1(nil, make([]byte, 4096))
	_, err := lzo1x.Decompress(nil, packed, 4095)
	fmt.Println(err == lzo1x.ErrLimit)
	// Output: true
}

func ExampleOptimize() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed := lzo1x.Compress(nil, block, 9)
	faster, err := lzo1x.Optimize(nil, packed, len(block))
	fmt.Println(len(faster) == len(packed), err)
	// Output: true <nil>
}

// Blocks of one lzop file go through one encoder, in order.
func ExampleEncoder1Old() {
	var e lzo1x.Encoder1Old
	for _, block := range [][]byte{make([]byte, 4096), make([]byte, 100)} {
		plain, err := lzo1x.Decompress(nil, e.Compress(nil, block), len(block))
		fmt.Println(bytes.Equal(plain, block), err)
	}
	// Output:
	// true <nil>
	// true <nil>
}
