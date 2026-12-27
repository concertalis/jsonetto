package jsonetto

import (
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"
)

func TestStandardizeJSONC(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"standard JSON is unchanged", "{ \"a\" : 1.0 }\n", "{ \"a\" : 1.0 }\n"},
		{"line comment", "{\"a\":1} // x", "{\"a\":1}     "},
		{"line comment ends at a carriage return", "// x\r{}", "    \r{}"},
		{"block comment keeps line breaks", "/* a\r\n b */{}", "    \r\n     {}"},
		{"shortest block comment", "/**/1", "    1"},
		{"comment bytes need not be UTF-8", "/*\xff*/1", "     1"},
		{"trailing commas", `{"a":[1,],}`, `{"a":[1 ] }`},
		{"trailing comma before a comment", "[1, // x\n]", "[1      \n]"},
		{"markers inside strings", `{"u":"https://x/*,]*/"}`, `{"u":"https://x/*,]*/"}`},
		{"escaped quote", `["\"//",]`, `["\"//" ]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := []byte(tt.in)
			got, err := StandardizeJSONC(in)
			if err != nil {
				t.Fatalf("StandardizeJSONC: %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("StandardizeJSONC = %q, want %q", got, tt.want)
			}
			if string(in) != tt.in {
				t.Fatalf("input was modified: %q", in)
			}
		})
	}
}

func TestStandardizeJSONCRejects(t *testing.T) {
	for _, in := range []string{
		``, `// only`, `/* open`, `/*/`, `/`, `{"a":1}/`, `[,]`, `{,}`, `[1,,]`,
		`{"a":,}`, `[1],`, `{"a":1,"a":2}`, `["open`, "\"a\xff\"",
	} {
		t.Run(in, func(t *testing.T) {
			got, err := StandardizeJSONC([]byte(in))
			if !errors.Is(err, ErrInvalid) || got != nil {
				t.Fatalf("StandardizeJSONC = %q, %v, want ErrInvalid", got, err)
			}
			if jsonErr, ok := errors.AsType[*Error](err); !ok || jsonErr.Op != "StandardizeJSONC" {
				t.Fatalf("error = %#v, want Op StandardizeJSONC", err)
			}
		})
	}
}

const jsoncConfig = `// My settings
{
  // Look and feel
  "theme": "dark", // easy on the eyes
  "mcp": {
    /* keep this one */
    "first": { "url": "https://x.test/a" }, // primary
    // "old": {},
    "second": { "n": 1.0 } // backup
  },
  "list": [
    1, // one
    2,
  ],
}
// end
`

func TestApplyPatchJSONC(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		patch string
		want  string
	}{
		{
			"append after a trailing line comment",
			jsoncConfig,
			`[{"op":"add","path":"/mcp/third","value":{"x":1}}]`,
			strings.Replace(jsoncConfig, "1.0 } // backup\n", "1.0 }, // backup\n    \"third\": {\"x\":1}\n", 1),
		},
		{
			"append keeps the trailing comma style",
			jsoncConfig,
			`[{"op":"add","path":"/new","value":true},{"op":"add","path":"/list/-","value":3}]`,
			strings.Replace(jsoncConfig, "    2,\n  ],\n", "    2,\n    3,\n  ],\n  \"new\": true,\n", 1),
		},
		{
			"insert in the middle and at the start",
			jsoncConfig,
			`[{"op":"add","path":"/list/1","value":1.5},{"op":"add","path":"/list/0","value":0}]`,
			strings.Replace(jsoncConfig, "[\n    1, // one\n", "[\n    0,\n    1, // one\n    1.5,\n", 1),
		},
		{
			"replace touches only the value",
			jsoncConfig,
			`[{"op":"replace","path":"/theme","value":"light"}]`,
			strings.Replace(jsoncConfig, `"dark"`, `"light"`, 1),
		},
		{
			"remove takes its own line comment and leaves the ones above",
			jsoncConfig,
			`[{"op":"remove","path":"/mcp/first"}]`,
			strings.Replace(jsoncConfig, "    \"first\": { \"url\": \"https://x.test/a\" }, // primary\n", "", 1),
		},
		{
			"remove the last member takes the comma before it",
			jsoncConfig,
			`[{"op":"remove","path":"/mcp/second"}]`,
			strings.Replace(jsoncConfig, "}, // primary\n    // \"old\": {},\n    \"second\": { \"n\": 1.0 } // backup\n", "} // primary\n    // \"old\": {},\n", 1),
		},
		{
			"add then remove restores the document",
			jsoncConfig,
			`[{"op":"add","path":"/list/-","value":3},{"op":"remove","path":"/list/2"}]`,
			jsoncConfig,
		},
		{
			"test reads through comments and trailing commas",
			jsoncConfig,
			`[{"op":"test","path":"/list","value":[1,2]}]`,
			jsoncConfig,
		},
		{
			"replace the root keeps outer comments",
			"// a\n{} // b\n",
			`[{"op":"replace","path":"","value":[1]}]`,
			"// a\n[1] // b\n",
		},
		{
			"add at the root keeps outer comments",
			"/* a */ 1",
			`[{"op":"add","path":"","value":2}]`,
			"/* a */ 2",
		},
		{
			"move carries inner comments",
			"{\n  \"a\": [1 /* x */],\n  \"b\": {}\n}",
			`[{"op":"move","from":"/a","path":"/b/a"}]`,
			"{\n  \"b\": {\"a\": [1 /* x */]}\n}",
		},
		{
			"copy carries inner comments",
			`{"a": [1 /* x */,]}`,
			`[{"op":"copy","from":"/a","path":"/b"}]`,
			`{"a": [1 /* x */,],"b": [1 /* x */,]}`,
		},
		{"empty object", `{}`, `[{"op":"add","path":"/a","value":1}]`, `{"a":1}`},
		{"empty object on two lines", "{\n}\n", `[{"op":"add","path":"/a","value":1}]`, "{\n  \"a\": 1\n}\n"},
		{
			"empty object with only comments",
			"{\n\t// add servers here\n}\n",
			`[{"op":"add","path":"/a","value":1}]`,
			"{\n\t// add servers here\n\t\"a\": 1\n}\n",
		},
		{
			"nested empty object uses the document's indentation",
			"{\n    \"m\": { // none yet\n    }\n}",
			`[{"op":"add","path":"/m/a","value":1}]`,
			"{\n    \"m\": { // none yet\n        \"a\": 1\n    }\n}",
		},
		{"empty array with an inline comment", `[ /* x */ ]`, `[{"op":"add","path":"/-","value":1}]`, `[ /* x */ 1 ]`},
		{"CRLF", "{\r\n  \"a\": 1 // x\r\n}\r\n", `[{"op":"add","path":"/b","value":2}]`, "{\r\n  \"a\": 1, // x\r\n  \"b\": 2\r\n}\r\n"},
		{"CRLF remove", "{\r\n  \"a\": 1, // x\r\n  \"b\": 2\r\n}", `[{"op":"remove","path":"/a"}]`, "{\r\n  \"b\": 2\r\n}"},
		{"inline append", `{ "a": 1 }`, `[{"op":"add","path":"/b","value":2}]`, `{ "a": 1, "b": 2 }`},
		{"inline append after a block comment", `[1, 2 /* two */]`, `[{"op":"add","path":"/-","value":3}]`, `[1, 2, /* two */ 3]`},
		{"line comment never swallows a value", "{\"a\": 1 // x\n}", `[{"op":"add","path":"/b","value":2}]`, "{\"a\": 1, // x\n\"b\": 2\n}"},
		{"inline insert keeps the next value's comment", `[1, /* two */ 2]`, `[{"op":"add","path":"/1","value":9}]`, `[1, 9, /* two */ 2]`},
		{"inline remove first", `[1, 2, 3]`, `[{"op":"remove","path":"/0"}]`, `[2, 3]`},
		{"inline remove keeps the next value's comment", `[1, /* two */ 2]`, `[{"op":"remove","path":"/0"}]`, `[/* two */ 2]`},
		{"inline remove last", `[1, 2 /* two */]`, `[{"op":"remove","path":"/1"}]`, `[1]`},
		{"inline remove with a trailing comma", `[1, 2,]`, `[{"op":"remove","path":"/1"}]`, `[1,]`},
		{"remove the only value", "{\n  // why\n  \"a\": 1, // x\n}", `[{"op":"remove","path":"/a"}]`, "{\n  // why\n}"},
		{
			"comma on a later line keeps the comment before it",
			"[\n  1\n  // about two\n  , 2\n]",
			`[{"op":"remove","path":"/0"}]`,
			"[\n  // about two\n   2\n]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := []byte(tt.in)
			got, err := ApplyPatchJSONC(in, jsontext.Value(tt.patch))
			if err != nil {
				t.Fatalf("ApplyPatchJSONC: %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("ApplyPatchJSONC =\n%s\nwant\n%s", got, tt.want)
			}
			if string(in) != tt.in {
				t.Fatalf("input was modified: %q", in)
			}
		})
	}
}

func TestApplyPatchJSONCNoOpIsAnIndependentCopy(t *testing.T) {
	in := []byte(jsoncConfig)
	for _, patch := range []string{`[]`, `[{"op":"move","from":"/theme","path":"/theme"}]`} {
		got, err := ApplyPatchJSONC(in, jsontext.Value(patch))
		if err != nil {
			t.Fatalf("ApplyPatchJSONC: %v", err)
		}
		if string(got) != jsoncConfig {
			t.Fatalf("no-op patch changed the document:\n%s", got)
		}
		got[0] = 'X'
		if string(in) != jsoncConfig {
			t.Fatal("editing the result changed the input")
		}
	}
}

func TestApplyPatchJSONCErrors(t *testing.T) {
	tests := []struct {
		want     error
		document string
		patch    string
	}{
		{ErrInvalid, `{bad`, `[]`},
		{ErrInvalid, `{}`, `[] // comments are not allowed in the patch`},
		{ErrInvalid, `{}`, `{}`},
		{ErrInvalid, `{}`, `[{"op":"merge","path":""}]`},
		{ErrInvalid, `{}`, `[{"op":"remove","path":""}]`},
		{ErrInvalid, `{"a":1}`, `[{"op":"add","path":"/a/b","value":1}]`},
		{ErrInvalid, `{"a":{}}`, `[{"op":"move","from":"/a","path":"/a/b"}]`},
		{ErrInvalid, `[1]`, `[{"op":"add","path":"/01","value":1}]`},
		{ErrNotFound, `[1,]`, `[{"op":"add","path":"/2","value":1}]`},
		{ErrNotFound, `[1,]`, `[{"op":"remove","path":"/1"}]`},
		{ErrNotFound, `{}`, `[{"op":"remove","path":"/a"}]`},
		{ErrNotFound, `{}`, `[{"op":"replace","path":"/a","value":1}]`},
		{ErrNotFound, `{}`, `[{"op":"copy","from":"/a","path":"/b"}]`},
		{ErrNotFound, `{}`, `[{"op":"move","from":"/a","path":"/b"}]`},
		{ErrTestFailed, `{"a":1 /* 2 */}`, `[{"op":"replace","path":"/a","value":3},{"op":"test","path":"/a","value":2}]`},
	}
	for _, tt := range tests {
		t.Run(tt.document+tt.patch, func(t *testing.T) {
			got, err := ApplyPatchJSONC([]byte(tt.document), jsontext.Value(tt.patch))
			if !errors.Is(err, tt.want) || got != nil {
				t.Fatalf("ApplyPatchJSONC = %q, %v, want %v", got, err, tt.want)
			}
			if jsonErr, ok := errors.AsType[*Error](err); !ok || jsonErr.Op != "ApplyPatchJSONC" {
				t.Fatalf("error = %#v, want Op ApplyPatchJSONC", err)
			}
		})
	}
}
