package code

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTableMatchesSpec fails when the embedded table differs from the specification's file at SpecCommit (or the
// checked-out file when the checkout lacks that commit). Skipped without the spec repository.
func TestTableMatchesSpec(t *testing.T) {
	dir := os.Getenv("YAKBD_SPEC_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "..", "..", "kbl-spec")
	}
	const file = "targets/chromeos-default-code.tsv"
	b, err := exec.Command("git", "-C", dir, "show", SpecCommit+":"+file).Output()
	if err != nil {
		if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
			t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
		}
		t.Logf("commit %s not in %s: compared with the checked-out file", SpecCommit, dir)
	}
	if string(b) != table {
		t.Fatalf("target/chromeos/code/chromeos-default-code.tsv differs from %s; copy it unchanged and update SpecCommit", dir)
	}
}

func TestTable(t *testing.T) {
	if len(Rows) != 142 {
		t.Fatalf("%d rows", len(Rows))
	}
	for _, r := range Rows {
		if r.Position != r.Code {
			t.Errorf("%s: code %s (the table is the identity)", r.Position, r.Code)
		}
	}
	if _, ok := ForPosition("SysRq"); ok {
		t.Error("SysRq has a row")
	}
}
