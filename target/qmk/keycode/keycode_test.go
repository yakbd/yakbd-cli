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
	const file = "targets/qmk-default-keycode.tsv"
	b, err := exec.Command("git", "-C", dir, "show", SpecCommit+":"+file).Output()
	if err != nil {
		if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
			t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
		}
		t.Logf("commit %s not in %s: compared with the checked-out file", SpecCommit, dir)
	}
	if string(b) != table {
		t.Fatalf("target/qmk/keycode/qmk-default-keycode.tsv differs from %s; copy it unchanged and update SpecCommit", dir)
	}
}

func TestTable(t *testing.T) {
	if len(Rows) < 100 {
		t.Fatalf("%d rows", len(Rows))
	}
	seen := map[string]string{}
	for _, r := range Rows {
		if p, dup := seen[r.Keycode]; dup {
			t.Errorf("keycode %s: %s and %s", r.Keycode, p, r.Position)
		}
		seen[r.Keycode] = r.Position
	}
	if r, ok := ForPosition("KeyA"); !ok || r.Keycode != "KC_A" {
		t.Errorf("KeyA %+v", r)
	}
	if r, ok := ForName("KC_LEFT_SHIFT"); !ok || r.Position != "ShiftLeft" {
		t.Errorf("KC_LEFT_SHIFT %+v", r)
	}
	for in, want := range map[string]string{"KC_SCRL": "KC_SLCK", "LSFT(KC_INT1)": "LSFT(KC_RO)", "KC_SCROLL_LOCK": "KC_SLCK",
		"MO(1)": "MO(1)", "KC_TRNS": "KC_TRNS", "RSFT(RALT(KC_E))": "RSFT(RALT(KC_E))", "KC_SLCK": "KC_SLCK"} {
		if got := VIASpelling(in); got != want {
			t.Errorf("VIASpelling(%s) = %s, want %s", in, got, want)
		}
	}
}

func specDir() string {
	if d := os.Getenv("YAKBD_SPEC_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "..", "kbl-spec")
}
