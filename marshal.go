package jsonetto

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"strings"
)

// MarshalJSONTo writes the object as a JSON object in member order. It
// implements jsonv2.MarshalerTo.
//
// Each value is encoded with encoding/json/v2, so a nested Object is written
// by its own MarshalJSONTo and keeps its order recursively. A jsontext.Value
// member is written as its raw bytes, which preserves the number lexeme;
// encoding into any or float64 is the caller's request for that
// representation.
func (o *Object[V]) MarshalJSONTo(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	if o != nil {
		for i := range o.entries {
			e := &o.entries[i]
			if err := enc.WriteToken(jsontext.String(e.key)); err != nil {
				return err
			}
			if err := jsonv2.MarshalEncode(enc, e.value); err != nil {
				return err
			}
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// UnmarshalJSONFrom reads one JSON object, preserving member order and
// rejecting duplicate names. It implements jsonv2.UnmarshalerFrom.
//
// Values of type jsontext.Value are read as raw bytes, so a number keeps its
// lexeme instead of being converted to float64. The receiver is replaced only
// after the whole object has decoded successfully.
func (o *Object[V]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	const op = "Object.UnmarshalJSONFrom"
	if o == nil {
		return invalid(op, "receiver", "nil object")
	}
	if dec.PeekKind() != jsontext.KindBeginObject {
		if dec.PeekKind() == jsontext.KindInvalid {
			if _, err := dec.ReadToken(); err != nil {
				return decodeFailure(op, "document", err)
			}
		}
		return invalid(op, "document", "want a JSON object")
	}
	if _, err := dec.ReadToken(); err != nil {
		return decodeFailure(op, "document", err)
	}

	fresh := NewObject[V]()
	for {
		nameToken, err := dec.ReadToken()
		if err != nil {
			return decodeFailure(op, "document", err)
		}
		if nameToken.Kind() == jsontext.KindEndObject {
			break
		}
		name := nameToken.String()
		var value V
		if err := jsonv2.UnmarshalDecode(dec, &value); err != nil {
			return decodeFailure(op, name, err)
		}
		if _, exists := fresh.Get(name); exists {
			return duplicate(op, name)
		}
		if err := fresh.Set(name, value); err != nil {
			return err
		}
	}

	*o = *fresh
	return nil
}

// decodeFailure classifies a failure raised while reading a member. A syntax
// failure or an early end of input is the caller's malformed value, so it
// becomes ErrInvalid. jsontext exports no sentinel for a duplicate member
// name, so the decoder's SyntacticError is recognised by its error text and
// JSON pointer and returned as ErrDuplicateKey; the duplicate-key tests pin
// that mapping. A nested *Error passes through unchanged. Anything else is a
// transport failure from the caller's reader and is returned as is.
func decodeFailure(op, field string, err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return invalid(op, field, "unexpected end of input")
	}
	if syn, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		if name, ok := duplicateName(syn); ok {
			return duplicate(op, name)
		}
		return invalid(op, field, "malformed JSON")
	}
	if _, ok := errors.AsType[*Error](err); ok {
		return err
	}
	return invalid(op, field, "cannot decode member")
}

func duplicateName(syn *jsontext.SyntacticError) (string, bool) {
	if syn.Err == nil || !strings.Contains(syn.Err.Error(), "duplicate object member name") {
		return "", false
	}
	_, name, found := strings.CutLast(string(syn.JSONPointer), "/")
	if !found {
		return "", true
	}
	name = strings.ReplaceAll(name, "~1", "/")
	name = strings.ReplaceAll(name, "~0", "~")
	return name, true
}
