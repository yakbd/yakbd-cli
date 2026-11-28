// Package kcm reads and writes Android key character map files (.kcm), the physical-keyboard layouts of Android
// (kbl-spec coverage/kcm.md). The reader is as strict as the platform's own parser (AOSP frameworks/native
// libs/input/KeyCharacterMap.cpp, read for facts only; CLEAN-ROOM.md, "Android"), because the platform drops a file
// with one bad token as a whole and silently keeps the generic map: what this package reads, Android 15 reads, and
// what it writes, it reads again. Lookup (emulate.go) is the platform's lookup of a character for a key and meta
// state, the oracle of the writer and the importer.
package kcm

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
)

// File is one .kcm file.
type File struct {
	// Type is the keyboard type: OVERLAY for a layout in an APK; NUMERIC, PREDICTIVE, ALPHA, FULL or
	// SPECIAL_FUNCTION for a device's base map.
	Type string
	// Maps are the `map key` lines in file order.
	Maps []Map
	// Keys are the key blocks in file order.
	Keys []*Key
}

// Map is one `map key [usage] <code> <label>` line.
type Map struct {
	Usage   bool   // a HID usage instead of a Linux scan code
	Code    int    // the scan code or usage
	KeyCode string // the key code label, without KEYCODE_
	Line    int
}

// Key is one `key <label> { ... }` block.
type Key struct {
	KeyCode string // the key code label, without KEYCODE_
	Lines   []Line
	Line    int
}

// Line is one property line of a key block: one or more property names and one behaviour.
type Line struct {
	// Names are the property names in order: "label", "number", or a modifier combination ("base", "shift",
	// "shift+ralt"), each as written.
	Names    []string
	Behavior Behavior
	Line     int
}

// Behavior is what a property line does: a character (Char != 0), `none` (None), and a fallback or replacement
// key code label.
type Behavior struct {
	Char     uint16
	None     bool
	Fallback string
	Replace  string
}

var labelSet = func() map[string]bool {
	m := map[string]bool{}
	for _, l := range keyCodeLabels {
		m[l] = true
	}
	return m
}()

// KnownKeyCode reports whether label (without KEYCODE_) is a key code label of Android 15.
func KnownKeyCode(label string) bool { return labelSet[label] }

// KeyCodeLabels returns the key code labels of Android 15 in the order of their values.
func KeyCodeLabels() []string { return append([]string(nil), keyCodeLabels[:]...) }

var types = map[string]bool{"NUMERIC": true, "PREDICTIVE": true, "ALPHA": true, "FULL": true, "SPECIAL_FUNCTION": true, "OVERLAY": true}

// Modifiers are the modifier names of a property, with their meta-state bits (emulate.go).
var Modifiers = map[string]int32{
	"shift": MetaShiftOn, "lshift": MetaShiftLeftOn, "rshift": MetaShiftRightOn,
	"alt": MetaAltOn, "lalt": MetaAltLeftOn, "ralt": MetaAltRightOn,
	"ctrl": MetaCtrlOn, "lctrl": MetaCtrlLeftOn, "rctrl": MetaCtrlRightOn,
	"meta": MetaMetaOn, "lmeta": MetaMetaLeftOn, "rmeta": MetaMetaRightOn,
	"sym": MetaSymOn, "fn": MetaFunctionOn,
	"capslock": MetaCapsLockOn, "numlock": MetaNumLockOn, "scrolllock": MetaScrollLockOn,
}

// ParseModifier returns the meta state of a modifier property name ("base", "shift+ralt").
func ParseModifier(name string) (int32, error) {
	if name == "base" {
		return 0, nil
	}
	var m int32
	for _, part := range strings.Split(name, "+") {
		bit, ok := Modifiers[part]
		if !ok {
			return 0, fmt.Errorf("unknown modifier %q", part)
		}
		if m&bit != 0 {
			return 0, fmt.Errorf("modifier %q twice in %q", part, name)
		}
		m |= bit
	}
	return m, nil
}

// Read parses a .kcm file. A file the platform would refuse gives a nil File and an error entry (kind kcm.syntax)
// naming the line.
func Read(data []byte, name string) (*File, *loss.Report) {
	r := &loss.Report{}
	f, err := parse(string(data))
	if err != nil {
		r.Errorf("kcm.syntax", loss.Where{File: name, Line: err.line}, "%s", err.msg)
		return nil, r
	}
	return f, r
}

type parseError struct {
	line int
	msg  string
}

func (e *parseError) Error() string { return fmt.Sprintf("line %d: %s", e.line, e.msg) }

// The platform's tokenizer splits on these.
const (
	ws     = " \t\r"
	wsProp = " \t\r,:"
)

// lineScanner is the platform tokenizer over one line.
type lineScanner struct {
	s   string
	pos int
}

func (t *lineScanner) eol() bool { return t.pos >= len(t.s) }
func (t *lineScanner) skip(delims string) {
	for t.pos < len(t.s) && strings.IndexByte(delims, t.s[t.pos]) >= 0 {
		t.pos++
	}
}
func (t *lineScanner) token(delims string) string {
	start := t.pos
	for t.pos < len(t.s) && strings.IndexByte(delims, t.s[t.pos]) < 0 {
		t.pos++
	}
	return t.s[start:t.pos]
}
func (t *lineScanner) peek() byte {
	if t.eol() {
		return 0
	}
	return t.s[t.pos]
}
func (t *lineScanner) next() byte {
	if t.eol() {
		return 0
	}
	c := t.s[t.pos]
	t.pos++
	return c
}

func parse(src string) (*File, *parseError) {
	f := &File{}
	lines := strings.Split(src, "\n")
	var key *Key
	keySeen := map[string]bool{}
	mapSeen := map[[2]int]bool{}
	for i, text := range lines {
		ln := i + 1
		errf := func(format string, args ...any) *parseError {
			return &parseError{line: ln, msg: fmt.Sprintf(format, args...)}
		}
		if strings.IndexByte(text, 0) >= 0 {
			return nil, errf("a NUL byte")
		}
		t := &lineScanner{s: text}
		t.skip(ws)
		if t.eol() || t.peek() == '#' {
			continue
		}
		if key == nil {
			kw := t.token(ws)
			t.skip(ws)
			switch kw {
			case "type":
				if f.Type != "" {
					return nil, errf("a second type declaration")
				}
				tok := t.token(ws)
				if !types[tok] {
					return nil, errf("unknown keyboard type %q", tok)
				}
				f.Type = tok
			case "map":
				if t.token(ws) != "key" {
					return nil, errf("expected key after map")
				}
				t.skip(ws)
				m := Map{Line: ln}
				code := t.token(ws)
				if code == "usage" {
					m.Usage = true
					t.skip(ws)
					code = t.token(ws)
				}
				n, ok := parseInt(code)
				if !ok {
					return nil, errf("expected a number, got %q", code)
				}
				m.Code = n
				kind := 0
				if m.Usage {
					kind = 1
				}
				if mapSeen[[2]int{kind, n}] {
					return nil, errf("a second map line for %s", code)
				}
				mapSeen[[2]int{kind, n}] = true
				t.skip(ws)
				kc := t.token(ws)
				if !labelSet[kc] {
					return nil, errf("unknown key code label %q", kc)
				}
				m.KeyCode = kc
				f.Maps = append(f.Maps, m)
			case "key":
				kc := t.token(ws)
				if !labelSet[kc] {
					return nil, errf("unknown key code label %q", kc)
				}
				if keySeen[kc] {
					return nil, errf("a second block for key %s", kc)
				}
				keySeen[kc] = true
				t.skip(ws)
				if t.token(ws) != "{" {
					return nil, errf("expected { after key %s", kc)
				}
				key = &Key{KeyCode: kc, Line: ln}
			default:
				return nil, errf("expected type, map or key, got %q", kw)
			}
		} else {
			done, err := parseProperty(t, key, ln)
			if err != nil {
				return nil, err
			}
			if done {
				f.Keys = append(f.Keys, key)
				key = nil
			}
		}
		t.skip(ws)
		if !t.eol() && t.peek() != '#' {
			return nil, errf("expected the end of the line, got %q", t.s[t.pos:])
		}
	}
	if key != nil {
		return nil, &parseError{line: len(lines), msg: "the block of key " + key.KeyCode + " is not closed"}
	}
	if f.Type == "" {
		return nil, &parseError{line: 1, msg: "no type declaration"}
	}
	return f, nil
}

// parseInt reads a number as C's strtol with base 0 does: decimal, 0x hex or 0 octal, with an optional sign.
func parseInt(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	// Go also takes 0o, 0b and _ with base 0; C does not.
	u := strings.TrimLeft(s, "+-")
	if strings.Contains(s, "_") || len(u) > 1 && u[0] == '0' && strings.ContainsAny(u[1:2], "oObB") {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 0, 32)
	if err != nil {
		return 0, false
	}
	return int(n), true
}

func parseProperty(t *lineScanner, key *Key, ln int) (bool, *parseError) {
	errf := func(format string, args ...any) *parseError {
		return &parseError{line: ln, msg: fmt.Sprintf(format, args...)}
	}
	tok := t.token(wsProp)
	if tok == "}" {
		return true, nil
	}
	l := Line{Line: ln}
	for {
		switch tok {
		case "label", "number":
		default:
			if _, err := ParseModifier(tok); err != nil {
				return false, errf("expected a property name: %v", err)
			}
		}
		l.Names = append(l.Names, tok)
		t.skip(ws)
		if t.eol() {
			return false, errf("expected , or : after %s", tok)
		}
		c := t.next()
		if c == ':' {
			break
		}
		if c != ',' {
			return false, errf("expected , or : after %s", tok)
		}
		t.skip(ws)
		tok = t.token(wsProp)
	}
	t.skip(ws)
	b := &l.Behavior
	haveChar, haveFallback, haveReplace := false, false, false
	for {
		if t.peek() == '\'' {
			c, err := charLiteral(t)
			if err != "" || c == 0 {
				if err == "" {
					err = "the character U+0000"
				}
				return false, errf("invalid character literal: %s", err)
			}
			if haveChar {
				return false, errf("two characters or none")
			}
			if haveReplace {
				return false, errf("a character with replace")
			}
			b.Char, haveChar = c, true
		} else {
			w := t.token(ws)
			switch w {
			case "none":
				if haveChar {
					return false, errf("two characters or none")
				}
				if haveReplace {
					return false, errf("none with replace")
				}
				b.None, haveChar = true, true
			case "fallback", "replace":
				t.skip(ws)
				kc := t.token(ws)
				if !labelSet[kc] {
					return false, errf("unknown key code label %q after %s", kc, w)
				}
				if w == "replace" && haveChar {
					return false, errf("a character with replace")
				}
				if haveFallback || haveReplace {
					return false, errf("two fallback or replace key codes")
				}
				if w == "fallback" {
					b.Fallback, haveFallback = kc, true
				} else {
					b.Replace, haveReplace = kc, true
				}
			default:
				return false, errf("expected a behaviour after :, got %q", w)
			}
		}
		t.skip(ws)
		if t.eol() || t.peek() == '#' {
			break
		}
	}
	// The platform adds every name of the line; a second label, number or modifier state is an error.
	for _, n := range l.Names {
		for _, prev := range key.Lines {
			for _, pn := range prev.Names {
				if sameProperty(pn, n) {
					return false, errf("a second %s", n)
				}
			}
		}
	}
	for i, n := range l.Names {
		for _, m := range l.Names[:i] {
			if sameProperty(m, n) {
				return false, errf("a second %s", n)
			}
		}
	}
	key.Lines = append(key.Lines, l)
	return false, nil
}

func sameProperty(a, b string) bool {
	if a == "label" || a == "number" || b == "label" || b == "number" {
		return a == b
	}
	ma, _ := ParseModifier(a)
	mb, _ := ParseModifier(b)
	return ma == mb
}

func charLiteral(t *lineScanner) (uint16, string) {
	if t.next() != '\'' {
		return 0, "no opening quote"
	}
	var c uint16
	switch ch := t.next(); {
	case ch == '\\':
		switch e := t.next(); e {
		case 'n':
			c = '\n'
		case 't':
			c = '\t'
		case '\\':
			c = '\\'
		case '\'':
			c = '\''
		case '"':
			c = '"'
		case 'u':
			for i := 0; i < 4; i++ {
				h := t.next()
				var d uint16
				switch {
				case h >= '0' && h <= '9':
					d = uint16(h - '0')
				case h >= 'A' && h <= 'F':
					d = uint16(h-'A') + 10
				case h >= 'a' && h <= 'f':
					d = uint16(h-'a') + 10
				default:
					return 0, "\\u needs four hex digits"
				}
				c = c<<4 | d
			}
		default:
			return 0, "unknown escape"
		}
	case ch >= 32 && ch <= 126 && ch != '\'':
		c = uint16(ch)
	default:
		return 0, "only printable ASCII or an escape inside quotes"
	}
	if t.next() != '\'' {
		return 0, "no closing quote"
	}
	if !t.eol() && strings.IndexByte(ws, t.peek()) < 0 {
		return 0, "text right after the closing quote"
	}
	return c, ""
}

// Write writes f in the form this package reads: one property line per behaviour as given, characters other than
// printable ASCII as \uXXXX (the platform refuses UTF-8 inside quotes).
func Write(f *File) []byte {
	var b strings.Builder
	typ := f.Type
	if typ == "" {
		typ = "OVERLAY"
	}
	b.WriteString("type " + typ + "\n")
	if len(f.Maps) > 0 {
		b.WriteString("\n")
	}
	for _, m := range f.Maps {
		if m.Usage {
			fmt.Fprintf(&b, "map key usage 0x%04x %s\n", m.Code, m.KeyCode)
		} else {
			fmt.Fprintf(&b, "map key %d %s\n", m.Code, m.KeyCode)
		}
	}
	for _, k := range f.Keys {
		fmt.Fprintf(&b, "\nkey %s {\n", k.KeyCode)
		for _, l := range k.Lines {
			names := strings.Join(l.Names, ", ") + ":"
			fmt.Fprintf(&b, "    %-36s%s\n", names, behaviorText(l.Behavior))
		}
		b.WriteString("}\n")
	}
	return []byte(b.String())
}

func behaviorText(b Behavior) string {
	var parts []string
	switch {
	case b.Char != 0:
		parts = append(parts, CharLiteral(b.Char))
	case b.None:
		parts = append(parts, "none")
	}
	if b.Fallback != "" {
		parts = append(parts, "fallback "+b.Fallback)
	}
	if b.Replace != "" {
		parts = append(parts, "replace "+b.Replace)
	}
	if len(parts) == 0 {
		return "none" // a behaviour without anything is not writable; none is what it means
	}
	return strings.Join(parts, " ")
}

// CharLiteral is the .kcm literal of c: printable ASCII as itself (with \' and \\ escaped), \n and \t, everything
// else as \uXXXX.
func CharLiteral(c uint16) string {
	switch {
	case c == '\'':
		return `'\''`
	case c == '\\':
		return `'\\'`
	case c == '\n':
		return `'\n'`
	case c == '\t':
		return `'\t'`
	case c >= 32 && c <= 126:
		return "'" + string(rune(c)) + "'"
	}
	return fmt.Sprintf(`'\u%04x'`, c)
}

// SortedMaps returns f's map lines ordered as Write's caller should give them: scan codes, then usages, each by
// code.
func SortedMaps(ms []Map) []Map {
	out := append([]Map(nil), ms...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Usage != out[j].Usage {
			return !out[i].Usage
		}
		return out[i].Code < out[j].Code
	})
	return out
}
