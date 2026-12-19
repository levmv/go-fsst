package dict

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func TestWireOrder(t *testing.T) {
	// Equal-length ties deliberately disagree with lexicographic order.
	codes := [][]byte{[]byte("abz"), []byte("az"), []byte("aa"), []byte("a"), []byte("b0"), {255}}
	wire := []byte("FSST\x02\x00\x00\x00\x00\x00\x01\x03\x02abzazaab0a\xff")
	if got := Encode(codes); !bytes.Equal(got, wire) {
		t.Fatalf("encoded %x, want %x", got, wire)
	}
	got, err := Parse(wire)
	if err != nil || !slices.EqualFunc(got, codes, bytes.Equal) {
		t.Fatalf("parsed %q, %v, want %q", got, err, codes)
	}
}

func TestDictionaryBounds(t *testing.T) {
	for _, n := range []int{0, 1, MaxSymbols} {
		codes := make([][]byte, n)
		for i := range codes {
			codes[i] = []byte{255, 0, 0, 0, 0, 0, 0, byte(i)}
		}
		wire := Encode(codes)
		got, err := Parse(wire)
		if err != nil || !slices.EqualFunc(got, codes, bytes.Equal) {
			t.Fatalf("parse %d codes: %q, %v", n, got, err)
		}
	}
}

func TestBadDictionary(t *testing.T) {
	valid := Encode([][]byte{[]byte("ab"), []byte("a")})
	for n := 0; n < len(valid); n++ {
		if _, err := Parse(valid[:n]); err == nil {
			t.Fatalf("accepted truncation at byte %d", n)
		}
	}
	tooMany := append([]byte("FSST\x02\x00\x00\x00\x00\x00\x00\x01\xff"), make([]byte, 257)...)
	unknown := bytes.Clone(valid)
	unknown[len(magic)]++
	for _, data := range [][]byte{tooMany, unknown, append(valid, 0)} {
		if _, err := Parse(data); err == nil || errors.Is(err, ErrLegacy) {
			t.Errorf("unexpected result for malformed dictionary: %v", err)
		}
	}
	if _, err := Parse(valid[prefixSize:]); !errors.Is(err, ErrLegacy) {
		t.Errorf("legacy dictionary: got %v, want ErrLegacy", err)
	}
}
