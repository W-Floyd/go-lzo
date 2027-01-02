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
	ctx := context.Background()
	packed, err := lzo1x.Compress(ctx, nil, block, 6)
	if err != nil {
		panic(err)
	}

	found, err := lzo.Search{}.Find(ctx, lzo.Pair{Packed: packed, Plain: block})
	if err != nil {
		panic(err)
	}
	fmt.Println(found)
	again, err := found[0].Compress(ctx, nil, block)
	fmt.Println(bytes.Equal(again, packed), err)
	// Output:
	// [LZO1X-999 level 6]
	// true <nil>
}
