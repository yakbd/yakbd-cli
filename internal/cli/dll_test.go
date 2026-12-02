package cli

import (
	"bytes"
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
		if code, _, e := run("convert", in, filepath.Join(dir, a, "kbdtst.klc")); code != ExitOK {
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
	if code != ExitError || !strings.Contains(e, "installer.dllNameTaken") || !strings.Contains(e, "ships with Windows") || !strings.Contains(e, "Pick a new name") {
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
