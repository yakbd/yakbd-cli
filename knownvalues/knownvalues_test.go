package knownvalues

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestFileMatchesSpec fails when the embedded file differs from the specification's at SpecCommit (or the
// checked-out file when the checkout lacks that commit). Skipped when the spec repository is not next to this one
// and YAKBD_SPEC_DIR is not set.
func TestFileMatchesSpec(t *testing.T) {
	dir := os.Getenv("YAKBD_SPEC_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "kbl-spec")
	}
	const name = "schema/0.13/kbl.known-values.json"
	b, err := exec.Command("git", "-C", dir, "show", SpecCommit+":"+name).Output()
	if err != nil {
		if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
		}
		t.Logf("commit %s not in %s: compared with the checked-out file", SpecCommit, dir)
	}
	if string(b) != string(file) {
		t.Fatalf("knownvalues/kbl.known-values.json differs from %s; copy it unchanged and update SpecCommit", dir)
	}
}

func TestLists(t *testing.T) {
	l := ForField("#/$defs/WindowsRegistration/properties/langId")
	if l == nil || l.ID != "windowsLangId" || len(l.Values) < 200 {
		t.Fatalf("langId list %+v", l)
	}
	if l.Label("0438") != "Faroese (Faroe Islands)" || l.Label("0c00") == "" || l.Label("1000") != "" {
		t.Errorf("labels %q %q", l.Label("0438"), l.Label("0c00"))
	}
	if k := Get("windowsKeyboardType"); k == nil || k.Label("4") == "" {
		t.Errorf("keyboard types %+v", k)
	}
	if v := LangIDsFor("fo"); len(v) != 1 || v[0].Value != "0438" {
		t.Errorf("fo: %+v", v)
	}
	if v := LangIDsFor("pt-PT"); len(v) < 2 || v[0].Value != "0816" {
		t.Errorf("pt-PT: %+v", v)
	}
	if LangIDsFor("qaa") != nil || LangIDsFor("") != nil {
		t.Error("unknown language")
	}
}
