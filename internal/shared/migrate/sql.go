package migrate

import "strings"

// SplitStatements cuts a migration script into single statements so each one can be sent to
// PostgreSQL on its own (the extended protocol rejects multi-command strings).
//
// A semicolon only ends a statement when it sits at top level: line comments (--),
// block comments, single-quoted strings (” escapes a quote; a lone backslash stays literal,
// which is what standard_conforming_strings=on means), double-quoted identifiers,
// dollar-quoted bodies ($$ … $$ / $tag$ … $tag$) and parentheses all shield it.
func SplitStatements(script string) []string {
	var (
		out   []string
		buf   strings.Builder
		depth int
		i     int
	)
	flush := func() {
		if stmt := strings.TrimSpace(buf.String()); stmt != "" {
			out = append(out, stmt)
		}
		buf.Reset()
	}
	for i < len(script) {
		c := script[i]
		switch {
		case c == '-' && i+1 < len(script) && script[i+1] == '-':
			end := strings.IndexByte(script[i:], '\n')
			if end < 0 {
				buf.WriteString(script[i:])
				i = len(script)
			} else {
				buf.WriteString(script[i : i+end+1])
				i += end + 1
			}
		case c == '/' && i+1 < len(script) && script[i+1] == '*':
			end := strings.Index(script[i+2:], "*/")
			if end < 0 {
				buf.WriteString(script[i:])
				i = len(script)
			} else {
				stop := i + 2 + end + 2
				buf.WriteString(script[i:stop])
				i = stop
			}
		case c == '\'':
			buf.WriteByte(c)
			i++
			for i < len(script) {
				if script[i] == '\'' {
					if i+1 < len(script) && script[i+1] == '\'' {
						buf.WriteString("''")
						i += 2
						continue
					}
					buf.WriteByte('\'')
					i++
					break
				}
				buf.WriteByte(script[i])
				i++
			}
		case c == '"':
			buf.WriteByte(c)
			i++
			for i < len(script) && script[i] != '"' {
				buf.WriteByte(script[i])
				i++
			}
			if i < len(script) {
				buf.WriteByte('"')
				i++
			}
		case c == '$':
			tag, tagLen := dollarTag(script[i:])
			if tagLen == 0 {
				buf.WriteByte(c)
				i++
				continue
			}
			end := strings.Index(script[i+tagLen:], tag)
			if end < 0 {
				buf.WriteString(script[i:])
				i = len(script)
			} else {
				stop := i + tagLen + end + len(tag)
				buf.WriteString(script[i:stop])
				i = stop
			}
		case c == '(':
			depth++
			buf.WriteByte(c)
			i++
		case c == ')':
			if depth > 0 {
				depth--
			}
			buf.WriteByte(c)
			i++
		case c == ';' && depth == 0:
			flush()
			i++
		default:
			buf.WriteByte(c)
			i++
		}
	}
	flush()
	return out
}

// dollarTag reports the dollar-quote opener at the head of s ("$$" or "$tag$") and its length,
// or (”, 0) when s does not start one.
func dollarTag(s string) (string, int) {
	j := 1
	for j < len(s) && isTagChar(s[j]) {
		j++
	}
	if j >= len(s) || s[j] != '$' {
		return "", 0
	}
	tag := s[:j+1]
	if !validTag(tag[1 : len(tag)-1]) {
		return "", 0
	}
	return tag, len(tag)
}

func isTagChar(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// validTag mirrors the SQL dollar-quoted string rule: the tag is empty or must not start
// with a digit (and only ASCII letters/digits/underscore are allowed by isTagChar).
func validTag(tag string) bool {
	if tag == "" {
		return true
	}
	return tag[0] < '0' || tag[0] > '9'
}
