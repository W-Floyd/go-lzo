// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import "context"

// optimizeStride is how much output is between two looks at the context.
const optimizeStride = 64 << 10

// Optimize appends src as LZO1X's or LZO1Y's optimizer rewrites it. plain must be
// what src decodes to without an error: src is not checked again. If ctx is done, it
// returns dst as given and the context's error.
func Optimize(ctx context.Context, dst, src, plain []byte, format Format) ([]byte, error) {
	out := append(dst, src...)
	b := out[len(dst):]
	// The run or tail before b[i] is of run literals and ends at plain[n]. One
	// of these is set, or neither for a run of the first byte, which stays:
	head := -1  // where the run's opcode is
	count := -1 // where the tail's length is
	i, n, run := 0, 0, 0
	look := 0 // the n from which on to look at ctx
	if b[0] > 17 {
		run = int(b[0]) - 17
		i, n = 1+run, run
	}
	for {
		if n >= look {
			if err := ctx.Err(); err != nil {
				return dst, err
			}
			look = n + optimizeStride
		}
		op := int(b[i])
		if op < 16 && run == 0 {
			head, count = i, -1
			i++
			run = op + 3
			if op == 0 {
				run, i = extendedValid(b, i, 18)
			}
			i += run
			n += run
			continue
		}

		length, at, next := 0, i, i+2 // at is where the length of its tail is
		joins := false                // whether what is before it allows a rewrite
		switch {
		case op >= 64:
			length = op>>5 + 1
			if format == LZO1Y {
				length = op>>4 - 1
			}
			joins = length == 3 && head >= 0
		case op >= 16:
			most := 31
			if op < 32 {
				most = 7
			}
			length, at = op&most+2, i+1
			if length == 2 {
				length, at = extendedValid(b, at, most+2)
			}
			next = at + 2
			if op == 17 && b[at] == 0 && b[at+1] == 0 {
				return out, nil
			}
			joins = length == 3 && count >= 0
		case run < 4:
			length = 2
			joins = count >= 0
		default:
			length = 3
		}
		tail := int(b[at]) & 3
		if joins && tail == 0 {
			after := int(b[next])
			if after >= 16 && run+length == 3 {
				b[count] |= 3
				copy(b[i:next], plain[n:])
				i = next
				n += length
				run = 3
				continue
			}
			if joined := run + length + after; after > 0 && joined < 16 {
				if count >= 0 {
					b[count] &^= 3
					head, count = i-run, -1
				}
				b[head] = byte(joined)
				copy(b[head+1:next+1], plain[n-run:])
				i = next + 1 + after + 3
				n += length + after + 3
				run = joined + 3
				continue
			}
		}
		head, count = -1, at
		i = next + tail
		n += length + tail
		run = tail
	}
}

// extendedValid is extended for a number known to be complete and in range.
func extendedValid(b []byte, i, base int) (sum, next int) {
	for b[i] == 0 {
		base += 255
		i++
	}
	return base + int(b[i]), i + 1
}
