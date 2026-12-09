package kbdgen

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Marshal writes a mapping node as a YAML document of the subset Parse reads. Keys are written plain when they
// are words YAML reads as text, else single-quoted; scalars are written single-quoted (double-quoted when they
// hold control characters), as literal block scalars when they hold line breaks, and plain only when Node.Plain
// is set (numbers kbdgen reads as integers). Sequences of scalars are written as flow sequences.
func Marshal(n *Node) []byte {
	var b strings.Builder
	if n.Kind != Map {
		panic("kbdgen.Marshal: the document must be a mapping")
	}
	writeMap(&b, n, 0)
	return []byte(b.String())
}

func writeMap(b *strings.Builder, n *Node, ind int) {
	pad := strings.Repeat(" ", ind)
	for _, p := range n.Pairs {
		b.WriteString(pad)
		b.WriteString(quoteKey(p.Key))
		b.WriteByte(':')
		v := p.Value
		switch v.Kind {
		case Map:
			if len(v.Pairs) == 0 {
				panic(fmt.Sprintf("kbdgen.Marshal: empty mapping at %q", p.Key))
			}
			b.WriteByte('\n')
			writeMap(b, v, ind+2)
		case Seq:
			b.WriteByte(' ')
			writeFlow(b, v)
			b.WriteByte('\n')
		default:
			writeScalar(b, v, ind+2)
		}
	}
}

func writeFlow(b *strings.Builder, n *Node) {
	b.WriteByte('[')
	for i, it := range n.Items {
		if i > 0 {
			b.WriteString(", ")
		}
		if it.Kind != Scalar || strings.Contains(it.Text, "\n") {
			panic("kbdgen.Marshal: a sequence holds scalars on one line only")
		}
		b.WriteString(quote(it.Text))
	}
	b.WriteByte(']')
}

// writeScalar writes " value\n" after a key; a multi-line value as a literal block indented ind.
func writeScalar(b *strings.Builder, n *Node, ind int) {
	if n.Plain && plainSafe.MatchString(n.Text) {
		b.WriteString(" " + n.Text + "\n")
		return
	}
	// a carriage return cannot be a literal block's text: the reader takes CR LF as a line break
	if !strings.Contains(n.Text, "\n") || strings.Contains(n.Text, "\r") {
		b.WriteString(" " + quote(n.Text) + "\n")
		return
	}
	body := strings.TrimRight(n.Text, "\n")
	trail := len(n.Text) - len(body)
	b.WriteString(" |")
	if strings.HasPrefix(body, " ") || strings.HasPrefix(body, "\n") {
		b.WriteString("2")
	}
	switch {
	case trail == 0:
		b.WriteByte('-')
	case trail > 1:
		b.WriteByte('+')
	}
	b.WriteByte('\n')
	pad := strings.Repeat(" ", ind)
	for _, l := range strings.Split(body, "\n") {
		if l != "" {
			b.WriteString(pad)
			b.WriteString(l)
		}
		b.WriteByte('\n')
	}
	for i := 1; i < trail; i++ {
		b.WriteByte('\n')
	}
}

var plainSafe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]*$`)

var plainKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*$`)

// yamlWords are plain words some YAML reader takes as a boolean or null.
var yamlWords = map[string]bool{"y": true, "yes": true, "n": true, "no": true, "true": true, "false": true,
	"on": true, "off": true, "null": true}

func quoteKey(k string) string {
	if plainKey.MatchString(k) && !yamlWords[strings.ToLower(k)] {
		return k
	}
	return quote(k)
}

// quote writes a scalar single-quoted, or double-quoted with escapes when it holds a control or format character.
func quote(s string) string {
	for _, r := range s {
		if unicode.IsControl(r) || r == ' ' || r == ' ' || r == '\ufeff' {
			return doubleQuote(s)
		}
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func doubleQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsControl(r) || r == ' ' || r == ' ' || r == '\ufeff':
			if r > 0xffff {
				fmt.Fprintf(&b, `\U%08X`, r)
			} else {
				fmt.Fprintf(&b, `\u%04X`, r)
			}
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// M builds a mapping node from key, value pairs; values are *Node or string (a quoted scalar). A nil *Node value
// leaves its pair out.
func M(kv ...any) *Node {
	n := &Node{Kind: Map}
	for i := 0; i+1 < len(kv); i += 2 {
		var v *Node
		switch x := kv[i+1].(type) {
		case *Node:
			v = x
		case string:
			v = S(x)
		default:
			panic(fmt.Sprintf("kbdgen.M: value of type %T", x))
		}
		if v == nil {
			continue
		}
		n.Pairs = append(n.Pairs, Pair{Key: kv[i].(string), Value: v})
	}
	return n
}

// S is a quoted scalar node; I a plain one (an integer).
func S(s string) *Node { return &Node{Kind: Scalar, Text: s} }

// I is a plain scalar node holding an integer.
func I(v int) *Node { return &Node{Kind: Scalar, Text: fmt.Sprint(v), Plain: true} }

// Add appends a pair to a mapping node.
func (n *Node) Add(key string, v *Node) { n.Pairs = append(n.Pairs, Pair{Key: key, Value: v}) }
