package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAndroidIME runs the androidime target's commands end to end: compile writes the keyboard folder.
func TestAndroidIME(t *testing.T) {
	demo := withOutputs(t, "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json", t.TempDir(), "androidime")
	dir := t.TempDir()
	out := filepath.Join(dir, "kb")
	touch := filepath.Join(dir, "layout.json")
	code, so, se := run("compile", "-target", "androidime", "-o", out, "-touch-file", touch, demo)
	if code != ExitOK || !strings.Contains(so, "input method service org.yakbd.keyboard.en_t_k0_kbltouch.ime.YakbdIme") {
		t.Fatalf("compile: %d %s %s", code, so, se)
	}
	tf, _ := os.ReadFile(touch)
	asset, err := os.ReadFile(filepath.Join(out, "src/main/assets/yakbd/org.yakbd.keyboard.en_t_k0_kbltouch.ime.json"))
	if err != nil || string(asset) != string(tf) {
		t.Errorf("the keyboard's asset is not the touch file: %v", err)
	}
	for _, p := range []string{"README.md", "service.xml", "src/main/kotlin/org/yakbd/keyboard/en_t_k0_kbltouch/ime/YakbdIme.kt"} {
		if _, err := os.Stat(filepath.Join(out, p)); err != nil {
			t.Error(err)
		}
	}
	if code, _, se := run("compile", "-target", "androidime", "-package", "a.b-c", "-o", out, demo); code != ExitUsage || !strings.Contains(se, "-package") {
		t.Errorf("bad -package: %d %s", code, se)
	}
	if code, _, se := run("compile", "-target", "androidime", "-package", "com.example.kb", "-o", filepath.Join(dir, "kb2"), demo); code != ExitOK {
		t.Errorf("-package: %d %s", code, se)
	} else if _, err := os.Stat(filepath.Join(dir, "kb2/src/main/kotlin/com/example/kb/engine/Engine.kt")); err != nil {
		t.Error(err)
	}
	if code, _, se := run("validate", "-target", "androidime", demo); code != ExitOK {
		t.Errorf("validate: %d %s", code, se)
	}
	pinned := filepath.Join(dir, "pinned.kbl.json")
	if code, _, se := run("pin", "-target", "androidime", demo, pinned); code != ExitOK {
		t.Errorf("pin: %d %s", code, se)
	}
}

// TestAndroidKCM runs compile -target android: the layout folder with the .kcm, its resource and the receiver.
func TestAndroidKCM(t *testing.T) {
	demo := withOutputs(t, "../../testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json", t.TempDir(), "android")
	out := filepath.Join(t.TempDir(), "kcm")
	code, so, se := run("compile", "-target", "android", "-package", "com.example.kb", "-o", out, demo)
	if code != ExitOK || !strings.Contains(so, "descriptor <your applicationId>/com.example.kb.Layouts/") {
		t.Fatalf("compile: %d %s %s", code, so, se)
	}
	r, err := os.ReadFile(filepath.Join(out, "receiver.xml"))
	if err != nil || !strings.Contains(string(r), `android:name="com.example.kb.Layouts"`) ||
		!strings.Contains(string(r), "QUERY_KEYBOARD_LAYOUTS") {
		t.Errorf("receiver.xml: %v %s", err, r)
	}
	for _, p := range []string{"README.md", "src/main/java/com/example/kb/Layouts.java"} {
		if _, err := os.Stat(filepath.Join(out, p)); err != nil {
			t.Error(err)
		}
	}
	kcms, _ := filepath.Glob(filepath.Join(out, "src/main/res/raw/*.kcm"))
	xmls, _ := filepath.Glob(filepath.Join(out, "src/main/res/xml/yakbd_layouts_*.xml"))
	if len(kcms) != 1 || len(xmls) != 1 {
		t.Errorf("kcm %v, xml %v", kcms, xmls)
	}
}
