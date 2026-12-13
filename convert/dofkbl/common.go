// Package dofkbl converts between `.dof` files (format/dof) and the model by kbl-spec coverage/dof.md and
// targets/dof.md. Its helpers for ids, fingers, the implied shift layer and transform text are shared with
// convert/aklkbl, whose format follows the same rules there.
package dofkbl

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// Fingers are the finger values of positions.<p>.finger in digit order (SPEC §6.1): 0 = LP … 9 = RP.
var Fingers = []string{"LP", "LR", "LM", "LI", "LT", "RT", "RI", "RM", "RR", "RP"}

// FingerOf reads a finger as .dof and akl.gg write it: LP … RP in either case, or a digit 0 to 9.
func FingerOf(s string) (string, bool) {
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		return Fingers[s[0]-'0'], true
	}
	u := strings.ToUpper(s)
	for _, f := range Fingers {
		if u == f {
			return f, true
		}
	}
	return "", false
}

// Slug is the metadata.id of an imported layout: und-x- and the name in lower case, each run of characters other
// than a-z and 0-9 one "-", subtags cut to 8 characters; und-x-<fallback> when nothing is left (coverage/dof.md §2).
func Slug(name, fallback string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
		if len(p) > 8 {
			p = p[:8]
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "und-x-" + fallback
	}
	return "und-x-" + strings.Join(parts, "-")
}

// usPairs are the US QWERTY shift pairs of the implied shift layer (coverage/dof.md §5).
var usPairs = map[string]string{"`": "~", "1": "!", "2": "@", "3": "#", "4": "$", "5": "%", "6": "^", "7": "&", "8": "*",
	"9": "(", "0": ")", "-": "_", "=": "+", "[": "{", "]": "}", "\\": "|", ";": ":", "'": "\"", ",": "<", ".": ">", "/": "?"}

// ImpliedShift returns the binding of the implied shift layer for a binding of main: a character with a
// one-character upper case gets it, the US QWERTY pairs their shifted character, every other binding stays.
func ImpliedShift(b *model.Binding) *model.Binding {
	if b == nil || b.Kind != model.BindText || utf8.RuneCountInString(b.Text) != 1 {
		return b
	}
	if s, ok := usPairs[b.Text]; ok {
		return model.TextBinding(s)
	}
	if u := strings.ToUpper(b.Text); utf8.RuneCountInString(u) == 1 {
		return model.TextBinding(u)
	}
	return b
}

// Escape writes text for a transform's from or to: A-Z, a-z and 0-9 as they are, every other character as \u{hex}.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "\\u{%x}", r)
		}
	}
	return b.String()
}

var escapeRE = regexp.MustCompile(`^(?:[A-Za-z0-9]|\\u\{[0-9A-Fa-f]{1,6}\})*`)

// Unescape reads the start of a transform text written as Escape writes it (letters, digits and \u{hex} escapes):
// the text it stands for and the number of bytes read.
func Unescape(s string) (string, int) {
	m := escapeRE.FindString(s)
	var b strings.Builder
	for i := 0; i < len(m); {
		if m[i] == '\\' {
			j := strings.IndexByte(m[i:], '}')
			var r rune
			fmt.Sscanf(m[i+3:i+j], "%x", &r)
			if !utf8.ValidRune(r) {
				return b.String(), i
			}
			b.WriteRune(r)
			i += j + 1
			continue
		}
		b.WriteByte(m[i])
		i++
	}
	return b.String(), len(m)
}

// MarkerOK reports whether a magic label can be a marker of the magic group: a MarkerId (SPEC §2.5) that a
// transform can name (\m{…}: no braces or backslash, not ".") and not "repeat".
func MarkerOK(label string) bool {
	if label == "" || label == "." || label == "repeat" || utf8.RuneCountInString(label) > 64 {
		return false
	}
	return !strings.ContainsAny(label, "{}\\,") && len(strings.Fields(label)) == 1 && strings.TrimSpace(label) == label
}

// SeverityOf is the default severity of a kind (fatal and error kinds are errors).
func SeverityOf(kind string) loss.Severity {
	switch policy.Default(kind) {
	case "fatal", "error":
		return loss.Error
	case "accept":
		return loss.Accepted
	}
	return loss.Warning
}

// Lost appends a loss entry of kind with its default severity.
func Lost(r *loss.Report, kind string, w loss.Where, detail map[string]any, format string, args ...any) {
	r.Append(loss.Entry{Class: loss.Loss, Severity: SeverityOf(kind), Code: kind, Where: w, Message: fmt.Sprintf(format, args...),
		Detail: detail})
}

// MetadataDropped reports the metadata a format has no member for (general.metadataDropped): every member of
// metadata other than name, provenance and those in keep (id always: neither format has an id), and authors' email and url.
func MetadataDropped(r *loss.Report, m model.Metadata, format string, keep ...string) {
	has := func(k string) bool {
		for _, x := range keep {
			if x == k {
				return true
			}
		}
		return false
	}
	md := []string{"id"}
	add := func(name string, set bool) {
		if set && !has(name) {
			md = append(md, name)
		}
	}
	add("locales", len(m.Locales) > 0)
	add("localizedNames", len(m.LocalizedNames) > 0)
	add("description", m.Description != "")
	add("authors", len(m.Authors) > 0)
	if has("authors") {
		for _, a := range m.Authors {
			if a.Email != "" || a.URL != "" {
				md = append(md, "authors[].email/url")
				break
			}
		}
	}
	add("attribution", m.Attribution != "")
	add("layoutPattern", m.LayoutPattern != "")
	add("indicator", m.Indicator != "")
	add("version", m.Version != "")
	add("license", m.License != "")
	add("copyright", m.Copyright != "")
	add("organization", m.Organization != "")
	add("draft", m.Draft != "")
	add("year", m.Year != nil)
	add("url", m.URL != "")
	if len(md) > 0 {
		Lost(r, "general.metadataDropped", loss.Where{Path: "/metadata"}, map[string]any{"members": md},
			"metadata a %s file has no member for: %s", format, strings.Join(md, ", "))
	}
}

// OutKind is what a binding types, as the .dof and akl.gg writers see it.
type OutKind int

const (
	OutNone   OutKind = iota // nothing
	OutText                  // text (Out's string)
	OutMarker                // exactly one marker (Out's string: its id)
	OutDead                  // a dead key
	OutOther                 // variables, several markers or markers with text, CodeUnits
)

// OutputOf returns what binding b of layout l types: a key binding by the key's output.
func OutputOf(l *model.Layout, b *model.Binding) (OutKind, string) {
	if b == nil {
		return OutNone, ""
	}
	marked := func(m model.MarkedText) (OutKind, string) {
		if s, ok := m.PlainText(); ok {
			if s == "" {
				return OutNone, ""
			}
			return OutText, s
		}
		if len(m.Items) == 1 && m.Items[0].Marker != "" {
			return OutMarker, m.Items[0].Marker
		}
		return OutOther, ""
	}
	switch b.Kind {
	case model.BindText:
		if b.Text == "" {
			return OutNone, ""
		}
		return OutText, b.Text
	case model.BindOutput:
		return marked(b.Output)
	case model.BindDeadKey:
		return OutDead, b.DeadKey
	case model.BindUnits:
		return OutOther, ""
	case model.BindKey:
		k := l.Keys[b.Key]
		if k == nil {
			k, _ = model.ImpliedKey(b.Key)
		}
		switch {
		case k == nil:
			return OutNone, ""
		case k.DeadKey != "":
			return OutDead, k.DeadKey
		case k.Output != nil:
			return marked(*k.Output)
		}
	}
	return OutNone, ""
}
