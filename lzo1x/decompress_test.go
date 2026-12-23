// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"errors"
	"fmt"
)

var errShort = errors.New("input ends early")

// decompress is strict: it also refuses what the encoder must never write,
// such as a distance beyond the window or bytes after the end marker.
func decompress(in []byte) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			err = errShort
		}
	}()
	next := func() int {
		b := in[0]
		in = in[1:]
		return int(b)
	}
	extended := func(plus int) int {
		x := 0
		for {
			b := next()
			if b != 0 {
				return x + b + plus
			}
			x += 255
		}
	}
	literals := func(r int) {
		out = append(out, in[:r]...)
		in = in[r:]
	}

	run := 0 // literals since the last match
	if in[0] > 17 {
		run = next() - 17
		literals(run)
	}
	for {
		op := next()
		if op < 16 && run == 0 {
			if run = op + 3; op == 0 {
				run = extended(18)
			}
			literals(run)
			continue
		}
		var length, dist, low int
		switch {
		case op < 16:
			length, dist = 2, 1+op>>2+next()<<2
			if run >= 4 {
				length, dist = 3, dist+2048
			}
			low = op
		case op >= 64:
			length, dist = op>>5+1, 1+op>>2&7+next()<<3
			low = op
		default:
			most, base := 31, 1
			if op < 32 {
				most, base = 7, 16384+op&8<<11
			}
			if length = op & most; length == 0 {
				length = extended(most)
			}
			length += 2
			low = next()
			dist = base + low>>2 + next()<<6
			if op < 32 && dist == 16384 {
				if op != 17 || low != 0 || len(in) != 0 {
					return nil, errors.New("bad end marker")
				}
				return out, nil
			}
		}
		if dist > len(out) || dist > maxDist || length > maxMatch {
			return nil, fmt.Errorf("match %d at distance %d after %d bytes", length, dist, len(out))
		}
		for range length {
			out = append(out, out[len(out)-dist])
		}
		run = low & 3
		literals(run)
	}
}
