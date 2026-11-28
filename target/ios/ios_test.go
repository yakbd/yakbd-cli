package ios

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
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

const (
	examples = "../../testdata/kbl-spec/examples/"
	manifest = `{"touchRuntime":[1],"target":"ios","version":"0.1.0","layoutPath":"Keyboard/layout.json"}`
)

// fakeRuntime writes a runtime source folder of the YAKBD runtime's shape.
func fakeRuntime(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		ManifestName:                            manifest,
		"LICENSE":                               "MIT-0\n",
		"App/HostApp.swift":                     "// app\n",
		"Keyboard/KeyboardViewController.swift": "// keyboard\n",
		"Keyboard/View/KeyView.swift":           "// view\n",
		"Engine/Engine.swift":                   "// engine\n",
		"Engine/.hidden.swift":                  "// not copied\n",
		"Tests/EngineTests.swift":               "// not copied\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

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
	if p.BundleID != "org.yakbd.keyboard.en-t-k0-kbltouch" || p.ExtensionBundleID != p.BundleID+".extension" ||
		p.AppName != "Touch QWERTY (example)" || p.Language != "en" || p.BundleVersion != "0.1.0" {
		t.Errorf("pins %+v", p)
	}
	for _, k := range []string{"iosDefault.appName", "iosDefault.bundleId", "iosDefault.extensionBundleId",
		"iosDefault.language", "iosDefault.bundleVersion", "iosDefault.returnKeyLabels", "iosDefault.popupColumns"} {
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
	if n["ios.hardwareDropped"] != 1 || n["iosDefault.bundleId"] != 0 || n["iosDefault.appName"] != 0 {
		t.Errorf("codes %v", n)
	}
	if res.Pins.ExtensionBundleID != "org.example.keyboards.da-touch.keyboard" || res.Pins.PopupColumns != 6 {
		t.Errorf("pins %+v", res.Pins)
	}

	l.Targets.IOS.ExtensionBundleID = "org.example.other.keyboard"
	if n, res := codes(t, l); res != nil || n["ios.extensionBundleIdNotPrefixed"] != 1 {
		t.Errorf("unprefixed extension id: %v", n)
	}
	l.Targets.IOS.ExtensionBundleID = "org.example.keyboards.da-touchy"
	if n, res := codes(t, l); res != nil || n["ios.extensionBundleIdNotPrefixed"] != 1 {
		t.Errorf("prefix without a dot: %v", n)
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
	if n, res := codes(t, pinned); res == nil || n["iosDefault.nextKeyboardKey"] != 0 || n["iosDefault.bundleId"] != 0 {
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

func TestManifest(t *testing.T) {
	for _, m := range []string{
		`{"touchRuntime":[1],"target":"androidime","version":"1","layoutPath":"Keyboard/layout.json"}`,
		`{"touchRuntime":[2],"target":"ios","version":"1","layoutPath":"Keyboard/layout.json"}`,
		`{"touchRuntime":[1],"target":"ios","version":"1","layoutPath":"App/layout.json"}`,
		`{"touchRuntime":[1],"target":"ios","version":"1","layoutPath":"Keyboard/../x.json"}`,
		`{"touchRuntime":[1],"target":"ios","version":"1","layoutPath":"Keyboard/l.json","extra":1}`,
	} {
		if _, err := ReadManifest(fakeRuntime(t, m)); err == nil {
			t.Errorf("accepted %s", m)
		}
	}
	if _, err := ReadManifest(t.TempDir()); err == nil {
		t.Error("accepted a folder without a manifest")
	}
}

var idRE = regexp.MustCompile(`\b[0-9A-F]{24}\b`)

func TestProject(t *testing.T) {
	l := readLayout(t, examples+"touch-onscreen-targets.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	files, m, err := Project(fakeRuntime(t, manifest), res, ProjectOptions{Team: "ABCDE12345"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "0.1.0" {
		t.Errorf("manifest %+v", m)
	}
	got := map[string][]byte{}
	for _, f := range files {
		got[f.Path] = f.Data
	}
	for _, p := range []string{"App/HostApp.swift", "Keyboard/KeyboardViewController.swift", "Keyboard/View/KeyView.swift",
		"Engine/Engine.swift", "Keyboard/layout.json", "LICENSE", ManifestName, "Plists/App-Info.plist",
		"Plists/Keyboard-Info.plist", "Yakbd.xcodeproj/project.pbxproj",
		"Yakbd.xcodeproj/xcshareddata/xcschemes/YakbdApp.xcscheme", "README.txt"} {
		if got[p] == nil {
			t.Errorf("no %s", p)
		}
	}
	for _, p := range []string{"Engine/.hidden.swift", "Tests/EngineTests.swift", "NOTICE"} {
		if got[p] != nil {
			t.Errorf("%s copied", p)
		}
	}
	if string(got["Keyboard/layout.json"]) != string(res.JSON) {
		t.Error("layout.json is not the touch runtime file")
	}

	kb := string(got["Plists/Keyboard-Info.plist"])
	if !regexp.MustCompile(`<key>RequestsOpenAccess</key>\s*<false/>`).MatchString(kb) || strings.Contains(kb, "<true/>") {
		t.Error("the keyboard asks for full access")
	}
	for _, want := range []string{"<string>com.apple.keyboard-service</string>", "<string>da</string>",
		"<string>Dansk (eksempel)</string>", "<string>0.2.1</string>"} {
		if !strings.Contains(kb, want) {
			t.Errorf("keyboard plist lacks %s", want)
		}
	}

	pbx := string(got["Yakbd.xcodeproj/project.pbxproj"])
	// Every object is defined once; every id used is defined; every object but the root is used.
	defs := regexp.MustCompile(`(?m)^\t\t([0-9A-F]{24})\b`).FindAllStringSubmatch(pbx, -1)
	defined := map[string]int{}
	for _, d := range defs {
		defined[d[1]]++
	}
	used := map[string]int{}
	for _, id := range idRE.FindAllString(pbx, -1) {
		used[id]++
	}
	for id, n := range defined {
		if n != 1 {
			t.Errorf("%s defined %d times", id, n)
		}
		if used[id] < 2 && !strings.Contains(pbx, "rootObject = "+id) {
			t.Errorf("%s is never referenced", id)
		}
	}
	for id := range used {
		if defined[id] == 0 {
			t.Errorf("%s referenced but not defined", id)
		}
	}
	for _, want := range []string{`PRODUCT_BUNDLE_IDENTIFIER = "org.example.keyboards.da-touch";`,
		`PRODUCT_BUNDLE_IDENTIFIER = "org.example.keyboards.da-touch.keyboard";`, "DEVELOPMENT_TEAM = ABCDE12345;",
		"KeyView.swift in Sources", "HostApp.swift in Sources", "layout.json in Resources", "dstSubfolderSpec = 13;"} {
		if !strings.Contains(pbx, want) {
			t.Errorf("project lacks %q", want)
		}
	}
	// Balanced braces and parentheses.
	if strings.Count(pbx, "{") != strings.Count(pbx, "}") || strings.Count(pbx, "(") != strings.Count(pbx, ")") {
		t.Error("unbalanced project file")
	}
	scheme := string(got["Yakbd.xcodeproj/xcshareddata/xcschemes/YakbdApp.xcscheme"])
	if !strings.Contains(scheme, objID("target:"+AppTarget)) {
		t.Error("the scheme does not name the app target")
	}
	// The same input gives the same project.
	files2, _, _ := Project(fakeRuntime(t, manifest), res, ProjectOptions{Team: "ABCDE12345"})
	for i := range files {
		if files[i].Path != files2[i].Path || string(files[i].Data) != string(files2[i].Data) {
			t.Errorf("%s differs between two builds", files[i].Path)
		}
	}
}
