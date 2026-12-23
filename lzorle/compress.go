// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Package lzorle compresses to LZO-RLE, the Linux kernel's variant of LZO1X,
// reproducing byte for byte the output of Linux 5.8 and later, and decompresses
// that format from any compressor. SPEC.md describes the one, FORMAT.md the
// other.
package lzorle

import (
	"encoding/binary"
	"math/bits"
)

const (
	blockSize   = 49151
	blockMargin = 20
	minScan     = 32

	minMatch   = 4
	maxZeros   = 2051
	maxDistNr  = 2048
	maxDistMid = 16384

	maxFirstRun = 238

	hashBits = 13
)

// Compress appends the compressed form of src to dst and returns the extended
// slice. The spare capacity of dst must not overlap src. Compress is safe for
// concurrent use.
func Compress(dst, src []byte) []byte {
	w := writer{out: append(dst, 17, 1), src: src}
	for start := 0; len(src)-start > blockMargin; {
		n := min(blockSize, len(src)-start)
		if start-w.done+n < minScan {
			break
		}
		w.block(start, start+n)
		start += n
	}
	if w.done == 0 && len(src) > 0 && len(src) <= maxFirstRun {
		w.out = append(w.out, byte(17+len(src)))
		w.out = append(w.out, src...)
	} else {
		w.literals(len(src))
	}
	return append(w.out, 17, 0, 0)
}

type writer struct {
	out  []byte
	src  []byte
	done int // the literals from here on are pending
	tail int // index in out of the byte that takes a run of 1 to 3
}

// block writes the matches and zero runs of src[start:stop].
func (w *writer) block(start, stop int) {
	var table [1 << hashBits]uint16 // offsets from start
	src := w.src[:stop]
	end := stop - blockMargin
	anchor := start
	p := start + max(1, 5-(start-w.done))
	for p < end {
		v := binary.LittleEndian.Uint32(src[p:])
		var length int
		if v == 0 {
			length = zeros(src[p : p+max(minMatch, min(maxZeros, end-p))])
			w.literals(p)
			w.zeros(length)
		} else {
			entry := &table[v*0x1824429d>>(32-hashBits)]
			q := start + int(*entry)
			*entry = uint16(p - start)
			if binary.LittleEndian.Uint32(src[q:]) != v {
				p += 1 + (p-anchor)/32
				continue
			}
			most := 12 + (max(end-p-12, 0)+7)/8*8
			length = common(src[q:q+most], src[p:p+most])
			dist := p - q
			// FORMAT.md, "What is lost": these could read as a zero run.
			if length > 260 && length <= 264 && dist >= 2*maxDistMid && dist&63 == 63 {
				length = 260
			}
			w.literals(p)
			w.match(length, dist)
		}
		p += length
		anchor = p
		w.done = p
	}
}

// zeros counts the zero bytes that b starts with.
func zeros(b []byte) int {
	n := 0
	for ; len(b)-n >= 8; n += 8 {
		if v := binary.LittleEndian.Uint64(b[n:]); v != 0 {
			return n + bits.TrailingZeros64(v)/8
		}
	}
	for n < len(b) && b[n] == 0 {
		n++
	}
	return n
}

// common counts the equal bytes that a and b, of the same length, start with.
func common(a, b []byte) int {
	n := 0
	for ; len(a)-n >= 8 && len(b)-n >= 8; n += 8 {
		if v := binary.LittleEndian.Uint64(a[n:]) ^ binary.LittleEndian.Uint64(b[n:]); v != 0 {
			return n + bits.TrailingZeros64(v)/8
		}
	}
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func (w *writer) extended(x int) {
	for ; x > 255; x -= 255 {
		w.out = append(w.out, 0)
	}
	w.out = append(w.out, byte(x))
}

// literals writes the pending literals before end.
func (w *writer) literals(end int) {
	run := w.src[w.done:end]
	switch r := len(run); {
	case r == 0:
		return
	case r <= 3: // never the first run, which has at least 5 here
		w.out[w.tail] |= byte(r)
	case r <= 18:
		w.out = append(w.out, byte(r-3))
	default:
		w.out = append(w.out, 0)
		w.extended(r - 18)
	}
	w.out = append(w.out, run...)
}

func (w *writer) zeros(length int) {
	r := length - minMatch
	w.out = append(w.out, byte(24|r&7), 252, 255, byte(r>>3))
	w.tail = len(w.out) - 3
}

func (w *writer) match(length, dist int) {
	d := dist - 1
	switch {
	case length <= 8 && dist <= maxDistNr:
		w.out = append(w.out, byte((length-1)<<5|d&7<<2), byte(d>>3))
	case dist <= maxDistMid:
		w.long(32, 33, length, d)
	default:
		d = dist - maxDistMid
		w.long(16|d>>14<<3, 9, length, d)
	}
	w.tail = len(w.out) - 2
}

// long writes a mid or far match, whose opcode holds a length up to most.
func (w *writer) long(op, most, length, d int) {
	if length <= most {
		w.out = append(w.out, byte(op+length-2))
	} else {
		w.out = append(w.out, byte(op))
		w.extended(length - most)
	}
	w.out = append(w.out, byte(d<<2), byte(d>>6))
}
