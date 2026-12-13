package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// TestAcceptedKinds: accepted, android.noHardwareLayers builds an overlay with no keys, the key-code kinds leave the
// position out (its pin stays) and android.nameInvalid takes the default name (kbl D312, D316); by default each is an
// error whose message names the member.
func TestAcceptedKinds(t *testing.T) {
	head := `{"kbl":"0.12","metadata":{"id":"en-t-k0-test","name":"T","version":"1.0"},`
	touch := `"keys":{"a":{"output":"a"}},"touch":[{"layers":[{"id":"base","rows":[["a"]]}]}]}`
	hw := `"positions":{"KeyQ":{},"KeyW":{}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyQ":"q","KeyW":"w"}}]},`
	for _, c := range []struct{ name, body, kind, member string }{
		{"noHardwareLayers", touch, "android.noHardwareLayers", "hardware layers"},
		{"keyCodeUnknown", hw + `"targets":{"android":{"keys":{"KeyW":{"keyCode":"KEYCODE_NOPE"}}}}}`, "android.keyCodeUnknown", "targets.android.keys.KeyW.keyCode"},
		{"keyCodeDuplicate", hw + `"targets":{"android":{"keys":{"KeyW":{"keyCode":"KEYCODE_Q"}}}}}`, "android.keyCodeDuplicate", "targets.android.keys.KeyW.keyCode"},
		{"scanCodeDuplicate", hw + `"targets":{"android":{"keys":{"KeyW":{"keyCode":"KEYCODE_W","scanCode":16}}}}}`, "android.scanCodeDuplicate", "targets.android.keys.KeyW.scanCode"},
		{"nameInvalid", hw + `"targets":{"android":{"packageName":"a.class.b"}}}`, "android.nameInvalid", "targets.android.packageName"},
	} {
		for _, acc := range []bool{false, true} {
			s := head + c.body
			if acc {
				s = head + `"onLoss":{"default":"accept"},` + c.body
			}
			l, rr := kbljson.Read([]byte(s), "t.kbl.json")
			if l == nil {
				t.Fatal(rr.Summary())
			}
			res, r := Build(l, Options{})
			found := false
			for _, e := range r.Entries {
				if e.Code == c.kind {
					found = true
					if in, _ := e.Detail["inFile"].(string); !acc && (!strings.Contains(in, c.member) || !strings.Contains(e.Message, in)) {
						t.Errorf("%s: message %q", c.name, e.Message)
					}
				}
			}
			if !found || (res == nil) != !acc {
				t.Fatalf("%s accepted %v: %v %s", c.name, acc, res != nil, r.Summary())
			}
			if !acc {
				continue
			}
			switch c.name {
			case "noHardwareLayers":
				if len(res.Codes) != 0 || res.KCM.Type != "OVERLAY" {
					t.Errorf("codes %v", res.Codes)
				}
			case "nameInvalid":
				if res.Pins.PackageName != "org.yakbd.keyboard.en_t_k0_test.kcm" {
					t.Errorf("package %s", res.Pins.PackageName)
				}
			default:
				if _, ok := res.Codes["KeyW"]; ok || res.Codes["KeyQ"] != "KEYCODE_Q" || res.Pins.Keys["KeyW"] == nil {
					t.Errorf("codes %v, pin %v", res.Codes, res.Pins.Keys["KeyW"])
				}
			}
		}
	}
}
