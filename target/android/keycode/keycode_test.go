package keycode

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTableMatchesSpec fails when the embedded table differs from the specification's file at SpecCommit (or the
// checked-out file when the checkout lacks that commit). Skipped when the spec repository is not next to this one
// and YAKBD_SPEC_DIR is not set.
func TestTableMatchesSpec(t *testing.T) {
	dir := specDir()
	const file = "targets/android-default-keycode.tsv"
	b, err := exec.Command("git", "-C", dir, "show", SpecCommit+":"+file).Output()
	if err != nil {
		if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
			t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
		}
		t.Logf("commit %s not in %s: compared with the checked-out file", SpecCommit, dir)
	}
	if string(b) != table {
		t.Fatalf("target/android/keycode/android-default-keycode.tsv differs from %s; copy it unchanged and update SpecCommit", dir)
	}
}

func TestTable(t *testing.T) {
	if len(Rows) < 100 {
		t.Fatalf("%d rows", len(Rows))
	}
	kc, sc := map[string]bool{}, map[int]bool{}
	for _, r := range Rows {
		if kc[r.KeyCode] || sc[r.ScanCode] {
			t.Errorf("duplicate %+v", r)
		}
		kc[r.KeyCode], sc[r.ScanCode] = true, true
	}
	if r, ok := ForPosition("IntlBackslash"); !ok || r.KeyCode != "KEYCODE_PLUS" || r.ScanCode != 86 || r.Generic != "KEYCODE_BACKSLASH" || r.System {
		t.Errorf("IntlBackslash %+v", r)
	}
	if r, ok := ForPosition("Enter"); !ok || !r.System {
		t.Errorf("Enter %+v", r)
	}
}

func specDir() string {
	if d := os.Getenv("YAKBD_SPEC_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "..", "kbl-spec")
}
