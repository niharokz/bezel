package config

// A small YAML reader for configuration files.
//
// Bezel has no third-party dependencies, so it carries its own parser for
// the part of YAML a config file needs: nested maps, lists (of scalars or
// maps), quoted and plain scalars, flow lists like [a, b], empty {} / [],
// block scalars (| and >) and comments. Anchors, tags and multi-document
// streams are not supported; the parser says so with a line number instead
// of guessing.

import (
	"fmt"
	"strconv"
	"strings"
)

type yline struct {
	n      int    // 1-based line number in the file
	indent int    // leading spaces
	text   string // content without indent or comment
	raw    string // full original line, for block scalars
}

type yparser struct {
	lines []yline
	pos   int
}

// parseYAML turns YAML text into a tree of map[string]any, []any and string
// (plain scalars stay strings; nil means null). The decoder converts types.
func parseYAML(src string) (any, error) {
	p := &yparser{}
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(raw, "---") && strings.TrimSpace(raw) == "---" {
			if i == 0 || len(p.lines) == 0 {
				continue
			}
			return nil, fmt.Errorf("line %d: multiple YAML documents are not supported", i+1)
		}
		body := raw
		ind := 0
		for ind < len(body) && body[ind] == ' ' {
			ind++
		}
		if ind < len(body) && body[ind] == '\t' {
			return nil, fmt.Errorf("line %d: use spaces, not tabs, for indentation", i+1)
		}
		text := strings.TrimRight(stripComment(body[ind:]), " \t")
		p.lines = append(p.lines, yline{n: i + 1, indent: ind, text: text, raw: raw})
	}
	p.skipBlank()
	if p.pos >= len(p.lines) {
		return map[string]any{}, nil
	}
	v, err := p.block(p.lines[p.pos].indent)
	if err != nil {
		return nil, err
	}
	p.skipBlank()
	if p.pos < len(p.lines) {
		l := p.lines[p.pos]
		return nil, fmt.Errorf("line %d: unexpected indentation", l.n)
	}
	return v, nil
}

// stripComment removes a trailing "# comment" that is outside quotes.
// A '#' only starts a comment at the beginning or after whitespace,
// so URLs with fragments survive.
func stripComment(s string) string {
	inS, inD := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'' && !inD:
			inS = !inS
		case c == '"' && !inS:
			if i == 0 || s[i-1] != '\\' {
				inD = !inD
			}
		case c == '#' && !inS && !inD && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

func (p *yparser) skipBlank() {
	for p.pos < len(p.lines) && p.lines[p.pos].text == "" {
		p.pos++
	}
}

func (p *yparser) peek() (yline, bool) {
	p.skipBlank()
	if p.pos >= len(p.lines) {
		return yline{}, false
	}
	return p.lines[p.pos], true
}

func isListItem(t string) bool { return t == "-" || strings.HasPrefix(t, "- ") }

func (p *yparser) block(indent int) (any, error) {
	l, ok := p.peek()
	if !ok {
		return nil, nil
	}
	if strings.HasPrefix(l.text, "&") || strings.HasPrefix(l.text, "*") || strings.HasPrefix(l.text, "!") {
		return nil, fmt.Errorf("line %d: anchors, aliases and tags are not supported", l.n)
	}
	if isListItem(l.text) {
		return p.list(indent)
	}
	if _, _, isKey := splitKey(l.text); isKey {
		return p.mapping(indent)
	}
	// A lone scalar block (e.g. a value on its own line under a key).
	p.pos++
	return scalar(l.text, l.n)
}

// list reads the lines of a YAML list at this indent.
func (p *yparser) list(indent int) (any, error) {
	out := []any{}
	for {
		l, ok := p.peek()
		if !ok || l.indent < indent {
			return out, nil
		}
		if l.indent > indent {
			return nil, fmt.Errorf("line %d: unexpected indentation inside a list", l.n)
		}
		if !isListItem(l.text) {
			return out, nil
		}
		rest := strings.TrimSpace(strings.TrimPrefix(l.text, "-"))
		if rest == "" {
			p.pos++
			nl, ok := p.peek()
			if !ok || nl.indent <= indent {
				out = append(out, nil)
				continue
			}
			v, err := p.block(nl.indent)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			continue
		}
		// "- key: value" starts a map whose keys sit where "key" begins.
		if _, _, isKey := splitKey(rest); isKey && !strings.HasPrefix(rest, "[") && !strings.HasPrefix(rest, "{") && !isQuotedScalar(rest) {
			child := indent + (len(l.text) - len(strings.TrimLeft(strings.TrimPrefix(l.text, "-"), " ")))
			p.lines[p.pos] = yline{n: l.n, indent: child, text: rest, raw: l.raw}
			v, err := p.mapping(child)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			continue
		}
		p.pos++
		v, err := value(rest, l.n)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

// mapping reads the lines of a YAML map at this indent.
func (p *yparser) mapping(indent int) (any, error) {
	out := map[string]any{}
	for {
		l, ok := p.peek()
		if !ok || l.indent < indent {
			return out, nil
		}
		if l.indent > indent {
			return nil, fmt.Errorf("line %d: unexpected indentation", l.n)
		}
		if isListItem(l.text) {
			return out, nil
		}
		key, rest, isKey := splitKey(l.text)
		if !isKey {
			return nil, fmt.Errorf("line %d: expected \"key: value\", got %q", l.n, l.text)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("line %d: key %q appears twice", l.n, key)
		}
		p.pos++
		switch {
		case rest == "":
			nl, ok := p.peek()
			switch {
			case ok && nl.indent > indent:
				v, err := p.block(nl.indent)
				if err != nil {
					return nil, err
				}
				out[key] = v
			case ok && nl.indent == indent && isListItem(nl.text):
				// YAML allows a list at the same indent as its key.
				v, err := p.list(indent)
				if err != nil {
					return nil, err
				}
				out[key] = v
			default:
				out[key] = nil
			}
		case rest == "|" || rest == ">" || rest == "|-" || rest == ">-":
			out[key] = p.blockScalar(indent, rest)
		default:
			v, err := value(rest, l.n)
			if err != nil {
				return nil, err
			}
			out[key] = v
		}
	}
}

// blockScalar reads the lines of a | or > scalar (deeper than indent).
func (p *yparser) blockScalar(indent int, style string) string {
	var lines []string
	base := -1
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if strings.TrimSpace(l.raw) != "" {
			ind := len(l.raw) - len(strings.TrimLeft(l.raw, " "))
			if ind <= indent {
				break
			}
			if base < 0 {
				base = ind
			}
			if ind >= base {
				lines = append(lines, l.raw[base:])
			} else {
				lines = append(lines, strings.TrimLeft(l.raw, " "))
			}
		} else {
			lines = append(lines, "")
		}
		p.pos++
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	sep := "\n"
	if strings.HasPrefix(style, ">") {
		sep = " "
	}
	s := strings.Join(lines, sep)
	if !strings.HasSuffix(style, "-") {
		s += "\n"
	}
	return s
}

// splitKey splits "key: value" (or "key:") outside quotes.
func splitKey(t string) (key, rest string, ok bool) {
	inS, inD := false, false
	for i := 0; i < len(t); i++ {
		c := t[i]
		switch {
		case c == '\'' && !inD:
			inS = !inS
		case c == '"' && !inS:
			inD = !inD
		case c == ':' && !inS && !inD && (i == len(t)-1 || t[i+1] == ' '):
			k := strings.TrimSpace(t[:i])
			if k == "" {
				return "", "", false
			}
			if isQuotedScalar(k) {
				if uq, err := unquote(k); err == nil {
					k = uq
				}
			}
			return k, strings.TrimSpace(t[i+1:]), true
		}
	}
	return "", "", false
}

func isQuotedScalar(s string) bool {
	return len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\''))
}

// value parses an inline value: a flow list, flow map or scalar.
func value(s string, n int) (any, error) {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "&") || strings.HasPrefix(s, "*") || strings.HasPrefix(s, "!"):
		return nil, fmt.Errorf("line %d: anchors, aliases and tags are not supported", n)
	case strings.HasPrefix(s, "["):
		if !strings.HasSuffix(s, "]") {
			return nil, fmt.Errorf("line %d: a [list] must close on the same line", n)
		}
		out := []any{}
		for _, part := range splitFlow(s[1 : len(s)-1]) {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			v, err := value(part, n)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case strings.HasPrefix(s, "{"):
		if !strings.HasSuffix(s, "}") {
			return nil, fmt.Errorf("line %d: a {map} must close on the same line", n)
		}
		out := map[string]any{}
		for _, part := range splitFlow(s[1 : len(s)-1]) {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			k, r, ok := splitKey(part)
			if !ok {
				return nil, fmt.Errorf("line %d: expected key: value inside {}", n)
			}
			v, err := value(r, n)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	}
	return scalar(s, n)
}

// splitFlow splits on commas that are outside quotes and brackets.
func splitFlow(s string) []string {
	var parts []string
	depth, start := 0, 0
	inS, inD := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'' && !inD:
			inS = !inS
		case c == '"' && !inS:
			inD = !inD
		case (c == '[' || c == '{') && !inS && !inD:
			depth++
		case (c == ']' || c == '}') && !inS && !inD:
			depth--
		case c == ',' && depth == 0 && !inS && !inD:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func scalar(s string, n int) (any, error) {
	if isQuotedScalar(s) {
		v, err := unquote(s)
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", n, err)
		}
		return quoted(v), nil
	}
	if strings.HasPrefix(s, "\"") || strings.HasPrefix(s, "'") {
		return nil, fmt.Errorf("line %d: unclosed quote", n)
	}
	switch s {
	case "~", "null", "Null", "NULL":
		return nil, nil
	}
	return s, nil
}

// quoted marks a scalar that was written in quotes, so "yes" or "30" stay
// strings even when the target is an any.
type quoted string

func unquote(s string) (string, error) {
	if s[0] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	v, err := strconv.Unquote(s)
	if err != nil {
		return "", fmt.Errorf("bad escape in %s", s)
	}
	return v, nil
}
