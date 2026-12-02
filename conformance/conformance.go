// Package conformance holds checks that a Jsonetto implementation or an
// adapter built on it must satisfy. The checks are additive and are not part of
// the v0.1.0 contract in docs/adr/0001-public-contract.md: an adapter can call
// them against its own types without depending on anything but this module.
//
// The checks report through Reporter rather than *testing.T, so the package
// imports no test-only dependency and an adapter passes its own testing handle
// unchanged.
package conformance

import (
	jsonv2 "encoding/json/v2"
	"errors"

	"github.com/concertalis/jsonetto"
)

// Reporter is the part of testing.TB the checks use. *testing.T satisfies it.
type Reporter interface {
	Helper()
	Errorf(format string, args ...any)
}

// All runs every conformance check.
func All(r Reporter) {
	r.Helper()
	ObjectOrder(r)
	Documents(r)
	Canonicalization(r)
}

// ObjectOrder verifies the ordered-object contract: insertion order, in-place
// replacement, the insert and move operations, clone independence and a
// marshalling round trip.
func ObjectOrder(r Reporter) {
	r.Helper()

	var zero jsonetto.Object[int]
	if !zero.IsZero() || zero.Len() != 0 {
		r.Errorf("ObjectOrder: the zero value is not an empty object")
	}
	if err := zero.Set("only", 1); err != nil {
		r.Errorf("ObjectOrder: Set on the zero value: %v", err)
	}

	obj := jsonetto.NewObject[string]()
	for _, member := range [][2]string{{"a", "1"}, {"b", "2"}} {
		if err := obj.Set(member[0], member[1]); err != nil {
			r.Errorf("ObjectOrder: Set(%q): %v", member[0], err)
		}
	}
	if err := obj.Set("a", "one"); err != nil {
		r.Errorf("ObjectOrder: replacing Set: %v", err)
	}
	if got := obj.Keys(); !equalStrings(got, []string{"a", "b"}) {
		r.Errorf("ObjectOrder: replacement changed order: %v", got)
	}
	if err := obj.InsertBefore("b", "ab", "1.5"); err != nil {
		r.Errorf("ObjectOrder: InsertBefore: %v", err)
	}
	if err := obj.InsertAfter("a", "aa", "1.25"); err != nil {
		r.Errorf("ObjectOrder: InsertAfter: %v", err)
	}
	if err := obj.Move("b", "a", jsonetto.PositionAfter); err != nil {
		r.Errorf("ObjectOrder: Move: %v", err)
	}
	want := []string{"aa", "ab", "b", "a"}
	if got := obj.Keys(); !equalStrings(got, want) {
		r.Errorf("ObjectOrder: Keys() = %v, want %v", got, want)
	}

	if err := obj.InsertBefore("missing", "x", "0"); !errors.Is(err, jsonetto.ErrUnknownAnchor) {
		r.Errorf("ObjectOrder: unknown anchor did not return ErrUnknownAnchor: %v", err)
	}
	if err := obj.InsertBefore("a", "a", "1"); !errors.Is(err, jsonetto.ErrDuplicateKey) {
		r.Errorf("ObjectOrder: duplicate insert did not return ErrDuplicateKey: %v", err)
	}

	clone := obj.Clone()
	if _, ok := clone.Delete("a"); !ok {
		r.Errorf("ObjectOrder: Delete on a clone reported a missing key")
	}
	if clone.Len() != obj.Len()-1 {
		r.Errorf("ObjectOrder: clone is not independent: %d and %d members", clone.Len(), obj.Len())
	}

	out, err := jsonv2.Marshal(obj)
	if err != nil {
		r.Errorf("ObjectOrder: Marshal: %v", err)
		return
	}
	if got, want := string(out), `{"aa":"1.25","ab":"1.5","b":"2","a":"one"}`; got != want {
		r.Errorf("ObjectOrder: Marshal = %s, want %s", got, want)
	}

	var decoded jsonetto.Object[string]
	if err := jsonv2.Unmarshal(out, &decoded); err != nil {
		r.Errorf("ObjectOrder: Unmarshal: %v", err)
		return
	}
	if got := decoded.Keys(); !equalStrings(got, want) {
		r.Errorf("ObjectOrder: decode order = %v, want %v", got, want)
	}
}

// documentOrder is the struct the document checks decode into. Its declaration
// order is deliberately not the source order.
//
//nolint:govet // fieldalignment: the declaration order is deliberately not the source order.
type documentOrder struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Note  string `json:"note,omitzero"`
}

// Documents verifies the typed-document contract: the source order survives an
// edit, a removed field is not resurrected, and the unknown-member and limit
// policies behave as their names say.
func Documents(r Reporter) {
	r.Helper()

	source := []byte(`{"count":1,"name":"first","note":"kept"}`)
	doc, err := jsonetto.DecodeDocument[documentOrder](source)
	if err != nil {
		r.Errorf("Documents: DecodeDocument: %v", err)
		return
	}
	doc.Value.Name = "edited"
	out, err := jsonetto.Marshal(doc)
	if err != nil {
		r.Errorf("Documents: Marshal: %v", err)
		return
	}
	if got, want := string(out), `{"count":1,"name":"edited","note":"kept"}`; got != want {
		r.Errorf("Documents: edited marshal = %s, want %s", got, want)
	}

	removed, err := jsonetto.DecodeDocument[documentOrder](source)
	if err != nil {
		r.Errorf("Documents: DecodeDocument before removal: %v", err)
		return
	}
	removed.Value.Note = ""
	out, err = jsonetto.Marshal(removed)
	if err != nil {
		r.Errorf("Documents: Marshal after removal: %v", err)
		return
	}
	if got, want := string(out), `{"count":1,"name":"first"}`; got != want {
		r.Errorf("Documents: removed field was resurrected: %s, want %s", got, want)
	}

	retained, err := jsonetto.DecodeDocument[documentOrder](
		[]byte(`{"name":"first","count":7,"extra":42}`),
		jsonetto.DecodeOptions{Unknown: jsonetto.UnknownRetain},
	)
	if err != nil {
		r.Errorf("Documents: UnknownRetain decode: %v", err)
		return
	}
	if got, want := string(retained.UnknownFields()["extra"]), "42"; got != want {
		r.Errorf("Documents: retained unknown member = %q, want %q", got, want)
	}
	out, err = jsonetto.Marshal(retained)
	if err != nil {
		r.Errorf("Documents: UnknownRetain marshal: %v", err)
		return
	}
	if got, want := string(out), `{"name":"first","count":7,"extra":42}`; got != want {
		r.Errorf("Documents: UnknownRetain output = %s, want %s", got, want)
	}

	if _, err := jsonetto.DecodeDocument[documentOrder]([]byte(`{"name":"first","extra":42}`)); !errors.Is(err, jsonetto.ErrUnknownField) {
		r.Errorf("Documents: default policy did not return ErrUnknownField: %v", err)
	}
	if _, err := jsonetto.DecodeDocument[documentOrder](
		[]byte(`{"name":"first"}`),
		jsonetto.DecodeOptions{MaxSize: 4},
	); !errors.Is(err, jsonetto.ErrLimitExceeded) {
		r.Errorf("Documents: MaxSize did not return ErrLimitExceeded: %v", err)
	}
	if _, err := jsonetto.DecodeDocument[documentOrder](
		[]byte(`{"name":"first","count":2}`),
		jsonetto.DecodeOptions{Order: jsonetto.OrderCustom, Permutation: []string{"name"}},
	); !errors.Is(err, jsonetto.ErrInvalidPermutation) {
		r.Errorf("Documents: incomplete permutation did not return ErrInvalidPermutation: %v", err)
	}
}

// Canonicalization verifies the RFC 8785 vectors that distinguish JCS from a
// plain sort: number rewriting, minimal string escaping and member sorting.
func Canonicalization(r Reporter) {
	r.Helper()

	vectors := []struct {
		name string
		in   string
		want string
	}{
		{"whitespace and order", `{ "b" : 2, "a" : 1.0 }`, `{"a":1,"b":2}`},
		{"number exponent", `{"n":1e10}`, `{"n":10000000000}`},
		{"beyond 2^53", `{"n":9007199254740993}`, `{"n":9007199254740992}`},
		{"minimal string escaping", `{"s":"\u00e9\u0041"}`, `{"s":"éA"}`},
		{"nested objects", `{"b":{"z":1,"a":2},"a":[]}`, `{"a":[],"b":{"a":2,"z":1}}`},
	}
	for _, vector := range vectors {
		got, err := jsonetto.Canonicalize([]byte(vector.in))
		if err != nil {
			r.Errorf("Canonicalization: %s: %v", vector.name, err)
			continue
		}
		if string(got) != vector.want {
			r.Errorf("Canonicalization: %s = %s, want %s", vector.name, got, vector.want)
		}
	}

	input := []byte(`{ "a" : 1 }`)
	if _, err := jsonetto.Canonicalize(input); err != nil {
		r.Errorf("Canonicalization: valid input: %v", err)
	}
	if got, want := string(input), `{ "a" : 1 }`; got != want {
		r.Errorf("Canonicalization: mutated the caller's slice: %s", got)
	}
	if _, err := jsonetto.Canonicalize([]byte(`{"a":`)); !errors.Is(err, jsonetto.ErrInvalid) {
		r.Errorf("Canonicalization: malformed input did not return ErrInvalid: %v", err)
	}
}

// RoundTrip decodes source into T, applies edit, marshals the result and
// reports unless the output equals want. An adapter uses it to prove that its
// own type survives the typed-document round trip with the source member order
// intact. A nil edit leaves the value untouched.
func RoundTrip[T any](
	r Reporter,
	name string,
	source []byte,
	edit func(*T),
	want string,
	options ...jsonetto.DecodeOptions,
) {
	r.Helper()

	doc, err := jsonetto.DecodeDocument[T](source, options...)
	if err != nil {
		r.Errorf("%s: DecodeDocument: %v", name, err)
		return
	}
	if edit != nil {
		edit(&doc.Value)
	}
	out, err := jsonetto.Marshal(doc)
	if err != nil {
		r.Errorf("%s: Marshal: %v", name, err)
		return
	}
	if string(out) != want {
		r.Errorf("%s: Marshal = %s, want %s", name, out, want)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
