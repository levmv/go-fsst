package fsst

import (
	"bytes"
	"strings"
	"testing"
)

func TestBuildFrequentSymbols(t *testing.T) {
	// Both single and pair counts exceed the old int16 limit.
	for _, n := range []int{65536, 100000, 1000000} {
		input := strings.Repeat("a", n)
		dict := Build([]string{input})
		c, err := NewCompressor(dict)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(c.Compress([]byte(input))); got != n/MaxSymbolLength {
			t.Errorf("%d repeated bytes compressed to %d bytes, want %d", n, got, n/MaxSymbolLength)
		}
	}
}

func TestBuildTieOrder(t *testing.T) {
	data := strings.Fields("ab aa ac bo bb abc ay abc bc ba bc ca cb")
	want := []byte("GoFSST\x02\x00\x00\x00\x00\x00\x01\x0a\x02abcaaabacaybabbbcbocacbay")
	if got := Build(data); !bytes.Equal(got, want) {
		t.Fatalf("dictionary = %q, want %q", got, want)
	}
}

func BenchmarkBuild(b *testing.B) {
	for _, name := range []string{"urls", "city", "ruwiki", "chinese"} {
		b.Run(name, func(b *testing.B) {
			lines, n := readTestData(b, name)
			b.SetBytes(n)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = Build(lines)
			}
		})
	}
}
