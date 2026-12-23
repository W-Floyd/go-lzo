// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package stream is what LZO1X and LZO-RLE have in common: the decoder, and the
// kernel's compressor and its encoding.
package stream

import (
	"encoding/binary"
	"errors"
	"slices"
)

// The packages for each format export these as their own.
var (
	ErrCorrupt   = errors.New("lzo: corrupt input")
	ErrTruncated = errors.New("lzo: truncated input")
	ErrLimit     = errors.New("lzo: output exceeds the limit")
	ErrTrailing  = errors.New("lzo: bytes after the end marker")
)

// Decompress is lzo1x.Decompress, whose contract it follows. With rle set it
// takes LZO-RLE's zero runs too; src then starts after the header.
func Decompress(dst, src []byte, limit int, rle bool) ([]byte, error) {
	return decompress(dst, src, limit, rle, fastest)
}

// How decompress decodes far from the ends of its buffers, for tests to compare.
const (
	exact   = iota // as at the ends
	fastest        // decodeFast
)

func decompress(dst, src []byte, limit int, rle bool, speed int) ([]byte, error) {
	if limit < 0 {
		return dst, ErrLimit
	}
	// The cap keeps the product within 32 bits; append grows larger outputs.
	out := slices.Grow(dst, min(limit, 4*min(len(src), 1<<24)))
	left := limit
	i := 0
	run := 0 // literals to copy, and then R of lzo1x/FORMAT.md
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
		out = append(out, src[i:i+run]...)
		left -= run
		i += run
		if room := min(left, cap(out)-len(out)); speed > exact && room >= fastOut && len(src)-i >= fastIn {
			from := len(out)
			var n int
			n, i, run = decodeFast(out[:from+room], src, len(dst), from, i, run, rle)
			out = out[:n]
			left -= n - from
		}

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
				if rle && op >= 24 {
					if len(src)-i < 2 {
						return dst, ErrTruncated
					}
					if src[i] >= 252 && src[i+1] == 255 {
						if len(src)-i < 3 {
							return dst, ErrTruncated
						}
						length = 4 + op&7 + int(src[i+2])<<3
						if length > left {
							return dst, ErrLimit
						}
						out = appendZeros(out, length)
						left -= length
						run = int(src[i]) & 3
						i += 3
						continue
					}
				}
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
		out = appendMatch(out, dist, length)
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

// appendZeros is kept out of Decompress, whose other instructions it slows by
// some 3% when inlined.
//
//go:noinline
func appendZeros(out []byte, n int) []byte {
	out = slices.Grow(out, n)[:len(out)+n]
	clear(out[len(out)-n:])
	return out
}
