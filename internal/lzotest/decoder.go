// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/stream"
	"github.com/W-Floyd/go-lzo/internal/streamtest"
)

// CheckDecoder compares a decoder with the reference on any input.
func CheckDecoder(t *testing.T, decompress decompress, format streamtest.Format, in []byte, limit int) {
	t.Helper()
	prefix := []byte("KEPT")
	got, err := decompress(prefix, in, limit)
	if !bytes.HasPrefix(got, prefix) || len(got)-len(prefix) > max(limit, 0) {
		t.Fatalf("%d bytes with limit %d", len(got), limit)
	}
	if err != nil && err != stream.ErrTrailing && len(got) != len(prefix) {
		t.Fatalf("output with error %v", err)
	}
	limit = min(limit, 1<<20)
	want, rest, end := format.Reference(in, limit)
	got, err = decompress(nil, in, limit)
	switch {
	case end != streamtest.Good || limit < 0:
		if err == nil || err == stream.ErrTrailing {
			t.Fatalf("accepted what the reference refuses, error %v\n%x", err, in)
		}
	case !bytes.Equal(got, want) || err != nil && len(rest) == 0 || err != stream.ErrTrailing && len(rest) > 0:
		t.Fatalf("differs from the reference, error %v\n%x", err, in)
	}
}

// DecoderSeeds adds examples and what compressors make of a few inputs.
func DecoderSeeds(f *testing.F, examples []Example, compressors ...Compressor) {
	for _, e := range examples {
		f.Add(e.Input(f), 1000)
	}
	for _, in := range append(Generate([]int{40, 700}, 0, 1), GenerateClasses([]int{3000}, 0, 4)...) {
		for _, c := range compressors {
			f.Add(c.Compress(nil, in.Data), len(in.Data))
		}
	}
}

// Memory checks that a decoder's use of it follows the size of the output.
func Memory(t *testing.T, decompress decompress) {
	out, err := decompress(nil, []byte{18, 'a', 17, 0, 0}, math.MaxInt)
	if err != nil || cap(out) > 64 {
		t.Errorf("capacity %d for 1 byte, error %v", cap(out), err)
	}
	// A run that claims more than the limit, and more than the input has.
	long := append(make([]byte, 1<<20), 1)
	if n := testing.AllocsPerRun(10, func() { _, err = decompress(out[:0], long, 10) }); n > 1 || err != stream.ErrLimit {
		t.Errorf("%v allocations, error %v", n, err)
	}
}

type answer struct {
	code int32
	out  []byte
}

type question struct {
	in    []byte
	limit int
}

func ask(t *testing.T, program string, all []question) []answer {
	t.Helper()
	cmd := exec.Command(program)
	var in bytes.Buffer
	for _, q := range all {
		binary.Write(&in, binary.LittleEndian, [2]uint32{uint32(q.limit), uint32(len(q.in))})
		in.Write(q.in)
	}
	cmd.Stdin = &in
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(stdout)
	answers := make([]answer, len(all))
	for i := range answers {
		if err := binary.Read(r, binary.LittleEndian, &answers[i].code); err != nil {
			t.Fatal(err)
		}
		if answers[i].out, err = Record(r); err != nil {
			t.Fatal(err)
		}
	}
	if extra, _ := io.ReadAll(r); len(extra) > 0 {
		t.Fatal("more answers than questions")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	return answers
}

// CompareDecoder compares a decoder with the program named by an environment
// variable, on streams good, damaged and random. The program reads records of
// [u32le limit][u32le n][n bytes] and answers with [i32le error][u32le m][m bytes].
// They may differ only in the other forms of the end marker, which we refuse.
func CompareDecoder(t *testing.T, decompress decompress, format streamtest.Format, compressors []Compressor, oracle string) {
	program := os.Getenv(oracle)
	if program == "" {
		t.Skip(oracle, "is not set")
	}
	trailing := ask(t, program, []question{{[]byte{18, 'a', 17, 0, 0, 0}, 1}})[0].code
	seed, seeds := number("LZO_SEED", 1000), number("LZO_SEEDS", 1)
	for part := range 10 * seeds {
		t.Run(fmt.Sprint(part), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(uint64(seed), uint64(part)))
			all := questions(r, format, compressors)
			var good, extra, lax, bad int
			for i, a := range ask(t, program, all) {
				q := all[i]
				out, err := decompress(nil, q.in, q.limit)
				theirs := a.code == 0 || a.code == trailing
				switch {
				case err == nil && a.code == 0 && bytes.Equal(out, a.out):
					good++
				case err == stream.ErrTrailing && a.code == trailing && bytes.Equal(out, a.out):
					extra++
				case err != nil && err != stream.ErrTrailing && !theirs:
					bad++
				case err != nil && err != stream.ErrTrailing && theirs: // not always ErrCorrupt, if its length is over the limit
					want, rest, end := format.Reference(q.in, q.limit)
					if end != streamtest.OtherEnd || !bytes.Equal(want, a.out) || (len(rest) > 0) != (a.code == trailing) {
						t.Fatalf("refused, but not for its end marker: %x", q.in)
					}
					lax++
				default:
					t.Fatalf("limit %d: error %v and %d bytes, oracle %d and %d: %x", q.limit, err, len(out), a.code, len(a.out), q.in)
				}
			}
			t.Logf("%d streams: %d good, %d with more after them, %d with another end marker, %d bad", len(all), good, extra, lax, bad)
		})
	}
}

func questions(r *rand.Rand, format streamtest.Format, compressors []Compressor) (all []question) {
	for range 5000 {
		var b []byte
		var n int
		if r.IntN(3) > 0 {
			b, n = format.Instructions(r, 1+r.IntN(40))
		} else {
			k := append(kinds, kind{"classes", classes}, kind{"again", again})[r.IntN(len(kinds)+2)]
			n = 1 + r.IntN(1500)
			b = compressors[r.IntN(len(compressors))].Compress(nil, k.make(NewRNG(r.IntN(1<<30)), n))
		}
		all = append(all, question{b, n}, question{b, r.IntN(n + 1)}, question{append(b[:len(b):len(b)], byte(r.IntN(3))), n})
		marker := bytes.Clone(b)
		marker[len(b)-3] = byte(16 + r.IntN(8))
		marker[len(b)-1-r.IntN(2)] = byte(r.IntN(5))
		all = append(all, question{marker, n + 100})
		for range 5 {
			if b = streamtest.Damage(r, bytes.Clone(b)); len(b) == 0 {
				break
			}
			all = append(all, question{b, n + r.IntN(400)})
		}
		noise := make([]byte, r.IntN(60))
		for i := range noise {
			noise[i] = byte(r.IntN(1 + r.IntN(256)))
		}
		if len(noise) > 0 && r.IntN(4) > 0 { // so that more than the first match is reached
			noise[0] = byte(18 + r.IntN(6))
		}
		all = append(all, question{noise, 5000}, question{append(noise[:len(noise):len(noise)], 17, 0, 0), 5000})
	}
	return all
}
