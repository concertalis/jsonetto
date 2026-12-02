# Changelog

All notable changes to Jsonetto are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project adheres
to [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
