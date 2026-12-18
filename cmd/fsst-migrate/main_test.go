package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/levmv/go-fsst"
	"github.com/levmv/go-fsst/internal/dict"
)

func TestMigrate(t *testing.T) {
	// Capture from v0.1.1. Sorting moves "bc" after "ba" even though it
	// appears earlier in the old dictionary.
	old := []byte("\x00\x00\x00\x00\x00\x01\x0a\x02abcacaaayabbcbbbobacacbay")
	want := []byte("GoFSST\x02\x00\x00\x00\x00\x00\x01\x0a\x02abcacaaayabbbbobabccacbay")
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	if err := os.WriteFile(src, old, 0600); err != nil {
		t.Fatal(err)
	}
	var before, after bytes.Buffer
	if err := run([]string{src, dst}, &before); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("migrated dictionary = %q, %v, want %q", got, err, want)
	}
	if _, err := fsst.NewDecompressor(got); err == nil {
		t.Fatal("v0.1 accepted a v2 dictionary")
	}
	if err := run([]string{dst}, &after); err != nil {
		t.Fatal(err)
	}
	a, b := strings.Fields(before.String()), strings.Fields(after.String())
	if len(a) == 0 || len(b) == 0 || len(a[0]) != 64 || a[0] != b[0] {
		t.Fatalf("fingerprints: %v and %v", a, b)
	}
	for _, args := range [][]string{{src, src}, {src, dst}, {dst, dst + ".again"}} {
		if err := run(args, io.Discard); err == nil {
			t.Fatalf("unexpected success: %v", args)
		}
	}
	if got, err := os.ReadFile(src); err != nil || !bytes.Equal(got, old) {
		t.Fatal("source changed")
	}
}

func TestVerifyAllCodes(t *testing.T) {
	for _, data := range [][]byte{fsst.Build(nil), fsst.Build([]string{"abcd", "def"}), append([]byte{0, 0, 0, 0, 0, 0, 0, 255}, make([]byte, 255)...)} {
		symbols, err := legacySymbols(data)
		if err != nil {
			t.Fatal(err)
		}
		encoded := dict.Encode(symbols)
		if err := verify(symbols, encoded); err != nil {
			t.Fatal(err)
		}
		if len(symbols) > 0 {
			symbols[len(symbols)-1][0] ^= 1
			if err := verify(symbols, encoded); err == nil {
				t.Fatal("accepted a changed code")
			}
		}
	}
}

func TestRejectMalformed(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "bad"), filepath.Join(dir, "out")
	for _, data := range [][]byte{nil, make([]byte, 9), {255, 0, 0, 0, 0, 0, 0, 0}} {
		if err := os.WriteFile(src, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{src, dst}, io.Discard); err == nil {
			t.Fatalf("accepted %x", data)
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Fatal("created output for invalid input")
		}
	}
}
