package kmnkbl

import (
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

func readKMN(t *testing.T, src string, touch *keymantouch.Layout) (*model.Layout, *loss.Report) {
	t.Helper()
	f, r := kmn.Read([]byte(src), "t.kmn")
	if f == nil {
		t.Fatalf("not read: %s", r.Summary())
	}
	l, ir := FromKMN(f, "t.kmn", ImportOptions{Touch: touch, ID: "und"})
	if l == nil {
		t.Fatalf("not imported: %s", ir.Summary())
	}
	return l, ir
}

func text(l *model.Layout, pos string, s model.State) string {
	o := l.Effective(l.Resolve(pos, s))
	if o.DeadKey != "" {
		return "dk:" + o.DeadKey
	}
	return string([]rune(func() string {
		var b strings.Builder
		for _, u := range o.Units {
			b.WriteRune(rune(u))
		}
		return b.String()
	}()))
}

func has(r *loss.Report, kind string) bool {
	for _, e := range r.Entries {
		if e.Code == kind {
			return true
		}
	}
	return false
}

func TestImportRules(t *testing.T) {
	l, r := readKMN(t, `
store(&NAME) 'rules'
store(opt) '1'
store(base) 'aeo'
store(acc) 'áéó'
begin Unicode > use(main)
group(main) using keys
+ [NCAPS K_A] > 'α'
+ [CAPS K_A] > 'Α'
+ [SHIFT K_A] > 'Α'
+ [RALT K_E] > '€'
+ [K_QUOTE] > dk(acute)
dk(acute) + any(base) > index(acc, 2)
+ "q" > 'ϙ'
'ϙ' + [K_W] > 'ϡ'
if(opt = '1') + [K_Z] > 'ζ'
if(opt = '2') + [K_Z] > 'z2'
notany(base) + [K_X] > 'ξ'
+ [K_X] > 'χ'
match > use(post)
group(post)
'αα' > 'ά'
`, nil)
	none, shift, caps := model.State{}, model.State{Shift: true}, model.State{Caps: true}
	for _, c := range []struct {
		pos  string
		s    model.State
		want string
	}{
		{"KeyA", none, "α"}, {"KeyA", caps, "Α"}, {"KeyA", shift, "Α"}, {"KeyE", model.State{AltR: true}, "€"},
		{"Quote", none, "dk:acute"}, {"KeyQ", none, "ϙ"}, {"KeyZ", none, "ζ"}, {"KeyX", none, "χ"},
		{"KeyB", none, "b"}, {"KeyB", caps, "B"}, {"KeyB", model.State{Shift: true, Caps: true}, "b"},
	} {
		if got := text(l, c.pos, c.s); got != c.want {
			t.Errorf("%s %+v = %q, want %q", c.pos, c.s, got, c.want)
		}
	}
	d := l.DeadKeys["acute"]
	entry := map[string]string{}
	if d != nil {
		for _, e := range d.Entries {
			entry[e.Base.Text] = e.Result.Text
		}
	}
	// K_A types α, so α is the base of the entry the rule writes for the key of "a"
	if d == nil || entry["α"] != "á" || entry["e"] != "é" || d.NoMatch != "emitText" {
		t.Errorf("dead key acute: %+v", d)
	}
	tr := l.Transforms
	if tr == nil || len(tr.Simple) != 2 || tr.Simple[0].Transforms[0].From != "ϙw" || tr.Simple[1].Transforms[0].From != "αα" {
		t.Errorf("transforms: %+v", tr)
	}
	for _, k := range []string{"kmn.optionFixed", "kmn.ruleNotExpressible", "kmn.passThroughKeys", "kmn.contextRuleAsTransform"} {
		if !has(r, k) {
			t.Errorf("no %s in\n%s", k, r.Summary())
		}
	}
	if data, jr := kbljson.Write(l); data == nil || jr.HasErrors() {
		t.Errorf("does not write as .kbl.json: %s", jr.Summary())
	}
}

// TestRoundTrip: the touch venue's layout, written as .kmn and read back, types the same.
func TestRoundTrip(t *testing.T) {
	b, err := os.ReadFile("../../tools/keyman-check/cases/kmnb-touch/layout.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, "layout.kbl.json")
	if l == nil {
		t.Fatal(r.Summary())
	}
	f, touch, wr := ToKMN(l, Options{ID: "kmnb_touch"})
	if wr.HasErrors() || touch == nil {
		t.Fatalf("export: %s", wr.Summary())
	}
	src := string(kmn.Write(f))
	for _, want := range []string{"platform('hardware') + [K_Q] > 'ʔ'", "+ [SHIFT T_sa] > 'Å'", "dk(acute) + [T_kq] > '´ð'",
		"dk(acute) + [K_BKSP] > nul", "store(&LAYOUTFILE) 'kmnb_touch.keyman-touch-layout'"} {
		if !strings.Contains(src, want) {
			t.Errorf("the source has no %q:\n%s", want, src)
		}
	}
	t2, tr := keymantouch.Read(keymantouch.Write(touch), "x")
	if t2 == nil {
		t.Fatal(tr.Summary())
	}
	l2, _ := readKMN(t, src, t2)
	if got := text(l2, "KeyQ", model.State{}); got != "ʔ" {
		t.Errorf("KeyQ = %q", got)
	}
	if got := text(l2, "KeyW", model.State{}); got != "" {
		t.Errorf("KeyW = %q, want nothing (written nul)", got)
	}
	e := l2.DeadKeys["acute"]
	found := false
	for _, x := range e.Entries {
		if x.Base.Text == "ɛ" && x.Result.Text == "ɛ́" {
			found = true
		}
	}
	if !found {
		t.Errorf("dead key entries: %+v", e.Entries)
	}
	if len(l2.Touch) != 1 || l2.Touch[0].Layers[1].ReturnLayerID != "base" {
		t.Fatalf("touch: %+v", l2.Touch)
	}
	if k := l2.Keys["T_ka"]; k == nil || k.Output.TextOf() != "å" {
		t.Errorf("T_ka = %+v", k)
	}
}

func TestPrivateID(t *testing.T) {
	for _, c := range [][3]string{{"basic_kbdfr", "", "und-x-basic-kbdfr"}, {"sil_devanagari_phonetic", "", "und-x-sil-devanaga-phonetic"},
		{"_", "French Basic", "und-x-french-basic"}, {"_", "", "und"}} {
		if got := privateID(c[0], c[1]); got != c[2] {
			t.Errorf("%q %q: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}

// TestTouchFromHardware: a touch layout written for a file without touch sets is derived from its hardware layers
// (rule touchFromHardware, kbl D312), and a file with neither gets an error.
func TestTouchFromHardware(t *testing.T) {
	b, err := os.ReadFile("../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, "minimal-qwerty.kbl.json")
	if l == nil {
		t.Fatal(r.Summary())
	}
	tl, r := ToTouch(l)
	if tl == nil || !has(r, "keymanDefault.touchFromHardware") || r.HasErrors() || len(l.Touch) != 0 {
		t.Fatalf("derived: %v\n%s", tl != nil, r.Summary())
	}
	l.Hardware = nil
	if tl, r := ToTouch(l); tl != nil || !r.HasErrors() {
		t.Errorf("no layers: %v\n%s", tl != nil, r.Summary())
	}
}
