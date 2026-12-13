package dllkbl

import (
	"os"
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
		if p := l.Positions["NumLock"]; p == nil || p.ScanCode != "45" || keyName(l, "NumLock") != "Num Lock" {
			t.Errorf("%s: NumLock = %+v, want scan code 45 named Num Lock", how, p)
		}
		if p := l.Positions["Pause"]; p == nil || p.ScanCode != "E11D" || keyName(l, "Pause") != "Pause" {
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
	l.Positions["scE045"] = &model.Position{ScanCode: "E045"}
	l.Targets.Windows.Keys["scE045"] = &model.WindowsKey{Name: "Num Lock"}
	_, br = build.Lower(l, build.Options{})
	found := false
	for _, e := range br.Entries {
		if e.Code == build.KindKeyNameShared && e.Severity == loss.Error && e.Where.Path == "/targets/windows/keys/scE045/name" {
			found = true
		}
	}
	if !found {
		t.Errorf("a named E045 position is not reported: %s", br.Summary())
	}
}

// keyName is targets.windows.keys.<p>.name.
func keyName(l *model.Layout, p string) string {
	if l.Targets == nil || l.Targets.Windows == nil || l.Targets.Windows.Keys[p] == nil {
		return ""
	}
	return l.Targets.Windows.Keys[p].Name
}
