package kmn

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/loss"
)

// Bounds of the reader (docs/fuzzing.md): a source larger than this, or with more items, is refused.
const (
	maxSize  = 8 << 20
	maxItems = 1 << 20
)

// modNames are the modifier names of a virtual key (help.keyman.com developer/language/guide/virtual-keys).
var modNames = map[string]bool{"SHIFT": true, "CTRL": true, "LCTRL": true, "RCTRL": true, "ALT": true,
	"LALT": true, "RALT": true, "CAPS": true, "NCAPS": true}

// headerWords are the legacy header statements (before store(&...)), read as the system store of that name.
var headerWords = map[string]string{"name": "NAME", "version": "VERSION", "bitmap": "BITMAP", "bitmaps": "BITMAP",
	"copyright": "COPYRIGHT", "hotkey": "HOTKEY", "language": "LANGUAGE", "layout": "LAYOUT", "message": "MESSAGE"}

// funcNames are the statements written name(args).
var funcNames = map[string]bool{"store": true, "group": true, "any": true, "index": true, "notany": true,
	"deadkey": true, "dk": true, "outs": true, "use": true, "call": true, "set": true, "reset": true, "save": true,
	"if": true, "platform": true, "baselayout": true, "layer": true, "context": true}

// Read parses a keyboard source. Errors (kind kmn.malformed) make it return nil.
func Read(b []byte, name string) (*File, *loss.Report) {
	r := &loss.Report{}
	if len(b) > maxSize {
		r.Errorf("kmn.malformed", loss.Where{File: name}, "the source is larger than %d bytes", maxSize)
		return nil, r
	}
	text, ok := decode(b)
	if !ok {
		r.Errorf("kmn.malformed", loss.Where{File: name}, "the source is not UTF-8 or UTF-16 text")
		return nil, r
	}
	p := &parser{name: name, r: r, f: &File{}}
	p.run(text)
	if r.HasErrors() {
		return nil, r
	}
	return p.f, r
}

// decode returns the text of a source: UTF-8 (with or without a byte-order mark) or UTF-16 with one.
func decode(b []byte) (string, bool) {
	switch {
	case len(b) >= 2 && (b[0] == 0xFF && b[1] == 0xFE || b[0] == 0xFE && b[1] == 0xFF):
		if len(b)%2 != 0 {
			return "", false
		}
		u := make([]uint16, 0, len(b)/2-1)
		for i := 2; i+1 < len(b); i += 2 {
			if b[0] == 0xFF {
				u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
			} else {
				u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
			}
		}
		return string(utf16.Decode(u)), true
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		b = b[3:]
	}
	if !utf8.Valid(b) {
		return "", false
	}
	return string(b), true
}

type parser struct {
	name  string
	r     *loss.Report
	f     *File
	group *Group
	items int
}

func (p *parser) errf(line int, format string, args ...any) {
	p.r.Errorf("kmn.malformed", loss.Where{File: p.name, Line: line}, format, args...)
}

// run splits the text into logical lines (a line ending in '\' continues on the next) and parses each.
func (p *parser) run(text string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var cur strings.Builder
	start := 0
	for i, raw := range lines {
		line := strings.TrimRight(strings.ReplaceAll(raw, "\r", ""), " \t")
		if cur.Len() == 0 {
			start = i + 1
		}
		body, comment := stripComment(line)
		if strings.HasSuffix(strings.TrimRight(body, " \t"), "\\") && !comment {
			b := strings.TrimRight(body, " \t")
			cur.WriteString(b[:len(b)-1])
			cur.WriteByte(' ')
			continue
		}
		cur.WriteString(body)
		p.line(cur.String(), start)
		cur.Reset()
		if p.r.HasErrors() {
			return
		}
	}
	if cur.Len() > 0 {
		p.line(cur.String(), start)
	}
}

// stripComment removes a comment (a token 'c' or 'C' followed by a blank or the line end, outside quotes) and
// reports whether there was one.
func stripComment(line string) (string, bool) {
	var q rune
	prevBlank := true
	for i, c := range line {
		switch {
		case q != 0:
			if c == q {
				q = 0
				prevBlank = true // a comment may follow a closing quote directly
				continue
			}
		case c == '\'' || c == '"':
			q = c
		case (c == 'c' || c == 'C') && prevBlank:
			if i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t' {
				return line[:i], true
			}
		}
		prevBlank = q == 0 && (c == ' ' || c == '\t' || c == '(' || c == ')' || c == '[' || c == ']' || c == '>' || c == '+' || c == ',')
	}
	return line, false
}

type tokKind int

const (
	tItem tokKind = iota
	tPlus
	tGT
	tRange
)

type tok struct {
	kind tokKind
	item Item
}

// tokens splits one logical line.
func (p *parser) tokens(s string, line int) ([]tok, bool) {
	var out []tok
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c >= 0x80 && unicode.IsSpace(decodeRune(s[i:])):
			_, n := utf8.DecodeRuneInString(s[i:])
			i += n
		case strings.HasPrefix(s[i:], ".."):
			out = append(out, tok{kind: tRange})
			i += 2
			continue
		case c == '+':
			out = append(out, tok{kind: tPlus})
			i++
		case c == '>':
			out = append(out, tok{kind: tGT})
			i++
		case c == '\'' || c == '"':
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				p.errf(line, "a string is not closed")
				return nil, false
			}
			out = append(out, tok{item: Item{Kind: ItemText, Text: s[i+1 : i+1+j], Quoted: c}})
			i += j + 2
		case c == '[':
			j := closing(s, i, '[', ']')
			if j < 0 {
				p.errf(line, "a virtual key is not closed")
				return nil, false
			}
			it, ok := p.vkey(s[i+1:j], line)
			if !ok {
				return nil, false
			}
			out = append(out, tok{item: it})
			i = j + 1
		case c == '$':
			j := i + 1
			for j < len(s) && wordByte(s[j]) {
				j++
			}
			if j == i+1 {
				p.errf(line, "'$' without a name")
				return nil, false
			}
			out = append(out, tok{item: Item{Kind: ItemConst, Text: s[i+1 : j]}})
			i = j
		case wordByte(c) || c == '&':
			j := i + 1
			for j < len(s) && !strings.HasPrefix(s[j:], "..") && !(s[j] >= 0x80 && unicode.IsSpace(decodeRune(s[j:]))) && (wordByte(s[j]) || s[j] == '+' && j == i+1 && (c == 'U' || c == 'u')) {
				j++
			}
			w := s[i:j]
			k := j
			for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
				k++
			}
			lw := strings.ToLower(w)
			if k < len(s) && s[k] == '(' && (k == j || funcNames[lw]) {
				e := closing(s, k, '(', ')')
				if e < 0 {
					p.errf(line, "%s( is not closed", w)
					return nil, false
				}
				out = append(out, tok{item: Item{Kind: ItemFunc, Text: lw, Args: splitArgs(s[k+1 : e])}})
				i = e + 1
				continue
			}
			if t, ok := charCode(w); ok {
				out = append(out, tok{item: Item{Kind: ItemText, Text: t}})
			} else if strings.HasPrefix(lw, "u+") {
				p.errf(line, "%q is not a character code", w)
				return nil, false
			} else {
				out = append(out, tok{item: Item{Kind: ItemWord, Text: lw}})
			}
			i = j
		default:
			p.errf(line, "unexpected %q", string(rune(c)))
			return nil, false
		}
		p.items++
		if p.items > maxItems {
			p.errf(line, "more than %d items", maxItems)
			return nil, false
		}
	}
	return p.ranges(out, line)
}

// ranges expands `a .. b` (two single characters, Keyman 14) into the characters from a to b.
func (p *parser) ranges(in []tok, line int) ([]tok, bool) {
	var out []tok
	for i := 0; i < len(in); i++ {
		if in[i].kind != tRange {
			out = append(out, in[i])
			continue
		}
		if len(out) == 0 || i+1 >= len(in) || out[len(out)-1].kind != tItem || in[i+1].kind != tItem {
			p.errf(line, "a range '..' without two ends")
			return nil, false
		}
		x, y := out[len(out)-1].item, in[i+1].item
		i++
		if x.Kind == ItemVKey && y.Kind == ItemVKey && x.KeyChar == "" && y.KeyChar == "" &&
			len(x.Key) == len(y.Key) && len(x.Key) > 2 && strings.EqualFold(x.Key[:len(x.Key)-1], y.Key[:len(y.Key)-1]) &&
			strings.Join(x.Mods, " ") == strings.Join(y.Mods, " ") && x.Key[len(x.Key)-1] <= y.Key[len(y.Key)-1] {
			// [K_A] .. [K_Z], [K_NP0] .. [K_NP9]: the virtual keys between
			n := len(x.Key) - 1
			for c := x.Key[n] + 1; c <= y.Key[n]; c++ {
				it := x
				it.Key = x.Key[:n] + string(rune(c))
				out = append(out, tok{item: it})
			}
			continue
		}
		a, b := []rune(x.Text), []rune(y.Text)
		if x.Kind != ItemText || y.Kind != ItemText || len(a) == 0 || len(b) == 0 || b[0] < a[len(a)-1] {
			p.errf(line, "a range '..' needs two characters in order")
			return nil, false
		}
		// the range runs from the last character before '..' to the first after it ('a' .. 'zA' .. 'Z')
		lo, hi := a[len(a)-1], b[0]
		if int(hi-lo) > maxItems-p.items {
			p.errf(line, "a range of more than %d characters", maxItems)
			return nil, false
		}
		p.items += int(hi - lo)
		for c := lo + 1; c <= hi; c++ {
			if c >= 0xD800 && c <= 0xDFFF {
				continue
			}
			out = append(out, tok{item: Item{Kind: ItemText, Text: string(c), Quoted: y.Quoted}})
		}
		if len(b) > 1 {
			y.Text = string(b[1:])
			out = append(out, tok{item: y})
		}
	}
	return out, true
}

func wordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' ||
		c == '?' || c == '-' || c >= 0x80
}

// closing returns the index of the bracket closing the one at s[i], outside quotes, or -1.
func closing(s string, i int, open, close byte) int {
	depth := 0
	var q byte
	for j := i; j < len(s); j++ {
		c := s[j]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '\'' || c == '"':
			q = c
		case c == open:
			depth++
		case c == close:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// splitArgs splits a statement's argument text at commas outside quotes.
func splitArgs(s string) []string {
	var out []string
	var q byte
	start := 0
	for j := 0; j < len(s); j++ {
		c := s[j]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '\'' || c == '"':
			q = c
		case c == ',':
			out = append(out, strings.TrimSpace(s[start:j]))
			start = j + 1
		}
	}
	if t := strings.TrimSpace(s[start:]); t != "" || len(out) > 0 {
		out = append(out, t)
	}
	return out
}

// charCode reads U+xxxx, dNN (decimal), xNN (hexadecimal) and an all-digit octal code.
func charCode(w string) (string, bool) {
	var v uint64
	var err error
	switch {
	case len(w) > 2 && (w[:2] == "U+" || w[:2] == "u+"):
		v, err = strconv.ParseUint(w[2:], 16, 32)
	case len(w) > 1 && (w[0] == 'd' || w[0] == 'D') && allIn(w[1:], "0123456789"):
		v, err = strconv.ParseUint(w[1:], 10, 32)
	case len(w) > 1 && (w[0] == 'x' || w[0] == 'X') && allIn(w[1:], "0123456789abcdefABCDEF"):
		v, err = strconv.ParseUint(w[1:], 16, 32)
	case allIn(w, "01234567"):
		v, err = strconv.ParseUint(w, 8, 32)
	default:
		return "", false
	}
	if err != nil || v > 0x10FFFF || v >= 0xD800 && v <= 0xDFFF {
		return "", false
	}
	return string(rune(v)), true
}

func allIn(s, set string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune(set, c) {
			return false
		}
	}
	return true
}

// vkey parses the inside of [ ].
func (p *parser) vkey(s string, line int) (Item, bool) {
	it := Item{Kind: ItemVKey}
	s = strings.TrimSpace(s)
	for s != "" {
		if s[0] == '\'' || s[0] == '"' {
			j := strings.IndexByte(s[1:], s[0])
			if j < 0 || it.Key != "" || it.KeyChar != "" {
				p.errf(line, "a virtual character key is not closed")
				return it, false
			}
			it.KeyChar = s[1 : 1+j]
			if it.KeyChar == "" {
				p.errf(line, "an empty virtual character key")
				return it, false
			}
			s = strings.TrimSpace(s[j+2:])
			continue
		}
		j := strings.IndexAny(s, " \t")
		if j < 0 {
			j = len(s)
		}
		w := s[:j]
		s = strings.TrimSpace(s[j:])
		if modNames[strings.ToUpper(w)] && (s != "" || it.Key != "" || it.KeyChar != "") {
			it.Mods = append(it.Mods, strings.ToUpper(w))
			continue
		}
		if it.Key != "" || it.KeyChar != "" {
			p.errf(line, "a virtual key with two key codes")
			return it, false
		}
		it.Key = w
	}
	if it.Key == "" && it.KeyChar == "" {
		p.errf(line, "a virtual key without a key code")
		return it, false
	}
	return it, true
}

// compilerPrefix splits the prefix `$keyman:` (or `$keymanonly:`, `$keymanweb:`, `$kmfl:`, `$weaver:`) off a line:
// a line for another compiler is skipped (Keyman's own compiler reads the keyman ones; KeymanWeb lines are kept,
// since they are what Keyman's touch platforms run).
func compilerPrefix(s string) (string, bool) {
	t := strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(t, "$") {
		return s, true
	}
	i := strings.IndexByte(t, ':')
	if i < 0 || strings.ContainsAny(t[:i], " \t") {
		return s, true
	}
	switch strings.ToLower(t[1:i]) {
	case "keyman", "keymanonly", "keymanweb":
		return t[i+1:], true
	case "kmfl", "weaver":
		return "", false
	}
	return s, true
}

// line parses one logical line.
func (p *parser) line(s string, line int) {
	s, keep := compilerPrefix(s)
	if !keep {
		return
	}
	toks, ok := p.tokens(s, line)
	if !ok || len(toks) == 0 {
		return
	}
	first := toks[0].item
	switch {
	case toks[0].kind == tItem && first.Kind == ItemFunc && first.Text == "store":
		if len(first.Args) != 1 || first.Args[0] == "" {
			p.errf(line, "store() needs one name")
			return
		}
		st := &Store{Name: first.Args[0], Line: line}
		if strings.HasPrefix(st.Name, "&") {
			st.Name, st.System = st.Name[1:], true
		}
		for _, t := range toks[1:] {
			if t.kind != tItem {
				p.errf(line, "'+' or '>' in a store")
				return
			}
			st.Items = append(st.Items, t.item)
		}
		p.f.Stores = append(p.f.Stores, st)
	case toks[0].kind == tItem && first.Kind == ItemWord && first.Text == "begin":
		b := &Begin{Mode: "ansi", Line: line}
		rest := toks[1:]
		if len(rest) > 0 && rest[0].kind == tItem && rest[0].item.Kind == ItemWord {
			b.Mode = rest[0].item.Text
			rest = rest[1:]
		}
		if len(rest) != 2 || rest[0].kind != tGT || rest[1].item.Func() != "use" || len(rest[1].item.Args) != 1 {
			p.errf(line, "begin needs '> use(group)'")
			return
		}
		b.Group = rest[1].item.Args[0]
		p.f.Begins = append(p.f.Begins, b)
	case toks[0].kind == tItem && first.Kind == ItemFunc && first.Text == "group":
		if len(first.Args) != 1 || first.Args[0] == "" {
			p.errf(line, "group() needs one name")
			return
		}
		g := &Group{Name: first.Args[0], Line: line}
		for _, t := range toks[1:] {
			switch {
			case t.kind == tItem && t.item.Kind == ItemWord && t.item.Text == "using":
			case t.kind == tItem && t.item.Kind == ItemWord && t.item.Text == "keys":
				g.UsingKeys = true
			case t.kind == tItem && t.item.Kind == ItemWord && t.item.Text == "readonly":
				g.ReadOnly = true
			default:
				p.errf(line, "unexpected item after group()")
				return
			}
		}
		p.f.Groups = append(p.f.Groups, g)
		p.group = g
	case toks[0].kind == tItem && first.Kind == ItemWord && headerWords[first.Text] != "" && !hasRuleTokens(toks):
		st := &Store{Name: headerWords[first.Text], System: true, Line: line}
		for _, t := range toks[1:] {
			it := t.item
			if it.Kind == ItemWord {
				it = Item{Kind: ItemText, Text: it.Text}
			}
			st.Items = append(st.Items, it)
		}
		p.f.Stores = append(p.f.Stores, st)
	default:
		p.rule(toks, line)
	}
}

func hasRuleTokens(toks []tok) bool {
	for _, t := range toks {
		if t.kind != tItem {
			return true
		}
	}
	return false
}

// rule parses `context [+ key] > output`, `match > output` and `nomatch > output`.
func (p *parser) rule(toks []tok, line int) {
	if p.group == nil {
		p.errf(line, "a rule before the first group")
		return
	}
	ru := &Rule{Line: line}
	gt := -1
	plus := -1
	for i, t := range toks {
		switch t.kind {
		case tGT:
			if gt < 0 {
				gt = i
			}
		case tPlus:
			if gt < 0 && plus < 0 {
				plus = i
			}
		}
	}
	if gt < 0 {
		p.errf(line, "a line that is neither a statement nor a rule (no '>')")
		return
	}
	for i, t := range toks {
		if t.kind == tItem && t.item.Kind == ItemWord && !ruleWords[t.item.Text] && !(i == 0 && gt == 1 && (t.item.Text == "match" || t.item.Text == "nomatch")) {
			p.errf(line, "unknown word %q in a rule", t.item.Text)
			return
		}
	}
	lhs, rhs := toks[:gt], toks[gt+1:]
	for _, t := range rhs {
		if t.kind != tItem {
			p.errf(line, "'+' or '>' in an output")
			return
		}
		ru.Output = append(ru.Output, t.item)
	}
	if len(lhs) == 1 && plus < 0 && lhs[0].item.Kind == ItemWord && (lhs[0].item.Text == "match" || lhs[0].item.Text == "nomatch") {
		ru.Kind = RuleMatch
		if lhs[0].item.Text == "nomatch" {
			ru.Kind = RuleNoMatch
		}
		p.group.Rules = append(p.group.Rules, ru)
		return
	}
	ctx := lhs
	if plus >= 0 {
		ctx = lhs[:plus]
		key := lhs[plus+1:]
		if len(key) != 1 || key[0].kind != tItem {
			p.errf(line, "a rule needs exactly one key after '+'")
			return
		}
		k := key[0].item
		ru.Key = &k
	}
	for _, t := range ctx {
		ru.Context = append(ru.Context, t.item)
	}
	p.group.Rules = append(p.group.Rules, ru)
}

// String gives a short form of an item for messages.
func (it Item) String() string {
	switch it.Kind {
	case ItemText:
		return fmt.Sprintf("%q", it.Text)
	case ItemConst:
		return "$" + it.Text
	case ItemVKey:
		k := it.Key
		if it.KeyChar != "" {
			k = "'" + it.KeyChar + "'"
		}
		return "[" + strings.TrimSpace(strings.Join(it.Mods, " ")+" "+k) + "]"
	case ItemFunc:
		return it.Text + "(" + strings.Join(it.Args, ", ") + ")"
	}
	return it.Text
}

// ruleWords are the statements without arguments a rule may hold.
var ruleWords = map[string]bool{"nul": true, "beep": true, "context": true, "return": true}

func decodeRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}
