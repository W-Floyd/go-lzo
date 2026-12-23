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

	maxFirstRun = 238
)

// Writer encodes a parse as the kernel's compressors do.
type Writer struct {
	Out  []byte
	Src  []byte
	Done int // the literals from here on are pending
	tail int // index in Out of the byte that takes a run of 1 to 3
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
	w.literals(p)
	d := dist - 1
	switch {
	case length <= 8 && dist <= maxDistNr:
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
