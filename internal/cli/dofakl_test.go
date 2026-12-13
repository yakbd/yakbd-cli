package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConvertDofAkl: .dof and akl.gg files convert by their suffix or -from/-to, the report names the format, a file
// that is not one is refused with its malformed kind, and an import with thumb keys builds for macOS once onLoss
// accepts the positions without a key code (docs/dof-akl.md §3).
func TestConvertDofAkl(t *testing.T) {
	dir := t.TempDir()
	dofIn := "../../testdata/kbl-spec/formats/dof/lyng.dof"
	aklIn := "../../testdata/kbl-spec/formats/akl/lyng.jsonc"
	kbl := filepath.Join(dir, "lyng.kbl.json")
	if code, _, e := run("convert", "-q", "-report", kbl+".report.json", dofIn, kbl); code != ExitOK {
		t.Fatalf("import: exit %d: %s", code, e)
	}
	if b, _ := os.ReadFile(kbl + ".report.json"); !strings.Contains(string(b), `"format": "dof"`) {
		t.Errorf("report: %.300s", b)
	}
	kbl = withOutputs(t, kbl, dir, "akl", "macos") // the import adds dof only (SPEC §16)
	for _, out := range []string{"back.dof", "back.jsonc"} {
		if code, _, e := run("convert", "-q", kbl, filepath.Join(dir, out)); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", out, code, e)
		}
	}
	data, _ := os.ReadFile(aklIn)
	txt := filepath.Join(dir, "lyng.txt")
	os.WriteFile(txt, data, 0o644)
	if code, _, e := run("convert", "-q", "-from", "akl", txt, filepath.Join(dir, "a.kbl.json")); code != ExitOK {
		t.Fatalf("-from akl: exit %d: %s", code, e)
	}
	if code, _, e := run("convert", "-q", "-to", "dof", withOutputs(t, filepath.Join(dir, "a.kbl.json"), dir, "dof"), filepath.Join(dir, "a.txt")); code != ExitOK {
		t.Fatalf("-to dof: exit %d: %s", code, e)
	}
	bad := filepath.Join(dir, "bad.dof")
	os.WriteFile(bad, []byte(`{"layers": {}}`), 0o644)
	if code, _, e := run("convert", bad, filepath.Join(dir, "bad.kbl.json")); code != ExitError || !strings.Contains(e, "dof.malformed") {
		t.Errorf("malformed: exit %d: %s", code, e)
	}
	if code, _, e := run("compile", "-target", "macos", "-o", filepath.Join(dir, "mac"), kbl); code != ExitError || !strings.Contains(e, "macos.keyCodeMissing") {
		t.Errorf("thumb keys: exit %d: %s", code, e)
	}
	b, _ := os.ReadFile(kbl)
	s := strings.Replace(string(b), `"metadata": {`, `"onLoss": {"kinds": {"macos.keyCodeMissing": "accept", "macos.modifierUnmapped": "accept"}}, "metadata": {`, 1)
	os.WriteFile(kbl, []byte(s), 0o644)
	if code, _, e := run("compile", "-q", "-target", "macos", "-o", filepath.Join(dir, "mac"), kbl); code != ExitOK {
		t.Errorf("with onLoss: exit %d: %s", code, e)
	}
}
