package kmn

import (
	"fmt"
	"strings"
	"unicode"
)

// Write writes a source: a comment line per Header entry, the system stores, the other stores, the begin
// statements, then the groups with their rules. Text is written in single quotes where it can be, otherwise in
// double quotes; characters that are not graphic, combining marks and quotes that cannot be quoted are written as
// U+xxxx codes. The output is UTF-8 with a byte-order mark (what Keyman Developer writes) and CRLF line ends.
func Write(f *File, header ...string) []byte {
	var b strings.Builder
	b.WriteString("\uFEFF")
	nl := func() { b.WriteString("\r\n") }
	for _, h := range header {
		b.WriteString(strings.TrimRight("c "+h, " "))
		nl()
	}
	if len(header) > 0 {
		nl()
	}
	for _, sys := range []bool{true, false} {
		any := false
		for _, s := range f.Stores {
			if s.System != sys {
				continue
			}
			name := s.Name
			if s.System {
				name = "&" + name
			}
			b.WriteString("store(" + name + ")")
			if len(s.Items) > 0 {
				b.WriteString(" " + Items(s.Items))
			}
			nl()
			any = true
		}
		if any {
			nl()
		}
	}
	for _, bg := range f.Begins {
		b.WriteString("begin " + modeName(bg.Mode) + " > use(" + bg.Group + ")")
		nl()
	}
	for _, g := range f.Groups {
		nl()
		b.WriteString("group(" + g.Name + ")")
		if g.UsingKeys {
			b.WriteString(" using keys")
		}
		if g.ReadOnly {
			b.WriteString(" readonly")
		}
		nl()
		for _, r := range g.Rules {
			b.WriteString(RuleString(r))
			nl()
		}
	}
	return []byte(b.String())
}

func modeName(m string) string {
	switch m {
	case "unicode":
		return "Unicode"
	case "ansi":
		return "ANSI"
	case "newcontext":
		return "NewContext"
	case "postkeystroke":
		return "PostKeystroke"
	}
	return m
}

// RuleString writes one rule.
func RuleString(r *Rule) string {
	var lhs string
	switch r.Kind {
	case RuleMatch:
		lhs = "match"
	case RuleNoMatch:
		lhs = "nomatch"
	default:
		lhs = Items(r.Context)
		if r.Key != nil {
			lhs = strings.TrimSpace(lhs + " + " + Items([]Item{*r.Key}))
		}
	}
	out := Items(r.Output)
	if out == "" || out == "''" {
		out = "nul"
	}
	return lhs + " > " + out
}

// Items writes items separated by blanks; adjacent text items are joined first.
func Items(items []Item) string {
	var parts []string
	var text strings.Builder
	pending := false
	flush := func() {
		if pending {
			q := quote(text.String())
			if q == "" && len(items) == 1 {
				q = "''" // an empty store; an empty run among other items is left out (kmc refuses '', KM02017)
			}
			if q != "" {
				parts = append(parts, q)
			}
			text.Reset()
			pending = false
		}
	}
	for _, it := range items {
		if it.Kind == ItemText {
			text.WriteString(it.Text)
			pending = true
			continue
		}
		flush()
		switch it.Kind {
		case ItemConst:
			parts = append(parts, "$"+it.Text)
		case ItemVKey:
			k := it.Key
			if it.KeyChar != "" {
				k = quote(it.KeyChar)
			}
			parts = append(parts, "["+strings.TrimSpace(strings.Join(it.Mods, " ")+" "+k)+"]")
		case ItemFunc:
			parts = append(parts, it.Text+"("+strings.Join(it.Args, ", ")+")")
		case ItemWord:
			parts = append(parts, it.Text)
		}
	}
	flush()
	return strings.Join(parts, " ")
}

// plain reports a character that may stand inside a quoted string.
func plain(c rune) bool {
	return c >= 0x20 && unicode.IsGraphic(c) && !unicode.Is(unicode.Mn, c) && !unicode.Is(unicode.Me, c) &&
		c != 0xFEFF
}

// quote writes text as quoted runs and U+xxxx codes.
func quote(s string) string {
	var parts []string
	var run []rune
	flush := func() {
		if len(run) == 0 {
			return
		}
		r := string(run)
		q := "'"
		if strings.ContainsRune(r, '\'') {
			q = "\""
		}
		parts = append(parts, q+r+q)
		run = nil
	}
	hasSingle, hasDouble := false, false
	for _, c := range s {
		if !plain(c) || c == '\'' && hasDouble || c == '"' && hasSingle {
			flush()
			hasSingle, hasDouble = false, false
			parts = append(parts, fmt.Sprintf("U+%04X", c))
			continue
		}
		if c == '\'' {
			hasSingle = true
		}
		if c == '"' {
			hasDouble = true
		}
		run = append(run, c)
	}
	flush()
	return strings.Join(parts, " ")
}
