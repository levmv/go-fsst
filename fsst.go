// Package fsst compresses short byte strings such as URLs or log records
// using a shared Fast Static Symbol Table (FSST). Each compressed string
// can be decoded independently with the dictionary that encoded it.
//
// Use [Build] to train a dictionary, then reuse a [Compressor] and a
// [Decompressor] across records. Keep the serialized dictionary alongside
// stored records. Retraining can change code assignments.
//
// Version 0.2 reads versioned dictionaries only. To convert a v0.1
// dictionary, run cmd/fsst-migrate from v0.1.2 with the Go toolchain that
// compressed the records. See MIGRATION.md for details.
//
// The algorithm is described in "FSST: Fast Random Access String Compression"
// by Peter Boncz, Viktor Leis and Thomas Neumann
// (https://www.vldb.org/pvldb/vol13/p2649-boncz.pdf).
package fsst

import (
	"errors"
	"fmt"
	"math"

	"github.com/levmv/go-fsst/internal/dict"
)

const (
	// MaxSymbolLength is the longest byte sequence a code can represent.
	MaxSymbolLength = dict.MaxSymbolLength
	// NumSymbols includes the reserved escape code.
	NumSymbols = dict.MaxSymbols + 1
	// MaxSize is the largest serialized dictionary in bytes, including its header.
	MaxSize = dict.MaxSize
)

const escapeMarker byte = 0xff

// ErrLegacyDictionary signals an unversioned v0.1 dictionary that must be
// converted with the writer's toolchain before use.
var ErrLegacyDictionary = dict.ErrLegacy

// Compressor encodes strings using a fixed dictionary. It is safe for
// concurrent use after construction.
type Compressor struct {
	table *symbolIndex
}

// NewCompressor loads a dictionary from [Build] or fsst-migrate.
// It returns [ErrLegacyDictionary] for an unversioned v0.1 dictionary.
func NewCompressor(data []byte) (*Compressor, error) {
	syms, err := dict.Parse(data)
	if err != nil {
		return nil, err
	}
	c := &Compressor{table: new(symbolIndex)}
	c.table.init(syms)
	return c, nil
}

// Compress encodes a byte slice using the compressor's dictionary and
// returns the compressed result.
func (c *Compressor) Compress(input []byte) []byte {
	compressed := make([]byte, 0, len(input)/2)

	for len(input) > 0 {
		code, n := c.table.findLongestSymbol(input)
		if code < NumSymbols {
			compressed = append(compressed, escapeMarker, input[0])
		} else {
			compressed = append(compressed, byte(code-NumSymbols))
		}
		input = input[n:]
	}
	return compressed
}

// Decompressor decodes strings using a fixed dictionary. It is safe for
// concurrent use after construction.
type Decompressor struct {
	data [NumSymbols][MaxSymbolLength]byte
	lens [NumSymbols]byte
}

// NewDecompressor loads a dictionary from [Build] or fsst-migrate.
// It returns [ErrLegacyDictionary] for an unversioned v0.1 dictionary.
func NewDecompressor(data []byte) (*Decompressor, error) {
	syms, err := dict.Parse(data)
	if err != nil {
		return nil, err
	}

	d := Decompressor{}

	for i, sym := range syms {
		d.lens[i] = byte(len(sym))
		copy(d.data[i][:], sym)
	}
	return &d, nil
}

// Decompress decodes a record. It rejects undefined codes and incomplete
// escapes. It cannot detect a valid code from a different dictionary.
func (d *Decompressor) Decompress(input []byte) ([]byte, error) {
	var outputSize uint64
	var scanPos uint
	for scanPos < uint(len(input)) {
		code := input[scanPos]
		if code == escapeMarker {
			if scanPos+1 >= uint(len(input)) {
				return nil, errors.New("malformed input, stream ends with an escape code")
			}
			outputSize++
			scanPos += 2 // Skip escape marker and literal byte
		} else {
			ln := uint64(d.lens[code])
			if ln == 0 {
				return nil, fmt.Errorf("malformed input: symbol code %d does not exist in dictionary", code)
			}
			outputSize += ln
			scanPos++
		}
	}

	if outputSize == 0 {
		return []byte{}, nil
	}
	// Store a full word per symbol. The next store overwrites any
	// padding. Reserve space for the last store and hide it from callers.
	const padding = MaxSymbolLength - 1
	if outputSize > math.MaxInt-padding {
		return nil, errors.New("decompressed output too large")
	}
	output := make([]byte, int(outputSize)+padding)

	var pos, dst uint

	for pos < uint(len(input)) {
		code := input[pos]
		if code == escapeMarker {
			output[dst] = input[pos+1]
			dst++
			pos += 2
		} else {
			symLen := uint(d.lens[code])
			copy(output[dst:dst+MaxSymbolLength], d.data[code][:])
			dst += symLen
			pos++
		}
	}
	return output[:outputSize:outputSize], nil
}
