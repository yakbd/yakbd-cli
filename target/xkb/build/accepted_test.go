package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
)

// TestAcceptedKinds: accepted, xkb.noHardwareLayers writes a section with only its name and no Compose file, and
// xkb.tooManyLevels gives the key the best stock type (kbl D312, D316); by default both are errors naming the member.
func TestAcceptedKinds(t *testing.T) {
	head := `{"kbl":"0.12","metadata":{"id":"en-t-k0-test","name":"T","version":"1.0"},`
	touch := `"keys":{"a":{"output":"a"}},"touch":[{"layers":[{"id":"base","rows":[["a"]]}]}]}`
	many := `"positions":{"KeyA":{},"KeyB":{},"KeyC":{}},"hardware":{"layers":[` +
		`{"modifiers":[[]],"bindings":{"KeyA":"a","KeyB":"b"}},{"modifiers":[["shift"]],"bindings":{"KeyA":"A"}},` +
		`{"modifiers":[["caps"]],"bindings":{"KeyA":"9"}},{"modifiers":[["altR"]],"bindings":{"KeyA":"3"}},` +
		`{"modifiers":[["shift","altR"]],"bindings":{"KeyA":"4"}},{"modifiers":[["fn"]],"bindings":{"KeyA":"5"}},` +
		`{"modifiers":[["shift","fn"]],"bindings":{"KeyA":"6"}},{"modifiers":[["fn","altR"]],"bindings":{"KeyA":"7"}},` +
		`{"modifiers":[["shift","fn","altR"]],"bindings":{"KeyA":"8"}}]},` +
		`"customModifiers":{"fn":{"kind":"held","positions":["KeyC"]}},"targets":{"xkb":{"customTypes":true,"modifiers":{"levelFive":"fn"}}}}`
	for _, c := range []struct{ name, body, kind, member string }{
		{"noHardwareLayers", touch, "xkb.noHardwareLayers", "hardware layers"},
		{"tooManyLevels", many, "xkb.tooManyLevels", "targets.xkb.keys.KeyA.type"},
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
			var e *loss.Entry
			for i := range r.Entries {
				if r.Entries[i].Code == c.kind {
					e = &r.Entries[i]
				}
			}
			if e == nil {
				t.Fatalf("%s: no %s: %s", c.name, c.kind, r.Summary())
			}
			if !acc {
				in, _ := e.Detail["inFile"].(string)
				if res != nil || !strings.Contains(in, c.member) || !strings.Contains(e.Message, in) {
					t.Errorf("%s by default: %v %q", c.name, res, e.Message)
				}
				continue
			}
			if res == nil {
				t.Fatalf("%s accepted: %s", c.name, r.Summary())
			}
			sym := string(res.SymbolsText)
			switch c.name {
			case "noHardwareLayers":
				if !strings.Contains(sym, `name[Group1] = "T";`) || strings.Contains(sym, "key <") || res.Compose != nil || res.Registry == nil {
					t.Errorf("symbols:\n%s", sym)
				}
			case "tooManyLevels":
				if !strings.Contains(sym, "key <AC01>") {
					t.Errorf("KeyA dropped:\n%s", sym)
				}
			}
		}
	}
}
