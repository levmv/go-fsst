package fsst

import (
	"bytes"
	"errors"
	"testing"

	"github.com/levmv/go-fsst/internal/dict"
)

func TestMigratedCodes(t *testing.T) {
	// Fixed input and output of fsst-migrate from v0.1.2. The byte for "bc"
	// must remain 9, even though its position in the old file suggests 6.
	legacy := []byte("\x00\x00\x00\x00\x00\x01\x0a\x02abcacaaayabbcbbbobacacbay")
	migrated := []byte("GoFSST\x02\x00\x00\x00\x00\x00\x01\x0a\x02abcacaaayabbbbobabccacbay")
	plain := []byte("abaaacbobbabcayabcbcbabccacb")
	encoded := []byte{4, 2, 1, 7, 6, 0, 3, 0, 9, 8, 9, 10, 11}

	if _, err := NewCompressor(legacy); !errors.Is(err, ErrLegacyDictionary) {
		t.Errorf("legacy compressor: %v", err)
	}
	if _, err := NewDecompressor(legacy); !errors.Is(err, ErrLegacyDictionary) {
		t.Errorf("legacy decompressor: %v", err)
	}
	c, d := codecs(t, migrated)
	clear(migrated)
	if got := c.Compress(plain); !bytes.Equal(got, encoded) {
		t.Fatalf("encoded = %x, want %x", got, encoded)
	}
	if got, err := d.Decompress(encoded); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("decoded = %q, err = %v", got, err)
	}
}

func TestMigratedWriterOrder(t *testing.T) {
	// Both writers used the same v0.1 dictionary with 13 pairs and one
	// single byte, in file order "aaabacadaeafagahaiajakalbaa".
	// fsst-migrate from v0.1.2 captures a different order for each writer.
	const header = "GoFSST\x02\x00\x00\x00\x00\x00\x00\x0d\x01"
	plain := []byte("aaabaiak")
	for _, tc := range []struct {
		writer, payload string
		encoded         []byte
	}{
		{"go1.23.12", "agaaacadaeafabahakajaialbaa", []byte{1, 6, 10, 8}},
		{"go1.24.13", "agakacadaeafaiahabajaaalbaa", []byte{10, 8, 6, 1}},
	} {
		c, d := codecs(t, []byte(header+tc.payload))
		if got := c.Compress(plain); !bytes.Equal(got, tc.encoded) {
			t.Errorf("%s: encoded %x, want %x", tc.writer, got, tc.encoded)
		}
		if got, err := d.Decompress(tc.encoded); err != nil || !bytes.Equal(got, plain) {
			t.Errorf("%s: decoded %q, err %v, want %q", tc.writer, got, err, plain)
		}
	}
}

func TestEmptyDictionary(t *testing.T) {
	c, d := codecs(t, Build(nil))
	input := []byte{0, 255, 'a'}
	escaped := []byte{255, 0, 255, 255, 255, 'a'}
	if got := c.Compress(input); !bytes.Equal(got, escaped) {
		t.Fatalf("encoded %x", got)
	}
	if got, err := d.Decompress(escaped); err != nil || !bytes.Equal(got, input) {
		t.Fatalf("decoded %x, err %v", got, err)
	}
	for _, stream := range [][]byte{{0}, {255}, {255, 7, 255}, {255, 255, 1}} {
		if _, err := d.Decompress(stream); err == nil {
			t.Errorf("accepted malformed stream %x", stream)
		}
	}
}

func TestLongestBinarySymbol(t *testing.T) {
	var syms [][]byte
	for n := MaxSymbolLength; n > 0; n-- {
		syms = append(syms, make([]byte, n))
	}
	c, _ := codecs(t, dict.Encode(syms))
	for n := 1; n <= MaxSymbolLength; n++ {
		got := c.Compress(make([]byte, n))
		if len(got) != 1 || got[0] != byte(MaxSymbolLength-n) {
			t.Errorf("encoding %d NULs: %v", n, got)
		}
	}
}

func TestFullChain(t *testing.T) {
	// Callers can still use MaxSize with fixed-width length fields.
	const _ uint16 = MaxSize

	// All 255 entries share a three-byte prefix. Exercise both ends of a
	// collision chain, including code 254, and a miss at a record boundary.
	var syms [][]byte
	for i := 0; i < dict.MaxSymbols; i++ {
		syms = append(syms, []byte{255, 0, 255, 0, 0, 0, 0, byte(i)})
	}
	wire := dict.Encode(syms)
	if len(wire) != MaxSize {
		t.Fatalf("largest dictionary has %d bytes, MaxSize is %d", len(wire), MaxSize)
	}
	c, d := codecs(t, wire)
	input := bytes.Join(syms, nil)
	enc := c.Compress(input)
	if len(enc) != len(syms) {
		t.Fatalf("got %d codes", len(enc))
	}
	for i, b := range enc {
		if int(b) != i {
			t.Fatalf("code %d: got %d", i, b)
		}
	}
	if got, err := d.Decompress(enc); err != nil || !bytes.Equal(got, input) {
		t.Fatal("failed to decode full dictionary", err)
	}
	if got := c.Compress([]byte{255, 0, 255}); !bytes.Equal(got, []byte{255, 255, 255, 0, 255, 255}) {
		t.Errorf("partial match %x", got)
	}
}

func FuzzCodec(f *testing.F) {
	f.Add([]byte("abcd\x00abcd\x00\x00\x00"), []byte("abcd\x00abcd"))
	f.Add([]byte{0, 0, 0, 0, 255}, []byte{0, 255})
	f.Add([]byte{}, []byte{})
	f.Fuzz(func(t *testing.T, data, input []byte) {
		var symbols [][]byte
		for len(data) > 0 && len(symbols) < dict.MaxSymbols {
			n := min(len(data), 1+int(data[0])%MaxSymbolLength)
			symbols = append(symbols, data[:n])
			data = data[n:]
		}
		wire := dict.Encode(symbols)
		c, d := codecs(t, wire)
		encoded := c.Compress(input)
		// A round trip alone would miss suboptimal matches and changes in
		// the bytes of compressed keys. Check against a linear search too.
		if len(input) <= 256 {
			codes, err := dict.Parse(wire)
			if err != nil {
				t.Fatal(err)
			}
			if want := linearEncode(codes, input); !bytes.Equal(encoded, want) {
				t.Fatalf("encoded %x, want %x", encoded, want)
			}
		}
		if got, err := d.Decompress(encoded); err != nil || !bytes.Equal(input, got) {
			t.Fatalf("round trip: got %x, err %v", got, err)
		}
	})
}

func linearEncode(codes [][]byte, input []byte) []byte {
	var out []byte
	for len(input) > 0 {
		best, size := 0, 0
		for i, s := range codes {
			if len(s) > size && bytes.HasPrefix(input, s) {
				best, size = i, len(s)
			}
		}
		if size == 0 {
			out = append(out, escapeMarker, input[0])
			size = 1
		} else {
			out = append(out, byte(best))
		}
		input = input[size:]
	}
	return out
}
