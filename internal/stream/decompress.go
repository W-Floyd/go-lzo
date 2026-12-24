// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package stream is what the formats have in common: the decoder, and the
// compressor of LZO1X-1 and the kernel and its encoding.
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

type Format int

const (
	LZO1X Format = iota
	LZORLE
	LZO1Y
	LZO1Z
)

// sized is a Format as a type parameter, the size of the array, so that the
// compiler makes a loop for each and settles there every question of which it is.
type sized interface {
	[LZO1X]byte | [LZORLE]byte | [LZO1Y]byte | [LZO1Z]byte
}

// dictionary is a parameter that takes no register in the loops without one.
type dictionary interface {
	none | [1][]byte
}

type none = [0][]byte

func bytesOf[D dictionary](dict D) []byte {
	if len(dict) == 0 {
		return nil
	}
	i := 0 // a constant would have to be in range for both
	return dict[i]
}

// tripleBase is the nearest distance of a triple.
func tripleBase(format Format) int {
	switch format {
	case LZO1Y:
		return 1025
	case LZO1Z:
		return 1793
	}
	return 2049
}

// Decompress1X is lzo1x.Decompress, and the others are those of their packages.
// They are not generic so that all instances are made here.
func Decompress1X(dst, src []byte, limit int) ([]byte, error) {
	return decompress[[LZO1X]byte](dst, src, limit, fastest, none{})
}

// DecompressRLE wants src without the header.
func DecompressRLE(dst, src []byte, limit int) ([]byte, error) {
	return decompress[[LZORLE]byte](dst, src, limit, fastest, none{})
}

func Decompress1Y(dst, src []byte, limit int) ([]byte, error) {
	return decompress[[LZO1Y]byte](dst, src, limit, fastest, none{})
}

func Decompress1Z(dst, src []byte, limit int) ([]byte, error) {
	return decompress[[LZO1Z]byte](dst, src, limit, fastest, none{})
}

// DecompressDict is lzo1x.DecompressDict for any format but LZORLE.
func DecompressDict(dst, src, dict []byte, limit int, format Format) ([]byte, error) {
	return decompressDict(dst, src, dict, limit, fastest, format)
}

func decompressDict(dst, src, dict []byte, limit, speed int, format Format) ([]byte, error) {
	d := [1][]byte{dict}
	switch format {
	case LZO1Y:
		return decompress[[LZO1Y]byte](dst, src, limit, speed, d)
	case LZO1Z:
		return decompress[[LZO1Z]byte](dst, src, limit, speed, d)
	}
	return decompress[[LZO1X]byte](dst, src, limit, speed, d)
}

// How decompress decodes far from the ends of its buffers, for tests to compare.
const (
	exact   = iota // as at the ends
	fastest        // decodeFast
)

func decompress[F sized, D dictionary](dst, src []byte, limit, speed int, dict D) ([]byte, error) {
	f := Format(len(*new(F)))
	if limit < 0 {
		return dst, ErrLimit
	}
	// The cap keeps the product within 32 bits; append grows larger outputs.
	out := slices.Grow(dst, min(limit, 4*min(len(src), 1<<24)))
	left := limit
	i := 0
	run := 0  // literals to copy, and then R of lzo1x/FORMAT.md
	last := 0 // the last distance, for LZO1Z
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
		out = append(reserve(out, run), src[i:i+run]...)
		left -= run
		i += run
		if room := min(left, cap(out)-len(out)); speed > exact && room >= fastOut && len(src)-i >= fastIn {
			from := len(out)
			var n int
			n, i, run, last = decodeFast[F, D](out[:from+room], src, len(dst), from, i, run, last, dict)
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
		if f == LZO1Z && op >= 64 && op&28 == 28 {
			if last == 0 {
				return dst, ErrCorrupt
			}
			length, dist, run = op>>5+1, last, op&3
		} else if op < 16 || op >= 64 {
			if i >= len(src) {
				return dst, ErrTruncated
			}
			h := int(src[i])
			i++
			tail := op & 3
			dist = 1 + op>>2&3 + h<<2
			if f == LZO1Z {
				tail = h & 3
				dist = 1 + op&31<<6 + h>>2
			}
			switch {
			case op >= 64:
				length = op>>5 + 1
				if f == LZO1Y {
					length = op>>4 - 1
				} else if f != LZO1Z {
					dist = 1 + op>>2&7 + h<<3
				}
			case run < 4:
				length = 2
			default:
				length = 3
				dist += tripleBase(f) - 1
			}
			run = tail
		} else {
			most, base := 31, 1
			if op < 32 {
				if f == LZORLE && op >= 24 {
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
			if f == LZO1Z {
				pq = int(binary.BigEndian.Uint16(src[i:]))
			}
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
		last = dist
		if dist > limit-left && (len(dict) == 0 || dist-(limit-left) > len(bytesOf(dict))) {
			return dst, ErrCorrupt
		}
		if length > left {
			return dst, ErrLimit
		}
		if len(dict) > 0 && dist > limit-left {
			from := bytesOf(dict)
			from = from[len(from)-(dist-(limit-left)):]
			k := min(length, len(from))
			out = append(out, from[:k]...)
			left -= k
			length -= k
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
	out = reserve(out, length)
	from := len(out) - dist
	for length > 0 {
		// If the match overlaps itself, each round doubles what can be copied.
		k := min(length, len(out)-from)
		out = append(out, out[from:from+k]...)
		length -= k
	}
	return out
}

// reserve makes room for n more bytes. It at least doubles the length, as append
// alone grows large slices by a quarter, which copies a highly compressed output
// several times.
func reserve(out []byte, n int) []byte {
	if cap(out)-len(out) >= n {
		return out
	}
	return slices.Grow(out, max(n, len(out)))
}

// appendZeros is kept out of Decompress, whose other instructions it slows by
// some 3% when inlined.
//
//go:noinline
func appendZeros(out []byte, n int) []byte {
	out = reserve(out, n)[:len(out)+n]
	clear(out[len(out)-n:])
	return out
}
