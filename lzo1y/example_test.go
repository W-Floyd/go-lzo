// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1y_test

import (
	"bytes"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzo1y"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed := lzo1y.Compress(nil, block, 8)
	plain, err := lzo1y.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}

func ExampleCompressDict() {
	dict := []byte("a header that all the blocks have")
	block := []byte("a header that all the blocks have, and more")
	packed := lzo1y.CompressDict(nil, block, dict, 8)
	plain, err := lzo1y.DecompressDict(nil, packed, dict, 4096)
	fmt.Println(len(packed) < len(lzo1y.Compress(nil, block, 8)))
	fmt.Printf("%s %v\n", plain, err)
	// Output:
	// true
	// a header that all the blocks have, and more <nil>
}
