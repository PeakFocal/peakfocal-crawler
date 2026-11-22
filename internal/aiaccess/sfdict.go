// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"
)

// dictMember is one member of a Structured Fields dictionary, reduced to
// what the usage-preference vocabulary needs: the key, the bare item as
// text and whether it is a token.
type dictMember struct {
	key   string
	value string
	token bool
}

// parseDictionary parses a Dictionary as RFC 9651 section 4.2.2 defines
// it (the drafts cite RFC 9651 as [FIELDS]): keys, every bare item type
// (integer, decimal, string, token, byte sequence, boolean, date, display
// string), inner lists and parameters, with the grammar's length limits.
// Parameters are checked but dropped. A later duplicate key overrides an
// earlier one (section 3.2). Any error fails the whole dictionary.
func parseDictionary(s string) ([]dictMember, error) {
	p := &sfParser{s: strings.Trim(s, " ")}
	var out []dictMember
	index := map[string]int{}
	if p.done() {
		return nil, nil
	}
	for {
		key, err := p.key()
		if err != nil {
			return nil, err
		}
		m := dictMember{key: key, value: "?1"}
		if p.peek() == '=' {
			p.i++
			if p.peek() == '(' {
				if err := p.innerList(); err != nil {
					return nil, err
				}
				m.value = "(inner list)"
			} else {
				v, tok, err := p.bareItem()
				if err != nil {
					return nil, err
				}
				m.value, m.token = v, tok
				if err := p.params(); err != nil {
					return nil, err
				}
			}
		} else if err := p.params(); err != nil {
			return nil, err
		}
		if i, ok := index[key]; ok {
			out[i] = m
		} else {
			index[key] = len(out)
			out = append(out, m)
		}
		p.ows()
		if p.done() {
			return out, nil
		}
		if p.peek() != ',' {
			return nil, errors.New("expected a comma between members")
		}
		p.i++
		p.ows()
		if p.done() {
			return nil, errors.New("trailing comma")
		}
	}
}

type sfParser struct {
	s string
	i int
}

func (p *sfParser) done() bool { return p.i >= len(p.s) }

func (p *sfParser) peek() byte {
	if p.done() {
		return 0
	}
	return p.s[p.i]
}

// ows skips optional white space (SP and HTAB) around commas.
func (p *sfParser) ows() {
	for !p.done() && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

// sp skips spaces only, where the grammar allows SP and not HTAB.
func (p *sfParser) sp() {
	for !p.done() && p.s[p.i] == ' ' {
		p.i++
	}
}

func isLCAlpha(c byte) bool { return c >= 'a' && c <= 'z' }
func isDigit(c byte) bool   { return c >= '0' && c <= '9' }
func isAlpha(c byte) bool   { return isLCAlpha(c) || (c >= 'A' && c <= 'Z') }

func isTChar(c byte) bool {
	if isAlpha(c) || isDigit(c) {
		return true
	}
	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

func (p *sfParser) key() (string, error) {
	c := p.peek()
	if !isLCAlpha(c) && c != '*' {
		return "", errors.New("a key must start with a lower-case letter or *")
	}
	start := p.i
	for !p.done() {
		c := p.s[p.i]
		if !isLCAlpha(c) && !isDigit(c) && c != '_' && c != '-' && c != '.' && c != '*' {
			break
		}
		p.i++
	}
	return p.s[start:p.i], nil
}

// number parses an Integer or Decimal (section 4.2.4).
func (p *sfParser) number() (string, error) {
	start := p.i
	if p.peek() == '-' {
		p.i++
	}
	if !isDigit(p.peek()) {
		return "", errors.New("a number needs a digit")
	}
	intDigits, fracDigits, dot := 0, 0, false
	for !p.done() {
		c := p.s[p.i]
		switch {
		case isDigit(c) && !dot:
			intDigits++
		case isDigit(c):
			fracDigits++
		case c == '.' && !dot:
			if intDigits > 12 {
				return "", errors.New("a decimal has at most 12 integer digits")
			}
			dot = true
		default:
			goto end
		}
		p.i++
		if !dot && intDigits > 15 {
			return "", errors.New("an integer has at most 15 digits")
		}
		if fracDigits > 3 {
			return "", errors.New("a decimal has at most 3 fraction digits")
		}
	}
end:
	if dot && fracDigits == 0 {
		return "", errors.New("a decimal needs a fraction digit")
	}
	return p.s[start:p.i], nil
}

// bareItem returns the item's text and whether it is a token (section
// 4.2.3.1).
func (p *sfParser) bareItem() (string, bool, error) {
	c := p.peek()
	switch {
	case c == '-' || isDigit(c):
		v, err := p.number()
		return v, false, err
	case c == '"':
		v, err := p.str()
		return v, false, err
	case c == '*' || isAlpha(c):
		start := p.i
		p.i++
		for !p.done() && (isTChar(p.s[p.i]) || p.s[p.i] == ':' || p.s[p.i] == '/') {
			p.i++
		}
		return p.s[start:p.i], true, nil
	case c == ':':
		p.i++
		start := p.i
		for !p.done() && p.s[p.i] != ':' {
			ch := p.s[p.i]
			if !isAlpha(ch) && !isDigit(ch) && ch != '+' && ch != '/' && ch != '=' {
				return "", false, errors.New("a byte sequence holds base64 characters only")
			}
			p.i++
		}
		if p.done() {
			return "", false, errors.New("unterminated byte sequence")
		}
		payload := p.s[start:p.i]
		if pad := len(payload) % 4; pad != 0 {
			payload += strings.Repeat("=", 4-pad) // section 4.2.7: padding may be synthesised
		}
		if _, err := base64.StdEncoding.DecodeString(payload); err != nil {
			return "", false, errors.New("a byte sequence must be valid base64")
		}
		v := ":" + p.s[start:p.i] + ":"
		p.i++
		return v, false, nil
	case c == '?':
		if p.i+1 < len(p.s) && (p.s[p.i+1] == '0' || p.s[p.i+1] == '1') {
			v := p.s[p.i : p.i+2]
			p.i += 2
			return v, false, nil
		}
		return "", false, errors.New("bad boolean")
	case c == '@':
		p.i++
		v, err := p.number()
		if err != nil || strings.Contains(v, ".") {
			return "", false, errors.New("a date is an integer")
		}
		return "@" + v, false, nil
	case c == '%':
		v, err := p.displayString()
		return v, false, err
	}
	return "", false, errors.New("bad item")
}

// str parses a String (section 4.2.5).
func (p *sfParser) str() (string, error) {
	p.i++ // opening quote
	var b strings.Builder
	for !p.done() {
		ch := p.s[p.i]
		p.i++
		switch {
		case ch == '\\':
			if p.done() || (p.s[p.i] != '"' && p.s[p.i] != '\\') {
				return "", errors.New("bad escape in string")
			}
			b.WriteByte(p.s[p.i])
			p.i++
		case ch == '"':
			return b.String(), nil
		case ch < 0x20 || ch > 0x7e:
			return "", errors.New("bad character in string")
		default:
			b.WriteByte(ch)
		}
	}
	return "", errors.New("unterminated string")
}

// displayString parses a Display String (section 4.2.10).
func (p *sfParser) displayString() (string, error) {
	if p.i+1 >= len(p.s) || p.s[p.i+1] != '"' {
		return "", errors.New("a display string starts with %\"")
	}
	p.i += 2
	var b []byte
	for !p.done() {
		ch := p.s[p.i]
		p.i++
		switch {
		case ch < 0x20 || ch > 0x7e:
			return "", errors.New("bad character in display string")
		case ch == '%':
			if p.i+2 > len(p.s) {
				return "", errors.New("bad escape in display string")
			}
			h := p.s[p.i : p.i+2]
			v, ok := lowerHex(h)
			if !ok {
				return "", errors.New("bad escape in display string")
			}
			b = append(b, v)
			p.i += 2
		case ch == '"':
			if !utf8.Valid(b) {
				return "", errors.New("display string is not UTF-8")
			}
			return string(b), nil
		default:
			b = append(b, ch)
		}
	}
	return "", errors.New("unterminated display string")
}

func lowerHex(h string) (byte, bool) {
	var v byte
	for i := range 2 {
		c := h[i]
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 | (c - '0')
		case c >= 'a' && c <= 'f':
			v = v<<4 | (c - 'a' + 10)
		default:
			return 0, false
		}
	}
	return v, true
}

// params parses Parameters (section 4.2.3.2).
func (p *sfParser) params() error {
	for p.peek() == ';' {
		p.i++
		p.sp()
		if _, err := p.key(); err != nil {
			return err
		}
		if p.peek() == '=' {
			p.i++
			if _, _, err := p.bareItem(); err != nil {
				return err
			}
		}
	}
	return nil
}

// innerList parses an Inner List and its parameters (section 4.2.1.2).
func (p *sfParser) innerList() error {
	p.i++ // (
	for {
		p.sp()
		if p.peek() == ')' {
			p.i++
			return p.params()
		}
		if p.done() {
			return errors.New("unterminated inner list")
		}
		if _, _, err := p.bareItem(); err != nil {
			return err
		}
		if err := p.params(); err != nil {
			return err
		}
		if c := p.peek(); c != ' ' && c != ')' {
			return errors.New("bad inner list")
		}
	}
}
