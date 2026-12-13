// Package remap is what the targets that send keys instead of characters share (kbl-spec targets/qmk.md §4-§5,
// targets/kanata.md §3-§4, kbl D323): per position and per layer (the base layer and the layers of `layers`) what the
// key does: its own key, a layer key, the host press of targets.hostLayout that types its character, nothing or
// transparent. The targets qmk and kanata turn these cells into keycodes and Kanata actions; every loss is reported
// here under the target's family ("qmk", "kanata").
package remap

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// Kind is what a cell does.
type Kind int

const (
	// Own: the position's own key (rule keycode of the qmk target, the key itself in Kanata).
	Own Kind = iota
	// LayerKey: turns layer Cell.Layer on while held (MO(n), layer-while-held).
	LayerKey
	// Press: sends Cell.Stroke, the host press of Cell.Char.
	Press
	// Nothing: sends nothing (KC_NO, XX): an explicit nothing, a left-out binding of the base layer, or a state the
	// file does not type.
	Nothing
	// Transparent: falls through to the base layer (KC_TRNS, _).
	Transparent
)

// Cell is what one key does in one layer.
type Cell struct {
	Kind   Kind
	Layer  int               // LayerKey: the layer, 1 to 15
	Stroke *model.HostStroke // Press
	Char   rune              // Press: the character typed
}

// Options are what a target gives the plan.
type Options struct {
	// Family is the loss family and the targets.<family> member: "qmk" or "kanata".
	Family string
	// HasKey reports whether a host key (a W3C code value) has a row in the target's position table.
	HasKey func(position string) bool
	// No and Trans are the target's names of nothing and transparent, for messages ("KC_NO", "KC_TRNS").
	No, Trans string
	// OneCharWay is the way through of <family>.outputNotOneCharacter in the file.
	OneCharWay string
}

// Plan is the cells of the positions a target asked for.
type Plan struct {
	// Layers are the layers built above the base layer: targets.<family>.layers, or none by rule layers.
	Layers []*model.RemapLayer
	// LayersRule is true when rule layers decided (the file has no layers member).
	LayersRule bool
	// Cells holds per position one cell per layer: index 0 the base layer, n the layer of Layers[n-1].
	Cells map[string][]Cell
	// NoHardware is true when the file has no hardware layers (<family>.noHardwareLayers).
	NoHardware bool
}

// Build plans the positions ps (each once) of l. It appends its losses to r with their default severities; the
// caller resolves them under the file's policies.
func Build(l *model.Layout, layers *[]*model.RemapLayer, ps []string, opt Options, r *loss.Report) *Plan {
	b := &builder{l: l, opt: opt, r: r, seen: map[string]bool{}}
	return b.run(layers, ps)
}

type builder struct {
	l    *model.Layout
	opt  Options
	r    *loss.Report
	seen map[string]bool
}

func (b *builder) kind(k string) string { return b.opt.Family + "." + k }

// Lost appends a loss of kind (with its default severity) to r and returns it.
func Lost(r *loss.Report, kind, path, format string, args ...any) *loss.Entry {
	sev := loss.Warning
	switch policy.Default(kind) {
	case "error", "fatal":
		sev = loss.Error
	case "accept":
		sev = loss.Accepted
	}
	r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: loss.Where{Path: path},
		Message: fmt.Sprintf(format, args...)})
	return &r.Entries[len(r.Entries)-1]
}

func (b *builder) lost(kind, path, format string, args ...any) *loss.Entry {
	return Lost(b.r, b.kind(kind), path, format, args...)
}

func (b *builder) run(layers *[]*model.RemapLayer, ps []string) *Plan {
	p := &Plan{Cells: map[string][]Cell{}}
	if layers != nil {
		p.Layers = *layers
	} else {
		p.LayersRule = true
	}
	tp := "/targets/" + b.opt.Family
	b.drops()
	if b.l.Hardware == nil || len(b.l.Hardware.Layers) == 0 {
		p.NoHardware = true
		e := b.lost("noHardwareLayers", "/hardware", "the file has no hardware layers: the keyboard types none")
		policy.Way(e, b.opt.Family, "hardware layers", noHardwareAccepted(b.opt.Family))
	}
	b.stateFromHost(p.Layers, tp)
	layerOf := map[string]int{} // position -> first layer it turns on
	for i, rl := range p.Layers {
		for _, k := range rl.Keys {
			if _, ok := layerOf[k]; !ok {
				layerOf[k] = i + 1
			}
		}
	}
	states := make([]model.State, len(p.Layers)+1)
	for i, rl := range p.Layers {
		states[i+1] = StateOf(rl.Modifiers)
	}
	for _, pos := range ps {
		cells := make([]Cell, len(p.Layers)+1)
		// base layer
		base := b.l.Resolve(pos, model.State{})
		if p.NoHardware {
			base = nil
		}
		switch n, isKey := layerOf[pos]; {
		case isKey:
			cells[0] = Cell{Kind: LayerKey, Layer: n}
			if base != nil {
				b.lost("layerKeyBound", b.bindingPath(pos, model.State{}),
					"%s turns layer %d on while held: its binding in the base layer is left out", pos, n)
			}
		case base != nil:
			cells[0] = b.cell(pos, base, model.State{}, 0)
		default:
			cells[0] = Cell{Kind: Own}
		}
		// built layers
		for n := 1; n < len(cells); n++ {
			rl := p.Layers[n-1]
			if contains(rl.Keys, pos) {
				cells[n] = Cell{Kind: Transparent}
				continue
			}
			var bd *model.Binding
			if !p.NoHardware && !rl.Modifiers.IsOther() {
				bd = b.l.Resolve(pos, states[n])
			}
			switch {
			case bd != nil:
				cells[n] = b.cell(pos, bd, states[n], n)
			case base != nil:
				cells[n] = Cell{Kind: Nothing}
			default:
				cells[n] = Cell{Kind: Transparent}
			}
		}
		p.Cells[pos] = cells
	}
	return p
}

func noHardwareAccepted(family string) string {
	if family == "kanata" {
		return "defsrc lists every row of the position table and the base layer sends each key itself"
	}
	return "the base layer holds the keycode of rule keycode for every key, as if nothing were bound"
}

// cell turns the binding bd of position pos in layer n (state s) into a cell; a binding that is left out is
// Nothing in the base layer and Transparent in a built layer.
func (b *builder) cell(pos string, bd *model.Binding, s model.State, n int) Cell {
	out := b.l.Effective(bd)
	left := Cell{Kind: Nothing}
	filler := b.opt.No
	if n > 0 {
		left, filler = Cell{Kind: Transparent}, b.opt.Trans
	}
	where := b.bindingPath(pos, s)
	in := layerName(n)
	if out.DeadKey != "" {
		b.lost("deadKeyNotCompiled", where, "%s%s: dead key %q is left out (%s): the keyboard holds no dead-key state", pos, in, out.DeadKey, filler)
		return left
	}
	runes := []rune(string(utf16.Decode(out.Units)))
	if out.Exact || out.Markers || out.Unresolved != "" || len(runes) > 1 {
		what := fmt.Sprintf("%d characters", len(runes))
		switch {
		case out.Exact:
			what = "code units"
		case out.Markers:
			what = "a marker"
		}
		e := b.lost("outputNotOneCharacter", where, "%s%s types %s, not one character: a key sends one press", pos, in, what)
		policy.Way(e, b.opt.Family, b.opt.OneCharWay, fmt.Sprintf("the binding is left out (%s)", filler))
		return left
	}
	if len(runes) == 0 {
		return Cell{Kind: Nothing} // an explicit nothing: no loss
	}
	c := runes[0]
	t := b.l.Targets
	if t == nil || t.HostLayout == nil {
		if !b.seen["hostLayoutMissing"] {
			b.seen["hostLayoutMissing"] = true
			e := b.lost("hostLayoutMissing", "/targets", "the file has no targets.hostLayout: which host key types %s%s (%q) and every other character is unknown", pos, in, string(c))
			policy.Way(e, b.opt.Family, "targets.hostLayout (the host table; yakbd fills it from the host's layout file with -host)",
				fmt.Sprintf("every binding that types a character is left out (%s in the base layer, %s in the others)", b.opt.No, b.opt.Trans))
		}
		return left
	}
	st := t.HostLayout.Characters[string(c)]
	switch {
	case st == nil:
		e := b.lost("characterNotTypable", where, "%s%s types %q (U+%04X), which targets.hostLayout has no press for", pos, in, string(c), c)
		policy.Way(e, b.opt.Family, fmt.Sprintf("targets.hostLayout.characters[%q] (add its host press, or a host layout that has it)", string(c)),
			fmt.Sprintf("the binding is left out (%s)", filler))
		return left
	case !b.opt.HasKey(st.Position):
		e := b.lost("characterNotTypable", where, "%s%s types %q (U+%04X), whose host key %s has no row in the position table", pos, in, string(c), c, st.Position)
		policy.Way(e, b.opt.Family, fmt.Sprintf("targets.hostLayout.characters[%q] (a host key the table has)", string(c)),
			fmt.Sprintf("the binding is left out (%s)", filler))
		return left
	}
	return Cell{Kind: Press, Stroke: st, Char: c}
}

func layerName(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" in layer %d", n)
}

// bindingPath is the JSON pointer of the binding of pos that s resolves to: the hardware layer that holds it, or
// /hardware.
func (b *builder) bindingPath(pos string, s model.State) string {
	if b.l.Hardware != nil {
		for i, layer := range b.l.Hardware.Layers {
			for _, m := range layer.Modifiers {
				if m.Matches(s) {
					if _, ok := layer.Bindings[pos]; ok {
						return fmt.Sprintf("/hardware/layers/%d/bindings/%s", i, model.Escape(pos))
					}
				}
			}
		}
	}
	return "/hardware"
}

// stateFromHost reports every modifier set of the hardware layers that no built layer builds, once each.
func (b *builder) stateFromHost(layers []*model.RemapLayer, tp string) {
	if b.l.Hardware == nil {
		return
	}
	built := map[string]bool{}
	for _, rl := range layers {
		built[setKey(rl.Modifiers)] = true
	}
	for i, layer := range b.l.Hardware.Layers {
		for j, m := range layer.Modifiers {
			if len(m) == 0 || m.IsOther() || built[setKey(m)] || b.seen["state "+setKey(m)] {
				continue
			}
			b.seen["state "+setKey(m)] = true
			b.lost("stateFromHost", fmt.Sprintf("/hardware/layers/%d/modifiers/%d", i, j),
				"no layer of %s/layers builds the state %v: its modifier keys reach the host, which types what its own layout gives for them",
				tp, []string(m))
		}
	}
}

// drops reports what the targets carry but do not compile (targets/qmk.md §9, targets/kanata.md §7).
func (b *builder) drops() {
	l := b.l
	what := map[string]string{"qmk": "a keymap", "kanata": "a Kanata file"}[b.opt.Family]
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		b.r.Append(entry("general.touchDropped", "/touch", "touch layouts and gestures are not part of "+what))
	}
	if l.Displays != nil {
		b.r.Append(entry("general.displayDropped", "/displays", "displays are not part of "+what))
	}
	if len(l.Tests) > 0 {
		b.r.Append(entry("general.testsDropped", "/tests", "tests are not part of "+what))
	}
	if len(l.Extensions) > 0 || len(l.CLDRSpecial) > 0 {
		b.r.Append(entry("general.extensionDropped", "/extensions", "extensions and CLDR special elements are not part of "+what))
	}
	m := l.Metadata
	if m.Description != "" || len(m.Authors) > 0 || m.Attribution != "" || m.LayoutPattern != "" || m.Indicator != "" ||
		m.License != "" || m.Copyright != "" || m.Organization != "" || m.Draft != "" || m.Provenance != nil ||
		m.Version != "" || len(m.LocalizedNames) > 0 || len(m.Locales) > 0 {
		b.r.Append(entry("general.metadataDropped", "/metadata", "metadata other than the name is not part of "+what))
	}
	if t := l.Transforms; t != nil {
		n := len(t.Simple) + len(t.Backspace)
		if n > 0 {
			b.lost("transformNotCompiled", "/transforms", "%d transforms and reorders are left out: the keys send their own presses", n)
		}
	}
}

func entry(kind, path, msg string) loss.Entry {
	sev := loss.Warning
	switch policy.Default(kind) {
	case "error", "fatal":
		sev = loss.Error
	case "accept":
		sev = loss.Accepted
	}
	return loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: loss.Where{Path: path}, Message: msg}
}

// StateOf is the modifier state a RemapLayer's modifier set types: each component held (left side for ctrl and
// alt), Caps Lock on for caps.
func StateOf(m model.ModifierSet) model.State {
	s := model.State{Custom: map[string]bool{}}
	for _, c := range m {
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
		case "caps":
			s.Caps = true
		case "none", "other":
		default:
			s.Custom[c] = true
		}
	}
	return s
}

func setKey(m model.ModifierSet) string {
	s := append([]string(nil), m...)
	sort.Strings(s)
	return strings.Join(s, "+")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Bound returns the positions that some hardware layer binds, sorted.
func Bound(l *model.Layout) []string {
	set := map[string]bool{}
	if l.Hardware != nil {
		for _, layer := range l.Hardware.Layers {
			for p := range layer.Bindings {
				set[p] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Wrapped returns the host modifiers of a stroke in the order of the wrappers, outermost first: Control, Shift,
// Alt (or AltGr), GUI (targets/qmk.md §5).
func Wrapped(st *model.HostStroke) []string {
	var out []string
	for _, m := range []string{"ctrl", "shift", "alt", "altR", "gui"} {
		if contains(st.Modifiers, m) {
			out = append(out, m)
		}
	}
	return out
}
