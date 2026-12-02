package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
)

// Document is a typed JSON object reconciled with the source it was decoded
// from.
//
// Value is the editable typed value. The unexported fields retain the source
// member order and, when the retain policy is in force, the raw members that
// the target type does not name. Marshal reconciles Value with that retained
// state:
//
//   - a member present in the source keeps its source position;
//   - a member added to Value after decoding is appended in the target type's
//     declaration order;
//   - a member the source carried but Value no longer renders is never
//     resurrected, so a field removed with omitzero, omitempty or a nil pointer
//     stays removed;
//   - omitzero and omitempty are honoured exactly as encoding/json/v2 honours
//     them, and null is a present value rather than an absence;
//   - number lexemes are retained in a jsontext.Value field or in a retained
//     unknown member, while decoding into any or float64 asks for that
//     representation.
//
// A renamed field is not guessed at. With UnknownReject, the default, a source
// name that the target type no longer names fails DecodeDocument with
// ErrUnknownField. With UnknownRetain it stays an unknown member and with
// UnknownDiscard it is dropped. Marshal returns ErrInvalid rather than write a
// member that cannot be reconciled.
//
// A Document is owned by its caller. It is safe for concurrent reads only
// while no goroutine mutates Value. The contract adds no lock.
//
//nolint:govet // fieldalignment cannot size a type parameter.
type Document[T any] struct {
	Value T

	order   []string
	source  []byte
	unknown map[string]jsontext.Value
}

// DecodeDocument reads one JSON object into T and retains the source member
// order, the presence of each member and, under UnknownRetain, the raw unknown
// members.
//
// T is normally a struct or a pointer to one. A non-struct T still retains the
// source order, but the unknown-member policies and reconciliation do not
// apply because the type consumes the whole object.
//
// DecodeOptions merge in order: a later non-zero field wins and a zero field
// takes the documented default. Passing no options keeps UnknownReject and
// OrderPreserve.
func DecodeDocument[T any](data []byte, options ...DecodeOptions) (Document[T], error) {
	const op = "DecodeDocument"

	opts := resolveDecodeOptions(options)
	if err := opts.validate(op); err != nil {
		return Document[T]{}, err
	}
	if err := checkDecodeLimits(op, data, opts); err != nil {
		return Document[T]{}, err
	}

	members, order, err := readObjectMembers(op, data)
	if err != nil {
		return Document[T]{}, err
	}

	names := jsonNamesFor[T]()
	if names.structBacked && opts.Unknown == UnknownReject {
		for _, name := range order {
			if !names.known(name) {
				return Document[T]{}, unknownField(op, name)
			}
		}
	}
	if opts.Order == OrderCustom {
		if err := validatePermutation(op, order, opts.Permutation); err != nil {
			return Document[T]{}, err
		}
	}

	var value T
	var unmarshalOpts []jsonv2.Options
	if names.structBacked && opts.Unknown == UnknownReject {
		unmarshalOpts = append(unmarshalOpts, jsonv2.RejectUnknownMembers(true))
	}
	if err := jsonv2.Unmarshal(data, &value, unmarshalOpts...); err != nil {
		return Document[T]{}, decodeDocumentError(op, "document", err)
	}

	doc := Document[T]{
		Value:  value,
		order:  order,
		source: slices.Clone(data),
	}
	if names.structBacked && opts.Unknown == UnknownRetain {
		doc.unknown = make(map[string]jsontext.Value)
		for _, name := range order {
			if names.known(name) {
				continue
			}
			doc.unknown[name] = members[name].Clone()
		}
	}
	return doc, nil
}

// Marshal renders doc.Value as JSON and reconciles it with the source the
// document was decoded from. The behaviour of an explicit order is a rendering
// choice; it never changes the source order the document retains.
//
// MarshalOptions merge in order: a later non-zero field wins and a zero field
// takes the documented default. Passing no options keeps OrderPreserve and
// compact output.
func Marshal[T any](doc Document[T], options ...MarshalOptions) ([]byte, error) {
	const op = "Marshal"

	opts := resolveMarshalOptions(options)
	if err := opts.validate(op); err != nil {
		return nil, err
	}

	current, err := jsonv2.Marshal(doc.Value)
	if err != nil {
		return nil, invalid(op, "document", "value cannot be marshaled")
	}
	if !isObjectJSON(current) {
		if opts.Order == OrderCustom {
			return nil, invalidPermutation(op, "options.permutation", "custom order requires a JSON object")
		}
		return reformatJSON(op, current, opts.Indent)
	}

	currentMembers, currentOrder, err := readObjectMembers(op, current)
	if err != nil {
		return nil, err
	}

	sourceOrder := doc.order
	if sourceOrder == nil && len(doc.source) > 0 {
		if _, sourceOrder, err = readObjectMembers(op, doc.source); err != nil {
			return nil, err
		}
	}

	members, err := arrangeMembers(op, opts, doc, jsonNamesFor[T](), sourceOrder, currentMembers, currentOrder)
	if err != nil {
		return nil, err
	}
	return renderObject(op, members, opts.Indent)
}

// UnknownFields returns a copy of the source members that the target type does
// not name. It returns nil when no unknown members were retained. Editing the
// result does not edit the document.
func (d Document[T]) UnknownFields() map[string]jsontext.Value {
	if len(d.unknown) == 0 {
		return nil
	}
	unknown := make(map[string]jsontext.Value, len(d.unknown))
	for name, raw := range d.unknown {
		unknown[name] = raw.Clone()
	}
	return unknown
}

// documentMember is one output member waiting to be rendered.
type documentMember struct {
	name string
	raw  jsontext.Value
}

// arrangeMembers reconciles the current typed members with the retained source
// order and unknown members under the requested ordering policy.
//
//nolint:gocognit,gocyclo // the four policies are one exhaustive switch.
func arrangeMembers[T any](
	op string,
	opts MarshalOptions,
	doc Document[T],
	names structNames,
	sourceOrder []string,
	current map[string]jsontext.Value,
	currentOrder []string,
) ([]documentMember, error) {
	var out []documentMember
	seen := make(map[string]bool, len(current)+len(doc.unknown))

	emit := func(name string, raw jsontext.Value) {
		if seen[name] {
			return
		}
		seen[name] = true
		out = append(out, documentMember{name: name, raw: raw})
	}

	appendUnknowns := func() {
		for _, name := range sourceOrder {
			if names.known(name) {
				continue
			}
			if raw, ok := doc.unknown[name]; ok {
				emit(name, raw)
			}
		}
	}

	switch opts.Order {
	case OrderPreserve:
		for _, name := range sourceOrder {
			canonical, known := names.canonical(name)
			if known {
				if raw, ok := current[canonical]; ok {
					emit(canonical, raw)
				}
				continue
			}
			if raw, ok := doc.unknown[name]; ok {
				emit(name, raw)
			}
		}
		for _, name := range currentOrder {
			if raw, ok := current[name]; ok {
				emit(name, raw)
			}
		}
	case OrderDeclaration:
		for _, name := range currentOrder {
			emit(name, current[name])
		}
		appendUnknowns()
	case OrderLexical:
		for _, name := range currentOrder {
			emit(name, current[name])
		}
		appendUnknowns()
		slices.SortStableFunc(out, func(a, b documentMember) int {
			return strings.Compare(a.name, b.name)
		})
	case OrderCustom:
		for _, name := range currentOrder {
			emit(name, current[name])
		}
		appendUnknowns()

		present := make([]string, len(out))
		byName := make(map[string]jsontext.Value, len(out))
		for i, member := range out {
			present[i] = member.name
			byName[member.name] = member.raw
		}
		if err := validatePermutation(op, present, opts.Permutation); err != nil {
			return nil, err
		}
		out = out[:0]
		for _, name := range opts.Permutation {
			out = append(out, documentMember{name: name, raw: byName[name]})
		}
	}

	for name := range doc.unknown {
		if canonical, known := names.canonical(name); known && seen[canonical] {
			return nil, invalid(op, name, "unknown member collides with a typed field")
		}
	}
	return out, nil
}

func renderObject(op string, members []documentMember, indent string) ([]byte, error) {
	var buf bytes.Buffer
	var enc *jsontext.Encoder
	if indent == "" {
		enc = jsontext.NewEncoder(&buf)
	} else {
		enc = jsontext.NewEncoder(&buf, jsontext.WithIndent(indent))
	}
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, invalid(op, "document", "object cannot be written")
	}
	for _, member := range members {
		if err := enc.WriteToken(jsontext.String(member.name)); err != nil {
			return nil, invalid(op, member.name, "member name cannot be written")
		}
		if err := enc.WriteValue(member.raw); err != nil {
			return nil, invalid(op, member.name, "member value cannot be written")
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, invalid(op, "document", "object cannot be written")
	}
	return trimEncoderNewline(buf.Bytes()), nil
}

func reformatJSON(op string, raw []byte, indent string) ([]byte, error) {
	if indent == "" {
		return slices.Clone(raw), nil
	}
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf, jsontext.WithIndent(indent))
	if err := enc.WriteValue(jsontext.Value(raw)); err != nil {
		return nil, invalid(op, "document", "value cannot be reformatted")
	}
	return trimEncoderNewline(buf.Bytes()), nil
}

// trimEncoderNewline removes the newline jsontext appends after a complete
// top-level value, so Marshal matches jsonv2.Marshal and the compact contract.
func trimEncoderNewline(data []byte) []byte {
	return bytes.TrimSuffix(data, []byte("\n"))
}

func isObjectJSON(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// readObjectMembers reads one top-level JSON object into its raw members and
// source order. Duplicate names are reported as ErrDuplicateKey, malformed
// input as ErrInvalid, and any trailing value is refused.
func readObjectMembers(op string, data []byte) (map[string]jsontext.Value, []string, error) {
	if !isObjectJSON(data) {
		return nil, nil, invalid(op, "document", "want a JSON object")
	}

	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true))
	token, err := dec.ReadToken()
	if err != nil {
		return nil, nil, invalid(op, "document", "malformed JSON")
	}
	if token.Kind() != jsontext.KindBeginObject {
		return nil, nil, invalid(op, "document", "want a JSON object")
	}

	members := make(map[string]jsontext.Value)
	var order []string
	for dec.PeekKind() != jsontext.KindEndObject {
		nameToken, err := dec.ReadToken()
		if err != nil {
			return nil, nil, invalid(op, "document", "malformed JSON")
		}
		if nameToken.Kind() != jsontext.KindString {
			return nil, nil, invalid(op, "document", "malformed object member name")
		}
		name := nameToken.String()
		raw, err := dec.ReadValue()
		if err != nil {
			return nil, nil, invalid(op, name, "cannot read member value")
		}
		if _, exists := members[name]; exists {
			return nil, nil, duplicate(op, name)
		}
		members[name] = raw.Clone()
		order = append(order, name)
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, nil, invalid(op, "document", "malformed JSON")
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, nil, invalid(op, "document", "unexpected data after object")
	}
	return members, order, nil
}

func checkDecodeLimits(op string, data []byte, opts DecodeOptions) error {
	if opts.MaxSize > 0 && int64(len(data)) > opts.MaxSize {
		return limitExceeded(op, "options.max_size", "input exceeds MaxSize")
	}
	if opts.MaxDepth <= 0 {
		return nil
	}

	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true))
	depth := 0
	for {
		token, err := dec.ReadToken()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return invalid(op, "document", "malformed JSON")
		}
		switch token.Kind() {
		case jsontext.KindBeginObject, jsontext.KindBeginArray:
			depth++
			if depth > opts.MaxDepth {
				return limitExceeded(op, "options.max_depth", "document exceeds MaxDepth")
			}
		case jsontext.KindEndObject, jsontext.KindEndArray:
			depth--
		}
	}
}

// structNames maps every spelling encoding/json/v2 accepts for a struct member
// to the canonical name that the member marshals as.
type structNames struct {
	spellings    map[string]string
	structBacked bool
}

func jsonNamesFor[T any]() structNames {
	t := reflect.TypeFor[T]()
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return structNames{}
	}

	names := structNames{structBacked: true, spellings: make(map[string]string)}
	seen := make(map[string]bool)
	visited := make(map[reflect.Type]bool)

	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || visited[t] {
			return
		}
		visited[t] = true

		for field := range t.Fields() {
			if field.PkgPath != "" && !field.Anonymous {
				continue
			}
			tag, tagged := field.Tag.Lookup("json")
			name, _, _ := strings.Cut(tag, ",")
			if name == "-" {
				continue
			}
			if field.Anonymous && name == "" && !tagged {
				walk(field.Type)
				continue
			}
			if name == "" {
				name = field.Name
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			names.spellings[name] = name
			names.spellings[strings.ToLower(name)] = name
			names.spellings[field.Name] = name
			names.spellings[strings.ToLower(field.Name)] = name
		}
	}
	walk(t)
	return names
}

func (n structNames) canonical(name string) (string, bool) {
	if canonical, ok := n.spellings[name]; ok {
		return canonical, true
	}
	canonical, ok := n.spellings[strings.ToLower(name)]
	return canonical, ok
}

func (n structNames) known(name string) bool {
	_, ok := n.canonical(name)
	return ok
}

func decodeDocumentError(op, field string, err error) error {
	if errors.Is(err, jsonv2.ErrUnknownName) {
		return unknownField(op, semanticMemberName(err, field))
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return invalid(op, field, "unexpected end of input")
	}
	if syn, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		if name, isDuplicate := duplicateName(syn); isDuplicate {
			return duplicate(op, name)
		}
		return invalid(op, field, "malformed JSON")
	}
	if _, ok := errors.AsType[*Error](err); ok {
		return err
	}
	return invalid(op, field, "document cannot be decoded")
}

func semanticMemberName(err error, fallback string) string {
	if semantic, ok := errors.AsType[*jsonv2.SemanticError](err); ok {
		if name, found := pointerMemberName(string(semantic.JSONPointer)); found {
			return name
		}
	}
	return fallback
}

func pointerMemberName(pointer string) (string, bool) {
	if pointer == "" {
		return "", false
	}
	_, name, found := strings.CutLast(pointer, "/")
	if !found {
		return "", false
	}
	name = strings.ReplaceAll(name, "~1", "/")
	name = strings.ReplaceAll(name, "~0", "~")
	return name, true
}
