# Jsonetto

**Documentation:** <https://concertalis.github.io/jsonetto/> — guides, the public contract ADR and the API reference.

Order-preserving JSON serialization, typed round-trip documents and optional lossless editing on top of encoding/json/v2.

> **Status: v0.3.0.** Ordered objects and typed documents follow the v0.1.0
> contract in [ADR 0001](docs/adr/0001-public-contract.md). RFC 6901 pointer
> resolution and RFC 6902 patch application are the lossless-editing addition
> recorded in [ADR 0002](docs/adr/0002-lossless-editing.md), and
> [ADR 0003](docs/adr/0003-jsonc-editing.md) extends patching to JSONC.

## Module

```text
github.com/concertalis/jsonetto
```

## Usage

The snippets below are excerpts of [example_test.go](example_test.go), which holds
the compilable, output-checked versions. They assume the root package is imported
as `jsonetto`, `encoding/json/v2` as `json` and `encoding/json/jsontext` as
`jsontext`.

`Object` keeps member order, spelling and number lexemes. `Set` replaces a value
in place and `InsertBefore` puts a new member beside an existing one:

```go
obj := jsonetto.NewObject[string]()
if err := obj.Set("name", "Concertalis"); err != nil {
	panic(err)
}
if err := obj.Set("version", "1.0.0"); err != nil {
	panic(err)
}
if err := obj.InsertBefore("version", "author", "Phillarmonic"); err != nil {
	panic(err)
}

out, err := json.Marshal(obj)
// {"name":"Concertalis","author":"Phillarmonic","version":"1.0.0"}
```

`DecodeDocument` reads one JSON object into a Go type and retains the source
order. Under `UnknownRetain` a member the type does not name is kept as raw
bytes and written back:

```go
type Server struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

data := []byte(`{"port":8080,"host":"localhost","tls":true}`)
doc, err := jsonetto.DecodeDocument[Server](data, jsonetto.DecodeOptions{
	Unknown: jsonetto.UnknownRetain,
})
doc.Value.Host = "example.internal"

out, err := jsonetto.Marshal(doc)
```

`Canonicalize` is the separate RFC 8785 operation. It sorts members, minimises
escaping and rewrites numbers as IEEE 754 doubles, so a lexeme beyond ±2^53 can
lose precision; that is the standard, not the lexeme-preserving document path.

```go
out, err := jsonetto.Canonicalize([]byte(`{ "b" : 2, "a" : 1.0 }`))
// {"a":1,"b":2}
```

`ParsePointer` reads an RFC 6901 pointer, and `Pointer.Resolve` returns the exact
bytes at that location without re-encoding the document:

```go
document := jsontext.Value(`{"servers":[{"host":"a.internal","weight":1.50}]}`)
pointer, err := jsonetto.ParsePointer("/servers/0/weight")
weight, err := pointer.Resolve(document)
// weight is the source bytes of that member, lexeme intact: 1.50
```

`ApplyPatch` applies an RFC 6902 operation array and rewrites only the spans it
touches, so the rest of the document keeps its exact bytes:

```go
document := jsontext.Value(`{ "name": "Concertalis", "tags": ["json"] }`)
patch := jsontext.Value(`[{"op":"add","path":"/tags/-","value":"ordered"}]`)
out, err := jsonetto.ApplyPatch(document, patch)
// { "name": "Concertalis", "tags": ["json","ordered"] }
```

`ApplyPatchJSONC` applies the same patches to JSONC, the commented JSON many
editors use for configuration. Comments and trailing commas outside the edit stay:

```go
document := []byte(`{
  "docs": "docs-mcp", // read only
}`)
patch := jsontext.Value(`[{"op":"add","path":"/search","value":"search-mcp"}]`)
out, err := jsonetto.ApplyPatchJSONC(document, patch)
// {
//   "docs": "docs-mcp", // read only
//   "search": "search-mcp",
// }
```

To read a JSONC file, pass it through `StandardizeJSONC` first.
[ADR 0003](docs/adr/0003-jsonc-editing.md) lists which comments an edit removes.

Complete, output-checked examples live in [example_test.go](example_test.go) and
run under `go test`:

```bash
go test -run Example -v .
```

## What Jsonetto does and does not do

- **Does** preserve object representation: member order, spelling and number
  lexemes. That is not a semantic rule; RFC 8259 objects stay unordered.
- **Does** reconcile a typed value with the source it was decoded from. A field
  present in the source keeps its position, an added field is appended, a
  removed field is never resurrected.
- **Does not** reformat the whole document. `Marshal` renders the typed value,
  while `ApplyPatch` under [ADR 0002](docs/adr/0002-lossless-editing.md) rewrites
  only the addressed span and keeps every other byte, including a patch with no
  operations, which returns the input unchanged.
- **Does not** add a dependency. The module imports only the standard library.

## Place in the ecosystem

| | |
|---|---|
| Layer | foundation |
| Umbrella milestone | M2 |
| Ecosystem dependencies | none |
| Optional adapters | none |
| Used by | `config`, `openapi` |

Releases independently once its own gates pass. Build on public JSON v2 and jsontext APIs; fork only with measured need.

Every Concertalis component works without the framework distribution, an LLM,
MCP, a network connection or telemetry.

## Conformance

The `conformance` package holds checks an adapter can run against its own types.
`conformance.All` verifies the ordered object, document and canonicalization
contracts, and `conformance.RoundTrip` proves that a caller's type survives the
typed-document round trip with the source order intact.

## Development

```bash
xdrun ci
```

## License

BSD-3-Clause. See [LICENSE](LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.
