package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"math/big"
)

// losslessKind classifies a raw JSON value.
type losslessKind byte

const (
	losslessObject  losslessKind = 'o'
	losslessArray   losslessKind = 'a'
	losslessString  losslessKind = 's'
	losslessNumber  losslessKind = 'n'
	losslessLiteral losslessKind = 'l'
)

// losslessNode is one raw JSON value and the byte span it occupies in the
// buffer it was parsed from.
type losslessNode struct {
	members  []losslessMember
	elements []*losslessNode
	start    int
	end      int
	kind     losslessKind
}

// losslessMember is one object member: its decoded name, the span of the name
// token and its value.
type losslessMember struct {
	value     *losslessNode
	name      string
	nameStart int
	nameEnd   int
}

var errLosslessSyntax = errors.New("jsonetto: malformed JSON")

// objectInsertion returns the byte position and text that add a member to an
// object while reusing the whitespace the object already uses.
func objectInsertion(document []byte, parent *losslessNode, name string, value []byte) (int, []byte, error) {
	nameToken, err := quoteLosslessString(name)
	if err != nil {
		return 0, nil, invalid("ApplyPatch", name, "member name cannot be encoded")
	}

	if len(parent.members) == 0 {
		text := make([]byte, 0, len(nameToken)+1+len(value))
		text = append(text, nameToken...)
		text = append(text, ':')
		text = append(text, value...)
		return parent.start + 1, text, nil
	}

	first := parent.members[0]
	prefix := document[parent.start+1 : first.nameStart]
	colon := document[first.nameEnd:first.value.start]
	last := parent.members[len(parent.members)-1]

	text := make([]byte, 0, 1+len(prefix)+len(nameToken)+len(colon)+len(value))
	text = append(text, ',')
	text = append(text, prefix...)
	text = append(text, nameToken...)
	text = append(text, colon...)
	text = append(text, value...)
	return last.value.end, text, nil
}

// arrayInsertion returns the byte position and text that insert an element into
// an array while reusing the whitespace the array already uses.
func arrayInsertion(document []byte, parent *losslessNode, index int, value []byte) (int, []byte) {
	if len(parent.elements) == 0 {
		return parent.start + 1, value
	}

	first := parent.elements[0]
	prefix := document[parent.start+1 : first.start]
	if index == len(parent.elements) {
		last := parent.elements[len(parent.elements)-1]
		text := make([]byte, 0, 1+len(prefix)+len(value))
		text = append(text, ',')
		text = append(text, prefix...)
		text = append(text, value...)
		return last.end, text
	}

	text := make([]byte, 0, len(value)+1+len(prefix))
	text = append(text, value...)
	text = append(text, ',')
	text = append(text, prefix...)
	return parent.elements[index].start, text
}

func spliceBytes(document []byte, start, end int, text []byte) []byte {
	out := make([]byte, 0, len(document)-(end-start)+len(text))
	out = append(out, document[:start]...)
	out = append(out, text...)
	out = append(out, document[end:]...)
	return out
}

func (n *losslessNode) member(name string) (losslessMember, bool) {
	for _, member := range n.members {
		if member.name == name {
			return member, true
		}
	}
	return losslessMember{}, false
}

func losslessMemberString(node *losslessNode, source []byte, name string) (string, bool) {
	member, found := node.member(name)
	if !found || member.value.kind != losslessString {
		return "", false
	}
	decoded, err := decodeLosslessString(source[member.value.start:member.value.end])
	if err != nil {
		return "", false
	}
	return decoded, true
}

func quoteLosslessString(value string) ([]byte, error) {
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	if err := enc.WriteToken(jsontext.String(value)); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func decodeLosslessString(raw []byte) (string, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(raw), jsontext.AllowDuplicateNames(true))
	token, err := dec.ReadToken()
	if err != nil || token.Kind() != jsontext.KindString {
		return "", errLosslessSyntax
	}
	return token.String(), nil
}

// parseLosslessDocument parses one JSON value and insists that nothing follows
// it.
func parseLosslessDocument(data []byte) (*losslessNode, error) {
	node, end, err := parseLosslessValue(data, 0)
	if err != nil {
		return nil, err
	}
	if skipLosslessSpace(data, end) != len(data) {
		return nil, errLosslessSyntax
	}
	return node, nil
}

func parseLosslessValue(data []byte, start int) (*losslessNode, int, error) {
	i := skipLosslessSpace(data, start)
	if i >= len(data) {
		return nil, 0, errLosslessSyntax
	}

	switch data[i] {
	case '{':
		return parseLosslessObject(data, i)
	case '[':
		return parseLosslessArray(data, i)
	case '"':
		end, err := scanLosslessString(data, i)
		if err != nil {
			return nil, 0, err
		}
		return &losslessNode{kind: losslessString, start: i, end: end}, end, nil
	case 't':
		return parseLosslessLiteral(data, i, []byte("true"))
	case 'f':
		return parseLosslessLiteral(data, i, []byte("false"))
	case 'n':
		return parseLosslessLiteral(data, i, []byte("null"))
	default:
		end, err := scanLosslessNumber(data, i)
		if err != nil {
			return nil, 0, err
		}
		return &losslessNode{kind: losslessNumber, start: i, end: end}, end, nil
	}
}

func parseLosslessLiteral(data []byte, start int, literal []byte) (*losslessNode, int, error) {
	end := start + len(literal)
	if end > len(data) || !bytes.Equal(data[start:end], literal) {
		return nil, 0, errLosslessSyntax
	}
	return &losslessNode{kind: losslessLiteral, start: start, end: end}, end, nil
}

func parseLosslessObject(data []byte, start int) (*losslessNode, int, error) {
	node := &losslessNode{kind: losslessObject, start: start}
	seen := make(map[string]struct{})

	i := skipLosslessSpace(data, start+1)
	if i < len(data) && data[i] == '}' {
		node.end = i + 1
		return node, node.end, nil
	}

	for {
		if i >= len(data) || data[i] != '"' {
			return nil, 0, errLosslessSyntax
		}
		nameStart := i
		nameEnd, err := scanLosslessString(data, i)
		if err != nil {
			return nil, 0, err
		}
		name, err := decodeLosslessString(data[nameStart:nameEnd])
		if err != nil {
			return nil, 0, err
		}
		if _, duplicate := seen[name]; duplicate {
			return nil, 0, errLosslessSyntax
		}
		seen[name] = struct{}{}

		i = skipLosslessSpace(data, nameEnd)
		if i >= len(data) || data[i] != ':' {
			return nil, 0, errLosslessSyntax
		}
		i = skipLosslessSpace(data, i+1)

		value, next, err := parseLosslessValue(data, i)
		if err != nil {
			return nil, 0, err
		}
		node.members = append(node.members, losslessMember{
			name:      name,
			nameStart: nameStart,
			nameEnd:   nameEnd,
			value:     value,
		})

		i = skipLosslessSpace(data, next)
		if i >= len(data) {
			return nil, 0, errLosslessSyntax
		}
		if data[i] == '}' {
			node.end = i + 1
			return node, node.end, nil
		}
		if data[i] != ',' {
			return nil, 0, errLosslessSyntax
		}
		i = skipLosslessSpace(data, i+1)
	}
}

func parseLosslessArray(data []byte, start int) (*losslessNode, int, error) {
	node := &losslessNode{kind: losslessArray, start: start}

	i := skipLosslessSpace(data, start+1)
	if i < len(data) && data[i] == ']' {
		node.end = i + 1
		return node, node.end, nil
	}

	for {
		value, next, err := parseLosslessValue(data, i)
		if err != nil {
			return nil, 0, err
		}
		node.elements = append(node.elements, value)

		i = skipLosslessSpace(data, next)
		if i >= len(data) {
			return nil, 0, errLosslessSyntax
		}
		if data[i] == ']' {
			node.end = i + 1
			return node, node.end, nil
		}
		if data[i] != ',' {
			return nil, 0, errLosslessSyntax
		}
		i = skipLosslessSpace(data, i+1)
	}
}

func scanLosslessString(data []byte, start int) (int, error) {
	if start >= len(data) || data[start] != '"' {
		return 0, errLosslessSyntax
	}
	for i := start + 1; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1, nil
		}
	}
	return 0, errLosslessSyntax
}

func scanLosslessNumber(data []byte, start int) (int, error) {
	i := start
	if i < len(data) && data[i] == '-' {
		i++
	}
	if i >= len(data) {
		return 0, errLosslessSyntax
	}

	switch {
	case data[i] == '0':
		i++
	case data[i] >= '1' && data[i] <= '9':
		for i < len(data) && isDigit(data[i]) {
			i++
		}
	default:
		return 0, errLosslessSyntax
	}

	if i < len(data) && data[i] == '.' {
		i++
		if i >= len(data) || !isDigit(data[i]) {
			return 0, errLosslessSyntax
		}
		for i < len(data) && isDigit(data[i]) {
			i++
		}
	}

	if i < len(data) && (data[i] == 'e' || data[i] == 'E') {
		i++
		if i < len(data) && (data[i] == '+' || data[i] == '-') {
			i++
		}
		if i >= len(data) || !isDigit(data[i]) {
			return 0, errLosslessSyntax
		}
		for i < len(data) && isDigit(data[i]) {
			i++
		}
	}
	return i, nil
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func skipLosslessSpace(data []byte, start int) int {
	for start < len(data) {
		switch data[start] {
		case ' ', '\t', '\n', '\r':
			start++
		default:
			return start
		}
	}
	return start
}

// losslessEqual reports whether two raw values are equal under RFC 6902 test
// semantics: object member order is irrelevant and numbers compare by value.
func losslessEqual(a []byte, an *losslessNode, b []byte, bn *losslessNode) bool {
	if an.kind != bn.kind {
		return false
	}

	switch an.kind {
	case losslessObject:
		if len(an.members) != len(bn.members) {
			return false
		}
		for _, member := range an.members {
			other, found := bn.member(member.name)
			if !found {
				return false
			}
			if !losslessEqual(a, member.value, b, other.value) {
				return false
			}
		}
		return true
	case losslessArray:
		if len(an.elements) != len(bn.elements) {
			return false
		}
		for i := range an.elements {
			if !losslessEqual(a, an.elements[i], b, bn.elements[i]) {
				return false
			}
		}
		return true
	case losslessString:
		left, leftErr := decodeLosslessString(a[an.start:an.end])
		right, rightErr := decodeLosslessString(b[bn.start:bn.end])
		if leftErr != nil || rightErr != nil {
			return bytes.Equal(a[an.start:an.end], b[bn.start:bn.end])
		}
		return left == right
	case losslessNumber:
		return losslessNumbersEqual(a[an.start:an.end], b[bn.start:bn.end])
	default:
		return bytes.Equal(a[an.start:an.end], b[bn.start:bn.end])
	}
}

func losslessNumbersEqual(a, b []byte) bool {
	var left, right big.Rat
	if _, ok := left.SetString(string(a)); !ok {
		return bytes.Equal(a, b)
	}
	if _, ok := right.SetString(string(b)); !ok {
		return bytes.Equal(a, b)
	}
	return left.Cmp(&right) == 0
}
