package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/keylayout"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

func readLayout(t *testing.T, s string) *model.Layout {
	t.Helper()
	l, r := kbljson.Read([]byte(s), "t.kbl.json")
	if l == nil || r.HasErrors() {
		t.Fatalf("%s", r.Summary())
	}
	return l
}

func entry(r *loss.Report, code string) *loss.Entry {
	for i := range r.Entries {
		if r.Entries[i].Code == code {
			return &r.Entries[i]
		}
	}
	return nil
}

const accept = `"onLoss":{"default":"accept"},`

// TestAcceptedKinds: an accepted kind builds correct output (kbl D312, D316); by default it is an error whose
// message and detail.inFile name the member.
func TestAcceptedKinds(t *testing.T) {
	head := `{"kbl":"0.12","metadata":{"id":"en-t-k0-test","name":"T","version":"1.0"},`
	touch := `"keys":{"a":{"output":"a"}},"touch":[{"layers":[{"id":"base","rows":[["a"]]}]}]}`
	dup := `"positions":{"KeyA":{},"KeyB":{}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a","KeyB":"b"}}]},"targets":{"macos":{"keys":{"KeyA":{"keyCode":11}}}}}`
	state := `"positions":{"KeyA":{},"KeyC":{},"KeyD":{}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a","KeyC":{"deadKey":"x"},"KeyD":{"deadKey":"y"}}}]},` +
		`"deadKeys":{"x":{"spacing":"` + "`" + `","entries":[{"base":"a","result":"à"}]},"y":{"spacing":"^","entries":[{"base":"a","result":"â"}]}},` +
		`"targets":{"macos":{"deadKeys":{"y":{"state":"x"}}}}}`
	for _, c := range []struct{ name, body, kind, member string }{
		{"noHardwareLayers", touch, "macos.noHardwareLayers", "hardware layers"},
		{"keyCodeDuplicate", dup, "macos.keyCodeDuplicate", "targets.macos.keys.KeyB.keyCode"},
		{"stateNameDuplicate", state, "macos.stateNameDuplicate", "targets.macos.deadKeys.y.state"},
	} {
		res, r := Build(readLayout(t, head+c.body), Options{})
		e := entry(r, c.kind)
		if res != nil || e == nil || e.Severity != loss.Error {
			t.Fatalf("%s by default: %v %s", c.name, res, r.Summary())
		}
		if in, _ := e.Detail["inFile"].(string); in == "" || !strings.Contains(in, c.member) || !strings.Contains(e.Message, in) {
			t.Errorf("%s: inFile %q, message %q", c.name, in, e.Message)
		}
		res, r = Build(readLayout(t, head+accept+c.body), Options{})
		if res == nil {
			t.Fatalf("%s accepted: %s", c.name, r.Summary())
		}
		if k, kr := keylayout.Read(keylayout.Write(res.Keyboard), "x"); k == nil {
			t.Errorf("%s: the written layout does not read: %s", c.name, kr.Summary())
		}
		switch c.name {
		case "noHardwareLayers":
			if _, ok := res.Codes["Enter"]; !ok {
				t.Errorf("no standard keys: %v", res.Codes)
			}
		case "keyCodeDuplicate":
			if _, ok := res.Codes["KeyB"]; ok || res.Codes["KeyA"] != 11 {
				t.Errorf("codes %v: KeyB should be left out", res.Codes)
			}
			if res.Pins.Keys["KeyA"].KeyCode != 11 {
				t.Errorf("pin of KeyA lost")
			}
		case "stateNameDuplicate":
			if res.States["x"] == res.States["y"] || res.States["y"] != "y" {
				t.Errorf("states %v", res.States)
			}
		}
	}
}
