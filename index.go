package fsst

import "encoding/binary"

// Singles default to literal codes 0..255. Multi-byte symbols are in
// chains keyed by the first two or three bytes. Links are wire codes
// plus one, leaving zero as the end of a chain.
type symbolIndex struct {
	single      [NumSymbols]uint16
	pairs, long [1 << bucketBits]byte
	entries     [NumSymbols]match
}

type match struct {
	word, mask   uint64
	length, next byte
}

const bucketBits = 11

func bucket(prefix uint32) uint32 {
	return prefix * 2654435761 >> (32 - bucketBits)
}

func (idx *symbolIndex) init(syms [][]byte) {
	*idx = symbolIndex{}
	for i := range idx.single {
		idx.single[i] = uint16(i)
	}
	// Prepend in reverse order so a longer match always wins, even
	// when the hash collides or the dictionary contains duplicates.
	for j := len(syms) - 1; j >= 0; j-- {
		sym := syms[j]
		if len(sym) == 1 {
			idx.single[sym[0]] = uint16(j) + NumSymbols
			continue
		}
		word := loadWord(sym)
		var head *byte
		if len(sym) == 2 {
			head = &idx.pairs[bucket(uint32(word))]
		} else {
			head = &idx.long[bucket(uint32(word)&0xffffff)]
		}
		idx.entries[j+1] = match{
			word:   word,
			mask:   ^uint64(0) >> (8 * (MaxSymbolLength - len(sym))),
			length: byte(len(sym)),
			next:   *head,
		}
		*head = byte(j + 1)
	}
}

// Load up to eight bytes, little-endian. For tails of 2..7 bytes the
// two reads can overlap but neither goes past the end of text.
func loadWord(text []byte) uint64 {
	n := len(text)
	if n >= MaxSymbolLength {
		return binary.LittleEndian.Uint64(text)
	}
	if n >= 4 {
		return uint64(binary.LittleEndian.Uint32(text)) | uint64(binary.LittleEndian.Uint32(text[n-4:]))<<uint((n-4)*8)
	}
	return uint64(binary.LittleEndian.Uint16(text)) | uint64(text[n-1])<<uint((n-1)*8)
}

func (idx *symbolIndex) findLongestSymbol(text []byte) (uint16, int) {
	if len(text) >= 2 {
		word := loadWord(text)
		if len(text) >= 3 {
			for i := idx.long[bucket(uint32(word)&0xffffff)]; i != 0; {
				m := &idx.entries[i]
				// A longer symbol ending in NUL must not match a shorter tail.
				if word&m.mask == m.word && int(m.length) <= len(text) {
					return uint16(i) + (NumSymbols - 1), int(m.length)
				}
				i = m.next
			}
		}
		for i := idx.pairs[bucket(uint32(word)&0xffff)]; i != 0; {
			m := &idx.entries[i]
			if uint16(word) == uint16(m.word) {
				return uint16(i) + (NumSymbols - 1), 2
			}
			i = m.next
		}
	}
	return idx.single[text[0]], 1
}
