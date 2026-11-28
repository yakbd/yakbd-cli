// Package kcmkbl converts between Android key character maps (format/kcm) and the format-neutral model
// (kbl-spec coverage/kcm.md): FromKCM imports a .kcm file by the platform's own lookup in each of the build's
// states (target/android/build), ToKCM is the Android build.
package kcmkbl

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/android/build"
	"github.com/yakbd/yakbd-cli/target/android/keycode"
	macbuild "github.com/yakbd/yakbd-cli/target/macos/build"
)

// ToKCM writes a layout as a .kcm file: the Android build, its losses and defaulted choices resolved under the
// file's policies and opt.Policy. Nil data when the build fails.
func ToKCM(l *model.Layout, opt build.Options) ([]byte, *loss.Report) {
	res, r := build.Build(l, opt)
	if res == nil {
		return nil, r
	}
	return kcm.Write(res.KCM), r
}

type importer struct {
	f    *kcm.File
	r    *loss.Report
	name string
}

func (im *importer) lost(kind string, line int, format string, args ...any) {
	sev := loss.Warning
	switch kind {
	case "android.kcmNotOverlay", "android.kcmLabelDropped":
		sev = loss.Accepted
	}
	im.r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: loss.Where{File: im.name, Line: line},
		Message: fmt.Sprintf(format, args...)})
}

// both reports a build state with both Control keys or both Alt keys held: a modifier set cannot say it, so the
// import leaves those states to nothing (coverage/kcm.md §4).
func both(s int) bool {
	return s&build.StCtrlL != 0 && s&build.StCtrlR != 0 || s&build.StAltL != 0 && s&build.StAltR != 0
}

// setOf is the modifier set of a build state.
func setOf(s int) model.ModifierSet {
	set := model.ModifierSet{}
	for i, c := range []string{"shift", "caps", "ctrlL", "ctrlR", "altL", "altR"} {
		if s&(1<<i) != 0 {
			set = append(set, c)
		}
	}
	return set
}

// generated reports the fallback lines the Android build adds itself (target/android/build).
func generated(kc string, b kcm.Behavior) bool {
	switch {
	case kc == "SPACE" && (b.Fallback == "SEARCH" || b.Fallback == "LANGUAGE_SWITCH"):
		return true
	case strings.HasPrefix(kc, "NUMPAD_") && b.Fallback != "" && b.Char == 0:
		return true
	}
	return false
}

// FromKCM imports a key character map. name is the file name (its base name without .kcm names the layout).
func FromKCM(f *kcm.File, name string) (*model.Layout, *loss.Report) {
	im := &importer{f: f, r: &loss.Report{}, name: name}
	base := strings.TrimSuffix(name, ".kcm")
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	if f.Type != "OVERLAY" {
		im.lost("android.kcmNotOverlay", 1, "the file is a base map (type %s), not a layout overlay; imported as an overlay", f.Type)
	}
	at := &model.AndroidTarget{Keys: map[string]*model.AndroidKey{}}
	l := &model.Layout{Kbl: model.FormatVersion, Positions: map[string]*model.Position{}}
	pin := func(p string) *model.AndroidKey {
		if at.Keys[p] == nil {
			at.Keys[p] = &model.AndroidKey{}
		}
		return at.Keys[p]
	}
	// positions of the map lines: scan code -> key code
	posOf := map[string]string{} // key code -> position
	remapped := map[int]bool{}
	for _, m := range f.Maps {
		if m.Usage {
			im.lost("android.kcmUsageMapDropped", m.Line, "map key usage 0x%x %s: HID usages have no place in a layout file", m.Code, m.KeyCode)
			continue
		}
		remapped[m.Code] = true
		kc := "KEYCODE_" + m.KeyCode
		p := fmt.Sprintf("Scan%d", m.Code)
		row, inTable := keycode.ForScanCode(m.Code)
		if inTable {
			p = row.Position
		} else {
			sc := m.Code
			pin(p).ScanCode = &sc
		}
		if !inTable || row.KeyCode != kc {
			pin(p).KeyCode = kc
		}
		if _, taken := posOf[kc]; !taken {
			posOf[kc] = p
		}
		l.Positions[p] = &model.Position{}
	}
	positionOf := func(code string) string {
		kc := "KEYCODE_" + code
		if p, ok := posOf[kc]; ok {
			return p
		}
		if row, ok := keycode.ForKeyCode(kc); ok && row.Generic == kc && !remapped[row.ScanCode] {
			posOf[kc] = row.Position
			return row.Position
		}
		p := kc
		pin(p).KeyCode = kc
		posOf[kc] = p
		return p
	}
	// the cells of every key, by the platform's lookup
	type keyCells struct {
		pos   string
		cells [build.States]uint16
	}
	var keys []keyCells
	dead := map[uint16]bool{}
	for _, k := range f.Keys {
		p := positionOf(k.KeyCode)
		l.Positions[p] = &model.Position{}
		kc := keyCells{pos: p}
		numLock := false
		var nl uint16
		for _, line := range k.Lines {
			for _, n := range line.Names {
				if n == "label" || n == "number" {
					continue
				}
				m, _ := kcm.ParseModifier(n)
				if m == kcm.MetaNumLockOn && line.Behavior.Char != 0 && k.Char(0) == 0 {
					numLock, nl = true, line.Behavior.Char
				}
			}
		}
		fallback := false
		for _, b := range k.Behaviors() {
			if (b.Fallback != "" || b.Replace != "") && !generated(k.KeyCode, b.Behavior) {
				fallback = true
			}
		}
		if fallback {
			im.lost("android.kcmFallbackDropped", k.Line, "key %s: fallback and replace key codes are not imported", k.KeyCode)
		}
		dropped := false
		for s := 0; s < build.States; s++ {
			c := k.Char(build.Meta(s))
			if both(s) {
				if c != 0 {
					dropped = true
				}
				continue
			}
			kc.cells[s] = c
			if numLock {
				continue
			}
			// the right Shift key, and every modifier the build does not know, must not change what the key types
			if s&build.StShift != 0 && k.Char(build.Meta(s)&^kcm.MetaShiftLeftOn|kcm.MetaShiftRightOn) != c {
				dropped = true
			}
			if k.Char(build.Meta(s)|kcm.MetaMetaLeftOn) != 0 {
				dropped = true // the build gives nothing with Meta held
			}
			for _, extra := range []int32{kcm.MetaSymOn, kcm.MetaFunctionOn, kcm.MetaNumLockOn, kcm.MetaScrollLockOn} {
				if k.Char(build.Meta(s)|extra) != c {
					dropped = true
				}
			}
		}
		if numLock {
			kc.cells = [build.States]uint16{}
			kc.cells[0] = nl
			t := true
			l.Positions[p] = &model.Position{NumLock: &t}
		}
		if dropped {
			im.lost("android.kcmModifierDropped", k.Line, "key %s types something with right Shift, Meta, Sym, Fn, Num Lock, Scroll Lock or both Control or both Alt keys that the layout file cannot hold: those behaviours are not imported", k.KeyCode)
		}
		hasNumber := false
		for _, line := range k.Lines {
			for _, n := range line.Names {
				hasNumber = hasNumber || n == "number"
			}
		}
		if lb := k.Label(); hasNumber || lb != 0 && lb != labelOf(kc.cells[0]) {
			im.lost("android.kcmLabelDropped", k.Line, "key %s: the label and number are not imported (a build derives the label from the base character; Android derives the number)", k.KeyCode)
		}
		for _, c := range kc.cells {
			if kcm.IsCombining(c) {
				dead[c] = true
			}
		}
		keys = append(keys, kc)
	}
	// layers: the states grouped by what all keys type in them
	groups := map[string][]int{}
	var order []string
	for s := 0; s < build.States; s++ {
		if both(s) {
			continue
		}
		var sig strings.Builder
		any := false
		for _, k := range keys {
			fmt.Fprintf(&sig, "%s=%04x;", k.pos, k.cells[s])
			if k.cells[s] != 0 {
				any = true
			}
		}
		if !any {
			continue
		}
		key := sig.String()
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], s)
	}
	l.Hardware = &model.Hardware{}
	for _, g := range order {
		states := groups[g]
		layer := &model.HardwareLayer{Bindings: map[string]*model.Binding{}}
		for _, s := range states {
			layer.Modifiers = append(layer.Modifiers, setOf(s))
		}
		for _, k := range keys {
			c := k.cells[states[0]]
			switch {
			case c == 0:
			case kcm.IsCombining(c):
				layer.Bindings[k.pos] = &model.Binding{Kind: model.BindDeadKey, DeadKey: deadID(c)}
			default:
				layer.Bindings[k.pos] = model.TextBinding(string(rune(c)))
			}
		}
		l.Hardware.Layers = append(l.Hardware.Layers, layer)
	}
	if len(l.Hardware.Layers) == 0 {
		l.Hardware.Layers = []*model.HardwareLayer{{Modifiers: []model.ModifierSet{{}}, Bindings: map[string]*model.Binding{}}}
	}
	// dead keys: Android's accents with every composition the platform makes
	var combs []int
	for c := range dead {
		combs = append(combs, int(c))
	}
	sort.Ints(combs)
	for _, ci := range combs {
		c := uint16(ci)
		if l.DeadKeys == nil {
			l.DeadKeys = map[string]*model.DeadKey{}
			at.DeadKeys = map[string]*model.AndroidDeadKey{}
		}
		accent := kcm.AccentOf(c)
		dk := &model.DeadKey{Spacing: model.TextOrUnits{Text: string(rune(accent))}}
		entries := [][2]uint16{{' ', accent}, {accent, accent}}
		entries = append(entries, kcm.Compositions(c)...)
		sort.Slice(entries, func(i, j int) bool { return entries[i][0] < entries[j][0] })
		for _, e := range entries {
			dk.Entries = append(dk.Entries, model.DeadKeyEntry{Base: model.Value{Kind: model.ValueText, Text: string(rune(e[0]))},
				Result: model.Value{Kind: model.ValueText, Text: string(rune(e[1]))}})
		}
		l.DeadKeys[deadID(c)] = dk
		at.DeadKeys[deadID(c)] = &model.AndroidDeadKey{Accent: string(rune(c))}
	}
	parts := strings.Split(macbuild.Slug(base), "-")
	for i, p := range parts {
		if len(p) > 8 {
			parts[i] = p[:8]
		}
	}
	l.Metadata.ID = "und-x-" + strings.Join(parts, "-")
	l.Metadata.Name = base
	l.Metadata.Provenance = &model.Provenance{Source: name, Format: "kcm"}
	f0 := false
	l.Settings = &model.Settings{CapsLockFallback: &f0, Normalization: "disabled"}
	if ln := build.PackageSlug(base); ln == strings.ToLower(base) {
		at.LayoutName = ln
	}
	if len(at.Keys) == 0 {
		at.Keys = nil
	}
	l.Targets = &model.Targets{Android: at}
	return l, im.r
}

// deadID is the dead-key id of a combining character.
func deadID(c uint16) string { return fmt.Sprintf("u%04x", c) }

// labelOf is the label a build derives (target/android/build).
func labelOf(c uint16) uint16 { return build.Label(c) }
