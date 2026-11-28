package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIOS runs the ios target's commands end to end on a runtime source folder of the YAKBD runtime's shape.
func TestIOS(t *testing.T) {
	const demo = "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json"
	dir := t.TempDir()
	rt := filepath.Join(dir, "runtime")
	for name, text := range map[string]string{
		"yakbd-runtime.json":                    `{"touchRuntime":[1],"target":"ios","version":"test","layoutPath":"Keyboard/layout.json"}`,
		"App/App.swift":                         "// app\n",
		"Keyboard/KeyboardViewController.swift": "// keyboard\n",
	} {
		p := filepath.Join(rt, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, se := run("compile", "-target", "ios", demo); code != ExitUsage || !strings.Contains(se, "-runtime is required") {
		t.Errorf("no -runtime: %d %s", code, se)
	}
	if code, _, se := run("compile", "-target", "ios", "-runtime", filepath.Join(rt, "yakbd-runtime.json"), demo); code != ExitUsage || !strings.Contains(se, "not a folder") {
		t.Errorf("-runtime file: %d %s", code, se)
	}
	if code, _, se := run("compile", "-target", "ios", "-runtime", rt, "-team", "nope", demo); code != ExitUsage || !strings.Contains(se, "-team") {
		t.Errorf("bad -team: %d %s", code, se)
	}
	out := filepath.Join(dir, "kb-ios")
	code, so, se := run("compile", "-target", "ios", "-runtime", rt, "-o", out, demo)
	if code != ExitOK || !strings.Contains(so, "app org.yakbd.keyboard.en-t-k0-kbltouch") || !strings.Contains(se, "iosDefault.bundleId") {
		t.Fatalf("compile: %d %s %s", code, so, se)
	}
	for _, p := range []string{"Yakbd.xcodeproj/project.pbxproj", "Keyboard/layout.json", "Plists/Keyboard-Info.plist", "App/App.swift"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(p))); err != nil {
			t.Error(err)
		}
	}
	if code, _, se := run("validate", "-target", "ios", demo); code != ExitOK {
		t.Errorf("validate: %d %s", code, se)
	}
	pinned := filepath.Join(dir, "pinned.kbl.json")
	if code, _, se := run("pin", "-target", "ios", demo, pinned); code != ExitOK {
		t.Errorf("pin: %d %s", code, se)
	}
	if code, _, se := run("compile", "-target", "ios", "-strict-defaults", "-runtime", rt, "-o", out, pinned); code != ExitOK {
		t.Errorf("compile of the pinned file with -strict-defaults: %d %s", code, se)
	}
}
