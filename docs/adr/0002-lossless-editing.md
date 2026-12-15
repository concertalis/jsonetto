# ADR 0002: Lossless editing with JSON Pointer and JSON Patch

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Phillarmonic Software
- **Scope:** the lossless-editing surface added after v0.1.0
- **Sources:** RFC 6901, RFC 6902, ecosystem specification §9

## Context

ADR 0001 ratified the v0.1.0 surface and deferred lossless editing: "RFC 6901
pointers and RFC 6902 patches, the M7 work, gets its own ADR before it adds a
public identifier". This is that ADR. It follows the admission test in ADR 0001
§2: the surface is small, stable, touches only JSON text and validation, and
imports nothing outside the standard library.

The v0.1.0 types preserve representation while decoding and re-encoding. They do
not address a value inside a document. A caller that wants to read or change one
member has to decode the whole document, which is the behaviour lossless editing
exists to avoid. Two shapes are needed:

- resolve a pointer to the exact bytes of one value, so a reader sees the source
  spelling and number lexeme without re-encoding the document;
- apply a patch to one location, so every byte outside the edited span survives.

RFC 6901 defines the pointer syntax and its evaluation; RFC 6902 defines the
patch operation document. Neither is redefined here. The decisions below fix the
Go surface and the error model.

## Decision

### 1. JSON Pointer

```go
type Pointer struct {
	// unexported reference tokens
}

func ParsePointer(pointer string) (Pointer, error)

func (p Pointer) String() string
func (p Pointer) Resolve(document jsontext.Value) (jsontext.Value, error)
```

`Pointer` holds the decoded reference tokens, so parsing happens once. The zero
value is the empty pointer, which names the whole document; `NewPointer` is not
needed because there is nothing to initialise.

`ParsePointer` accepts the empty string or a string that begins with `/`. It
splits on `/` and unescapes each segment with the RFC 6901 order: `~1` becomes
`/` first and `~0` becomes `~` second, so `~01` decodes to the two characters
`~1`, not to `/`. A pointer that does not start with `/`, carries an incomplete
or unknown `~` escape, or is not valid UTF-8 returns `ErrInvalid` with
`Op == "ParsePointer"`. Parsing never reads a document.

`String` is the inverse of `ParsePointer`: it escapes `~` and `/` in each token
and joins the tokens with `/`. `ParsePointer(p.String())` yields the same tokens
for every pointer, and the zero value renders as `""`.

`Resolve` takes one JSON value and returns the exact bytes of the value the
pointer names. The number lexeme, member spelling and internal whitespace of the
resolved value are the source bytes, not a re-encoding. The result is a clone, so
mutating it cannot change the document. The empty pointer returns the document
unchanged.

Resolution follows RFC 6901 §4:

- a token applied to an object names a member; a missing member returns
  `ErrNotFound`;
- a token applied to an array must match its grammar: `0`, or a non-zero digit
  followed by digits, with no leading zero and no sign. A token that does not
  match returns `ErrInvalid`. An index beyond the last element returns
  `ErrNotFound`;
- `-` names the nonexistent member after the last array element and never
  resolves, so it returns `ErrNotFound`;
- a token applied to a scalar or literal returns `ErrInvalid`, because there is
  no member or element to descend into;
- malformed JSON returns `ErrInvalid`, and duplicate member names are refused
  with the same sentinel because RFC 6901 resolution would be ambiguous.

The error `Op` is `"Pointer.Resolve"`, and `Field` names the reference token
that failed. `Resolve` does not mutate the document.

### 2. JSON Patch

The RFC 6902 surface below is implemented by the same wave. It is recorded here
so the whole M7 contract is one decision and the patch code did not need a second
ADR before it exported an identifier.

```go
func ApplyPatch(document jsontext.Value, patch jsontext.Value) (jsontext.Value, error)
```

`ApplyPatch` reads a JSON Patch operation array and applies its operations in
order to `document`, returning a new document and leaving both inputs untouched.
It supports the six RFC 6902 operations: `add`, `remove`, `replace`, `move`,
`copy` and `test`. A patch operation carries a pointer path, and `move` and
`copy` also carry a `from` pointer. `add` on an array accepts the `-` index, which
appends; every other resolution follows the `Pointer` rules above.

Only the spans an operation edits are rewritten. Number lexemes, member spelling
and whitespace outside the edited span survive, and a patch with no operations
returns bytes identical to the input. A test compares numbers by value and objects
without regard to member order.

A patch is applied as one unit: if any operation fails, including a `test` whose
value does not match the target, `ApplyPatch` returns an error and no document.
A failed `test` returns `ErrTestFailed`; a missing target, an out-of-range index
or a missing `from` member returns `ErrNotFound`; a malformed patch document, an
unknown operation, a missing required member or an invalid pointer returns
`ErrInvalid`. Every error is a `*jsonetto.Error` naming the failing operation
index or path.

### 3. Errors

`ErrNotFound` joins the sentinels in `errors.go`. It means the pointer names a
value that does not exist, as distinct from `ErrInvalid`, which means the pointer,
the index or the document is malformed. `ErrTestFailed` reports a `test` whose
value does not match the target.

No function panics on input. Every failure wraps exactly one sentinel in
`*jsonetto.Error`, consistent with ADR 0001 §5.

## Non-goals

- **A semantic ordering rule.** Resolving a pointer reports the value at a
  location; it does not make object order part of the JSON data model.
- **In-place mutation.** `Resolve` and `ApplyPatch` return values. A caller that
  wants to replace a document does so itself.
- **Formatting guarantees beyond the edited span.** Patch operations keep the
  bytes they do not touch. They do not promise to preserve whitespace around an
  inserted value beyond what the operation itself specifies.
- **A general JSON value model.** `Pointer` and `ApplyPatch` operate on
  `jsontext.Value`, the raw representation already used by the package. They do
  not introduce a DOM.
- **I/O.** No filesystem, network, clock or environment access, as the admission
  test requires.

## Consequences

`Resolve` gives consumers a read path that costs one parse and returns source
bytes. `ApplyPatch` gives them an edit path that touches only the addressed span.
Both stay inside the root package with no new dependency.

The error split between `ErrInvalid` and `ErrNotFound` is a compatibility
commitment. A patch implementation that collapsed them would hide whether a
caller's path was malformed or absent, which is the distinction an editor needs.
`ErrTestFailed` keeps a rejected `test` likewise distinct from a malformed patch.

## Validation

```console
$ go vet ./...
$ go test -race ./...
$ xdrun ci
```

The pointer criteria are covered by the RFC 6901 §5 example table and the escape
round-trip cases in `pointer_test.go`. The patch criteria are covered by
`patch_test.go`: a no-op patch is byte-identical to its input, a failed operation
returns no document, and the operation table exercises each of the six operations,
including a test that compares numbers by value.
