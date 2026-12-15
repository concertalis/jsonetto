# ADR 0001: The Jsonetto public contract

- **Status:** Accepted
- **Date:** 2026-12-02
- **Deciders:** Phillarmonic Software
- **Scope:** the v0.1.0 public API of `github.com/concertalis/jsonetto`
- **Sources:** ecosystem specification §2 and §9

## Context

The specification gives `jsonetto` one job: "order-preserving JSON serialization,
typed round-trip documents and optional lossless editing" on top of
`encoding/json/v2` and `encoding/json/jsontext`. It also sets the boundary:
build on the public JSON v2 APIs, fork only when a measured requirement cannot be
met through them, preserve upstream BSD-style notices for copied code, and do not
depend on standard-library internal packages without a maintained replacement.

RFC 8259 says a JSON object is semantically unordered. Jsonetto therefore
preserves *representation*: the member order, spelling and number lexemes of a
document. It does not add a new semantic rule that makes object order
significant. Every promise in this ADR is a promise about bytes, not about the
JSON data model.

Three failure modes matter:

- **The ordering illusion.** A plain Go map cannot recover source order, v1
  marshals maps by sorted key, and v2 maps are nondeterministic by default.
  Claiming that a map "keeps order", or that RFC 8785 canonicalization is
  "just sorting", would publish a false contract. Canonicalization is a
  standards operation with its own number rules and its own precision loss.
- **The overclaim.** Typed documents reconcile a Go struct with the source
  member order, presence and unknown fields. If that reconciliation is
  undocumented, an edit resurrects a deleted member, silently drops a null, or
  turns a number into a float. Lossless mode must never be presented as
  semantic mode, and semantic mode must never claim to preserve formatting.
- **The dependency creep.** `jsonetto` sits in the foundation layer and declares
  no ecosystem dependencies. One convenient import of `contracts`, or of the
  distribution, turns a leaf into a node and every consumer inherits the edge.

Two components consume this module: `config` as an optional adapter and `openapi`
to emit stable ordered JSON. Both need a surface that does not change under them,
so every exported identifier below is a compatibility commitment. The compile
probe in `internal/probe` holds the signatures until the packages land.

## Decision

### 1. One module, one root package, one CLI

The module is `github.com/concertalis/jsonetto`. It publishes one root package,
`jsonetto`, plus the `cmd/jsonetto` command. `internal/probe` held the compiling
translation of this sketch and was deleted when the typed-document wave landed
the implementation. A `conformance/` package may be added additively for
adapters; it is not part of v0.1.0.

The package name is `jsonetto`, which is not a standard-library package name.
Checked against the installed toolchain:

```console
$ go version
go version go1.27.4 darwin/arm64
$ go list std | grep -E '(^|/)jsonetto$'
$ echo $?
1
```

The grep matches nothing, so a call site can import the package without shadowing
a standard library name. The root package is the only import path a consumer
needs; `internal/probe` is not importable outside the module.

### 2. The admission test

A type or function enters the public package only when all four hold:

1. At least two consumers need the same shape, not merely a similar one.
2. The shape is stable enough that a breaking change would be a version bump,
   not an edit in the same week.
3. It touches JSON text, memory or validation only. No network, filesystem,
   clock, environment, logging or database.
4. It adds no import outside the standard library.

An API that fails test 1 belongs in the consumer. `jsonetto` publishes concrete
value types and functions, not interfaces in the dependency-inversion sense: a
codec interface belongs beside the caller that injects it. `Object` implements
the JSON v2 streaming interfaces so that any caller holding an
`encoding/json/jsontext` encoder or decoder can use it directly. `Document` is
a byte round trip in v0.1.0: `DecodeDocument` and `Marshal` take and return
`[]byte`, because no streaming document consumer exists yet; the Non-goals
record why a reader/writer form is deferred. (Amended 2026-12-02: the earlier
wording claimed the document type also implemented the streaming interfaces,
which the sketch and the streaming non-goal do not.)

### 3. API sketch for v0.1.0

Every exported identifier of v0.1.0 appears below, and nothing else is exported.
The sketch is the specification for the compile probe in `internal/probe`, which
uses the same signatures and imports.

```go
package jsonetto

import (
	"encoding/json/jsontext"
	"errors"
	"iter"
)

// Sentinel errors. Every failure wraps exactly one of these, so a caller can
// test with errors.Is without matching strings.
var (
	ErrInvalid            = errors.New("jsonetto: invalid value")
	ErrDuplicateKey       = errors.New("jsonetto: duplicate key")
	ErrUnknownAnchor      = errors.New("jsonetto: unknown anchor")
	ErrUnknownField       = errors.New("jsonetto: unknown field")
	ErrInvalidPermutation = errors.New("jsonetto: invalid permutation")
	ErrLimitExceeded      = errors.New("jsonetto: limit exceeded")
)

// --- Ordered objects -----------------------------------------------------

type Object[V any] struct {
	// unexported entry slice and index map
}

func NewObject[V any]() *Object[V]

func (o *Object[V]) Len() int
func (o *Object[V]) IsZero() bool
func (o *Object[V]) Get(key string) (V, bool)
func (o *Object[V]) Set(key string, value V) error
func (o *Object[V]) InsertBefore(anchor, key string, value V) error
func (o *Object[V]) InsertAfter(anchor, key string, value V) error
func (o *Object[V]) Move(anchor, key string, position Position) error
func (o *Object[V]) Delete(key string) (V, bool)
func (o *Object[V]) Keys() []string
func (o *Object[V]) All() iter.Seq2[string, V]
func (o *Object[V]) Clone() *Object[V]

func (o *Object[V]) MarshalJSONTo(enc *jsontext.Encoder) error
func (o *Object[V]) UnmarshalJSONFrom(dec *jsontext.Decoder) error

type Position uint8

const (
	PositionBefore Position = iota + 1
	PositionAfter
)

// --- Typed documents -----------------------------------------------------

type Document[T any] struct {
	Value T
	// unexported source bytes, retained order and retained unknown members
}

func DecodeDocument[T any](data []byte, options ...DecodeOptions) (Document[T], error)
func Marshal[T any](doc Document[T], options ...MarshalOptions) ([]byte, error)

func (d Document[T]) UnknownFields() map[string]jsontext.Value

// --- Policies ------------------------------------------------------------

type UnknownPolicy uint8

const (
	UnknownReject UnknownPolicy = iota + 1
	UnknownRetain
	UnknownDiscard
)

func (p UnknownPolicy) String() string

type OrderPolicy uint8

const (
	OrderPreserve OrderPolicy = iota + 1
	OrderDeclaration
	OrderLexical
	OrderCustom
)

func (p OrderPolicy) String() string

type DecodeOptions struct {
	Unknown     UnknownPolicy
	Order       OrderPolicy
	Permutation []string
	MaxDepth    int
	MaxSize     int64
}

type MarshalOptions struct {
	Order       OrderPolicy
	Permutation []string
	Indent      string
}

// --- Canonicalization ----------------------------------------------------

func Canonicalize(data []byte) ([]byte, error)

// --- Errors --------------------------------------------------------------

type Error struct {
	Op      string
	Field   string
	Problem string
	Err     error
}

func (e *Error) Error() string
func (e *Error) Unwrap() error
```

### 4. Semantics the sketch does not carry

**Objects.** `Object[V]` stores an entry slice plus a `map[string]int` index.
`Set` of an existing key replaces the value in place, so position is retained;
`Set` of a new key appends. `InsertBefore` and `InsertAfter` name an existing
anchor and insert a new, non-duplicate key beside it. `Move` relocates an
existing key beside an anchor without changing any other relative order.
Duplicate keys are rejected by default, and an unknown anchor returns
`ErrUnknownAnchor`; a `Move` that names the same key as its anchor returns
`ErrInvalid`. `Delete` is O(n) and returns the removed value.

The zero value is a usable empty object: `var o jsonetto.Object[V]` works, and
`NewObject` is the readable constructor. `Len`, `Get`, `Keys` and `All` never
mutate. `Keys` returns a copy. `All` iterates a snapshot of the entries, so a
mutation during iteration is not observed and cannot produce an index outside
the snapshot; the snapshot makes iteration O(n) in both time and temporary
memory. `Clone` copies the entry slice and rebuilds the index; values are copied
by Go assignment, not deep-copied.

An `Object` is owned by its caller. It is safe for concurrent reads only while no
goroutine mutates it. The contract does not add a lock: the caller serialises
writes, as with `map`. This is the same ownership rule the document type uses.

**Documents.** `DecodeDocument` reads one JSON object into `T` and retains the
source member order, the presence of each member and, when asked, the raw unknown
members. `Document.Value` is the editable typed value. `Marshal` reconciles it
with the retained source:

- A field present in the source keeps its source position when marshaled.
- A field added to the value after decoding is appended in struct declaration
  order.
- A field removed from the source is never resurrected; a field a caller deletes
  from the value stays deleted.
- `omitzero` and `omitempty` are honoured as JSON v2 honours them; `null` is a
  present value, not an absence.
- Numbers are read and written as raw lexemes through `jsontext.Value`, not as
  `float64`, unless the caller's own type asks for a float.
- If a renamed or deleted field cannot be reconciled, `Marshal` returns an
  `ErrInvalid` error instead of guessing.

A rename is a type change rather than a runtime edit. Under `UnknownReject`, the
default, a source name the new type no longer names fails `DecodeDocument` with
`ErrUnknownField`; under `UnknownRetain` the old name remains an unknown member;
under `UnknownDiscard` it is dropped. `Marshal` returns `ErrInvalid` only when a
retained unknown member would collide with a typed member, because choosing one
would either resurrect the old name or duplicate data. (Amended 2026-12-02 to
state where a rename is detected and what each policy does with it.)

`UnknownFields` returns the retained members that exist in the source but not in
`T`, keyed by source name, and `nil` when none were retained. It returns a copy;
editing it does not edit the document.

**Policies.** `DecodeOptions.Unknown` defaults to `UnknownReject`: a member that
`T` does not name fails the decode with `ErrUnknownField`. `UnknownRetain` keeps
it for `UnknownFields`; `UnknownDiscard` drops it and never writes it back.
`DecodeDocument` and `Marshal` take zero or more option values: fields merge in
order, a later non-zero field wins, and a zero field takes the documented
default. Passing no options is the common case and is what the §9 sample does.

`DecodeOptions.Order` and `MarshalOptions.Order` default to `OrderPreserve`.
`OrderDeclaration` uses Go struct declaration order and is only meaningful for
struct-backed values. `OrderLexical` sorts object members by name in the JSON
code-unit order, which is not RFC 8785 canonicalization. `OrderCustom` requires
`Permutation`: a complete, duplicate-free list of the top-level member names in
the desired order. A permutation that is incomplete or names an absent member
returns `ErrInvalidPermutation`. An explicit order is a rendering choice; it never
changes the stored source order of the document.

`MaxDepth` bounds token nesting and `MaxSize` bounds input bytes; zero means no
limit, a negative value is invalid. Exceeding either returns `ErrLimitExceeded`
before any typed value is produced. `MarshalOptions.Indent` is a whitespace-only
indent string; an empty string emits compact JSON, and a non-whitespace indent
returns `ErrInvalid` because `jsontext` cannot honour it.

**Canonicalization.** `Canonicalize` is a separate RFC 8785 operation, not a
sorting switch. It removes whitespace, sorts members, minimises string escaping
and rewrites numbers as IEEE 754 doubles. A number beyond ±2^53 can therefore lose
precision; that is JCS, and the documentation must say so rather than pretend the
lexeme survives. `Canonicalize` never mutates the caller's slice.

### 5. Error model

No function panics on input. Every failure returns an error, and every error is a
`*jsonetto.Error` whose `Op` names the operation (`"Object.Set"`,
`"DecodeDocument"`), whose `Field` names the offending member or path (a key
name, `"options.permutation"`, `"document"`), and whose `Problem` states the rule
in one clause. `Unwrap` returns `Err` so `errors.Is` works with the sentinel the
operation documents. `Error()` renders one line, `jsonetto: Op: Field: Problem`,
and never includes a JSON payload, which may hold caller data.

Malformed values in this package are `ErrInvalid`. A duplicate key is
`ErrDuplicateKey`; an anchor that does not exist is `ErrUnknownAnchor`; a field
the target type does not name is `ErrUnknownField`; a bad custom order is
`ErrInvalidPermutation`; a size or depth breach is `ErrLimitExceeded`. Each is
wrapped in an `Error`, never returned bare, so a caller can inspect both the
sentinel and the field. A value that is well formed but wrong for the caller (a
document whose schema the caller rejects, a key the application forbids) is the
caller's error to define; this package does not invent a domain taxonomy.

**Streaming boundary (amended 2026-12-02).** `Object.MarshalJSONTo` passes an
encoder error through unchanged. A writer failure, or a value the chosen `V`
cannot encode, is not a Jsonetto validation failure; keeping the original error
preserves `errors.Is` and `errors.As`, which a sentinel wrapper would hide.
`Object.UnmarshalJSONFrom` classifies what it reads: a JSON syntax failure, an
early end of input or a member the target type cannot decode becomes
`ErrInvalid`, while a nested `*Error` passes through. `encoding/json/jsontext`
exports no sentinel for a duplicate member name, so the decoder's
`*jsontext.SyntacticError` is recognised by its JSON pointer and its
`duplicate object member name` text and returned as `ErrDuplicateKey`; the
duplicate-key tests pin that mapping, so a toolchain change fails a test rather
than silently changing the contract. Number lexemes survive only in a
representation that keeps them: a `jsontext.Value` member is raw bytes, while
decoding into `any` or `float64` is the caller asking for that representation.

### 6. Allowed ecosystem dependencies

None, matching the specification §2 row for `jsonetto`:

| Component | Allowed direct ecosystem dependencies |
|---|---|
| `jsonetto` | none |

The package imports only standard-library packages: `encoding/json/v2`,
`encoding/json/jsontext`, `bytes`, `errors`, `iter`, `slices`, `sort`, `strconv`,
`strings` and `unicode/utf8` as needed. It has no optional adapter and publishes
no nested module. `config` may wrap it in an adapter in `config`'s own tree;
`openapi` imports it directly. Nothing in the ecosystem may import the
distribution on its behalf. A change that adds a non-standard import fails review
and is a breaking change to the foundation layer.

### 7. Descriptor node kinds exported to the intelligence graph

None in v0.1.0. `jsonetto` ships no analyzer and registers no custom node or edge
kind, so it contributes nothing to §12.1 beyond ordinary Go symbols that the Go
extractor already reports as `type`, `func` and `method` nodes. Its types are
consumed by other components' analyzers as plain symbols; there is no descriptor
vocabulary for `intelligence` to learn here.

The plan's release wave proposes a `descriptor/` package for JSON-schema-export
nodes. That package is not part of the v0.1.0 API ratified here. If it is
adopted it must amend this ADR, and it cannot import `contracts` under the
dependency budget above: it either defines its own descriptor vocabulary in this
module or moves to a separate module. Importing `contracts` from the core module
would break the `none` row in §2.

### 8. Milestone and compatibility

v0.1.0 lands in M2 and publishes exactly the identifiers above. Lossless editing
(RFC 6901 pointers and RFC 6902 patches, the M7 work) gets its own ADR before it
adds a public identifier; it is not part of this contract. (Amended 2026-12-03:
[ADR 0002](0002-lossless-editing.md) records that contract and adds JSON Pointer
and the reserved JSON Patch surface.) Within v0.1, additions
are minor versions. A removal, a renamed field, a changed signature or a changed
error sentinel is a major version. The `cmd/jsonetto` flags are convenience and
are documented when they exist; only the behaviour the CLI documentation states
is covered by the compatibility promise.

## Non-goals

- **A semantic ordering rule.** Preserving representation must not be read as
  making object order part of the JSON data model. Comparing two documents
  semantically ignores member order, and nothing here changes RFC 8259.
- **Interfaces for codecs.** A codec or storage interface belongs beside the
  caller that injects it. This package exposes concrete values that implement the
  JSON v2 streaming interfaces.
- **Lossless editing in v0.1.0.** Pointers, patches, byte-identical no-op round
  trips and revision checks are a later ADR. v0.1.0 never claims formatting
  preservation.
- **Streaming in v0.1.0.** `DecodeDocument` and `Marshal` take and return
  `[]byte`. A reader/writer form can be added additively once a consumer needs
  it; the signatures here are not shaped around a stream that does not exist.
- **A general JSON value model.** `Object[V]` is an ordered container, not a
  replacement for `any` or for `encoding/json`. Arrays keep their order because
  JSON arrays are ordered; this package does not model them specially.
- **Forking JSON v2 now.** A fork happens only after a measured requirement
  fails against the public API, with the upstream notice and commit tracking §9
  requires.
- **Descriptor graph export.** See §7.
- **Runtime discovery.** No registry, no global, no `init`, no reflection on
  caller types beyond what the standard JSON packages already do.

## Consequences

The module stays a leaf: `go list -m all` reports only the module itself. Adding
a dependency becomes a visible architectural event rather than a quiet import.

The surface is small enough to keep honest. `Object` carries the ordering
problem; `Document` carries the reconciliation problem; `Canonicalize` carries
the standards problem. A consumer that needs another shape has to argue for it
under the admission test, which is slower than adding a field, and that is the
point: `config` and `openapi` should not be coupled to an accretion.

The compile probe duplicated the sketch. The typed-document wave deleted it and
the real packages replace it. The probe fixed signatures, not the full semantics
above: the document wave owns reconciliation, and its tests are the evidence for
those promises.

## Specification examples

Section 9 gives this Go sample:

```go
obj := jsonetto.NewObject[any]()
obj.Set("name", "Concertalis")
obj.Set("version", "1.0.0")
obj.InsertBefore("version", "author", "Phillarmonic")
doc, err := jsonetto.DecodeDocument[User](data)
// Check err before editing.
doc.Value.Name = "Alice"
out, err := jsonetto.Marshal(doc)
```

The probe compiles it verbatim in `TestSpecificationExample`. Two amendments are
recorded because the sample is incomplete:

1. **`data` and `User` are undeclared.** The sample is context, not a package
   declaration. The probe supplies `data []byte` and a `User` struct with a
   `Name` field, which is the only interpretation that makes the edit and the
   marshal meaningful.
2. **The sample discards the errors from `Set` and `InsertBefore`.** That is
   legal Go and the sample compiles, but the contract requires callers to check
   them; `Object.Set` returns `error` precisely because duplicate keys are
   rejected. The probe mirrors the sample with `//nolint:errcheck` and a comment
   so the verbatim text is preserved without teaching the wrong pattern.

No other Go sample appears in §9. The section's prose describes policies,
canonicalization and lossless editing; none of it is a compilable example, so
there is nothing else to amend.

## Validation

```console
$ test -s docs/adr/0001-public-contract.md
$ go vet ./...
$ go test -race ./...
$ xdrun ci
```

The first command is the plan's check that this record is not empty. The second
and third run against the landed package after the probe was retired. `xdrun ci`
runs the whole gate, including the strict documentation build that this page is
part of.
