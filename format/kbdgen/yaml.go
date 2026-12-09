package kbdgen

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind is the kind of a YAML node.
type Kind int

const (
	// Scalar is a string (every scalar of a bundle is read as its text; Plain tells a plain one from a quoted one).
	Scalar Kind = iota
	// Map is a block mapping, its entries in file order.
	Map
	// Seq is a block or flow sequence.
	Seq
)

// Node is one node of the YAML subset of a bundle file (docs/kbdgen.md §2).
type Node struct {
	Kind  Kind
	Line  int     // 1-based line of the node (of its key, for a mapping entry's value that starts on the key's line)
	Text  string  // Scalar: the value
	Plain bool    // Scalar: written without quotes (a plain scalar: what YAML may read as a number or a boolean)
	Pairs []Pair  // Map
	Items []*Node // Seq
}

// Pair is one entry of a mapping.
type Pair struct {
	Key   string
	Line  int
	Value *Node
}

// Get returns the value of a mapping's key, nil when the node is not a mapping or has no such key.
func (n *Node) Get(key string) *Node {
	if n == nil || n.Kind != Map {
		return nil
	}
	for _, p := range n.Pairs {
		if p.Key == key {
			return p.Value
		}
	}
	return nil
}

// Str returns a scalar's text and whether the node is a scalar.
func (n *Node) Str() (string, bool) {
	if n == nil || n.Kind != Scalar {
		return "", false
	}
	return n.Text, true
}

// SyntaxError is a YAML input outside the subset, or malformed.
type SyntaxError struct {
	Line int
	Msg  string
	// Subset marks YAML that is valid but outside the subset; ParseSkipping leaves out the entry that holds it.
	Subset bool
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Parse reads a YAML document of the subset that kbdgen bundles use: block mappings and sequences, flow sequences of
// scalars, plain, single- and double-quoted scalars on one line, literal (|) and folded (>) block scalars with a
// chomping indicator, comments, and an optional leading "---". Anchors, aliases, tags, flow mappings, multi-line
// quoted scalars and flow sequences, and a mapping on one line or in a sequence item are outside the subset (Parse
// refuses them, ParseSkipping leaves them out); duplicate keys, several documents and tab indentation are refused. A
// plain scalar may continue on deeper indented lines (folded with spaces). Every scalar is read as text.
func Parse(data []byte) (*Node, error) {
	n, skipped, err := ParseSkipping(data)
	if err == nil && len(skipped) > 0 {
		return nil, skipped[0]
	}
	return n, err
}

// ParseSkipping is Parse that leaves out each mapping entry or sequence item holding YAML outside the subset, with
// every line indented under it, and returns those as Subset errors. YAML that is not valid (tab indentation, a
// duplicate key, an indentation that fits no node) is still an error.
func ParseSkipping(data []byte) (*Node, []*SyntaxError, error) {
	if !utf8.Valid(data) {
		return nil, nil, &SyntaxError{Line: 1, Msg: "not UTF-8"}
	}
	s := strings.TrimPrefix(string(data), "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	p := &parser{lines: strings.Split(s, "\n")}
	// a trailing newline gives one empty last line
	if n := len(p.lines); n > 0 && p.lines[n-1] == "" {
		p.lines = p.lines[:n-1]
	}
	p.skip()
	if p.i < len(p.lines) && strings.TrimRight(p.lines[p.i], " ") == "---" {
		p.i++
		p.skip()
	}
	if p.i >= len(p.lines) {
		return &Node{Kind: Map, Line: 1}, nil, nil
	}
	ind := indentOf(p.lines[p.i])
	if ind != 0 {
		return nil, nil, p.errf("the document does not start in column 1")
	}
	n, err := p.block(0)
	if err != nil {
		return nil, nil, err
	}
	p.skip()
	if p.i < len(p.lines) {
		return nil, nil, p.errf("unexpected content")
	}
	return n, p.skipped, nil
}

type parser struct {
	lines   []string
	i       int // current line index
	skipped []*SyntaxError
}

func (p *parser) errf(format string, args ...any) error {
	return &SyntaxError{Line: p.i + 1, Msg: fmt.Sprintf(format, args...)}
}

// subsetf is errf for YAML that is valid but outside the subset.
func (p *parser) subsetf(format string, args ...any) error {
	return &SyntaxError{Line: p.i + 1, Msg: fmt.Sprintf(format, args...), Subset: true}
}

// skipEntry leaves out the mapping entry or sequence item that starts on line start, indented ind, when err is YAML
// outside the subset: it records err and moves past the lines indented deeper (for a mapping entry also a sequence
// at ind, which is its value). It reports whether it did.
func (p *parser) skipEntry(err error, start, ind int, inMap bool) bool {
	se, ok := err.(*SyntaxError)
	if !ok || !se.Subset {
		return false
	}
	p.skipped = append(p.skipped, se)
	for p.i = start + 1; p.i < len(p.lines); p.i++ {
		l := p.lines[p.i]
		li := indentOf(l)
		rest := l[min(li, len(l)):]
		if !blank(l) && li <= ind && !(inMap && li == ind && (rest == "-" || strings.HasPrefix(rest, "- "))) {
			break
		}
	}
	return true
}

// blank reports whether a line is empty or a comment.
func blank(l string) bool {
	t := strings.TrimLeft(l, " ")
	return t == "" || t[0] == '#'
}

// skip moves past empty and comment lines.
func (p *parser) skip() {
	for p.i < len(p.lines) && blank(p.lines[p.i]) {
		p.i++
	}
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// block reads the block node whose first line is the current line, indented ind.
func (p *parser) block(ind int) (*Node, error) {
	l := p.lines[p.i]
	if strings.HasPrefix(strings.TrimLeft(l, " "), "\t") {
		return nil, p.errf("tab indentation")
	}
	rest := l[ind:]
	if rest == "-" || strings.HasPrefix(rest, "- ") {
		return p.seq(ind)
	}
	return p.mapping(ind)
}

func (p *parser) mapping(ind int) (*Node, error) {
	n := &Node{Kind: Map, Line: p.i + 1}
	seen := map[string]bool{}
	for {
		p.skip()
		if p.i >= len(p.lines) {
			return n, nil
		}
		l := p.lines[p.i]
		li := indentOf(l)
		if strings.HasPrefix(l[li:], "\t") {
			return nil, p.errf("tab indentation")
		}
		if li < ind {
			return n, nil
		}
		if li > ind {
			return nil, p.errf("unexpected indentation")
		}
		rest := l[ind:]
		if strings.HasPrefix(rest, "- ") || rest == "-" {
			return nil, p.errf("a sequence item inside a mapping")
		}
		start := p.i
		key, after, err := p.key(rest)
		if err != nil {
			if p.skipEntry(err, start, ind, true) {
				continue
			}
			return nil, err
		}
		if seen[key] {
			return nil, p.errf("duplicate key %q", key)
		}
		seen[key] = true
		line := p.i + 1
		v, err := p.value(ind, after, true)
		if err != nil {
			if p.skipEntry(err, start, ind, true) {
				continue
			}
			return nil, err
		}
		n.Pairs = append(n.Pairs, Pair{Key: key, Line: line, Value: v})
	}
}

func (p *parser) seq(ind int) (*Node, error) {
	n := &Node{Kind: Seq, Line: p.i + 1}
	for {
		p.skip()
		if p.i >= len(p.lines) {
			return n, nil
		}
		l := p.lines[p.i]
		li := indentOf(l)
		if strings.HasPrefix(l[li:], "\t") {
			return nil, p.errf("tab indentation")
		}
		if li < ind {
			return n, nil
		}
		rest := l[ind:]
		if li > ind || !(rest == "-" || strings.HasPrefix(rest, "- ")) {
			if li == ind {
				return n, nil // a mapping key after a sequence at the same indentation (the parent's next key)
			}
			return nil, p.errf("unexpected indentation")
		}
		start := p.i
		after := strings.TrimPrefix(rest, "-")
		if strings.TrimSpace(after) != "" && !blank(after) {
			t := strings.TrimLeft(after, " ")
			if _, _, err := p.key(t); err == nil && !strings.HasPrefix(t, "'") && !strings.HasPrefix(t, "\"") && !strings.HasPrefix(t, "[") {
				p.skipEntry(p.subsetf("a mapping inside a sequence item is outside the subset"), start, ind, false)
				continue
			}
		}
		v, err := p.value(ind, after, false)
		if err == nil && v.Kind == Map {
			err = &SyntaxError{Line: start + 1, Msg: "a mapping inside a sequence item is outside the subset", Subset: true}
		}
		if err != nil {
			if p.skipEntry(err, start, ind, false) {
				continue
			}
			return nil, err
		}
		n.Items = append(n.Items, v)
	}
}

// key reads a mapping key at the start of s and returns it with the text after the colon.
func (p *parser) key(s string) (string, string, error) {
	if s == "" {
		return "", "", p.errf("empty line")
	}
	switch s[0] {
	case '\'', '"':
		k, n, err := p.quoted(s)
		if err != nil {
			return "", "", err
		}
		r := s[n:]
		r = strings.TrimLeft(r, " ")
		if !strings.HasPrefix(r, ":") || (len(r) > 1 && r[1] != ' ') {
			return "", "", p.errf("a quoted key without ':'")
		}
		return k, r[1:], nil
	case '?', '&', '*', '!', '{', '[', '|', '>', '%', '@', '`':
		return "", "", p.subsetf("%q at the start of a key is outside the subset", s[0])
	}
	i := strings.Index(s, ": ")
	if strings.HasSuffix(s, ":") && (i < 0 || i == len(s)-1) {
		i = len(s) - 1
	}
	if c := strings.Index(s, " #"); c >= 0 && c < i {
		return "", "", p.errf("a comment before ':'")
	}
	if i <= 0 {
		return "", "", p.errf("expected 'key: value'")
	}
	return strings.TrimRight(s[:i], " "), s[i+1:], nil
}

// value reads the value after "key:" (or "-"): an inline scalar or flow sequence, a block scalar, or a nested
// block on the following lines. ind is the indentation of the key; inMap says a nested sequence may sit at ind.
func (p *parser) value(ind int, after string, inMap bool) (*Node, error) {
	line := p.i + 1
	t := strings.TrimLeft(after, " ")
	if t == "" || t[0] == '#' {
		if t != "" && len(after) == len(t) {
			return nil, p.errf("a comment without a space before it")
		}
		p.i++
		p.skip()
		if p.i < len(p.lines) {
			li := indentOf(p.lines[p.i])
			rest := p.lines[p.i][min(li, len(p.lines[p.i])):]
			isSeq := rest == "-" || strings.HasPrefix(rest, "- ")
			if li > ind || (inMap && li == ind && isSeq) {
				return p.block(li)
			}
		}
		return &Node{Kind: Scalar, Line: line, Plain: true}, nil // an empty value (YAML null)
	}
	switch t[0] {
	case '|', '>':
		return p.blockScalar(ind, t)
	case '[':
		n, err := p.flowSeq(t)
		p.i++
		return n, err
	case '{', '&', '*', '!', '%', '@', '`':
		return nil, p.subsetf("%q at the start of a value is outside the subset", t[0])
	case '\'', '"':
		s, n, err := p.quoted(t)
		if err != nil {
			return nil, err
		}
		if r := strings.TrimLeft(t[n:], " "); r != "" && r[0] != '#' {
			return nil, p.errf("text after a quoted scalar")
		}
		p.i++
		return &Node{Kind: Scalar, Line: line, Text: s}, nil
	}
	s := t
	if c := strings.Index(s, " #"); c >= 0 {
		s = s[:c]
	}
	s = strings.TrimRight(s, " \t")
	if strings.Contains(s, ": ") || strings.HasSuffix(s, ":") {
		return nil, p.subsetf("a mapping on one line is outside the subset")
	}
	p.i++
	// a plain scalar continues on the following lines indented deeper than its key: they are folded into it
	for p.i < len(p.lines) && !blank(p.lines[p.i]) && indentOf(p.lines[p.i]) > ind {
		c := strings.TrimLeft(p.lines[p.i], " ")
		if strings.HasPrefix(c, "\t") {
			return nil, p.errf("tab indentation")
		}
		if i := strings.Index(c, " #"); i >= 0 {
			c = c[:i]
		}
		c = strings.TrimRight(c, " \t")
		if strings.Contains(c, ": ") || strings.HasSuffix(c, ":") || (!inMap && strings.HasPrefix(c, "- ")) {
			return nil, p.errf("a mapping or sequence inside a plain scalar")
		}
		s += " " + c
		p.i++
	}
	return &Node{Kind: Scalar, Line: line, Text: s, Plain: true}, nil
}

func (p *parser) nextContent() int {
	j := p.i
	for j < len(p.lines) && blank(p.lines[j]) {
		j++
	}
	return j
}

// blockScalar reads a literal (|) or folded (>) block scalar; h is its header.
func (p *parser) blockScalar(ind int, h string) (*Node, error) {
	line := p.i + 1
	folded := h[0] == '>'
	chomp := byte(0)
	explicit := 0
	hs := h[1:]
	if c := strings.Index(hs, " #"); c >= 0 {
		hs = hs[:c]
	}
	hs = strings.TrimRight(hs, " ")
	for _, c := range []byte(hs) {
		switch {
		case (c == '-' || c == '+') && chomp == 0:
			chomp = c
		case c >= '1' && c <= '9' && explicit == 0:
			explicit = int(c - '0')
		default:
			return nil, p.errf("block scalar header %q", h)
		}
	}
	p.i++
	start := p.i
	// the content indentation: explicit, else that of the first non-empty line
	bi := 0
	if explicit > 0 {
		bi = ind + explicit
	} else {
		for j := start; j < len(p.lines); j++ {
			if strings.TrimLeft(p.lines[j], " ") != "" {
				bi = indentOf(p.lines[j])
				break
			}
		}
		if bi <= ind {
			bi = ind + 1
		}
	}
	var content []string
	for p.i < len(p.lines) {
		l := p.lines[p.i]
		if strings.TrimLeft(l, " ") == "" {
			content = append(content, "")
			p.i++
			continue
		}
		if indentOf(l) < bi {
			break
		}
		content = append(content, l[bi:])
		p.i++
	}
	// trailing empty lines belong to the scalar only for chomping; give back none of them (comments are content
	// only inside the indentation, and an empty line is no node)
	trail := 0
	for trail < len(content) && content[len(content)-1-trail] == "" {
		trail++
	}
	body := content[:len(content)-trail]
	var text string
	if folded {
		text = fold(body)
	} else {
		text = strings.Join(body, "\n")
	}
	if len(body) > 0 {
		switch chomp {
		case '-':
		case '+':
			text += "\n" + strings.Repeat("\n", trail)
		default:
			text += "\n"
		}
	}
	return &Node{Kind: Scalar, Line: line, Text: text}, nil
}

// fold joins the lines of a folded block scalar: a line break between two lines of text becomes a space, empty
// lines become line breaks, and lines indented more than the first keep their breaks.
func fold(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			prev := lines[i-1]
			switch {
			case l == "" || prev == "":
				if l == "" {
					b.WriteByte('\n')
				}
			case strings.HasPrefix(l, " ") || strings.HasPrefix(prev, " "):
				b.WriteByte('\n')
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteString(l)
	}
	return b.String()
}

// flowSeq reads a flow sequence of scalars on one line: [a, 'b', "c"].
func (p *parser) flowSeq(s string) (*Node, error) {
	n := &Node{Kind: Seq, Line: p.i + 1}
	i := 1
	for {
		for i < len(s) && s[i] == ' ' {
			i++
		}
		if i >= len(s) {
			return nil, p.subsetf("a flow sequence on several lines is outside the subset")
		}
		if s[i] == ']' {
			if len(n.Items) > 0 {
				return nil, p.errf("',' before ']'")
			}
			i++
			break
		}
		var item string
		plain := false
		switch s[i] {
		case '\'', '"':
			v, m, err := p.quoted(s[i:])
			if err != nil {
				return nil, err
			}
			item, i = v, i+m
		case '[', '{', '&', '*', '!':
			return nil, p.subsetf("%q inside a flow sequence is outside the subset", s[i])
		default:
			j := i
			for j < len(s) && s[j] != ',' && s[j] != ']' {
				j++
			}
			item, i, plain = strings.TrimRight(s[i:j], " "), j, true
			if item == "" || strings.Contains(item, ": ") {
				return nil, p.errf("flow sequence item")
			}
		}
		n.Items = append(n.Items, &Node{Kind: Scalar, Line: p.i + 1, Text: item, Plain: plain})
		for i < len(s) && s[i] == ' ' {
			i++
		}
		if i >= len(s) {
			return nil, p.subsetf("a flow sequence on several lines is outside the subset")
		}
		if s[i] == ']' {
			i++
			break
		}
		if s[i] != ',' {
			return nil, p.errf("expected ',' or ']'")
		}
		i++
		for i < len(s) && s[i] == ' ' {
			i++
		}
		if i < len(s) && s[i] == ']' {
			i++ // a trailing comma
			break
		}
	}
	if r := strings.TrimLeft(s[i:], " "); r != "" && r[0] != '#' {
		return nil, p.errf("text after a flow sequence")
	}
	return n, nil
}

// quoted reads a single- or double-quoted scalar at the start of s (on one line) and returns its value and the
// number of bytes it took.
func (p *parser) quoted(s string) (string, int, error) {
	q := s[0]
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if q == '\'' {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				return b.String(), i + 1, nil
			}
			b.WriteByte(c)
			continue
		}
		switch c {
		case '"':
			return b.String(), i + 1, nil
		case '\\':
			if i+1 >= len(s) {
				return "", 0, p.subsetf("a double-quoted scalar on several lines is outside the subset")
			}
			i++
			e := s[i]
			if r, ok := simpleEscapes[e]; ok {
				b.WriteString(r)
				continue
			}
			n := map[byte]int{'x': 2, 'u': 4, 'U': 8}[e]
			if n == 0 || i+n >= len(s) {
				return "", 0, p.errf("escape \\%c", e)
			}
			v, err := strconv.ParseUint(s[i+1:i+1+n], 16, 32)
			if err != nil || !utf8.ValidRune(rune(v)) {
				return "", 0, p.errf("escape \\%c%s", e, s[i+1:i+1+n])
			}
			b.WriteRune(rune(v))
			i += n
		default:
			b.WriteByte(c)
		}
	}
	return "", 0, p.subsetf("a quoted scalar on several lines is outside the subset")
}

var simpleEscapes = map[byte]string{
	'0': "\x00", 'a': "\a", 'b': "\b", 't': "\t", '\t': "\t", 'n': "\n", 'v': "\v", 'f': "\f", 'r': "\r",
	'e': "\x1b", ' ': " ", '"': "\"", '/': "/", '\\': "\\", 'N': "\u0085", '_': " ", 'L': " ",
	'P': " ",
}
