// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"encoding/binary"
	"errors"
	"slices"
)

var (
	// ErrCorrupt means that the input is not LZO1X: a distance reaches back
	// past the start of the output, or the end marker is not 17, 0, 0.
	ErrCorrupt = errors.New("lzo1x: corrupt input")
	// ErrTruncated means that the input ends before the end marker does.
	ErrTruncated = errors.New("lzo1x: truncated input")
	// ErrLimit means that the output is larger than the limit.
	ErrLimit = errors.New("lzo1x: output exceeds the limit")
	// ErrTrailing means that a complete stream is followed by more bytes, which
	// may be a container's padding.
	ErrTrailing = errors.New("lzo1x: bytes after the end marker")
)

// Decompress appends the expansion of src, at most limit bytes, to dst and
// returns the extended slice. It accepts the output of any LZO1X compressor;
// FORMAT.md describes the format.
//
// With ErrTrailing the returned slice holds the complete output. With any other
// error it is dst as given. A negative limit gives ErrLimit. If input has
// several faults, which one is reported may change.
//
// Memory use follows the size of the data, so limit may be generous. The spare
// capacity of dst must not overlap src, and up to limit bytes of it may be
// overwritten, also beyond the output. Decompress is safe for concurrent use.
func Decompress(dst, src []byte, limit int) ([]byte, error) {
	if limit < 0 {
		return dst, ErrLimit
	}
	// The cap keeps the product within 32 bits; append grows larger outputs.
	out := slices.Grow(dst, min(limit, 4*min(len(src), 1<<24)))
	left := limit
	i := 0
	run := 0 // literals to copy, and then R of FORMAT.md
	if len(src) > 0 && src[0] > 17 {
		run = int(src[0]) - 17
		i = 1
	}
	for {
		if run > left {
			return dst, ErrLimit
		}
		if run >= len(src)-i { // an opcode must follow
			return dst, ErrTruncated
		}
		// Here and below, 8 bytes at once cost much less than a short copy.
		if run <= 8 && left >= 8 && len(src)-i >= 8 && cap(out)-len(out) >= 8 {
			n := len(out)
			binary.LittleEndian.PutUint64(out[n:n+8], binary.LittleEndian.Uint64(src[i:]))
			out = out[:n+run]
		} else {
			out = append(out, src[i:i+run]...)
		}
		left -= run
		i += run

		op := int(src[i])
		i++
		if op < 16 && run == 0 {
			run = op + 3
			if op == 0 {
				var err error
				if run, i, err = extended(src, i, 18, left); err != nil {
					return dst, err
				}
			}
			continue
		}

		var length, dist int
		if op < 16 || op >= 64 {
			if i >= len(src) {
				return dst, ErrTruncated
			}
			h := int(src[i])
			i++
			switch {
			case op >= 64:
				length, dist = op>>5+1, 1+op>>2&7+h<<3
			case run < 4:
				length, dist = 2, 1+op>>2+h<<2
			default:
				length, dist = 3, 2049+op>>2+h<<2
			}
			run = op & 3
		} else {
			most, base := 31, 1
			if op < 32 {
				most, base = 7, 16384+op&8<<11
			}
			length = op&most + 2
			if length == 2 {
				var err error
				if length, i, err = extended(src, i, most+2, left); err != nil {
					return dst, err
				}
			}
			if len(src)-i < 2 {
				return dst, ErrTruncated
			}
			pq := int(binary.LittleEndian.Uint16(src[i:]))
			i += 2
			dist = base + pq>>2
			if op < 32 && dist == 16384 {
				if op != 17 || pq != 0 {
					return dst, ErrCorrupt
				}
				if i < len(src) {
					return out, ErrTrailing
				}
				return out, nil
			}
			run = pq & 3
		}
		if dist > limit-left {
			return dst, ErrCorrupt
		}
		if length > left {
			return dst, ErrLimit
		}
		if length <= 8 && dist >= 8 && left >= 8 && cap(out)-len(out) >= 8 {
			n := len(out)
			b := out[n-dist : n+8]
			binary.LittleEndian.PutUint64(b[dist:], binary.LittleEndian.Uint64(b))
			out = out[:n+length]
		} else {
			out = appendMatch(out, dist, length)
		}
		left -= length
	}
}

// extended reads an extended number at src[i:] and returns it plus base, with
// the index after it. It gives up once the sum must exceed left, which also
// keeps it from overflowing.
func extended(src []byte, i, base, left int) (sum, next int, err error) {
	for ; i < len(src); i++ {
		v := int(src[i])
		if v != 0 {
			if v > left-base {
				return 0, 0, ErrLimit
			}
			return base + v, i + 1, nil
		}
		if left-base <= 255 {
			return 0, 0, ErrLimit
		}
		base += 255
	}
	return 0, 0, ErrTruncated
}

func appendMatch(out []byte, dist, length int) []byte {
	from := len(out) - dist
	for length > 0 {
		// If the match overlaps itself, each round doubles what can be copied.
		k := min(length, len(out)-from)
		out = append(out, out[from:from+k]...)
		length -= k
	}
	return out
}
