// Package build is the keyd target's build (kbl-spec targets/keyd.md): one keyd configuration file (.conf) in the
// shape of keyd's own layouts, a layout section with Shift, AltGr and Caps Lock sections and a oneshot layer per dead
// key, built from the hardware layers by the pins of targets.keyd and its default rules, and the lines of keyd's
// compose file that its characters need (package compose).
package build

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/keyd/compose"
	"github.com/yakbd/yakbd-cli/target/keyd/keyname"
)

// Options are the build's options.
type Options struct {
	// Policy is the command line's policy, applied after the file's.
	Policy *model.OnLoss
}

// Result is a built keyd configuration.
type Result struct {
	// Pins holds every value of targets.keyd, pinned or decided (targets/keyd.md §9).
	Pins *model.KeydTarget
	// Conf is the .conf file, Compose its compose lines (empty when it sends no character U+0080 and above).
	Conf, Compose []byte
	// Characters are the characters U+0080 and above the .conf sends, in the order of the compose lines.
	Characters []rune
	// Name is the layout's name (rule name): its section name and the name of its files.
	Name string
}

// Build builds l. The result is nil when the report has errors after the file's onLoss policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	b := &builder{l: l, r: &loss.Report{}, seen: map[string]bool{}}
	res := b.run()
	policy.Resolve(b.r, l, "keyd", opt.Policy)
	if b.r.HasErrors() {
		return nil, b.r
	}
	return res, b.r
}

// Pin returns l with every value a rule of the keyd target decided written into targets.keyd (targets/keyd.md §9):
// ids, name, capsLock, deadKeys and the key name of every written position; and the build's report. It is nil when
// the build fails.
func Pin(l *model.Layout, opt Options) (*model.Layout, *loss.Report) {
	res, r := Build(l, opt)
	if res == nil {
		return nil, r
	}
	out := *l
	t := model.Targets{}
	if l.Targets != nil {
		t = *l.Targets
	}
	t.Keyd = res.Pins
	out.Targets = &t
	return &out, r
}

const tp = "/targets/keyd/"

// States the build serves (targets/keyd.md §3).
const (
	stShift = 1 << iota
	stAltR
	stCaps
)

// out is an output O(P, S): text, a dead key, or nothing.
type out struct {
	text string
	dead string
}

func (o out) none() bool { return o.text == "" && o.dead == "" }

// entry is one line `<key> = <value>` of a section; macro marks a value that counts against keyd's 256 macros.
type entry struct {
	key, value string
	chars      []rune // characters U+0080 and above it sends
	macro      bool
	pos        string // the position, "" for a fixed entry
}

type section struct {
	name    string
	entries []entry
}

type builder struct {
	l    *model.Layout // the file
	wide *model.Layout // the file with the layers and modifier sets the build serves
	r    *loss.Report
	file *model.KeydTarget
	pin  *model.KeydTarget
	seen map[string]bool

	name     string
	written  []string          // written positions, in the order of §6.1
	keyNames map[string]string // position -> key name
	usesAltR bool
	caps     bool           // capsLock layer
	dead     map[string]int // built dead key -> its number (from 1)
	outs     map[[2]any]out // memo of O(P, S)
	nfcSeen  map[string]bool
}

func (b *builder) once(key string) bool {
	if b.seen[key] {
		return false
	}
	b.seen[key] = true
	return true
}

func (b *builder) lost(kind, path, format string, args ...any) *loss.Entry {
	sev := loss.Warning
	switch policy.Default(kind) {
	case "error", "fatal":
		sev = loss.Error
	case "accept":
		sev = loss.Accepted
	}
	b.r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...)})
	return &b.r.Entries[len(b.r.Entries)-1]
}

func (b *builder) defaulted(rule, path string, value any, format string, args ...any) {
	b.r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "keydDefault." + rule,
		Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

func (b *builder) run() *Result {
	b.file = &model.KeydTarget{}
	if b.l.Targets != nil && b.l.Targets.Keyd != nil {
		b.file = b.l.Targets.Keyd
	}
	pin := *b.file
	pin.Keys = map[string]*model.KeydKey{}
	for p, k := range b.file.Keys {
		pin.Keys[p] = k
	}
	b.pin = &pin
	b.outs = map[[2]any]out{}
	b.drops()
	b.ruleIDs()
	b.ruleName()
	if b.l.Hardware == nil || len(b.l.Hardware.Layers) == 0 {
		policy.Way(b.lost("keyd.noHardwareLayers", "/hardware", "the file has no hardware layers: the keyboard types none"),
			"keyd", "hardware layers", "the .conf holds [ids], [global] and an empty layout section, and keyd passes every key through")
		secs := []section{{name: b.name + ":layout"}}
		return b.finish(secs)
	}
	b.layers()
	b.positions()
	b.ruleCapsLock()
	b.ruleDeadKeys()
	secs := b.sections()
	return b.finish(secs)
}

// drops reports the data a keyd configuration has no place for (targets/keyd.md §8).
func (b *builder) drops() {
	l := b.l
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		b.lost("general.touchDropped", "/touch", "touch layouts and gestures are not part of a keyd configuration")
	} else {
		for _, id := range sortedKeys(l.Keys) {
			if k := l.Keys[id]; len(k.LongPressKeyIDs) > 0 || len(k.MultiTapKeyIDs) > 0 {
				b.lost("general.touchDropped", "/keys/"+model.Escape(id), "long-press and multi-tap choices are not part of a keyd configuration")
				break
			}
		}
	}
	if l.Displays != nil {
		b.lost("general.displayDropped", "/displays", "displays are not part of a keyd configuration")
	}
	if len(l.Tests) > 0 {
		b.lost("general.testsDropped", "/tests", "tests are not part of a keyd configuration")
	}
	if len(l.Extensions) > 0 || len(l.CLDRSpecial) > 0 {
		b.lost("general.extensionDropped", "/extensions", "extensions and CLDR special elements are not part of a keyd configuration")
	}
	m := l.Metadata
	if len(m.Locales) > 0 || m.Description != "" || len(m.Authors) > 0 || m.Attribution != "" || m.LayoutPattern != "" ||
		m.Indicator != "" || m.License != "" || m.Copyright != "" || m.Organization != "" || m.Draft != "" || m.Provenance != nil ||
		m.Version != "" || len(m.LocalizedNames) > 0 {
		b.lost("general.metadataDropped", "/metadata", "metadata other than the name is not part of a keyd configuration (the name is its first line, a comment)")
	}
	if t := l.Transforms; t != nil {
		for i := range t.Simple {
			b.lost("keyd.transformNotCompiled", fmt.Sprintf("/transforms/simple/%d", i), "transforms are not compiled: a keyd build compiles dead keys only")
		}
		for i := range t.Backspace {
			b.lost("keyd.transformNotCompiled", fmt.Sprintf("/transforms/backspace/%d", i), "backspace transforms are not compiled: a keyd build compiles dead keys only")
		}
	}
	if s := l.Settings; s != nil {
		if s.CapsLockOffBy == "shift" {
			b.lost("keyd.settingNotCompiled", "/settings/capsLockOffBy", "Shift turning Caps Lock off has no keyd form: Caps Lock turns off with Caps Lock")
		}
		if s.BidiMarksOnShiftBackspace != nil && *s.BidiMarksOnShiftBackspace {
			b.lost("keyd.settingNotCompiled", "/settings/bidiMarksOnShiftBackspace", "bidi marks on Shift+Backspace have no keyd form")
		}
	}
	if l.Normalizes() {
		b.lost("general.normalizationNotApplied", "/settings/normalization", "each output is NFC-normalised at build time; text that several keystrokes make together is not (keyd does not normalise)")
	}
}

// ruleIDs is rule ids: the [ids] section.
func (b *builder) ruleIDs() {
	if len(b.file.IDs) == 0 {
		b.pin.IDs = []string{"*"}
		b.defaulted("ids", tp+"ids", b.pin.IDs, "[ids] is *: the configuration applies to every keyboard")
	}
}

// Name is rule name (targets/keyd.md §1): the slug of id with "_", at most 15 characters; "layout" when nothing is
// left or the slug is one of keyd's own layer names.
func Name(id string) string {
	var out []byte
	sep := false
	for _, r := range strings.ToLower(id) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if sep && len(out) > 0 {
				out = append(out, '_')
			}
			sep = false
			out = append(out, byte(r))
		} else {
			sep = true
		}
	}
	if len(out) > 15 {
		out = out[:15]
	}
	s := strings.TrimRight(string(out), "_")
	switch s {
	case "", "main", "control", "shift", "meta", "alt", "altgr":
		return "layout"
	}
	return s
}

func (b *builder) ruleName() {
	b.name = b.file.Name
	if b.name == "" {
		b.name = Name(b.l.Metadata.ID)
		b.pin.Name = b.name
		b.defaulted("name", tp+"name", b.name, "the layout's name and section prefix is %s, from metadata.id", b.name)
	}
}

// layers makes the copy of the file whose hardware layers hold only the modifier sets the build serves: those made
// of shift, altR and caps, and "other" (targets/keyd.md §3).
func (b *builder) layers() {
	w := *b.l
	hw := *b.l.Hardware
	hw.Layers = nil
	for i, layer := range b.l.Hardware.Layers {
		var keep []model.ModifierSet
		var dropped []string
		for _, m := range layer.Modifiers {
			ok := true
			if !m.IsOther() {
				for _, c := range m {
					if c != "shift" && c != "altR" && c != "caps" {
						ok = false
					}
				}
			}
			if ok {
				keep = append(keep, m)
				if m.Has("altR") {
					b.usesAltR = true
				}
			} else {
				dropped = append(dropped, "["+strings.Join(m, ", ")+"]")
			}
		}
		if len(dropped) > 0 {
			what := "the layer"
			if len(keep) > 0 {
				what = "its modifier sets " + strings.Join(dropped, " ")
			}
			id := layer.ID
			if id == "" {
				id = fmt.Sprint(i)
			}
			b.lost("keyd.layerNotBuilt", fmt.Sprintf("/hardware/layers/%d", i), "layer %s: %s left out: it needs a modifier other than Shift, AltGr and Caps Lock (keyd applies the layout under Control and Alt itself)", id, what)
		}
		if len(keep) > 0 {
			nl := *layer
			nl.Modifiers = keep
			hw.Layers = append(hw.Layers, &nl)
		}
	}
	w.Hardware = &hw
	b.wide = &w
}

// stateOf is the model state of a build state.
func stateOf(s int) model.State {
	return model.State{Shift: s&stShift != 0, AltR: s&stAltR != 0, Caps: s&stCaps != 0}
}

// modifierPositions are positions that operate a modifier or lock: those of customModifiers and the keys of
// keyd's fixed entries and the other modifier keys.
var builtinModifier = map[string]bool{"ShiftLeft": true, "ShiftRight": true, "AltRight": true, "AltLeft": true,
	"CapsLock": true, "ControlLeft": true, "ControlRight": true, "MetaLeft": true, "MetaRight": true}

// positions are the written positions, in table order, with their key names (rule keyName, targets/keyd.md §2-§3).
func (b *builder) positions() {
	mod := map[string]bool{}
	for _, cm := range b.l.CustomModifiers {
		for _, p := range cm.Positions {
			mod[p] = true
		}
	}
	bound := map[string]bool{}
	for _, layer := range b.wide.Hardware.Layers {
		for p := range layer.Bindings {
			if mod[p] || builtinModifier[p] {
				continue
			}
			for s := 0; s < 8; s++ {
				if b.wide.Resolve(p, stateOf(s)) != nil {
					bound[p] = true
					break
				}
			}
		}
	}
	var numLock []string
	for p := range bound {
		if pos := b.l.Positions[p]; pos != nil && pos.NumLock != nil && *pos.NumLock {
			numLock = append(numLock, p)
			delete(bound, p)
		}
	}
	if len(numLock) > 0 {
		sort.Strings(numLock)
		b.lost("keyd.numLockKeyNotBuilt", "/positions", "the number-pad keys %s are left out: keyd would send their character whatever Num Lock says; the host's number pad stays", strings.Join(numLock, ", "))
	}
	var order []string
	for _, row := range keyname.Rows {
		if bound[row.Position] {
			order = append(order, row.Position)
			delete(bound, row.Position)
		}
	}
	order = append(order, sortedSet(bound)...)
	b.keyNames = map[string]string{}
	ruled := map[string]any{}
	used := map[string]string{}
	for _, p := range order {
		name := ""
		if k := b.file.Keys[p]; k != nil {
			name = k.Name
		} else if row, ok := keyname.ForPosition(p); ok {
			name = row.Name
			ruled[p] = name
		}
		if name == "" {
			e := b.lost("keyd.keyNameMissing", tp+"keys", "%s has no keyd key name (no pin, no row in the position table)", p)
			policy.Way(e, "keyd", fmt.Sprintf("targets.keyd.keys.%s.name", p), "the position is left out")
			continue
		}
		if q, dup := used[name]; dup {
			e := b.lost("keyd.keyNameDuplicate", tp+"keys/"+model.Escape(p), "%s and %s both have the keyd key name %s", q, p, name)
			policy.Way(e, "keyd", fmt.Sprintf("targets.keyd.keys.%s.name (another name for one of them)", p), "the later position is left out")
			delete(ruled, p)
			continue
		}
		used[name] = p
		b.written = append(b.written, p)
		b.keyNames[p] = name
		b.pin.Keys[p] = &model.KeydKey{Name: name}
	}
	if len(ruled) > 0 {
		b.defaulted("keyName", tp+"keys", ruled, "keyd key names of %d positions from the position table", len(ruled))
	}
	if len(b.pin.Keys) == 0 {
		b.pin.Keys = nil
	}
}

// o is O(P, S): the output of position p in build state s, NFC-normalised when the file normalises.
func (b *builder) o(p string, s int) out {
	key := [2]any{p, s}
	if v, ok := b.outs[key]; ok {
		return v
	}
	o := b.wide.Effective(b.wide.Resolve(p, stateOf(s)))
	if o.Markers && b.once("marker:"+p) {
		b.lost("keyd.markerNotCompiled", "/hardware", "markers of %s are left out of the output", p)
	}
	var v out
	switch {
	case o.DeadKey != "":
		if b.l.DeadKeys[o.DeadKey] != nil {
			v.dead = o.DeadKey
		}
	case len(o.Units) > 0:
		if b.l.Normalizes() {
			n := o.NFC()
			if string(utf16.Decode(n.Units)) != string(utf16.Decode(o.Units)) && b.once("nfc:"+p+string(utf16.Decode(o.Units))) {
				b.lost("general.outputNormalized", "/positions/"+model.Escape(p), "an output of %s is NFC-normalised", p)
			}
			o = n
		}
		v.text = string(utf16.Decode(o.Units))
	}
	b.outs[key] = v
	return v
}

// served lists the build states the file serves: {} and shift; altR and shift+altR when a layer uses altR.
func (b *builder) served() []int {
	s := []int{0, stShift}
	if b.usesAltR {
		s = append(s, stAltR, stShift|stAltR)
	}
	return s
}

// ruleCapsLock is rule capsLock (targets/keyd.md §3).
func (b *builder) ruleCapsLock() {
	var why []string
	nonASCII := false
	high := func(s string) bool {
		for _, r := range s {
			if r >= 0x80 {
				return true
			}
		}
		return false
	}
	for _, p := range b.written {
		for _, s := range b.served() {
			for _, c := range []int{0, stCaps} {
				if high(b.o(p, s|c).text) {
					nonASCII = true
				}
			}
		}
	}
	for _, d := range sortedKeys(b.l.DeadKeys) {
		for _, e := range b.l.DeadKeys[d].Entries {
			if e.Result.Kind != model.ValueDeadKey && high(string(utf16.Decode(e.Result.UTF16()))) {
				nonASCII = true
			}
		}
	}
	for _, p := range b.written {
		for _, s := range []int{0, stShift} {
			plain, caps := b.o(p, s), b.o(p, s|stCaps)
			if caps.dead != plain.dead || caps.text != swapASCII(plain.text) {
				why = append(why, p)
				break
			}
		}
	}
	switch b.file.CapsLock {
	case "layer":
		b.caps = true
	case "host":
		if nonASCII || len(why) > 0 {
			msg := "Caps Lock reaches the host, whose US Caps Lock swaps the case of ASCII letters only"
			if len(why) > 0 {
				msg += ": " + strings.Join(why, ", ") + " type otherwise with Caps Lock"
			}
			if nonASCII {
				msg += "; a character U+0080 and above types nothing or its lower case with Caps Lock on (its sequence breaks)"
			}
			e := b.lost("keyd.capsLockFromHost", tp+"capsLock", "%s", msg)
			if len(why) > 0 {
				e.Detail = map[string]any{"positions": why}
			}
		}
	default:
		b.caps = nonASCII || len(why) > 0
		v := "host"
		msg := "Caps Lock reaches the host: it swaps the case of the layout's ASCII letters, as the file says"
		if b.caps {
			v = "layer"
			msg = "Caps Lock toggles a keyd layer with the file's Caps Lock outputs"
		}
		b.pin.CapsLock = v
		b.defaulted("capsLock", tp+"capsLock", v, "%s", msg)
	}
}

// swapASCII swaps the case of the ASCII letters of s.
func swapASCII(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 32
		case r >= 'A' && r <= 'Z':
			return r + 32
		}
		return r
	}, s)
}

// ruleDeadKeys is rule deadKeys (targets/keyd.md §5): the dead keys a written binding types or a result chains to,
// in code-point order of their ids; and their numbers.
func (b *builder) ruleDeadKeys() {
	reach := map[string]bool{}
	var walk func(d string)
	walk = func(d string) {
		if reach[d] || b.l.DeadKeys[d] == nil {
			return
		}
		reach[d] = true
		for _, e := range b.l.DeadKeys[d].Entries {
			if e.Result.Kind == model.ValueDeadKey {
				walk(e.Result.DeadKey)
			}
		}
	}
	for _, p := range b.written {
		for _, s := range b.statesAll() {
			if d := b.o(p, s).dead; d != "" {
				walk(d)
			}
		}
	}
	list := b.file.DeadKeys
	if list == nil {
		list = sortedSet(reach)
		sort.Slice(list, func(i, j int) bool { return lessCodePoints(list[i], list[j]) })
		b.pin.DeadKeys = list
		if len(list) > 0 {
			b.defaulted("deadKeys", tp+"deadKeys", list, "dead keys built as oneshot layers, numbered in this order: %s", strings.Join(list, ", "))
		}
	}
	in := map[string]bool{}
	for _, d := range list {
		in[d] = true
	}
	for _, d := range sortedSet(reach) {
		if !in[d] {
			b.lost("keyd.deadKeyNotBuilt", "/deadKeys/"+model.Escape(d), "dead key %s is not built (targets.keyd.deadKeys leaves it out): its keys are noop, and an entry whose result is it is not written", d)
		}
	}
	// the layers keyd gives a configuration (§7)
	used := 2
	if b.usesAltR {
		used += 2
	}
	if b.caps {
		used += b.capsSectionCount()
	}
	b.dead = map[string]int{}
	var cut []string
	for _, d := range list {
		n := 2
		if b.usesAltR && b.deadAltR(d) {
			n += 2
		}
		if len(cut) == 0 && used+n <= 26 {
			used += n
			b.dead[d] = len(b.dead) + 1
			continue
		}
		cut = append(cut, d)
	}
	if len(cut) > 0 {
		e := b.lost("keyd.tooManyLayers", tp+"deadKeys", "the build needs more than the 26 layers keyd gives a configuration; the dead keys %s do not fit", strings.Join(cut, ", "))
		policy.Way(e, "keyd", "fewer dead keys in targets.keyd.deadKeys, or targets.keyd.capsLock \"host\"", "those dead keys are not built")
		for _, d := range cut {
			b.lost("keyd.deadKeyNotBuilt", "/deadKeys/"+model.Escape(d), "dead key %s is not built (keyd.tooManyLayers): its keys are noop, and an entry whose result is it is not written", d)
		}
	}
}

// statesAll are the served states with and without Caps Lock.
func (b *builder) statesAll() []int {
	var out []int
	for _, s := range b.served() {
		out = append(out, s)
		if b.caps {
			out = append(out, s|stCaps)
		}
	}
	return out
}

// capsSectionCount is the number of Caps Lock sections: [caps] always, the composites when they hold an entry.
func (b *builder) capsSectionCount() int {
	n := 0
	for i, s := range b.served() {
		if i == 0 || len(b.capsEntries(s)) > 0 {
			n++
		}
	}
	return n
}

// capsEntries are the written positions whose output with Caps Lock differs from the same state without it.
func (b *builder) capsEntries(s int) []string {
	var ps []string
	for _, p := range b.written {
		if b.o(p, s|stCaps) != b.o(p, s) {
			ps = append(ps, p)
		}
	}
	return ps
}

// types reports whether out o types the dead-key value v (a text, or a dead key).
func types(o out, v model.Value) bool {
	if v.Kind == model.ValueDeadKey {
		return o.dead == v.DeadKey
	}
	return o.dead == "" && o.text != "" && o.text == string(utf16.Decode(v.UTF16()))
}

// deadAltR reports whether dead key d gets its AltGr composites: a position types an entry's base or d itself in a
// state with altR (§5).
func (b *builder) deadAltR(d string) bool {
	dk := b.l.DeadKeys[d]
	for _, p := range b.written {
		for _, s := range []int{stAltR, stAltR | stShift} {
			o := b.o(p, s)
			if o.dead == d {
				return true
			}
			for _, e := range dk.Entries {
				if types(o, b.norm(e.Base)) {
					return true
				}
			}
		}
	}
	return false
}

// norm is a dead-key value NFC-normalised when the file normalises.
func (b *builder) norm(v model.Value) model.Value {
	if b.l.Normalizes() {
		return v.NFC()
	}
	return v
}

// sections builds every section of §3 and §5 in file order.
func (b *builder) sections() []section {
	n := b.name
	val := func(p string, o out) entry { return b.value(b.keyNames[p], p, o) }
	all := func(name string, s int) section {
		sec := section{name: name}
		for _, p := range b.written {
			sec.entries = append(sec.entries, val(p, b.o(p, s)))
		}
		return sec
	}
	layout := all(n+":layout", 0)
	fixed := []entry{{key: "shift", value: "layer(" + n + "_shift)"}}
	if b.usesAltR {
		fixed = append(fixed, entry{key: "altgr", value: "layer(" + n + "_altgr)"})
	}
	if b.caps {
		fixed = append(fixed, entry{key: "capslock", value: "toggle(" + n + "_caps)"})
	}
	layout.entries = append(fixed, layout.entries...)
	secs := []section{layout, all(n+"_shift:S", stShift)}
	if b.usesAltR {
		secs = append(secs, all(n+"_altgr:G", stAltR), all(n+"_altgr+"+n+"_shift", stAltR|stShift))
	}
	for _, d := range b.pin.DeadKeys {
		i, ok := b.dead[d]
		if !ok {
			continue
		}
		dn := fmt.Sprintf("%s_d%d", n, i)
		base := b.deadEntries(d, 0)
		own := map[string]bool{}
		for p := range base {
			own[p] = true
		}
		secs = append(secs, b.deadSection(dn, base, nil, 0))
		secs = append(secs, b.deadSection(dn+"+"+n+"_shift", b.deadEntries(d, stShift), own, stShift))
		if b.usesAltR && b.deadAltR(d) {
			secs = append(secs, b.deadSection(dn+"+"+n+"_altgr", b.deadEntries(d, stAltR), own, stAltR))
			secs = append(secs, b.deadSection(dn+"+"+n+"_altgr+"+n+"_shift", b.deadEntries(d, stAltR|stShift), own, stAltR|stShift))
		}
	}
	if b.caps {
		suffix := []string{"", "+" + n + "_shift", "+" + n + "_altgr", "+" + n + "_altgr+" + n + "_shift"}
		for i, s := range b.served() {
			ps := b.capsEntries(s)
			if i > 0 && len(ps) == 0 {
				continue
			}
			sec := section{name: n + "_caps" + suffix[i]}
			for _, p := range ps {
				sec.entries = append(sec.entries, val(p, b.o(p, s|stCaps)))
			}
			secs = append(secs, sec)
		}
	}
	return secs
}

// deadEntries are the entries of dead key d for state s, by position: for each written position, the first entry
// whose base the position types in s (§5). A result that cannot be written leaves the position without an entry.
func (b *builder) deadEntries(d string, s int) map[string]entry {
	dk := b.l.DeadKeys[d]
	got := map[string]entry{}
	for _, p := range b.written {
		o := b.o(p, s)
		if o.none() {
			continue
		}
		for i, e := range dk.Entries {
			if !types(o, b.norm(e.Base)) {
				continue
			}
			var res out
			path := fmt.Sprintf("/deadKeys/%s/entries/%d", model.Escape(d), i)
			if e.Result.Kind == model.ValueDeadKey {
				if _, ok := b.dead[e.Result.DeadKey]; !ok {
					break
				}
				res.dead = e.Result.DeadKey
			} else {
				res.text = string(utf16.Decode(b.norm(e.Result).UTF16()))
			}
			en, ok := b.valueAt(b.keyNames[p], p, res, path, true)
			if ok {
				got[p] = en
			}
			break
		}
	}
	return got
}

// deadSection is one section of a dead key: its entries, then, for a composite, every other position of the dead
// key's own section (own) with its output in state s; in the order of the written positions.
func (b *builder) deadSection(name string, entries map[string]entry, own map[string]bool, s int) section {
	sec := section{name: name}
	for _, p := range b.written {
		if e, ok := entries[p]; ok {
			sec.entries = append(sec.entries, e)
		} else if own[p] {
			sec.entries = append(sec.entries, b.value(b.keyNames[p], p, b.o(p, s)))
		}
	}
	return sec
}

// value is the entry of key k (position p) for output o (§4), noop where keyd cannot send it.
func (b *builder) value(k, p string, o out) entry {
	e, _ := b.valueAt(k, p, o, "/positions/"+model.Escape(p), false)
	return e
}

// keyNamesOf are keyd's names of the control characters it sends (§4).
var controls = map[rune]string{0x08: "backspace", 0x09: "tab", 0x0A: "enter", 0x0D: "enter", 0x1B: "esc", 0x7F: "delete"}

// token is keyd's token for one character, and whether keyd can send it.
func token(r rune) (string, bool) {
	switch {
	case r == ' ':
		return "space", true
	case r >= 0x21 && r <= 0x7E:
		return string(r), true
	case controls[r] != "":
		return controls[r], true
	}
	if _, ok := compose.Index(r); ok {
		return string(r), true
	}
	return "", false
}

// valueAt writes output o as the value of key k. A character keyd cannot send is keyd.characterNotTypable at path;
// accepted, the entry is noop, or (dead) no entry (ok false). A value over keyd's limits is keyd.outputTooLong.
func (b *builder) valueAt(k, p string, o out, path string, dead bool) (entry, bool) {
	e := entry{key: k, pos: p, value: "noop"}
	switch {
	case o.dead != "":
		if i, ok := b.dead[o.dead]; ok {
			e.value = fmt.Sprintf("oneshot(%s_d%d)", b.name, i)
		}
		return e, true
	case o.text == "":
		return e, true
	}
	rs := []rune(o.text)
	var toks []string
	var bad []string
	for _, r := range rs {
		t, ok := token(r)
		if !ok {
			bad = append(bad, fmt.Sprintf("U+%04X", r))
			continue
		}
		toks = append(toks, t)
		if r >= 0x80 {
			e.chars = append(e.chars, r)
		}
	}
	if len(bad) > 0 {
		if !b.once("nt:" + path + "\x00" + k + "\x00" + o.text) {
			return entry{key: k, pos: p, value: "noop"}, !dead
		}
		accepted := "the entry is noop"
		if dead {
			accepted = "the entry is not written"
		}
		en := b.lost("keyd.characterNotTypable", path, "%s: %s cannot be sent by keyd (U+0080, a character keyd's table lacks, or a control character other than Backspace, Tab, Line Feed, Return, Escape and Delete)", k, strings.Join(bad, ", "))
		policy.Way(en, "keyd", "another output", accepted)
		return entry{key: k, pos: p, value: "noop"}, !dead
	}
	if len(toks) == 1 {
		e.value = toks[0]
		e.macro = len(e.chars) > 0
		return e, true
	}
	e.value = "macro(" + strings.Join(toks, " ") + ")"
	e.macro = true
	if (len(toks) > 256 || len(e.value) > 512) && !b.once("long:"+path+"\x00"+k+"\x00"+o.text) {
		return entry{key: k, pos: p, value: "noop"}, true
	}
	if len(toks) > 256 || len(e.value) > 512 {
		en := b.lost("keyd.outputTooLong", path, "%s: the output needs a macro of %d keys and %d bytes; keyd takes at most 256 keys and 512 bytes", k, len(toks), len(e.value))
		policy.Way(en, "keyd", "a shorter output", "the entry is noop")
		return entry{key: k, pos: p, value: "noop"}, true
	}
	return e, true
}

// finish applies the macro limit, writes the file and its compose lines, and reports the build's warnings.
func (b *builder) finish(secs []section) *Result {
	count := 0
	var over []string
	for i := range secs {
		for j := range secs[i].entries {
			e := &secs[i].entries[j]
			if !e.macro {
				continue
			}
			count++
			if count > 256 {
				over = append(over, "["+secs[i].name+"] "+e.key)
				e.value, e.chars, e.macro = "noop", nil, false
			}
		}
	}
	if len(over) > 0 {
		list := strings.Join(over, ", ")
		if len(over) > 10 {
			list = strings.Join(over[:10], ", ") + fmt.Sprintf(" and %d more", len(over)-10)
		}
		en := b.lost("keyd.tooManyMacros", "/hardware", "the file needs %d macros (characters U+0080 and above and macro()), keyd gives a configuration 256; over the limit: %s", count, list)
		policy.Way(en, "keyd", "fewer dead keys in targets.keyd.deadKeys, targets.keyd.capsLock \"host\", or fewer such outputs", "those entries are noop")
	}
	var chars []rune
	for _, s := range secs {
		for _, e := range s.entries {
			chars = append(chars, e.chars...)
		}
	}
	var conf strings.Builder
	conf.WriteString("# " + strings.Join(strings.Fields(b.l.Metadata.Name), " ") + "\n[ids]\n")
	ids := b.file.IDs
	if len(ids) == 0 {
		ids = b.pin.IDs
	}
	for _, id := range ids {
		conf.WriteString(id + "\n")
	}
	conf.WriteString("\n[global]\ndefault_layout = " + b.name + "\n")
	for _, s := range secs {
		conf.WriteString("\n[" + s.name + "]\n")
		for _, e := range s.entries {
			conf.WriteString(e.key + " = " + e.value + "\n")
		}
	}
	data := []byte(conf.String())
	if lines := strings.Count(conf.String(), "\n"); lines > 4096 || len(data) > 65536 {
		e := b.lost("keyd.fileTooLarge", "/hardware", "the .conf would have %d lines and %d bytes; keyd reads at most 4096 lines and 65,536 bytes", lines, len(data))
		policy.Way(e, "keyd", "fewer dead keys in targets.keyd.deadKeys, targets.keyd.capsLock \"host\", or shorter outputs", "")
	}
	comp := compose.Lines(chars)
	if len(comp) > 0 {
		b.lost("keyd.unicodeNeedsCompose", "/hardware", "characters U+0080 and above are sent as keyd's compose sequences: they type only where the display server's layout is US and its input method reads the compose lines written with the .conf, never on the text console")
	}
	if len(b.dead) > 0 {
		var ds []string
		nm := map[string]any{}
		for _, d := range b.pin.DeadKeys {
			if _, ok := b.dead[d]; ok {
				ds = append(ds, d)
				m := b.l.DeadKeys[d].NoMatch
				if m == "" {
					m = "emitBoth"
				}
				nm[d] = m
			}
		}
		e := b.lost("keyd.deadKeyFallback", "/deadKeys", "after a dead key (%s), a key without an entry types its own output and the spacing is lost; Space types a space; the dead key again types nothing and stays pending; another dead key becomes pending", strings.Join(ds, ", "))
		e.Detail = map[string]any{"deadKeys": ds, "noMatch": nm}
		if b.caps {
			b.lost("keyd.deadKeyCapsLock", "/deadKeys", "with Caps Lock on, a pending dead key composes as though Caps Lock were off")
		}
	}
	var sorted []rune
	for _, line := range strings.Split(strings.TrimSuffix(string(comp), "\n"), "\n") {
		if i := strings.Index(line, ": \""); i >= 0 {
			sorted = append(sorted, []rune(line[i+3:])[0])
		}
	}
	if b.pin.CapsLock == "" && b.file.CapsLock == "" {
		b.pin.CapsLock = "host"
	}
	return &Result{Pins: b.pin, Conf: data, Compose: comp, Characters: sorted, Name: b.name}
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return lessCodePoints(out[i], out[j]) })
	return out
}

// lessCodePoints orders strings by code point.
func lessCodePoints(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] != rb[i] {
			return ra[i] < rb[i]
		}
	}
	return len(ra) < len(rb)
}
