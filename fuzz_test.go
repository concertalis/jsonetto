package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"slices"
	"testing"
)

// FuzzDecode checks that decoding arbitrary input into an ordered object either
// fails without panicking or produces an object that encodes and re-decodes
// stably. The seed corpus is small and deterministic.
func FuzzDecode(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{}`),
		[]byte(`{"a":1,"b":2}`),
		[]byte(`{"a":{"z":1,"a":2}}`),
		[]byte(`{"a":123456789012345678901234567890}`),
		[]byte(`{"a":1,"a":2}`),
		[]byte(`[1,2]`),
		[]byte(`null`),
		[]byte(`{"a":1`),
		[]byte(``),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		var o Object[jsontext.Value]
		if err := jsonv2.Unmarshal(data, &o); err != nil {
			// A rejection is a valid outcome; the object must simply not
			// claim a decoded value on a failed method call.
			return
		}

		out, err := jsonv2.Marshal(&o)
		if err != nil {
			t.Fatalf("marshal after decoding %q: %v", data, err)
		}

		var again Object[jsontext.Value]
		if decodeErr := jsonv2.Unmarshal(out, &again); decodeErr != nil {
			t.Fatalf("re-decode of %s: %v", out, decodeErr)
		}
		if !slices.Equal(o.Keys(), again.Keys()) {
			t.Fatalf("keys changed across the round trip: %v then %v", o.Keys(), again.Keys())
		}

		second, err := jsonv2.Marshal(&again)
		if err != nil {
			t.Fatalf("second marshal: %v", err)
		}
		if !bytes.Equal(out, second) {
			t.Fatalf("encoding is not stable: %s then %s", out, second)
		}
	})
}
