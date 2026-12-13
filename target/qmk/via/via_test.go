package via

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/")

func read(t *testing.T, doc string) *model.Layout {
	t.Helper()
	l, r := kbljson.Read([]byte(doc), "t")
	if l == nil || r.HasErrors() {
		t.Fatal(r.Summary())
	}
	return l
}

func example(t *testing.T, name string) *model.Layout {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/kbl-spec/examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return read(t, string(b))
}

// golden compares got with testdata/name; -update rewrites it.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden file (go test ./target/qmk/via -update rewrites it):\n%s", name, got)
	}
}

// A 2 × 4 board in a 3 × 5 matrix: an AltGr layer, keys the base layer leaves alone (ScrollLock, NumLock: table
// keycodes respelled for VIA), pinned keycodes in QMK's short, long and current spelling.
const board = `{"kbl":"0.12","metadata":{"id":"und","name":"Board \"t\" <1>"},
"positions":{"KeyA":{},"KeyB":{},"ScrollLock":{},"NumLock":{},"AltRight":{},"IntlRo":{},"Lang1":{}},
"hardware":{"layers":[
 {"modifiers":[[]],"bindings":{"KeyA":"a","KeyB":"b"}},
 {"modifiers":[["altR"]],"bindings":{"KeyA":"æ"}}]},
"hostLayout":{"characters":{"a":{"position":"KeyA"},"b":{"position":"KeyB"},"æ":{"position":"KeyQ","modifiers":["altR"]}}},
"targets":{"qmk":{"keyboard":"k","layout":"LAYOUT","matrix":{"rows":3,"cols":5},
  "keys":[{"position":"KeyA","matrix":[0,0]},{"position":"KeyB","matrix":[0,1]},{"position":"ScrollLock","matrix":[0,2]},{"position":"NumLock","matrix":[0,4]},
   {"position":"AltRight","matrix":[2,0]},{"position":"IntlRo","matrix":[2,1],"keycode":"LSFT(KC_INT1)"},{"position":"Lang1","matrix":[2,2],"keycode":"KC_LANGUAGE_1"},{"matrix":[2,4],"keycode":"KC_NUM"}],
  "layers":[{"modifiers":["altR"],"keys":["AltRight"]}]},
  "via":{"vendorId":"0xFEED","productId":"0x6060"},"vial":{"uid":"18446744073709551615","layoutOptions":3}}}`

func TestVIAFile(t *testing.T) {
	data, r := VIAFile(read(t, board), nil)
	if data == nil {
		t.Fatal(r.Summary())
	}
	golden(t, "board.layout.json", data)
	var f struct {
		Name            string          `json:"name"`
		VendorProductID int64           `json:"vendorProductId"`
		Layers          [][]string      `json:"layers"`
		Macros          json.RawMessage `json:"macros"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Name != `Board "t" <1>` || f.VendorProductID != 0xFEED*65536+0x6060 || f.Macros != nil {
		t.Errorf("name %q, vendorProductId %d, macros %s", f.Name, f.VendorProductID, f.Macros)
	}
	if len(f.Layers) != 2 || len(f.Layers[0]) != 15 || len(f.Layers[1]) != 15 {
		t.Fatalf("layers: %v", f.Layers)
	}
	want := []string{"KC_A", "KC_B", "KC_SLCK", "KC_NO", "KC_NLCK", "KC_NO", "KC_NO", "KC_NO", "KC_NO", "KC_NO",
		"MO(1)", "LSFT(KC_RO)", "KC_HAEN", "KC_NO", "KC_NLCK"}
	if got := strings.Join(f.Layers[0], " "); got != strings.Join(want, " ") {
		t.Errorf("layer 0: %s\nwant     %s", got, strings.Join(want, " "))
	}
	if f.Layers[1][0] != "RALT(KC_Q)" || f.Layers[1][3] != "KC_NO" || f.Layers[1][10] != "KC_TRNS" {
		t.Errorf("layer 1: %v", f.Layers[1])
	}
	codes := strings.Join(r.Codes(), " ")
	if !strings.Contains(codes, "qmkDefault.viaName") || strings.Contains(codes, "qmkDefault.matrix") {
		t.Errorf("report: %s", codes)
	}
}

func TestVialFile(t *testing.T) {
	data, r := VialFile(read(t, board), nil)
	if data == nil {
		t.Fatal(r.Summary())
	}
	golden(t, "board.vil", data)
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var f map[string]any
	if err := d.Decode(&f); err != nil {
		t.Fatal(err)
	}
	if f["uid"] != json.Number("18446744073709551615") || f["version"] != json.Number("1") || f["layout_options"] != json.Number("3") {
		t.Errorf("uid %v, version %v, layout_options %v", f["uid"], f["version"], f["layout_options"])
	}
	if _, ok := f["macro"]; ok {
		t.Error("a macro member: Vial would replace the board's macros with it")
	}
	for _, k := range []string{"tap_dance", "combo", "key_override", "alt_repeat_key", "settings", "encoder_layout", "vial_protocol", "via_protocol"} {
		if _, ok := f[k]; !ok {
			t.Errorf("no %s", k)
		}
	}
	layout := f["layout"].([]any)
	if len(layout) != 2 || len(layout[0].([]any)) != 3 || len(layout[0].([]any)[2].([]any)) != 5 {
		t.Fatalf("layout shape: %v", layout)
	}
	if got := layout[0].([]any)[2].([]any)[1]; got != "LSFT(KC_RO)" {
		t.Errorf("layer 0 [2,1] = %v", got)
	}
	if enc := f["encoder_layout"].([]any); len(enc) != 2 {
		t.Errorf("encoder_layout: %v", enc)
	}
	if codes := strings.Join(r.Codes(), " "); strings.Contains(codes, "qmkDefault.vialUid") || strings.Contains(codes, "qmkDefault.vialLayoutOptions") {
		t.Errorf("report: %s", codes)
	}
}

// TestDefaults: the Vial rules and the matrix rule when the file is silent.
func TestDefaults(t *testing.T) {
	doc := strings.Replace(strings.Replace(board, `"matrix":{"rows":3,"cols":5},`, "", 1),
		`,"vial":{"uid":"18446744073709551615","layoutOptions":3}`, "", 1)
	data, r := VialFile(read(t, doc), nil)
	if data == nil {
		t.Fatal(r.Summary())
	}
	if !bytes.Contains(data, []byte("\"uid\": 0,")) || !bytes.Contains(data, []byte("\"layout_options\": 0,")) {
		t.Errorf("defaults not written:\n%s", data)
	}
	codes := strings.Join(r.Codes(), " ")
	for _, k := range []string{"qmkDefault.vialUid", "qmkDefault.vialLayoutOptions", "qmkDefault.matrix", "qmkDefault.layerCount"} {
		if !strings.Contains(codes, k) {
			t.Errorf("no %s in %s", k, codes)
		}
	}
}

// TestRefusals: every refusal names its way through the file (R1-R2).
func TestRefusals(t *testing.T) {
	cases := []struct {
		name, from, to, kind string
		vial                 bool
	}{
		{"no ids", `"via":{"vendorId":"0xFEED","productId":"0x6060"},`, "", "qmk.viaIdMissing", false},
		{"no matrix place", `{"position":"KeyB","matrix":[0,1]}`, `{"position":"KeyB"}`, "qmk.matrixMissing", true},
		{"outside the matrix", `"matrix":{"rows":3,"cols":5}`, `"matrix":{"rows":2,"cols":5}`, "qmk.matrixMissing", true},
		{"too many layers", `"layers":[{"modifiers":["altR"],"keys":["AltRight"]}]}`, `"layers":[{"modifiers":["altR"],"keys":["AltRight"]}],"layerCount":1}`, "qmk.tooManyLayers", false},
	}
	for _, c := range cases {
		doc := strings.Replace(board, c.from, c.to, 1)
		if doc == board {
			t.Fatalf("%s: case does not change the document", c.name)
		}
		l := read(t, doc)
		var data []byte
		var r *loss.Report
		if c.vial {
			data, r = VialFile(l, nil)
		} else {
			data, r = VIAFile(l, nil)
		}
		if data != nil {
			t.Errorf("%s: written", c.name)
		}
		found := false
		for _, e := range r.Entries {
			if e.Code == c.kind && e.Severity == loss.Error {
				found = true
				if !strings.Contains(e.Message, "in the file: ") || !strings.Contains(e.Message, "targets.") {
					t.Errorf("%s: no way through the file in %q", c.name, e.Message)
				}
			}
		}
		if !found {
			t.Errorf("%s: no error %s in %s", c.name, c.kind, r.Summary())
		}
	}
}

// TestTooManyLayersAccepted: accepted, the layers past layerCount are left out and their layer keys hold KC_NO.
func TestTooManyLayersAccepted(t *testing.T) {
	doc := strings.Replace(strings.Replace(board, `"layers":[{"modifiers":["altR"],"keys":["AltRight"]}]}`,
		`"layers":[{"modifiers":["altR"],"keys":["AltRight"]}],"layerCount":1}`, 1),
		`"via":{"vendorId":"0xFEED","productId":"0x6060"}`, `"via":{"vendorId":"0xFEED","productId":"0x6060","onLoss":{"kinds":{"qmk.tooManyLayers":"accept"}}}`, 1)
	data, r := VIAFile(read(t, doc), nil)
	if data == nil {
		t.Fatal(r.Summary())
	}
	var f struct{ Layers [][]string }
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Layers) != 1 || f.Layers[0][10] != "KC_NO" {
		t.Errorf("layers: %v", f.Layers)
	}
}

// TestExamples writes the spec's qmk example that adds VIA.
func TestExamples(t *testing.T) {
	for _, name := range []string{"qmk-ansi-colemak"} {
		l := example(t, name+".kbl.json")
		data, r := VIAFile(l, nil)
		if data == nil {
			t.Fatalf("%s: %s", name, r.Summary())
		}
		golden(t, name+".layout.json", data)
		data, r = VialFile(l, nil)
		if data == nil {
			t.Fatalf("%s: %s", name, r.Summary())
		}
		golden(t, name+".vil", data)
	}
}

// TestUnchecked: a pinned keycode with names outside the position table is written as it stands, with a warning
// that names them.
func TestUnchecked(t *testing.T) {
	doc := strings.Replace(board, `"keycode":"KC_NUM"`, `"keycode":"LT(1, KC_VOLU)"`, 1)
	data, r := VialFile(read(t, doc), nil)
	if data == nil || !bytes.Contains(data, []byte(`"LT(1, KC_VOLU)"`)) {
		t.Fatalf("not written as it stands: %s\n%s", r.Summary(), data)
	}
	var found int
	for _, e := range r.Entries {
		if e.Code == KindUnchecked {
			found++
			if e.Severity != loss.Warning || e.Where.Path != "/targets/qmk/keys/7/keycode" || strings.Join(e.Detail["names"].([]string), " ") != "LT KC_VOLU" {
				t.Errorf("entry: %+v", e)
			}
		}
	}
	if found != 1 {
		t.Errorf("%d %s entries in %s", found, KindUnchecked, r.Summary())
	}
	if _, r := VIAFile(read(t, board), nil); strings.Contains(strings.Join(r.Codes(), " "), KindUnchecked) {
		t.Errorf("table names reported: %s", r.Summary())
	}
}
