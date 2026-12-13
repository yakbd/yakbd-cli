package policy

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// TestKindsMatchSchema checks the kinds table against the enum of onLoss kinds in the newest embedded schema.
func TestKindsMatchSchema(t *testing.T) {
	b, err := os.ReadFile("../format/kbljson/schema/0.12/kbl.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs struct {
			OnLoss struct {
				Properties struct {
					Kinds struct {
						PropertyNames struct {
							Enum []string `json:"enum"`
						} `json:"propertyNames"`
					} `json:"kinds"`
				} `json:"properties"`
			} `json:"OnLoss"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	var schemaKinds, ours []string
	for _, k := range s.Defs.OnLoss.Properties.Kinds.PropertyNames.Enum {
		if k[len(k)-1] != '*' && !Known(k) {
			t.Errorf("schema kind %s missing from the table", k)
		}
		if k[len(k)-1] != '*' {
			schemaKinds = append(schemaKinds, k)
		}
	}
	for k := range kindDefaults {
		ours = append(ours, k)
	}
	sort.Strings(ours)
	in := map[string]bool{}
	for _, k := range schemaKinds {
		in[k] = true
	}
	for _, k := range ours {
		if !in[k] {
			t.Errorf("table kind %s not in the schema", k)
		}
	}
}

func TestResolve(t *testing.T) {
	l := &model.Layout{
		OnLoss: &model.OnLoss{Default: "warning", Kinds: map[string]string{"windows.altOnlyLayer": "error", "windows.*": "accept"}},
		Targets: &model.Targets{Windows: &model.WindowsTarget{OnLoss: &model.OnLoss{
			Kinds: map[string]string{"windows.altOnlyLayer": "accept"}}}},
	}
	r := &loss.Report{}
	for _, k := range []string{"windows.altOnlyLayer", "windows.vkMissing", "general.layerOverlap", "general.noLayers", "windowsDefault.vk"} {
		r.Append(loss.Entry{Class: loss.Loss, Code: k})
	}
	r.Append(loss.Entry{Class: loss.Diagnostic, Code: "klc.vk.unknown", Severity: loss.Error})
	Resolve(r, l, "windows", nil)
	want := []loss.Severity{loss.Accepted, loss.Accepted, loss.Error, loss.Warning, loss.Warning, loss.Error}
	for i, e := range r.Entries {
		if e.Severity != want[i] {
			t.Errorf("%s: %v, want %v", e.Code, e.Severity, want[i])
		}
	}
	r2 := &loss.Report{}
	r2.Append(loss.Entry{Class: loss.Defaulted, Code: "windowsDefault.vk"})
	Resolve(r2, &model.Layout{}, "windows", nil)
	if r2.Entries[0].Severity != loss.Accepted {
		t.Error("defaulted entries are accepted by default")
	}
	Resolve(r2, &model.Layout{}, "windows", StrictDefaults)
	if r2.Entries[0].Severity != loss.Error {
		t.Error("strict defaults")
	}
}

// TestFunctionDrop: a dropped key function on CLDR export follows the file's onLoss (kbl D267).
func TestFunctionDrop(t *testing.T) {
	for _, c := range []struct {
		kinds string
		want  loss.Severity
	}{{"cldr.*", loss.Error}, {"general.*", loss.Warning}} {
		l := &model.Layout{Kbl: "0.4", OnLoss: &model.OnLoss{Kinds: map[string]string{c.kinds: "error"}}}
		r := &loss.Report{}
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "cldr.touchDataDropped", Detail: map[string]any{"function": "backspace"}})
		Resolve(r, l, "cldr", nil)
		if r.Entries[0].Severity != c.want {
			t.Errorf("%s: %v", c.kinds, r.Entries[0].Severity)
		}
	}
}

// TestWayThrough: an error of a kind that is not fatal names the onLoss member in its message and in
// detail.inFile (SPEC §17.1, kbl D316); a second Resolve that lowers it takes the text back; a fatal kind, a
// producer's own text and a diagnostic get nothing.
func TestWayThrough(t *testing.T) {
	r := &loss.Report{}
	r.Append(loss.Entry{Class: loss.Loss, Code: "windows.vkMissing", Message: "m"})
	r.Append(loss.Entry{Class: loss.Loss, Code: "general.layerOverlap", Message: "m"})
	r.Append(loss.Entry{Class: loss.Loss, Code: "windows.vkDuplicate", Message: "m; own", Detail: map[string]any{"inFile": "own"}})
	r.Append(loss.Entry{Class: loss.Diagnostic, Code: "klc.vk.unknown", Severity: loss.Error, Message: "m"})
	Resolve(r, &model.Layout{}, "windows", nil)
	want := `set targets.windows.onLoss.kinds["windows.vkMissing"] or onLoss.kinds["windows.vkMissing"] to "warning" or "accept"`
	if e := r.Entries[0]; e.Detail["inFile"] != want || e.Message != "m; in the file: "+want {
		t.Errorf("vkMissing: %q %v", e.Message, e.Detail)
	}
	for _, e := range r.Entries[1:] {
		if e.Message != "m" && e.Message != "m; own" {
			t.Errorf("%s: %q", e.Code, e.Message)
		}
	}
	Resolve(r, &model.Layout{OnLoss: &model.OnLoss{Default: "accept"}}, "windows", nil)
	if e := r.Entries[0]; e.Message != "m" || e.Detail != nil {
		t.Errorf("accepted: %q %v", e.Message, e.Detail)
	}
}

// TestWay: a producer's member and accepted output show in the message only while the entry is an error.
func TestWay(t *testing.T) {
	r := &loss.Report{}
	r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "xkb.tooManyLevels", Message: "m"})
	Way(&r.Entries[0], "xkb", "change X", "Y")
	want := `m; in the file: change X, or set targets.xkb.onLoss.kinds["xkb.tooManyLevels"] or onLoss.kinds["xkb.tooManyLevels"] to "warning" or "accept" (accepted: Y)`
	Resolve(r, &model.Layout{}, "xkb", nil)
	if e := r.Entries[0]; e.Message != want {
		t.Errorf("error:\n%s\nwant\n%s", e.Message, want)
	}
	Resolve(r, &model.Layout{OnLoss: &model.OnLoss{Default: "accept"}}, "xkb", nil)
	if e := r.Entries[0]; e.Message != "m" || e.Detail["inFile"] != nil || e.Detail["accepted"] != "Y" {
		t.Errorf("accepted: %q %v", e.Message, e.Detail)
	}
}
