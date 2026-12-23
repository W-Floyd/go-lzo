// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

//go:build darwin || linux

package stream

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime/debug"
	"syscall"
	"testing"
)

// guarded is memory between two pages that fault.
type guarded []byte

func newGuarded(t testing.TB, size int) guarded {
	page := os.Getpagesize()
	size = (size + page - 1) / page * page
	all, err := syscall.Mmap(-1, 0, size+2*page, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Munmap(all) })
	for _, guard := range [][]byte{all[:page], all[page+size:]} {
		if err := syscall.Mprotect(guard, syscall.PROT_NONE); err != nil {
			t.Fatal(err)
		}
	}
	return guarded(all[page : page+size])
}

// put gives n bytes at the start or the end.
func (g guarded) put(n int, atEnd bool) []byte {
	if atEnd {
		return g[len(g)-n:]
	}
	return g[:n:n]
}

const (
	most   = 1 << 18
	canary = 0xa5
)

// comparer runs every way to decompress on buffers beside pages that fault.
type comparer struct{ src, dst guarded }

func newComparer(t testing.TB) *comparer {
	return &comparer{newGuarded(t, most), newGuarded(t, most)}
}

// compare gives a dst that has prefix bytes and room for limit+spare more.
func (c *comparer) compare(t testing.TB, stream []byte, prefix, limit, spare int, rle bool) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	var want []byte
	var wantErr error
	for speed := exact; speed <= fastest; speed++ {
		for _, atEnd := range []bool{false, true} {
			src := c.src.put(len(stream), atEnd)
			copy(src, stream)
			dst := c.dst.put(prefix+limit+spare, atEnd)
			for i := range dst {
				dst[i] = canary
			}
			out, err := decompress(dst[:prefix], src, limit, rle, speed)
			if speed == exact && !atEnd {
				want, wantErr = bytes.Clone(out), err
			}
			if err != wantErr || !bytes.Equal(out, want) {
				t.Fatalf("speed %d, prefix %d, limit %d, spare %d, rle %v: %d bytes, error %v, want %d, %v\n%x",
					speed, prefix, limit, spare, rle, len(out), err, len(want), wantErr, stream)
			}
			for i, b := range dst {
				if (i < prefix || i >= prefix+limit) && b != canary {
					t.Fatalf("speed %d, prefix %d, limit %d, spare %d, rle %v: wrote byte %d\n%x", speed, prefix, limit, spare, rle, i, stream)
				}
			}
		}
	}
}

// instructions makes a stream of random instructions, most of them valid, with
// the sizes and distances where the code differs, and the size of its output.
func instructions(r *rand.Rand, count int, rle bool) (b []byte, n int) {
	run := 0
	if r.IntN(4) == 0 { // enough for far matches, or what reads as a zero run
		zeros := 64 + r.IntN(2)*r.IntN(2)*128
		b = append(append(b, 18, 'a', 32), make([]byte, zeros)...)
		b = append(b, byte(1+r.IntN(255)), 0, 0)
		n = 1 + 33 + zeros*255 + int(b[len(b)-3])
	}
	tail := func() int {
		for range run {
			b = append(b, byte(r.Uint32()))
		}
		n += run
		return run
	}
	number := func(x int) {
		for ; x > 255; x -= 255 {
			b = append(b, 0)
		}
		b = append(b, byte(x))
	}
	for range count {
		if run == 0 && r.IntN(3) == 0 || n == 0 {
			run = 4 + r.IntN(20)
			if r.IntN(4) == 0 {
				run = 19 + r.IntN(600)
			}
			if run <= 18 {
				b = append(b, byte(run-3))
			} else {
				b = append(b, 0)
				number(run - 18)
			}
			tail()
			continue
		}
		dist := 1 + r.IntN(n)
		if r.IntN(2) == 0 {
			dist = 1 + r.IntN(min(n, 40))
		}
		was := run
		run = r.IntN(4)
		length := 3 + r.IntN(6)
		switch d := dist - 1; {
		case rle && r.IntN(4) == 0:
			length = 4 + r.IntN(8)
			if r.IntN(3) == 0 {
				length = 4 + r.IntN(2048)
			}
			b = append(b, byte(24|(length-4)&7), byte(252|run), 255, byte((length-4)>>3))
		case was >= 1 && was <= 3 && dist <= 1024 && r.IntN(2) == 0:
			length = 2
			b = append(b, byte(d&3<<2|run), byte(d>>2))
		case was >= 4 && dist > 2048 && dist <= 3072 && r.IntN(2) == 0:
			length = 3
			b = append(b, byte((d-2048)&3<<2|run), byte((d-2048)>>2))
		case dist <= 2048 && r.IntN(2) == 0:
			b = append(b, byte((length-1)<<5|d&7<<2|run), byte(d>>3))
		default:
			length = 3 + r.IntN(40)
			if r.IntN(4) == 0 {
				length = 3 + r.IntN(700)
			}
			op, short := 32, 33
			if dist > 16384 {
				d = dist - 16384
				op, short = 16|d>>14<<3, 9
				if dist > 49151 {
					d, op = 32766, 24
				}
			}
			if length <= short {
				b = append(b, byte(op+length-2))
			} else {
				b = append(b, byte(op))
				number(length - short)
			}
			b = append(b, byte(d<<2|run), byte(d>>6))
		}
		n += length
		tail()
	}
	return append(b, 17, 0, 0), n
}

func damage(r *rand.Rand, b []byte) []byte {
	i := r.IntN(len(b))
	switch r.IntN(5) {
	case 0:
		return b[:i]
	case 1:
		b[i] = byte(r.IntN(256))
	case 2:
		b[i] = byte(r.IntN(32))
	case 3:
		return append(b[:i], b[i+1:]...)
	case 4:
		b[i] = 0
	}
	return b
}

func TestFast(t *testing.T) {
	c := newComparer(t)
	rounds := 2000
	if testing.Short() {
		rounds = 500
	}
	if s := os.Getenv("LZO_ROUNDS"); s != "" {
		fmt.Sscan(s, &rounds)
	}
	accepted := 0
	for seed := range rounds {
		r := rand.New(rand.NewPCG(uint64(seed), 1))
		rle := seed%2 == 1
		count := 1 + r.IntN(60)
		if r.IntN(20) == 0 {
			count = 400
		}
		stream, n := instructions(r, count, rle)
		if n > most-1000 || len(stream) > most {
			t.Fatal("too long")
		}
		if _, err := decompress(nil, stream, n, rle, exact); err == nil {
			accepted++
		}
		prefix := r.IntN(2) * r.IntN(50)
		c.compare(t, stream, prefix, n, 0, rle)
		c.compare(t, stream, prefix, n, r.IntN(100), rle)
		c.compare(t, stream, prefix, r.IntN(n+1), r.IntN(100), rle)
		c.compare(t, stream, 0, n, 0, !rle)
		// An end marker, perhaps in another form, far from the end.
		early := append(bytes.Clone(stream), stream[:min(len(stream), 20)]...)
		c.compare(t, early, prefix, n, r.IntN(100), rle)
		early[len(stream)-3] = byte(16 + r.IntN(8))
		early[len(stream)-2] = byte(r.IntN(4))
		c.compare(t, early, prefix, n+60, r.IntN(100), rle)
		for range 4 {
			stream = damage(r, stream)
			if len(stream) == 0 {
				break
			}
			c.compare(t, stream, prefix, n+r.IntN(100), r.IntN(2)*r.IntN(100), rle)
		}
	}
	if accepted < rounds*8/10 {
		t.Errorf("only %d of %d streams were good", accepted, rounds)
	}
}

func FuzzFast(f *testing.F) {
	for seed := range 40 {
		stream, n := instructions(rand.New(rand.NewPCG(uint64(seed), 1)), 30, seed%2 == 1)
		f.Add(stream, uint16(n), byte(seed), seed%2 == 1)
	}
	c := newComparer(f)
	f.Fuzz(func(t *testing.T, stream []byte, limit uint16, spare byte, rle bool) {
		if len(stream) > most {
			return
		}
		c.compare(t, stream, int(spare>>4), int(limit), int(spare), rle)
	})
}
