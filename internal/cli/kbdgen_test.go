package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	faoBundle  = "../../testdata/third_party/giellalt-keyboards/keyboard-fao/fao.kbdgen" // one layout, fo
	smeBundle  = "../../testdata/third_party/giellalt-keyboards/keyboard-sme/sme.kbdgen" // four layouts
	keymanDir  = "../../testdata/third_party/keymanapp-keyboards/"
	kbdfrKPS   = keymanDir + "basic_kbdfr/basic_kbdfr.kps"
	aramaicKPS = keymanDir + "syriac_aramaic/syriac_aramaic.kps"
)

// TestConvertOneLayoutBundle: a bundle of one layout converts without -layout into the output file in the asked
// format, the formats other than .kbl.json once the file adds their output; a bundle of several gives a folder of one
// .kbl.json per layout.
func TestConvertOneLayoutBundle(t *testing.T) {
	dir := t.TempDir()
	if code, _, e := run("convert", "-q", faoBundle, filepath.Join(dir, "x.kmn")); code != ExitError || !strings.Contains(e, "which adds only kbdgen") {
		t.Errorf("kbdgen to .kmn: exit %d: %s", code, e)
	}
	for _, out := range []string{"fo.kbl.json", "fo.kmn", "fo.klc"} {
		p := filepath.Join(dir, out)
		in := faoBundle
		if out != "fo.kbl.json" {
			in = addMembers(t, filepath.Join(dir, "fo.kbl.json"), dir, "keyman", "klc", "windows")
		}
		if code, _, e := run("convert", "-q", "-report", p+".report.json", in, p); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", out, code, e)
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			t.Errorf("%s: want a file: %v", out, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "fo.kbl.json.report.json")); !strings.Contains(string(b), `"layout": "fo"`) {
		t.Errorf("the report names no input.layout: %.300s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "fo.kmn")); !strings.Contains(string(b), "store(&NAME)") {
		t.Errorf("fo.kmn is not a Keyman source: %.200s", b)
	}
	if code, _, e := run("convert", "-q", smeBundle, filepath.Join(dir, "sme")); code != ExitOK {
		t.Fatalf("several layouts: %s", e)
	}
	if _, err := os.Stat(filepath.Join(dir, "sme", "se-NO.kbl.json")); err != nil {
		t.Errorf("several layouts: %v", err)
	}
}

// TestKbdgenWindowsBuild: a kbdgen import carries Appendix A scan codes, so it builds for Windows.
func TestKbdgenWindowsBuild(t *testing.T) {
	code, _, e := run("compile", "-target", "windows", "-langid", "0409", "-o", t.TempDir(), withOutputs(t, faoBundle, t.TempDir(), "windows"))
	if code != ExitOK || strings.Contains(e, "windows.scanCodeMissing") {
		t.Fatalf("exit %d: %s", code, e)
	}
}

// TestReadKPS: validate and compile read a package source of one keyboard (its .kmn beside it, the package's
// language as metadata.id); one of several keyboards is an error naming convert's -layout.
func TestReadKPS(t *testing.T) {
	if code, _, e := run("validate", kbdfrKPS); code != ExitOK {
		t.Fatalf("validate: exit %d: %s", code, e)
	}
	_, o, e := run("compile", "-target", "android", "-o", filepath.Join(t.TempDir(), "fr"), withOutputs(t, kbdfrKPS, t.TempDir(), "android"))
	if !strings.Contains(o+e, "org.yakbd.keyboard.fr.kcm") {
		t.Errorf("compile: no package name from the package's language:\n%s%s", o, e)
	}
	code, _, e := run("validate", aramaicKPS)
	if code != ExitError || !strings.Contains(e, "io.layout") || !strings.Contains(e, "-layout") {
		t.Errorf("several keyboards: exit %d: %s", code, e)
	}
}

// TestKMNWithoutLanguage: a .kmn without &ETHNOLOGUECODE and without its package gets und-x- and its keyboard id
// as metadata.id, reported as kmn.languageUnknown.
func TestKMNWithoutLanguage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fr.kbl.json")
	_, _, e := run("convert", keymanDir+"basic_kbdfr/basic_kbdfr.kmn", p)
	if !strings.Contains(e, `metadata.id is "und-x-basic-kbdfr" [kmn.languageUnknown]`) {
		t.Errorf("no report of the id: %s", e)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), `"id": "und-x-basic-kbdfr"`) {
		t.Errorf("metadata.id: %.300s", b)
	}
}

// TestKbdgenEntrySkipped: YAML outside the subset leaves out its entry with a warning, and the layout is written
// (kbl D320); YAML that is not valid stays kbdgen.malformed.
func TestKbdgenEntrySkipped(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "fao.kbdgen")
	if err := os.CopyFS(bundle, os.DirFS(faoBundle)); err != nil {
		t.Fatal(err)
	}
	layout := filepath.Join(bundle, "layouts", "fo.yaml")
	b, err := os.ReadFile(layout)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layout, append(b, "extra: {a: 1}\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "fo.kbl.json")
	code, _, e := run("convert", bundle, out)
	if code != ExitOK || !strings.Contains(e, "kbdgen.entrySkipped") || !strings.Contains(e, "layouts/fo.yaml:") {
		t.Fatalf("exit %d: %s", code, e)
	}
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(layout, append(b, "extra: 1\nextra: 2\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, e := run("convert", bundle, filepath.Join(dir, "dup.kbl.json")); code != ExitError || !strings.Contains(e, "kbdgen.malformed") {
		t.Errorf("duplicate key: exit %d: %s", code, e)
	}
}
