package qmkkbl

import (
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/qmk/build"
)

// FuzzImport reads keymap.json bytes with a fixed board of four keys and a host table: an accepted file imports
// into a layout that writes as .kbl.json and builds a keymap.json again.
func FuzzImport(f *testing.F) {
	for _, s := range []string{
		`{"keyboard":"k","keymap":"m","layout":"LAYOUT","layers":[["KC_A","LSFT(KC_A)","RSFT(RALT(KC_E))","KC_NO"]]}`,
		`{"layers":[["KC_TRNS","MO(1)","KC_ESCAPE","XXXXXXX"],["KC_1","KC_2","KC_3","KC_4"]]}`,
		`{"layers":[["KC_A"]]}`, `[]`, `{"layers":[[1,2,3,4]]}`, `{"layers":[["LSFT(LSFT(KC_A))","RALT(LALT(KC_A))","LCTL(", "KC_A)"]]}`,
	} {
		f.Add([]byte(s))
	}
	base := testBase()
	f.Fuzz(func(t *testing.T, data []byte) {
		l, r := FromKeymap(data, "keymap.json", base)
		if l == nil {
			if !r.HasErrors() {
				t.Fatalf("no layout and no error: %s", r.Summary())
			}
			return
		}
		if r.HasErrors() {
			t.Fatalf("a layout with errors: %s", r.Summary())
		}
		out, wr := kbljson.Write(l)
		if out == nil {
			t.Fatalf("not written: %s\n%s", wr.Summary(), data)
		}
		back, rr := kbljson.Read(out, "back")
		if back == nil {
			t.Fatalf("written file not read: %s", rr.Summary())
		}
		back.OnLoss = &model.OnLoss{Default: "accept"}
		if res, br := build.Build(back, build.Options{}); res == nil {
			t.Fatalf("import does not build: %s", br.Summary())
		}
	})
}

func testBase() *model.Layout {
	return &model.Layout{Targets: &model.Targets{
		QMK: &model.QMKTarget{Keyboard: "k", Layout: "LAYOUT", Keys: []*model.QMKKey{{Position: "KeyA"}, {Position: "KeyB"}, {Position: "KeyE"}, {}}},
	},
		HostLayout: &model.HostLayout{Name: "H", Characters: map[string]*model.HostStroke{
			"a": {Position: "KeyA"}, "A": {Position: "KeyA", Modifiers: []string{"shift"}}, "€": {Position: "KeyE", Modifiers: []string{"shift", "altR"}}}},
	}
}
