// Package dict implements version 2 of the go-fsst dictionary format.
//
// Format: 5-byte prefix "FSST\x02", followed by 8 one-byte symbol counts
// for lengths 8 down to 1 (summing to at most 255), followed by the symbol
// bytes in those length groups with no trailing data.
//
// Codes start at 0 (0xff is reserved for escaping a literal byte). Codes are
// assigned by ascending first byte, preserving file order within each bucket
// (longer symbols first, ties preserved).
package dict

import (
	"errors"
	"fmt"
)

const (
	MaxSymbolLength = 8
	MaxSymbols      = 255
	magic           = "FSST"
	version         = 2
	prefixSize      = 5 // Four magic bytes and one version byte. Keep untyped for fsst.MaxSize.
	headerSize      = prefixSize + MaxSymbolLength
	MaxSize         = headerSize + MaxSymbols*MaxSymbolLength
)

// ErrLegacy identifies a structurally valid, unversioned v0.1 dictionary.
var ErrLegacy = errors.New("fsst: unversioned v0.1 dictionary (use fsst-migrate from v0.1.3 with the Go version that compressed the data)")

// Encode groups symbols by decreasing length. The caller supplies at most
// MaxSymbols nonempty symbols, each up to MaxSymbolLength bytes. The order
// within a (first byte, length) group determines the codes and must survive.
func Encode(symbols [][]byte) []byte {
	size := headerSize
	for _, s := range symbols {
		size += len(s)
	}
	out := make([]byte, headerSize, size)
	copy(out, magic)
	out[len(magic)] = version
	for n := MaxSymbolLength; n > 0; n-- {
		for _, s := range symbols {
			if len(s) == n {
				out[headerSize-n]++
				out = append(out, s...)
			}
		}
	}
	return out
}

// Count validates a length histogram and its payload. The v0.1 dictionaries
// and the body of v2 dictionaries have the same physical layout.
func Count(body []byte) (int, error) {
	if len(body) < MaxSymbolLength {
		return 0, errors.New("fsst: truncated dictionary header")
	}
	count, size := 0, MaxSymbolLength
	for i, n := range body[:MaxSymbolLength] {
		count += int(n)
		size += int(n) * (MaxSymbolLength - i)
	}
	if count > MaxSymbols {
		return 0, fmt.Errorf("fsst: too many symbols (%d)", count)
	}
	if len(body) != size {
		return 0, fmt.Errorf("fsst: invalid dictionary size (got %d, want %d)", len(body), size)
	}
	return count, nil
}

// Parse returns symbols in code order. The returned slices alias data.
func Parse(data []byte) ([][]byte, error) {
	if len(data) < len(magic) || string(data[:len(magic)]) != magic {
		if _, err := Count(data); err == nil {
			return nil, ErrLegacy
		}
		return nil, errors.New("fsst: invalid dictionary header")
	}
	if len(data) == len(magic) {
		return nil, errors.New("fsst: missing dictionary version")
	}
	if data[len(magic)] != version {
		return nil, fmt.Errorf("fsst: unsupported dictionary version %d", data[len(magic)])
	}
	body := data[prefixSize:]
	count, err := Count(body)
	if err != nil {
		return nil, err
	}
	// Stable counting sort by first byte. Within each bucket the file
	// already lists longer matches first and preserves the order of ties.
	hist := body[:MaxSymbolLength]
	var next [256]int
	pos := headerSize
	for i, n := range hist {
		for j := 0; j < int(n); j++ {
			next[data[pos]]++
			pos += MaxSymbolLength - i
		}
	}
	start := 0
	for b, n := range next {
		next[b] = start
		start += n
	}
	symbols := make([][]byte, count)
	pos = headerSize
	for i, n := range hist {
		for j := 0; j < int(n); j++ {
			first := data[pos]
			end := pos + MaxSymbolLength - i
			symbols[next[first]] = data[pos:end:end]
			next[first]++
			pos = end
		}
	}
	return symbols, nil
}
