# ADR 0003: Editing JSONC without losing comments

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** Phillarmonic Software
- **Scope:** the JSONC surface released in v0.3.0
- **Sources:** RFC 6902, ADR 0002

## Context

Editors and coding agents keep their configuration in JSONC: JSON with `//` and
`/* */` comments and trailing commas. A tool that adds one entry to such a file
has to remove the comments before it can parse it, and then writes the file back
without them. `mcpinstall` does this today.

ADR 0002 already edits standard JSON by rewriting only the spans an operation
touches. JSONC needs the same operation on a document that `jsontext` cannot
parse, and a rule for which comments an edit removes.

## Decision

```go
func StandardizeJSONC(data []byte) (jsontext.Value, error)

func ApplyPatchJSONC(document []byte, patch jsontext.Value) ([]byte, error)
```

A JSONC document is `[]byte`, not `jsontext.Value`, because it is not valid JSON
and code that accepts a `jsontext.Value` may assume it is.

### 1. StandardizeJSONC

`StandardizeJSONC` replaces each comment byte and each trailing comma with a
space. The result has the same length as the input, so an offset or line number
in one names the same place in the other. It is the read path: decode the result,
or pass it to `Pointer.Resolve`.

A line comment ends at `\n` or `\r`. A comma is a trailing comma only when it
follows a value, so `[,]` and `[1,,]` stay invalid. Nothing else beyond standard
JSON is accepted: no single quotes, unquoted names or hexadecimal numbers.

### 2. ApplyPatchJSONC

`ApplyPatchJSONC` takes the same patch as `ApplyPatch`, applies it as one unit and
returns the same errors, with `Op == "ApplyPatchJSONC"`. The patch is standard
JSON. For every valid document and patch, standardizing the result gives the same
members, order and lexemes as `ApplyPatch` on the standardized document.
Whitespace may differ, because this function places values by line.

The comment rules are:

| Operation | Comments removed |
| --- | --- |
| `add` | None. Adding a member that exists is a `replace`. |
| `replace` | Those inside the replaced value. |
| `remove` | Those inside the value, and those sharing its last line unless another value follows on that line. |
| `move`, `copy` | As `remove` and `add`. Comments inside the value travel with it. |

A comment on the lines above a removed value stays. It may be a section heading
or a commented-out entry, and a leftover comment is easier to repair than a lost
one.

A new value takes its own line when its neighbour has one, with that neighbour's
indentation and the document's line break. A container that ends with a trailing
comma keeps one. The value itself is written as the patch spells it, as
`ApplyPatch` does, so a caller that wants it spread over lines formats it first.

## Alternatives considered

- **An option on `ApplyPatch`.** Its document type is `jsontext.Value`, and an
  option would make the meaning of that type depend on a flag.
- **A syntax tree that holds comments.** It would support reformatting, which no
  consumer has asked for, and ADR 0002 excludes a DOM.
- **A third-party JSONC module.** Jsonetto imports only the standard library.

## Non-goals

- Adding, editing or addressing comments.
- Reformatting a document or an inserted value.
- JSON5.

## Consequences

A consumer can edit a commented configuration file by describing the change as a
patch. It has to build that patch itself: Jsonetto does not compute the difference
between two values.

Each operation parses the document again, as `ApplyPatch` does, so cost grows with
the number of operations times the document size.

## Validation

`jsonc_test.go` covers each rule above with exact expected bytes.
`FuzzApplyPatchJSONC` checks the equivalence with `ApplyPatch` and that adding a
new value keeps every comment.

```console
$ xdrun ci
$ go test -run '^$' -fuzz FuzzApplyPatchJSONC -fuzztime 90s .
```
