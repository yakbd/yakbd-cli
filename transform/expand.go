// Package transform expands CLDR transforms (SPEC §13.2) into literal rules: a finite list of texts a transform's
// `from` matches, each with the text that replaces it. A target whose runtime matches literal texts at the end of
// its context compiles transforms this way (kbl-spec targets/touch-runtime.md §5, "What the compiler expands", D202;
// targets/chromeos.md §4). What the expansion covers: literal characters, \u{…} escapes, escaped characters,
// ${string variable}, character classes and $[set or uset variable] with finitely many single-character members,
// and at most one capture group around one such class; a `to` of literal text, \u{…}, ${string variable}, $1 (the
// captured character) and $[1:set variable] (the member of that set at the index of the captured character in its
// own class). Markers (\m{id} in from and to, \m{.} in from: each marker) are expanded by ExpandMarked for a runtime
// that keeps them in its context (touch-runtime.md §5); Expand reports them as ErrMarker (ChromeOS compiles none).
package transform

import (
	"errors"
	"fmt"
	"strings"

	"github.com/yakbd/yakbd-cli/internal/unicode/norm"
	"github.com/yakbd/yakbd-cli/model"
)

// MaxRules is the most rules one transform may expand to.
const MaxRules = 1024

// Rule is one literal rule: the text From at the end of the context becomes To.
type Rule struct {
	From, To string
}

// ErrMarker is returned for a transform that uses a marker (\m{…}).
var ErrMarker = errors.New("the transform uses a marker")

// item is one step of a `from`: the texts it matches, in order; capture marks the one capture group.
type item struct {
	alts    []string
	capture bool
}

type expander struct {
	l       *model.Layout
	vars    map[string]*model.Variable
	markers Markers // nil: a marker is ErrMarker
}

// Markers is how a runtime writes markers: Rune is the character of the marker id (ok false: the marker is left
// out and written as nothing: the runtime has too many), All the characters of every marker, for \m{.}.
type Markers interface {
	Rune(id string) (rune, bool)
	All() []rune
}

// Expand returns the literal rules of one transform, in the order of D202: every combination of the class members,
// the leftmost class varying slowest. With nfc, every from and to is put in NFC (settings.normalization enabled).
// The error says why the transform cannot be expanded.
func Expand(l *model.Layout, t model.Transform, nfc bool) ([]Rule, error) {
	return ExpandMarked(l, t, nfc, nil)
}

// ExpandMarked is Expand with markers written as m says (nil: ErrMarker). NFC leaves the markers' noncharacters
// as they are.
func ExpandMarked(l *model.Layout, t model.Transform, nfc bool, m Markers) ([]Rule, error) {
	e := &expander{l: l, vars: map[string]*model.Variable{}, markers: m}
	for _, v := range l.Variables {
		e.vars[v.ID] = v
	}
	items, err := e.from([]rune(t.From))
	if err != nil {
		return nil, err
	}
	n := 1
	capIdx := -1
	for i, it := range items {
		if len(it.alts) == 0 {
			return nil, errors.New("a class has no members")
		}
		n *= len(it.alts)
		if n > MaxRules {
			return nil, fmt.Errorf("more than %d rules", MaxRules)
		}
		if it.capture {
			capIdx = i
		}
	}
	to := ""
	if t.To != nil {
		to = *t.To
	}
	var rules []Rule
	idx := make([]int, len(items))
	for {
		var b strings.Builder
		for i, it := range items {
			b.WriteString(it.alts[idx[i]])
		}
		captured, capPos := "", -1
		if capIdx >= 0 {
			captured, capPos = items[capIdx].alts[idx[capIdx]], idx[capIdx]
		}
		out, err := e.to([]rune(to), captured, capPos, capIdx >= 0)
		if err != nil {
			return nil, err
		}
		r := Rule{From: b.String(), To: out}
		if nfc {
			r.From, r.To = norm.NFC(r.From), norm.NFC(r.To)
		}
		if r.From == "" {
			return nil, errors.New("the transform matches the empty text")
		}
		rules = append(rules, r)
		// next combination, the last item varying fastest
		i := len(items) - 1
		for ; i >= 0; i-- {
			idx[i]++
			if idx[i] < len(items[i].alts) {
				break
			}
			idx[i] = 0
		}
		if i < 0 {
			break
		}
	}
	return rules, nil
}

// escape reads the escape at r[i] == '\\' and returns its text and the index after it.
func escape(r []rune, i int) (string, int, error) {
	if i+1 >= len(r) {
		return "", 0, errors.New("a pattern ends with a backslash")
	}
	switch c := r[i+1]; c {
	case 'u':
		if i+2 < len(r) && r[i+2] == '{' {
			j := i + 3
			for j < len(r) && r[j] != '}' {
				j++
			}
			if j >= len(r) {
				return "", 0, errors.New("an unterminated \\u{")
			}
			var out []rune
			for _, f := range strings.Fields(string(r[i+3 : j])) {
				var v rune
				if len(f) > 6 {
					return "", 0, fmt.Errorf("bad code point %q", f)
				}
				for _, h := range f {
					switch {
					case h >= '0' && h <= '9':
						v = v*16 + h - '0'
					case h >= 'a' && h <= 'f':
						v = v*16 + h - 'a' + 10
					case h >= 'A' && h <= 'F':
						v = v*16 + h - 'A' + 10
					default:
						return "", 0, fmt.Errorf("bad code point %q", f)
					}
				}
				if v > 0x10ffff || v >= 0xd800 && v < 0xe000 {
					return "", 0, fmt.Errorf("bad code point %q", f)
				}
				out = append(out, v)
			}
			if len(out) == 0 {
				return "", 0, errors.New("an empty \\u{}")
			}
			return string(out), j + 1, nil
		}
		return "", 0, errors.New("\\u without braces")
	case 'm':
		return "", 0, ErrMarker
	case 'd', 'D', 'w', 'W', 's', 'S', 'b', 'B', 'p', 'P', 'N', 'x':
		return "", 0, fmt.Errorf("the escape \\%c", c)
	case 'n':
		return "\n", i + 2, nil
	case 't':
		return "\t", i + 2, nil
	case 'r':
		return "\r", i + 2, nil
	default:
		return string(c), i + 2, nil
	}
}

// name reads a variable name after "${" or "$[" at r[i] and returns it and the index after the closing bracket.
func name(r []rune, i int, close rune) (string, int, error) {
	j := i
	for j < len(r) && r[j] != close {
		j++
	}
	if j >= len(r) {
		return "", 0, errors.New("an unterminated variable")
	}
	return string(r[i:j]), j + 1, nil
}

func (e *expander) from(r []rune) ([]item, error) {
	var items []item
	groups := 0
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case e.isMarker(r, i):
			alts, j, err := e.marker(r, i, true)
			if err != nil {
				return nil, err
			}
			items = append(items, item{alts: alts})
			i = j
		case c == '\\':
			s, j, err := escape(r, i)
			if err != nil {
				return nil, err
			}
			items = append(items, item{alts: []string{s}})
			i = j
		case c == '[':
			alts, j, err := e.class(r, i)
			if err != nil {
				return nil, err
			}
			items = append(items, item{alts: alts})
			i = j
		case c == '$' && i+1 < len(r) && r[i+1] == '{':
			s, j, err := e.stringVar(r, i+2)
			if err != nil {
				return nil, err
			}
			items = append(items, item{alts: []string{s}})
			i = j
		case c == '$' && i+1 < len(r) && r[i+1] == '[':
			alts, j, err := e.setVar(r, i+2)
			if err != nil {
				return nil, err
			}
			items = append(items, item{alts: alts})
			i = j
		case c == '(':
			groups++
			if groups > 1 {
				return nil, errors.New("more than one group")
			}
			var alts []string
			var j int
			var err error
			switch {
			case i+1 < len(r) && r[i+1] == '[':
				alts, j, err = e.class(r, i+1)
			case i+2 < len(r) && r[i+1] == '$' && r[i+2] == '[':
				alts, j, err = e.setVar(r, i+3)
			default:
				return nil, errors.New("a group that is not one class")
			}
			if err != nil {
				return nil, err
			}
			if j >= len(r) || r[j] != ')' {
				return nil, errors.New("a group that is not one class")
			}
			items = append(items, item{alts: alts, capture: true})
			i = j + 1
		case strings.ContainsRune(".*+?{}|^$)", c):
			return nil, fmt.Errorf("the regular-expression operator %q", c)
		default:
			items = append(items, item{alts: []string{string(c)}})
			i++
		}
	}
	return items, nil
}

// class reads a character class at r[i] == '[' and returns its members in order (ranges ascending, repeats once).
func (e *expander) class(r []rune, i int) ([]string, int, error) {
	i++
	if i < len(r) && r[i] == '^' {
		return nil, 0, errors.New("a negated class")
	}
	var members []rune
	seen := map[rune]bool{}
	add := func(c rune) {
		if !seen[c] {
			seen[c] = true
			members = append(members, c)
		}
	}
	single := func() (rune, error) {
		c := r[i]
		switch {
		case c == '\\':
			s, j, err := escape(r, i)
			if err != nil {
				return 0, err
			}
			rs := []rune(s)
			if len(rs) != 1 {
				return 0, errors.New("a class member of several characters")
			}
			i = j
			return rs[0], nil
		case c == '[' || c == '$' || c == '{':
			return 0, errors.New("a nested set, variable or string in a class")
		}
		i++
		return c, nil
	}
	for {
		if i >= len(r) {
			return nil, 0, errors.New("an unterminated class")
		}
		if r[i] == ']' {
			break
		}
		lo, err := single()
		if err != nil {
			return nil, 0, err
		}
		if i+1 < len(r) && r[i] == '-' && r[i+1] != ']' {
			i++
			hi, err := single()
			if err != nil {
				return nil, 0, err
			}
			if hi < lo || hi-lo >= MaxRules {
				return nil, 0, errors.New("a range that is reversed or too large")
			}
			for c := lo; c <= hi; c++ {
				add(c)
			}
			continue
		}
		add(lo)
	}
	out := make([]string, len(members))
	for k, c := range members {
		out[k] = string(c)
	}
	return out, i + 1, nil
}

// stringVar reads ${name} (r[i] is the name's first character) and returns its text.
func (e *expander) stringVar(r []rune, i int) (string, int, error) {
	n, j, err := name(r, i, '}')
	if err != nil {
		return "", 0, err
	}
	v, ok := e.vars[n]
	if !ok || v.Type != "string" {
		return "", 0, fmt.Errorf("${%s} is not a string variable", n)
	}
	s, err := e.literal([]rune(v.Value))
	if err != nil {
		return "", 0, err
	}
	return s, j, nil
}

// setVar reads $[name] (r[i] is the name's first character) and returns the set's members, single characters.
func (e *expander) setVar(r []rune, i int) ([]string, int, error) {
	n, j, err := name(r, i, ']')
	if err != nil {
		return nil, 0, err
	}
	m, err := e.members(n)
	if err != nil {
		return nil, 0, err
	}
	return m, j, nil
}

// members are the members of a set or uset variable, in order; each must be one character.
func (e *expander) members(n string) ([]string, error) {
	v, ok := e.vars[n]
	if !ok || v.Type == "string" {
		return nil, fmt.Errorf("$[%s] is not a set variable", n)
	}
	if v.Type == "uset" {
		r := []rune(strings.TrimSpace(v.Value))
		if len(r) == 0 || r[0] != '[' {
			return nil, fmt.Errorf("$[%s] is not a class", n)
		}
		m, j, err := e.class(r, 0)
		if err != nil {
			return nil, err
		}
		if j != len(r) {
			return nil, fmt.Errorf("$[%s] is more than one class", n)
		}
		return m, nil
	}
	var out []string
	for _, f := range strings.Fields(v.Value) {
		s, err := e.literal([]rune(f))
		if err != nil {
			return nil, err
		}
		if len([]rune(s)) != 1 {
			return nil, fmt.Errorf("$[%s] has a member of several characters", n)
		}
		out = append(out, s)
	}
	return out, nil
}

// literal is a text of literal characters, escapes and string variables (a variable value, or a set member).
func (e *expander) literal(r []rune) (string, error) {
	var b strings.Builder
	for i := 0; i < len(r); {
		switch {
		case r[i] == '\\':
			s, j, err := escape(r, i)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
			i = j
		case r[i] == '$' && i+1 < len(r) && r[i+1] == '{':
			s, j, err := e.stringVar(r, i+2)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
			i = j
		default:
			b.WriteRune(r[i])
			i++
		}
	}
	return b.String(), nil
}

// to expands a `to` for one match: captured is the group's text and capPos its index in its class.
func (e *expander) to(r []rune, captured string, capPos int, hasGroup bool) (string, error) {
	var b strings.Builder
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case e.isMarker(r, i):
			alts, j, err := e.marker(r, i, false)
			if err != nil {
				return "", err
			}
			b.WriteString(alts[0])
			i = j
		case c == '\\':
			s, j, err := escape(r, i)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
			i = j
		case c == '$' && i+1 < len(r) && r[i+1] == '{':
			s, j, err := e.stringVar(r, i+2)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
			i = j
		case c == '$' && i+1 < len(r) && r[i+1] == '1':
			if !hasGroup {
				return "", errors.New("$1 without a group")
			}
			b.WriteString(captured)
			i += 2
		case c == '$' && i+3 < len(r) && r[i+1] == '[' && r[i+2] == '1' && r[i+3] == ':':
			if !hasGroup {
				return "", errors.New("$[1:…] without a group")
			}
			n, j, err := name(r, i+4, ']')
			if err != nil {
				return "", err
			}
			m, err := e.members(n)
			if err != nil {
				return "", err
			}
			if capPos >= len(m) {
				return "", fmt.Errorf("$[1:%s] has no member at index %d", n, capPos)
			}
			b.WriteString(m[capPos])
			i = j
		case c == '$':
			return "", errors.New("a variable or group reference outside the subset")
		default:
			b.WriteRune(c)
			i++
		}
	}
	return b.String(), nil
}

// isMarker reports whether r[i] starts a marker \m{…} that e writes (it has Markers).
func (e *expander) isMarker(r []rune, i int) bool {
	return e.markers != nil && r[i] == '\\' && i+2 < len(r) && r[i+1] == 'm' && r[i+2] == '{'
}

// marker reads \m{id} at r[i] and returns its character; with each, \m{.} is every marker's character.
func (e *expander) marker(r []rune, i int, each bool) ([]string, int, error) {
	id, j, err := name(r, i+3, '}')
	if err != nil {
		return nil, 0, err
	}
	if id == "." {
		if !each {
			return nil, 0, errors.New("\\m{.} in a to")
		}
		var out []string
		for _, m := range e.markers.All() {
			out = append(out, string(m))
		}
		if len(out) == 0 {
			return nil, 0, errors.New("\\m{.} and the layout has no markers")
		}
		return out, j, nil
	}
	if m, ok := e.markers.Rune(id); ok {
		return []string{string(m)}, j, nil
	}
	return []string{""}, j, nil
}
