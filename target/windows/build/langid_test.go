package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/windows"
)

// noLangID is tiny without registration.langId.
var noLangID = strings.Replace(tiny, `"registration":{"langId":"0409"}`, `"registration":{}`, 1)

func entry(r *loss.Report, code string) *loss.Entry {
	for i := range r.Entries {
		if r.Entries[i].Code == code {
			return &r.Entries[i]
		}
	}
	return nil
}

// TestLangIDAtInstall: without registration.langId a DLL build fails with windows.langIdMissing, while an
// installer build (and validate and pin) builds with the strings under LANG_NEUTRAL and reports the LANGID as
// chosen at install time (kbl D284, targets/windows.md §2, §9).
func TestLangIDAtInstall(t *testing.T) {
	l, r := kbljson.Read([]byte(noLangID), "nolang")
	if l == nil {
		t.Fatal(r.Summary())
	}
	if res, r := Lower(l, Options{}); res != nil || entry(r, "windows.langIdMissing") == nil {
		t.Fatalf("DLL build without langId: %v\n%s", res != nil, r.Summary())
	} else if e := entry(r, "windows.langIdMissing"); !strings.Contains(e.Message, "yakbd installer") || !strings.Contains(e.Message, "(for en: 0409 English (United States),") {
		t.Errorf("message %q does not name the installer", e.Message)
	}
	res, r := Lower(l, Options{LangIDAtInstall: true})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if entry(r, "windows.langIdMissing") != nil {
		t.Error("installer build reports windows.langIdMissing")
	}
	e := entry(r, "windowsDefault.registration")
	if e == nil || e.Detail["langId"] != "atInstall" || !strings.Contains(e.Message, "chosen when the layout is installed") {
		t.Fatalf("registration entry %+v", e)
	}
	for _, s := range res.DLL.Strings {
		if s.Lang != 0 {
			t.Errorf("string %d under %04X, want 0000", s.ID, s.Lang)
		}
	}
	if len(res.DLL.Strings) != 3 {
		t.Errorf("strings %+v, want 1000, 1100 and 1200", res.DLL.Strings)
	}
	reg := res.Pins.Registration
	if reg.LangID != "" || reg.LocaleName != "en" || reg.CustomLanguageName != "en" || reg.LayoutText != "T" {
		t.Errorf("registration %+v: the custom-language values are always resolved without langId", reg)
	}
	if res.Pins.Strings.LayoutName["0000"] != "T" {
		t.Errorf("strings %+v", res.Pins.Strings)
	}

	// pin writes everything but the LANGID; the pinned file keeps only the langId entry of rule registration.
	pinned, r := Pin(l, Options{LangIDAtInstall: true})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	if pinned.Targets.Windows.Registration.LangID != "" {
		t.Error("pin wrote a langId")
	}
	out, wr := kbljson.Write(pinned)
	if out == nil {
		t.Fatal(wr.Summary())
	}
	again, _ := kbljson.Read(out, "pinned")
	res2, r2 := Lower(again, Options{LangIDAtInstall: true})
	if res2 == nil {
		t.Fatal(r2.Summary())
	}
	for _, e := range r2.Entries {
		if e.Class == loss.Defaulted && (e.Code != "windowsDefault.registration" || e.Where.Path != "/targets/windows/registration" || e.Detail["value"] != "atInstall") {
			t.Errorf("pinned file still uses %s at %s: %s", e.Code, e.Where.Path, e.Message)
		}
	}
	a, _ := windows.Compile(res.DLL, windows.AMD64)
	b, _ := windows.Compile(res2.DLL, windows.AMD64)
	if string(a) != string(b) {
		t.Error("the pinned file builds a different DLL")
	}

	// A fully explicit file (windowsDefault.* error) wants every choice in the file.
	strict := &model.OnLoss{Kinds: map[string]string{"windowsDefault.*": "error"}}
	if res, _ := Lower(again, Options{LangIDAtInstall: true, Policy: strict}); res != nil {
		t.Error("windowsDefault.* error: a pinned file without langId builds")
	}
}

// TestLangIDAtInstallChecks: a fixed KLID needs langId; with -accept windows.langIdMissing a DLL build writes the
// strings under 0000 like an installer's.
func TestLangIDAtInstallChecks(t *testing.T) {
	l, _ := kbljson.Read([]byte(strings.Replace(noLangID, `"registration":{}`, `"registration":{"klid":"a0000409"}`, 1)), "klid")
	if res, r := Lower(l, Options{LangIDAtInstall: true}); res != nil || entry(r, "windows.registrationInvalid") == nil {
		t.Fatalf("klid without langId: %s", r.Summary())
	}
	l, _ = kbljson.Read([]byte(noLangID), "nolang")
	res, r := Lower(l, Options{Policy: &model.OnLoss{Kinds: map[string]string{"windows.langIdMissing": "accept"}}})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if len(res.DLL.Strings) != 3 || res.DLL.Strings[2].ID != windows.StringLocaleName || res.DLL.Strings[2].Lang != 0 {
		t.Errorf("strings %+v", res.DLL.Strings)
	}
	// Any policy that applies wins over the DLL build's error (kbl D321): windows.* warning builds the DLL too.
	if res, r := Lower(l, Options{Policy: &model.OnLoss{Kinds: map[string]string{"windows.*": "warning"}}}); res == nil || entry(r, "windows.langIdMissing").Severity != loss.Warning {
		t.Fatalf("windows.* warning: %s", r.Summary())
	}
}

// TestSuppliedWarnings: a file without langId gets one installer.supplies warning (a tool diagnostic, kbl D290) at
// the member, naming what the DLL needs, what the installer takes and how to set it; onLoss does not reach it; a
// file with langId gets none. A DLL build reports the same member as windows.langIdMissing.
func TestSuppliedWarnings(t *testing.T) {
	l, _ := kbljson.Read([]byte(noLangID), "nolang")
	r := SuppliedWarnings(l)
	if len(r.Entries) != 1 {
		t.Fatalf("entries %s", r.Summary())
	}
	e := r.Entries[0]
	if e.Class != loss.Diagnostic || e.Severity != loss.Warning || e.Code != KindSupplied || e.Where.Path != "/targets/windows/registration/langId" {
		t.Errorf("entry %+v", e)
	}
	for _, s := range []string{"fine if the layout should install for whatever keyboard language is active", "keyboard language at install time", "to fix it to one language, or for a bare DLL (yakbd compile), which needs a LANGID", "set targets.windows.registration.langId (for en: 0409", "-langid"} {
		if !strings.Contains(e.Message, s) {
			t.Errorf("message %q lacks %q", e.Message, s)
		}
	}
	l.OnLoss = &model.OnLoss{Default: "accept", Kinds: map[string]string{"*": "error"}}
	policy.Resolve(r, l, "windows", &model.OnLoss{Kinds: map[string]string{"installer.*": "accept"}})
	if r.Entries[0].Severity != loss.Warning {
		t.Error("onLoss changed the diagnostic")
	}
	l, _ = kbljson.Read([]byte(tiny), "tiny")
	if r := SuppliedWarnings(l); len(r.Entries) != 0 {
		t.Errorf("with langId: %s", r.Summary())
	}
	for _, s := range InstallerSupplied {
		if s.Kind == "" || !policy.Known(s.Kind) || policy.Default(s.Kind) != "warning" || DLLFallback[s.Kind] != "error" {
			t.Errorf("%s: DLL kind %q is not a warning loss kind that a DLL build takes as an error", s.Pointer, s.Kind)
		}
	}
}
