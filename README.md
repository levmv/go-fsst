# go-fsst

A pure Go implementation of [Fast Static Symbol Table compression](https://www.vldb.org/pvldb/vol13/p2649-boncz.pdf)
for collections of short strings such as URLs, log entries and database keys.
Train one dictionary and reuse it to compress and decompress individual
records independently. Requires Go 1.21 or later and uses only the standard
library.

## Upgrading from v0.1

**Convert saved dictionaries before switching versions.** A v0.1 dictionary
can silently decode to different bytes across Go toolchains. Both v0.2
constructors return `fsst.ErrLegacyDictionary` for unversioned dictionaries.

Use [fsst-migrate from v0.1.2](MIGRATION.md) with the Go toolchain that
compressed the records. The converter preserves the meaning of every code,
so you can keep the compressed records and replace just the dictionary.

## Usage

```go
package main

import (
	"bytes"
	"fmt"
	"log"

	"github.com/levmv/go-fsst"
)

func main() {
	dict := fsst.Build([]string{
		"log_level=INFO, component=query_engine, status=success",
		"log_level=WARN, component=storage, status=retrying",
		"log_level=INFO, component=query_engine, status=failed",
	})

	compressor, err := fsst.NewCompressor(dict)
	if err != nil {
		log.Fatal(err)
	}
	decompressor, err := fsst.NewDecompressor(dict)
	if err != nil {
		log.Fatal(err)
	}

	original := []byte("log_level=INFO, component=storage, status=success")
	compressed := compressor.Compress(original)
	decoded, err := decompressor.Decompress(compressed)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(len(original), len(compressed), bytes.Equal(original, decoded))
	// Output: 49 10 true
}
```

Save the exact dictionary alongside your data. A different dictionary can
decode a record without reporting an error and still return incorrect bytes.
Both codecs copy the symbols during construction and can be shared across
goroutines. Inputs may contain arbitrary bytes, including NUL and 0xff.

## Dictionary format

Version 2 uses the seven-byte prefix `GoFSST\x02`, then eight unsigned
one-byte symbol counts for lengths 8 through 1, followed by the symbols in
those length groups. The counts sum to at most 255. The payload must
exactly match the declared lengths.

To assign codes, visit first bytes in ascending order. For each first byte,
take the matching symbols in their original file order. This puts longer
symbols first and preserves ties. Changing the order of tied symbols can
change the meaning of already compressed records.

Codes start at zero. Each code in a record expands to one symbol, except
0xff, which escapes the following literal byte. Compression chooses the
longest matching symbol and uses the first code for identical matches.
