package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/target/windows"
)

// TestDLLCommands: convert reads a DLL (flags after the arguments, -o, -langid), its .kbl.json and .klc build
// the same tables, and a file that is no DLL is refused with dll.malformed.
func TestDLLCommands(t *testing.T) {
	dir := t.TempDir()
	if code, _, e := run("compile", "-o", dir, kbdtst); code != ExitOK {
		t.Fatal(e)
	}
	for _, a := range []string{"x64", "wow64", "x86"} {
		in := filepath.Join(dir, a, "kbdtst.dll")
		out := filepath.Join(dir, a, "kbdtst.kbl.json")
		if code, _, e := run("convert", in, "-o", out, "-langid", "0409"); code != ExitOK || !strings.Contains(e, "dll.registration") {
			t.Fatalf("%s: convert: %d %s", a, code, e)
		}
		if code, _, e := run("convert", withOutputs(t, in, filepath.Join(dir, a), "klc"), filepath.Join(dir, a, "kbdtst.klc")); code != ExitOK {
			t.Fatalf("%s: convert to .klc: %s", a, e)
		}
		for _, src := range []string{out, filepath.Join(dir, a, "kbdtst.klc")} {
			re := filepath.Join(dir, a, "re-"+filepath.Base(src))
			if code, _, e := run("compile", "-o", re, "-langid", "0409", "-target", "x64", src); code != ExitOK {
				t.Fatalf("%s: compile %s: %s", a, src, e)
			}
			orig, _ := os.ReadFile(in)
			rebuilt, _ := os.ReadFile(filepath.Join(re, "x64", "kbdtst.dll"))
			x, _, err1 := windows.Read(orig)
			y, _, err2 := windows.Read(rebuilt)
			if err1 != nil || err2 != nil {
				t.Fatal(err1, err2)
			}
			if d := windows.Differences(&x.Tables, &y.Tables); len(d) > 0 {
				t.Errorf("%s via %s: %v", a, filepath.Base(src), d)
			}
		}
	}
	bad := filepath.Join(dir, "bad.dll")
	os.WriteFile(bad, bytes.Repeat([]byte("MZ"), 100), 0o644)
	if code, _, e := run("convert", bad, filepath.Join(dir, "bad.kbl.json")); code != ExitError || !strings.Contains(e, "dll.malformed") {
		t.Errorf("bad DLL: %d %s", code, e)
	}
}

// TestStockDLLNameAfterConvert: a DLL imported under the name of a layout DLL that ships with Windows keeps that
// dllName; validate -target windows and installer fail with installer.dllNameTaken (with a suggestion and a fix),
// compile only warns. A file imported from a DLL of a name Windows does not ship gets a warning (kbl D300).
func TestStockDLLNameAfterConvert(t *testing.T) {
	dir := t.TempDir()
	if code, _, e := run("compile", "-o", dir, "-build", "x64", kbdtst); code != ExitOK {
		t.Fatal(e)
	}
	data, err := os.ReadFile(filepath.Join(dir, "x64", "kbdtst.dll"))
	if err != nil {
		t.Fatal(err)
	}
	stock := filepath.Join(dir, "KBDDA.DLL")
	os.WriteFile(stock, data, 0o644)
	kbl := filepath.Join(dir, "da.kbl.json")
	if code, _, e := run("convert", stock, "-o", kbl, "-langid", "0406"); code != ExitOK {
		t.Fatalf("convert: %s", e)
	}
	if b, _ := os.ReadFile(kbl); !strings.Contains(string(b), `"dllName": "kbdda"`) {
		t.Fatalf("the import does not keep dllName kbdda")
	}
	code, _, e := run("validate", "-target", "windows", kbl)
	if code != ExitError || !strings.Contains(e, "installer.dllNameTaken") || !strings.Contains(e, "ships with Windows") || !strings.Contains(e, "Pick a new name") || !strings.Contains(e, `e.g. "kbdda1"`) {
		t.Errorf("validate -target windows: %d %s", code, e)
	}
	if code, _, e := run("installer", "-o", filepath.Join(dir, "da-setup.exe"), kbl); code != ExitError || !strings.Contains(e, "installer.dllNameTaken") {
		t.Errorf("installer: %d %s", code, e)
	}
	if code, _, e := run("compile", "-o", filepath.Join(dir, "re"), "-build", "x64", kbl); code != ExitOK || !strings.Contains(e, "installer.dllNameTaken") {
		t.Errorf("compile: %d %s", code, e)
	}
	// Not a Windows name, but the DLL the file came from: a warning.
	own := filepath.Join(dir, "kbdtst.kbl.json")
	if code, _, e := run("convert", filepath.Join(dir, "x64", "kbdtst.dll"), "-o", own, "-langid", "0409"); code != ExitOK {
		t.Fatalf("convert: %s", e)
	}
	if code, _, e := run("validate", "-target", "windows", own); code != ExitOK || !strings.Contains(e, "installer.dllNameTaken") || !strings.Contains(e, "imported from") {
		t.Errorf("validate of an own DLL's import: %d %s", code, e)
	}
}

// TestLangIDAuto: convert takes -langid auto (without a registry, here -no-registry, the warning says so and nothing
// is pinned); compile and installer refuse it with a usage error.
func TestLangIDAuto(t *testing.T) {
	dir := t.TempDir()
	if code, _, e := run("compile", "-o", dir, "-build", "x64", kbdtst); code != ExitOK {
		t.Fatal(e)
	}
	kbl := filepath.Join(dir, "tst.kbl.json")
	code, _, e := run("convert", filepath.Join(dir, "x64", "kbdtst.dll"), "-o", kbl, "-langid", "auto", "-no-registry")
	if code != ExitOK || !strings.Contains(e, "dll.registrationMissing") || !strings.Contains(e, "-langid auto reads Keyboard Layouts") {
		t.Errorf("convert -langid auto: %d %s", code, e)
	}
	if b, _ := os.ReadFile(kbl); strings.Contains(strings.ToLower(string(b)), `"auto"`) {
		t.Errorf("auto pinned as a LANGID")
	}
	for _, cmd := range []string{"compile", "installer"} {
		if code, _, e := run(cmd, "-o", filepath.Join(dir, cmd), "-langid", "auto", kbl); code != ExitUsage || !strings.Contains(e, "-langid auto is for convert") {
			t.Errorf("%s -langid auto: %d %s", cmd, code, e)
		}
	}
}

// TestKLCOfDLLImport: a .klc export of a DLL import whose pinned table order differs from the rule (as Windows' own
// DLLs do) is written with the warning klc.importPinsDropped (kbl D308) at /targets/windows/tables; -accept silences
// it, the file's onLoss can make it an error.
func TestKLCOfDLLImport(t *testing.T) {
	dir := t.TempDir()
	if code, _, e := run("compile", "-o", dir, "-build", "x64", kbdtst); code != ExitOK {
		t.Fatal(e)
	}
	kbl := filepath.Join(dir, "tst.kbl.json")
	if code, _, e := run("convert", filepath.Join(dir, "x64", "kbdtst.dll"), "-o", kbl, "-langid", "0409", "-no-registry"); code != ExitOK {
		t.Fatal(e)
	}
	if code, _, e := run("pin", "-target", "windows", kbl, kbl); code != ExitOK {
		t.Fatal(e)
	}
	var doc map[string]any
	b0, _ := os.ReadFile(kbl)
	if err := json.Unmarshal(b0, &doc); err != nil {
		t.Fatal(err)
	}
	doc["targets"].(map[string]any)["klc"] = map[string]any{}
	w := doc["targets"].(map[string]any)["windows"].(map[string]any)
	tables := w["tables"].([]any)
	if len(tables) < 2 {
		t.Fatalf("tables %v", tables)
	}
	for i, j := 0, len(tables)-1; i < j; i, j = i+1, j-1 {
		tables[i], tables[j] = tables[j], tables[i]
	}
	b0, _ = json.MarshalIndent(doc, "", "  ")
	os.WriteFile(kbl, b0, 0o644)
	out := filepath.Join(dir, "tst.klc")
	rep := filepath.Join(dir, "r.json")
	code, _, e := run("convert", "-report", rep, kbl, out)
	if code != ExitOK || !strings.Contains(e, "/targets/windows/tables: warning (loss): the pinned order") || !strings.Contains(e, "[klc.importPinsDropped]") {
		t.Fatalf("convert to .klc: %d %s", code, e)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(rep)
	for _, p := range []string{`"/targets/windows/tables"`, `"klc.importPinsDropped"`} {
		if !strings.Contains(string(b), p) {
			t.Errorf("report lacks %s", p)
		}
	}
	if code, _, e := run("convert", "-accept", "klc.importPinsDropped", kbl, filepath.Join(dir, "b.klc")); code != ExitOK || strings.Contains(e, "warning (loss)") {
		t.Errorf("-accept: %d %s", code, e)
	}
	data, _ := os.ReadFile(kbl)
	strict := strings.Replace(string(data), `"kbl": "0.12"`, `"kbl": "0.12"`, 1)
	strict = strings.Replace(strict, `"$schema": "https://yakbd.github.io/kbl-spec/schema/0.12/kbl.schema.json"`, `"$schema": "https://yakbd.github.io/kbl-spec/schema/0.12/kbl.schema.json"`, 1)
	strict = strings.Replace(strict, `"kbl": "0.12",`, `"kbl": "0.12", "onLoss": {"kinds": {"klc.importPinsDropped": "error"}},`, 1)
	sf := filepath.Join(dir, "strict.kbl.json")
	os.WriteFile(sf, []byte(strict), 0o644)
	if code, _, e := run("convert", sf, filepath.Join(dir, "c.klc")); code != ExitError || !strings.Contains(e, "/targets/windows/tables: error (loss)") {
		t.Errorf("onLoss error: %d %s", code, e)
	}
}
