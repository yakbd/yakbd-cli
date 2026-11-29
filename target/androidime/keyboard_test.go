package androidime

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/loss"
)

var update = flag.Bool("update", false, "rewrite the golden file of testdata/")

// TestKeyboard checks the keyboard folder of the example with every androidime field: the file list, the
// generated files (golden: testdata/da-touch.golden) and the package rewrite of the Kotlin sources.
func TestKeyboard(t *testing.T) {
	l := readLayout(t, "../../testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	// appName, versionCode and versionName are the app's, not the keyboard's
	var unused []string
	for _, e := range r.Entries {
		if e.Code == "androidime.settingNotCompiled" && e.Severity == loss.Warning {
			unused = append(unused, e.Where.Path)
		}
	}
	if strings.Join(unused, " ") != "/targets/androidime/appName /targets/androidime/versionCode /targets/androidime/versionName" {
		t.Errorf("unused fields %v", unused)
	}
	files, err := Keyboard(res)
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "org/example/keyboards/da_touch/"
	var golden bytes.Buffer
	byPath := map[string][]byte{}
	for _, f := range files {
		byPath[f.Path] = f.Data
		golden.WriteString("file " + f.Path + "\n")
		if strings.HasSuffix(f.Path, ".kt") {
			if !strings.HasPrefix(f.Path, "src/main/kotlin/"+pkg) {
				t.Errorf("%s outside the package folder", f.Path)
			}
			if bytes.Contains(f.Data, []byte(srcPackage)) {
				t.Errorf("%s still names %s", f.Path, srcPackage)
			}
			first, _, _ := strings.Cut(string(f.Data), "\n")
			want := "package org.example.keyboards.da_touch"
			if strings.Contains(f.Path, "/engine/") {
				want += ".engine"
			}
			if first != want {
				t.Errorf("%s: %q, want %q", f.Path, first, want)
			}
		}
	}
	for _, p := range []string{"service.xml", "src/main/res/xml/yakbd_org_example_keyboards_da_touch.xml", "README.md"} {
		if byPath[p] == nil {
			t.Fatalf("no %s", p)
		}
		golden.WriteString("\n== " + p + "\n")
		golden.Write(byPath[p])
	}
	if !bytes.Contains(byPath["src/main/kotlin/"+pkg+"YakbdIme.kt"], []byte(`"yakbd/org.example.keyboards.da_touch.json"`)) {
		t.Error("YakbdIme.kt does not read its asset")
	}
	if !bytes.Equal(byPath["src/main/assets/yakbd/org.example.keyboards.da_touch.json"], res.JSON) {
		t.Error("the asset is not the touch runtime file")
	}
	gp := filepath.Join("testdata", "da-touch.golden")
	if *update {
		if err := os.WriteFile(gp, golden.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(gp)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(golden.Bytes(), want) {
		t.Errorf("keyboard folder differs from %s (go test ./target/androidime -update, then review the diff)", gp)
	}

	// -package wins over the file; another package, other names
	res2, r2 := Build(l, Options{Package: "com.example.app.kb"})
	if res2 == nil {
		t.Fatal(r2.Summary())
	}
	files2, err := Keyboard(res2)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range files2 {
		seen[f.Path] = true
	}
	for _, p := range []string{"src/main/kotlin/com/example/app/kb/engine/Engine.kt", "src/main/res/xml/yakbd_com_example_app_kb.xml",
		"src/main/assets/yakbd/com.example.app.kb.json"} {
		if !seen[p] {
			t.Errorf("-package: no %s", p)
		}
	}
	if !strings.Contains(ServiceEntry(NamesOf("com.example.app.kb")), `android:name="com.example.app.kb.YakbdIme"`) {
		t.Error("service entry")
	}
}

func TestCheckPackage(t *testing.T) {
	for _, p := range []string{"a", "org.example.k_1", "_x.Y"} {
		if CheckPackage(p) != nil {
			t.Errorf("%s refused", p)
		}
	}
	for _, p := range []string{"", "a.", ".a", "a..b", "1a", "a.b-c", "a b"} {
		if CheckPackage(p) == nil {
			t.Errorf("%q accepted", p)
		}
	}
	// the default package of a file without one
	l := readLayout(t, "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if res.Pins.PackageName != "org.yakbd.keyboard.en_t_k0_kbltouch.ime" || !strings.Contains(strings.Join(r.Codes(), " "), "androidimeDefault.packageName") {
		t.Errorf("default package %s %v", res.Pins.PackageName, r.Codes())
	}
}
