package jsonetto

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"errors"
	"slices"
)

// ApplyPatchJSONC applies an RFC 6902 JSON Patch to a JSONC document and returns
// the patched document with its comments and trailing commas in place.
//
// The operations, their order, the all-or-nothing rule and the errors are those
// of ApplyPatch. The patch itself is standard JSON. A patch with no operations
// returns bytes identical to the input, and document is never modified.
//
// Only the edited spans are rewritten, which settles what happens to comments:
//
//   - add keeps every comment. A new member goes after the last one, on its own
//     line when that member is on its own line. Its value is written exactly as
//     the patch spells it.
//   - replace drops only the comments inside the replaced value.
//   - remove drops the comments inside the value and those that share its last
//     line, unless another value follows on that line. Comments on the lines
//     above it stay, because they may describe more than the removed value.
//   - move and copy carry the comments inside the value along with it.
func ApplyPatchJSONC(document []byte, patch jsontext.Value) ([]byte, error) {
	const op = "ApplyPatchJSONC"

	if _, err := standardizeJSONC(op, document); err != nil {
		return nil, err
	}
	if !patch.IsValid() {
		return nil, invalid(op, "patch", "malformed JSON")
	}
	operations, err := parsePatchOperations(patch)
	if err != nil {
		return nil, renameOp(op, err)
	}

	patched := bytes.Clone(document)
	for _, operation := range operations {
		patched, err = applyJSONCOperation(patched, operation)
		if err != nil {
			return nil, renameOp(op, err)
		}
	}
	return patched, nil
}

// renameOp reports an error from the code shared with ApplyPatch under op.
func renameOp(op string, err error) error {
	if jsonErr, ok := errors.AsType[*Error](err); ok {
		return &Error{Op: op, Field: jsonErr.Field, Problem: jsonErr.Problem, Err: jsonErr.Err}
	}
	return err
}

// jsoncDocument pairs a JSONC document with the tree of its standardized form.
// Both have the same length, so the tree's offsets index source directly.
type jsoncDocument struct {
	root     *losslessNode
	source   []byte
	standard jsontext.Value
}

func parseJSONCDocument(source []byte) (jsoncDocument, error) {
	standard, err := standardizeJSONC("ApplyPatchJSONC", source)
	if err != nil {
		return jsoncDocument{}, err
	}
	root, err := parseLosslessDocument(standard)
	if err != nil {
		return jsoncDocument{}, invalid("ApplyPatchJSONC", "document", "malformed JSON")
	}
	return jsoncDocument{root: root, source: source, standard: standard}, nil
}

func applyJSONCOperation(source []byte, operation patchOperation) ([]byte, error) {
	document, err := parseJSONCDocument(source)
	if err != nil {
		return nil, err
	}

	switch operation.kind {
	case "add":
		return document.add(operation.path, operation.value)
	case "remove":
		return document.remove(operation.path)
	case "replace":
		target, err := resolveLosslessNode(document.root, operation.path.tokens)
		if err != nil {
			return nil, err
		}
		return spliceBytes(source, target.start, target.end, operation.value), nil
	case "move":
		return document.move(operation.path, operation.from)
	case "copy":
		value, err := resolveLosslessNode(document.root, operation.from.tokens)
		if err != nil {
			return nil, err
		}
		return document.add(operation.path, source[value.start:value.end])
	case "test":
		if _, err := testPatchValue(document.standard, document.root, operation.path, operation.value); err != nil {
			return nil, err
		}
		return source, nil
	default:
		return nil, invalid("ApplyPatchJSONC", patchField(operation.index), "unknown operation")
	}
}

func (d jsoncDocument) move(path, from Pointer) ([]byte, error) {
	if samePointer(from, path) {
		return d.source, nil
	}
	if isProperPrefix(from.tokens, path.tokens) {
		return nil, invalid("ApplyPatchJSONC", path.String(), "cannot move a value into its own child")
	}
	value, err := resolveLosslessNode(d.root, from.tokens)
	if err != nil {
		return nil, err
	}
	without, err := d.remove(from)
	if err != nil {
		return nil, err
	}
	next, err := parseJSONCDocument(without)
	if err != nil {
		return nil, err
	}
	return next.add(path, d.source[value.start:value.end])
}

func (d jsoncDocument) add(path Pointer, value []byte) ([]byte, error) {
	if len(path.tokens) == 0 {
		return spliceBytes(d.source, d.root.start, d.root.end, value), nil
	}
	parent, err := resolveLosslessNode(d.root, path.tokens[:len(path.tokens)-1])
	if err != nil {
		return nil, err
	}
	token := path.tokens[len(path.tokens)-1]

	switch parent.kind {
	case losslessObject:
		if member, found := parent.member(token); found {
			return spliceBytes(d.source, member.value.start, member.value.end, value), nil
		}
		name, quoteErr := quoteLosslessString(token)
		if quoteErr != nil {
			return nil, invalid("ApplyPatchJSONC", token, "member name cannot be encoded")
		}
		return d.insert(parent, len(parent.members), slices.Concat(name, d.colon(parent), value)), nil
	case losslessArray:
		index, indexErr := patchArrayIndex(token)
		if indexErr != nil {
			return nil, indexErr
		}
		if index < 0 {
			index = len(parent.elements)
		}
		if index > len(parent.elements) {
			return nil, notFound("ApplyPatchJSONC", path.String())
		}
		return d.insert(parent, index, value), nil
	default:
		return nil, invalid("ApplyPatchJSONC", path.String(), "cannot add inside a scalar")
	}
}

// jsoncSpan is the span of one array element, or of one object member from its
// name to the end of its value.
type jsoncSpan struct {
	start int
	end   int
}

func jsoncItems(parent *losslessNode) []jsoncSpan {
	items := make([]jsoncSpan, 0, len(parent.members)+len(parent.elements))
	for _, member := range parent.members {
		items = append(items, jsoncSpan{start: member.nameStart, end: member.value.end})
	}
	for _, element := range parent.elements {
		items = append(items, jsoncSpan{start: element.start, end: element.end})
	}
	return items
}

// jsoncEdit replaces source[start:end] with text.
type jsoncEdit struct {
	text  []byte
	start int
	end   int
}

// applyJSONCEdits applies edits whose spans do not overlap.
func applyJSONCEdits(source []byte, edits ...jsoncEdit) []byte {
	slices.SortStableFunc(edits, func(a, b jsoncEdit) int { return cmp.Compare(a.start, b.start) })
	out := make([]byte, 0, len(source))
	position := 0
	for _, edit := range edits {
		out = append(out, source[position:edit.start]...)
		out = append(out, edit.text...)
		position = edit.end
	}
	return append(out, source[position:]...)
}

// insert writes item so that it becomes the element or member at index.
func (d jsoncDocument) insert(parent *losslessNode, index int, item []byte) []byte {
	items := jsoncItems(parent)
	switch {
	case len(items) == 0:
		return d.insertIntoEmpty(parent, item)
	case index == 0:
		return d.insertFirst(parent, items, item)
	}

	previous := items[index-1]
	indent, ownLine := jsoncLineIndent(d.source, previous.start)
	comma := jsoncCommaAfter(d.source, previous.end)

	if index < len(items) {
		// The comma after previous now ends the line or the gap before item,
		// and item brings the comma that separates it from the next value.
		trivia := scanJSONCTrivia(d.source, comma+1)
		if trivia.lineEnds {
			if nextIndent, first := jsoncLineIndent(d.source, items[index].start); first {
				indent = nextIndent
			}
			return d.insertText(trivia.end, jsoncNewline(d.source), indent, item, []byte(","))
		}
		return d.insertText(comma+1, d.gap(parent, items), item, []byte(","))
	}

	if comma >= 0 {
		// Keep the trailing comma style the document already has.
		trivia := scanJSONCTrivia(d.source, comma+1)
		return d.insertText(trivia.end, d.lead(parent, items, indent, ownLine, comma+1, trivia), item, []byte(","))
	}
	trivia := scanJSONCTrivia(d.source, previous.end)
	text := slices.Concat(d.lead(parent, items, indent, ownLine, previous.end, trivia), item)
	return applyJSONCEdits(
		d.source,
		jsoncEdit{start: previous.end, end: previous.end, text: []byte(",")},
		jsoncEdit{start: trivia.end, end: trivia.end, text: text},
	)
}

// lead returns the whitespace between the last value and one appended after it.
// A line comment in between forces a line break, or it would swallow the value.
func (d jsoncDocument) lead(parent *losslessNode, items []jsoncSpan, indent []byte, ownLine bool, start int, trivia jsoncTrivia) []byte {
	if ownLine || (trivia.lineEnds && trivia.end > start) {
		return slices.Concat(jsoncNewline(d.source), indent)
	}
	return d.gap(parent, items)
}

func (d jsoncDocument) insertFirst(parent *losslessNode, items []jsoncSpan, item []byte) []byte {
	first := items[0].start
	if indent, ownLine := jsoncLineIndent(d.source, first); ownLine {
		if trivia := scanJSONCTrivia(d.source, parent.start+1); trivia.lineEnds {
			return d.insertText(trivia.end, jsoncNewline(d.source), indent, item, []byte(","))
		}
	}
	return d.insertText(first, item, []byte(","), d.gap(parent, items))
}

// insertIntoEmpty writes item into a container that holds at most comments. It
// goes after them, on a new line when the container spans lines.
func (d jsoncDocument) insertIntoEmpty(parent *losslessNode, item []byte) []byte {
	position := parent.start + 1
	comment := -1
	for i := position; i < parent.end-1; {
		if d.source[i] != '/' {
			i++
			continue
		}
		end, ok := jsoncCommentEnd(d.source, i)
		if !ok {
			break
		}
		comment, position, i = i, end, end
	}

	if !bytes.ContainsAny(d.source[parent.start:parent.end], "\r\n") {
		if comment < 0 {
			return d.insertText(position, item)
		}
		return d.insertText(position, []byte(" "), item)
	}

	base, _ := jsoncLineIndent(d.source, parent.start)
	indent := slices.Concat(base, d.indentUnit())
	if comment >= 0 {
		if commentIndent, first := jsoncLineIndent(d.source, comment); first {
			indent = commentIndent
		}
	}
	return d.insertText(position, jsoncNewline(d.source), indent, item)
}

func (d jsoncDocument) insertText(position int, parts ...[]byte) []byte {
	return spliceBytes(d.source, position, position, slices.Concat(parts...))
}

// gap returns the space a container writes between values that share a line.
func (d jsoncDocument) gap(parent *losslessNode, items []jsoncSpan) []byte {
	start := parent.start + 1
	if len(items) > 1 {
		start = jsoncCommaAfter(d.source, items[0].end) + 1
	}
	return d.source[start:skipJSONCBlanks(d.source, start)]
}

// colon returns the separator between a name and its value, copied from the
// first member of parent, or of the document when parent has none.
func (d jsoncDocument) colon(parent *losslessNode) []byte {
	for _, node := range []*losslessNode{parent, d.root} {
		if len(node.members) == 0 {
			continue
		}
		separator := d.source[node.members[0].nameEnd:node.members[0].value.start]
		if bytes.ContainsAny(separator, "/\r\n") {
			break
		}
		return separator
	}
	if bytes.ContainsAny(d.source, "\r\n") {
		return []byte(": ")
	}
	return []byte(":")
}

// indentUnit returns the indentation of the document's first nested line, or
// two spaces when it has none.
func (d jsoncDocument) indentUnit() []byte {
	if items := jsoncItems(d.root); len(items) > 0 {
		if indent, first := jsoncLineIndent(d.source, items[0].start); first && len(indent) > 0 {
			return indent
		}
	}
	return []byte("  ")
}

func (d jsoncDocument) remove(path Pointer) ([]byte, error) {
	if len(path.tokens) == 0 {
		return nil, invalid("ApplyPatchJSONC", path.String(), "cannot remove the document root")
	}
	parent, err := resolveLosslessNode(d.root, path.tokens[:len(path.tokens)-1])
	if err != nil {
		return nil, err
	}
	token := path.tokens[len(path.tokens)-1]
	if _, _, spanErr := removalSpan(parent, token, path.String()); spanErr != nil {
		return nil, spanErr
	}

	index := slices.IndexFunc(parent.members, func(member losslessMember) bool { return member.name == token })
	if parent.kind == losslessArray {
		if index, err = patchArrayIndex(token); err != nil {
			return nil, err
		}
	}
	return d.removeItem(jsoncItems(parent), index), nil
}

func (d jsoncDocument) removeItem(items []jsoncSpan, index int) []byte {
	item := items[index]
	hasNext := index+1 < len(items)
	trivia := scanJSONCTrivia(d.source, item.end)
	end := trivia.end
	comma := jsoncCommaAfter(d.source, item.end)

	var edits []jsoncEdit
	switch {
	case comma >= 0 && comma == trivia.next:
		end = comma + 1
		if after := scanJSONCTrivia(d.source, end); after.lineEnds || !hasNext {
			end = after.end
		}
	case comma >= 0:
		// The comma is on a later line, past comments that stay.
		edits = append(edits, jsoncEdit{start: comma, end: comma + 1})
	case index > 0:
		// The last value goes, so the comma before it goes too.
		before := jsoncCommaAfter(d.source, items[index-1].end)
		edits = append(edits, jsoncEdit{start: before, end: before + 1})
	}

	start := item.start
	_, ownLine := jsoncLineIndent(d.source, start)
	rest := skipJSONCBlanks(d.source, end)
	lineEnds := rest == len(d.source) || isJSONCLineBreak(d.source[rest])
	switch {
	case ownLine && lineEnds:
		start = jsoncLineStart(d.source, start)
		end = rest
		if bytes.HasPrefix(d.source[end:], []byte("\r\n")) {
			end += 2
		} else if end < len(d.source) {
			end++
		}
	case ownLine || (hasNext && !lineEnds):
		end = rest
	default:
		for start > 0 && (d.source[start-1] == ' ' || d.source[start-1] == '\t') {
			start--
		}
		if lineEnds {
			end = rest
		}
	}
	return applyJSONCEdits(d.source, append(edits, jsoncEdit{start: start, end: end})...)
}
