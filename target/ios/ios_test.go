package ios

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
	iosruntime "github.com/yakbd/yakbd-cli/runtime/ios"
)

func readLayout(t *testing.T, path string) *model.Layout {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(data, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

const examples = "../../testdata/kbl-spec/examples/"

func codes(t *testing.T, l *model.Layout) (map[string]int, *Result) {
	t.Helper()
	res, r := Build(l, Options{})
	n := map[string]int{}
	for _, e := range r.Entries {
		n[e.Code]++
	}
	return n, res
}

func TestDefaults(t *testing.T) {
	l := readLayout(t, examples+"touch-qwerty.kbl.json")
	n, res := codes(t, l)
	if res == nil {
		t.Fatal(n)
	}
	p := res.Pins
	if p.Language != "en" || p.AppName != "" || p.BundleID != "" {
		t.Errorf("pins %+v", p)
	}
	for _, k := range []string{"iosDefault.language", "iosDefault.returnKeyLabels", "iosDefault.popupColumns"} {
		if n[k] != 1 {
			t.Errorf("%s reported %d times", k, n[k])
		}
	}
	var f map[string]any
	if err := json.Unmarshal(res.JSON, &f); err != nil || f["target"] != "ios" || f["hardware"] != nil {
		t.Errorf("touch file: %v %v", err, f["target"])
	}
	if len(res.Touch.File.UI.ReturnKeyLabels) != len(ReturnKeyOrder) {
		t.Errorf("return key labels %v", res.Touch.File.UI.ReturnKeyLabels)
	}
}

func TestPinnedAndLosses(t *testing.T) {
	l := readLayout(t, examples+"touch-onscreen-targets.kbl.json")
	n, res := codes(t, l)
	if res == nil {
		t.Fatal(n)
	}
	if n["ios.hardwareDropped"] != 1 {
		t.Errorf("codes %v", n)
	}
	if res.Pins.PopupColumns != 6 {
		t.Errorf("pins %+v", res.Pins)
	}
	if n["ios.appFieldNotUsed"] != 4 {
		t.Errorf("app fields set but not used: %d entries, want the four app fields", n["ios.appFieldNotUsed"])
	}
	// The app fields are not used (compile writes no app); pin carries them through.
	l.Targets.IOS.ExtensionBundleID = "org.example.other.keyboard"
	if n, res := codes(t, l); res == nil || n["ios.extensionBundleIdNotPrefixed"] != 0 {
		t.Errorf("app fields: %v", n)
	}
	if pinned, r := Pin(l, Options{}); pinned == nil || pinned.Targets.IOS.ExtensionBundleID != "org.example.other.keyboard" {
		t.Errorf("pin dropped a field: %v", r.Summary())
	}
}

func TestEscapeAndNextKeyboard(t *testing.T) {
	l := readLayout(t, examples+"touch-qwerty.kbl.json")
	l.Keys["esc"] = &model.Key{Function: "escape"}
	// A set without systemRow and without a next-keyboard key: rule nextKeyboardKey.
	l.Keys["globe"].Function = ""
	l.Keys["globe"].Output = nil
	l.Touch[0].Layers[0].Rows[0] = append(l.Touch[0].Layers[0].Rows[0], "esc")
	for _, s := range l.Touch {
		s.SystemRow = nil
	}
	n, res := codes(t, l)
	if res == nil {
		t.Fatal(n)
	}
	if n["ios.functionNotSupported"] != 1 || n["iosDefault.nextKeyboardKey"] != 1 {
		t.Errorf("codes %v", n)
	}
	pinned, r := Pin(l, Options{})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	if pinned.Keys[NextKeyboardPin] == nil || pinned.Keys[NextKeyboardPin].Function != "nextKeyboard" {
		t.Fatal("no hw.nextKeyboard key")
	}
	for _, s := range pinned.Touch {
		for _, ly := range s.Layers {
			if last := ly.Rows[len(ly.Rows)-1]; last[0] != NextKeyboardPin {
				t.Errorf("layer %s last row %v", ly.ID, last)
			}
		}
	}
	if n, res := codes(t, pinned); res == nil || n["iosDefault.nextKeyboardKey"] != 0 {
		t.Errorf("pinned file still uses rules: %v", n)
	}
	// The original layout is unchanged.
	if l.Keys[NextKeyboardPin] != nil {
		t.Error("pin changed its input")
	}
}

func TestDerived(t *testing.T) {
	l := readLayout(t, examples+"minimal-qwerty.kbl.json")
	n, res := codes(t, l)
	if res == nil {
		t.Fatal(n)
	}
	if n["iosDefault.touchFromHardware"] != 1 || n["ios.hardwareDropped"] != 0 {
		t.Errorf("codes %v", n)
	}
}

// TestFiles: the keyboard folder holds the embedded runtime byte for byte, the touch runtime file and a plist
// that never asks for full access and names no app; nothing of an app or an Xcode project.
func TestFiles(t *testing.T) {
	l := readLayout(t, examples+"touch-onscreen-targets.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	files := Files(res)
	got := map[string][]byte{}
	for _, f := range files {
		got[f.Path] = f.Data
	}
	n := 0
	err := fs.WalkDir(iosruntime.Files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		want, _ := iosruntime.Files.ReadFile(p)
		if !strings.HasPrefix(p, "Keyboard/") {
			p = "Keyboard/" + p
		}
		if !bytes.Equal(got[p], want) {
			t.Errorf("%s is not the runtime's", p)
		}
		n++
		return nil
	})
	if err != nil || n < 4 {
		t.Fatalf("runtime files %d: %v", n, err)
	}
	if len(files) != n+3 {
		t.Errorf("%d files, want the %d runtime files, layout.json, Info.plist and README.md", len(files), n)
	}
	for _, p := range []string{LayoutPath, PlistPath, "README.md", "Keyboard/KeyboardViewController.swift",
		"Keyboard/Engine/KeyboardEngine.swift"} {
		if got[p] == nil {
			t.Errorf("no %s", p)
		}
	}
	if !bytes.Equal(got[LayoutPath], res.JSON) {
		t.Error("layout.json is not the touch runtime file")
	}
	for p := range got {
		if strings.Contains(p, "xcodeproj") || strings.HasPrefix(p, "App/") || !(strings.HasPrefix(p, "Keyboard/") || p == "README.md") {
			t.Errorf("unexpected file %s", p)
		}
	}
	kb := string(got[PlistPath])
	if !regexp.MustCompile(`<key>RequestsOpenAccess</key>\s*<false/>`).MatchString(kb) || strings.Contains(kb, "<true/>") {
		t.Error("the keyboard asks for full access")
	}
	for _, want := range []string{"<string>com.apple.keyboard-service</string>", "<string>da</string>",
		"<string>" + res.Touch.File.Layout.Name + "</string>", "<string>$(PRODUCT_BUNDLE_IDENTIFIER)</string>",
		"<string>$(MARKETING_VERSION)</string>", "<string>$(PRODUCT_MODULE_NAME).KeyboardViewController</string>"} {
		if !strings.Contains(kb, want) {
			t.Errorf("keyboard plist lacks %s", want)
		}
	}
	if strings.Contains(kb, "org.example") || strings.Contains(string(got["README.md"]), "org.example") {
		t.Error("a bundle id in the output")
	}
	// The same input gives the same folder.
	files2 := Files(res)
	for i := range files {
		if files[i].Path != files2[i].Path || !bytes.Equal(files[i].Data, files2[i].Data) {
			t.Errorf("%s differs between two builds", files[i].Path)
		}
	}
}
