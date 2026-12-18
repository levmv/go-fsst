package dict

import (
	"bytes"
	"slices"
	"testing"
)

func FuzzParse(f *testing.F) {
	f.Add(Encode(nil))
	f.Add(Encode([][]byte{[]byte("ab"), []byte("a"), []byte("b"), []byte("aa")}))
	f.Add([]byte("GoFSST\x02"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		codes, err := Parse(data)
		if err != nil {
			return
		}
		again, err := Parse(Encode(codes))
		if err != nil || !slices.EqualFunc(codes, again, bytes.Equal) {
			t.Fatalf("repacking changed the code table: %q, %q, %v", codes, again, err)
		}
	})
}
