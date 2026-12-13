package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIOS runs the ios target's commands end to end: compile writes the keyboard folder, no app.
func TestIOS(t *testing.T) {
	demo := withOutputs(t, "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json", t.TempDir(), "ios")
	dir := t.TempDir()
	if code, _, se := run("compile", "-target", "ios", "-runtime", dir, demo); code != ExitUsage || !strings.Contains(se, "-runtime") {
		t.Errorf("-runtime is gone: %d %s", code, se)
	}
	out := filepath.Join(dir, "kb-ios")
	code, so, se := run("compile", "-target", "ios", "-o", out, demo)
	if code != ExitOK || !strings.Contains(so, "keyboard extension sources") || strings.Contains(se, "iosDefault.bundleId") {
		t.Fatalf("compile: %d %s %s", code, so, se)
	}
	for _, p := range []string{"README.md", "Keyboard/layout.json", "Keyboard/Info.plist", "Keyboard/KeyboardViewController.swift",
		"Keyboard/Engine/KeyboardEngine.swift"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(p))); err != nil {
			t.Error(err)
		}
	}
	for _, p := range []string{"Yakbd.xcodeproj", "App", "Plists"} {
		if _, err := os.Stat(filepath.Join(out, p)); err == nil {
			t.Errorf("%s written", p)
		}
	}
	if code, _, se := run("validate", "-target", "ios", demo); code != ExitOK {
		t.Errorf("validate: %d %s", code, se)
	}
	pinned := filepath.Join(dir, "pinned.kbl.json")
	if code, _, se := run("pin", "-target", "ios", demo, pinned); code != ExitOK {
		t.Errorf("pin: %d %s", code, se)
	}
	if code, _, se := run("compile", "-target", "ios", "-strict-defaults", "-o", out, pinned); code != ExitOK {
		t.Errorf("compile of the pinned file with -strict-defaults: %d %s", code, se)
	}
}
