# Glossary

## Ordered object

An `Object[V]` that keeps its members in the order they were inserted. It stores
an entry slice beside an index map, so a lookup stays O(1) average while the
order remains observable.

## Typed document

A `Document[T]` that pairs a Go struct with the source object it was decoded
from, so an edit can be written back without losing unnamed members or their
order.

## Unknown policy

The rule for a member the target struct does not name: `UnknownReject` fails the
decode, `UnknownRetain` keeps the raw value, `UnknownDiscard` drops it.

## Order policy

The rule for emitted member order: `OrderPreserve` follows the source,
`OrderDeclaration` follows the struct, `OrderLexical` sorts by name, and
`OrderCustom` applies a validated permutation.

## Canonicalization

The RFC 8785 JSON Canonicalization Scheme operation, exposed as `Canonicalize`.
It produces a deterministic byte sequence, including the number rewrite the RFC
defines, and is separate from decoding.

## Number lexeme

The exact characters a number arrived as. Jsonetto keeps the lexeme rather than
round-tripping through `float64`, so `1.0` stays `1.0` and a value beyond float
precision is not silently changed.

## JSONC

JSON with `//` and `/* */` comments and trailing commas, as used by many editor
configuration files. `StandardizeJSONC` converts it to standard JSON and
`ApplyPatchJSONC` edits it in place.

## Conformance suite

The `conformance` package of checks an adapter can import without depending on
`testing`, including a generic `RoundTrip` helper.
