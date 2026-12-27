# Jsonetto

Jsonetto is a Go library for JSON that keeps what `encoding/json` discards. Member
order survives a decode and a re-encode, unknown members can be kept instead of
dropped, and numbers keep the lexeme they arrived with. A small command-line tool
is included for formatting a document from a shell.

It is for services that have to round-trip a document without quietly rewriting
it: configuration editors, API gateways, audit logs and anything that signs or
diffs JSON.

## What it does

- **Ordered objects.** An ordered object, `Object[V]`, holds members in
  insertion order with O(1) average lookup, and implements the JSON v2
  streaming interfaces.
- **Typed documents.** A typed document, `DecodeDocument[T]`, reads a Go struct
  out of an object and `Marshal` writes it back, keeping every member the struct
  did not name and every member it did name in the order the source had them.
- **Explicit policies.** An unknown policy rejects, retains or discards a member
  the struct does not name. An order policy preserves, declares, sorts or applies
  a custom permutation.
- **Canonicalization, when asked.** `Canonicalize` implements RFC 8785 as its own
  operation, so canonical output does not cost the decoded document its order.
- **Lossless editing.** `ParsePointer` reads an RFC 6901 pointer and
  `Pointer.Resolve` returns the exact bytes at that location, keeping the source
  spelling and number lexeme. `ApplyPatch` applies an RFC 6902 operation array
  and rewrites only the spans it edits. Both are recorded in
  [ADR 0002](adr/0002-lossless-editing.md).
- **JSONC editing.** `ApplyPatchJSONC` applies the same patches to a file with
  comments and trailing commas, and keeps them. `StandardizeJSONC` turns such a
  file into standard JSON for reading. The comment rules are in
  [ADR 0003](adr/0003-jsonc-editing.md).

## How a document moves through it

```mermaid
flowchart LR
  In[JSON bytes] --> Decode[DecodeDocument]
  Decode --> Doc[Document T]
  Doc --> Edit[Edit the Go struct]
  Edit --> Marshal[Marshal]
  Marshal --> Out[JSON bytes with source order and lexemes kept]
  Doc -.->|Canonicalize| Canon[RFC 8785 bytes]
```

Decoding keeps the source, editing works on the struct, and marshalling writes
the document back without reordering what it did not change. Canonicalization is
a separate read of the same document.

## Install

```bash
go get github.com/concertalis/jsonetto
```

Jsonetto requires Go 1.27.

## Use it

```go
var out jsonetto.Object[any]
if err := jsonv2.Unmarshal([]byte(`{"b":1,"a":2}`), &out); err != nil {
	return err
}
// out.Keys() == ["b", "a"]
```

## Benchmarks

`docs/benchmarks.md` carries the measured numbers. Lookup beats a plain map at
roughly 5.7 ns with zero allocations, and append, marshal and unmarshal are
slower than a map. The library exists for the order and the preserved lexemes,
not for winning every row.

## Development

Use Drun as the project entrypoint:

```bash
xdrun --list
xdrun ci
```

The CI task checks formatting, static analysis, linting, tests, builds, security,
vulnerabilities, and this documentation site.
