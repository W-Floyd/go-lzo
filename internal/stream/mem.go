// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package stream

import "encoding/binary"

// Generic functions must use these: an instance made for a package that does not
// import encoding/binary would call its functions rather than inline them.

func load32(b []byte, i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }
func load64(b []byte, i int) uint64 { return binary.LittleEndian.Uint64(b[i:]) }

func store32(b []byte, i int, v uint32) { binary.LittleEndian.PutUint32(b[i:], v) }
func store64(b []byte, i int, v uint64) { binary.LittleEndian.PutUint64(b[i:], v) }

// copy16 copies as if through a buffer.
func copy16(dst []byte, i int, src []byte, j int) {
	*(*[16]byte)(dst[i : i+16]) = *(*[16]byte)(src[j : j+16])
}

func copy8(dst []byte, i int, src []byte, j int) {
	*(*[8]byte)(dst[i : i+8]) = *(*[8]byte)(src[j : j+8])
}
