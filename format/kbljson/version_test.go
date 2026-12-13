package kbljson

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/model"
)

// TestVersions: a 0.4 and a 0.5 file read and are written back with their `kbl` and `$schema`; a 0.5 member in a 0.4
// file is the schema's unknown-property error with the two strings that make it a 0.5 file; a file of a withdrawn
// preview (0.1 to 0.3) is refused with the two strings that make it a 0.4 file (kbl COMPATIBILITY.md, D281); any
// other `kbl` is refused as one a newer yakbd may read; a layout without `kbl` is written as the oldest version
// that holds it.
func TestVersions(t *testing.T) {
	const s04 = "https://yakbd.github.io/kbl-spec/schema/0.4/kbl.schema.json"
	const s05 = "https://yakbd.github.io/kbl-spec/schema/0.5/kbl.schema.json"
	const s06 = "https://yakbd.github.io/kbl-spec/schema/0.6/kbl.schema.json"
	const s07 = "https://yakbd.github.io/kbl-spec/schema/0.7/kbl.schema.json"
	const s08 = "https://yakbd.github.io/kbl-spec/schema/0.8/kbl.schema.json"
	host := `,"targets":{"hostLayout":{"characters":{"a":{"position":"KeyA"}}}}`
	qmkKind := `,"onLoss":{"kinds":{"qmk.stateFromHost":"accept"}}`
	key := `,"targets":{"windows":{"onLoss":{"kinds":{"windows.keyNameShared":"accept"}}}}`
	pins := `,"targets":{"klc":{"onLoss":{"kinds":{"klc.importPinsDropped":"accept"}}}}`
	body := `"metadata":{"id":"en","name":"x"},"positions":{"KeyA":{"scanCode":"1E"}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a"}}]}`
	icon := `,"targets":{"windows":{"indicatorIcon":{"ico":"AAABAA=="}}}`
	for _, c := range []struct{ doc, kbl string }{
		{`{"$schema":"` + s04 + `","kbl":"0.4",` + body + `}`, "0.4"},
		{`{"kbl":"0.4",` + body + `}`, "0.4"},
		{`{"$schema":"` + s05 + `","kbl":"0.5",` + body + icon + `}`, "0.5"},
		{`{"kbl":"0.5",` + body + `}`, "0.5"},
		{`{"$schema":"` + s06 + `","kbl":"0.6",` + body + pins + `}`, "0.6"},
		{`{"kbl":"0.6",` + body + `}`, "0.6"},
		{`{"$schema":"` + s07 + `","kbl":"0.7",` + body + key + `}`, "0.7"},
		{`{"kbl":"0.7",` + body + `}`, "0.7"},
		{`{"$schema":"` + s08 + `","kbl":"0.8",` + body + host + `}`, "0.8"},
		{`{"kbl":"0.8",` + body + `}`, "0.8"},
		{`{"kbl":"0.8",` + body + qmkKind + `}`, "0.8"},
	} {
		l, r := Read([]byte(c.doc), "t")
		if l == nil {
			t.Fatalf("%s: %s", c.doc, r.Summary())
		}
		out, wr := Write(l)
		if out == nil {
			t.Fatalf("%s: %s", c.doc, wr.Summary())
		}
		back, rr := Read(out, "back")
		if back == nil {
			t.Fatalf("written file: %s", rr.Summary())
		}
		if back.Kbl != c.kbl || back.Schema != l.Schema {
			t.Errorf("wrote kbl %q $schema %q, want %s %q", back.Kbl, back.Schema, c.kbl, l.Schema)
		}
		l.Kbl = ""
		if out, _ := Write(l); out == nil || l.Kbl != l.MinFormatVersion() {
			t.Errorf("without kbl: written as %q", l.Kbl)
		}
	}
	r := Validate([]byte(`{"$schema":"`+s04+`","kbl":"0.4",`+body+icon+`}`), "t")
	want := `unknown property: a member of format 0.5; set "kbl" to "0.5" and "$schema" to ` + s05
	if len(r.Entries) != 1 || r.Entries[0].Message != want || r.Entries[0].Where.Path != "/targets/windows/indicatorIcon" {
		t.Errorf("0.5 member in a 0.4 file:\n%s\nwant: %s", r.Summary(), want)
	}
	for _, kbl := range []string{"0.1", "0.2", "0.3"} {
		r := Validate([]byte(`{"$schema":"https://yakbd.github.io/kbl-spec/schema/`+kbl+`/kbl.schema.json","kbl":"`+kbl+`",`+body+`}`), "t")
		want := `format version "` + kbl + `" is not read by this yakbd (it reads 0.4, 0.5, 0.6, 0.7, 0.8); 0.1–0.3 files become 0.4 files by changing "kbl" to "0.4" and "$schema" to ` + s04
		if len(r.Entries) != 1 || r.Entries[0].Message != want || r.Entries[0].Where.Path != "/kbl" {
			t.Errorf("kbl %s:\n%s\nwant one error at /kbl: %s", kbl, r.Summary(), want)
		}
	}
	r = Validate([]byte(`{"$schema":"`+s05+`","kbl":"0.5",`+body+pins+`}`), "t")
	want = `klc.importPinsDropped is a loss kind of format 0.6; set "kbl" to "0.6" and "$schema" to ` + s06 + `, or name it by its family ("klc.*")`
	if len(r.Entries) != 1 || r.Entries[0].Message != want || r.Entries[0].Where.Path != "/targets/klc/onLoss/kinds/klc.importPinsDropped" {
		t.Errorf("0.6 kind in a 0.5 file:\n%s\nwant: %s", r.Summary(), want)
	}
	r = Validate([]byte(`{"$schema":"`+s06+`","kbl":"0.6",`+body+key+`}`), "t")
	want = `windows.keyNameShared is a loss kind of format 0.7; set "kbl" to "0.7" and "$schema" to ` + s07 + `, or name it by its family ("windows.*")`
	if len(r.Entries) != 1 || r.Entries[0].Message != want {
		t.Errorf("0.7 kind in a 0.6 file:\n%s\nwant: %s", r.Summary(), want)
	}
	r = Validate([]byte(`{"$schema":"`+s07+`","kbl":"0.7",`+body+qmkKind+`}`), "t")
	want = `qmk.stateFromHost is a loss kind of format 0.8; set "kbl" to "0.8" and "$schema" to ` + s08
	if len(r.Entries) != 1 || r.Entries[0].Message != want {
		t.Errorf("0.8 kind of a new family in a 0.7 file:\n%s\nwant: %s", r.Summary(), want)
	}
	r = Validate([]byte(`{"$schema":"`+s07+`","kbl":"0.7",`+body+host+`}`), "t")
	want = `unknown property: a member of format 0.8; set "kbl" to "0.8" and "$schema" to ` + s08
	if len(r.Entries) != 1 || r.Entries[0].Message != want || r.Entries[0].Where.Path != "/targets/hostLayout" {
		t.Errorf("0.8 member in a 0.7 file:\n%s\nwant: %s", r.Summary(), want)
	}
	r = Validate([]byte(`{"kbl":"0.9",`+body+`}`), "t")
	if len(r.Entries) != 1 || !strings.Contains(r.Entries[0].Message, `format version "0.9" is not read by this yakbd (it reads 0.4, 0.5, 0.6, 0.7, 0.8); a newer yakbd may read it`) {
		t.Errorf("kbl 0.9:\n%s", r.Summary())
	}
}

// TestKindsAdded: the loss kinds and default rules of the 0.7 (0.8) schema's onLoss that the 0.6 (0.7) schema lacks are
// model.KindsAddedIn07 (KindsAddedIn08), so MinFormatVersion and the schema messages name the version for each.
func TestKindsAdded(t *testing.T) {
	kinds := func(v string) map[string]bool {
		b, err := os.ReadFile("schema/" + v + "/kbl.schema.json")
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		var walk func(any)
		walk = func(n any) {
			switch x := n.(type) {
			case map[string]any:
				if e, ok := x["enum"].([]any); ok {
					for _, k := range e {
						if s, ok := k.(string); ok && strings.Contains(s, ".") && !strings.HasSuffix(s, ".*") {
							out[s] = true
						}
					}
				}
				for _, c := range x {
					walk(c)
				}
			case []any:
				for _, c := range x {
					walk(c)
				}
			}
		}
		walk(doc)
		return out
	}
	for _, c := range []struct {
		from, to string
		want     []string
	}{{"0.6", "0.7", model.KindsAddedIn07}, {"0.7", "0.8", model.KindsAddedIn08}} {
		before, after := kinds(c.from), kinds(c.to)
		var added []string
		for k := range after {
			if !before[k] {
				added = append(added, k)
			}
		}
		want := append([]string(nil), c.want...)
		sort.Strings(added)
		sort.Strings(want)
		if strings.Join(added, " ") != strings.Join(want, " ") {
			t.Errorf("%s adds %v, the model lists %v", c.to, added, want)
		}
	}
}
