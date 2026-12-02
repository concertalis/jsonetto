package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"
)

//nolint:govet // fieldalignment: the declaration order is the point of the test.
type sourceOrderDocument struct {
	Zeta  string `json:"zeta"`
	Alpha string `json:"alpha"`
	Count int    `json:"count"`
	Note  string `json:"note,omitzero"`
}

// TestDocumentEditKeepsSourceOrder is the first acceptance criterion: editing
// one field and re-marshalling keeps every other member in source order. The
// struct declaration order is deliberately different from the source order.
func TestDocumentEditKeepsSourceOrder(t *testing.T) {
	source := []byte(`{"alpha":"first","zeta":"last","count":1,"note":"kept"}`)

	doc, err := DecodeDocument[sourceOrderDocument](source)
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	doc.Value.Alpha = "edited"

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want := `{"alpha":"edited","zeta":"last","count":1,"note":"kept"}`
	if string(out) != want {
		t.Fatalf("Marshal = %s, want %s", out, want)
	}
	if string(source) != `{"alpha":"first","zeta":"last","count":1,"note":"kept"}` {
		t.Fatalf("DecodeDocument or Marshal mutated the caller's source: %s", source)
	}
}

//nolint:govet // fieldalignment: the declaration order is the point of the test.
type removedDocument struct {
	Keep string `json:"keep"`
	Drop int    `json:"drop,omitzero"`
	Tail string `json:"tail"`
}

// TestDocumentRemovedFieldIsNotResurrected is the second acceptance criterion:
// a field removed from the value is never written back, even though the source
// carried it.
func TestDocumentRemovedFieldIsNotResurrected(t *testing.T) {
	doc, err := DecodeDocument[removedDocument]([]byte(`{"keep":"a","drop":7,"tail":"c"}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	doc.Value.Drop = 0 // omitzero renders this member as absent.

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"keep":"a","tail":"c"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
	if bytes.Contains(out, []byte(`"drop"`)) {
		t.Fatalf("Marshal resurrected the removed member: %s", out)
	}
}

//nolint:govet // fieldalignment: the declaration order is the point of the test.
type pointerRemovedDocument struct {
	Keep string  `json:"keep"`
	Drop *string `json:"drop,omitempty"`
}

func TestDocumentNilPointerIsNotResurrected(t *testing.T) {
	doc, err := DecodeDocument[pointerRemovedDocument]([]byte(`{"keep":"a","drop":"b"}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	doc.Value.Drop = nil

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"keep":"a"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

type addedDocument struct {
	Alpha string `json:"alpha"`
	Beta  string `json:"beta,omitzero"`
	Gamma string `json:"gamma,omitzero"`
}

func TestDocumentAddedFieldsAppendInDeclarationOrder(t *testing.T) {
	doc, err := DecodeDocument[addedDocument]([]byte(`{"alpha":"a"}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	doc.Value.Beta = "b"
	doc.Value.Gamma = "g"

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"alpha":"a","beta":"b","gamma":"g"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

type personDocument struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func TestDocumentUnknownReject(t *testing.T) {
	_, err := DecodeDocument[personDocument]([]byte(`{"name":"Alice","extra":true,"age":30}`))
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("DecodeDocument error = %v, want ErrUnknownField", err)
	}
	var jsonErr *Error
	if !errors.As(err, &jsonErr) {
		t.Fatalf("error %v is not *Error", err)
	}
	if jsonErr.Field != "extra" {
		t.Fatalf("error field = %q, want extra", jsonErr.Field)
	}
}

func TestDocumentUnknownRetain(t *testing.T) {
	source := []byte(`{"name":"Alice","extra":{"n":1},"age":30}`)
	doc, err := DecodeDocument[personDocument](source, DecodeOptions{Unknown: UnknownRetain})
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}

	unknown := doc.UnknownFields()
	if len(unknown) != 1 {
		t.Fatalf("retained %d members, want 1: %v", len(unknown), unknown)
	}
	if got, want := string(unknown["extra"]), `{"n":1}`; got != want {
		t.Fatalf("retained extra = %s, want %s", got, want)
	}

	unknown["extra"] = jsontext.Value(`false`)
	if got := string(doc.UnknownFields()["extra"]); got != `{"n":1}` {
		t.Fatalf("UnknownFields returned the document's own map: %s", got)
	}

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"name":"Alice","extra":{"n":1},"age":30}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

func TestDocumentUnknownDiscard(t *testing.T) {
	source := []byte(`{"name":"Alice","extra":true,"age":30}`)
	doc, err := DecodeDocument[personDocument](source, DecodeOptions{Unknown: UnknownDiscard})
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	if doc.UnknownFields() != nil {
		t.Fatal("discard policy retained members")
	}

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"name":"Alice","age":30}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

type numberDocument struct {
	Name string         `json:"name"`
	Raw  jsontext.Value `json:"raw"`
}

func TestDocumentNumberLexemes(t *testing.T) {
	doc, err := DecodeDocument[numberDocument]([]byte(`{"name":"n","raw":1.2300e+04}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	doc.Value.Name = "m"

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"name":"m","raw":1.2300e+04}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

func TestDocumentUnknownNumberLexeme(t *testing.T) {
	source := []byte(`{"name":"Alice","extra":1.2300,"age":30}`)
	doc, err := DecodeDocument[personDocument](source, DecodeOptions{Unknown: UnknownRetain})
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}

	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"name":"Alice","extra":1.2300,"age":30}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

type nullDocument struct {
	Name *string `json:"name"`
	Age  int     `json:"age"`
}

func TestDocumentNullIsPresent(t *testing.T) {
	doc, err := DecodeDocument[nullDocument]([]byte(`{"name":null,"age":1}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"name":null,"age":1}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

func TestDocumentOrderPolicies(t *testing.T) {
	doc, err := DecodeDocument[personDocument]([]byte(`{"name":"Alice","age":30}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}

	tests := []struct {
		name    string
		options MarshalOptions
		want    string
	}{
		{"preserve", MarshalOptions{}, `{"name":"Alice","age":30}`},
		{"declaration", MarshalOptions{Order: OrderDeclaration}, `{"name":"Alice","age":30}`},
		{"lexical", MarshalOptions{Order: OrderLexical}, `{"age":30,"name":"Alice"}`},
		{
			"custom",
			MarshalOptions{Order: OrderCustom, Permutation: []string{"age", "name"}},
			`{"age":30,"name":"Alice"}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out, err := Marshal(doc, test.options)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(out) != test.want {
				t.Fatalf("Marshal = %s, want %s", out, test.want)
			}
		})
	}

	bad := []MarshalOptions{
		{Order: OrderCustom},
		{Order: OrderCustom, Permutation: []string{"name"}},
		{Order: OrderCustom, Permutation: []string{"name", "name"}},
		{Order: OrderCustom, Permutation: []string{"name", "missing"}},
	}
	for _, options := range bad {
		if _, err := Marshal(doc, options); !errors.Is(err, ErrInvalidPermutation) {
			t.Fatalf("permutation %v error = %v, want ErrInvalidPermutation", options.Permutation, err)
		}
	}
}

func TestDocumentIndent(t *testing.T) {
	doc, err := DecodeDocument[personDocument]([]byte(`{"name":"Alice","age":30}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	out, err := Marshal(doc, MarshalOptions{Indent: "  "})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want := "{\n  \"name\": \"Alice\",\n  \"age\": 30\n}"
	if string(out) != want {
		t.Fatalf("Marshal = %q, want %q", out, want)
	}
	if _, err := Marshal(doc, MarshalOptions{Indent: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-whitespace indent error = %v, want ErrInvalid", err)
	}
}

func TestDocumentErrors(t *testing.T) {
	//nolint:govet // fieldalignment: the table reads name, data, options, error.
	tests := []struct {
		name    string
		data    string
		options DecodeOptions
		want    error
	}{
		{"not an object", `[1,2]`, DecodeOptions{}, ErrInvalid},
		{"malformed", `{"name":`, DecodeOptions{}, ErrInvalid},
		{"trailing data", `{"name":"a"} {}`, DecodeOptions{}, ErrInvalid},
		{"duplicate key", `{"name":"a","name":"b"}`, DecodeOptions{}, ErrDuplicateKey},
		{"empty", ``, DecodeOptions{}, ErrInvalid},
		{"negative max size", `{}`, DecodeOptions{MaxSize: -1}, ErrInvalid},
		{"negative max depth", `{}`, DecodeOptions{MaxDepth: -1}, ErrInvalid},
		{"max size", `{"name":"Alice"}`, DecodeOptions{MaxSize: 4}, ErrLimitExceeded},
		{"max depth", `{"name":{"nested":true}}`, DecodeOptions{MaxDepth: 1}, ErrLimitExceeded},
		{"unknown policy", `{}`, DecodeOptions{Unknown: UnknownPolicy(9)}, ErrInvalid},
		{"unknown order", `{}`, DecodeOptions{Order: OrderPolicy(9)}, ErrInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := DecodeDocument[personDocument]([]byte(test.data), test.options)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if err != nil {
				var jsonErr *Error
				if !errors.As(err, &jsonErr) {
					t.Fatalf("error %v is not *Error", err)
				}
				if strings.Contains(jsonErr.Error(), "{") {
					t.Fatalf("Error() leaked a JSON payload: %q", jsonErr.Error())
				}
			}
		})
	}
}

func TestDocumentNonStructValue(t *testing.T) {
	doc, err := DecodeDocument[map[string]any]([]byte(`{"a":1}`))
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}
	out, err := Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"a":1}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}
