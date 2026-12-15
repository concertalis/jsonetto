package jsonetto

import (
	"encoding/json/jsontext"
	"errors"
	"testing"
)

func TestApplyPatchNoOpIsByteIdentical(t *testing.T) {
	documents := []string{
		`{"a":1}`,
		"{ \"a\" : 1.0e0 , \"b\" : [ true , null ] }",
		"{\n  \"a\": 1,\n  \"b\": 2\n}\n",
		`[ 1 , 2 , 3 ]`,
	}

	for _, document := range documents {
		t.Run(document, func(t *testing.T) {
			input := jsontext.Value(document)
			out, err := ApplyPatch(input, jsontext.Value(`[]`))
			if err != nil {
				t.Fatalf("ApplyPatch: %v", err)
			}
			if string(out) != document {
				t.Fatalf("ApplyPatch([]) = %q, want the input bytes %q", out, document)
			}

			out[0] = 'X'
			if !input.IsValid() {
				t.Fatal("editing the result changed the input document")
			}
		})
	}
}

func TestApplyPatchOperations(t *testing.T) {
	tests := []struct {
		name     string
		document string
		patch    string
		want     string
	}{
		{
			name:     "add member keeps local spacing",
			document: `{ "a": 1 }`,
			patch:    `[{"op":"add","path":"/b","value":2}]`,
			want:     `{ "a": 1, "b": 2 }`,
		},
		{
			name:     "add existing member replaces it",
			document: `{"a":1}`,
			patch:    `[{"op":"add","path":"/a","value":2}]`,
			want:     `{"a":2}`,
		},
		{
			name:     "add array element",
			document: `{"a":["x","z"]}`,
			patch:    `[{"op":"add","path":"/a/1","value":"y"}]`,
			want:     `{"a":["x","y","z"]}`,
		},
		{
			name:     "add appends with dash",
			document: `[1,2]`,
			patch:    `[{"op":"add","path":"/-","value":3}]`,
			want:     `[1,2,3]`,
		},
		{
			name:     "add to empty array",
			document: `[]`,
			patch:    `[{"op":"add","path":"/-","value":1}]`,
			want:     `[1]`,
		},
		{
			name:     "add to empty object",
			document: `{}`,
			patch:    `[{"op":"add","path":"/a","value":1}]`,
			want:     `{"a":1}`,
		},
		{
			name:     "add root replaces the document",
			document: `{"a":1}`,
			patch:    `[{"op":"add","path":"","value":[1,2]}]`,
			want:     `[1,2]`,
		},
		{
			name:     "remove middle member",
			document: `{"a":1,"b":2,"c":3}`,
			patch:    `[{"op":"remove","path":"/b"}]`,
			want:     `{"a":1,"c":3}`,
		},
		{
			name:     "remove first member",
			document: `{"a":1,"b":2}`,
			patch:    `[{"op":"remove","path":"/a"}]`,
			want:     `{"b":2}`,
		},
		{
			name:     "remove last member",
			document: `{"a":1,"b":2}`,
			patch:    `[{"op":"remove","path":"/b"}]`,
			want:     `{"a":1}`,
		},
		{
			name:     "remove middle array element",
			document: `[1,2,3]`,
			patch:    `[{"op":"remove","path":"/1"}]`,
			want:     `[1,3]`,
		},
		{
			name:     "remove first array element",
			document: `[1,2]`,
			patch:    `[{"op":"remove","path":"/0"}]`,
			want:     `[2]`,
		},
		{
			name:     "remove last array element",
			document: `[1,2]`,
			patch:    `[{"op":"remove","path":"/1"}]`,
			want:     `[1]`,
		},
		{
			name:     "replace keeps surrounding whitespace",
			document: `{ "a" : 1.0e0 }`,
			patch:    `[{"op":"replace","path":"/a","value":2}]`,
			want:     `{ "a" : 2 }`,
		},
		{
			name:     "replace root",
			document: `{"a":1}`,
			patch:    `[{"op":"replace","path":"","value":true}]`,
			want:     `true`,
		},
		{
			name:     "move member",
			document: `{"a":1,"b":2}`,
			patch:    `[{"op":"move","from":"/a","path":"/c"}]`,
			want:     `{"b":2,"c":1}`,
		},
		{
			name:     "move array element",
			document: `[1,2,3]`,
			patch:    `[{"op":"move","from":"/0","path":"/2"}]`,
			want:     `[2,3,1]`,
		},
		{
			name:     "copy member",
			document: `{"a":1}`,
			patch:    `[{"op":"copy","from":"/a","path":"/b"}]`,
			want:     `{"a":1,"b":1}`,
		},
		{
			name:     "test passes and changes nothing",
			document: `{ "a" : 1 }`,
			patch:    `[{"op":"test","path":"/a","value":1}]`,
			want:     `{ "a" : 1 }`,
		},
		{
			name:     "test compares numbers by value",
			document: `{"a":1.0e0}`,
			patch:    `[{"op":"test","path":"/a","value":1}]`,
			want:     `{"a":1.0e0}`,
		},
		{
			name:     "test ignores object order",
			document: `{"a":{"x":1,"y":2}}`,
			patch:    `[{"op":"test","path":"/a","value":{"y":2,"x":1}}]`,
			want:     `{"a":{"x":1,"y":2}}`,
		},
		{
			name:     "operations apply in order",
			document: `{"a":1}`,
			patch:    `[{"op":"add","path":"/b","value":2},{"op":"remove","path":"/a"}]`,
			want:     `{"b":2}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := ApplyPatch(jsontext.Value(tt.document), jsontext.Value(tt.patch))
			if err != nil {
				t.Fatalf("ApplyPatch: %v", err)
			}
			if string(out) != tt.want {
				t.Fatalf("ApplyPatch = %q, want %q", out, tt.want)
			}
			if !out.IsValid() {
				t.Fatalf("ApplyPatch produced invalid JSON: %q", out)
			}
		})
	}
}

func TestApplyPatchPreservesUntouchedBytes(t *testing.T) {
	document := jsontext.Value(`{"keep":1.0e0, "nested" : { "a" : 1 , "b" : 2 }, "tail":"x"}`)
	patch := jsontext.Value(`[{"op":"replace","path":"/nested/a","value":9}]`)

	out, err := ApplyPatch(document, patch)
	if err != nil {
		t.Fatalf("ApplyPatch: %v", err)
	}
	want := `{"keep":1.0e0, "nested" : { "a" : 9 , "b" : 2 }, "tail":"x"}`
	if string(out) != want {
		t.Fatalf("ApplyPatch = %q, want %q", out, want)
	}
}

func TestApplyPatchFailureLeavesDocumentUnchanged(t *testing.T) {
	document := jsontext.Value(`{ "a" : 1 }`)
	original := string(document)
	patch := jsontext.Value(`[{"op":"add","path":"/b","value":2},{"op":"test","path":"/a","value":99}]`)

	out, err := ApplyPatch(document, patch)
	if !errors.Is(err, ErrTestFailed) {
		t.Fatalf("ApplyPatch error = %v, want ErrTestFailed", err)
	}
	if out != nil {
		t.Fatalf("ApplyPatch returned %q with an error, want no document", out)
	}
	if string(document) != original {
		t.Fatalf("failed patch changed the input to %q", document)
	}

	// The document is still usable after the failure.
	out, err = ApplyPatch(document, jsontext.Value(`[{"op":"add","path":"/b","value":2}]`))
	if err != nil {
		t.Fatalf("ApplyPatch after a failure: %v", err)
	}
	if want := `{ "a" : 1, "b" : 2 }`; string(out) != want {
		t.Fatalf("ApplyPatch = %q, want %q", out, want)
	}
}

func TestApplyPatchErrors(t *testing.T) {
	//nolint:govet // the table reads best with related strings together.
	tests := []struct {
		name     string
		document string
		patch    string
		want     error
	}{
		{
			name:     "remove missing member",
			document: `{"a":1}`,
			patch:    `[{"op":"remove","path":"/x"}]`,
			want:     ErrNotFound,
		},
		{
			name:     "remove out of range",
			document: `[1,2]`,
			patch:    `[{"op":"remove","path":"/2"}]`,
			want:     ErrNotFound,
		},
		{
			name:     "add beyond the end",
			document: `[1,2]`,
			patch:    `[{"op":"add","path":"/3","value":3}]`,
			want:     ErrNotFound,
		},
		{
			name:     "replace missing member",
			document: `{"a":1}`,
			patch:    `[{"op":"replace","path":"/b","value":2}]`,
			want:     ErrNotFound,
		},
		{
			name:     "move from a missing member",
			document: `{"a":1}`,
			patch:    `[{"op":"move","from":"/b","path":"/c"}]`,
			want:     ErrNotFound,
		},
		{
			name:     "copy from a missing member",
			document: `{"a":1}`,
			patch:    `[{"op":"copy","from":"/b","path":"/c"}]`,
			want:     ErrNotFound,
		},
		{
			name:     "test mismatch",
			document: `{"a":1}`,
			patch:    `[{"op":"test","path":"/a","value":2}]`,
			want:     ErrTestFailed,
		},
		{
			name:     "test missing member",
			document: `{"a":1}`,
			patch:    `[{"op":"test","path":"/b","value":1}]`,
			want:     ErrNotFound,
		},
		{
			name:     "move into its own child",
			document: `{"a":{"b":1}}`,
			patch:    `[{"op":"move","from":"/a","path":"/a/c"}]`,
			want:     ErrInvalid,
		},
		{
			name:     "remove root",
			document: `{"a":1}`,
			patch:    `[{"op":"remove","path":""}]`,
			want:     ErrInvalid,
		},
		{
			name:     "unknown operation",
			document: `{"a":1}`,
			patch:    `[{"op":"frobnicate","path":"/a"}]`,
			want:     ErrInvalid,
		},
		{
			name:     "missing value",
			document: `{"a":1}`,
			patch:    `[{"op":"add","path":"/b"}]`,
			want:     ErrInvalid,
		},
		{
			name:     "missing from",
			document: `{"a":1}`,
			patch:    `[{"op":"move","path":"/b"}]`,
			want:     ErrInvalid,
		},
		{
			name:     "missing path",
			document: `{"a":1}`,
			patch:    `[{"op":"remove"}]`,
			want:     ErrInvalid,
		},
		{
			name:     "malformed pointer",
			document: `{"a":1}`,
			patch:    `[{"op":"remove","path":"a"}]`,
			want:     ErrInvalid,
		},
		{
			name:     "descend into a scalar",
			document: `{"a":1}`,
			patch:    `[{"op":"test","path":"/a/b","value":1}]`,
			want:     ErrInvalid,
		},
		{
			name:     "malformed patch document",
			document: `{"a":1}`,
			patch:    `{}`,
			want:     ErrInvalid,
		},
		{
			name:     "malformed operation",
			document: `{"a":1}`,
			patch:    `[1]`,
			want:     ErrInvalid,
		},
		{
			name:     "malformed document",
			document: `{`,
			patch:    `[]`,
			want:     ErrInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := ApplyPatch(jsontext.Value(tt.document), jsontext.Value(tt.patch))
			if !errors.Is(err, tt.want) {
				t.Fatalf("ApplyPatch error = %v, want %v", err, tt.want)
			}
			if out != nil {
				t.Fatalf("ApplyPatch returned %q with an error, want no document", out)
			}
			var jsonErr *Error
			if !errors.As(err, &jsonErr) {
				t.Fatalf("ApplyPatch error = %T, want *Error", err)
			}
			if jsonErr.Op != "ApplyPatch" {
				t.Fatalf("ApplyPatch error op = %q, want ApplyPatch", jsonErr.Op)
			}
		})
	}
}

func FuzzApplyPatch(f *testing.F) {
	f.Add([]byte(`{"a":1}`), []byte(`[]`))
	f.Add([]byte(`{"a":[1,2],"b":{"c":true}}`), []byte(`[{"op":"add","path":"/a/-","value":3}]`))
	f.Add([]byte(`[1,2,3]`), []byte(`[{"op":"move","from":"/0","path":"/2"}]`))
	f.Add([]byte(`{"a":1}`), []byte(`[{"op":"test","path":"/a","value":1}]`))
	f.Add([]byte(`{"a":1}`), []byte(`[{"op":"remove","path":"/b"}]`))
	f.Add([]byte(`not json`), []byte(`[]`))
	f.Add([]byte(`{"a":1}`), []byte(`not json`))

	f.Fuzz(func(t *testing.T, document, patch []byte) {
		documentValue := jsontext.Value(document)
		patchValue := jsontext.Value(patch)
		if !documentValue.IsValid() || !patchValue.IsValid() {
			return
		}

		out, err := ApplyPatch(documentValue, patchValue)
		if err != nil {
			if out != nil {
				t.Fatalf("ApplyPatch returned %q with error %v", out, err)
			}
			return
		}
		if !out.IsValid() {
			t.Fatalf("ApplyPatch produced invalid JSON %q from %q and %q", out, document, patch)
		}
	})
}
