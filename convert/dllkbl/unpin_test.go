package dllkbl

import (
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/windows"
	"github.com/yakbd/yakbd-cli/target/windows/build"
)

// compiled builds a .kbl.json example (after edit) with the tool's writer for x64.
func compiled(t *testing.T, example string, edit func(l *model.Layout)) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/kbl-spec/examples/" + example)
	if err != nil {
		t.Fatal(err)
	}
	l, _ := kbljson.Read(b, example)
	if edit != nil {
		edit(l)
	}
	res, r := build.Lower(l, build.Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	dll, cr := windows.Compile(res.DLL, windows.AMD64)
	if dll == nil {
		t.Fatal(cr.Summary())
	}
	return dll
}

func entriesOf(r *loss.Report, code string) []loss.Entry {
	var out []loss.Entry
	for _, e := range r.Entries {
		if e.Code == code {
			out = append(out, e)
		}
	}
	return out
}

// TestImportPinsWhatRulesMiss: an import pins only what the default rules do not give (D296), also without a LANGID,
// so that a person can add a layer without first removing pins; and the version strings every build writes itself
// are not reported as dropped (D298).
func TestImportPinsWhatRulesMiss(t *testing.T) {
	dll := compiled(t, "minimal-qwerty.kbl.json", nil)
	l, r := FromDLL(dll, "kbdmin.dll", Options{})
	if l == nil {
		t.Fatal(r.Summary())
	}
	w := l.Targets.Windows
	if w.Modifiers != nil || w.Tables != nil || w.LocaleFlags != nil || w.KbdVersion != nil || w.ScanCodeTableSize != nil {
		t.Errorf("pins the rules give: %+v", w)
	}
	for id, k := range w.Keys {
		if k.Attributes != nil || k.ScanCodeFlags != nil {
			t.Errorf("keys.%s: %+v", id, k)
		}
	}
	if e := entriesOf(r, "dll.resourceDropped"); len(e) > 0 {
		t.Errorf("version strings reported: %v", e)
	}
	if e := entriesOf(r, "dll.registrationMissing"); len(e) != 1 || e[0].Severity != loss.Warning {
		t.Errorf("no LANGID: %v", e)
	}

	// The person adds AltGr and Shift+AltGr letters that Caps Lock capitalises (CAPLOKALTGR).
	text := func(s string) *model.Binding { return model.TextBinding(s) }
	l.Hardware.Layers = append(l.Hardware.Layers,
		&model.HardwareLayer{ID: "s6", Modifiers: []model.ModifierSet{{"altR"}, {"ctrl", "alt"}}, Bindings: map[string]*model.Binding{"KeyA": text("ā")}},
		&model.HardwareLayer{ID: "s7", Modifiers: []model.ModifierSet{{"shift", "altR"}, {"shift", "ctrl", "alt"}}, Bindings: map[string]*model.Binding{"KeyA": text("Ā")}},
		&model.HardwareLayer{ID: "capsS6", Modifiers: []model.ModifierSet{{"caps", "altR"}, {"caps", "ctrl", "alt"}}, Bindings: map[string]*model.Binding{"KeyA": text("Ā")}},
		&model.HardwareLayer{ID: "capsS7", Modifiers: []model.ModifierSet{{"caps", "shift", "altR"}, {"caps", "shift", "ctrl", "alt"}}, Bindings: map[string]*model.Binding{"KeyA": text("ā")}})
	res, br := build.Lower(l, build.Options{LangIDAtInstall: true})
	if res == nil {
		t.Fatal(br.Summary())
	}
	for _, e := range br.Entries {
		if e.Code == "windows.pinOverridesModel" || e.Code == "windows.capsNotExpressible" {
			t.Errorf("after adding layers: %s", e)
		}
	}
	tb := res.DLL.Tables
	found := false
	for _, ct := range tb.CharTables {
		for _, row := range ct.Rows {
			if row.VK == 'A' {
				found = row.Attributes == windows.CAPLOK|windows.CAPLOKALTGR && row.Chars[tb.Modifiers.ModNumber[6]] == 'ā' && row.Chars[tb.Modifiers.ModNumber[7]] == 'Ā'
			}
		}
	}
	if !found {
		t.Errorf("row A is not CAPLOK|CAPLOKALTGR with ā/Ā in the AltGr columns: %+v", tb.CharTables)
	}
}

// TestImportKeepsColumnOrder: a DLL whose columns are not in the rule's order (Windows' own files put AltGr before
// Ctrl) keeps its modNumber pin, since the order is what VkKeyScanEx searches in (wb §14); its attributes, which the
// rule gives, are still not pinned. The tables rebuild the same.
func TestImportKeepsColumnOrder(t *testing.T) {
	dll := compiled(t, "latin-altgr-deadkeys.kbl.json", func(l *model.Layout) {
		p, _ := build.Pin(l, build.Options{})
		*l = *p
		mn := l.Targets.Windows.Modifiers.ModNumber // states 0, 1, 6, 7 in columns 0-3: put 6 and 7 first
		mn[0], mn[1], mn[6], mn[7] = mn[6], mn[7], mn[0], mn[1]
		l.Targets.Windows.Tables = nil
		for _, k := range l.Targets.Windows.Keys {
			k.Attributes = nil
		}
	})
	orig, _, err := windows.Read(dll)
	if err != nil {
		t.Fatal(err)
	}
	l, r := FromDLL(dll, "kbldemo.dll", Options{LangID: "0409"})
	if l == nil {
		t.Fatal(r.Summary())
	}
	w := l.Targets.Windows
	if w.Modifiers == nil || w.Modifiers.ModNumber == nil {
		t.Errorf("modNumber not pinned: %+v", w.Modifiers)
	}
	for id, k := range w.Keys {
		if k.Attributes != nil {
			t.Errorf("keys.%s.attributes pinned", id)
		}
	}
	res, br := build.Lower(l, build.Options{})
	if res == nil {
		t.Fatal(br.Summary())
	}
	if d := windows.Differences(&orig.Tables, &res.DLL.Tables); len(d) > 0 {
		t.Errorf("tables differ: %v", d)
	}
}
