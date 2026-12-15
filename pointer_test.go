package jsonetto

import (
	"encoding/json/jsontext"
	"errors"
	"testing"
)

// pointerRFC6901Document is the example document from RFC 6901 section 5.
const pointerRFC6901Document = `{
  "foo": ["bar", "baz"],
  "": 0,
  "a/b": 1,
  "c%d": 2,
  "e^f": 3,
  "g|h": 4,
  "i\\j": 5,
  "k\"l": 6,
  " ": 7,
  "m~n": 8
}`

func TestPointerRFC6901Examples(t *testing.T) {
	tests := []struct {
		name    string
		pointer string
		want    string
	}{
		{"whole document", "", pointerRFC6901Document},
		{"array member", "/foo", `["bar", "baz"]`},
		{"array element", "/foo/0", `"bar"`},
		{"empty member name", "/", "0"},
		{"escaped slash", "/a~1b", "1"},
		{"percent", "/c%d", "2"},
		{"caret", "/e^f", "3"},
		{"pipe", "/g|h", "4"},
		{"backslash", `/i\j`, "5"},
		{"double quote", `/k"l`, "6"},
		{"space", "/ ", "7"},
		{"escaped tilde", "/m~0n", "8"},
	}

	document := jsontext.Value(pointerRFC6901Document)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pointer, err := ParsePointer(tt.pointer)
			if err != nil {
				t.Fatalf("ParsePointer(%q): %v", tt.pointer, err)
			}
			if got := pointer.String(); got != tt.pointer {
				t.Fatalf("String() = %q, want %q", got, tt.pointer)
			}

			got, err := pointer.Resolve(document)
			if err != nil {
				t.Fatalf("Resolve(%q): %v", tt.pointer, err)
			}
			if resolved, want := compactPointerJSON(t, got), compactPointerJSON(t, jsontext.Value(tt.want)); string(resolved) != string(want) {
				t.Fatalf("Resolve(%q) = %s, want %s", tt.pointer, resolved, want)
			}
		})
	}
}

func TestPointerEscapedTokensRoundTrip(t *testing.T) {
	tests := []struct {
		pointer string
		token   string
	}{
		{"/a~1b", "a/b"},
		{"/m~0n", "m~n"},
		{"/~01", "~1"},
		{"/~10", "/0"},
		{"/~1~0", "/~"},
		{"/~0~1", "~/"},
	}

	for _, tt := range tests {
		t.Run(tt.token, func(t *testing.T) {
			pointer, err := ParsePointer(tt.pointer)
			if err != nil {
				t.Fatalf("ParsePointer(%q): %v", tt.pointer, err)
			}
			reparsed, err := ParsePointer(pointer.String())
			if err != nil {
				t.Fatalf("ParsePointer(String()) for %q: %v", tt.pointer, err)
			}
			if got := reparsed.String(); got != tt.pointer {
				t.Fatalf("round trip = %q, want %q", got, tt.pointer)
			}
		})
	}
}

func TestPointerZeroValueIsRoot(t *testing.T) {
	var pointer Pointer
	if got := pointer.String(); got != "" {
		t.Fatalf("String() = %q, want the empty pointer", got)
	}

	got, err := pointer.Resolve(jsontext.Value(`{ "a" : 1 }`))
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved, want := compactPointerJSON(t, got), compactPointerJSON(t, jsontext.Value(`{"a":1}`)); string(resolved) != string(want) {
		t.Fatalf("Resolve = %s, want %s", resolved, want)
	}
}

func TestPointerParseRejectsInvalidSyntax(t *testing.T) {
	tests := []struct{ pointer, problem string }{
		{"foo", "must start with '/'"},
		{"/~", "incomplete escape"},
		{"/~2", "invalid escape"},
		{"/~a", "invalid escape"},
		{"/\xff", "not valid UTF-8"},
	}

	for _, tt := range tests {
		t.Run(tt.pointer, func(t *testing.T) {
			_, err := ParsePointer(tt.pointer)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("ParsePointer(%q) error = %v, want ErrInvalid", tt.pointer, err)
			}
			var jsonErr *Error
			if !errors.As(err, &jsonErr) {
				t.Fatalf("ParsePointer(%q) error = %T, want *Error", tt.pointer, err)
			}
			if jsonErr.Op != "ParsePointer" || jsonErr.Problem != tt.problem {
				t.Fatalf("ParsePointer(%q) error = %v, want op ParsePointer and problem %q", tt.pointer, err, tt.problem)
			}
		})
	}
}

func TestPointerResolveErrors(t *testing.T) {
	//nolint:govet // the table reads best with related strings together.
	tests := []struct {
		name     string
		document string
		pointer  string
		want     error
	}{
		{"missing member", `{"foo":1}`, "/bar", ErrNotFound},
		{"array index out of range", `{"foo":["bar"]}`, "/foo/1", ErrNotFound},
		{"dash index", `{"foo":["bar"]}`, "/foo/-", ErrNotFound},
		{"index overflow", `[]`, "/99999999999999999999999999", ErrNotFound},
		{"leading zero", `{"foo":["bar"]}`, "/foo/01", ErrInvalid},
		{"non-numeric index", `{"foo":["bar"]}`, "/foo/bar", ErrInvalid},
		{"empty index", `{"foo":["bar"]}`, "/foo/", ErrInvalid},
		{"token on array", `["a"]`, "/x", ErrInvalid},
		{"descend into scalar", `{"foo":["bar"]}`, "/foo/0/bar", ErrInvalid},
		{"malformed document", `{`, "/foo", ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pointer, err := ParsePointer(tt.pointer)
			if err != nil {
				t.Fatalf("ParsePointer(%q): %v", tt.pointer, err)
			}
			_, err = pointer.Resolve(jsontext.Value(tt.document))
			if !errors.Is(err, tt.want) {
				t.Fatalf("Resolve(%q) error = %v, want %v", tt.pointer, err, tt.want)
			}
			var jsonErr *Error
			if !errors.As(err, &jsonErr) {
				t.Fatalf("Resolve(%q) error = %T, want *Error", tt.pointer, err)
			}
			if jsonErr.Op != "Pointer.Resolve" {
				t.Fatalf("Resolve(%q) error op = %q, want Pointer.Resolve", tt.pointer, jsonErr.Op)
			}
		})
	}
}

func TestPointerResolvePreservesLexemes(t *testing.T) {
	document := jsontext.Value(`{"n":1.0e0,"nested":{"b":2,"a":1},"tail":true}`)

	pointer, err := ParsePointer("/nested")
	if err != nil {
		t.Fatalf("ParsePointer: %v", err)
	}
	got, err := pointer.Resolve(document)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if want := `{"b":2,"a":1}`; string(got) != want {
		t.Fatalf("Resolve = %s, want %s", got, want)
	}

	number, err := ParsePointer("/n")
	if err != nil {
		t.Fatalf("ParsePointer: %v", err)
	}
	got, err = number.Resolve(document)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if want := "1.0e0"; string(got) != want {
		t.Fatalf("Resolve = %s, want the source lexeme %s", got, want)
	}

	// The result is a clone, so editing it cannot touch the document.
	got[0] = 'X'
	if !document.IsValid() {
		t.Fatal("mutating the resolved value changed the document")
	}
}

func compactPointerJSON(t *testing.T, value jsontext.Value) jsontext.Value {
	t.Helper()

	compacted := value.Clone()
	if err := compacted.Compact(); err != nil {
		t.Fatalf("compact %s: %v", value, err)
	}
	return compacted
}
