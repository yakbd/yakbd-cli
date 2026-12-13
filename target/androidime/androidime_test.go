package androidime

import (
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

func readLayout(t *testing.T, path string) *model.Layout {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(data, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

func TestRules(t *testing.T) {
	for in, want := range map[string]string{"fo-t-k0-windows": "fo_t_k0_windows", "--": "layout", "9x": "l9x", "Ab__C": "ab_c"} {
		if got := PackageSlug(in); got != want {
			t.Errorf("PackageSlug(%q) = %q, want %q", in, got, want)
		}
	}
	if LanguageOf("FO-t-k0-x") != "fo" {
		t.Error("LanguageOf")
	}
}

func TestPin(t *testing.T) {
	l := readLayout(t, "../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	l.Add("androidime")
	l.Add("android") // rule keyCode pins into targets.android only when the file adds it
	pinned, r := Pin(l, Options{})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	p := pinned.Targets.AndroidIME
	if p.PackageName != "org.yakbd.keyboard.en_t_k0_kblmin.ime" || p.PopupColumns != 8 || len(p.SystemRow) != 4 || len(pinned.Touch) != 1 {
		t.Fatalf("pins %+v", p)
	}
	// the pinned file builds with no default rule but keyCode (pinned into targets.android, not here)
	data, wr := kbljson.Write(pinned)
	if wr.HasErrors() {
		t.Fatal(wr.Summary())
	}
	again, rr := kbljson.Read(data, "pinned.kbl.json")
	if again == nil {
		t.Fatal(rr.Summary())
	}
	_, br := Build(again, Options{})
	for _, c := range br.Codes() {
		if strings.HasPrefix(c, "androidimeDefault.") {
			t.Errorf("pinned file still uses %s", c)
		}
	}
}
