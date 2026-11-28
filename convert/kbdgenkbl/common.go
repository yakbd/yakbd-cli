// Package kbdgenkbl converts between kbdgen bundles (format/kbdgen) and the model, by the kbl specification's
// coverage/kbdgen.md (kbdgen 3.0.0-beta.5 at commit 7a93e95). A bundle may hold several layouts; one layout is
// one model.Layout: FromBundle imports one of them, ToBundle writes a bundle holding exactly one. docs/kbdgen.md.
package kbdgenkbl

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/policy"
)

// iso is kbdgen's ISO order of the hardware keys (E00-E12, D01-D12, C01-C12, B00-B10) as positions: a hardware
// layer's whitespace-separated texts are bound in this order (coverage/kbdgen.md §3.1).
var iso = []string{
	"Backquote", "Digit1", "Digit2", "Digit3", "Digit4", "Digit5", "Digit6", "Digit7", "Digit8", "Digit9", "Digit0",
	"Minus", "Equal",
	"KeyQ", "KeyW", "KeyE", "KeyR", "KeyT", "KeyY", "KeyU", "KeyI", "KeyO", "KeyP", "BracketLeft", "BracketRight",
	"KeyA", "KeyS", "KeyD", "KeyF", "KeyG", "KeyH", "KeyJ", "KeyK", "KeyL", "Semicolon", "Quote", "Backslash",
	"IntlBackslash", "KeyZ", "KeyX", "KeyC", "KeyV", "KeyB", "KeyN", "KeyM", "Comma", "Period", "Slash",
}

// hwLayers are kbdgen's hardware layer names and their modifier sets (coverage/kbdgen.md §3.1), in the order a
// writer uses; which section has which: hwSections.
var hwLayers = []struct {
	name string
	mods []string
}{
	{"default", []string{}}, {"shift", []string{"shift"}}, {"caps", []string{"caps"}},
	{"caps+shift", []string{"caps", "shift"}}, {"alt", []string{"altR"}}, {"alt+shift", []string{"altR", "shift"}},
	{"alt+caps", []string{"altR", "caps"}}, {"ctrl", []string{"ctrl"}},
}

// hwSections names the hardware sections and the layer names each has (kbdgen's layer enums); macOS also has the
// Command layers, which have no home (kbdgen.layerUnmapped).
var hwSections = []struct {
	name   string
	layers []string
}{
	{"windows", []string{"default", "shift", "caps", "caps+shift", "alt", "alt+shift", "alt+caps", "ctrl"}},
	{"macOS", []string{"default", "shift", "caps", "caps+shift", "alt", "alt+shift", "alt+caps", "ctrl"}},
	{"chromeOS", []string{"default", "shift", "caps", "caps+shift", "alt", "alt+shift", "ctrl"}},
}

var macCommandLayers = map[string]bool{"cmd": true, "cmd+shift": true, "cmd+alt": true, "cmd+alt+shift": true}

// touchLayers maps kbdgen's touch layer names to layer ids, in the order they are written.
var touchLayers = []struct{ kbdgen, id string }{
	{"default", "base"}, {"shift", "shift"}, {"caps", "caps"}, {"symbols-1", "symbols1"}, {"symbols-2", "symbols2"},
	{"alt", "alt"}, {"alt+shift", "altShift"},
}

// touchDevices are the device blocks of the touch sections (coverage/kbdgen.md §3.2).
var touchDevices = map[string][]struct {
	name     string
	class    string
	minWidth int
}{
	"iOS":     {{"primary", "phone", 0}, {"iPad-9in", "tablet", 100}, {"iPad-12in", "tablet", 150}},
	"android": {{"primary", "phone", 0}, {"tablet-600", "tablet", 95}},
}

var escapeRE = regexp.MustCompile(`\\u\{([0-9A-Fa-f]{1,6})\}`)

// decode decodes kbdgen's \u{h…} escapes (one code point each); an escape of no Unicode scalar value stays as it is.
func decode(s string) string {
	if !strings.Contains(s, `\u{`) {
		return s
	}
	return escapeRE.ReplaceAllStringFunc(s, func(m string) string {
		v, _ := strconv.ParseUint(m[3:len(m)-1], 16, 32)
		if !utf8.ValidRune(rune(v)) {
			return m
		}
		return string(rune(v))
	})
}

// encode writes a text as a kbdgen key text: characters a row string cannot hold (white space, control and format
// characters, a backslash that starts an escape) as \u{…} escapes.
func encode(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case r <= ' ' || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0xa0 || r == 0x2028 || r == 0x2029 ||
			r == 0x85 || r == 0x1680 || (r >= 0x2000 && r <= 0x200a) || r == 0x202f || r == 0x205f || r == 0x3000 ||
			r == 0xfeff:
			fmt.Fprintf(&b, `\u{%X}`, r)
		case r == '\\' && i+1 < len(rs) && (rs[i+1] == 'u' || rs[i+1] == 's') && i+2 < len(rs) && rs[i+2] == '{':
			b.WriteString(`\u{5C}`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// hexID is the id part of a text: "u" + the code points in hex, joined by "_" ("u00e1", "u006b_u0072").
func hexID(s string) string {
	var parts []string
	for _, r := range s {
		parts = append(parts, fmt.Sprintf("u%04x", r))
	}
	return strings.Join(parts, "_")
}

func severityOf(kind string) loss.Severity {
	switch policy.Default(kind) {
	case "fatal", "error":
		return loss.Error
	case "accept":
		return loss.Accepted
	}
	return loss.Warning
}

// lost appends a Loss entry of kind with the kind's default severity.
func lost(r *loss.Report, kind string, w loss.Where, detail map[string]any, format string, args ...any) {
	sev := severityOf(kind)
	if kind == "kbdgen.malformed" {
		sev = loss.Error
	}
	r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: w, Message: fmt.Sprintf(format, args...),
		Detail: detail})
}

func fmtWidth(w float64) string { return strconv.FormatFloat(w, 'f', -1, 64) }
