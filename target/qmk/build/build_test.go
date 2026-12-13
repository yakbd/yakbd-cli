package build

import (
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

func example(t *testing.T, name string) *model.Layout {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/kbl-spec/examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, name)
	if l == nil || r.HasErrors() {
		t.Fatal(r.Summary())
	}
	return l
}

// TestExamples builds the spec's two qmk examples.
func TestExamples(t *testing.T) {
	for _, name := range []string{"qmk-ansi-colemak.kbl.json", "qmk-ortho-altgr-layer.kbl.json"} {
		l := example(t, name)
		res, r := Build(l, Options{})
		if res == nil {
			t.Fatalf("%s: %s", name, r.Summary())
		}
		t.Logf("%s\n%s\n%s", name, r.Summary(), KeymapJSON(res))
	}
}

const small = `{"kbl":"0.12","metadata":{"id":"und","name":"t"},
"positions":{"KeyA":{},"KeyB":{},"KeyC":{},"KeyD":{},"KeyE":{},"ShiftLeft":{},"AltRight":{},"F13":{}},
"keys":{"m":{"output":["x",{"marker":"m"}]}},
"deadKeys":{"acute":{"spacing":"´","entries":[{"base":"e","result":"é"}]}},
"hardware":{"layers":[
 {"modifiers":[[]],"bindings":{"KeyA":"a","KeyB":{"deadKey":"acute"},"KeyC":"ab","KeyD":{"output":""},"KeyE":"€","AltRight":"x","F13":"z"}},
 {"modifiers":[["altR"]],"bindings":{"KeyA":"æ","KeyC":"z","KeyE":"€"}}]},
"hostLayout":{"name":"H","characters":{"a":{"position":"KeyA"},"€":{"position":"KeyE","modifiers":["shift","altR"]},"æ":{"position":"KeyQ","modifiers":["altR"]},"x":{"position":"F24"}}},
"targets":{"qmk":{"keyboard":"k","layout":"LAYOUT","keys":[{"position":"KeyA","matrix":[0,0]},{"position":"KeyB","matrix":[0,1]},{"position":"KeyC","matrix":[0,2]},
  {"position":"KeyD","matrix":[0,3]},{"position":"KeyE","matrix":[1,0]},{"position":"ShiftLeft","matrix":[1,1]},{"position":"AltRight","matrix":[1,2]},{"matrix":[1,3]}],
  "layers":[{"modifiers":["altR"],"keys":["AltRight"]}],"onLoss":{"default":"accept"}}}}`

func read(t *testing.T, doc string) *model.Layout {
	t.Helper()
	l, r := kbljson.Read([]byte(doc), "t")
	if l == nil || r.HasErrors() {
		t.Fatal(r.Summary())
	}
	return l
}

// TestCells: the base layer and a built layer of targets/qmk.md §4-§5, with every left-out kind.
func TestCells(t *testing.T) {
	l := read(t, small)
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	want := [][]string{
		{"KC_A", "KC_NO", "KC_NO", "KC_NO", "RSFT(RALT(KC_E))", "KC_LSFT", "MO(1)", "KC_NO"},
		{"RALT(KC_Q)", "KC_NO", "KC_TRNS", "KC_NO", "RSFT(RALT(KC_E))", "KC_TRNS", "KC_TRNS", "KC_TRNS"},
	}
	for n := range want {
		if got := strings.Join(res.Layers[n], " "); got != strings.Join(want[n], " ") {
			t.Errorf("layer %d: %s\nwant      %s", n, got, strings.Join(want[n], " "))
		}
	}
	codes := strings.Join(r.Codes(), " ")
	for _, k := range []string{"qmk.deadKeyNotCompiled", "qmk.outputNotOneCharacter", "qmk.layerKeyBound", "qmk.positionWithoutBoardKey", "qmk.characterNotTypable"} {
		if !strings.Contains(codes, k) {
			t.Errorf("no %s in %s", k, codes)
		}
	}
	// without the policy: the errors stop the build, each with its way through the file
	l.Targets.QMK.OnLoss = nil
	if res, r := Build(l, Options{}); res != nil {
		t.Error("built with errors")
	} else {
		for _, e := range r.Entries {
			if e.Severity == loss.Error && (e.Detail == nil || e.Detail["inFile"] == nil) {
				t.Errorf("no way through: %s", e)
			}
		}
	}
	l.HostLayout = nil
	l.Targets.QMK.OnLoss = &model.OnLoss{Default: "accept"}
	if _, r := Build(l, Options{}); !strings.Contains(strings.Join(r.Codes(), " "), "qmk.hostLayoutMissing") {
		t.Errorf("no qmk.hostLayoutMissing: %s", r.Summary())
	}
}

// TestPin: a pinned file builds the same keymap and reports no qmkDefault.*; VIA trims the layers past layerCount.
func TestPin(t *testing.T) {
	l := read(t, small)
	l.Targets.Vial = &model.VialTarget{}
	pinned, r := Pin(l, Options{})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	out, wr := kbljson.Write(pinned)
	if out == nil {
		t.Fatal(wr.Summary())
	}
	back := read(t, string(out))
	a, _ := Build(l, Options{})
	b, br := Build(back, Options{})
	if b == nil || string(KeymapJSON(a)) != string(KeymapJSON(b)) {
		t.Fatalf("pinned build differs:\n%s\n%s", KeymapJSON(a), br.Summary())
	}
	for _, e := range br.Entries {
		if strings.HasPrefix(e.Code, "qmkDefault.") {
			t.Errorf("pinned file reports %s", e)
		}
	}
	if p := back.Targets.QMK; p.Matrix == nil || p.Matrix.Rows != 2 || p.Matrix.Cols != 4 || p.LayerCount != 4 || back.Targets.Vial == nil || back.Targets.Vial.UID != "0" || back.Targets.VIA != nil {
		t.Errorf("pins %+v %+v %+v", p, back.Targets.Vial, back.Targets.VIA)
	}
	back.Targets.QMK.LayerCount = 1
	back.Targets.VIA = &model.VIATarget{VendorID: "0x0001", ProductID: "0x0002", OnLoss: back.Targets.QMK.OnLoss}
	v, vr := Build(back, Options{Output: VIA})
	if v == nil || len(v.Layers) != 1 || v.Layers[0][6] != "KC_NO" || !strings.Contains(strings.Join(vr.Codes(), " "), "qmk.tooManyLayers") {
		t.Errorf("VIA with layerCount 1: %+v\n%s", v, vr.Summary())
	}
}
