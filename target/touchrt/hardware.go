package touchrt

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/model"
)

// HardwareOptions are the target's rules for the physical-key map (docs/touch-runtime.md §6).
type HardwareOptions struct {
	// KeyCode returns the Android key code name of a position ("KEYCODE_A"); ok false for none; fromRule true when a
	// default rule (not a pin) decided it, reported as <Target>Default.keyCode.
	KeyCode func(position string) (code string, fromRule, ok bool)
}

// keyInput is what a press of k feeds in (§3.1): its output, its dead key, or what its function does.
func (c *compiler) keyInput(k *model.Key, path string) *Input {
	switch {
	case k.DeadKey != "":
		return &Input{DeadKey: k.DeadKey}
	case k.Output != nil:
		return textOrBackspace(c.text(*k.Output, path+"/output"))
	}
	switch k.Function {
	case "backspace", "enter", "escape", "nextKeyboard":
		return &Input{Action: k.Function}
	case "space":
		return TextInput(" ")
	case "tab":
		return TextInput("\t")
	}
	return nil
}

// textOrBackspace is a text input, U+0008 alone being the backspace action (SPEC §14.3).
func textOrBackspace(t string) *Input {
	if t == "\b" {
		return &Input{Action: "backspace"}
	}
	return TextInput(t)
}

// bindingInput is the input of a hardware binding (§6, compiler): nil for none.
func (c *compiler) bindingInput(b *model.Binding, path string) *Input {
	switch b.Kind {
	case model.BindText:
		return textOrBackspace(c.nfc(b.Text, path))
	case model.BindOutput:
		return textOrBackspace(c.text(b.Output, path))
	case model.BindUnits:
		s, ok := c.unitsText(b.Units, path)
		if !ok {
			return nil
		}
		return textOrBackspace(s)
	case model.BindDeadKey:
		return &Input{DeadKey: b.DeadKey}
	case model.BindKey:
		k := c.l.Keys[b.Key]
		if k == nil {
			k, _ = model.ImpliedKey(b.Key)
		}
		if k == nil {
			c.unresolved(path, "the key %q does not exist", b.Key)
			return nil
		}
		return c.keyInput(k, "/keys/"+model.Escape(b.Key))
	}
	return nil
}

// hwMods are the modifiers of the map, in the order of a state's mods.
var hwMods = []string{"shift", "caps", "ctrl", "altL", "altR"}

// hardware compiles the physical-key map (§6): every combination of the five modifiers, each position resolved
// by SPEC §9.3 over the widened layers.
func (c *compiler) hardware() (*Hardware, map[string]string) {
	l := c.l
	out := &Hardware{States: []*HardwareState{}}
	codes := map[string]string{}
	if l.Hardware == nil || len(l.Hardware.Layers) == 0 {
		return out, codes
	}
	if s := l.Settings; s != nil {
		if s.CapsLockOffBy == "shift" {
			c.lost(c.kind("settingNotCompiled"), "/settings/capsLockOffBy", "Shift does not turn Caps Lock off: the system keeps Caps Lock")
		}
		if s.BidiMarksOnShiftBackspace != nil && *s.BidiMarksOnShiftBackspace {
			c.lost(c.kind("settingNotCompiled"), "/settings/bidiMarksOnShiftBackspace", "Shift+Backspace does not type bidi marks")
		}
	}
	all, noOther := c.widened()
	var positions []string
	seen := map[string]bool{}
	for _, ly := range l.Hardware.Layers {
		for p := range ly.Bindings {
			if !seen[p] {
				seen[p] = true
				positions = append(positions, p)
			}
		}
	}
	sort.Strings(positions)
	byRule := map[string]string{}
	for _, p := range positions {
		code, fromRule, ok := c.opt.Hardware.KeyCode(p)
		if !ok {
			c.lost(c.kind("keyCodeMissing"), "/positions/"+model.Escape(p), "the position %s has no Android key code: its bindings are not typed by physical keys", p)
			continue
		}
		codes[p] = code
		if fromRule {
			byRule[p] = code
		}
	}
	if len(byRule) > 0 {
		c.defaulted("keyCode", "/targets/android/keys", byRule, "key codes of %d positions from the table of the android target", len(byRule))
	}
	for mask := 0; mask < 32; mask++ {
		st := model.State{Shift: mask&1 != 0, Caps: mask&2 != 0, CtrlL: mask&4 != 0, AltL: mask&8 != 0, AltR: mask&16 != 0}
		ly := all
		if st.CtrlL || st.AltL {
			ly = noOther
		}
		hs := &HardwareState{Mods: []string{}, Keys: map[string]*Input{}}
		for i, m := range hwMods {
			if mask&(1<<i) != 0 {
				hs.Mods = append(hs.Mods, m)
			}
		}
		for _, p := range positions {
			code, ok := codes[p]
			if !ok {
				continue
			}
			b := ly.Resolve(p, st)
			if b == nil {
				continue
			}
			in := c.bindingInput(b, fmt.Sprintf("/hardware/%s/%s", strings.Join(hs.Mods, "+"), model.Escape(p)))
			if in == nil {
				continue
			}
			hs.Keys[code] = in
			if pos := l.Positions[p]; pos != nil && pos.NumLock != nil && *pos.NumLock {
				hs.NumLock = append(hs.NumLock, code)
			}
		}
		if len(hs.Keys) > 0 {
			sort.Strings(hs.NumLock)
			out.States = append(out.States, hs)
		}
	}
	return out, codes
}

// widened returns the layout with its hardware layers as the map sees them: ctrlL/ctrlR widened to ctrl, modifier
// sets with custom components left out; and the same without the ["other"] layer.
func (c *compiler) widened() (*model.Layout, *model.Layout) {
	l := c.l
	var layers, noOther []*model.HardwareLayer
	for i, ly := range l.Hardware.Layers {
		path := fmt.Sprintf("/hardware/layers/%d", i)
		nl := &model.HardwareLayer{ID: ly.ID, Bindings: ly.Bindings}
		other := false
		for _, m := range ly.Modifiers {
			if m.IsOther() {
				other = true
				nl.Modifiers = append(nl.Modifiers, m)
				continue
			}
			var nm model.ModifierSet
			custom := false
			for _, comp := range m {
				switch comp {
				case "ctrlL", "ctrlR":
					if c.once("widen " + path) {
						c.lost(c.kind("sideModifierWidened"), path, "%s is read as either Control key", comp)
					}
					comp = "ctrl"
				case "shift", "ctrl", "alt", "altL", "altR", "caps", "none":
				default:
					custom = true
				}
				if comp != "none" && !nm.Has(comp) {
					nm = append(nm, comp)
				}
			}
			if custom {
				if c.once("custom " + path) {
					c.lost(c.kind("modifierUnmapped"), path, "a modifier set with a custom component is not compiled")
				}
				continue
			}
			nl.Modifiers = append(nl.Modifiers, nm)
		}
		if len(nl.Modifiers) == 0 {
			continue
		}
		layers = append(layers, nl)
		if !other {
			noOther = append(noOther, nl)
		}
	}
	a, b := *l, *l
	a.Hardware = &model.Hardware{Layers: layers}
	b.Hardware = &model.Hardware{Layers: noOther}
	return &a, &b
}

// The rows of rule touchFromHardware (targets/androidime.md §2.2).
var deriveRows = [][]string{
	{"Digit1", "Digit2", "Digit3", "Digit4", "Digit5", "Digit6", "Digit7", "Digit8", "Digit9", "Digit0", "Minus", "Equal"},
	{"KeyQ", "KeyW", "KeyE", "KeyR", "KeyT", "KeyY", "KeyU", "KeyI", "KeyO", "KeyP", "BracketLeft", "BracketRight"},
	{"KeyA", "KeyS", "KeyD", "KeyF", "KeyG", "KeyH", "KeyJ", "KeyK", "KeyL", "Semicolon", "Quote", "Backslash"},
	{"IntlBackslash", "KeyZ", "KeyX", "KeyC", "KeyV", "KeyB", "KeyN", "KeyM", "Comma", "Period", "Slash"},
}

// derive is rule touchFromHardware: one set (systemRow) with the layers base and shift from the hardware states
// without modifiers and with Shift. Keys are named as pin writes them: hw.<layer>.<position>, hw.shift (to the
// shift layer), hw.unshift (back to base), hw.backspace.
func (c *compiler) derive() (*model.TouchLayerSet, map[string]*model.Key) {
	l := c.l
	keys := map[string]*model.Key{}
	one := 1.5
	yes := true
	used := map[*model.HardwareLayer]bool{}
	var layers []*model.TouchLayer
	for _, st := range []struct {
		id    string
		state model.State
	}{{"base", model.State{}}, {"shift", model.State{Shift: true}}} {
		if hl := l.Layer(st.state); hl != nil {
			used[hl] = true
		}
		tl := &model.TouchLayer{ID: st.id}
		for ri, r := range deriveRows {
			var row []string
			for _, p := range r {
				b := l.Resolve(p, st.state)
				if b == nil {
					continue
				}
				k := c.derivedKey(b, fmt.Sprintf("/hardware/%s/%s", st.id, model.Escape(p)))
				if k == nil {
					continue
				}
				id := "hw." + st.id + "." + p
				keys[id] = k
				row = append(row, id)
			}
			if ri == 3 {
				if len(row) == 0 {
					continue
				}
				sh := "hw.shift"
				if st.id == "shift" {
					sh = "hw.unshift"
				}
				row = append(append([]string{sh}, row...), "hw.backspace")
			}
			if len(row) > 0 {
				tl.Rows = append(tl.Rows, row)
			}
		}
		if len(tl.Rows) == 0 {
			continue
		}
		if st.id == "shift" {
			tl.ReturnLayerID = "base"
		}
		layers = append(layers, tl)
	}
	if len(layers) == 0 || layers[0].ID != "base" {
		// no row left: the layer holds the system row only, with the Backspace key in a row above it (D312)
		layers = []*model.TouchLayer{{ID: "base", Rows: [][]string{{"hw.backspace"}}}}
		keys = map[string]*model.Key{}
	}
	keys["hw.backspace"] = &model.Key{Function: "backspace", Width: &one}
	if len(layers) == 2 {
		keys["hw.shift"] = &model.Key{Function: "shift", LayerID: "shift", Width: &one}
		keys["hw.unshift"] = &model.Key{Function: "shift", LayerID: "base", Width: &one}
	} else {
		// no shift layer: the shift key is left out of row 4
		for ri, r := range layers[0].Rows {
			if len(r) > 0 && r[0] == "hw.shift" {
				layers[0].Rows[ri] = r[1:]
			}
		}
	}
	for i, hl := range l.Hardware.Layers {
		if !used[hl] {
			c.lost(c.kind("layerNotDerived"), fmt.Sprintf("/hardware/layers/%d", i), "the hardware layer %s is not on the derived touch keyboard (only the layers without modifiers and with Shift are)", layerName(i, hl))
		}
	}
	return &model.TouchLayerSet{Layers: layers, SystemRow: &yes}, keys
}

// derivedKey is the key of a derived position: the binding's output or dead key.
func (c *compiler) derivedKey(b *model.Binding, path string) *model.Key {
	switch b.Kind {
	case model.BindText:
		t := model.NewText(b.Text)
		return &model.Key{Output: &t}
	case model.BindOutput:
		t := b.Output
		return &model.Key{Output: &t}
	case model.BindUnits:
		s, ok := wellFormed(b.Units)
		if !ok {
			c.lost(c.kind("outputUnencodable"), path, "the code units are not well-formed UTF-16 (a lone surrogate): left out")
			return nil
		}
		t := model.NewText(s)
		return &model.Key{Output: &t}
	case model.BindDeadKey:
		return &model.Key{DeadKey: b.DeadKey}
	case model.BindKey:
		k := c.l.Keys[b.Key]
		if k == nil {
			k, _ = model.ImpliedKey(b.Key)
		}
		if k == nil {
			return nil
		}
		return &model.Key{Output: k.Output, DeadKey: k.DeadKey, Function: k.Function}
	}
	return nil
}

func layerName(i int, hl *model.HardwareLayer) string {
	if hl.ID != "" {
		return fmt.Sprintf("%q", hl.ID)
	}
	return fmt.Sprintf("%d", i)
}
