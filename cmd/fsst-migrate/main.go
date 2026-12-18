// Command fsst-migrate captures the v0.1 code assignments of this Go
// toolchain and writes a portable v2 dictionary for go-fsst v0.2.
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/levmv/go-fsst"
	"github.com/levmv/go-fsst/internal/dict"
)

const usage = `usage: fsst-migrate INPUT [OUTPUT]

With INPUT alone, print the SHA-256 fingerprint of the code assignments.
With OUTPUT, convert a v0.1 dictionary to v2 and verify every code before
creating a new file. Run with the Go toolchain that compressed the records.
Using the wrong toolchain may preserve an incorrect mapping.`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if len(args) < 1 || len(args) > 2 {
		return errors.New(usage)
	}
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(dict.MaxSize)+1))
	if err != nil {
		return err
	}

	symbols, err := dict.Parse(data)
	legacy := errors.Is(err, dict.ErrLegacy)
	if legacy {
		symbols, err = legacySymbols(data)
	}
	if err != nil {
		return err
	}
	if len(args) == 2 {
		if !legacy {
			return errors.New("fsst-migrate: input is already a v2 dictionary")
		}
		encoded := dict.Encode(symbols)
		if err := verify(symbols, encoded); err != nil {
			return err
		}
		if err := writeNew(args[1], encoded); err != nil {
			return err
		}
	}

	h := sha256.New()
	for _, s := range symbols {
		h.Write([]byte{byte(len(s))})
		h.Write(s)
	}
	_, err = fmt.Fprintf(out, "%x  %s  (%d symbols, %s)\n", h.Sum(nil), args[0], len(symbols), runtime.Version())
	return err
}

// Ask the actual v0.1 decoder for each assignment. A different sort,
// even with the same comparator, can silently change the wire codes.
func legacySymbols(data []byte) ([][]byte, error) {
	count, err := dict.Count(data)
	if err != nil {
		return nil, err
	}
	d, err := fsst.NewDecompressor(data)
	if err != nil {
		return nil, err
	}
	symbols := make([][]byte, count)
	for i := range symbols {
		symbols[i], err = d.Decompress([]byte{byte(i)})
		if err != nil {
			return nil, fmt.Errorf("decode symbol %d: %w", i, err)
		}
	}
	return symbols, nil
}

func verify(want [][]byte, data []byte) error {
	got, err := dict.Parse(data)
	if err != nil {
		return err
	}
	if len(got) != len(want) {
		return errors.New("fsst-migrate: symbol count changed")
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			return fmt.Errorf("fsst-migrate: code %d changed", i)
		}
	}
	return nil
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
