package jsonetto

import (
	"bytes"
	"encoding/json/jsontext"
)

// StandardizeJSONC converts a JSONC document, which is JSON with // and /* */
// comments and trailing commas, into standard JSON of the same length.
//
// Each comment byte and each trailing comma becomes a space, and line breaks
// inside a block comment are kept. A byte offset or line number in the result
// therefore names the same place in data. A document that is already standard
// JSON is returned unchanged.
//
// An unterminated block comment, or a document that is still not valid JSON
// afterwards, returns ErrInvalid. That includes duplicate member names. data is
// never modified.
func StandardizeJSONC(data []byte) (jsontext.Value, error) {
	return standardizeJSONC("StandardizeJSONC", data)
}

func standardizeJSONC(op string, data []byte) (jsontext.Value, error) {
	out := bytes.Clone(data)

	// The last two bytes that are neither whitespace nor comment decide
	// whether a comma trails a value. A comma that follows an opening bracket
	// or another comma is an error, not a trailing comma, so it stays.
	last, previous := -1, -1
	for i := 0; i < len(out); {
		end := i + 1
		switch out[i] {
		case ' ', '\t', '\n', '\r':
			i++
			continue
		case '/':
			commentEnd, ok := jsoncCommentEnd(data, i)
			if !ok {
				return nil, invalid(op, "document", "malformed comment")
			}
			blankJSONC(out[i:commentEnd])
			i = commentEnd
			continue
		case '"':
			stringEnd, err := scanLosslessString(out, i)
			if err != nil {
				return nil, invalid(op, "document", "malformed JSON")
			}
			end = stringEnd
		case '}', ']':
			if last >= 0 && out[last] == ',' && previous >= 0 && bytes.IndexByte([]byte("[{,:"), out[previous]) < 0 {
				out[last] = ' '
			}
		}
		previous, last = last, end-1
		i = end
	}

	standard := jsontext.Value(out)
	if !standard.IsValid() {
		return nil, invalid(op, "document", "malformed JSON")
	}
	return standard, nil
}

// blankJSONC overwrites a comment with spaces and keeps its line breaks.
func blankJSONC(comment []byte) {
	for i, b := range comment {
		if b != '\n' && b != '\r' {
			comment[i] = ' '
		}
	}
}

// jsoncCommentEnd returns the offset just past the comment that starts at
// start. A line comment ends before its line break. ok is false when no
// complete comment starts there.
func jsoncCommentEnd(data []byte, start int) (end int, ok bool) {
	rest := data[start:]
	switch {
	case bytes.HasPrefix(rest, []byte("//")):
		if i := bytes.IndexAny(rest, "\r\n"); i >= 0 {
			return start + i, true
		}
		return len(data), true
	case bytes.HasPrefix(rest, []byte("/*")):
		if i := bytes.Index(rest[2:], []byte("*/")); i >= 0 {
			return start + 2 + i + 2, true
		}
	}
	return 0, false
}

// jsoncTrivia describes the comments that follow a token on its own line.
type jsoncTrivia struct {
	// end is the offset after the last of those comments, or the offset the
	// scan began at when there are none.
	end int
	// next is the offset of the first byte after them that is not a space or a
	// tab.
	next int
	// lineEnds reports that nothing else follows on the line.
	lineEnds bool
}

func scanJSONCTrivia(data []byte, start int) jsoncTrivia {
	trivia := jsoncTrivia{end: start}
	for {
		trivia.next = skipJSONCBlanks(data, trivia.end)
		if trivia.next == len(data) || isJSONCLineBreak(data[trivia.next]) {
			trivia.lineEnds = true
			return trivia
		}
		if data[trivia.next] != '/' {
			return trivia
		}
		end, ok := jsoncCommentEnd(data, trivia.next)
		if !ok {
			return trivia
		}
		trivia.end = end
	}
}

// jsoncCommaAfter returns the offset of the comma that follows the value
// ending at start, or -1 when a closing bracket comes first.
func jsoncCommaAfter(data []byte, start int) int {
	for i := start; i < len(data); {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			i++
		case '/':
			end, ok := jsoncCommentEnd(data, i)
			if !ok {
				return -1
			}
			i = end
		case ',':
			return i
		default:
			return -1
		}
	}
	return -1
}

func skipJSONCBlanks(data []byte, start int) int {
	for start < len(data) && (data[start] == ' ' || data[start] == '\t') {
		start++
	}
	return start
}

func isJSONCLineBreak(b byte) bool {
	return b == '\n' || b == '\r'
}

// jsoncLineStart returns the offset of the first byte of the line holding
// position.
func jsoncLineStart(data []byte, position int) int {
	return bytes.LastIndexAny(data[:position], "\r\n") + 1
}

// jsoncLineIndent returns the leading whitespace of the line holding position,
// and whether position is the first thing on that line.
func jsoncLineIndent(data []byte, position int) (indent []byte, first bool) {
	start := jsoncLineStart(data, position)
	end := skipJSONCBlanks(data, start)
	return data[start:min(end, position)], end >= position
}

// jsoncNewline returns the line break the document uses.
func jsoncNewline(data []byte) []byte {
	i := bytes.IndexAny(data, "\r\n")
	switch {
	case i < 0 || data[i] == '\n':
		return []byte("\n")
	case i+1 < len(data) && data[i+1] == '\n':
		return []byte("\r\n")
	default:
		return []byte("\r")
	}
}
