// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzorle

import (
	"errors"

	"github.com/W-Floyd/go-lzo/internal/stream"
)

var (
	// ErrHeader means that the input does not start with an LZO-RLE header. It
	// may be plain LZO1X.
	ErrHeader = errors.New("lzorle: no LZO-RLE header")
	// ErrVersion means that the header names a version other than 1.
	ErrVersion = errors.New("lzorle: unsupported version")
	// ErrCorrupt means that the input is not LZO-RLE: a distance reaches back
	// past the start of the output, or the end marker is not 17, 0, 0.
	ErrCorrupt = stream.ErrCorrupt
	// ErrTruncated means that the input ends before the end marker does.
	ErrTruncated = stream.ErrTruncated
	// ErrLimit means that the output is larger than the limit.
	ErrLimit = stream.ErrLimit
	// ErrTrailing means that a complete stream is followed by more bytes, which
	// may be a container's padding.
	ErrTrailing = stream.ErrTrailing
)

// Decompress appends the expansion of src, at most limit bytes, to dst and
// returns the extended slice. It accepts the output of any LZO-RLE compressor,
// but not plain LZO1X; FORMAT.md describes the format.
//
// With ErrTrailing the returned slice holds the complete output. With any other
// error it is dst as given. A negative limit gives ErrLimit, and input of less
// than 5 bytes, the shortest stream, ErrTruncated. If input has several faults,
// which one is reported may change.
//
// Memory use follows the size of the data, so limit may be generous. The spare
// capacity of dst must not overlap src, and up to limit bytes of it may be
// overwritten, also beyond the output. Decompress is safe for concurrent use.
func Decompress(dst, src []byte, limit int) ([]byte, error) {
	switch {
	case limit < 0:
		return dst, ErrLimit
	case len(src) < 5:
		return dst, ErrTruncated
	case src[0] != 17:
		return dst, ErrHeader
	case src[1] != 1:
		return dst, ErrVersion
	}
	return stream.Decompress(dst, src[2:], limit, true)
}
