package touchrt

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/jsonschema"
	"github.com/yakbd/yakbd-cli/model"
)

func read(t *testing.T, path string) *model.Layout {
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

func parse(t *testing.T, s string) *model.Layout {
	t.Helper()
	l, r := kbljson.Read([]byte(s), "test.kbl.json")
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

var testCodes = map[string]string{"KeyQ": "KEYCODE_Q", "KeyW": "KEYCODE_W", "KeyE": "KEYCODE_E", "KeyA": "KEYCODE_A",
	"Digit1": "KEYCODE_1", "Backspace": "KEYCODE_DEL", "Numpad1": "KEYCODE_NUMPAD_1"}

func opts(hw bool) Options {
	o := Options{Target: "androidime", AppName: "Test", Language: "en",
		ReturnKeyDefaults: map[string]string{"default": "⏎", "go": "Go"}, ReturnKeyOrder: []string{"default", "go"}}
	if hw {
		o.Hardware = &HardwareOptions{KeyCode: func(p string) (string, bool, bool) {
			c, ok := testCodes[p]
			return c, true, ok
		}}
	}
	return o
}

// valid checks f against the touch runtime schema and the reference rules.
func valid(t *testing.T, f *File) {
	t.Helper()
	sch, err := os.ReadFile("schema/1/touch-runtime.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := jsonschema.Compile(sch)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Validate(doc) {
		t.Errorf("schema: %v", e)
	}
	for _, e := range Check(f) {
		t.Errorf("reference rule: %s", e)
	}
}

func compile(t *testing.T, l *model.Layout, o Options) *Result {
	t.Helper()
	res, r := Compile(l, o)
	if res == nil {
		t.Fatalf("not compiled:\n%s", r.Summary())
	}
	valid(t, res.File)
	return res
}

func codes(r interface{ Codes() []string }) string { return strings.Join(r.Codes(), " ") }

// TestExamples compiles every spec example that has touch sets or hardware layers.
func TestExamples(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/kbl-spec/examples/*.kbl.json")
	if len(files) == 0 {
		t.Fatal("no examples")
	}
	for _, p := range files {
		t.Run(filepath.Base(p), func(t *testing.T) {
			l := read(t, p)
			res, r := Compile(l, opts(true))
			if res == nil {
				t.Fatalf("not compiled:\n%s", r.Summary())
			}
			valid(t, res.File)
			again, _ := Compile(l, opts(true))
			a, _ := Marshal(res.File)
			b, _ := Marshal(again.File)
			if string(a) != string(b) {
				t.Error("two compiles differ")
			}
		})
	}
}

func TestOnScreenExample(t *testing.T) {
	l := read(t, "../../testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json")
	o := opts(false)
	o.SystemRow = l.Targets.AndroidIME.SystemRow
	res := compile(t, l, o)
	f := res.File
	base := f.Sets[0].Layers[0]
	if n := len(base.Rows); n != 4 {
		t.Fatalf("base has %d rows, want 3 + the system row", n)
	}
	sys := base.Rows[3]
	var ids []string
	for _, p := range sys.Keys {
		ids = append(ids, p.ID)
	}
	if got := strings.Join(ids, " "); got != "@layerSwitch.symbols @nextKeyboard space @enter" {
		t.Errorf("system row %s", got)
	}
	// the space (stretch) takes what the widest row leaves: the row fills the width
	if e := sys.Keys[3]; math.Abs(float64(e.X+e.W)-1) > 1e-9 || math.Abs(float64(sys.Keys[2].X+sys.Keys[2].W-e.X)) > 1e-9 {
		t.Errorf("system row does not fill the width: %+v %+v", sys.Keys[2], e)
	}
	sym := f.Sets[0].Layers[3]
	if sym.ID != "symbols" || sym.Rows[2].Keys[0].Key != "@layerSwitch.base" || f.Keys["@layerSwitch.base"].Label != "ABC" {
		t.Errorf("symbols layer switch: %+v", sym.Rows[2].Keys[0])
	}
	if k := f.Keys["acute"]; k.Input.DeadKey != "acute" || k.Label != "´" {
		t.Errorf("acute %+v", k)
	}
	if f.DeadKeys["acute"].NoMatch != "emitBoth" {
		t.Error("noMatch default")
	}
	tab := f.Sets[1]
	if tab.MinDeviceWidth != 100 || tab.Orientation != "any" {
		t.Errorf("tablet set %d %s", tab.MinDeviceWidth, tab.Orientation)
	}
	last := tab.Layers[0].Rows[3]
	if last.Keys[3].ID != "toSymbols#2" {
		t.Errorf("repeated placement id %s", last.Keys[3].ID)
	}
	if res.PopupColumns != 8 || res.ReturnKeyLabels["go"] != "Go" {
		t.Error("ui defaults")
	}
}

func TestDerived(t *testing.T) {
	l := read(t, "../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	res, r := Compile(l, opts(true))
	if res == nil {
		t.Fatal(r.Summary())
	}
	valid(t, res.File)
	if !strings.Contains(codes(r), "androidimeDefault.touchFromHardware") || !strings.Contains(codes(r), "androidimeDefault.systemRow") {
		t.Errorf("codes %s", codes(r))
	}
	f := res.File
	if len(f.Sets) != 1 || len(f.Sets[0].Layers) != 2 || f.Sets[0].Layers[1].ReturnLayer != "base" {
		t.Fatalf("derived set %+v", f.Sets)
	}
	base := f.Sets[0].Layers[0]
	if p := base.Rows[1].Keys[0]; p.Key != "@hw.base.KeyQ" || f.Keys[p.Key].Input.Text != "q" {
		t.Errorf("first key of row 2: %+v", p)
	}
	row4 := base.Rows[3].Keys
	if row4[0].Key != "@hw.shift" || f.Keys["@hw.shift"].Layer != "shift" || row4[len(row4)-1].Key != "@hw.backspace" {
		t.Errorf("row 4 %v ... %v", row4[0].Key, row4[len(row4)-1].Key)
	}
	if f.Keys["@hw.unshift"].Layer != "base" || f.Keys["@hw.backspace"].Input.Action != "backspace" {
		t.Error("unshift/backspace")
	}
	if res.Derived == nil || res.DerivedKeys["hw.base.KeyQ"] == nil {
		t.Error("derived set for pin")
	}
	// the hardware map
	var none *HardwareState
	for _, s := range f.Hardware.States {
		if len(s.Mods) == 0 {
			none = s
		}
	}
	if none == nil || none.Keys["KEYCODE_Q"].Text != "q" {
		t.Fatalf("no state: %+v", none)
	}
}

func TestGeometry(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},
	 "keys":{"wide":{"output":"w","width":2},"st":{"output":"s","stretch":true},"g":{"gap":true,"width":0.5},"sh":{"function":"shift","layerId":"shift"}},
	 "touch":[{"layers":[{"id":"base","rowHeights":[2,1,1],"rows":[["a","b","c","d"],["wide","st"],["g","a"]]},
	   {"id":"shift","returnLayerId":"base","rows":[["A","sh"]]}]}]}`)
	f := compile(t, l, opts(false)).File
	rows := f.Sets[0].Layers[0].Rows
	if rows[0].H != 0.5 || rows[1].Y != 0.5 || rows[2].Y != 0.75 {
		t.Errorf("heights %v %v %v", rows[0].H, rows[1].Y, rows[2].Y)
	}
	// row 2: total 3 of 4, st takes the leftover 1
	if k := rows[1].Keys; k[0].W != 0.5 || k[1].X != 0.5 || k[1].W != 0.5 {
		t.Errorf("stretch row %+v %+v", k[0], k[1])
	}
	// row 3: gap 0.5 + a 1 = 1.5 of 4, no stretch: 1.25 before; the gap is not placed
	if k := rows[2].Keys; len(k) != 1 || k[0].X != Frac((1.25+0.5)/4) {
		t.Errorf("centred row %+v", k)
	}
	if rows[2].Keys[0].ID != "a#2" {
		t.Errorf("second a: %s", rows[2].Keys[0].ID)
	}
}

func TestInputsAndLabels(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},
	 "variables":[{"id":"v","type":"string","value":"\\u{1F600}"}],
	 "keys":{"bs":{"function":"backspace"},"tab":{"function":"tab"},"nk":{"function":"nextKeyboard"},
	  "mk":{"output":[{"marker":"m1"},"x"]},"var":{"output":[{"variable":"v"}]},"cmb":{"output":"́"},
	  "nothing":{"output":""},"esc":{"function":"escape"},"sym":{"layerId":"base"},"at":{"output":"@"},
	  "@odd":{"output":"o"},"dk":{"deadKey":"grave"},"del":{"output":"\b"}},
	 "deadKeys":{"grave":{"spacing":"\u0060","entries":[{"base":"a","result":"à"}],"noMatch":"emitText"}},
	 "displays":{"entries":[{"keyId":"at","display":"AT"}],"baseCharacter":"◌"},
	 "touch":[{"layers":[{"id":"base","rows":[["bs","tab","nk","mk","var","cmb","nothing","esc","sym","at","@odd","dk","del"]]}]}]}`)
	f := compile(t, l, opts(false)).File
	k := f.Keys
	check := func(id string, want string) {
		t.Helper()
		b, _ := json.Marshal(k[id])
		if string(b) != want {
			t.Errorf("%s: %s, want %s", id, b, want)
		}
	}
	check("bs", `{"function":"backspace","input":{"action":"backspace"}}`)
	check("tab", `{"function":"tab","input":{"text":"\t"}}`)
	check("nk", `{"function":"nextKeyboard","input":{"action":"nextKeyboard"}}`)
	check("mk", `{"label":"x","input":{"text":"`+"﷐"+`x"}}`)
	check("var", `{"label":"😀","input":{"text":"😀"}}`)
	check("cmb", `{"label":"◌́","input":{"text":"́"}}`)
	check("nothing", `{"input":{"text":""}}`)
	check("esc", `{"function":"escape","input":{"action":"escape"}}`)
	check("sym", `{"label":"base","layer":"base"}`)
	check("at", `{"label":"AT","input":{"text":"@"}}`)
	check("@@odd", `{"label":"o","input":{"text":"o"}}`)
	check("dk", `{"label":"`+"`"+`","input":{"deadKey":"grave"}}`)
	check("del", `{"input":{"action":"backspace"}}`)
	if f.DeadKeys["grave"].NoMatch != "emitText" {
		t.Error("noMatch")
	}
}

func TestGesturesAndLosses(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},
	 "keys":{"e":{"output":"e","longPressKeyIds":["e1","e2"],"longPressDefaultKeyId":"e2","multiTapKeyIds":["e1"],"flickId":"fe"},
	  "e1":{"output":"é","longPressKeyIds":["e3"]},"e2":{"output":"è"},"e3":{"output":"ê"},"up":{"output":"E"}},
	 "flicks":{"fe":{"segments":[{"directions":["n"],"keyId":"up"},{"directions":["n","e"],"keyId":"e3"}]}},
	 "transforms":{"simple":[{"transforms":[{"from":"e'","to":"é"}]},{"reorders":[{"from":"a","order":1}]}]},
	 "touch":[{"layers":[{"id":"base","rows":[["e"]]}]}]}`)
	res, r := Compile(l, opts(false))
	if res == nil {
		t.Fatal(r.Summary())
	}
	valid(t, res.File)
	b, _ := json.Marshal(res.File.Keys["e"])
	if string(b) != `{"label":"e","input":{"text":"e"},"longPress":["e1","e2"],"longPressDefault":1,"multiTap":["e1"],"flicks":[{"direction":"n","key":"up"}]}` {
		t.Errorf("e: %s", b)
	}
	if res.File.Keys["e3"] == nil {
		t.Error("the long press of a long-press key is in keys (closure)")
	}
	c := codes(r)
	for _, want := range []string{"androidime.flickPathDropped", "androidime.transformNotCompiled"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %s in %s", want, c)
		}
	}
	if g := res.File.Transforms.Simple; len(g) != 1 || g[0][0] != (Rule{From: "e'", To: "é"}) {
		t.Errorf("transforms %+v", g)
	}
}

func TestHardware(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},
	 "positions":{"Numpad1":{"numLock":true},"KeyQ":{},"KeyW":{},"KeyE":{},"KeyA":{},"KeyZ":{},"Backspace":{}},
	 "deadKeys":{"acute":{"spacing":"´","entries":[{"base":"a","result":"á"}]}},
	 "hardware":{"layers":[
	  {"modifiers":[[]],"bindings":{"KeyQ":"q","KeyE":{"deadKey":"acute"},"KeyA":"a","Backspace":"\b","Numpad1":"1","KeyZ":"z"}},
	  {"modifiers":[["shift"]],"bindings":{"KeyQ":"Q"}},
	  {"modifiers":[["altR"]],"bindings":{"KeyW":"ø"}},
	  {"modifiers":[["ctrlL"]],"bindings":{"KeyQ":{"output":""}}},
	  {"modifiers":[["other"]],"bindings":{"KeyA":"x"}}]},
	 "touch":[{"layers":[{"id":"base","rows":[["q"]]}]}]}`)
	res, r := Compile(l, opts(true))
	if res == nil {
		t.Fatal(r.Summary())
	}
	valid(t, res.File)
	st := map[string]*HardwareState{}
	for _, s := range res.File.Hardware.States {
		st[strings.Join(s.Mods, "+")] = s
	}
	in := func(mods, code string) string {
		s := st[mods]
		if s == nil || s.Keys[code] == nil {
			return "-"
		}
		b, _ := json.Marshal(s.Keys[code])
		return string(b)
	}
	for _, c := range []struct{ mods, code, want string }{
		{"", "KEYCODE_Q", `{"text":"q"}`},
		{"", "KEYCODE_E", `{"deadKey":"acute"}`},
		{"", "KEYCODE_DEL", `{"action":"backspace"}`},
		{"shift", "KEYCODE_Q", `{"text":"Q"}`},
		{"shift+altR", "KEYCODE_A", `{"text":"x"}`}, // no layer: the other layer
		{"shift", "KEYCODE_A", "-"},                 // the shift layer has no binding
		{"altR", "KEYCODE_W", `{"text":"ø"}`},
		{"ctrl", "KEYCODE_Q", `{"text":""}`}, // ctrlL widened: swallowed
		{"ctrl", "KEYCODE_A", "-"},           // other does not apply with ctrl
		{"altL", "KEYCODE_A", "-"},
		{"caps", "KEYCODE_Q", `{"text":"q"}`}, // caps lock fallback
	} {
		if got := in(c.mods, c.code); got != c.want {
			t.Errorf("[%s] %s: %s, want %s", c.mods, c.code, got, c.want)
		}
	}
	if s := st[""]; len(s.NumLock) != 1 || s.NumLock[0] != "KEYCODE_NUMPAD_1" {
		t.Errorf("numLock %v", s.NumLock)
	}
	c := codes(r)
	for _, want := range []string{"androidime.keyCodeMissing", "androidime.sideModifierWidened", "androidimeDefault.keyCode"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %s in %s", want, c)
		}
	}
}

func TestNoTouchLayout(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},"keys":{"a":{"output":"a"}}}`)
	res, r := Compile(l, opts(false))
	if res != nil || !strings.Contains(codes(r), "androidime.noTouchLayout") {
		t.Errorf("%v %s", res, codes(r))
	}
}

func TestUnresolvedSystemRowKey(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},"touch":[{"systemRow":true,"layers":[{"id":"base","rows":[["a"]]}]}]}`)
	o := opts(false)
	o.SystemRow = []model.SystemRowItem{{KeyID: "nope"}}
	if res, r := Compile(l, o); res != nil || !strings.Contains(codes(r), "general.unresolvedReference") {
		t.Errorf("%v %s", res, codes(r))
	}
}

// TestSchemaCases: the touch runtime schema compiles, has no $id (it is not published anywhere) and a description
// on every property and $defs entry; every testdata/schema/1/valid/*.json is accepted and meets the reference rules
// of docs/touch-runtime.md §8, every invalid/*.json is rejected.
func TestSchemaCases(t *testing.T) {
	data, err := os.ReadFile("schema/1/touch-runtime.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := jsonschema.Compile(data)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if _, ok := root["$id"]; ok {
		t.Error("the schema has an $id; it is not served, so it has none")
	}
	describedProps(t, root, "#")
	defs, _ := root["$defs"].(map[string]any)
	for name, d := range defs {
		if m, _ := d.(map[string]any); m["description"] == nil {
			t.Errorf("$defs/%s has no description", name)
		}
	}
	for _, kind := range []string{"valid", "invalid"} {
		files, _ := filepath.Glob("testdata/schema/1/" + kind + "/*.json")
		if len(files) == 0 {
			t.Fatalf("no %s cases", kind)
		}
		for _, p := range files {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := jsonschema.Decode(b)
			if err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			errs := s.Validate(doc)
			if kind == "invalid" {
				if len(errs) == 0 {
					t.Errorf("%s: the schema accepts it", p)
				}
				continue
			}
			for _, e := range errs {
				t.Errorf("%s: %v", p, e)
			}
			var f File
			if err := json.Unmarshal(b, &f); err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			for _, e := range Check(&f) {
				t.Errorf("%s: reference rule: %s", p, e)
			}
		}
	}
}

// describedProps reports every property of a schema object, at any depth, that has no description.
func describedProps(t *testing.T, v any, at string) {
	t.Helper()
	switch v := v.(type) {
	case map[string]any:
		if props, ok := v["properties"].(map[string]any); ok {
			for name, p := range props {
				if m, _ := p.(map[string]any); m["description"] == nil {
					t.Errorf("%s/properties/%s has no description", at, name)
				}
			}
		}
		for k, c := range v {
			describedProps(t, c, at+"/"+k)
		}
	case []any:
		for i, c := range v {
			describedProps(t, c, at+"/"+strconv.Itoa(i))
		}
	}
}

// UnmarshalJSON reads {"text"}, {"deadKey"} or {"action"} (for the schema cases; the tool only writes the file).
func (in *Input) UnmarshalJSON(b []byte) error {
	var m struct {
		Text    *string `json:"text"`
		DeadKey string  `json:"deadKey"`
		Action  string  `json:"action"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*in = Input{DeadKey: m.DeadKey, Action: m.Action}
	if m.Text != nil {
		in.Text, in.HasText = *m.Text, true
	}
	return nil
}

// UnmarshalJSON reads {"text"} or {"deadKey"}.
func (d *DeadIn) UnmarshalJSON(b []byte) error {
	var m struct {
		Text    string `json:"text"`
		DeadKey string `json:"deadKey"`
	}
	err := json.Unmarshal(b, &m)
	*d = DeadIn{Text: m.Text, DeadKey: m.DeadKey}
	return err
}

// TestTransformFromAsWritten: with normalisation on, from keeps a decomposed sequence (D209); to is NFC.
func TestTransformFromAsWritten(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},
	 "transforms":{"simple":[{"transforms":[{"from":"a\\u{301}","to":"e\\u{301}"}]}]},
	 "touch":[{"layers":[{"id":"base","rows":[["a"]]}]}]}`)
	f := compile(t, l, opts(false)).File
	if r := f.Transforms.Simple[0][0]; r.From != "á" || r.To != "é" {
		t.Errorf("rule %+q", r)
	}
}

// TestTransformMarkers: markers of transforms are written as the outputs' (touch-runtime.md §5); \m{.} is each one.
func TestTransformMarkers(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},
	 "keys":{"m":{"output":[{"marker":"hat"}]},"a":{"output":"a"}},
	 "transforms":{"simple":[{"transforms":[{"from":"\\m{hat}a","to":"â"},{"from":"a\\m{.}","to":"a\\m{tail}"}]}],"backspace":[{"transforms":[{"from":"\\m{late}","to":""}]}]},
	 "touch":[{"layers":[{"id":"base","rows":[["m","a"]]}]}]}`)
	res, r := Compile(l, opts(false))
	if res == nil {
		t.Fatal(r.Summary())
	}
	valid(t, res.File)
	if c := codes(r); strings.Contains(c, "transformNotCompiled") {
		t.Errorf("not compiled: %s", c)
	}
	want := []Rule{{From: "\ufdd0a", To: "â"}, {From: "a\ufdd0", To: "a\ufdd1"}, {From: "a\ufdd1", To: "a\ufdd1"}, {From: "a\ufdd2", To: "a\ufdd1"}}
	if g := res.File.Transforms.Simple; len(g) != 1 || !reflect.DeepEqual(g[0], want) {
		t.Errorf("transforms %q", g)
	}
}

// TestDerivedNoRow: hardware layers with no binding on the positions of rule touchFromHardware give a layer with the
// Backspace key above the system row (kbl D312), not androidime.noTouchLayout.
func TestDerivedNoRow(t *testing.T) {
	l := parse(t, `{"kbl":"0.12","metadata":{"id":"x-t-k0-test","name":"T"},"positions":{"F1":{},"KeyA":{}},
		"hardware":{"layers":[{"modifiers":[[]],"bindings":{"F1":"x"}},{"modifiers":[["ctrl"]],"bindings":{"KeyA":"q"}}]}}`)
	res, r := Compile(l, opts(false))
	if res == nil || strings.Contains(codes(r), "noTouchLayout") {
		t.Fatalf("%v %s", res, codes(r))
	}
	d := res.Derived
	if len(d.Layers) != 1 || d.Layers[0].ID != "base" || len(d.Layers[0].Rows) != 1 || strings.Join(d.Layers[0].Rows[0], " ") != "hw.backspace" {
		t.Errorf("derived set %+v", d.Layers[0])
	}
	if len(res.DerivedKeys) != 1 || res.DerivedKeys["hw.backspace"] == nil {
		t.Errorf("derived keys %v", res.DerivedKeys)
	}
}
