// Package keydkbl converts between keyd configuration files (.conf, and keyd's layout snippets) and the model
// (kbl-spec coverage/keyd.md): FromKeyd reads the layout section, its Shift, AltGr and Caps Lock sections and the
// dead keys the keyd target writes (target/keyd/build); everything else is reported by kind and kept nowhere.
// ToKeyd writes the keyd target's .conf and compose lines.
package keydkbl

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/keyd/build"
	"github.com/yakbd/yakbd-cli/target/keyd/keyname"
)

// line is one entry of a section: key = value, with its line number.
type line struct {
	key, value string
	n          int
}

type section struct {
	name, typ string // [name:typ]
	members   []string
	entries   []line
	bare      []line // lines without "=" ([ids] lines)
	n         int
	used      bool
}

// file is a parsed keyd configuration.
type file struct {
	sections []*section
	byName   map[string]*section
}

type importer struct {
	r    *loss.Report
	name string
	f    *file
}

func (im *importer) lost(kind string, n int, format string, args ...any) *loss.Entry {
	sev := loss.Warning
	switch policy.Default(kind) {
	case "error", "fatal":
		sev = loss.Error
	case "accept":
		sev = loss.Accepted
	}
	where := loss.Where{File: im.name}
	if n > 0 {
		where.Line = n
	}
	im.r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: where, Message: fmt.Sprintf(format, args...)})
	return &im.r.Entries[len(im.r.Entries)-1]
}

// parse reads the lines of a keyd file (coverage/keyd.md §1): sections, entries split at their first "=" after the
// first character, include lines, comments and blank lines.
func (im *importer) parse(data []byte) *file {
	f := &file{byName: map[string]*section{}}
	var cur *section
	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		s := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		switch {
		case s == "" || strings.HasPrefix(s, "#"):
			continue
		case strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"):
			name := strings.TrimSpace(s[1 : len(s)-1])
			sec := &section{n: n}
			sec.name, sec.typ, _ = strings.Cut(name, ":")
			sec.members = strings.Split(sec.name, "+")
			if f.byName[name] != nil {
				// keyd adds the entries of a repeated section to the first one
				cur = f.byName[name]
				continue
			}
			f.byName[name] = sec
			f.sections = append(f.sections, sec)
			cur = sec
			continue
		case strings.HasPrefix(s, "include ") || s == "include":
			im.lost("keyd.includeDropped", n, "%s: the file it names is not read; convert that file itself", s)
			continue
		}
		eq := strings.IndexByte(s[1:], '=')
		if eq < 0 && cur != nil && cur.name == "ids" && cur.typ == "" {
			cur.bare = append(cur.bare, line{key: s, n: n})
			continue
		}
		if eq < 0 || cur == nil {
			im.lost("keyd.entryDropped", n, "%q is not an entry of a section", s)
			continue
		}
		eq++
		cur.entries = append(cur.entries, line{key: strings.TrimSpace(s[:eq]), value: strings.TrimSpace(s[eq+1:]), n: n})
	}
	return f
}

// composite returns the section whose layers are exactly names (in any order), nil for none.
func (f *file) composite(names ...string) *section {
	for _, s := range f.sections {
		if len(s.members) != len(names) || s.typ != "" {
			continue
		}
		ok := true
		for _, n := range names {
			found := false
			for _, m := range s.members {
				found = found || m == n
			}
			ok = ok && found
		}
		if ok {
			return s
		}
	}
	return nil
}

// plain returns the plain layer section called name ([name] or [name:<modifiers>]), nil for none.
func (f *file) plain(name, typ string) *section {
	key := name
	if typ != "" {
		key += ":" + typ
	}
	s := f.byName[key]
	if s == nil || len(s.members) != 1 {
		return nil
	}
	return s
}

// The 47 character keys of the US layout and Space with their US characters and Shift characters (coverage/keyd.md
// §3, the keys keyd sends for ASCII characters).
var usKeys = []struct{ pos, base, shift string }{
	{"Backquote", "`", "~"}, {"Digit1", "1", "!"}, {"Digit2", "2", "@"}, {"Digit3", "3", "#"}, {"Digit4", "4", "$"},
	{"Digit5", "5", "%"}, {"Digit6", "6", "^"}, {"Digit7", "7", "&"}, {"Digit8", "8", "*"}, {"Digit9", "9", "("},
	{"Digit0", "0", ")"}, {"Minus", "-", "_"}, {"Equal", "=", "+"},
	{"KeyQ", "q", "Q"}, {"KeyW", "w", "W"}, {"KeyE", "e", "E"}, {"KeyR", "r", "R"}, {"KeyT", "t", "T"},
	{"KeyY", "y", "Y"}, {"KeyU", "u", "U"}, {"KeyI", "i", "I"}, {"KeyO", "o", "O"}, {"KeyP", "p", "P"},
	{"BracketLeft", "[", "{"}, {"BracketRight", "]", "}"}, {"Backslash", "\\", "|"},
	{"KeyA", "a", "A"}, {"KeyS", "s", "S"}, {"KeyD", "d", "D"}, {"KeyF", "f", "F"}, {"KeyG", "g", "G"},
	{"KeyH", "h", "H"}, {"KeyJ", "j", "J"}, {"KeyK", "k", "K"}, {"KeyL", "l", "L"}, {"Semicolon", ";", ":"},
	{"Quote", "'", "\""}, {"KeyZ", "z", "Z"}, {"KeyX", "x", "X"}, {"KeyC", "c", "C"}, {"KeyV", "v", "V"},
	{"KeyB", "b", "B"}, {"KeyN", "n", "N"}, {"KeyM", "m", "M"}, {"Comma", ",", "<"}, {"Period", ".", ">"},
	{"Slash", "/", "?"}, {"Space", " ", " "},
}

// usShift is the character the US layout types with Shift on the key keyd sends for ASCII character c: c itself
// when c needs Shift.
var usShift = func() map[string]string {
	m := map[string]string{}
	for _, k := range usKeys {
		m[k.base] = k.shift
		m[k.shift] = k.shift
	}
	return m
}()

var keyValues = map[string]string{"space": " ", "tab": "\t", "enter": "\r", "backspace": "\b", "esc": "\x1b", "delete": "\x7f"}

var (
	idRE   = regexp.MustCompile(`^(\*|(-|k:)?[0-9a-f]{4}:[0-9a-f]{4}(:[0-9a-f]{8})?)$`)
	nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,14}$`)
	callRE = regexp.MustCompile(`^([a-z]+)\((.*)\)$`)
)

// value is what an entry's value binds (coverage/keyd.md §3): text ("" for noop), a dead key's section, or ok false
// for a value that is dropped. An empty value is unbound (set false).
type value struct {
	text string
	dead string // the section of oneshot()
	set  bool
}

func (im *importer) value(v string, n int, k string) (value, bool) {
	if v == "" {
		return value{}, true
	}
	if v == "noop" {
		return value{set: true}, true
	}
	if t, ok := keyValues[v]; ok {
		return value{text: t, set: true}, true
	}
	if utf8.RuneCountInString(v) == 1 && printable(v) {
		return value{text: v, set: true}, true
	}
	if m := callRE.FindStringSubmatch(v); m != nil {
		switch m[1] {
		case "oneshot":
			d := strings.TrimSpace(m[2])
			if im.f.plain(d, "") != nil {
				return value{dead: d, set: true}, true
			}
		case "macro":
			var text strings.Builder
			ok := true
			for _, tok := range strings.Fields(m[2]) {
				if t, kv := keyValues[tok]; kv {
					text.WriteString(t)
				} else if utf8.RuneCountInString(tok) == 1 && printable(tok) {
					text.WriteString(tok)
				} else {
					ok = false
				}
			}
			if ok && text.Len() > 0 {
				return value{text: text.String(), set: true}, true
			}
		}
	}
	im.lost("keyd.entryDropped", n, "%s = %s: the value is not a character, noop, a key of targets/keyd.md §4, a macro() of those or a dead key's oneshot(); the key gets no binding there", k, v)
	return value{}, false
}

// FromKeyd reads a keyd configuration file or layout snippet into a 0.13 layout that adds targets.keyd only
// (coverage/keyd.md, kbl D338). The layout is nil only for a malformed input (keyd.malformed).
func FromKeyd(data []byte, name string) (*model.Layout, *loss.Report) {
	im := &importer{r: &loss.Report{}, name: name}
	data = []byte(strings.TrimPrefix(string(data), "\uFEFF"))
	if !utf8.Valid(data) {
		im.lost("keyd.malformed", 0, "the input is not UTF-8 text")
		policy.Resolve(im.r, nil, "keyd", nil)
		return nil, im.r
	}
	im.f = im.parse(data)
	f := im.f
	// the layout section: the one [global] default_layout names, else the first
	var layout *section
	want := ""
	if g := f.plain("global", ""); g != nil {
		g.used = true
		var other []string
		for _, e := range g.entries {
			if e.key == "default_layout" {
				want = e.value
			} else {
				other = append(other, e.key)
			}
		}
		if len(other) > 0 {
			im.lost("keyd.sectionDropped", g.n, "[global]: %s not kept; only default_layout is read", strings.Join(other, ", "))
		}
	}
	for _, s := range f.sections {
		if s.typ == "layout" && (layout == nil && want == "" || s.name == want) {
			layout = s
		}
	}
	if layout == nil {
		for _, s := range f.sections {
			if s.typ == "layout" {
				layout = s
				break
			}
		}
	}
	if layout == nil {
		im.lost("keyd.malformed", 0, "the input has no layout section [<name>:layout]")
		policy.Resolve(im.r, nil, "keyd", nil)
		return nil, im.r
	}
	layout.used = true
	n := layout.name
	kt := &model.KeydTarget{}
	l := &model.Layout{Kbl: model.FormatVersion, Positions: map[string]*model.Position{},
		Metadata: model.Metadata{ID: "und", Name: n, Provenance: &model.Provenance{Format: "keyd", Source: name}},
		Targets:  &model.Targets{Keyd: kt}}
	if nameRE.MatchString(n) && build.Name(n) == n {
		kt.Name = n
	} else {
		im.lost("keyd.memberDropped", layout.n, "the layout name %q is no targets.keyd.name (1 to 15 of a-z, 0-9 and _, not a keyd layer name); it stays in metadata.name", n)
	}
	if ids := f.plain("ids", ""); ids != nil {
		ids.used = true
		seen := map[string]bool{}
		for _, e := range ids.entries {
			im.lost("keyd.memberDropped", e.n, "[ids] line %q is not a device id", e.key+" = "+e.value)
		}
		for _, id := range ids.bare {
			if idRE.MatchString(id.key) && !seen[id.key] && len(kt.IDs) < 64 {
				seen[id.key] = true
				kt.IDs = append(kt.IDs, id.key)
			} else {
				im.lost("keyd.memberDropped", id.n, "[ids] line %q is not an item of targets.keyd.ids (*, a device id vendor:product[:extra] in lower-case hex, alone or after - or k:)", id.key)
			}
		}
	}
	for _, s := range f.sections {
		if s.typ == "layout" && s != layout {
			s.used = true
			im.lost("keyd.sectionDropped", s.n, "the layout section [%s:layout] is not read: the file's layout is %s", s.name, n)
		}
	}
	// the layers the fixed entries reach
	var shiftS, altgrS, capsS *section
	var rest []line
	for _, e := range layout.entries {
		m := callRE.FindStringSubmatch(e.value)
		switch {
		case m != nil && m[1] == "layer" && (e.key == "shift" || e.key == "leftshift" || e.key == "rightshift") && f.plain(m[2], "S") != nil:
			shiftS = f.plain(m[2], "S")
		case m != nil && m[1] == "layer" && (e.key == "altgr" || e.key == "rightalt") && f.plain(m[2], "G") != nil:
			altgrS = f.plain(m[2], "G")
		case m != nil && m[1] == "toggle" && e.key == "capslock" && f.plain(m[2], "") != nil:
			capsS = f.plain(m[2], "")
		default:
			rest = append(rest, e)
		}
	}
	// layers: base, shift, altgr, altgrShift, caps, capsShift, capsAltgr, capsAltgrShift
	type lay struct {
		id   string
		mods model.ModifierSet
		sec  *section
		b    map[string]*model.Binding
	}
	layers := []*lay{{id: "base", mods: model.ModifierSet{}, sec: layout}}
	add := func(id string, mods model.ModifierSet, s *section) {
		if s != nil {
			s.used = true
			layers = append(layers, &lay{id: id, mods: mods, sec: s})
		}
	}
	if shiftS != nil {
		add("shift", model.ModifierSet{"shift"}, shiftS)
	} else {
		// no Shift section: Shift is keyd's own modifier, and the key types the US Shift character (§3)
		layers = append(layers, &lay{id: "shift", mods: model.ModifierSet{"shift"}, sec: &section{}})
	}
	add("altgr", model.ModifierSet{"altR"}, altgrS)
	if shiftS != nil && altgrS != nil {
		add("altgrShift", model.ModifierSet{"shift", "altR"}, f.composite(altgrS.name, shiftS.name))
	}
	if capsS != nil {
		kt.CapsLock = "layer"
		add("caps", model.ModifierSet{"caps"}, capsS)
		if shiftS != nil {
			add("capsShift", model.ModifierSet{"caps", "shift"}, f.composite(capsS.name, shiftS.name))
		}
		if altgrS != nil {
			add("capsAltgr", model.ModifierSet{"caps", "altR"}, f.composite(capsS.name, altgrS.name))
			if shiftS != nil {
				add("capsAltgrShift", model.ModifierSet{"caps", "shift", "altR"}, f.composite(capsS.name, altgrS.name, shiftS.name))
			}
		}
	} else {
		kt.CapsLock = "host"
	}
	// the bindings of each layer, and the dead-key sections their values reach
	deadSecs := map[string]bool{}
	var deadOrder []string
	reach := func(d string) {
		if !deadSecs[d] {
			deadSecs[d] = true
			deadOrder = append(deadOrder, d)
		}
	}
	vals := make([]map[string]value, len(layers))
	for i, ly := range layers {
		vals[i] = map[string]value{}
		entries := ly.sec.entries
		if i == 0 {
			entries = rest
		}
		for _, e := range entries {
			row, ok := keyname.ForName(e.key)
			if !ok {
				im.lost("keyd.entryDropped", e.n, "%s = %s: keyd's table gives the key name %s no position", e.key, e.value, e.key)
				continue
			}
			if _, done := vals[i][row.Position]; done {
				continue
			}
			v, ok := im.value(e.value, e.n, e.key)
			if !ok {
				continue
			}
			vals[i][row.Position] = v
			if v.dead != "" {
				reach(v.dead)
			}
		}
	}
	// what keyd types where a section leaves a key out (coverage/keyd.md §3)
	for _, k := range usKeys {
		if w, ok := vals[0][k.pos]; !ok || !w.set {
			vals[0][k.pos] = value{text: k.base, set: true}
		}
	}
	idx := map[string]int{}
	for i, ly := range layers {
		idx[ly.id] = i
	}
	if i, ok := idx["shift"]; ok {
		for p, v := range vals[0] {
			if w, has := vals[i][p]; (has && w.set) || !v.set || v.dead != "" {
				continue
			}
			if c, ok := usShift[v.text]; ok {
				vals[i][p] = value{text: c, set: true}
			}
		}
	}
	if i, ok := idx["altgrShift"]; ok {
		g := vals[idx["altgr"]]
		for p, v := range g {
			if w, has := vals[i][p]; (has && w.set) || !v.set || v.dead != "" || utf8.RuneCountInString(v.text) != 1 || v.text[0] >= 0x80 {
				continue
			}
			if _, inS := sectionHas(layers[idx["shift"]].sec, p); !inS {
				if c, ok := usShift[v.text]; ok {
					vals[i][p] = value{text: c, set: true}
				}
			}
		}
	}
	// dead keys: the sections oneshot() reaches, chained ones too
	ids := func(sec string) string {
		if strings.HasPrefix(sec, n+"_") && len(sec) > len(n)+1 {
			return sec[len(n)+1:]
		}
		return sec
	}
	for i := 0; i < len(deadOrder); i++ {
		d := deadOrder[i]
		secs := []*section{f.plain(d, "")}
		if shiftS != nil {
			secs = append(secs, f.composite(d, shiftS.name))
		}
		if altgrS != nil {
			secs = append(secs, f.composite(d, altgrS.name))
			if shiftS != nil {
				secs = append(secs, f.composite(d, altgrS.name, shiftS.name))
			}
		}
		var entries []line
		for _, s := range secs {
			if s != nil {
				entries = append(entries, s.entries...)
			}
		}
		for _, e := range entries {
			if m := callRE.FindStringSubmatch(e.value); m != nil && m[1] == "oneshot" && f.plain(strings.TrimSpace(m[2]), "") != nil {
				reach(strings.TrimSpace(m[2]))
			}
		}
	}
	// deadKeys in the order of their sections (coverage/keyd.md §4)
	sort.SliceStable(deadOrder, func(i, j int) bool { return f.plain(deadOrder[i], "").n < f.plain(deadOrder[j], "").n })
	bind := func(v value) *model.Binding {
		if v.dead != "" {
			return &model.Binding{Kind: model.BindDeadKey, DeadKey: ids(v.dead)}
		}
		if v.text == "" {
			return &model.Binding{Kind: model.BindOutput, Output: model.NewText("")}
		}
		return model.TextBinding(v.text)
	}
	l.Hardware = &model.Hardware{}
	for i, ly := range layers {
		hl := &model.HardwareLayer{ID: ly.id, Modifiers: []model.ModifierSet{ly.mods}, Bindings: map[string]*model.Binding{}}
		for p, v := range vals[i] {
			if v.set {
				hl.Bindings[p] = bind(v)
				l.Positions[p] = &model.Position{}
			}
		}
		l.Hardware.Layers = append(l.Hardware.Layers, hl)
	}
	// the entries of each dead key: D, then its composites with the Shift, AltGr and both sections
	l.DeadKeys = map[string]*model.DeadKey{}
	for _, d := range deadOrder {
		ds := f.plain(d, "")
		ds.used = true
		dk := &model.DeadKey{NoMatch: "emitText", Entries: []model.DeadKeyEntry{}}
		var own string
		for p, v := range vals[0] {
			if v.dead == d {
				own = p
			}
		}
		parts := []struct {
			sec   *section
			layer string
		}{{ds, "base"}}
		if shiftS != nil {
			parts = append(parts, struct {
				sec   *section
				layer string
			}{f.composite(d, shiftS.name), "shift"})
		}
		if altgrS != nil {
			parts = append(parts, struct {
				sec   *section
				layer string
			}{f.composite(d, altgrS.name), "altgr"})
			if shiftS != nil {
				parts = append(parts, struct {
					sec   *section
					layer string
				}{f.composite(d, altgrS.name, shiftS.name), "altgrShift"})
			}
		}
		seenBase := map[string]bool{}
		for _, part := range parts {
			if part.sec == nil {
				continue
			}
			part.sec.used = true
			li, ok := idx[part.layer]
			for _, e := range part.sec.entries {
				row, rok := keyname.ForName(e.key)
				if !rok {
					im.lost("keyd.entryDropped", e.n, "%s = %s: keyd's table gives the key name %s no position", e.key, e.value, e.key)
					continue
				}
				if !ok {
					continue
				}
				base, bok := vals[li][row.Position]
				if !bok || !base.set || base.dead == "" && base.text == "" {
					continue
				}
				res, vok := im.value(e.value, e.n, e.key)
				if !vok || !res.set {
					continue
				}
				var bv model.Value
				key := ""
				if base.dead != "" {
					bv = model.Value{Kind: model.ValueDeadKey, DeadKey: ids(base.dead)}
					key = "\x00" + base.dead
				} else {
					bv = model.Value{Text: base.text}
					key = base.text
				}
				if seenBase[key] {
					continue
				}
				if res.dead == "" && base.dead == "" && res.text == base.text {
					continue // the build's fallback: the key's own output
				}
				var rv model.Value
				if res.dead != "" {
					rv = model.Value{Kind: model.ValueDeadKey, DeadKey: ids(res.dead)}
				} else {
					rv = model.Value{Text: res.text}
				}
				seenBase[key] = true
				dk.Entries = append(dk.Entries, model.DeadKeyEntry{Base: bv, Result: rv})
			}
		}
		// spacing: D's entry for space when it is one character, else its entry for its own key
		for _, e := range ds.entries {
			if e.key == "space" {
				if v, ok := im.valueQuiet(e.value); ok && v.dead == "" && utf8.RuneCountInString(v.text) == 1 {
					dk.Spacing = model.TextOrUnits{Text: v.text}
				}
			}
		}
		if dk.Spacing.Text == "" && own != "" {
			if row, ok := keyname.ForPosition(own); ok {
				for _, e := range ds.entries {
					if r2, ok := keyname.ForName(e.key); ok && r2.Position == row.Position {
						if v, ok := im.valueQuiet(e.value); ok && v.dead == "" {
							dk.Spacing = model.TextOrUnits{Text: v.text}
						}
					}
				}
			}
		}
		l.DeadKeys[ids(d)] = dk
		kt.DeadKeys = append(kt.DeadKeys, ids(d))
	}
	if len(l.DeadKeys) == 0 {
		l.DeadKeys = nil
	}
	for _, s := range f.sections {
		if !s.used {
			im.lost("keyd.sectionDropped", s.n, "the section [%s] is not read: it is neither [ids], [global], the layout section nor a section its fixed entries and dead keys reach", sectionLabel(s))
		}
	}
	im.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Accepted, Code: "keyd.syntaxDetailsIgnored", Where: loss.Where{File: name},
		Message: "comments, blank lines, line ends, which of a key's two names is written and the order of entries and sections are not kept"})
	policy.Resolve(im.r, l, "keyd", nil)
	return l, im.r
}

// valueQuiet is value without a report.
func (im *importer) valueQuiet(v string) (value, bool) {
	r := im.r
	im.r = &loss.Report{}
	out, ok := im.value(v, 0, "")
	im.r = r
	return out, ok
}

// sectionHas returns the entry of s for position p; an entry with an empty value leaves the key unbound (§3).
func sectionHas(s *section, p string) (line, bool) {
	if s == nil {
		return line{}, false
	}
	for _, e := range s.entries {
		if strings.TrimSpace(e.value) == "" {
			continue
		}
		if row, ok := keyname.ForName(e.key); ok && row.Position == p {
			return e, true
		}
	}
	return line{}, false
}

func sectionLabel(s *section) string {
	if s.typ != "" {
		return s.name + ":" + s.typ
	}
	return s.name
}

// printable reports a character keyd sends as a character: not a control character (those keyd sends are the key
// names of keyValues).
func printable(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r >= 0x20 && r != 0x7F && !(r >= 0x80 && r < 0xA0) && r != utf8.RuneError
}
