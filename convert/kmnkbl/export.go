package kmnkbl

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// Options are the choices of ToKMN.
type Options struct {
	// TouchFile is the file name &LAYOUTFILE names when the layout has touch sets (default "<ID>.keyman-touch-layout").
	TouchFile string
	// ID is the keyboard id (the file base name), for TouchFile's default.
	ID string
}

// input is what a key event does, as kmn output items: text (with deadkeys for markers), a dead key, the
// backspace action, or nothing.
type input struct {
	none      bool
	backspace bool
	dk        string     // a dead key
	items     []kmn.Item // text and dk() markers
	text      string     // the text without markers (what a dead-key entry's base compares with)
}

func (in input) equal(o input) bool {
	return in.none == o.none && in.backspace == o.backspace && in.dk == o.dk && kmn.Items(in.items) == kmn.Items(o.items)
}

// slot is one keystroke part of a rule, `[MODS CODE]`, with what the layout makes that keystroke do.
type slot struct {
	mods []string
	code string
	in   input
	nul  bool // with no input: write `> nul` (a character key would otherwise type its US character)
	// platform is "hardware" or "touch" when the rule must be limited to that platform (a K_ key both use), else "".
	platform string
	// noRule: the key needs no rule of its own (a touch function key); the slot is there for the dead-key rules.
	noRule bool
}

func (s slot) key() kmn.Item { return kmn.Item{Kind: kmn.ItemVKey, Mods: s.mods, Key: s.code} }

// cond is the platform() condition of the slot's rules.
func (s slot) cond() []kmn.Item {
	if s.platform == "" {
		return nil
	}
	return []kmn.Item{{Kind: kmn.ItemFunc, Text: "platform", Args: []string{"'" + s.platform + "'"}}}
}

type writer struct {
	l       *model.Layout
	r       *loss.Report
	f       *kmn.File
	main    *kmn.Group
	slots   []slot
	dkNames map[string]string // dead key and marker ids -> Keyman deadkey names
	dkUsed  map[string]bool
	stores  map[string]string // set variable -> store name
	tnames  map[string]bool   // T_ names in use
	kids    map[string]string // KeyId -> T_ name
}

// ToKMN writes a layout as a Keyman keyboard source and, when it has touch sets, a touch layout (kbl-spec
// coverage/kmn.md §5, coverage/keymantouch.md §5). Hardware layers become key rules (every state and key the
// layout gives, `nul` where it gives nothing, so that Keyman's US fallback never types), dead keys become deadkey
// rules (entries, then noMatch written out), literal transforms become context-only groups, touch keys become T_
// keys with rules.
func ToKMN(l *model.Layout, o Options) (*kmn.File, *keymantouch.Layout, *loss.Report) {
	w := &writer{l: l, r: &loss.Report{}, f: &kmn.File{}, dkNames: map[string]string{}, dkUsed: map[string]bool{},
		stores: map[string]string{}, tnames: map[string]bool{}, kids: map[string]string{}}
	w.header(o)
	w.main = &kmn.Group{Name: "main", UsingKeys: true}
	w.f.Begins = []*kmn.Begin{{Mode: "unicode", Group: "main"}}
	w.f.Groups = []*kmn.Group{w.main}
	w.hardware()
	var touch *keymantouch.Layout
	if len(l.Touch) > 0 {
		touch = w.touch(true)
	}
	for _, s := range w.slots {
		switch {
		case s.noRule:
		case !s.in.none:
			w.main.Rules = append(w.main.Rules, &kmn.Rule{Context: s.cond(), Key: ptr(s.key()), Output: w.outputOf(s.in)})
		case s.nul:
			w.main.Rules = append(w.main.Rules, &kmn.Rule{Context: s.cond(), Key: ptr(s.key())})
		}
	}
	w.deadKeys()
	w.transforms()
	return w.f, touch, w.r
}

// ToTouch writes only the touch layout (convert -to keymantouch): key outputs as U_ ids, no rules. A file without
// touch sets gets the touch layout rule touchFromHardware derives from its hardware layers (targets/keyman.md, kbl
// D312), reported as keymanDefault.touchFromHardware.
func ToTouch(l *model.Layout) (*keymantouch.Layout, *loss.Report) {
	r := &loss.Report{}
	if len(l.Touch) == 0 {
		set, keys, left := touchrt.Derive(l)
		if set == nil {
			r.Errorf("keymantouch.noLayers", loss.Where{}, "the layout has neither touch nor hardware layers: a touch layout is made from one of them")
			return nil, r
		}
		d := *l
		d.Touch = []*model.TouchLayerSet{set}
		d.Keys = map[string]*model.Key{}
		for id, k := range l.Keys {
			d.Keys[id] = k
		}
		for id, k := range keys {
			d.Keys[id] = k
		}
		detail := map[string]any{"value": set}
		msg := "no touch sets: the touch layout is derived from the hardware layers without modifiers and with Shift"
		if len(left) > 0 {
			detail["layersNotTaken"] = left
			msg += fmt.Sprintf("; %d other hardware layer(s) are not on it", len(left))
		}
		r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "keymanDefault.touchFromHardware",
			Where: loss.Where{Path: "/touch"}, Message: msg, Detail: detail})
		l = &d
	}
	w := &writer{l: l, r: &loss.Report{}, f: &kmn.File{}, dkNames: map[string]string{}, dkUsed: map[string]bool{},
		stores: map[string]string{}, tnames: map[string]bool{}, kids: map[string]string{}}
	w.r.Merge(r)
	return w.touch(false), w.r
}

func ptr[T any](v T) *T { return &v }

func textStore(name, value string) *kmn.Store {
	return &kmn.Store{Name: name, System: true, Items: []kmn.Item{{Kind: kmn.ItemText, Text: value}}}
}

func (w *writer) header(o Options) {
	m := w.l.Metadata
	add := func(name, v string) { w.f.Stores = append(w.f.Stores, textStore(name, v)) }
	add("VERSION", "10.0")
	add("NAME", m.Name)
	if m.Copyright != "" {
		add("COPYRIGHT", m.Copyright)
	}
	v := m.Version
	if v == "" {
		v = "1.0"
	}
	add("KEYBOARDVERSION", v)
	add("TARGETS", "any")
	if len(w.l.Touch) > 0 {
		tf := o.TouchFile
		if tf == "" {
			tf = o.ID + ".keyman-touch-layout"
		}
		add("LAYOUTFILE", tf)
	}
	if s := w.l.Settings; s != nil {
		if s.CapsLockOffBy == "shift" {
			add("SHIFTFREESCAPS", "1")
		}
		if s.BidiMarksOnShiftBackspace != nil && *s.BidiMarksOnShiftBackspace {
			w.r.Lost(loss.Warning, "kmn.settingDropped", loss.Where{Path: "/settings/bidiMarksOnShiftBackspace"},
				"a Keyman keyboard has no Shift+Backspace direction marks")
		}
	}
	var dropped []string
	if m.ID != "" && m.ID != "und" {
		dropped = append(dropped, "id (a Keyman package names the languages)")
	}
	if len(m.Authors) > 0 {
		dropped = append(dropped, "authors")
	}
	if m.Description != "" {
		dropped = append(dropped, "description")
	}
	if m.License != "" {
		dropped = append(dropped, "license")
	}
	if len(m.LocalizedNames) > 0 {
		dropped = append(dropped, "localizedNames")
	}
	if len(dropped) > 0 {
		w.r.Lost(loss.Accepted, "general.metadataDropped", loss.Where{Path: "/metadata"},
			"no .kmn store for %s", strings.Join(dropped, ", "))
	}
}

// dkName is the Keyman deadkey name of a dead key or marker id: letters, digits and _ only, unique.
func (w *writer) dkName(id string) string {
	if n, ok := w.dkNames[id]; ok {
		return n
	}
	var b strings.Builder
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteByte('_')
		}
	}
	n := b.String()
	if n == "" {
		n = "dk"
	}
	base := n
	for i := 2; w.dkUsed[strings.ToLower(n)]; i++ {
		n = fmt.Sprintf("%s_%d", base, i)
	}
	w.dkUsed[strings.ToLower(n)] = true
	w.dkNames[id] = n
	return n
}

func (w *writer) dkItem(id string) kmn.Item {
	return kmn.Item{Kind: kmn.ItemFunc, Text: "dk", Args: []string{w.dkName(id)}}
}

func textItem(s string) kmn.Item { return kmn.Item{Kind: kmn.ItemText, Text: s} }

// inputOf turns a binding into an input.
func (w *writer) inputOf(b *model.Binding, path string) input {
	if b == nil {
		return input{none: true}
	}
	switch b.Kind {
	case model.BindText:
		if b.Text == "\b" {
			return input{backspace: true}
		}
		return input{items: []kmn.Item{textItem(b.Text)}, text: b.Text}
	case model.BindUnits:
		return w.unitsInput(b.Units, path)
	case model.BindDeadKey:
		return input{dk: b.DeadKey}
	case model.BindOutput:
		return w.marked(b.Output, path)
	case model.BindKey:
		return w.keyInput(b.Key, path)
	}
	return input{none: true}
}

func (w *writer) unitsInput(u []uint16, path string) input {
	s := string(utf16.Decode(u))
	if strings.ContainsRune(s, 0xFFFD) {
		w.r.Lost(loss.Warning, "kmn.outputNotExpressible", loss.Where{Path: path},
			"UTF-16 code units that are not text cannot be a Keyman output")
		return input{none: true}
	}
	if s == "\b" {
		return input{backspace: true}
	}
	return input{items: []kmn.Item{textItem(s)}, text: s}
}

func (w *writer) keyInput(id, path string) input {
	k := w.l.Keys[id]
	if k == nil {
		k, _ = model.ImpliedKey(id)
	}
	if k == nil {
		return input{none: true}
	}
	switch {
	case k.DeadKey != "":
		return input{dk: k.DeadKey}
	case k.Output != nil:
		return w.marked(*k.Output, path)
	case k.Function == "backspace":
		return input{backspace: true}
	}
	return input{none: true}
}

func (w *writer) marked(m model.MarkedText, path string) input {
	var in input
	var text strings.Builder
	for _, it := range m.Items {
		switch {
		case it.Marker != "":
			in.items = append(in.items, w.dkItem("marker:"+it.Marker))
		case it.Variable != "":
			v := w.variable(it.Variable)
			if v == nil || v.Type != "string" {
				w.r.Lost(loss.Warning, "kmn.outputNotExpressible", loss.Where{Path: path},
					"variable %q in an output is not a string variable", it.Variable)
				continue
			}
			s := model.DecodeEscapes(v.Value)
			in.items = append(in.items, textItem(s))
			text.WriteString(s)
		default:
			in.items = append(in.items, textItem(it.Text))
			text.WriteString(it.Text)
		}
	}
	in.text = text.String()
	if text.Len() == 0 && len(in.items) == 0 {
		in.items = nil // explicit nothing: an empty output, written `nul`
	}
	return in
}

func (w *writer) variable(id string) *model.Variable {
	for _, v := range w.l.Variables {
		if v.ID == id {
			return v
		}
	}
	return nil
}

// outputOf is the output part of a rule for an input.
func (w *writer) outputOf(in input) []kmn.Item {
	switch {
	case in.dk != "":
		return []kmn.Item{w.dkItem(in.dk)}
	case in.backspace:
		return nil // only on Backspace itself, whose default is the action (hardware() skips it)
	}
	return in.items
}

// --- hardware ---

type modSet struct {
	comps []string // components without caps
}

func (m modSet) key() string { return strings.Join(m.comps, "+") }

func (m modSet) state(caps bool) model.State {
	s := model.State{Caps: caps}
	for _, c := range m.comps {
		switch c {
		case "shift":
			s.Shift = true
		case "ctrl", "ctrlL":
			s.CtrlL = true
		case "ctrlR":
			s.CtrlR = true
		case "alt", "altL":
			s.AltL = true
		case "altR":
			s.AltR = true
		}
	}
	return s
}

// textState: a state in which an unmatched character key would type (no Control, no left or either Alt).
func (m modSet) textState() bool {
	for _, c := range m.comps {
		if c != "shift" && c != "altR" {
			return false
		}
	}
	return true
}

func (m modSet) names(caps string) []string {
	var out []string
	if caps != "" {
		out = append(out, caps)
	}
	for _, c := range m.comps {
		out = append(out, kmnMods[c])
	}
	return out
}

func sortComps(c []string) []string {
	order := map[string]int{}
	for i, x := range modOrder {
		order[x] = i
	}
	sort.Slice(c, func(i, j int) bool { return order[c[i]] < order[c[j]] })
	return c
}

func (w *writer) hardware() {
	h := w.l.Hardware
	if h == nil || len(h.Layers) == 0 {
		w.r.Lost(loss.Accepted, "kmn.passThroughKeys", loss.Where{Path: "/hardware"},
			"no hardware layers: on a hardware keyboard Keyman types the US English characters")
		return
	}
	plat := ""
	if len(w.l.Touch) > 0 {
		plat = "hardware"
	}
	sets := map[string]modSet{"": {}, "shift": {comps: []string{"shift"}}}
	positions := map[string]bool{}
	for _, r := range keyTable {
		if r.charKey() {
			positions[r.pos] = true
		}
	}
	if h != nil {
		for li, layer := range h.Layers {
			for _, m := range layer.Modifiers {
				if m.IsOther() {
					continue
				}
				var comps []string
				custom := false
				for _, c := range m {
					switch {
					case c == "caps":
					case kmnMods[c] != "":
						comps = append(comps, c)
					default:
						custom = true
					}
				}
				if custom {
					w.r.Lost(loss.Warning, "kmn.layerNotExpressible", loss.Where{Path: fmt.Sprintf("/hardware/layers/%d", li)},
						"modifier set %v has a custom modifier, which Keyman does not have", []string(m))
					continue
				}
				ms := modSet{comps: sortComps(comps)}
				sets[ms.key()] = ms
			}
			for p := range layer.Bindings {
				positions[p] = true
			}
		}
	}
	var keys []string
	for k := range sets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := sets[keys[i]].comps, sets[keys[j]].comps
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return keys[i] < keys[j]
	})
	var pos []string
	for p := range positions {
		pos = append(pos, p)
	}
	sort.Slice(pos, func(i, j int) bool { return posOrder(pos[i]) < posOrder(pos[j]) })
	for _, p := range pos {
		row := byPos[p]
		if row == nil {
			w.r.Lost(loss.Warning, "kmn.positionNotExpressible", loss.Where{Path: "/positions/" + p},
				"position %s has no Keyman virtual key", p)
			continue
		}
		// kmc wants every rule of a key to name Caps Lock once one does (KM020AD): split all states of the key then
		split := false
		for _, k := range keys {
			m := sets[k]
			a := w.natural(row, w.inputOf(w.l.Resolve(p, m.state(false)), ""))
			b := w.natural(row, w.inputOf(w.l.Resolve(p, m.state(true)), ""))
			if !a.equal(b) {
				split = true
			}
		}
		for _, k := range keys {
			m := sets[k]
			path := fmt.Sprintf("/hardware(%s %s)", p, k)
			raw0 := w.inputOf(w.l.Resolve(p, m.state(false)), path)
			raw1 := w.inputOf(w.l.Resolve(p, m.state(true)), path)
			if row.k == "K_BKSP" && raw0.backspace && raw1.backspace {
				// Keyman's own Backspace: no rule, but the dead keys cancel on it
				w.slots = append(w.slots, slot{mods: m.names(""), code: row.k, in: raw0, platform: plat, noRule: true})
				continue
			}
			in0, in1 := w.natural(row, raw0), w.natural(row, raw1)
			nul := m.textState() && row.charKey()
			if in0.equal(in1) && !split {
				w.slots = append(w.slots, slot{mods: m.names(""), code: row.k, in: in0, nul: nul, platform: plat})
				continue
			}
			w.slots = append(w.slots, slot{mods: m.names("NCAPS"), code: row.k, in: in0, nul: nul, platform: plat},
				slot{mods: m.names("CAPS"), code: row.k, in: in1, nul: nul, platform: plat})
		}
	}
}

// natural drops an input that is the key's own action (Backspace's backspace, Enter's line end, Tab's tab), which
// Keyman performs without a rule.
func (w *writer) natural(row *keyRow, in input) input {
	switch {
	case row.k == "K_BKSP" && in.backspace,
		(row.k == "K_ENTER" || row.k == "K_NPENTER") && (in.text == "\r" || in.text == "\n") && len(in.items) == 1,
		row.k == "K_TAB" && in.text == "\t" && len(in.items) == 1:
		return input{none: true}
	case in.backspace:
		return input{none: true} // the backspace action on another key: not expressible, dropped
	}
	return in
}

func posOrder(p string) int {
	for i := range keyTable {
		if keyTable[i].pos == p {
			return i
		}
	}
	return len(keyTable)
}

// --- dead keys ---

func (w *writer) deadKeys() {
	var ids []string
	for id := range w.l.DeadKeys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		d := w.l.DeadKeys[id]
		ctx := []kmn.Item{w.dkItem(id)}
		spacing := textOf(d.Spacing.UTF16())
		noMatch := d.NoMatch
		if noMatch == "" {
			noMatch = "emitBoth"
		}
		for _, s := range w.slots {
			x := s.in
			if x.none {
				continue
			}
			var out []kmn.Item
			write := true
			if e := entryFor(d, x); e != nil {
				switch e.Result.Kind {
				case model.ValueDeadKey:
					out = []kmn.Item{w.dkItem(e.Result.DeadKey)}
				default:
					out = []kmn.Item{textItem(textOf(e.Result.UTF16()))}
				}
			} else if x.backspace {
				out = nil // the dead key is cancelled (coverage/kmn.md §5)
			} else {
				t := x.items
				if x.dk != "" {
					t = []kmn.Item{textItem(spacingOf(w.l, x.dk))}
				}
				switch noMatch {
				case "emitBoth":
					out = append([]kmn.Item{textItem(spacing)}, t...)
				case "emitText":
					if x.dk == "" {
						write = false // Keyman's own behaviour: the key's rule runs, the deadkey is left behind
					}
					out = t
				case "emitSpacing":
					out = []kmn.Item{textItem(spacing)}
				case "emitNothing":
					out = nil
				}
			}
			if write {
				w.main.Rules = append(w.main.Rules, &kmn.Rule{Context: append(s.cond(), ctx...), Key: ptr(s.key()), Output: out})
			}
		}
	}
}

func spacingOf(l *model.Layout, id string) string {
	if d := l.DeadKeys[id]; d != nil {
		return textOf(d.Spacing.UTF16())
	}
	return ""
}

func textOf(u []uint16) string { return string(utf16.Decode(u)) }

// entryFor finds the first entry of a dead key whose base is the input.
func entryFor(d *model.DeadKey, x input) *model.DeadKeyEntry {
	for i := range d.Entries {
		e := &d.Entries[i]
		switch {
		case e.Base.Kind == model.ValueDeadKey && x.dk != "" && e.Base.DeadKey == x.dk:
			return e
		case e.Base.Kind != model.ValueDeadKey && x.dk == "" && !x.none:
			b := textOf(e.Base.UTF16())
			if x.backspace && b == "\b" || !x.backspace && b == x.text && b != "" {
				return e
			}
		}
	}
	return nil
}

// --- transforms ---

func (w *writer) transforms() {
	t := w.l.Transforms
	if t == nil {
		return
	}
	if len(t.Backspace) > 0 {
		w.r.Lost(loss.Warning, "kmn.transformNotExpressible", loss.Where{Path: "/transforms/backspace"},
			"backspace transforms are not written (Keyman's backspace removes one character)")
	}
	strVars, setVars := map[string]bool{}, map[string]bool{}
	for _, v := range w.l.Variables {
		switch v.Type {
		case "string":
			strVars[v.ID] = true
		case "set":
			if elems, ok := setElements(v.Value); ok {
				setVars[v.ID] = true
				var items []kmn.Item
				for _, e := range elems {
					items = append(items, textItem(e))
				}
				name := "set_" + v.ID
				w.stores[v.ID] = name
				w.f.Stores = append(w.f.Stores, &kmn.Store{Name: name, Items: items})
			}
		}
	}
	value := func(id string) string {
		if v := w.variable(id); v != nil {
			return v.Value
		}
		return ""
	}
	prev := w.main
	n := 0
	for gi, g := range t.Simple {
		path := fmt.Sprintf("/transforms/simple/%d", gi)
		if len(g.Reorders) > 0 {
			w.r.Lost(loss.Warning, "kmn.transformNotExpressible", loss.Where{Path: path}, "reorders are not written")
			continue
		}
		grp := &kmn.Group{Name: fmt.Sprintf("transforms%d", n+1)}
		seen := newPatSeen()
		for ti, tr := range g.Transforms {
			tp := fmt.Sprintf("%s/transforms/%d", path, ti)
			from, ok1 := parsePattern(tr.From, true, strVars, setVars, value)
			to := []patItem{}
			ok2 := true
			if tr.To != nil {
				to, ok2 = parsePattern(*tr.To, false, strVars, setVars, value)
			}
			if !ok1 || !ok2 || len(from) == 0 {
				w.r.Lost(loss.Warning, "kmn.transformNotExpressible", loss.Where{Path: tp},
					"transform %q is outside the pattern subset a Keyman rule holds (coverage/kmn.md §5)", tr.From)
				continue
			}
			if seen.shadowed(from) {
				continue // an earlier transform always matches first: this one is never used (exact to drop)
			}
			if seen.reorders(from) {
				w.r.Lost(loss.Warning, "kmn.transformOrderChanged", loss.Where{Path: tp},
					"Keyman tries longer contexts first: transform %q may now win over an earlier one", tr.From)
			}
			seen.add(from)
			ctx, groupPos, ok := w.contextItems(from)
			out, ok3 := w.outputItems(to, groupPos)
			if !ok || !ok3 {
				w.r.Lost(loss.Warning, "kmn.transformNotExpressible", loss.Where{Path: tp},
					"transform %q refers to a group it does not capture", tr.From)
				continue
			}
			grp.Rules = append(grp.Rules, &kmn.Rule{Context: ctx, Output: out})
		}
		if len(grp.Rules) == 0 {
			continue
		}
		n++
		use := kmn.Item{Kind: kmn.ItemFunc, Text: "use", Args: []string{grp.Name}}
		prev.Rules = append(prev.Rules, &kmn.Rule{Kind: kmn.RuleMatch, Output: []kmn.Item{use}})
		if prev != w.main {
			prev.Rules = append(prev.Rules, &kmn.Rule{Kind: kmn.RuleNoMatch, Output: []kmn.Item{use}})
		}
		w.f.Groups = append(w.f.Groups, grp)
		prev = grp
	}
}

// setElements splits a set variable's value into its elements; ok is false when one is not a single character
// (a Keyman store holds characters).
func setElements(v string) ([]string, bool) {
	var out []string
	for _, f := range strings.Fields(v) {
		e := model.DecodeEscapes(f)
		if len([]rune(e)) != 1 {
			return nil, false
		}
		out = append(out, e)
	}
	return out, len(out) > 0
}

// contextItems writes a from pattern as a rule context; groupPos gives the context position (1-based) of each
// capture group.
func (w *writer) contextItems(from []patItem) ([]kmn.Item, map[int]int, bool) {
	var out []kmn.Item
	groupPos := map[int]int{}
	pos := 0
	for _, it := range from {
		switch {
		case it.text != "":
			for _, c := range it.text {
				out = append(out, textItem(string(c)))
				pos++
			}
		case it.marker != "":
			out = append(out, w.dkItem("marker:"+it.marker))
			pos++
		case it.set != "":
			out = append(out, kmn.Item{Kind: kmn.ItemFunc, Text: "any", Args: []string{w.stores[it.set]}})
			pos++
			groupPos[it.group] = pos
		}
	}
	return out, groupPos, true
}

func (w *writer) outputItems(to []patItem, groupPos map[int]int) ([]kmn.Item, bool) {
	var out []kmn.Item
	for _, it := range to {
		switch {
		case it.text != "":
			out = append(out, textItem(it.text))
		case it.marker != "":
			out = append(out, w.dkItem("marker:"+it.marker))
		case it.group > 0:
			p, ok := groupPos[it.group]
			if !ok {
				return nil, false
			}
			if it.set == "" {
				out = append(out, kmn.Item{Kind: kmn.ItemFunc, Text: "context", Args: []string{fmt.Sprint(p)}})
			} else {
				out = append(out, kmn.Item{Kind: kmn.ItemFunc, Text: "index", Args: []string{w.stores[it.set], fmt.Sprint(p)}})
			}
		}
	}
	return out, true
}

func patLen(p []patItem) int {
	n := 0
	for _, it := range p {
		if it.text != "" {
			n += len([]rune(it.text))
		} else {
			n++
		}
	}
	return n
}

// patSeen keeps what the earlier transforms of a group need for shadowed and reorders.
type patSeen struct {
	literals map[string]bool
	minAll   int // shortest earlier pattern
	minSet   int // shortest earlier pattern that is not literal
}

func newPatSeen() *patSeen { return &patSeen{literals: map[string]bool{}, minAll: -1, minSet: -1} }

func (s *patSeen) add(p []patItem) {
	n := patLen(p)
	if t, ok := literal(p); ok {
		s.literals[t] = true
	} else if s.minSet < 0 || n < s.minSet {
		s.minSet = n
	}
	if s.minAll < 0 || n < s.minAll {
		s.minAll = n
	}
}

// shadowed: an earlier literal pattern is a suffix of this literal one, so the earlier always matches first.
func (s *patSeen) shadowed(p []patItem) bool {
	t, ok := literal(p)
	if !ok {
		return false
	}
	r := []rune(t)
	for i := range r {
		if s.literals[string(r[i:])] {
			return true
		}
	}
	return false
}

// reorders: this pattern is longer than an earlier one, one of the two not literal, so Keyman's longest-first
// order may differ from the file's first-match order.
func (s *patSeen) reorders(p []patItem) bool {
	n := patLen(p)
	if _, lit := literal(p); lit {
		return s.minSet >= 0 && n > s.minSet
	}
	return s.minAll >= 0 && n > s.minAll
}

// --- touch ---

// kmLayerID is the Keyman id of a touch layer: modifier layers by their modifiers, base as default.
func kmLayerID(ly *model.TouchLayer) string {
	if len(ly.Modifiers) > 0 && len(ly.Modifiers[0]) > 0 && !ly.Modifiers[0].IsOther() {
		m := ly.Modifiers[0]
		if len(m) == 1 && m[0] == "caps" {
			return "caps"
		}
		names := map[string]string{"ctrlL": "leftctrl", "ctrlR": "rightctrl", "ctrl": "ctrl", "altL": "leftalt",
			"altR": "rightalt", "alt": "alt", "shift": "shift"}
		var parts []string
		for _, c := range []string{"ctrlL", "ctrlR", "ctrl", "altL", "altR", "alt", "shift"} {
			if m.Has(c) {
				parts = append(parts, names[c])
			}
		}
		if len(parts) == len(m) {
			return strings.Join(parts, "-")
		}
	}
	if ly.ID == "base" {
		return "default"
	}
	return ly.ID
}

func (w *writer) tName(keyID string) string {
	if n, ok := w.kids[keyID]; ok {
		return n
	}
	var b strings.Builder
	for _, c := range keyID {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteString(fmt.Sprintf("x%X_", c))
		}
	}
	n := "T_" + b.String()
	base := n
	for i := 2; w.tnames[strings.ToUpper(n)]; i++ {
		n = fmt.Sprintf("%s_%d", base, i)
	}
	w.tnames[strings.ToUpper(n)] = true
	w.kids[keyID] = n
	return n
}

func (w *writer) touch(withRules bool) *keymantouch.Layout {
	out := &keymantouch.Layout{}
	type pick struct {
		set *model.TouchLayerSet
		i   int
	}
	byClass := map[string]pick{}
	for i, s := range w.l.Touch {
		path := fmt.Sprintf("/touch/%d", i)
		class := s.DeviceClass
		if class == "" {
			class = "phone"
			if s.MinDeviceWidth >= 90 {
				class = "tablet"
			}
			w.r.Lost(loss.Accepted, "general.deviceClassDerived", loss.Where{Path: path}, "device class %s", class)
		}
		if s.Orientation != "" {
			w.r.Lost(loss.Warning, "keymantouch.setNotExpressible", loss.Where{Path: path},
				"a Keyman touch layout has no orientation: the set is written for both")
		}
		if p, ok := byClass[class]; ok {
			keep := p
			if s.MinDeviceWidth < p.set.MinDeviceWidth {
				keep = pick{s, i}
			}
			drop := p.i
			if keep.i == p.i {
				drop = i
			}
			w.r.Lost(loss.Warning, "keymantouch.setNotExpressible", loss.Where{Path: fmt.Sprintf("/touch/%d", drop)},
				"a second %s set: Keyman has one layout per device class", class)
			byClass[class] = keep
			continue
		}
		byClass[class] = pick{s, i}
	}
	for _, class := range []string{"phone", "tablet"} {
		p, ok := byClass[class]
		if !ok {
			continue
		}
		pl := w.platform(p.set, fmt.Sprintf("/touch/%d", p.i), withRules)
		if class == "phone" {
			out.Phone = pl
		} else {
			out.Tablet = pl
		}
	}
	return out
}

func (w *writer) platform(s *model.TouchLayerSet, path string, withRules bool) *keymantouch.Platform {
	pl := &keymantouch.Platform{}
	ids := map[string]string{}
	for _, ly := range s.Layers {
		ids[ly.ID] = kmLayerID(ly)
	}
	var symbol string // the first layer that is not a modifier layer and not base (the system row's 123 key)
	for _, ly := range s.Layers {
		if ly.ID != "base" && layerModifiers(ids[ly.ID]) == nil && symbol == "" {
			symbol = ly.ID
		}
	}
	geometry := false
	capsLayer := false
	for _, ly := range s.Layers {
		for _, c := range layerModifiers(ids[ly.ID]) {
			if c == "caps" {
				capsLayer = true
			}
		}
	}
	for li, ly := range s.Layers {
		kl := &keymantouch.Layer{ID: ids[ly.ID]}
		if len(ly.RowHeights) > 0 {
			geometry = true
		}
		mods := layerModifiers(kl.ID)
		var kmods []string
		for _, c := range sortComps(append([]string(nil), mods...)) {
			kmods = append(kmods, kmnMods[c])
		}
		if capsLayer && !strings.Contains(strings.Join(kmods, " "), "CAPS") {
			kmods = append([]string{"NCAPS"}, kmods...) // kmc wants every rule of a key to name Caps Lock (KM020AD)
		}
		for ri, row := range ly.Rows {
			kr := &keymantouch.Row{ID: keymantouch.Number(ri + 1)}
			for ki, id := range row {
				k := w.l.Keys[id]
				if k == nil {
					k, _ = model.ImpliedKey(id)
				}
				if k == nil {
					continue
				}
				if k.Stretch {
					geometry = true
				}
				kp := fmt.Sprintf("%s/layers/%d/rows/%d/%d", path, li, ri, ki)
				kk := w.touchKey(id, k, kmods, ids, ly.ReturnLayerID, kp, withRules, false)
				kr.Keys = append(kr.Keys, kk)
			}
			kl.Rows = append(kl.Rows, kr)
		}
		if s.SystemRow != nil && *s.SystemRow {
			kl.Rows = append(kl.Rows, w.systemRow(ly, ids, symbol, len(kl.Rows)+1))
		}
		pl.Layers = append(pl.Layers, kl)
	}
	if geometry {
		w.r.Lost(loss.Warning, "keymantouch.geometryDropped", loss.Where{Path: path}, "rowHeights and stretch are not written")
	}
	return pl
}

func (w *writer) systemRow(ly *model.TouchLayer, ids map[string]string, symbol string, n int) *keymantouch.Row {
	sp := func(v float64) *keymantouch.Number { x := keymantouch.Number(v); return &x }
	label := func(s string) *string { return &s }
	row := &keymantouch.Row{ID: keymantouch.Number(n)}
	row.Keys = append(row.Keys, &keymantouch.Key{ID: "K_LOPT", Text: label("*Menu*"), Sp: sp(1)})
	if symbol != "" {
		if ly.ID == symbol {
			row.Keys = append(row.Keys, &keymantouch.Key{ID: "K_NUMERALS", Text: label("ABC"), Sp: sp(1), NextLayer: "default"})
		} else {
			row.Keys = append(row.Keys, &keymantouch.Key{ID: "K_NUMERALS", Text: label("123"), Sp: sp(1), NextLayer: ids[symbol]})
		}
	}
	row.Keys = append(row.Keys, &keymantouch.Key{ID: "K_SPACE", Text: label(""), Width: sp(500)},
		&keymantouch.Key{ID: "K_ENTER", Text: label("*Enter*"), Sp: sp(1)})
	return row
}

// label is a key's cap text: its displays entry (by key id, then by output), the dead key's display or spacing,
// else its output.
func (w *writer) label(id string, k *model.Key) string {
	if d := w.l.Displays; d != nil {
		for _, e := range d.Entries {
			if e.KeyID == id {
				return e.Display.TextOf()
			}
		}
		if k.Output != nil {
			for _, e := range d.Entries {
				if e.Output != nil && e.Output.TextOf() == k.Output.TextOf() {
					return e.Display.TextOf()
				}
			}
		}
	}
	if k.DeadKey != "" {
		if d := w.l.DeadKeys[k.DeadKey]; d != nil {
			if d.Display != nil {
				return d.Display.TextOf()
			}
			return textOf(d.Spacing.UTF16())
		}
	}
	if k.Output != nil {
		return k.Output.TextOf()
	}
	if k.LayerID != "" {
		return k.LayerID
	}
	return ""
}

func (w *writer) touchKey(id string, k *model.Key, kmods []string, ids map[string]string, ret, path string, withRules, sub bool) *keymantouch.Key {
	num := func(v float64) *keymantouch.Number { x := keymantouch.Number(v); return &x }
	kk := &keymantouch.Key{}
	if k.Width != nil && *k.Width != 1 {
		kk.Width = num(math.Round(*k.Width*10000) / 100)
	}
	if k.Gap {
		kk.Sp = num(10)
		return kk
	}
	lbl := w.label(id, k)
	switch {
	case k.Function != "" && functionK[k.Function] != "" && (k.Output == nil || k.Function == "space"):
		kk.ID = functionK[k.Function]
		l := functionLabel[k.Function]
		if k.Function == "space" {
			l = ""
		} else {
			kk.Sp = num(1)
		}
		kk.Text = &l
		if withRules {
			if in := w.keyInput(id, path); !in.none && k.Function != "backspace" {
				w.slots = append(w.slots, slot{mods: kmods, code: kk.ID, in: in, platform: "touch", noRule: k.Function == "space" && in.text == " "})
			} else if k.Function == "backspace" {
				w.slots = append(w.slots, slot{mods: kmods, code: kk.ID, in: input{backspace: true}, platform: "touch", noRule: true})
			}
		}
	case withRules:
		kk.ID = w.tName(id)
		kk.Text = &lbl
		in := w.keyInput(id, path)
		if !in.none {
			w.slots = append(w.slots, slot{mods: kmods, code: kk.ID, in: in})
		}
	default:
		kk.Text = &lbl
		in := w.keyInput(id, path)
		switch {
		case in.dk != "" || hasMarker(in.items):
			w.r.Lost(loss.Warning, "keymantouch.outputNeedsRules", loss.Where{Path: path},
				"key %s: a dead key or marker needs the .kmn rules", id)
			kk.ID = w.tName(id)
		case in.text != "":
			var parts []string
			for _, c := range in.text {
				parts = append(parts, fmt.Sprintf("%04X", c))
			}
			kk.ID = "U_" + strings.Join(parts, "_")
		default:
			kk.ID = w.tName(id)
		}
	}
	if k.Hint != "" {
		kk.Hint = k.Hint
	}
	switch {
	case k.LayerID != "":
		kk.NextLayer = ids[k.LayerID]
		if kk.NextLayer == "" {
			kk.NextLayer = k.LayerID
		}
	case ret != "":
		kk.NextLayer = ids[ret]
	}
	if sub {
		return kk
	}
	for _, s := range k.LongPressKeyIDs {
		sk := w.subKey(s, kmods, ids, ret, path, withRules)
		if sk == nil {
			continue
		}
		if s == k.LongPressDefaultKeyID {
			sk.Default = true
		}
		kk.Sk = append(kk.Sk, sk)
	}
	for _, s := range k.MultiTapKeyIDs {
		if sk := w.subKey(s, kmods, ids, ret, path, withRules); sk != nil {
			kk.Multitap = append(kk.Multitap, sk)
		}
	}
	if fl := w.l.Flicks[k.FlickID]; k.FlickID != "" && fl != nil {
		for _, seg := range fl.Segments {
			if len(seg.Directions) != 1 {
				w.r.Lost(loss.Warning, "keymantouch.flickPathDropped", loss.Where{Path: "/flicks/" + k.FlickID},
					"flick %v has more than one direction", seg.Directions)
				continue
			}
			if sk := w.subKey(seg.KeyID, kmods, ids, ret, path, withRules); sk != nil {
				if kk.Flick == nil {
					kk.Flick = map[string]*keymantouch.Key{}
				}
				kk.Flick[seg.Directions[0]] = sk
			}
		}
	}
	return kk
}

func (w *writer) subKey(id string, kmods []string, ids map[string]string, ret, path string, withRules bool) *keymantouch.Key {
	k := w.l.Keys[id]
	if k == nil {
		k, _ = model.ImpliedKey(id)
	}
	if k == nil || k.Gap {
		return nil
	}
	sk := w.touchKey(id, k, kmods, ids, ret, path, withRules, true)
	sk.Width, sk.Sp = nil, nil
	return sk
}

func hasMarker(items []kmn.Item) bool {
	for _, it := range items {
		if it.Kind == kmn.ItemFunc {
			return true
		}
	}
	return false
}
