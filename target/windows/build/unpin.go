package build

import (
	"reflect"
	"slices"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Unpin is the inverse of Pin for an importer (kbl D296): it removes from l's targets.windows every pin of a rule
// (targets/windows.md §1) whose value the rule gives anyway, and keeps the pins the rules do not reproduce. The
// result builds the same DLL as l (tables, strings and version resource) and reports no loss l does not report;
// a group of pins (one member, or one member of every key) whose removal cannot be shown to keep the DLL stays, and
// l is returned unchanged when it does not build. The removed members are listed as JSON pointers.
//
// The pins considered are localeFlags.*, kbdVersion, keyboardType, modifiers.bits, modifiers.modNumber,
// scanCodeTableSize, tables and keys.<p>.vk, .scanCodeFlags and .attributes. Names, strings, versionInfo,
// registration, useTableA, extraRows and the other carried values are data of the file, not results of a rule, and
// stay.
func Unpin(l *model.Layout, opt Options) (*model.Layout, []string) {
	if l.Targets == nil || l.Targets.Windows == nil {
		return l, nil
	}
	opt.LangIDAtInstall = true // a file without a LANGID builds an installer: judge it as one
	ref, rr := Lower(l, opt)
	if ref == nil {
		return l, nil
	}
	// The rules' values with every considered pin removed; those equal to the pinned values go.
	// Without useTableA the rule vk has no table: a file whose keys need their VKs keeps them for this step.
	keepVK := false
	def, _ := Lower(withTarget(l, stripRules(l.Targets.Windows, false)), opt)
	if def == nil {
		keepVK = true
		def, _ = Lower(withTarget(l, stripRules(l.Targets.Windows, true)), opt)
	}
	if def == nil {
		return l, nil
	}
	same := func(w *model.WindowsTarget) bool {
		got, gr := Lower(withTarget(l, w), opt)
		return got != nil && reflect.DeepEqual(got.DLL, ref.DLL) && sameLosses(rr, gr)
	}
	all := func(string) bool { return true }
	w, removed := dropReproduced(l.Targets.Windows, ref.Pins, def.Pins, keepVK, all)
	if len(removed) == 0 {
		return l, nil
	}
	if same(w) {
		return withTarget(l, w), removed
	}
	// A rule's value can depend on another pin (attributes on the columns): keep each group that does not hold alone.
	var groups []string
	for _, p := range removed {
		if g := groupOf(p); !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	var ok []string
	for _, g := range groups {
		if w1, _ := dropReproduced(l.Targets.Windows, ref.Pins, def.Pins, keepVK, func(p string) bool { return groupOf(p) == g }); same(w1) {
			ok = append(ok, g)
		}
	}
	w, removed = dropReproduced(l.Targets.Windows, ref.Pins, def.Pins, keepVK, func(p string) bool { return slices.Contains(ok, groupOf(p)) })
	if len(removed) == 0 || !same(w) {
		return l, nil
	}
	return withTarget(l, w), removed
}

// groupOf is the group of a removed pin: its member, with the key's id replaced by * for keys.<p>.<member>.
func groupOf(p string) string {
	t := strings.Split(p, "/")
	if len(t) == 6 && t[3] == "keys" {
		t[4] = "*"
	}
	return strings.Join(t, "/")
}

func withTarget(l *model.Layout, w *model.WindowsTarget) *model.Layout {
	out := *l
	t := *l.Targets
	t.Windows = w
	out.Targets = &t
	return &out
}

// stripRules is a copy of w without the pins Unpin considers (but keys.<p>.vk when keepVK, and every key name: a
// name is no rule's).
func stripRules(w *model.WindowsTarget, keepVK bool) *model.WindowsTarget {
	c := *w
	c.LocaleFlags, c.KbdVersion, c.KeyboardType, c.ScanCodeTableSize, c.Tables = nil, nil, nil, nil, nil
	if w.Modifiers != nil {
		c.Modifiers = &model.WindowsModifiers{KanaLockComponent: w.Modifiers.KanaLockComponent}
	}
	c.Keys = nil
	for id, k := range w.Keys {
		var nk model.WindowsKey
		if keepVK {
			nk.VK = k.VK
		}
		nk.Name = k.Name
		if nk.VK != "" || nk.Name != "" {
			if c.Keys == nil {
				c.Keys = map[string]*model.WindowsKey{}
			}
			c.Keys[id] = &nk
		}
	}
	return &c
}

// dropReproduced is a copy of w without each considered pin that allow accepts and whose built value (ref) equals
// the rule's (def).
func dropReproduced(w, ref, def *model.WindowsTarget, keepVK bool, allow func(string) bool) (*model.WindowsTarget, []string) {
	c := *w
	var removed []string
	drop := func(pinned bool, a, b any, path ...string) bool {
		p := model.Pointer(append([]string{"targets", "windows"}, path...)...)
		if pinned && allow(p) && reflect.DeepEqual(a, b) {
			removed = append(removed, p)
			return true
		}
		return false
	}
	if w.LocaleFlags != nil && ref.LocaleFlags != nil && def.LocaleFlags != nil {
		f := *w.LocaleFlags
		if drop(f.AltGr != nil, ref.LocaleFlags.AltGr, def.LocaleFlags.AltGr, "localeFlags", "altGr") {
			f.AltGr = nil
		}
		if drop(f.ShiftLock != nil, ref.LocaleFlags.ShiftLock, def.LocaleFlags.ShiftLock, "localeFlags", "shiftLock") {
			f.ShiftLock = nil
		}
		if drop(f.LrmRlm != nil, ref.LocaleFlags.LrmRlm, def.LocaleFlags.LrmRlm, "localeFlags", "lrmRlm") {
			f.LrmRlm = nil
		}
		c.LocaleFlags = &f
		if f == (model.LocaleFlags{}) {
			c.LocaleFlags = nil
		}
	}
	if drop(w.KbdVersion != nil, ref.KbdVersion, def.KbdVersion, "kbdVersion") {
		c.KbdVersion = nil
	}
	if drop(w.KeyboardType != nil, ref.KeyboardType, def.KeyboardType, "keyboardType") {
		c.KeyboardType = nil
	}
	if drop(w.ScanCodeTableSize != nil, ref.ScanCodeTableSize, def.ScanCodeTableSize, "scanCodeTableSize") {
		c.ScanCodeTableSize = nil
	}
	if drop(w.Tables != nil, ref.Tables, def.Tables, "tables") {
		c.Tables = nil
	}
	if m := w.Modifiers; m != nil && ref.Modifiers != nil && def.Modifiers != nil {
		mc := *m
		if drop(m.Bits != nil, ref.Modifiers.Bits, def.Modifiers.Bits, "modifiers", "bits") {
			mc.Bits = nil
		}
		if drop(m.ModNumber != nil, ref.Modifiers.ModNumber, def.Modifiers.ModNumber, "modifiers", "modNumber") {
			mc.ModNumber = nil
		}
		c.Modifiers = &mc
		if mc.Bits == nil && mc.ModNumber == nil && mc.KanaLockComponent == "" {
			c.Modifiers = nil
		}
	}
	if w.Keys != nil {
		c.Keys = map[string]*model.WindowsKey{}
		for _, id := range sortedKeys(w.Keys) {
			k := *w.Keys[id]
			r, d := ref.Keys[id], def.Keys[id]
			if r != nil && d != nil {
				if drop(k.VK != "" && !keepVK, r.VK, d.VK, "keys", id, "vk") {
					k.VK = ""
				}
				if drop(k.ScanCodeFlags != nil, noneIfEmpty(r.ScanCodeFlags), noneIfEmpty(d.ScanCodeFlags), "keys", id, "scanCodeFlags") {
					k.ScanCodeFlags = nil
				}
				if drop(k.Attributes != nil, noneIfEmpty(r.Attributes), noneIfEmpty(d.Attributes), "keys", id, "attributes") {
					k.Attributes = nil
				}
			}
			if k.VK != "" || k.ScanCodeFlags != nil || k.Attributes != nil || k.Name != "" {
				c.Keys[id] = &k
			}
		}
		if len(c.Keys) == 0 {
			c.Keys = nil
		}
	}
	return &c, removed
}

func noneIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

// sameLosses reports whether b has no entry of a code a lacks at a severity above accept, defaults aside.
func sameLosses(a, b *loss.Report) bool {
	var codes []string
	for _, e := range a.Entries {
		codes = append(codes, e.Code)
	}
	for _, e := range b.Entries {
		if e.Class != loss.Defaulted && e.Severity > loss.Accepted && !slices.Contains(codes, e.Code) {
			return false
		}
	}
	return true
}
