package contract

import (
	"fmt"
	"strings"
	"unicode"
)

// tokKind says what a token is.
type tokKind int

const (
	tIdent  tokKind = iota // name or keyword, including $past style system names
	tNumber                // 16, 8'hFF, 'b0
	tString                // "file.sv"
	tOp                    // operators and punctuation
	tEOF
)

type token struct {
	kind     tokKind
	text     string
	line     int
	pos, end int // byte offsets in the source
}

func (t token) String() string {
	if t.kind == tEOF {
		return "end of file"
	}
	return fmt.Sprintf("%q", t.text)
}

// Operators, longest first so that "<<<" wins over "<<" and "<".
var operators = []string{
	"<<<", ">>>", "===", "!==",
	"->", "=>", "~>", "==", "!=", "<=", ">=", "&&", "||", "<<", ">>", "~&", "~|", "~^", "^~",
	"!", "~", "&", "|", "^", "+", "-", "*", "/", "%", "<", ">", "?", ":", "(", ")", "[", "]", "{", "}", ",", ";", "=",
}

// lex splits a contract file into tokens. Comments are // and /* */.
func lex(src string) ([]token, error) {
	var toks []token
	line := 1
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("line %d: comment is not closed", line)
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 4
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' && src[j] != '\n' {
				j++
			}
			if j >= len(src) || src[j] != '"' {
				return nil, fmt.Errorf("line %d: string is not closed", line)
			}
			toks = append(toks, token{tString, src[i+1 : j], line, i, j + 1})
			i = j + 1
		case isDigit(c) || (c == '\'' && i+1 < len(src) && strings.ContainsRune("bBoOdDhHsS", rune(src[i+1]))):
			j := i
			for j < len(src) && (isDigit(src[j]) || src[j] == '_') {
				j++
			}
			if j < len(src) && src[j] == '\'' {
				j++
				if j < len(src) && (src[j] == 's' || src[j] == 'S') {
					j++
				}
				if j >= len(src) || !strings.ContainsRune("bBoOdDhH", rune(src[j])) {
					return nil, fmt.Errorf("line %d: bad number base", line)
				}
				j++
				start := j
				for j < len(src) && (isHex(src[j]) || src[j] == '_') {
					j++
				}
				if j == start {
					return nil, fmt.Errorf("line %d: number has no digits", line)
				}
			}
			toks = append(toks, token{tNumber, src[i:j], line, i, j})
			i = j
		case c == '$' || c == '_' || isLetter(c):
			j := i + 1
			for j < len(src) && (src[j] == '_' || isLetter(src[j]) || isDigit(src[j])) {
				j++
			}
			toks = append(toks, token{tIdent, src[i:j], line, i, j})
			i = j
		default:
			matched := ""
			for _, op := range operators {
				if strings.HasPrefix(src[i:], op) {
					matched = op
					break
				}
			}
			if matched == "" {
				r := rune(c)
				if !unicode.IsPrint(r) {
					return nil, fmt.Errorf("line %d: unexpected character 0x%02x", line, c)
				}
				return nil, fmt.Errorf("line %d: unexpected character %q", line, string(r))
			}
			toks = append(toks, token{tOp, matched, line, i, i + len(matched)})
			i += len(matched)
		}
	}
	toks = append(toks, token{tEOF, "", line, len(src), len(src)})
	return toks, nil
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isHex(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') || strings.IndexByte("xXzZ?", c) >= 0
}
