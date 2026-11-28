package chromeos

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/chromeos/build"
)

func load(t *testing.T, path string) *model.Layout {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, path)
	if r.HasErrors() {
		t.Fatal(r.Summary())
	}
	return l
}

func TestBuild(t *testing.T) {
	l := load(t, "../../tools/chromeos-check/gen/transforms/layout.kbl.json")
	res, r := build.Build(l, build.Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	d := res.Data
	val := func(code string, mask int) build.Value {
		i, ok := d.Keys[code][itoa(mask)]
		if !ok {
			return build.Value{}
		}
		return d.Values[i]
	}
	for _, c := range []struct {
		code string
		mask int
		want build.Value
	}{
		{"KeyA", 0, build.Value{Text: "a"}},
		{"KeyA", build.Caps, build.Value{Text: "A"}},
		{"KeyA", build.AltR, build.Value{Text: "æ"}},
		{"KeyA", build.CtrlL, build.Value{}}, // U+0001 with Control: the system's shortcut, no loss
		{"KeyE", build.CtrlR, build.Value{Text: "ə"}},
		{"KeyA", build.CustomBit, build.Value{Text: "ā"}},
		{"KeyS", build.AltR, build.Value{}}, // explicit nothing
		{"Quote", 0, build.Value{Dead: "acute"}},
		{"Backspace", 0, build.Value{Backspace: true}},
	} {
		if got := val(c.code, c.mask); got != c.want {
			t.Errorf("%s mask %d: %+v, want %+v", c.code, c.mask, got, c.want)
		}
	}
	if len(d.Simple) != 2 || len(d.Simple[1]) != 1 || len(d.BackspaceRules) != 1 {
		t.Errorf("transforms: %+v / %+v", d.Simple, d.BackspaceRules)
	}
	s := r.Summary()
	for _, k := range []string{"chromeos.transformNotCompiled", "chromeosDefault.engineId"} {
		if !strings.Contains(s, k) {
			t.Errorf("report lacks %s:\n%s", k, s)
		}
	}
	if strings.Contains(s, "chromeos.controlCharacterDropped") {
		t.Errorf("a Control shortcut reported as a loss:\n%s", s)
	}
	if !d.Bidi || len(d.BackspaceCodes) != 1 || len(d.Customs) != 1 || d.Customs[0].Codes[0] != "IntlBackslash" {
		t.Errorf("bidi %v %v customs %+v", d.Bidi, d.BackspaceCodes, d.Customs)
	}
	// the files: a manifest Chrome reads, the runtime, the data; the zip is the same on every build
	fs := Files(res)
	var m map[string]any
	if err := json.Unmarshal(fs[0].Data, &m); err != nil || m["manifest_version"] != float64(3) {
		t.Errorf("manifest: %v %s", err, fs[0].Data)
	}
	if !bytes.HasPrefix(fs[2].Data, []byte("// ")) || !bytes.Contains(fs[2].Data, []byte("self.YAKBD_LAYOUT = {")) {
		t.Errorf("layout.js: %.80s", fs[2].Data)
	}
	z1, _ := Zip(res)
	z2, _ := Zip(res)
	if !bytes.Equal(z1, z2) {
		t.Error("zip differs between builds")
	}
	if len(Expectations(l, res, 0)) < 20 {
		t.Error("few expectations")
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

func TestPinAndShortcuts(t *testing.T) {
	l := load(t, "../../testdata/kbl-spec/examples/latin-altgr-deadkeys.kbl.json")
	pinned, r := build.Pin(l, build.Options{})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	strict := &model.OnLoss{Kinds: map[string]string{"chromeosDefault.*": "error"}}
	if res, r := build.Build(pinned, build.Options{Policy: strict}); res == nil {
		t.Errorf("pinned file still uses defaults:\n%s", r.Summary())
	}
	// an AZERTY-like base layer: KeyQ types a
	l.Hardware.Layers[0].Bindings["KeyQ"] = &model.Binding{Kind: model.BindText, Text: "a"}
	if _, r := build.Build(l, build.Options{}); !strings.Contains(r.Summary(), "chromeos.shortcutsFollowSystemLayout") {
		t.Errorf("no shortcut loss:\n%s", r.Summary())
	}
}

func TestDefaultVersion(t *testing.T) {
	for in, want := range map[string]string{"": "1.0", "0.2.0": "0.2.0", "2.10.3-beta": "2.10.3", "1.02": "1.0",
		"0.0": "1.0", "70000": "1.0", "1.2.3.4.5": "1.2.3.4", "v1": "1.0"} {
		if got := build.DefaultVersion(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
