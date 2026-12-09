package build

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

var reSchemaDLLName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,7}$`)

func TestStockDLLName(t *testing.T) {
	if len(stockDLLNames) < 200 {
		t.Fatalf("only %d stock names read", len(stockDLLNames))
	}
	for _, s := range []string{"kbdda", "KBDDA", "kbdda.dll", "KBDUS.DLL", "kbdfo"} {
		if !StockDLLName(s) {
			t.Errorf("%s: not stock", s)
		}
	}
	for _, s := range []string{"dadk", "kbdfocdr", "kbd", ""} {
		if StockDLLName(s) {
			t.Errorf("%s: stock", s)
		}
	}
}

// TestSuggestDLLName: for a file whose id, name and dllName are any stock name, the suggestion is a valid dllName
// that is neither stock nor the name it replaces.
func TestSuggestDLLName(t *testing.T) {
	for s := range stockDLLNames {
		for _, l := range []*model.Layout{
			{Metadata: model.Metadata{ID: s, Name: s}},
			{Metadata: model.Metadata{ID: "und", Name: strings.ToUpper(s)}},
			{Metadata: model.Metadata{ID: "und"}},
		} {
			got := SuggestDLLName(l, s)
			if !reSchemaDLLName.MatchString(got) || StockDLLName(got) || got == s {
				t.Errorf("%s: suggestion %q", s, got)
			}
		}
	}
	if got := SuggestDLLName(&model.Layout{Metadata: model.Metadata{ID: "da-DK"}}, "kbdda"); got != "dadk" {
		t.Errorf("da-DK: %q", got)
	}
	// An import keeps the id of the layout it came from: the suggestion follows the source file, or a -t-k0- name.
	us := func(id string) *model.Layout {
		return &model.Layout{Metadata: model.Metadata{ID: id, Name: "US",
			Provenance: &model.Provenance{Source: `C:\Windows\System32\KBDUS.DLL`, Format: "windowsDll"}}}
	}
	if got := SuggestDLLName(us("en-US"), "kbdus", "kbdus"); got != "kbdus1" {
		t.Errorf("import of kbdus: %q", got)
	}
	if got := SuggestDLLName(us("en-US-t-k0-usfo"), "kbdus", "kbdus"); got != "kbdusfo" {
		t.Errorf("-t-k0-usfo: %q", got)
	}
	if got := k0Name("fo-t-k0-faroese-coder-x-y"); got != "faroesecoder" {
		t.Errorf("k0Name: %q", got)
	}
}

func TestDLLNameCheck(t *testing.T) {
	file := func(id, dll, source string) *model.Layout {
		l := &model.Layout{Metadata: model.Metadata{ID: id}}
		if dll != "" {
			l.Targets = &model.Targets{Windows: &model.WindowsTarget{DLLName: dll}}
		}
		if source != "" {
			format := map[string]string{".dll": "windowsDll", ".DLL": "windowsDll", ".klc": "klc", ".xml": "cldr"}[filepath.Ext(source)]
			l.Metadata.Provenance = &model.Provenance{Source: source, Format: format}
		}
		return l
	}
	one := func(r *loss.Report) *loss.Entry {
		t.Helper()
		if len(r.Entries) != 1 {
			t.Fatalf("%d entries: %+v", len(r.Entries), r.Entries)
		}
		return &r.Entries[0]
	}
	e := one(DLLNameCheck(file("da-DK", "kbdda", "KBDDA.DLL"), true))
	if e.Severity != loss.Error || e.Code != KindDLLNameTaken || e.Where.Path != "/targets/windows/dllName" ||
		!strings.Contains(e.Message, "ships with Windows") || !strings.Contains(e.Message, "imported from") {
		t.Errorf("stock, installer: %+v", e)
	}
	fix, _ := e.Detail["fix"].([]map[string]any)
	if len(fix) != 1 || fix[0]["op"] != "replace" || fix[0]["value"] != "kbdda1" || e.Detail["suggestion"] != "kbdda1" {
		t.Errorf("fix: %+v", e.Detail)
	}
	if e := one(DLLNameCheck(file("da-DK", "KBDFO", ""), false)); e.Severity != loss.Warning {
		t.Errorf("stock, compile: %+v", e)
	}
	e = one(DLLNameCheck(file("kbdus", "", ""), true)) // rule dllName gives a stock name: no fix, the member is not in the file
	if e.Severity != loss.Error || e.Detail["fix"] != nil || !strings.Contains(e.Message, "rule dllName") || e.Where.Path != "/metadata/id" {
		t.Errorf("rule: %+v", e)
	}
	if e := one(DLLNameCheck(file("x", "kbdmine", "kbdmine.klc"), true)); e.Severity != loss.Warning {
		t.Errorf("klc source: %+v", e)
	}
	e = one(DLLNameCheck(file("x-test", "myneo", `C:\Layouts\MyNeo.dll`), true))
	if e.Severity != loss.Warning || !strings.Contains(e.Message, "imported from") || e.Detail["suggestion"] != "myneo1" {
		t.Errorf("source: %+v", e)
	}
	for _, l := range []*model.Layout{file("da-DK", "", ""), file("da-DK", "dadk", "KBDDA.DLL"), file("fr", "", "fr.xml"), file("fr", "fr", "fr.xml")} {
		if r := DLLNameCheck(l, true); len(r.Entries) != 0 {
			t.Errorf("%+v: %+v", l.Metadata, r.Entries)
		}
	}
}
