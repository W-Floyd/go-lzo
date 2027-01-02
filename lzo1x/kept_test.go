// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzo1x

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/W-Floyd/go-lzo/internal/lzotest"
)

type keptEncoder struct {
	name, oracle string
	encoder      interface {
		Compress(ctx context.Context, dst, src []byte) ([]byte, error)
		Reset()
	}
	first compress // the same with a cleared table
}

func kept() []keptEncoder {
	return []keptEncoder{
		{"1Old", "LZO_1_OLD_KEPT_ORACLE", new(Encoder1Old), CompressLinuxOld},
		{"1v15Old", "LZO_1_15_OLD_KEPT_ORACLE", new(Encoder1v15Old), Compress1v15Old},
		{"1Generic", "LZO_1_GENERIC_KEPT_ORACLE", new(Encoder1Generic), BuildGeneric.Compress1},
		{"1v15Generic", "LZO_1_15_GENERIC_KEPT_ORACLE", new(Encoder1v15Generic), BuildGeneric.Compress1v15},
	}
}

// sequence makes blocks of up to a size, each the same as, similar to or
// unrelated to the one before, of the same size, shorter or longer.
func sequence(seed, blocks, size int) (all []lzotest.Input) {
	r := lzotest.NewRNG(seed)
	var last []byte
	for i := range blocks {
		n := 1 + r.N(size)
		if r.N(3) == 0 {
			n = size
		}
		var fresh []byte
		switch r.N(6) {
		case 0:
			fresh = lzotest.Words(r, n)
		case 1:
			fresh = lzotest.Mixed(r, n)
		case 2:
			fresh = lzotest.Symbols(2+r.N(20))(r, n)
		case 3:
			fresh = lzotest.Fields(r, n)
		default:
			fresh = lzotest.GenerateTrigrams([]int{n}, r.N(1000), 1)[0].Data
		}
		b := fresh
		kind := r.N(8)
		switch kind {
		case 0: // the same
			b = last
		case 1: // shorter
			b = last[:r.N(len(last)+1)]
		case 2: // longer
			b = append(bytes.Clone(last), fresh...)
		case 3: // edited
			b = bytes.Clone(last)
			for range r.N(1 + len(b)/20) {
				b[r.N(len(b))] ^= byte(1 << r.N(8))
			}
		case 4: // moved
			b = append(bytes.Clone(fresh[:r.N(min(n, 9))]), last...)
		}
		b = b[:min(len(b), size)]
		all = append(all, lzotest.Input{Name: fmt.Sprintf("%d-%d-%d-kind%d", seed, size, i, kind), Data: b})
		if len(b) > 0 {
			last = b
		}
		if r.N(4) == 0 {
			tiny := lzotest.Symbols(1+r.N(3))(r, r.N(24))
			all = append(all, lzotest.Input{Name: fmt.Sprintf("%d-%d-%d-tiny", seed, size, i), Data: tiny})
		}
	}
	return all
}

// firstProbes has blocks of about the least size that is probed, each followed by
// one that has a match only with the entry that the probe at 4 left.
func firstProbes() (all []lzotest.Input) {
	for n := 12; n < 20; n++ {
		s := fmt.Sprintf("%c%cz", 'a'+n, 'A'+n)
		all = append(all,
			lzotest.Input{Name: fmt.Sprintf("probe-%d", n), Data: []byte("0123" + s + "1456789!#$%&()")[:n]},
			lzotest.Input{Name: fmt.Sprintf("probe-%d-next", n), Data: []byte("0123" + s + "2-+" + s + "1:;<=>?@[]^_{}~ ")})
	}
	return all
}

// leastScanned has blocks of about the least size that BuildGeneric scans, each
// followed by one that has a match only with the entry that the one before left at
// 8, where its own match passes over.
func leastScanned() (all []lzotest.Input) {
	for n := 30; n < 35; n++ {
		s := fmt.Sprintf("aa%c%c", 'a'+n-29, 'A'+n)
		all = append(all,
			lzotest.Input{Name: fmt.Sprintf("scanned-%d", n), Data: []byte("01234567" + s + "89!#$%&()*+,-./:;<=>?@[]")[:n]},
			lzotest.Input{Name: fmt.Sprintf("scanned-%d-next", n), Data: []byte("0123aaaa" + s + "89!#$%&()*" + s + "+,-./:;<=>?@[]^_{}~|")})
	}
	return all
}

var sequences = []struct {
	file string
	all  []lzotest.Input
}{
	{"kept-short.txt", append(sequence(1, 600, 100), firstProbes()...)},
	{"kept-pages.txt", sequence(2, 300, 4096)},
	{"kept-blocks.txt", sequence(3, 40, 256<<10)},
}

// Each line of a golden file is the name of a block and the starts of the SHA-256
// of what LZO1X-1 and 1(15) of LZO 2.04 write if each block of the file is at the
// same address and the table is kept. Those named generic are the same for the
// generic build of 2.06.
func TestKeptGolden(t *testing.T) {
	for _, s := range sequences {
		t.Run(s.file, func(t *testing.T) {
			var all []lzotest.Compressor
			for _, k := range kept() {
				all = append(all, lzotest.Compressor{Name: k.name, Compress: k.encoder.Compress, Oracle: k.oracle})
			}
			lzotest.Golden(t, all[:2], s.all, "testdata/"+s.file, *update)
			lzotest.Golden(t, all[2:], append(leastScanned(), s.all...), "testdata/generic-"+s.file, *update)
		})
	}
}

func TestKept(t *testing.T) {
	prefix := []byte("kept")
	for _, k := range kept() {
		for _, s := range sequences {
			var before [][]byte
			differ := false
			for i, in := range s.all {
				out := lzotest.Must(k.encoder.Compress(context.Background(), prefix, in.Data))
				if !bytes.HasPrefix(out, prefix) {
					t.Fatalf("%s: %s lost the start of dst", in.Name, k.name)
				}
				out = out[len(prefix):]
				if n := len(in.Data); len(out) > n+n/22+5 {
					t.Fatalf("%s: %s makes %d bytes from %d", in.Name, k.name, len(out), n)
				}
				if back, err := Decompress(nil, out, len(in.Data)); err != nil || !bytes.Equal(back, in.Data) {
					t.Fatalf("%s: %s does not round trip: %v", in.Name, k.name, err)
				}
				same := bytes.Equal(out, lzotest.Must(k.first(context.Background(), nil, in.Data)))
				if i == 0 && !same {
					t.Errorf("%s: %s differs from a cleared table", in.Name, k.name)
				}
				differ = differ || !same
				before = append(before, out)
			}
			if !differ {
				t.Errorf("%s: %s never differs from a cleared table", s.file, k.name)
			}
			k.encoder.Reset()
			for i, in := range s.all {
				if !bytes.Equal(lzotest.Must(k.encoder.Compress(context.Background(), nil, bytes.Clone(in.Data))), before[i]) {
					t.Fatalf("%s: %s differs after Reset", in.Name, k.name)
				}
			}
			for _, in := range s.all {
				k.encoder.Reset()
				if !bytes.Equal(lzotest.Must(k.encoder.Compress(context.Background(), nil, in.Data)), lzotest.Must(k.first(context.Background(), nil, in.Data))) {
					t.Errorf("%s: %s after Reset differs from a cleared table", in.Name, k.name)
				}
			}
			k.encoder.Reset()
		}
		lzotest.Allocations(t, lzotest.Compressor{Name: k.name, Compress: k.encoder.Compress}, Decompress)
	}
}

// TestKeptOracle takes the seed and the amount of work from LZO_SEED and
// LZO_SEEDS.
func TestKeptOracle(t *testing.T) {
	seed, _ := strconv.Atoi(os.Getenv("LZO_SEED"))
	seeds, _ := strconv.Atoi(os.Getenv("LZO_SEEDS"))
	for _, k := range kept() {
		t.Run(k.name, func(t *testing.T) {
			program := os.Getenv(k.oracle)
			if program == "" {
				t.Skip(k.oracle, "is not set")
			}
			blocks, wrong := 0, 0
			for s := range 60 * max(seeds, 1) {
				all := sequence(1000+seed+s, 100, []int{20, 60, 1000, 4096, 60000, 256 << 10}[s%6])
				k.encoder.Reset()
				for i, want := range lzotest.Oracle(t, all, program) {
					blocks++
					if !bytes.Equal(lzotest.Must(k.encoder.Compress(context.Background(), nil, all[i].Data)), want) {
						if wrong++; wrong <= 5 {
							t.Errorf("%s differs", all[i].Name)
						}
					}
				}
			}
			t.Logf("%s: %d blocks, %d wrong", k.name, blocks, wrong)
		})
	}
}
