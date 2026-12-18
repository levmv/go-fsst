package fsst

import (
	"bytes"
	"slices"

	"github.com/levmv/go-fsst/internal/dict"
)

const (
	SampleTarget = 1 << 14
	SampleMax    = 1 << 15
	SampleLine   = 512
)

// Build trains a versioned dictionary from sample strings. It never forms
// symbols across record boundaries. An empty sample produces a valid
// dictionary that encodes every input byte as an escaped literal.
func Build(text []string) []byte {
	var b builder
	var literals [NumSymbols]byte
	for i := range literals {
		literals[i] = byte(i)
		b.symbols[i] = literals[i : i+1 : i+1]
	}

	var symbols [][]byte
	for fraction := 8; fraction <= 128; fraction += 30 {
		b.index.init(symbols)
		b.count(text, fraction)
		symbols = b.selectSymbols()
		if fraction == 128 {
			break
		}

		// Keep gain order among equal-length matches during training.
		// The order determines how tied candidates enter the next heap.
		slices.SortStableFunc(symbols, func(a, b []byte) int {
			if a[0] != b[0] {
				return int(a[0]) - int(b[0])
			}
			return len(b) - len(a)
		})
		copy(b.symbols[NumSymbols:], symbols)
		clear(b.single[:])
	}

	// Training is over. Canonicalize ties for new dictionaries only.
	// Migrated dictionaries must retain the writer's original tie order.
	slices.SortFunc(symbols, bytes.Compare)
	return dict.Encode(symbols)
}

// Codes below NumSymbols represent raw bytes, the rest represent matches.
// Allocate pair counters only for observed prefixes and reuse the rows.
type builder struct {
	index      symbolIndex
	symbols    [2 * NumSymbols][]byte
	single     [2 * NumSymbols]int64
	pairs      [2 * NumSymbols]*[2 * NumSymbols]int64
	candidates priorityQueue
}

func (b *builder) count(text []string, fraction int) {
	for i, str := range text {
		// Grow the same deterministic sample each round, ending with all rows.
		h := uint64(i) * 2971215073
		if len(str) == 0 || int((h^(h>>15))&127) > fraction {
			continue
		}
		input := []byte(str)
		prev, n := b.index.findLongestSymbol(input)
		b.single[prev]++
		for n < len(input) {
			input = input[n:]
			code, size := b.index.findLongestSymbol(input)
			b.single[code]++
			row := b.pairs[prev]
			if row == nil {
				row = new([2 * NumSymbols]int64)
				b.pairs[prev] = row
			}
			row[code]++
			prev, n = code, size
		}
	}
}

func (b *builder) selectSymbols() [][]byte {
	pq := b.candidates[:0]
	for first, count := range b.single {
		if count == 0 {
			continue
		}
		n := len(b.symbols[first])
		gain := int64(n) * count
		if n == 1 {
			// Prefer common single bytes to reduce the cost of escaping.
			gain *= 8
		}
		pq.push(Item{gain, int16(first), -1})
		row := b.pairs[first]
		if row == nil {
			continue
		}
		for second, freq := range row[:] {
			if freq == 0 {
				continue
			}
			length := n + len(b.symbols[second])
			if length <= MaxSymbolLength {
				pq.push(Item{int64(length) * freq, int16(first), int16(second)})
			}
		}
		clear(row[:])
	}
	b.candidates = pq

	// Materialize only the winning pairs in a shared byte buffer.
	winners := make([][]byte, min(len(pq), dict.MaxSymbols))
	data := make([]byte, 0, len(winners)*MaxSymbolLength)
	for i := range winners {
		item := pq.pop()
		s := b.symbols[item.first]
		if item.second >= 0 {
			start := len(data)
			data = append(data, s...)
			data = append(data, b.symbols[item.second]...)
			s = data[start:len(data):len(data)]
		}
		winners[i] = s
	}
	return winners
}
