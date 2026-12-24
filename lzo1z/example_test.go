// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1z_test

import (
	"bytes"
	"fmt"

	"github.com/W-Floyd/go-lzo/lzo1z"
)

func Example() {
	block := bytes.Repeat([]byte("abcd"), 1024)
	packed := lzo1z.Compress(nil, block, 8)
	plain, err := lzo1z.Decompress(nil, packed, len(block))
	fmt.Println(len(packed) < len(block), bytes.Equal(plain, block), err)
	// Output: true true <nil>
}

func ExampleCompressDict() {
	dict := []byte("a header that all the blocks have")
	block := []byte("a header that all the blocks have, and more")
	packed := lzo1z.CompressDict(nil, block, dict, 8)
	plain, err := lzo1z.DecompressDict(nil, packed, dict, 4096)
	fmt.Println(len(packed) < len(lzo1z.Compress(nil, block, 8)))
	fmt.Printf("%s %v\n", plain, err)
	// Output:
	// true
	// a header that all the blocks have, and more <nil>
}
