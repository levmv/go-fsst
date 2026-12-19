# go-fsst

Pure Go implementation of the [FSST](https://www.vldb.org/pvldb/vol13/p2649-boncz.pdf) compression algorithm, with no external dependencies.
Train a shared dictionary once, then compress and decompress individual strings independently.

> **Upgrading from v0.1:** v0.3 rejects unversioned v0.1 dictionaries (`ErrLegacyDictionary`). See [MIGRATION.md](MIGRATION.md) to convert saved dictionaries without recompressing existing data.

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

`Compressor` and `Decompressor` are safe for concurrent use and handle arbitrary byte slices (including NUL and `0xff`).
