// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package main

/*
#cgo pkg-config: lzo2
#cgo darwin CFLAGS: -I/opt/homebrew/include -I/usr/local/include
#include <stdlib.h>
#include <lzo/lzo1x.h>
#include <lzo/lzo1y.h>
#include <lzo/lzo1z.h>

static int setup(void) { return lzo_init(); }

static size_t work(void) {
	size_t all[] = {LZO1X_1_MEM_COMPRESS, LZO1X_999_MEM_COMPRESS, LZO1Y_MEM_COMPRESS, LZO1Y_999_MEM_COMPRESS, LZO1Z_999_MEM_COMPRESS};
	size_t most = 0;
	for (size_t i = 0; i < sizeof all / sizeof *all; i++)
		if (all[i] > most) most = all[i];
	return most;
}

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

// other is for LZO1Y and LZO1Z, with the level of 999 or 0 for LZO1Y-1.
static int other(char format, int level, const unsigned char *in, size_t n, unsigned char *out, size_t *m, void *w) {
	lzo_uint l = 0;
	int r;
	if (format == 'z')
		r = lzo1z_999_compress_level(in, n, out, &l, w, NULL, 0, NULL, level);
	else if (level == 0)
		r = lzo1y_1_compress(in, n, out, &l, w);
	else
		r = lzo1y_999_compress_level(in, n, out, &l, w, NULL, 0, NULL, level);
	*m = l;
	return r;
}

static int decompress_other(char format, const unsigned char *in, size_t n, unsigned char *out, size_t *m) {
	lzo_uint l = *m;
	int r = format == 'z' ? lzo1z_decompress_safe(in, n, out, &l, NULL) : lzo1y_decompress_safe(in, n, out, &l, NULL);
	*m = l;
	return r;
}

static int compress_dict(char format, int level, const unsigned char *in, size_t n, unsigned char *out, size_t *m, void *w, const unsigned char *dict, size_t d) {
	lzo_uint l = 0;
	int r;
	switch (format) {
	case 'x': r = lzo1x_999_compress_level(in, n, out, &l, w, dict, d, NULL, level); break;
	case 'y': r = lzo1y_999_compress_level(in, n, out, &l, w, dict, d, NULL, level); break;
	default: r = lzo1z_999_compress_level(in, n, out, &l, w, dict, d, NULL, level);
	}
	*m = l;
	return r;
}

static int decompress_dict(char format, const unsigned char *in, size_t n, unsigned char *out, size_t *m, const unsigned char *dict, size_t d) {
	lzo_uint l = *m;
	int r;
	switch (format) {
	case 'x': r = lzo1x_decompress_dict_safe(in, n, out, &l, NULL, dict, d); break;
	case 'y': r = lzo1y_decompress_dict_safe(in, n, out, &l, NULL, dict, d); break;
	default: r = lzo1z_decompress_dict_safe(in, n, out, &l, NULL, dict, d);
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

func liblzo2Other(format byte, level int) func(dst, src []byte) []byte {
	return func(dst, src []byte) []byte {
		if len(src) == 0 {
			src = make([]byte, 0, 1)
		}
		var n C.size_t
		if r := C.other(C.char(format), C.int(level), ptr(src), C.size_t(len(src)), ptr(dst), &n, work); r != 0 {
			panic(fmt.Sprintf("liblzo2 compress: %d", r))
		}
		return dst[:n]
	}
}

func liblzo2DecompressOther(format byte) func(dst, src []byte) ([]byte, error) {
	return func(dst, src []byte) ([]byte, error) {
		n := C.size_t(len(dst))
		if r := C.decompress_other(C.char(format), ptr(src), C.size_t(len(src)), ptr(dst), &n); r != 0 {
			return nil, fmt.Errorf("liblzo2: error %d", r)
		}
		return dst[:n], nil
	}
}

func liblzo2Dict(format byte, level int, dict []byte) func(dst, src []byte) []byte {
	return func(dst, src []byte) []byte {
		if len(src) == 0 {
			src = make([]byte, 0, 1)
		}
		var n C.size_t
		if r := C.compress_dict(C.char(format), C.int(level), ptr(src), C.size_t(len(src)), ptr(dst), &n, work, ptr(dict), C.size_t(len(dict))); r != 0 {
			panic(fmt.Sprintf("liblzo2 compress: %d", r))
		}
		return dst[:n]
	}
}

func liblzo2DecompressDict(format byte, dict []byte) func(dst, src []byte) ([]byte, error) {
	return func(dst, src []byte) ([]byte, error) {
		n := C.size_t(len(dst))
		if r := C.decompress_dict(C.char(format), ptr(src), C.size_t(len(src)), ptr(dst), &n, ptr(dict), C.size_t(len(dict))); r != 0 {
			return nil, fmt.Errorf("liblzo2: error %d", r)
		}
		return dst[:n], nil
	}
}
