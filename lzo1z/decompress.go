// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1z

import "github.com/W-Floyd/go-lzo/internal/stream"

var (
	// ErrCorrupt means that the input is not LZO1Z: a distance reaches back
	// past the start of the output, a match repeats a distance before there is one,
	// or the end marker is not 17, 0, 0.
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
// returns the extended slice. It accepts the output of any LZO1Z compressor;
// FORMAT.md describes the format.
//
// Nothing in a stream tells LZO1Z from LZO1X or LZO1Y, which may decode
// without an error to something else, so the container must.
//
// With ErrTrailing the returned slice holds the complete output. With any other
// error it is dst as given. A negative limit gives ErrLimit. If input has
// several faults, which one is reported may change.
//
// Memory use follows the size of the data, so limit may be generous. The spare
// capacity of dst must not overlap src, and up to limit bytes of it may be
// overwritten, also beyond the output. Decompress is safe for concurrent use.
func Decompress(dst, src []byte, limit int) ([]byte, error) {
	return stream.Decompress1Z(dst, src, limit)
}

// DecompressDict is Decompress for what was compressed with a preset dictionary.
// Only its last 49151 bytes count; an empty one is as none.
//
// A wrong or missing dictionary may go unnoticed: ErrCorrupt only means that a
// distance reaches back past the start of the dictionary, a match repeats a
// distance before there is one, or the end marker is not 17, 0, 0. dict is only
// read, and the spare capacity of dst must not overlap it.
func DecompressDict(dst, src, dict []byte, limit int) ([]byte, error) {
	return stream.DecompressDict(dst, src, dict, limit, stream.LZO1Z)
}
