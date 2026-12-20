package keyname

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
	const file = "targets/keyd-default-keyname.tsv"
	b, err := exec.Command("git", "-C", dir, "show", SpecCommit+":"+file).Output()
	if err != nil {
		if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
			t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
		}
		t.Logf("commit %s not in %s: compared with the checked-out file", SpecCommit, dir)
	}
	if string(b) != table {
		t.Fatalf("target/keyd/keyname/keyd-default-keyname.tsv differs from %s; copy it unchanged and update SpecCommit", dir)
	}
}

func TestTable(t *testing.T) {
	if len(Rows) < 100 {
		t.Fatalf("%d rows", len(Rows))
	}
	seen := map[string]string{}
	for _, r := range Rows {
		if p, dup := seen[r.Name]; dup {
			t.Errorf("name %s: %s and %s", r.Name, p, r.Position)
		}
		seen[r.Name] = r.Position
	}
	if r, ok := ForPosition("KeyA"); !ok || r.Name != "a" {
		t.Errorf("KeyA %+v", r)
	}
	for _, n := range []string{"apostrophe", "'"} {
		if r, ok := ForName(n); !ok || r.Position != "Quote" {
			t.Errorf("%s: %+v", n, r)
		}
	}
}

func specDir() string {
	if d := os.Getenv("YAKBD_SPEC_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "..", "kbl-spec")
}
