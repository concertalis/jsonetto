# Changelog

All notable changes to Jsonetto are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project adheres
to [Semantic Versioning](https://semver.org/).

## [0.3.0] - 2026-12-27

### Added

- JSONC support for configuration files with comments and trailing commas.
  `ApplyPatchJSONC` applies an RFC 6902 patch and keeps the comments, trailing
  commas and layout outside the edited spans. `StandardizeJSONC` converts JSONC to
  standard JSON of the same length, so offsets still match the source. The rules
  for which comments an edit removes are in
  [ADR 0003](docs/adr/0003-jsonc-editing.md).

## [0.2.1] - 2026-12-22

### Fixed

- Consumers can use any Go 1.27 release again. v0.2.0 set the minimum to 1.27.5
  because of [GO-2026-7038](https://pkg.go.dev/vuln/GO-2026-7038), a denial of
  service in the standard library's JSON decoding. The affected mode is off by
  default in `encoding/json/v2`, and Jsonetto does not turn it on. Jsonetto's own
  builds still use Go 1.27.5. Build your application with 1.27.5 or later,
  especially if it decodes untrusted input with `encoding/json`.

## [0.2.0] - 2026-12-15

### Added

- RFC 6901 JSON Pointer support: `ParsePointer`, `Pointer.String` and
  `Pointer.Resolve`, which returns the exact bytes of the addressed value without
  re-encoding it. `ErrNotFound` distinguishes a pointer that names no value from
  a malformed pointer or document. The contract is recorded in
  [ADR 0002](docs/adr/0002-lossless-editing.md).
- RFC 6902 JSON Patch support: `ApplyPatch` applies `add`, `remove`, `replace`,
  `move`, `copy` and `test` in order and treats the patch as one unit, so a
  failed operation returns no document. Only the edited spans are rewritten, and
  `test` compares numbers by value and objects without regard to member order.
  `ErrTestFailed` reports a failed `test`.

## [0.1.0] - 2026-12-02

### Added

- Ordered `Object[V]` with `Set`, `InsertBefore`, `InsertAfter`, `Move`,
  `Delete`, `Keys`, `All` and `Clone`. `Set` replaces a value in place, the zero
  value is a usable empty object and the type implements `jsonv2.MarshalerTo` and
  `jsonv2.UnmarshalerFrom`, so member order and number lexemes survive a JSON v2
  round trip.
- Typed documents through `DecodeDocument` and `Marshal`: the source member
  order and presence are reconciled with the editable value, a removed field is
  never resurrected, `omitzero` and `omitempty` are honoured, and numbers stay
  raw lexemes.
- `UnknownPolicy` (`reject`, `retain`, `discard`) and `OrderPolicy` (`preserve`,
  `declaration`, `lexical`, `custom`) with documented defaults, plus depth and
  size limits through `DecodeOptions`.
- `Canonicalize`, the RFC 8785 JSON Canonicalization Scheme operation, including
  its documented IEEE 754 number rewrite.
- `*jsonetto.Error`, which names the operation, field and problem and wraps one
  sentinel per failure so callers can test with `errors.Is`.
- Runnable examples for `Object`, `Document`, `DecodeDocument` and
  `Canonicalize`, and a `conformance` package of reusable checks and a
  `RoundTrip` helper for adapter types.
- Repository skeleton: README, LICENSE (BSD-3-Clause), AGENTS.md, SCAFFOLDING.md.
