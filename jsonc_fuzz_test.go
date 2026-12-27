package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"slices"
	"testing"
)

// jsoncComments returns the comments of a valid JSONC document in order.
func jsoncComments(data []byte) []string {
	var comments []string
	for i := 0; i < len(data); {
		switch data[i] {
		case '"':
			end, err := scanLosslessString(data, i)
			if err != nil {
				return comments
			}
			i = end
		case '/':
			end, ok := jsoncCommentEnd(data, i)
			if !ok {
				return comments
			}
			comments = append(comments, string(data[i:end]))
			i = end
		default:
			i++
		}
	}
	return comments
}

func compactJSON(t *testing.T, value jsontext.Value) string {
	t.Helper()
	out := value.Clone()
	if err := out.Compact(jsontext.PreserveRawStrings(true)); err != nil {
		t.Fatalf("compact %q: %v", value, err)
	}
	return string(out)
}

// FuzzApplyPatchJSONC checks two properties on arbitrary documents. Patching a
// JSONC document means the same as patching its standardized form, member order
// and lexemes included, and a patch that only adds new values keeps every
// comment.
func FuzzApplyPatchJSONC(f *testing.F) {
	documents := []string{
		jsoncConfig,
		`{}`, `[]`, `[1,2,3,]`, `{"a":1,"b":[1 /* x */ , 2]}`,
		"{\n  \"a\": 1 // x\n  , \"b\": 2 /* y\n z */ }",
		"[ // x\r\n 1, /* y */ 2 // z\r\n]",
		"{\"a\"/*n*/:/*v*/1,/*b*/\"b\":{/*in*/}}",
		"[/*\n*/1,\r2]",
	}
	patches := []string{
		`[{"op":"add","path":"/new","value":{"k":[1.0]}}]`,
		`[{"op":"add","path":"/-","value":9}]`,
		`[{"op":"add","path":"/0","value":9}]`,
		`[{"op":"add","path":"/1","value":9}]`,
		`[{"op":"remove","path":"/a"}]`,
		`[{"op":"remove","path":"/b"}]`,
		`[{"op":"remove","path":"/0"}]`,
		`[{"op":"remove","path":"/1"}]`,
		`[{"op":"add","path":"/b/-","value":9},{"op":"remove","path":"/b/0"}]`,
		`[{"op":"move","from":"/a","path":"/b/a"}]`,
		`[{"op":"copy","from":"/b","path":"/c"},{"op":"replace","path":"/b","value":0}]`,
		`[{"op":"move","from":"/0","path":"/-"}]`,
	}
	for _, document := range documents {
		for _, patch := range patches {
			f.Add([]byte(document), []byte(patch))
		}
	}

	f.Fuzz(func(t *testing.T, document, patch []byte) {
		standard, err := StandardizeJSONC(document)
		if err != nil {
			return
		}
		if len(standard) != len(document) {
			t.Fatalf("standardized length %d, want %d", len(standard), len(document))
		}

		want, wantErr := ApplyPatch(standard, patch)
		got, gotErr := ApplyPatchJSONC(document, patch)
		if (wantErr == nil) != (gotErr == nil) {
			t.Fatalf("ApplyPatch error %v, ApplyPatchJSONC error %v\ndocument %q\npatch %s", wantErr, gotErr, document, patch)
		}
		if wantErr != nil {
			if !errors.Is(gotErr, errors.Unwrap(wantErr)) {
				t.Fatalf("ApplyPatch error %v, ApplyPatchJSONC error %v", wantErr, gotErr)
			}
			return
		}

		gotStandard, err := StandardizeJSONC(got)
		if err != nil {
			t.Fatalf("result is not JSONC: %v\ndocument %q\npatch %s\nresult %q", err, document, patch, got)
		}
		if g, w := compactJSON(t, gotStandard), compactJSON(t, want); g != w {
			t.Fatalf("result differs from ApplyPatch\ndocument %q\npatch %s\ngot  %s\nwant %s", document, patch, g, w)
		}

		if bytes.Equal(patch, []byte(patches[0])) && !bytes.Contains(standard, []byte(`"new"`)) {
			if before, after := jsoncComments(document), jsoncComments(got); !slices.Equal(before, after) {
				t.Fatalf("add lost comments\ndocument %q\nresult %q", document, got)
			}
		}
	})
}
