package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/loss"
)

const layout = `{"kbl": "0.3", "metadata": {"id": "fo-t-k0-test", "name": "Test", "version": "1.2.3"},
 "positions": {"Numpad1": {"numLock": true}, "KeyQ": {}, "KeyW": {}, "KeyE": {}, "KeyR": {}, "KeyT": {}, "KeyY": {}, "KeyU": {},
  "Enter": {}, "Backspace": {}, "Space": {}, "IntlBackslash": {}, "CapsLock": {}},
 "hardware": {"layers": [
  {"modifiers": [[]], "bindings": {"KeyQ": "ð", "KeyW": "w", "KeyE": {"deadKey": "acute"}, "KeyR": {"deadKey": "caron"},
    "KeyT": "ts", "KeyY": "😀", "KeyU": "́", "Enter": "\r", "Backspace": "x", "Numpad1": "1", "Space": " ",
    "IntlBackslash": "<"}},
  {"modifiers": [["shift"], ["caps"]], "bindings": {"KeyQ": "Ð", "KeyW": "W", "Numpad1": "!"}},
  {"modifiers": [["altR"]], "bindings": {"KeyW": "ø", "Space": " "}}
 ]},
 "deadKeys": {"acute": {"spacing": "´", "entries": [{"base": "a", "result": "á"}, {"base": "q", "result": "ǫ"}]},
              "caron": {"spacing": "ˇ", "entries": [{"base": "s", "result": "š"}]}},
 "targets": {"android": {"keys": {"CapsLock": {"keyCode": "KEYCODE_ESCAPE"}}}}}`

func build(t *testing.T, src string) (*Result, *loss.Report) {
	t.Helper()
	l, r := kbljson.Read([]byte(src), "t.kbl.json")
	if l == nil || r.HasErrors() {
		t.Fatalf("read: %s", r.Summary())
	}
	return Build(l, Options{})
}

func TestBuild(t *testing.T) {
	res, r := build(t, layout)
	if res == nil {
		t.Fatalf("build: %s", r.Summary())
	}
	for _, k := range []string{"android.outputMultiCharacter", "android.outputOutsideBmp", "android.combiningIsDeadKey",
		"android.deadKeyEntryDiffers", "android.systemKeyKept", "android.numLockKeyReduced",
		"androidDefault.packageName", "androidDefault.deadKeyAccent", "androidDefault.keyCode"} {
		found := false
		for _, c := range r.Codes() {
			if c == k {
				found = true
			}
		}
		if !found {
			t.Errorf("no %s in %s", k, r.Summary())
		}
	}
	if res.Pins.PackageName != "org.yakbd.keyboard.fo_t_k0_test.kcm" || res.Pins.VersionCode != nil ||
		res.Pins.LayoutName != "fo_t_k0_test" || strings.Join(res.Pins.KeyboardLocale, ",") != "fo" {
		t.Errorf("pins %+v", res.Pins)
	}
	text := string(kcm.Write(res.KCM))
	for _, want := range []string{"map key 58 ESCAPE", "map key 86 PLUS", "key Q {", "'\\u00f0'", "key R {", "'\\u030c'",
		"ctrl:                               fallback LANGUAGE_SWITCH", "numlock:                            '1'",
		"base:                               fallback MOVE_END"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "key ENTER") || strings.Contains(text, "key DEL") || strings.Contains(text, "key ESCAPE") {
		t.Errorf("system key written:\n%s", text)
	}
	// the file reads back and types what the model says
	f, rr := kcm.Read([]byte(text), "x.kcm")
	if f == nil {
		t.Fatalf("written file does not read: %s\n%s", rr.Summary(), text)
	}
	q := f.KeyByCode("Q")
	cases := map[int]uint16{0: 0xf0, StShift: 0xd0, StCaps: 0xd0, StShift | StCaps: 0xd0, StAltR: 0, StCtrlL: 0}
	for s, want := range cases {
		if got := q.Char(Meta(s)); got != want {
			t.Errorf("Q in %s: %#x, want %#x", StateName(s), got, want)
		}
	}
	if c := f.KeyByCode("E").Char(0); c != 0x0301 {
		t.Errorf("E types %#x", c)
	}
	if c := f.KeyByCode("T").Char(0); c != 0 {
		t.Errorf("multi-character T types %#x", c)
	}
}

func TestErrors(t *testing.T) {
	dup := `{"kbl": "0.3", "metadata": {"id": "en", "name": "x"}, "positions": {"KeyA": {}, "KeyB": {}}, "hardware": {"layers": [{"modifiers": [[]],
	  "bindings": {"KeyA": "a", "KeyB": "b"}}]}, "targets": {"android": {"keys": {"KeyB": {"keyCode": "KEYCODE_A"}}}}}`
	if res, r := build(t, dup); res != nil || !strings.Contains(r.Summary(), "android.keyCodeDuplicate") {
		t.Errorf("duplicate key code: %s", r.Summary())
	}
	unknown := `{"kbl": "0.3", "metadata": {"id": "en", "name": "x"}, "positions": {"KeyA": {}, "KeyB": {}}, "hardware": {"layers": [{"modifiers": [[]],
	  "bindings": {"KeyA": "a"}}]}, "targets": {"android": {"keys": {"KeyA": {"keyCode": "KEYCODE_F13"}}}}}`
	if res, r := build(t, unknown); res != nil || !strings.Contains(r.Summary(), "android.keyCodeUnknown") {
		t.Errorf("unknown key code: %s", r.Summary())
	}
	none := `{"kbl": "0.3", "metadata": {"id": "en", "name": "x"}}`
	if res, r := build(t, none); res != nil || !strings.Contains(r.Summary(), "android.noHardwareLayers") {
		t.Errorf("no layers: %s", r.Summary())
	}
}

func TestRules(t *testing.T) {
	for in, want := range map[string]string{"fo-t-k0-windows": "fo_t_k0_windows", "": "layout", "1abc": "l1abc", "--A--b": "a_b"} {
		if got := PackageSlug(in); got != want {
			t.Errorf("PackageSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSourcePackage(t *testing.T) {
	for _, p := range []string{"a", "org.example.k_1", "_x.Y", "org.is_.kcm"} {
		if SourcePackage(p) != nil {
			t.Errorf("%s refused", p)
		}
	}
	for _, p := range []string{"", "a.", "a..b", "1a", "a.b-c", "org.is.kcm", "com.in.x", "int.x"} {
		if SourcePackage(p) == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if PackageSegment("is") != "is_" || PackageSegment("fo-t-k0-x") != "fo_t_k0_x" {
		t.Error("PackageSegment")
	}
	// a bare keyword id gets a package that compiles
	res, r := build(t, `{"kbl": "0.3", "metadata": {"id": "is", "name": "x"}, "positions": {"KeyQ": {}},
	  "hardware": {"layers": [{"modifiers": [[]], "bindings": {"KeyQ": "q"}}]}}`)
	if res == nil || res.Pins.PackageName != "org.yakbd.keyboard.is_.kcm" {
		t.Errorf("%v %s", res, r.Summary())
	}
}
