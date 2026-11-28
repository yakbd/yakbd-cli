package kmnkbl

import (
	"strconv"
	"strings"
)

// patItem is one element of the transform pattern subset that a Keyman rule can hold (kbl-spec coverage/kmn.md
// §5): literal text, a marker, a set variable (from: `($[var])`, a capture group around a set; to: `$[n:var]` or
// `$n`).
type patItem struct {
	text   string // literal characters
	marker string // \m{id}
	set    string // from: the set variable of a capture group; to: the variable of $[n:var] ("" with $n)
	group  int    // the capture group number (from: counted; to: referenced)
}

// parsePattern parses a CLDR transform pattern (from when isFrom, else to) into the subset, inlining string
// variables. ok is false for anything outside it (character classes, alternation, quantifiers, groups that are not
// `($[var])`, unknown variables).
func parsePattern(p string, isFrom bool, strVars, setVars map[string]bool, value func(string) string) ([]patItem, bool) {
	var out []patItem
	lit := func(s string) {
		if n := len(out); n > 0 && out[n-1].text != "" {
			out[n-1].text += s
			return
		}
		out = append(out, patItem{text: s})
	}
	groups := 0
	r := []rune(p)
	for i := 0; i < len(r); i++ {
		c := r[i]
		rest := string(r[i:])
		switch {
		case strings.HasPrefix(rest, `\u{`):
			j := strings.IndexRune(rest, '}')
			if j < 0 {
				return nil, false
			}
			for _, h := range strings.Fields(rest[3:j]) {
				v, err := strconv.ParseUint(h, 16, 32)
				if err != nil || v > 0x10FFFF || v >= 0xD800 && v <= 0xDFFF {
					return nil, false
				}
				lit(string(rune(v)))
			}
			i += len([]rune(rest[:j]))
		case strings.HasPrefix(rest, `\m{`):
			j := strings.IndexRune(rest, '}')
			if j < 0 || rest[3:j] == "." {
				return nil, false
			}
			out = append(out, patItem{marker: rest[3:j]})
			i += len([]rune(rest[:j]))
		case c == '\\' && i+1 < len(r) && strings.ContainsRune(`\[](){}.*+?|^$-&`+"`'\"/:;,<>=!@#%~ ", r[i+1]):
			lit(string(r[i+1]))
			i++
		case c == '\\':
			return nil, false
		case isFrom && strings.HasPrefix(rest, "($[") && strings.Contains(rest, "])"):
			j := strings.Index(rest, "])")
			name := rest[3:j]
			if !setVars[name] {
				return nil, false
			}
			groups++
			out = append(out, patItem{set: name, group: groups})
			i += len([]rune(rest[:j+1]))
		case !isFrom && strings.HasPrefix(rest, "$[") && strings.Contains(rest, "]"):
			j := strings.Index(rest, "]")
			k := strings.IndexByte(rest[:j], ':')
			if k < 0 {
				return nil, false
			}
			n, err := strconv.Atoi(rest[2:k])
			if err != nil || n < 1 || !setVars[rest[k+1:j]] {
				return nil, false
			}
			out = append(out, patItem{set: rest[k+1 : j], group: n})
			i += len([]rune(rest[:j]))
		case !isFrom && c == '$' && i+1 < len(r) && r[i+1] >= '1' && r[i+1] <= '9':
			out = append(out, patItem{group: int(r[i+1] - '0')})
			i++
		case strings.HasPrefix(rest, "${") && strings.Contains(rest, "}"):
			j := strings.IndexByte(rest, '}')
			name := rest[2:j]
			if !strVars[name] {
				return nil, false
			}
			v, ok := parsePattern(value(name), false, strVars, nil, value)
			if !ok {
				return nil, false
			}
			for _, x := range v {
				if x.text != "" {
					lit(x.text)
				} else {
					out = append(out, x)
				}
			}
			i += len([]rune(rest[:j]))
		case strings.ContainsRune("[](){}.*+?|^$", c):
			return nil, false
		default:
			lit(string(c))
		}
	}
	return out, true
}

// literal returns the text of a pattern that is only literal text.
func literal(items []patItem) (string, bool) {
	var b strings.Builder
	for _, it := range items {
		if it.text == "" {
			return "", false
		}
		b.WriteString(it.text)
	}
	return b.String(), true
}

// escapePattern writes text as a CLDR pattern literal: characters with a meaning in patterns are escaped.
func escapePattern(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case strings.ContainsRune(`\[](){}.*+?|^$`, c):
			b.WriteRune('\\')
			b.WriteRune(c)
		case c < 0x20 || c == 0x7F || c >= 0xFDD0 && c <= 0xFDEF:
			b.WriteString(`\u{` + strconv.FormatInt(int64(c), 16) + `}`)
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}
