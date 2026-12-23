// Copyright (c) 2026 William Floyd
// SPDX-License-Identifier: MIT

package lzotest

import (
	"bufio"
	"encoding/binary"
	"io"
	"os/exec"
	"testing"
)

// Oracle gives all inputs to one run of a program that reads and answers
// records.
func Oracle(t testing.TB, all []Input, name string, args ...string) [][]byte {
	t.Helper()
	return oracle(t, all, false, name, args...)
}

func oracle(t testing.TB, all []Input, dicts bool, name string, args ...string) [][]byte {
	t.Helper()
	cmd := exec.Command(name, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		w := bufio.NewWriter(stdin)
		for _, in := range all {
			if dicts {
				binary.Write(w, binary.LittleEndian, uint32(len(in.Dict)))
				w.Write(in.Dict)
			}
			binary.Write(w, binary.LittleEndian, uint32(len(in.Data)))
			w.Write(in.Data)
		}
		w.Flush()
		stdin.Close()
	}()
	r := bufio.NewReader(stdout)
	outs := make([][]byte, len(all))
	for i := range outs {
		if outs[i], err = Record(r); err != nil {
			t.Fatalf("answer %d of the oracle: %v", i, err)
		}
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	return outs
}

// Record reads [u32le n][n bytes].
func Record(r io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}
