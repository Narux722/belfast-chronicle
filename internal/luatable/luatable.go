// Package luatable reads the client's configuration tables as the client
// ships them, Lua files whose rows read
//
//	pg.base.<table>[<id>] = { field = value, ... }
//
// (or pg.<table>[<id>] = {...}), into the JSON shape the server's data uses:
// an object of rows by id. Lua values map to JSON as the data does: a table
// with only positional items (or keys 1..n) is a list, any other an object;
// a bare global name the dump doesn't define is nil, and nil leaves a hole.
package luatable

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// nilValue marks a Lua nil while a table is being read.
type nilValue struct{}

var luaNil = nilValue{}

// Rows reads every row of table in the Lua source src, by id.
func Rows(src, table string) (map[string]any, error) {
	start := regexp.MustCompile(`pg(?:\.base)?\.` + regexp.QuoteMeta(table) + `\[(\d+)\]\s*=\s*\{`)
	rows := map[string]any{}
	for _, m := range start.FindAllStringSubmatchIndex(src, -1) {
		p := &parser{s: src, i: m[1] - 1}
		value, err := p.table()
		if err != nil {
			return nil, fmt.Errorf("row %s: %w", src[m[2]:m[3]], err)
		}
		rows[src[m[2]:m[3]]] = value
	}
	return rows, nil
}

// JSON writes rows compactly, without escaping <, > and & (the tables' rich
// text keeps its tags readable).
func JSON(rows map[string]any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rows); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

type parser struct {
	s string
	i int
}

var (
	numberRe = regexp.MustCompile(`^-?(?:0[xX][0-9a-fA-F]+|\d+(?:\.\d+)?(?:[eE][-+]?\d+)?)`)
	nameRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*`)
	keyRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\s*=`)
	longRe   = regexp.MustCompile(`^\[(=*)\[`)
)

func (p *parser) errorf(format string, args ...any) error {
	end := min(p.i+40, len(p.s))
	return fmt.Errorf("at %d (%q): %s", p.i, p.s[p.i:end], fmt.Sprintf(format, args...))
}

// skip passes spaces and -- comments.
func (p *parser) skip() {
	for p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			p.i++
		case strings.HasPrefix(p.s[p.i:], "\ufeff"), strings.HasPrefix(p.s[p.i:], "\u00a0"):
			// a byte order mark or a no-break space, as some dumped files carry
			// in the middle of a row
			_, size := utf8.DecodeRuneInString(p.s[p.i:])
			p.i += size
		case strings.HasPrefix(p.s[p.i:], "--"):
			if end := strings.IndexByte(p.s[p.i:], '\n'); end >= 0 {
				p.i += end
			} else {
				p.i = len(p.s)
			}
		default:
			return
		}
	}
}

// longString reads a [[...]] or [==[...]==] string at p.i; ok is false when
// there is none.
func (p *parser) longString() (string, bool, error) {
	m := longRe.FindStringSubmatch(p.s[p.i:])
	if m == nil {
		return "", false, nil
	}
	closing := "]" + m[1] + "]"
	start := p.i + len(m[0])
	// Lua drops a line break right after the opening
	if strings.HasPrefix(p.s[start:], "\r") {
		start++
	}
	if strings.HasPrefix(p.s[start:], "\n") {
		start++
	}
	end := strings.Index(p.s[start:], closing)
	if end < 0 {
		return "", true, p.errorf("long string never closed")
	}
	p.i = start + end + len(closing)
	return p.s[start : start+end], true, nil
}

func (p *parser) value() (any, error) {
	p.skip()
	if p.i >= len(p.s) {
		return nil, p.errorf("value expected")
	}
	if text, ok, err := p.longString(); ok || err != nil {
		return text, err
	}
	switch c := p.s[p.i]; c {
	case '{':
		return p.table()
	case '"', '\'':
		return p.quoted()
	}
	if m := numberRe.FindString(p.s[p.i:]); m != "" {
		p.i += len(m)
		return number(m)
	}
	for _, word := range []struct {
		text  string
		value any
	}{{"true", true}, {"false", false}, {"nil", luaNil}} {
		if strings.HasPrefix(p.s[p.i:], word.text) && !isNameByte(p.s, p.i+len(word.text)) {
			p.i += len(word.text)
			return word.value, nil
		}
	}
	// a bare name (a global of the client, as ship_unlock): the dumped tables
	// don't define it, so it is nil
	if m := nameRe.FindString(p.s[p.i:]); m != "" {
		p.i += len(m)
		return luaNil, nil
	}
	return nil, p.errorf("unexpected value")
}

func isNameByte(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	c := s[i]
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func number(text string) (float64, error) {
	negative := strings.HasPrefix(text, "-")
	digits := strings.TrimPrefix(text, "-")
	if strings.HasPrefix(digits, "0x") || strings.HasPrefix(digits, "0X") {
		n, err := strconv.ParseUint(digits[2:], 16, 64)
		if negative {
			return -float64(n), err
		}
		return float64(n), err
	}
	return strconv.ParseFloat(text, 64)
}

// quoted reads a "..." or '...' string with its escapes; \ddd is a byte.
func (p *parser) quoted() (string, error) {
	quote := p.s[p.i]
	p.i++
	var out strings.Builder
	for p.i < len(p.s) && p.s[p.i] != quote {
		c := p.s[p.i]
		if c != '\\' {
			out.WriteByte(c)
			p.i++
			continue
		}
		p.i++
		if p.i >= len(p.s) {
			break
		}
		e := p.s[p.i]
		switch {
		case e == 'n':
			out.WriteByte('\n')
		case e == 't':
			out.WriteByte('\t')
		case e == 'r':
			out.WriteByte('\r')
		case e >= '0' && e <= '9':
			n := 0
			digits := 0
			for digits < 3 && p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
				n = n*10 + int(p.s[p.i]-'0')
				p.i++
				digits++
			}
			out.WriteByte(byte(n))
			continue
		default:
			// \", \', \\ and a line break stand for themselves
			out.WriteByte(e)
		}
		p.i++
	}
	if p.i >= len(p.s) {
		return "", p.errorf("string never closed")
	}
	p.i++
	return out.String(), nil
}

// table reads {...} at p.i.
func (p *parser) table() (any, error) {
	p.i++ // {
	var list []any
	keyed := map[string]any{}
	holes := false
	for {
		p.skip()
		if p.i >= len(p.s) {
			return nil, p.errorf("table never closed")
		}
		if p.s[p.i] == '}' {
			p.i++
			break
		}
		key, hasKey := "", false
		if p.s[p.i] == '[' && !longRe.MatchString(p.s[p.i:]) {
			p.i++
			k, err := p.value()
			if err != nil {
				return nil, err
			}
			p.skip()
			if p.i >= len(p.s) || p.s[p.i] != ']' {
				return nil, p.errorf("] expected")
			}
			p.i++
			p.skip()
			if p.i >= len(p.s) || p.s[p.i] != '=' {
				return nil, p.errorf("= expected")
			}
			p.i++
			key, hasKey = keyText(k), true
		} else if m := keyRe.FindString(p.s[p.i:]); m != "" && !strings.HasPrefix(p.s[p.i+len(m):], "=") {
			key, hasKey = strings.TrimSpace(strings.TrimSuffix(m, "=")), true
			p.i += len(m)
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		switch {
		case !hasKey:
			if v == luaNil {
				holes = true
			}
			list = append(list, v)
		case v != luaNil:
			keyed[key] = v
		}
		p.skip()
		if p.i < len(p.s) && (p.s[p.i] == ',' || p.s[p.i] == ';') {
			p.i++
		}
	}
	if len(keyed) == 0 && !holes {
		if list == nil {
			return []any{}, nil
		}
		return list, nil
	}
	// positional items take their index as key, over a [n] = key
	for n, v := range list {
		if v != luaNil {
			keyed[strconv.Itoa(n+1)] = v
		}
	}
	if len(keyed) == 0 {
		return []any{}, nil // {nil}: empty
	}
	// {[1] = a, [2] = b} is a list in Lua, and in the data
	sequence := make([]any, len(keyed))
	for n := range sequence {
		v, ok := keyed[strconv.Itoa(n+1)]
		if !ok {
			return keyed, nil
		}
		sequence[n] = v
	}
	return sequence, nil
}

// keyText is a [key]'s name as a JSON object key.
func keyText(k any) string {
	switch k := k.(type) {
	case string:
		return k
	case float64:
		return strconv.FormatFloat(k, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(k)
	}
	return fmt.Sprint(k)
}
