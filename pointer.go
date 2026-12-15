package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Pointer is a parsed RFC 6901 JSON Pointer: an ordered sequence of reference
// tokens that names a value inside a JSON document.
//
// The zero value is the empty pointer, which names the whole document.
type Pointer struct {
	tokens []string
}

// ParsePointer parses an RFC 6901 JSON Pointer. The empty string is the pointer
// to the whole document; every other pointer must begin with "/" and each
// segment is unescaped with "~1" for "/" and "~0" for "~".
//
// A pointer that does not start with "/" or carries an incomplete or unknown
// "~" escape returns ErrInvalid. Parsing never resolves the pointer against a
// document.
func ParsePointer(pointer string) (Pointer, error) {
	const op = "ParsePointer"

	if !utf8.ValidString(pointer) {
		return Pointer{}, invalid(op, "pointer", "not valid UTF-8")
	}
	if pointer == "" {
		return Pointer{}, nil
	}
	if pointer[0] != '/' {
		return Pointer{}, invalid(op, "pointer", "must start with '/'")
	}

	segments := strings.Split(pointer[1:], "/")
	tokens := make([]string, len(segments))
	for i, segment := range segments {
		token, err := unescapePointerToken(op, segment)
		if err != nil {
			return Pointer{}, err
		}
		tokens[i] = token
	}
	return Pointer{tokens: tokens}, nil
}

// String renders the pointer in its RFC 6901 string form. It is the inverse of
// ParsePointer, so parsing the result of String yields the same tokens. The
// empty pointer renders as the empty string.
func (p Pointer) String() string {
	if len(p.tokens) == 0 {
		return ""
	}

	var b strings.Builder
	for _, token := range p.tokens {
		b.WriteByte('/')
		for i := 0; i < len(token); i++ {
			switch token[i] {
			case '~':
				b.WriteString("~0")
			case '/':
				b.WriteString("~1")
			default:
				b.WriteByte(token[i])
			}
		}
	}
	return b.String()
}

// Resolve returns the raw JSON value that the pointer names in document.
//
// The document is one JSON value and the result is its exact bytes, so number
// lexemes and member spelling inside the resolved value are preserved. The
// empty pointer resolves to the whole document, unchanged. Resolving a member
// that is not present, an array index that is out of range, or the "-" index
// returns ErrNotFound; descending into a scalar or naming a malformed array
// index returns ErrInvalid; malformed JSON returns ErrInvalid.
//
// Resolve does not mutate document, and the result is independent of it.
func (p Pointer) Resolve(document jsontext.Value) (jsontext.Value, error) {
	const op = "Pointer.Resolve"

	if !document.IsValid() {
		return nil, invalid(op, "document", "malformed JSON")
	}
	if len(p.tokens) == 0 {
		return document.Clone(), nil
	}
	return resolvePointerTokens(op, document, p.tokens)
}

func resolvePointerTokens(op string, raw []byte, tokens []string) (jsontext.Value, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(raw), jsontext.AllowDuplicateNames(true))
	switch dec.PeekKind() {
	case jsontext.KindBeginObject:
		return resolvePointerObject(op, dec, tokens)
	case jsontext.KindBeginArray:
		return resolvePointerArray(op, dec, tokens)
	default:
		return nil, invalid(op, tokens[0], "cannot descend into a scalar")
	}
}

func resolvePointerObject(op string, dec *jsontext.Decoder, tokens []string) (jsontext.Value, error) {
	if _, err := dec.ReadToken(); err != nil {
		return nil, invalid(op, tokens[0], "malformed JSON")
	}
	for dec.PeekKind() != jsontext.KindEndObject {
		name, err := dec.ReadToken()
		if err != nil {
			return nil, invalid(op, tokens[0], "malformed JSON")
		}
		if name.Kind() != jsontext.KindString {
			return nil, invalid(op, tokens[0], "malformed object member name")
		}
		if name.String() != tokens[0] {
			if skipErr := dec.SkipValue(); skipErr != nil {
				return nil, invalid(op, tokens[0], "malformed JSON")
			}
			continue
		}

		value, err := dec.ReadValue()
		if err != nil {
			return nil, invalid(op, tokens[0], "malformed JSON")
		}
		if len(tokens) == 1 {
			return value.Clone(), nil
		}
		return resolvePointerTokens(op, value.Clone(), tokens[1:])
	}
	return nil, notFound(op, tokens[0])
}

func resolvePointerArray(op string, dec *jsontext.Decoder, tokens []string) (jsontext.Value, error) {
	index, err := pointerArrayIndex(op, tokens[0])
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, invalid(op, tokens[0], "malformed JSON")
	}
	if index < 0 {
		// RFC 6901 reserves "-" for the nonexistent member after the last
		// element, so it never resolves.
		return nil, notFound(op, tokens[0])
	}

	for i := 0; dec.PeekKind() != jsontext.KindEndArray; i++ {
		if i != index {
			if skipErr := dec.SkipValue(); skipErr != nil {
				return nil, invalid(op, tokens[0], "malformed JSON")
			}
			continue
		}

		value, err := dec.ReadValue()
		if err != nil {
			return nil, invalid(op, tokens[0], "malformed JSON")
		}
		if len(tokens) == 1 {
			return value.Clone(), nil
		}
		return resolvePointerTokens(op, value.Clone(), tokens[1:])
	}
	return nil, notFound(op, tokens[0])
}

// pointerArrayIndex validates the RFC 6901 array-index grammar and returns the
// index. The "-" token returns -1.
func pointerArrayIndex(op, token string) (int, error) {
	if token == "-" {
		return -1, nil
	}
	if token == "" {
		return 0, invalid(op, token, "empty array index")
	}
	if token[0] == '0' && len(token) > 1 {
		return 0, invalid(op, token, "array index has a leading zero")
	}
	for i := 0; i < len(token); i++ {
		if token[i] < '0' || token[i] > '9' {
			return 0, invalid(op, token, "not an array index")
		}
	}

	index, err := strconv.Atoi(token)
	if err != nil {
		// Every byte is a digit, so the only failure left is an index that
		// cannot fit an int and is therefore out of range for any real array.
		return 0, notFound(op, token)
	}
	return index, nil
}

func unescapePointerToken(op, token string) (string, error) {
	if !strings.Contains(token, "~") {
		return token, nil
	}

	var b strings.Builder
	b.Grow(len(token))
	for i := 0; i < len(token); i++ {
		if token[i] != '~' {
			b.WriteByte(token[i])
			continue
		}
		if i+1 >= len(token) {
			return "", invalid(op, token, "incomplete escape")
		}
		i++
		switch token[i] {
		case '0':
			b.WriteByte('~')
		case '1':
			b.WriteByte('/')
		default:
			return "", invalid(op, token, "invalid escape")
		}
	}
	return b.String(), nil
}
