// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

// Command compare measures lzo1x against other Go packages for LZO1X and
// liblzo2: speed, size, whose bytes each compressor gives, and what each
// decompressor does with damaged input. It also measures the packages for the
// other formats, and compares their bytes with liblzo2's.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/W-Floyd/go-lzo/lzo1x"
)

var (
	setSize = flag.Int("size", 2<<20, "bytes of each file to measure with")
	minTime = flag.Duration("time", 250*time.Millisecond, "least time for each measurement")
	pieces  = flag.Int("pieces", 1500, "pieces to compare the bytes of")
	damaged = flag.Int("damaged", 300000, "damaged streams to try")
)

func main() {
	log.SetFlags(0)
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: compare [flags] [file...]\n\nWithout files, measures with the Go tree's source and its go command.")
		flag.PrintDefaults()
	}
	flag.Parse()
	corpus := load(flag.Args())
	speed(corpus)
	others(corpus)
	dictionaries(corpus)
	exact(corpus)
	damage(corpus)
}

type file struct {
	name string
	data []byte
}

func load(names []string) (corpus []file) {
	if len(names) == 0 {
		var src []byte
		filepath.WalkDir(filepath.Join(runtime.GOROOT(), "src"), func(name string, _ fs.DirEntry, _ error) error {
			if len(src) >= 2**setSize {
				return filepath.SkipAll
			}
			if strings.HasSuffix(name, ".go") {
				b, _ := os.ReadFile(name)
				src = append(src, b...)
			}
			return nil
		})
		corpus = append(corpus, file{"go source", src})
		names = []string{filepath.Join(runtime.GOROOT(), "bin", "go")}
	}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			log.Fatal(err)
		}
		corpus = append(corpus, file{filepath.Base(name), b})
	}
	for _, f := range corpus {
		if len(f.data) < 128<<10 {
			log.Fatalf("%s: less than 128 KiB", f.name)
		}
	}
	return corpus
}

// room is enough for any package's output for n bytes.
func room(n int) []byte { return make([]byte, n+n/8+1024) }

func rate(size int, f func()) float64 {
	best := time.Duration(1 << 62)
	for start, n := time.Now(), 0; n < 3 || time.Since(start) < *minTime; n++ {
		t := time.Now()
		f()
		best = min(best, time.Since(t))
	}
	return float64(size) / best.Seconds() / 1e6
}

type set struct {
	blocks [][]byte
	size   int
}

// split makes the sets of blocks to measure with, and a heading for them.
func split(corpus []file) (sets []set, heading string) {
	heading = fmt.Sprintf("%-16s", "")
	for _, f := range corpus {
		data := f.data[len(f.data)/4:]
		data = data[:min(len(data), *setSize)]
		for _, n := range []int{4 << 10, 128 << 10} {
			s := set{}
			for b := range slices.Chunk(data, n) {
				s.blocks = append(s.blocks, b)
				s.size += len(b)
			}
			sets = append(sets, s)
			heading += fmt.Sprintf(" %18s", fmt.Sprintf("%.10s %dK", f.name, n>>10))
		}
	}
	return sets, heading
}

func speed(corpus []file) {
	sets, heading := split(corpus)
	dst := room(128 << 10)

	fmt.Printf("Compression, MB/s (size in %%)\n%s\n", heading)
	for _, c := range compressors {
		compression(c.name, c, sets, dst)
	}

	for _, r := range []compressor{{"LZO1X-1", liblzo2(0)}, {"LZO1X-999", liblzo2(-8)}} {
		fmt.Printf("\nDecompression of liblzo2's %s, MB/s\n%s\n", r.name, heading)
		for _, d := range decompressors {
			decompression(d.name, d, r, sets, dst)
		}
	}
}

func compression(name string, c compressor, sets []set, dst []byte) {
	fmt.Printf("%-16s", name)
	for _, s := range sets {
		n := 0
		for _, b := range s.blocks {
			n += len(c.f(dst, b))
		}
		fmt.Printf(" %11.0f (%4.1f)", rate(s.size, func() {
			for _, b := range s.blocks {
				c.f(dst, b)
			}
		}), 100*float64(n)/float64(s.size))
	}
	fmt.Println()
}

// decompression is of what r makes.
func decompression(name string, d decompressor, r compressor, sets []set, dst []byte) {
	fmt.Printf("%-16s", name)
	for _, s := range sets {
		var packed [][]byte
		for _, b := range s.blocks {
			packed = append(packed, bytes.Clone(r.f(dst, b)))
		}
		out := make([]byte, 128<<10)
		for i, b := range s.blocks {
			if got, err := d.f(out[:len(b)], packed[i]); err != nil || !bytes.Equal(got, b) {
				log.Fatalf("%s: wrong output, error %v", name, err)
			}
		}
		fmt.Printf(" %18.0f", rate(s.size, func() {
			for i, b := range s.blocks {
				d.f(out[:len(b)], packed[i])
			}
		}))
	}
	fmt.Println()
}

// others measures the packages for the other formats, and compares their bytes
// with liblzo2's.
func others(corpus []file) {
	sets, heading := split(corpus)
	dst := room(128 << 10)
	r := rand.New(rand.NewPCG(5, 6))
	var in [][]byte
	for range *pieces {
		in = append(in, pick(r, corpus))
	}
	for _, f := range formats() {
		fmt.Printf("\n%s: compression, MB/s (size in %%), then decompression of our output\n%s\n", f.name, heading)
		measured := func(c compressor) bool {
			return !strings.HasPrefix(c.name, "999") || c.name == "999/1" || c.name == "999/8"
		}
		for i, c := range f.ours {
			if !measured(c) {
				continue
			}
			compression("ours "+c.name, c, sets, dst)
			if f.theirs != nil {
				compression("liblzo2 "+c.name, f.theirs[i], sets, dst)
			}
		}
		for _, c := range f.ours {
			for _, d := range f.decompressors {
				if measured(c) && c.name != "999/1" {
					decompression(d.name+" un-"+c.name, d, c, sets, dst)
				}
			}
		}
		if f.theirs == nil {
			continue
		}
		fmt.Printf("Of %d pieces with liblzo2's bytes:", len(in))
		for i, c := range f.ours {
			same := 0
			for j, want := range all(f.theirs[i], in) {
				if bytes.Equal(c.f(room(len(in[j])), in[j]), want) {
					same++
				}
			}
			fmt.Printf(" %s %d", c.name, same)
		}
		fmt.Println()
	}
}

// dictionaries measures with one from the start of each file, and compares our
// bytes with liblzo2's at all levels.
func dictionaries(corpus []file) {
	r := rand.New(rand.NewPCG(7, 8))
	for _, from := range corpus {
		dict := from.data[:min(len(from.data)/4, 64<<10)]
		sets, heading := split([]file{from})
		dst := room(128 << 10)
		fmt.Printf("\n%s with a dictionary of %d bytes, MB/s (size in %%)\n%s\n", from.name, len(dict), heading)
		for _, f := range dictFormats {
			ours := compressor{"ours", func(dst, src []byte) []byte {
				return must(f.compress(context.Background(), dst[:0], src, dict, 8))
			}}
			theirs := compressor{"liblzo2", liblzo2Dict(f.letter, 8, dict)}
			compression("ours "+f.name, ours, sets, dst)
			compression("liblzo2 "+f.name, theirs, sets, dst)
			un := decompressor{"ours", func(dst, src []byte) ([]byte, error) { return f.decompress(dst[:0], src, dict, len(dst)) }}
			theirUn := decompressor{"liblzo2", liblzo2DecompressDict(f.letter, dict)}
			decompression("ours un-"+f.name, un, ours, sets, dst)
			decompression("liblzo2 un-"+f.name, theirUn, ours, sets, dst)
			same := 0
			for i := range *pieces {
				in := pick(r, corpus)
				level := 1 + i%9
				if bytes.Equal(must(f.compress(context.Background(), nil, in, dict, level)), liblzo2Dict(f.letter, level, dict)(room(len(in)), in)) {
					same++
				}
			}
			fmt.Printf("%d of %d pieces with liblzo2's bytes\n", same, *pieces)
		}
	}
}

func pick(r *rand.Rand, corpus []file) []byte {
	data := corpus[r.IntN(len(corpus))].data
	n := r.IntN(9000)
	if r.IntN(10) == 0 {
		n = r.IntN(min(len(data), 150000))
	}
	from := r.IntN(len(data) - n)
	return data[from : from+n : from+n]
}

func exact(corpus []file) {
	r := rand.New(rand.NewPCG(1, 2))
	var in [][]byte
	for range *pieces {
		in = append(in, pick(r, corpus))
	}
	type reference struct {
		name string
		out  [][]byte
	}
	var refs []reference
	for _, c := range references {
		refs = append(refs, reference{c.name, all(c, in)})
	}
	for _, o := range []struct{ name, variable string }{
		{"Linux", "LZO_LINUX_ORACLE"},
		{"LinuxOld", "LZO_LINUX_OLD_ORACLE"},
		{"1(11)Old", "LZO_1_11_OLD_ORACLE"},
		{"1(12)Old", "LZO_1_12_OLD_ORACLE"},
		{"1(15)Old", "LZO_1_15_OLD_ORACLE"},
	} {
		if program := os.Getenv(o.variable); program != "" {
			refs = append(refs, reference{o.name, oracle(program, in)})
		}
	}
	fmt.Printf("\n%% of %d pieces with the reference's bytes\n%-16s", len(in), "")
	for _, ref := range refs {
		fmt.Printf(" %8s", ref.name)
	}
	fmt.Println()
	for _, c := range compressors {
		fmt.Printf("%-16s", c.name)
		out := all(c, in)
		for i := range in {
			if back, err := lzo1x.Decompress(nil, out[i], len(in[i])); err != nil || !bytes.Equal(back, in[i]) {
				log.Fatalf("%s: does not round trip, error %v", c.name, err)
			}
		}
		for _, ref := range refs {
			n := 0
			for i := range in {
				if bytes.Equal(out[i], ref.out[i]) {
					n++
				}
			}
			fmt.Printf(" %8.1f", 100*float64(n)/float64(len(in)))
		}
		fmt.Println()
	}
}

func all(c compressor, in [][]byte) (out [][]byte) {
	for _, b := range in {
		out = append(out, bytes.Clone(c.f(room(len(b)), b)))
	}
	return out
}

func oracle(program string, in [][]byte) (out [][]byte) {
	var records []byte
	for _, b := range in {
		records = binary.LittleEndian.AppendUint32(records, uint32(len(b)))
		records = append(records, b...)
	}
	c := exec.Command(program)
	c.Stdin = bytes.NewReader(records)
	answers, err := c.Output()
	if err != nil {
		log.Fatal(program, ": ", err)
	}
	for range in {
		n := binary.LittleEndian.Uint32(answers)
		out = append(out, answers[4:4+n])
		answers = answers[4+n:]
	}
	return out
}

func damage(corpus []file) {
	r := rand.New(rand.NewPCG(3, 4))
	type tally struct{ panics, accepts, refuses, differs int }
	tallies := make([]tally, len(decompressors))
	for range *damaged {
		in := pick(r, corpus)
		in = in[:min(len(in), 1+r.IntN(1000))]
		src := bytes.Clone(references[r.IntN(len(references))].f(room(len(in)), in))
		for range 1 + r.IntN(2) {
			if len(src) == 0 {
				break
			}
			switch i := r.IntN(len(src)); r.IntN(4) {
			case 0:
				src = src[:i]
			case 1:
				src[i] = byte(r.Uint32())
			case 2:
				src = append(src[:i], src[i+1:]...)
			case 3:
				src[i] = byte(r.IntN(18))
			}
		}
		limit := len(in) + r.IntN(200)
		want, wantErr := lzo1x.Decompress(nil, src, limit)
		for i, d := range decompressors {
			got, err, panicked := try(d, make([]byte, limit), src)
			switch t := &tallies[i]; {
			case panicked:
				t.panics++
			case err == nil && wantErr != nil:
				t.accepts++
			case err != nil && wantErr == nil:
				t.refuses++
			case err == nil && !bytes.Equal(got, want):
				t.differs++
			}
		}
	}
	fmt.Printf("\n%d damaged streams, against ours\n%-16s %8s %18s %18s %14s\n", *damaged, "", "panics", "accepts, we don't", "refuses, we don't", "other output")
	for i, t := range tallies {
		fmt.Printf("%-16s %8d %18d %18d %14d\n", decompressors[i].name, t.panics, t.accepts, t.refuses, t.differs)
	}
}

func try(d decompressor, dst, src []byte) (out []byte, err error, panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	out, err = d.f(dst, src)
	return out, err, false
}
