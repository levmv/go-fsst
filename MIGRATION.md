# Migrating persisted records from v0.1

**Use the Go toolchain that compressed the records.** The v0.1 codec sorts
symbols when it opens a dictionary. The order of ties depends on the Go
implementation of `sort.Slice`. Go 1.23 and 1.24 can decode the same record
and dictionary differently without returning an error.

A v0.1 dictionary does not identify the toolchain or store the order of
ties. The migration command captures the mapping used by the toolchain
that built the command. The new dictionary preserves the codes, so the
compressed records can stay in place.

## 1. Identify the writer

Keep the original dictionary and records. Check the build history of
programs that called `Compress`. For an archived binary, `go version -m`
includes its Go version. The program that trained the dictionary may have
used a different version.

Give the converter the exact bytes returned by `Build`. If you stored a
v0.1 dictionary in a fixed-size field, extract the dictionary first.
The v0.1 reader ignored trailing bytes, but the converter rejects them.
For a valid v0.1 header, the length in bytes is eight plus the sum of
`int(header[i]) * (8 - i)` for indices 0 through 7. Check the length
against the field size. Trimming trailing zeros can remove symbol data.

Run the v0.1.2 tool with the writer's Go version. The commands below use
Go 1.23.12 as an example. Check the Go version printed by the tool.

```sh
export GOTOOLCHAIN=go1.23.12
go run github.com/levmv/go-fsst/cmd/fsst-migrate@v0.1.2 original.dict
```

With a local checkout of v0.1.2, substitute `go run ./cmd/fsst-migrate`
for the versioned command.

The fingerprint is SHA-256 over the symbols in code order, each preceded
by its one-byte length. Compare fingerprints for the **same file** under
each writer toolchain. Matching fingerprints mean those writers agree on
all code assignments. If they differ, separate records by writer and
migrate each mapping independently. If the writer is unknown, check
against independent originals or checksums before choosing a mapping.
Re-encoding decoded text can reproduce the original compressed bytes
even when the text is wrong.

## 2. Convert the dictionary

```sh
go run github.com/levmv/go-fsst/cmd/fsst-migrate@v0.1.2 original.dict portable.dict
go run github.com/levmv/go-fsst/cmd/fsst-migrate@v0.1.2 portable.dict
```

The command verifies every code against the v0.1 decoder before creating
the output file. It refuses to overwrite an existing file. Both commands
should print the same fingerprint. Rebuilding the dictionary from training
samples can assign different codes to existing data.

## 3. Switch readers and writers

Use the converted dictionary with go-fsst v0.2.0. Keep separate files for
old and new binaries during the transition. The v0.1 codec cannot open the
new dictionary, and the v0.2 codec rejects unversioned dictionaries.

Check known records and any lookups that use compressed keys. The new
dictionary is seven bytes longer. The maximum serialized size
(`fsst.MaxSize`) increases from 2,048 to 2,055 bytes. Update any fixed
buffers, external length fields, checksums or file identifiers that
refer to the serialized dictionary.
