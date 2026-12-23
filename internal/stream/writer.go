// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import (
	"encoding/binary"
	"math/bits"
)

const (
	minMatch   = 4
	maxDistNr  = 2048
	maxDistMid = 16384

	maxDistNrY = 1024
	maxNearY   = 14

	maxFirstRun = 238
)

// Writer encodes a parse as the kernel's compressors do.
type Writer struct {
	Out  []byte
	Src  []byte
	Done int  // the literals from here on are pending
	Y    bool // LZO1Y, not LZO1X
	tail int  // index in Out of the byte that takes a run of 1 to 3
}

// Finish writes what is pending and the end marker.
func (w *Writer) Finish() []byte {
	if n := len(w.Src); w.Done == 0 && n > 0 && n <= maxFirstRun {
		w.Out = append(w.Out, byte(17+n))
		w.Out = append(w.Out, w.Src...)
	} else {
		w.literals(n)
	}
	return append(w.Out, 17, 0, 0)
}

// Match writes the pending literals before p and a match there.
func (w *Writer) Match(p, length, dist int) {
	n, run := len(w.Out), p-w.Done
	if run > 18 || length > 33 || dist > maxDistMid || cap(w.Out)-n < 32 || len(w.Src)-w.Done < 20 {
		w.match(p, length, dist)
		return
	}
	// Whole words cost less than short copies, and branches on the sizes would
	// be hard to predict.
	out := w.Out[:n+32]
	if run <= 3 {
		if run > 0 {
			out[w.tail] |= byte(run)
		}
	} else {
		out[n] = byte(run - 3)
		n++
	}
	copy16(out, n, w.Src, w.Done)
	store32(out, n+16, load32(w.Src, w.Done+16))
	n += run
	d := uint32(dist - 1)
	mid := uint32(30+length) | d<<10
	near := uint32(length-1)<<5 | d&7<<2 | d>>3<<8
	far := uint32((int32(maxDistNr-dist) | int32(8-length)) >> 31) // not near
	if w.Y {
		near = uint32(length+1)<<4 | d&3<<2 | d>>2<<8
		far = uint32((int32(maxDistNrY-dist) | int32(maxNearY-length)) >> 31)
	}
	store32(out, n, near^(near^mid)&far)
	n += 2 + int(far&1)
	w.Out = out[:n]
	w.tail = n - 2
	w.Done = p + length
}

func (w *Writer) match(p, length, dist int) {
	w.literals(p)
	d := dist - 1
	switch {
	case w.Y && length <= maxNearY && dist <= maxDistNrY:
		w.Out = append(w.Out, byte((length+1)<<4|d&3<<2), byte(d>>2))
	case !w.Y && length <= 8 && dist <= maxDistNr:
		w.Out = append(w.Out, byte((length-1)<<5|d&7<<2), byte(d>>3))
	case dist <= maxDistMid:
		w.long(32, 33, length, d)
	default:
		d = dist - maxDistMid
		w.long(16|d>>14<<3, 9, length, d)
	}
	w.tail = len(w.Out) - 2
	w.Done = p + length
}

// Zeros writes the pending literals before p and a zero run there.
func (w *Writer) Zeros(p, length int) {
	w.literals(p)
	r := length - minMatch
	w.Out = append(w.Out, byte(24|r&7), 252, 255, byte(r>>3))
	w.tail = len(w.Out) - 3
	w.Done = p + length
}

func (w *Writer) extended(x int) {
	for ; x > 255; x -= 255 {
		w.Out = append(w.Out, 0)
	}
	w.Out = append(w.Out, byte(x))
}

// literals writes the pending literals before end.
func (w *Writer) literals(end int) {
	run := w.Src[w.Done:end]
	switch r := len(run); {
	case r == 0:
		return
	case r <= 3: // never the first run, which has at least 4 here
		w.Out[w.tail] |= byte(r)
	case r <= 18:
		w.Out = append(w.Out, byte(r-3))
	default:
		w.Out = append(w.Out, 0)
		w.extended(r - 18)
	}
	w.Out = append(w.Out, run...)
}

// long writes a mid or far match, whose opcode holds a length up to most.
func (w *Writer) long(op, most, length, d int) {
	if length <= most {
		w.Out = append(w.Out, byte(op+length-2))
	} else {
		w.Out = append(w.Out, byte(op))
		w.extended(length - most)
	}
	w.Out = append(w.Out, byte(d<<2), byte(d>>6))
}

// Common counts the equal bytes that a and b, of the same length, start with.
func Common(a, b []byte) int {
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
