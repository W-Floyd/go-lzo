// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package main

/*
#cgo pkg-config: lzo2
#cgo darwin CFLAGS: -I/opt/homebrew/include -I/usr/local/include
#include <stdlib.h>
#include <lzo/lzo1x.h>

static int setup(void) { return lzo_init(); }
static size_t work(void) { return LZO1X_999_MEM_COMPRESS; }

static int decompress(const unsigned char *in, size_t n, unsigned char *out, size_t *m) {
	lzo_uint l = *m;
	int r = lzo1x_decompress_safe(in, n, out, &l, NULL);
	*m = l;
	return r;
}

// variant is 11, 12 or 15, 0 for plain LZO1X-1, or less the level of 999.
static int compress(int variant, const unsigned char *in, size_t n, unsigned char *out, size_t *m, void *w) {
	lzo_uint l = 0;
	int r;
	switch (variant) {
	case 0: r = lzo1x_1_compress(in, n, out, &l, w); break;
	case 11: r = lzo1x_1_11_compress(in, n, out, &l, w); break;
	case 12: r = lzo1x_1_12_compress(in, n, out, &l, w); break;
	case 15: r = lzo1x_1_15_compress(in, n, out, &l, w); break;
	default: r = lzo1x_999_compress_level(in, n, out, &l, w, NULL, 0, NULL, -variant);
	}
	*m = l;
	return r;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

var work = C.malloc(C.work())

func init() {
	if C.setup() != 0 {
		panic("lzo_init failed")
	}
}

func ptr(b []byte) *C.uchar { return (*C.uchar)(unsafe.Pointer(unsafe.SliceData(b))) }

func liblzo2(variant int) func(dst, src []byte) []byte {
	return func(dst, src []byte) []byte {
		if len(src) == 0 {
			src = make([]byte, 0, 1)
		}
		var n C.size_t
		if r := C.compress(C.int(variant), ptr(src), C.size_t(len(src)), ptr(dst), &n, work); r != 0 {
			panic(fmt.Sprintf("liblzo2 compress: %d", r))
		}
		return dst[:n]
	}
}

func liblzo2Decompress(dst, src []byte) ([]byte, error) {
	if len(src) == 0 {
		src = make([]byte, 0, 1)
	}
	n := C.size_t(len(dst))
	if r := C.decompress(ptr(src), C.size_t(len(src)), ptr(dst), &n); r != 0 {
		return nil, fmt.Errorf("liblzo2: error %d", r)
	}
	return dst[:n], nil
}
