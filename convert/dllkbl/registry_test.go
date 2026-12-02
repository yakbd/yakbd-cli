package dllkbl

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/windows"
	"github.com/yakbd/yakbd-cli/target/windows/build"
)

func fakeRegistry(list ...KeyboardLayout) Registry {
	return func() ([]KeyboardLayout, error) { return list, nil }
}

func registryEntry(t *testing.T, r *loss.Report) loss.Entry {
	t.Helper()
	for _, e := range r.Entries {
		if e.Code == "dll.registrationMissing" || e.Code == "dll.registration" {
			return e
		}
	}
	t.Fatalf("no dll.registrationMissing or dll.registration:\n%s", r.Summary())
	return loss.Entry{}
}

// TestRegistryLookup: the import takes langId, layoutText and the custom-language values from the KLID whose
// Layout File names the input file, and only when every such KLID has the same LANGID (kbl D286).
func TestRegistryLookup(t *testing.T) {
	b, err := os.ReadFile("../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	src, _ := kbljson.Read(b, "minimal")
	res, r := build.Lower(src, build.Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	dll, cr := windows.Compile(res.DLL, windows.AMD64)
	if dll == nil {
		t.Fatal(cr.Summary())
	}
	da := KeyboardLayout{KLID: "00000406", LayoutFile: "KBDDA.DLL", LayoutText: "Danish"}
	reg := func(t *testing.T, name string, opt Options) (*model.Registration, loss.Entry) {
		t.Helper()
		l, r := FromDLL(dll, name, opt)
		if l == nil {
			t.Fatal(r.Summary())
		}
		return l.Targets.Windows.Registration, registryEntry(t, r)
	}

	got, e := reg(t, `C:\Windows\System32\kbdda.dll`, Options{Registry: fakeRegistry(da, KeyboardLayout{KLID: "00000409", LayoutFile: "KBDUS.DLL", LayoutText: "US"})})
	if got == nil || got.LangID != "0406" || got.LayoutText != "Danish" || got.KLID != "" || got.LayoutID != "" {
		t.Fatalf("registration %+v", got)
	}
	// Nothing left to supply: an informative diagnostic, not a warning (D298).
	if e.Code != "dll.registration" || e.Severity != loss.Info || !strings.Contains(e.Message, `langId 0406, layoutText taken from Keyboard Layouts\00000406`) {
		t.Errorf("message %q", e.Message)
	}
	if d, _ := e.Detail["registry"].(map[string]any); d == nil || d["klid"] != "00000406" || d["langId"] != "0406" {
		t.Errorf("detail %v", e.Detail)
	}

	// Several KLIDs with one LANGID: the values of the lowest KLID.
	got, _ = reg(t, "kbdda.dll", Options{Registry: fakeRegistry(KeyboardLayout{KLID: "a0010406", LayoutFile: "kbdda.dll", LayoutText: "Other"}, da)})
	if got == nil || got.LangID != "0406" || got.LayoutText != "Danish" {
		t.Errorf("same LANGID: %+v", got)
	}

	// Different LANGIDs: nothing taken, the candidates listed.
	got, e = reg(t, "kbdda.dll", Options{Registry: fakeRegistry(da, KeyboardLayout{KLID: "0000046f", LayoutFile: "kbdda.dll", LayoutText: "Greenlandic"})})
	if got != nil {
		t.Errorf("different LANGIDs: %+v", got)
	}
	if d, _ := e.Detail["registry"].(map[string]any); d == nil || len(d["candidates"].([]map[string]any)) != 2 || d["langId"] != nil ||
		!strings.Contains(e.Message, "00000406 (Danish), 0000046F (Greenlandic)") || e.Code != "dll.registrationMissing" || e.Severity != loss.Warning {
		t.Errorf("candidates: %q %v", e.Message, e.Detail)
	}

	// A renamed file matches nothing; -langid wins and skips the lookup; an unreadable key is noted.
	if got, e = reg(t, "kbdzz.dll", Options{Registry: fakeRegistry(da)}); got != nil || e.Detail["registry"] != nil {
		t.Errorf("renamed: %+v", got)
	}
	called := false
	got, _ = reg(t, "kbdda.dll", Options{LangID: "0409", Registry: func() ([]KeyboardLayout, error) { called = true; return nil, nil }})
	if called || got.LangID != "0409" || got.LayoutText != "" {
		t.Errorf("-langid: called %v, %+v", called, got)
	}
	if _, e = reg(t, "kbdda.dll", Options{Registry: func() ([]KeyboardLayout, error) { return nil, errors.New("Access is denied.") }}); !strings.Contains(e.Message, "not read: Access is denied.") {
		t.Errorf("error: %q", e.Message)
	}

	// 0C00: the custom-language values too.
	got, _ = reg(t, "kbdzz.dll", Options{Registry: fakeRegistry(KeyboardLayout{KLID: "a0000c00", LayoutFile: "kbdzz.dll", LayoutText: "Z",
		LocaleName: "qaa-Latn", CustomLanguageName: "Zed"})})
	if got == nil || got.LangID != "0C00" || got.LocaleName != "qaa-Latn" || got.CustomLanguageName != "Zed" {
		t.Errorf("0C00: %+v", got)
	}
}
