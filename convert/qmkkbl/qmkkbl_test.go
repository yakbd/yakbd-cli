package qmkkbl

import (
	"strings"
	"testing"
)

// TestImport reads layer 0 through the host table (targets/qmk.md §7).
func TestImport(t *testing.T) {
	l, r := FromKeymap([]byte(`{"keyboard":"k","keymap":"m","layout":"LAYOUT_x","layers":[["LSFT(KC_A)","LT(1, KC_B)","RSFT(RALT(KC_E))","KC_NO"],["KC_A","KC_A","KC_A","KC_A"]]}`), "keymap.json", testBase())
	if l == nil {
		t.Fatal(r.Summary())
	}
	b := l.Hardware.Layers[0].Bindings
	if len(b) != 2 || b["KeyA"].Text != "A" || b["KeyE"].Text != "€" {
		t.Errorf("bindings %v", b)
	}
	if l.Metadata.Name != "k m" || l.Targets.QMK.Layout != "LAYOUT_x" || l.MinFormatVersion() != "0.8" {
		t.Errorf("layout %+v", l.Metadata)
	}
	if got := strings.Join(r.Codes(), " "); got != "qmk.keycodeNotImported qmk.layerNotImported" {
		t.Errorf("report %s", got)
	}
	for doc, kind := range map[string]string{`{"layers":[["KC_A"]]}`: "qmk.malformed", `{"layers":"x"}`: "qmk.malformed", `{"layers":[]}`: "qmk.malformed"} {
		if l, r := FromKeymap([]byte(doc), "k", testBase()); l != nil || !strings.Contains(strings.Join(r.Codes(), " "), kind) {
			t.Errorf("%s: %s", doc, r.Summary())
		}
	}
	if l, r := FromKeymap([]byte(`{"layers":[["KC_A"]]}`), "k", nil); l != nil || r.Codes()[0] != "qmk.boardMissing" {
		t.Errorf("no board: %s", r.Summary())
	}
}

// TestOwnKeycode: a key's own keycode, KC_NO and KC_TRNS give no binding and no entry.
func TestOwnKeycode(t *testing.T) {
	l, r := FromKeymap([]byte(`{"layers":[["KC_TRNS","KC_B","KC_E","KC_SPC"]]}`), "keymap.json", testBase())
	if l == nil || len(l.Hardware.Layers[0].Bindings) != 0 || len(r.Entries) != 0 {
		t.Errorf("%v\n%s", l, r.Summary())
	}
}
