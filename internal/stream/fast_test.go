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

	"github.com/W-Floyd/go-lzo/internal/streamtest"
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
type comparer struct{ src, dst, dict guarded }

func newComparer(t testing.TB) *comparer {
	c := &comparer{newGuarded(t, most), newGuarded(t, most), newGuarded(t, 1<<16)}
	r := rand.New(rand.NewPCG(7, 7))
	for i := range c.dict {
		c.dict[i] = byte(r.Uint32())
	}
	if err := syscall.Mprotect(c.dict, syscall.PROT_READ); err != nil {
		t.Fatal(err)
	}
	return c
}

func decompressAt(dst, src, dict []byte, limit, speed int, format Format) ([]byte, error) {
	if dict != nil {
		return decompressDict(dst, src, dict, limit, speed, format)
	}
	switch format {
	case LZORLE:
		return decompress[[LZORLE]byte](dst, src, limit, speed, none{})
	case LZO1Y:
		return decompress[[LZO1Y]byte](dst, src, limit, speed, none{})
	case LZO1Z:
		return decompress[[LZO1Z]byte](dst, src, limit, speed, none{})
	}
	return decompress[[LZO1X]byte](dst, src, limit, speed, none{})
}

// compare gives a dst that has prefix bytes and room for limit+spare more.
func (c *comparer) compare(t testing.TB, stream, dict []byte, prefix, limit, spare int, format Format) {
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
			out, err := decompressAt(dst[:prefix], src, dict, limit, speed, format)
			if speed == exact && !atEnd {
				want, wantErr = bytes.Clone(out), err
			}
			if err != wantErr || !bytes.Equal(out, want) {
				t.Fatalf("speed %d, dictionary %d, prefix %d, limit %d, spare %d, format %d: %d bytes, error %v, want %d, %v\n%x",
					speed, len(dict), prefix, limit, spare, format, len(out), err, len(want), wantErr, stream)
			}
			for i, b := range dst {
				if (i < prefix || i >= prefix+limit) && b != canary {
					t.Fatalf("speed %d, dictionary %d, prefix %d, limit %d, spare %d, format %d: wrote byte %d\n%x", speed, len(dict), prefix, limit, spare, format, i, stream)
				}
			}
		}
	}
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
		format := Format(seed % int(streamtest.Formats))
		count := 1 + r.IntN(60)
		if r.IntN(20) == 0 {
			count = 400
		}
		var dict []byte // none, or one up to more than counts
		if format != LZORLE && r.IntN(2) == 0 {
			size := []int{r.IntN(64), r.IntN(3000), 16384 + r.IntN(4), 49151 + r.IntN(3), r.IntN(len(c.dict))}[r.IntN(5)]
			dict = c.dict.put(size, r.IntN(2) == 0)
		}
		stream, n := streamtest.Format(format).InstructionsDict(r, count, min(len(dict), 49151))
		if n > most-1000 || len(stream) > most {
			t.Fatal("too long")
		}
		out, err := decompressAt(nil, stream, dict, n, exact, format)
		if err == nil {
			accepted++
		}
		if format != LZORLE {
			if want, _, end := streamtest.Format(format).ReferenceDict(stream, dict, n); (end == streamtest.Good) != (err == nil) || !bytes.Equal(out, want) {
				t.Fatalf("format %d: %d bytes, error %v, differs from the reference\n%x", format, len(out), err, stream)
			}
		}
		prefix := r.IntN(2) * r.IntN(50)
		c.compare(t, stream, dict, prefix, n, 0, format)
		c.compare(t, stream, dict, prefix, n, r.IntN(100), format)
		c.compare(t, stream, dict, prefix, r.IntN(n+1), r.IntN(100), format)
		c.compare(t, stream, dict, 0, n, 0, (format+1)%4)
		// An end marker, perhaps in another form, far from the end.
		early := append(bytes.Clone(stream), stream[:min(len(stream), 20)]...)
		c.compare(t, early, dict, prefix, n, r.IntN(100), format)
		early[len(stream)-3] = byte(16 + r.IntN(8))
		early[len(stream)-2] = byte(r.IntN(4))
		c.compare(t, early, dict, prefix, n+60, r.IntN(100), format)
		for range 4 {
			stream = streamtest.Damage(r, stream)
			if len(stream) == 0 {
				break
			}
			c.compare(t, stream, dict, prefix, n+r.IntN(100), r.IntN(2)*r.IntN(100), format)
		}
	}
	if accepted < rounds*8/10 {
		t.Errorf("only %d of %d streams were good", accepted, rounds)
	}
}

func FuzzFast(f *testing.F) {
	for seed := range 80 {
		format := seed % int(streamtest.Formats)
		dict := []int{0, 5, 3000, 40000}[seed/4%4]
		if format == int(LZORLE) {
			dict = 0
		}
		stream, n := streamtest.Format(format).InstructionsDict(rand.New(rand.NewPCG(uint64(seed), 1)), 30, dict)
		f.Add(stream, uint16(n), byte(seed), byte(format), uint16(dict))
	}
	c := newComparer(f)
	f.Fuzz(func(t *testing.T, stream []byte, limit uint16, spare, format byte, dict uint16) {
		if len(stream) > most {
			return
		}
		var d []byte
		if dict > 0 {
			d = c.dict.put(int(dict), true)
			out, err := decompressDict(nil, stream, d, int(limit), fastest, Format(format%4))
			if f := streamtest.Format(format % 4); f != streamtest.LZORLE {
				if want, _, end := f.ReferenceDict(stream, d, int(limit)); (end == streamtest.Good) != (err == nil || err == ErrTrailing) || !bytes.Equal(out, want) && err == nil {
					t.Fatalf("format %d: %d bytes, error %v, differs from the reference\n%x", f, len(out), err, stream)
				}
			}
		}
		c.compare(t, stream, d, int(spare>>4), int(limit), int(spare), Format(format%4))
	})
}
