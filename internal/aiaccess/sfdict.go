// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"errors"
	"strings"
)

// dictMember is one member of a Structured Fields dictionary, reduced to
// what the usage-preference vocabulary needs: the key, the bare item as
// text and whether it is a token.
type dictMember struct {
	key   string
	value string
	token bool
}

// parseDictionary parses an RFC 8941 Dictionary (section 4.2.2). It
// follows the grammar for keys, bare items (integer, decimal, string,
// token, byte sequence, boolean), inner lists and parameters; parameters
// are checked but dropped. A later duplicate key overrides an earlier
// one, as section 3.2 requires.
func parseDictionary(s string) ([]dictMember, error) {
	p := &sfParser{s: strings.TrimLeft(s, " \t")}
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
			}
		}
		if err := p.params(); err != nil {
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

func (p *sfParser) ows() {
	for !p.done() && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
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

// bareItem returns the item's text and whether it is a token.
func (p *sfParser) bareItem() (string, bool, error) {
	c := p.peek()
	switch {
	case c == '-' || isDigit(c):
		start := p.i
		if c == '-' {
			p.i++
		}
		digits, dot := 0, false
		for !p.done() && (isDigit(p.s[p.i]) || (p.s[p.i] == '.' && !dot)) {
			if p.s[p.i] == '.' {
				dot = true
			} else {
				digits++
			}
			p.i++
		}
		if digits == 0 || strings.HasSuffix(p.s[start:p.i], ".") {
			return "", false, errors.New("bad number")
		}
		return p.s[start:p.i], false, nil
	case c == '"':
		p.i++
		var b strings.Builder
		for !p.done() {
			ch := p.s[p.i]
			p.i++
			switch {
			case ch == '\\':
				if p.done() || (p.s[p.i] != '"' && p.s[p.i] != '\\') {
					return "", false, errors.New("bad escape in string")
				}
				b.WriteByte(p.s[p.i])
				p.i++
			case ch == '"':
				return b.String(), false, nil
			case ch < 0x20 || ch > 0x7e:
				return "", false, errors.New("bad character in string")
			default:
				b.WriteByte(ch)
			}
		}
		return "", false, errors.New("unterminated string")
	case c == '*' || isAlpha(c):
		start := p.i
		p.i++
		for !p.done() && (isTChar(p.s[p.i]) || p.s[p.i] == ':' || p.s[p.i] == '/') {
			p.i++
		}
		return p.s[start:p.i], true, nil
	case c == ':':
		end := strings.IndexByte(p.s[p.i+1:], ':')
		if end < 0 {
			return "", false, errors.New("unterminated byte sequence")
		}
		v := p.s[p.i : p.i+end+2]
		p.i += end + 2
		return v, false, nil
	case c == '?':
		if p.i+1 < len(p.s) && (p.s[p.i+1] == '0' || p.s[p.i+1] == '1') {
			v := p.s[p.i : p.i+2]
			p.i += 2
			return v, false, nil
		}
		return "", false, errors.New("bad boolean")
	}
	return "", false, errors.New("bad item")
}

func (p *sfParser) params() error {
	for p.peek() == ';' {
		p.i++
		p.ows()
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

func (p *sfParser) innerList() error {
	p.i++ // (
	for {
		for p.peek() == ' ' {
			p.i++
		}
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
