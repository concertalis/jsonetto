package jsonetto

import (
	"encoding/json/jsontext"
	"slices"
)

// Canonicalize returns the RFC 8785 JSON Canonicalization Scheme (JCS) form of
// data. Canonicalization is a separate standards operation, not an ordering
// switch:
//
//   - whitespace is removed;
//   - object members are sorted by UTF-16 code unit order;
//   - strings use their minimal escape representation;
//   - numbers are rewritten as IEEE 754 doubles in the ECMAScript number
//     format that RFC 8785 requires.
//
// The number rewrite is the point of JCS: a lexeme beyond ±2^53 can lose
// precision. That is the standard, not a bug in the lexeme-preserving Document
// path. Canonicalize never mutates data.
func Canonicalize(data []byte) ([]byte, error) {
	const op = "Canonicalize"

	value := jsontext.Value(slices.Clone(data))
	if !value.IsValid() {
		return nil, invalid(op, "document", "malformed JSON")
	}
	if err := value.Canonicalize(); err != nil {
		return nil, invalid(op, "document", "value cannot be canonicalized")
	}
	return []byte(value), nil
}
