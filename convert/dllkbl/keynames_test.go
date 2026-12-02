package dllkbl

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/klckbl"
	"github.com/yakbd/yakbd-cli/format/klc"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/windows"
	"github.com/yakbd/yakbd-cli/target/windows/build"
)

// TestNumLockPauseNames: KEYNAME_EXT 45 / pKeyNamesExt 45 names the Num Lock key (scan code 45, reported with the
// extended bit) and KEYNAME 45 / pKeyNames 45 the Pause key (E11D); no position E045 appears, and the built tables
// hold each name at the entry it came from (kbl-spec coverage/windows.md, key names).
func TestNumLockPauseNames(t *testing.T) {
	b, err := os.ReadFile("../../testdata/klc/msklc-style.klc")
	if err != nil {
		t.Fatal(err)
	}
	kf, r := klc.Parse(b, "msklc-style.klc")
	if kf == nil || r.HasErrors() {
		t.Fatalf("parse: %s", r.Summary())
	}
	l, _ := klckbl.FromKLC(kf, "msklc-style.klc")
	check := func(how string, l *model.Layout) {
		t.Helper()
		if p := l.Positions["NumLock"]; p == nil || p.ScanCode != "45" || p.Name != "Num Lock" {
			t.Errorf("%s: NumLock = %+v, want scan code 45 named Num Lock", how, p)
		}
		if p := l.Positions["Pause"]; p == nil || p.ScanCode != "E11D" || p.Name != "Pause" {
			t.Errorf("%s: Pause = %+v, want scan code E11D named Pause", how, p)
		}
		for id, p := range l.Positions {
			if p.ScanCode == "E045" {
				t.Errorf("%s: position %s has scan code E045", how, id)
			}
		}
	}
	check("klc import", l)
	l.Targets.Windows.Registration = &model.Registration{LangID: "0409"}
	res, br := build.Lower(l, build.Options{Policy: rebuildPolicy})
	if res == nil {
		t.Fatalf("build: %s", br.Summary())
	}
	name := func(list []windows.KeyName) string {
		for _, kn := range list {
			if kn.Scan == 0x45 {
				return kn.Name
			}
		}
		return ""
	}
	if n := name(res.DLL.Tables.KeyNames); n != "Pause" {
		t.Errorf("pKeyNames 45 = %q, want Pause", n)
	}
	if n := name(res.DLL.Tables.KeyNamesExt); n != "Num Lock" {
		t.Errorf("pKeyNamesExt 45 = %q, want Num Lock", n)
	}
	dll, cr := windows.Compile(res.DLL, windows.AMD64)
	if dll == nil {
		t.Fatalf("compile: %s", cr.Summary())
	}
	l2, ir := FromDLL(dll, "k.dll", Options{LangID: "0409", KeepKeyboardType: true})
	if l2 == nil {
		t.Fatalf("import: %s", ir.Summary())
	}
	check("DLL import", l2)
	if diffs, _, _ := roundTrip(t, dll, "k.dll"); len(diffs) > 0 {
		t.Errorf("tables differ after the round trip: %v", diffs)
	}

	// A file that names both NumLock and a position E045 (as importers wrote them before kbl D291) is refused.
	l.Positions["scE045"] = &model.Position{ScanCode: "E045", Name: "Num Lock"}
	_, br = build.Lower(l, build.Options{})
	found := false
	for _, e := range br.Entries {
		if e.Code == build.KindKeyNameShared && e.Severity == loss.Error && e.Where.Path == "/positions/scE045/name" {
			found = true
		}
	}
	if !found {
		t.Errorf("a named E045 position is not reported: %s", br.Summary())
	}
}

// TestKeyNameSharedFix: the kbl.keyNameShared entry of a file in the form yakbd 0.6.0 and earlier imported (Pause's
// name on NumLock, Num Lock's on scE045) carries the positions and its repair as JSON Patch operations
// (docs/report-file.md §8); applying them gives a file that builds, with each name at its key.
func TestKeyNameSharedFix(t *testing.T) {
	b, err := os.ReadFile("../../testdata/klc/msklc-style.klc")
	if err != nil {
		t.Fatal(err)
	}
	kf, _ := klc.Parse(b, "msklc-style.klc")
	base, _ := klckbl.FromKLC(kf, "msklc-style.klc")
	base.Targets.Windows.Registration = &model.Registration{LangID: "0409"}
	old := func(edit func(l *model.Layout)) *model.Layout {
		raw, err := json.Marshal(base)
		if err != nil {
			t.Fatal(err)
		}
		var l model.Layout
		if err := json.Unmarshal(raw, &l); err != nil {
			t.Fatal(err)
		}
		l.Positions["NumLock"].Name = "Pause"
		l.Positions["Pause"].Name = ""
		l.Positions["scE045"] = &model.Position{ScanCode: "E045", Name: "Num Lock"}
		if edit != nil {
			edit(&l)
		}
		return &l
	}
	entry := func(l *model.Layout) *loss.Entry {
		t.Helper()
		_, br := build.Lower(l, build.Options{Policy: rebuildPolicy})
		for i, e := range br.Entries {
			if e.Code == build.KindKeyNameShared {
				return &br.Entries[i]
			}
		}
		t.Fatalf("no %s: %s", build.KindKeyNameShared, br.Summary())
		return nil
	}
	ops := func(e *loss.Entry) string {
		raw, _ := json.Marshal(e.Detail["fix"])
		return string(raw)
	}
	cases := []struct {
		name string
		edit func(l *model.Layout)
		want string
	}{
		{"imported", nil, `[{"from":"/positions/NumLock/name","op":"move","path":"/positions/Pause/name"},` +
			`{"from":"/positions/scE045/name","op":"move","path":"/positions/NumLock/name"},{"op":"remove","path":"/positions/scE045"}]`},
		{"Pause named", func(l *model.Layout) { l.Positions["Pause"].Name = "Break" },
			`[{"from":"/positions/scE045/name","op":"move","path":"/positions/NumLock/name"},{"op":"remove","path":"/positions/scE045"}]`},
		{"no Pause", func(l *model.Layout) { delete(l.Positions, "Pause") },
			`[{"op":"add","path":"/positions/Pause","value":{"scanCode":"E11D"}},{"from":"/positions/NumLock/name","op":"move","path":"/positions/Pause/name"},` +
				`{"from":"/positions/scE045/name","op":"move","path":"/positions/NumLock/name"},{"op":"remove","path":"/positions/scE045"}]`},
		{"E045 has a VK", func(l *model.Layout) {
			if l.Targets.Windows.Keys == nil {
				l.Targets.Windows.Keys = map[string]*model.WindowsKey{}
			}
			l.Targets.Windows.Keys["scE045"] = &model.WindowsKey{VK: "NUMLOCK"}
		}, `null`},
	}
	for _, c := range cases {
		l := old(c.edit)
		e := entry(l)
		if got := ops(e); got != c.want {
			t.Errorf("%s: fix = %s, want %s", c.name, got, c.want)
		}
		if p, _ := json.Marshal(e.Detail["positions"]); string(p) != `["NumLock","scE045"]` {
			t.Errorf("%s: positions = %s", c.name, p)
		}
		if c.want == `null` {
			continue
		}
		// Apply the operations to the document and build again.
		raw, _ := json.Marshal(l)
		var doc map[string]any
		_ = json.Unmarshal(raw, &doc)
		for _, op := range e.Detail["fix"].([]map[string]any) {
			at := func(p string) (map[string]any, string) {
				parts := strings.Split(p, "/")[1:]
				m := doc
				for _, k := range parts[:len(parts)-1] {
					m = m[k].(map[string]any)
				}
				return m, parts[len(parts)-1]
			}
			switch op["op"] {
			case "add":
				m, k := at(op["path"].(string))
				m[k] = op["value"]
			case "move":
				fm, fk := at(op["from"].(string))
				m, k := at(op["path"].(string))
				m[k] = fm[fk]
				delete(fm, fk)
			case "remove":
				m, k := at(op["path"].(string))
				delete(m, k)
			}
		}
		raw, _ = json.Marshal(doc)
		var fixed model.Layout
		if err := json.Unmarshal(raw, &fixed); err != nil {
			t.Fatal(err)
		}
		res, br := build.Lower(&fixed, build.Options{Policy: rebuildPolicy})
		if res == nil || br.HasErrors() {
			t.Fatalf("%s: build after the fix: %s", c.name, br.Summary())
		}
		if n := fixed.Positions["NumLock"].Name; n != "Num Lock" {
			t.Errorf("%s: NumLock name %q", c.name, n)
		}
		if _, ok := fixed.Positions["scE045"]; ok {
			t.Errorf("%s: scE045 kept", c.name)
		}
	}
}
