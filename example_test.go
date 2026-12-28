// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo_test

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	"github.com/W-Floyd/go-lzo"
	"github.com/W-Floyd/go-lzo/lzo1x"
)

func ExampleSearch_Find() {
	var block []byte
	for i := range 20000 {
		block = strconv.AppendInt(block, int64(i*i), 7)
	}
	packed := lzo1x.Compress(nil, block, 6)

	found, err := lzo.Search{}.Find(context.Background(), lzo.Pair{Packed: packed, Plain: block})
	if err != nil {
		panic(err)
	}
	fmt.Println(found)
	fmt.Println(bytes.Equal(found[0].Compress(nil, block), packed))
	// Output:
	// [LZO1X-999 level 6]
	// true
}
