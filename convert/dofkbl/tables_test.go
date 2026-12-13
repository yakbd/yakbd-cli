package dofkbl

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTablesMatchSpec fails when an embedded position table differs from the specification's file at SpecCommit (or
// the checked-out file when the checkout lacks that commit). Skipped when the spec repository is not next to this
// one and YAKBD_SPEC_DIR is not set.
func TestTablesMatchSpec(t *testing.T) {
	dir := os.Getenv("YAKBD_SPEC_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "..", "kbl-spec")
	}
	files, _ := filepath.Glob("*.tsv")
	if len(files) == 0 {
		t.Fatal("no tables")
	}
	for _, name := range files {
		mine, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file := "targets/" + name
		b, err := exec.Command("git", "-C", dir, "show", SpecCommit+":"+file).Output()
		if err != nil {
			if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
				t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
			}
			t.Logf("commit %s not in %s: compared with the checked-out file", SpecCommit, dir)
		}
		if string(b) != string(mine) {
			t.Errorf("convert/dofkbl/%s differs from %s; copy it unchanged and update SpecCommit", name, file)
		}
	}
}
