package build

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/internal/wincheck"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/windows"
)

// The accepted outputs of SPEC §17.3 for the Windows kinds (D315, D316): with the kind accepted the build writes
// correct tables, with the part the loss concerns left out or written as the kind's row says.

var acceptAll = &model.OnLoss{Kinds: map[string]string{"windows.*": "accept"}}

// minimalWith reads examples/minimal-qwerty with edit applied to its JSON.
func minimalWith(t *testing.T, edit func(m map[string]any)) *model.Layout {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	if b, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, "t")
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

func obj(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		n, ok := m[k].(map[string]any)
		if !ok {
			n = map[string]any{}
			m[k] = n
		}
		m = n
	}
	return m
}

func addLayer(m map[string]any, mods [][]string, bindings map[string]any) {
	hw := obj(m, "hardware")
	hw["layers"] = append(hw["layers"].([]any), map[string]any{"modifiers": mods, "bindings": bindings})
}

// lowerBoth lowers l with the default policy (the kind must be an error there) and with every kind accepted.
func lowerBoth(t *testing.T, l *model.Layout, kind string) (*Result, *loss.Report) {
	t.Helper()
	if res, r := Lower(l, Options{}); res != nil || !hasError(r, kind) {
		t.Fatalf("by default %s must be an error:\n%s", kind, r.Summary())
	}
	res, r := Lower(l, Options{Policy: acceptAll})
	if res == nil {
		t.Fatalf("accepted %s still fails:\n%s", kind, r.Summary())
	}
	return res, r
}

func hasError(r *loss.Report, kind string) bool {
	for _, e := range r.Entries {
		if e.Code == kind && e.Severity == loss.Error {
			return true
		}
	}
	return false
}

func types(t *testing.T, tb *windows.Tables, presses ...wincheck.Press) string {
	t.Helper()
	e := &wincheck.Emulator{T: tb}
	var got []uint16
	for _, p := range presses {
		if n, u := e.ToUnicode(p, 0); n > 0 {
			got = append(got, u...)
		}
	}
	return string(utf16.Decode(got))
}

// TestDeadCharacterAccepted: a dead key without a usable dead character (not one unit; the later id of a collision)
// is not written as a dead key: its keys type its spacing text, and entries naming it (as base or result) are left
// out, never the fatal general.unresolvedReference (D316).
func TestDeadCharacterAccepted(t *testing.T) {
	for _, c := range []struct {
		name, kind, spacing string
	}{{"invalid", "windows.deadCharacterInvalid", "ab"}, {"collision", "windows.deadCharacterCollision", "^"}} {
		t.Run(c.name, func(t *testing.T) {
			l := minimalWith(t, func(m map[string]any) {
				obj(m, "positions")["Backquote"] = map[string]any{"scanCode": "29"}
				obj(m, "positions")["Quote"] = map[string]any{"scanCode": "28"}
				addLayer(m, [][]string{{"ctrl", "alt"}}, map[string]any{"KeyQ": map[string]any{"deadKey": "zz"}})
				hw := obj(m, "hardware")["layers"].([]any)[0].(map[string]any)["bindings"].(map[string]any)
				hw["Backquote"] = map[string]any{"deadKey": "hat"}
				hw["Quote"] = map[string]any{"deadKey": "zz"}
				m["deadKeys"] = map[string]any{
					"hat": map[string]any{"spacing": "^", "entries": []any{
						map[string]any{"base": "e", "result": "ê"},
						map[string]any{"base": "a", "result": map[string]any{"deadKey": "zz"}},
						map[string]any{"base": map[string]any{"deadKey": "zz"}, "result": "!"}}},
					"zz": map[string]any{"spacing": c.spacing, "entries": []any{map[string]any{"base": "o", "result": "ø"}}},
				}
			})
			res, r := lowerBoth(t, l, c.kind)
			for _, e := range r.Entries {
				if e.Code == "general.unresolvedReference" {
					t.Errorf("%s", e)
				}
				if e.Code == c.kind && !strings.Contains(e.Message, "targets.windows.deadKeys.zz.character") {
					t.Errorf("the message does not name the pin: %s", e.Message)
				}
			}
			tb := &res.DLL.Tables
			for _, d := range tb.DeadKeys {
				if d.Dead != '^' {
					t.Errorf("entry of dead character %04X: only ^ is a dead key", d.Dead)
				}
				if d.Base == 'a' || d.Composed == 0 || d.Composed == '!' {
					t.Errorf("entry %+v names zz", d)
				}
			}
			if got := types(t, tb, wincheck.Press{VK: 0xDE}); got != c.spacing {
				t.Errorf("Quote types %q, want zz's spacing %q", got, c.spacing)
			}
			if got := types(t, tb, wincheck.Press{VK: 'Q', Mods: []byte{0x11, 0x12}}); got != c.spacing {
				t.Errorf("Ctrl+Alt+Q types %q, want %q", got, c.spacing)
			}
			if got := types(t, tb, wincheck.Press{VK: 0xC0}, wincheck.Press{VK: 'E'}); got != "ê" {
				t.Errorf("^ e types %q", got)
			}
		})
	}
}

// TestTooManyColumnsAccepted: the states past the 15th column get SHFT_INVALID, their layers are left out, and the
// pins hold that ModNumber (D315).
func TestTooManyColumnsAccepted(t *testing.T) {
	l := minimalWith(t, func(m map[string]any) {
		obj(m, "positions")["IntlBackslash"] = map[string]any{"scanCode": "56"}
		obj(m, "positions")["IntlRo"] = map[string]any{"scanCode": "73"}
		m["customModifiers"] = map[string]any{"k1": map[string]any{"kind": "held", "positions": []string{"IntlBackslash"}},
			"k2": map[string]any{"kind": "held", "positions": []string{"IntlRo"}}}
		obj(m, "targets", "windows")["keys"] = map[string]any{"IntlBackslash": map[string]any{"vk": "OEM_102"}, "IntlRo": map[string]any{"vk": "ABNT_C1"}}
		i := 0
		for _, a := range [][]string{{}, {"k1"}, {"k2"}, {"k1", "k2"}} {
			for _, b := range [][]string{{}, {"shift"}, {"ctrl"}, {"ctrl", "shift"}, {"ctrl", "alt"}} {
				mods := append(append([]string{}, a...), b...)
				if len(mods) == 0 || len(mods) == 1 && mods[0] == "shift" { // the file has these layers
					continue
				}
				addLayer(m, [][]string{mods}, map[string]any{"KeyA": string(rune('A' + i))})
				i++
			}
		}
	})
	res, r := lowerBoth(t, l, "windows.tooManyColumns")
	for _, e := range r.Entries {
		if strings.HasPrefix(e.Code, "win.") && e.Severity == loss.Error {
			t.Errorf("%s", e)
		}
	}
	cols := 0
	for _, c := range res.DLL.Tables.Modifiers.ModNumber {
		if c != windows.SHFT_INVALID {
			cols = max(cols, int(c)+1)
			if int(c) >= windows.MaxColumns {
				t.Errorf("column %d", c)
			}
		}
	}
	if cols != windows.MaxColumns {
		t.Errorf("%d columns, want 15", cols)
	}
	for _, c := range res.Pins.Modifiers.ModNumber {
		if c != nil && *c >= windows.MaxColumns {
			t.Errorf("pinned column %d", *c)
		}
	}
	// A pinned file builds the same tables.
	p, pr := Pin(l, Options{})
	if p != nil {
		t.Fatalf("pin must refuse by default:\n%s", pr.Summary())
	}
	if p, pr = Pin(l, Options{Policy: acceptAll}); p == nil {
		t.Fatal(pr.Summary())
	}
	again, ar := Lower(p, Options{Policy: acceptAll})
	if again == nil || !equalBytes(again.DLL.Tables.Modifiers.ModNumber, res.DLL.Tables.Modifiers.ModNumber) {
		t.Errorf("the pinned file builds another ModNumber:\n%s", ar.Summary())
	}
	// The rebuild reports the accepted kind and no default: the pin's nulls stay nulls (D299, D315).
	var kind bool
	for _, e := range ar.Entries {
		if e.Code == "windowsDefault.modNumber" {
			t.Errorf("rebuild of the pinned file: %s", e)
		}
		kind = kind || e.Code == "windows.tooManyColumns"
	}
	if !kind {
		t.Errorf("rebuild of the pinned file has no windows.tooManyColumns:\n%s", ar.Summary())
	}
	// The same with the pin cut after its last column: the states past its end find no column left either.
	mn := p.Targets.Windows.Modifiers.ModNumber
	for len(mn) > 0 && mn[len(mn)-1] == nil {
		mn = mn[:len(mn)-1]
	}
	if len(mn) == len(p.Targets.Windows.Modifiers.ModNumber) {
		t.Fatal("the pin ends with a column; the case needs states past its end")
	}
	p.Targets.Windows.Modifiers.ModNumber = mn
	again, ar = Lower(p, Options{Policy: acceptAll})
	if again == nil || !equalBytes(again.DLL.Tables.Modifiers.ModNumber[:len(mn)], res.DLL.Tables.Modifiers.ModNumber[:len(mn)]) {
		t.Fatalf("the cut pin builds another ModNumber:\n%s", ar.Summary())
	}
	kind = false
	for _, e := range ar.Entries {
		if e.Code == "windowsDefault.modNumber" {
			t.Errorf("rebuild of the cut pin: %s", e)
		}
		kind = kind || e.Code == "windows.tooManyColumns"
	}
	if !kind {
		t.Errorf("rebuild of the cut pin has no windows.tooManyColumns:\n%s", ar.Summary())
	}
}

func equalBytes(a, b []byte) bool { return string(a) == string(b) }

// TestKeyNameSharedAccepted: windows.keyNameShared is a loss kind; accepted, the name of the position with scan code
// 45 is written, whichever position comes first (D315).
func TestKeyNameSharedAccepted(t *testing.T) {
	for _, e0 := range []string{"AE045", "ZE045"} { // before and after NumLock in id order
		l := minimalWith(t, func(m map[string]any) {
			obj(m, "positions")["NumLock"] = map[string]any{"scanCode": "45"}
			obj(m, "positions")[e0] = map[string]any{"scanCode": "E045"}
			obj(m, "targets", "windows", "keys")["NumLock"] = map[string]any{"name": "Num Lock"}
			obj(m, "targets", "windows", "keys")[e0] = map[string]any{"name": "Other"}
		})
		res, r := lowerBoth(t, l, KindKeyNameShared)
		var found bool
		for _, k := range res.DLL.Tables.KeyNamesExt {
			if k.Scan == 0x45 {
				found = true
				if k.Name != "Num Lock" {
					t.Errorf("%s: pKeyNamesExt 45 is %q", e0, k.Name)
				}
			}
		}
		if !found {
			t.Errorf("%s: no pKeyNamesExt 45:\n%s", e0, r.Summary())
		}
	}
}

// TestStringKeyDuplicateAccepted: two keys of one LANGID in different case; accepted, the first in code-point order
// is written and pinned (D315).
func TestStringKeyDuplicateAccepted(t *testing.T) {
	l := minimalWith(t, func(m map[string]any) {
		obj(m, "targets", "windows", "strings")["layoutName"] = map[string]any{"0c09": "lower", "0C09": "upper", "0409": "us"}
	})
	res, r := lowerBoth(t, l, "windows.stringKeyDuplicate")
	var names []string
	for _, s := range res.DLL.Strings {
		if s.ID == windows.StringLayoutName {
			names = append(names, s.Text)
		}
	}
	if strings.Join(names, ",") != "us,upper" && strings.Join(names, ",") != "upper,us" {
		t.Errorf("layout names %v:\n%s", names, r.Summary())
	}
	if ln := res.Pins.Strings.LayoutName; len(ln) != 2 || ln["0C09"] != "upper" {
		t.Errorf("pinned %v", ln)
	}
	if ln := l.Targets.Windows.Strings.LayoutName; len(ln) != 3 {
		t.Errorf("the file's strings changed: %v", ln)
	}
}

// TestRegistrationKLIDAccepted: a klid without langId, or of another LANGID, is left to the installer when
// windows.registrationInvalid is accepted (D316); compile does not check it.
func TestRegistrationKLIDAccepted(t *testing.T) {
	for _, lang := range []string{"", "0409"} {
		l := minimalWith(t, func(m map[string]any) {
			reg := obj(m, "targets", "windows", "registration")
			delete(reg, "langId")
			if lang != "" {
				reg["langId"] = lang
			}
			reg["klid"] = "a0010407"
		})
		if res, r := Lower(l, Options{LangIDAtInstall: true}); res != nil || !hasError(r, "windows.registrationInvalid") {
			t.Fatalf("langId %q: %s", lang, r.Summary())
		}
		res, r := Lower(l, Options{LangIDAtInstall: true, Policy: acceptAll})
		if res == nil || res.Pins.Registration.KLID != "" {
			t.Errorf("langId %q: the klid is kept:\n%s", lang, r.Summary())
		}
	}
}

// TestLockUnmappedAccepted: a custom lock other than the pinned Kana lock; accepted, the DLL is written without the
// lock: no column holds its layer.
func TestLockUnmappedAccepted(t *testing.T) {
	l := minimalWith(t, func(m map[string]any) {
		obj(m, "positions")["IntlBackslash"] = map[string]any{"scanCode": "56"}
		m["customModifiers"] = map[string]any{"lk": map[string]any{"kind": "lock", "positions": []string{"IntlBackslash"}}}
		addLayer(m, [][]string{{"lk"}}, map[string]any{"KeyA": "x"})
	})
	res, _ := lowerBoth(t, l, "windows.lockUnmapped")
	for _, ct := range res.DLL.Tables.CharTables {
		for _, row := range ct.Rows {
			for _, c := range row.Chars {
				if c == 'x' && row.VK == 'A' {
					t.Errorf("the lock's output is in the DLL")
				}
			}
		}
	}
	if got := types(t, &res.DLL.Tables, wincheck.Press{VK: 'A'}); got != "a" {
		t.Errorf("A types %q", got)
	}
}

// TestCapsNotExpressibleAccepted: Caps Lock outputs with AltGr that CAPLOKALTGR cannot give; accepted, the key is
// written without the Caps Lock attribute those outputs need, the other columns as the file says.
func TestCapsNotExpressibleAccepted(t *testing.T) {
	l := minimalWith(t, func(m map[string]any) {
		addLayer(m, [][]string{{"altR"}}, map[string]any{"KeyA": "á"})
		addLayer(m, [][]string{{"caps", "altR"}}, map[string]any{"KeyA": "Z"})
	})
	res, _ := lowerBoth(t, l, "windows.capsNotExpressible")
	for _, ct := range res.DLL.Tables.CharTables {
		for _, row := range ct.Rows {
			if row.VK == 'A' && row.Attributes&windows.CAPLOKALTGR != 0 {
				t.Errorf("A has CAPLOKALTGR")
			}
		}
	}
	if got := types(t, &res.DLL.Tables, wincheck.Press{VK: 'A', Mods: []byte{0x11, 0x12}}); got != "á" {
		t.Errorf("AltGr+A types %q", got)
	}
}

// TestSgcapsDeadKeyAccepted: a key dead in its main row and not in its Caps Lock row; accepted, the DLL is written
// and the entry names the key.
func TestSgcapsDeadKeyAccepted(t *testing.T) {
	l := minimalWith(t, func(m map[string]any) {
		obj(m, "positions")["Backquote"] = map[string]any{"scanCode": "29"}
		obj(m, "hardware")["layers"].([]any)[0].(map[string]any)["bindings"].(map[string]any)["Backquote"] = map[string]any{"deadKey": "hat"}
		obj(m, "hardware")["layers"].([]any)[2].(map[string]any)["bindings"].(map[string]any)["Backquote"] = "X"
		m["deadKeys"] = map[string]any{"hat": map[string]any{"spacing": "^", "entries": []any{map[string]any{"base": "e", "result": "ê"}}}}
	})
	res, r := lowerBoth(t, l, "windows.sgcapsDeadKey")
	for _, e := range r.Entries {
		if e.Code == "windows.sgcapsDeadKey" && e.Where.Path != "/positions/Backquote" {
			t.Errorf("%s", e)
		}
	}
	if got := types(t, &res.DLL.Tables, wincheck.Press{VK: 0xC0}, wincheck.Press{VK: 'E'}); got != "ê" {
		t.Errorf("^ e types %q", got)
	}
}
