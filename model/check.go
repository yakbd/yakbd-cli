package model

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/loss"
)

// Check applies the validation rules of SPEC §19 that the schema cannot express. References that do not resolve
// are general.unresolvedReference and overlapping layers general.layerOverlap (both fatal); the other rules have
// their own kinds (D42).
func (l *Layout) Check() *loss.Report {
	c := &checker{l: l, r: &loss.Report{}}
	c.run()
	return c.r
}

type checker struct {
	l *Layout
	r *loss.Report
}

func (c *checker) unresolved(path, format string, args ...any) {
	c.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "general.unresolvedReference",
		Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...)})
}

func (c *checker) diag(code, path, format string, args ...any) {
	kinds := map[string]string{"longPressDefault": "general.longPressDefaultInvalid", "multiTapSelf": "general.multiTapSelf",
		"scanCodeDuplicate": "general.duplicateScanCode", "bindingOnModifier": "general.bindingOnModifier",
		"touchBase": "general.touchBaseMissing", "variableDuplicate": "general.duplicateVariableId",
		"modifierSet": "general.modifierSetInvalid", "rowHeights": "general.rowHeightsMismatch"}
	c.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: kinds[code], Where: loss.Where{Path: path},
		Message: fmt.Sprintf(format, args...)})
}

func (c *checker) key(id, path string) {
	if _, ok := c.l.Keys[id]; ok {
		return
	}
	if _, ok := ImpliedKey(id); ok {
		return
	}
	c.unresolved(path, "key %q is not defined", id)
}

func (c *checker) dead(id, path string) {
	if _, ok := c.l.DeadKeys[id]; !ok {
		c.unresolved(path, "dead key %q is not defined", id)
	}
}

// held checks the modifier component a target names: a held custom component, with alt also altR or alt
// (SPEC §19 item 1).
func (c *checker) held(comp string, alt bool, path string) {
	if alt && (comp == "altR" || comp == "alt") {
		return
	}
	if cm := c.l.CustomModifiers[comp]; cm == nil || cm.Kind != "held" {
		c.unresolved(path, "%q is not a held custom component", comp)
	}
}

func (c *checker) position(id, path string) {
	if _, ok := c.l.Positions[id]; !ok {
		c.unresolved(path, "position %q is not defined", id)
	}
}

func (c *checker) marked(m *MarkedText, path string) {
	if m == nil {
		return
	}
	for _, it := range m.Items {
		if it.Variable == "" {
			continue
		}
		found := false
		for _, v := range c.l.Variables {
			found = found || v.ID == it.Variable && v.Type == "string"
		}
		if !found {
			c.unresolved(path, "string variable %q is not defined", it.Variable)
		}
	}
}

func (c *checker) run() {
	l := c.l
	// Keys and their references.
	for _, id := range sortedIDs(l.Keys) {
		k, path := l.Keys[id], "/keys/"+Escape(id)
		if k.DeadKey != "" {
			c.dead(k.DeadKey, path+"/deadKey")
		}
		c.marked(k.Output, path+"/output")
		if k.FlickID != "" {
			if _, ok := l.Flicks[k.FlickID]; !ok {
				c.unresolved(path+"/flickId", "flick %q is not defined", k.FlickID)
			}
		}
		for _, x := range k.LongPressKeyIDs {
			c.key(x, path+"/longPressKeyIds")
		}
		if k.LongPressDefaultKeyID != "" && !contains(k.LongPressKeyIDs, k.LongPressDefaultKeyID) {
			c.diag("longPressDefault", path, "longPressDefaultKeyId is not in longPressKeyIds")
		}
		for _, x := range k.MultiTapKeyIDs {
			c.key(x, path+"/multiTapKeyIds")
			if x == id {
				c.diag("multiTapSelf", path, "a key in its own multiTapKeyIds")
			}
		}
		if k.LayerID != "" && !c.touchLayer(k.LayerID) {
			c.unresolved(path+"/layerId", "touch layer %q is not defined", k.LayerID)
		}
	}
	for _, id := range sortedIDs(l.Flicks) {
		for i, s := range l.Flicks[id].Segments {
			c.key(s.KeyID, fmt.Sprintf("/flicks/%s/segments/%d", Escape(id), i))
		}
	}
	// Positions: unique scan codes.
	seen := map[string]string{}
	for _, id := range sortedIDs(l.Positions) {
		sc := strings.ToUpper(l.Positions[id].ScanCode)
		if sc == "" {
			continue
		}
		if o, ok := seen[sc]; ok {
			c.diag("scanCodeDuplicate", "/positions/"+id, "scan code %s is also on %s", sc, o)
		}
		seen[sc] = id
	}
	for _, id := range sortedIDs(l.Forms) {
		for _, row := range l.Forms[id].Rows {
			for _, p := range row {
				c.position(p, "/forms/"+Escape(id))
			}
		}
	}
	modPos := map[string]bool{}
	for _, name := range sortedIDs(l.CustomModifiers) {
		for _, p := range l.CustomModifiers[name].Positions {
			c.position(p, "/customModifiers/"+name)
			modPos[p] = true
		}
	}
	// Hardware layers.
	if hw := l.Hardware; hw != nil {
		if hw.FormID != "" {
			if _, ok := l.Forms[hw.FormID]; !ok {
				c.unresolved("/hardware/formId", "form %q is not defined", hw.FormID)
			}
		}
		for i, layer := range hw.Layers {
			path := fmt.Sprintf("/hardware/layers/%d", i)
			for _, m := range layer.Modifiers {
				c.modifierSet(m, path)
			}
			for _, p := range sortedIDs(layer.Bindings) {
				b := layer.Bindings[p]
				c.position(p, path+"/bindings/"+p)
				if modPos[p] {
					c.diag("bindingOnModifier", path+"/bindings/"+p, "position %s operates a modifier and cannot have a binding", p)
				}
				switch b.Kind {
				case BindKey:
					c.key(b.Key, path+"/bindings/"+p)
				case BindDeadKey:
					c.dead(b.DeadKey, path+"/bindings/"+p)
				case BindOutput:
					c.marked(&b.Output, path+"/bindings/"+p)
				case BindUnits:
					c.wholeChars(b.Units, path+"/bindings/"+p)
				}
			}
		}
		c.overlap()
	}
	for i, set := range l.Touch {
		hasBase := false
		inSet := map[string]bool{}
		for _, layer := range set.Layers {
			inSet[layer.ID] = true
		}
		for _, layer := range set.Layers {
			hasBase = hasBase || layer.ID == "base"
			// The pointer names the layer by its index: an id is not a member name of the layers array.
			lp := fmt.Sprintf("/touch/%d/layers/%d", i, slices.Index(set.Layers, layer))
			if layer.RowHeights != nil && len(layer.RowHeights) != len(layer.Rows) {
				c.diag("rowHeights", lp+"/rowHeights", "%d row heights for %d rows", len(layer.RowHeights), len(layer.Rows))
			}
			if r := layer.ReturnLayerID; r != "" && !inSet[r] {
				c.unresolved(lp+"/returnLayerId", "layer %q is not a layer of this touch set", r)
			}
			for ri, row := range layer.Rows {
				for ki, k := range row {
					c.key(k, fmt.Sprintf("/touch/%d/layers/%s", i, layer.ID))
					// a placed key switches to a layer of this set (SPEC §19 item 1, kbl D266)
					if kk := l.Keys[k]; kk != nil && kk.LayerID != "" && !inSet[kk.LayerID] {
						c.unresolved(fmt.Sprintf("%s/rows/%d/%d", lp, ri, ki), "key %q switches to layer %q, which is not a layer of this touch set", k, kk.LayerID)
					}
				}
			}
		}
		if !hasBase {
			c.diag("touchBase", fmt.Sprintf("/touch/%d", i), "a touch layer set needs a layer \"base\"")
		}
	}
	// Dead keys.
	for _, id := range sortedIDs(l.DeadKeys) {
		for i, e := range l.DeadKeys[id].Entries {
			for _, v := range []Value{e.Base, e.Result} {
				if v.Kind == ValueDeadKey {
					c.dead(v.DeadKey, fmt.Sprintf("/deadKeys/%s/entries/%d", Escape(id), i))
				}
			}
		}
	}
	if l.Displays != nil {
		for i, e := range l.Displays.Entries {
			if e.KeyID != "" {
				c.key(e.KeyID, fmt.Sprintf("/displays/entries/%d", i))
			}
		}
	}
	ids := map[string]bool{}
	for i, v := range l.Variables {
		if ids[v.ID] {
			c.diag("variableDuplicate", fmt.Sprintf("/variables/%d", i), "variable id %q twice", v.ID)
		}
		ids[v.ID] = true
	}
	if t := l.Targets; t != nil && t.Windows != nil {
		for _, p := range sortedIDs(t.Windows.Keys) {
			c.position(p, "/targets/windows/keys/"+p)
		}
		for _, d := range sortedIDs(t.Windows.DeadKeys) {
			c.dead(d, "/targets/windows/deadKeys/"+Escape(d))
		}
		for i, tb := range t.Windows.Tables {
			for _, r := range tb.Rows {
				if r.Position != "" {
					c.position(r.Position, fmt.Sprintf("/targets/windows/tables/%d", i))
				}
			}
		}
	}
	if t := l.Targets; t != nil && t.Dof != nil {
		for _, p := range sortedIDs(t.Dof.Keys) {
			c.position(p, "/targets/dof/keys/"+p)
		}
	}
	if t := l.Targets; t != nil && t.Akl != nil {
		for _, p := range sortedIDs(t.Akl.Keys) {
			c.position(p, "/targets/akl/keys/"+p)
		}
	}
	if t := l.Targets; t != nil && t.ChromeOS != nil {
		for _, p := range sortedIDs(t.ChromeOS.Keys) {
			c.position(p, "/targets/chromeos/keys/"+p)
		}
	}
	if t := l.Targets; t != nil && t.MacOS != nil {
		for _, p := range sortedIDs(t.MacOS.Keys) {
			c.position(p, "/targets/macos/keys/"+p)
		}
		for _, d := range sortedIDs(t.MacOS.DeadKeys) {
			c.dead(d, "/targets/macos/deadKeys/"+Escape(d))
		}
		if m := t.MacOS.Modifiers; m != nil && m.Command != "" {
			c.held(m.Command, false, "/targets/macos/modifiers/command")
		}
	}
	if t := l.Targets; t != nil && t.XKB != nil {
		for _, p := range sortedIDs(t.XKB.Keys) {
			c.position(p, "/targets/xkb/keys/"+p)
		}
		for _, d := range sortedIDs(t.XKB.DeadKeys) {
			c.dead(d, "/targets/xkb/deadKeys/"+Escape(d))
		}
		if m := t.XKB.Modifiers; m != nil {
			if m.LevelThree != "" {
				c.held(m.LevelThree, true, "/targets/xkb/modifiers/levelThree")
			}
			if m.LevelFive != "" {
				c.held(m.LevelFive, true, "/targets/xkb/modifiers/levelFive")
			}
		}
	}
	if t := l.Targets; t != nil && t.Android != nil {
		for _, p := range sortedIDs(t.Android.Keys) {
			c.position(p, "/targets/android/keys/"+p)
		}
		for _, d := range sortedIDs(t.Android.DeadKeys) {
			c.dead(d, "/targets/android/deadKeys/"+Escape(d))
		}
	}
	// targets.qmk and targets.kanata name positions of the file (not targets.hostLayout, whose positions are keys of the
	// host; SPEC §19 item 1, format 0.8)
	remap := func(name string, layers *[]*RemapLayer) {
		if layers == nil {
			return
		}
		for i, rl := range *layers {
			c.modifierSet(rl.Modifiers, fmt.Sprintf("/targets/%s/layers/%d/modifiers", name, i))
			for j, p := range rl.Keys {
				c.position(p, fmt.Sprintf("/targets/%s/layers/%d/keys/%d", name, i, j))
			}
		}
	}
	if t := l.Targets; t != nil && t.QMK != nil {
		for i, k := range t.QMK.Keys {
			if k != nil && k.Position != "" {
				c.position(k.Position, fmt.Sprintf("/targets/qmk/keys/%d/position", i))
			}
		}
		remap("qmk", t.QMK.Layers)
	}
	if t := l.Targets; t != nil && t.Kanata != nil {
		for _, p := range sortedIDs(t.Kanata.Keys) {
			c.position(p, "/targets/kanata/keys/"+p)
		}
		remap("kanata", t.Kanata.Layers)
	}
	// targets.keyd.keys name positions, targets.keyd.deadKeys dead keys of the file (SPEC §19 item 1, format 0.13)
	if t := l.Targets; t != nil && t.Keyd != nil {
		for _, p := range sortedIDs(t.Keyd.Keys) {
			c.position(p, "/targets/keyd/keys/"+p)
		}
		for i, d := range t.Keyd.DeadKeys {
			c.dead(d, fmt.Sprintf("/targets/keyd/deadKeys/%d", i))
		}
	}
	// systemRow keyIds name a defined or implied key (SPEC §19 item 1, kbl D266)
	systemRow := func(name string, items []SystemRowItem) {
		for i, it := range items {
			if it.KeyID != "" {
				if _, ok := c.l.Keys[it.KeyID]; !ok {
					if _, ok := ImpliedKey(it.KeyID); !ok {
						c.unresolved(fmt.Sprintf("/targets/%s/systemRow/%d/keyId", name, i), "key %q is not defined", it.KeyID)
					}
				}
			}
		}
	}
	if t := l.Targets; t != nil && t.AndroidIME != nil {
		systemRow("androidime", t.AndroidIME.SystemRow)
	}
	if t := l.Targets; t != nil && t.IOS != nil {
		systemRow("ios", t.IOS.SystemRow)
	}
}

func (c *checker) touchLayer(id string) bool {
	for _, set := range c.l.Touch {
		for _, layer := range set.Layers {
			if layer.ID == id {
				return true
			}
		}
	}
	return false
}

func (c *checker) modifierSet(m ModifierSet, path string) {
	has := map[string]bool{}
	for _, x := range m {
		has[x] = true
		if !Builtin[x] && c.l.CustomModifiers[x] == nil {
			c.unresolved(path, "modifier component %q is not defined", x)
		}
	}
	if has["other"] && len(m) > 1 || has["none"] {
		c.diag("modifierSet", path, "%v: other stands alone and none is written as []", []string(m))
	}
	if has["ctrl"] && (has["ctrlL"] || has["ctrlR"]) || has["alt"] && (has["altL"] || has["altR"]) ||
		has["ctrlL"] && has["ctrlR"] || has["altL"] && has["altR"] {
		c.diag("modifierSet", path, "modifier set %v mixes a component with its sides", []string(m))
	}
}

// overlap checks that no two hardware layers match one state (SPEC §7.3), over every combination of Shift,
// both Controls, both Alts, Caps Lock and the custom components.
func (c *checker) overlap() {
	custom := sortedIDs(c.l.CustomModifiers)
	if len(custom) > 8 {
		return
	}
	n := 6 + len(custom)
	reported := map[[2]int]bool{}
	for mask := 0; mask < 1<<n; mask++ {
		s := State{Shift: mask&1 != 0, CtrlL: mask&2 != 0, CtrlR: mask&4 != 0, AltL: mask&8 != 0, AltR: mask&16 != 0,
			Caps: mask&32 != 0, Custom: map[string]bool{}}
		for i, name := range custom {
			s.Custom[name] = mask&(64<<i) != 0
		}
		first := -1
		for i, layer := range c.l.Hardware.Layers {
			matched := false
			for _, m := range layer.Modifiers {
				matched = matched || m.Matches(s)
			}
			if !matched {
				continue
			}
			if first >= 0 && !reported[[2]int{first, i}] {
				reported[[2]int{first, i}] = true
				c.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "general.layerOverlap",
					Where:   loss.Where{Path: fmt.Sprintf("/hardware/layers/%d", i)},
					Message: fmt.Sprintf("layers %d and %d match the same modifier state", first, i)})
			}
			if first < 0 {
				first = i
			}
		}
	}
}

// wholeChars warns when a CodeUnits value is valid text (SPEC §19 item 6).
func (c *checker) wholeChars(u Units, path string) {
	for i := 0; i < len(u); i++ {
		switch {
		case u[i] >= 0xD800 && u[i] <= 0xDBFF:
			if i+1 >= len(u) || u[i+1] < 0xDC00 || u[i+1] > 0xDFFF {
				return
			}
			i++
		case u[i] >= 0xDC00 && u[i] <= 0xDFFF, u[i] >= 0xF000 && u[i] <= 0xF002:
			return
		}
	}
	c.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "general.codeUnitsAreText", Where: loss.Where{Path: path},
		Message: fmt.Sprintf("CodeUnits %q is valid text; write it as Text", string(utf16.Decode(u)))})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sortedIDs[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
