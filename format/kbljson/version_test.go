package kbljson

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/model"
)

const (
	s12 = "https://yakbd.github.io/kbl-spec/schema/0.12/kbl.schema.json"
	s13 = "https://yakbd.github.io/kbl-spec/schema/0.13/kbl.schema.json"
)

const body = `"metadata":{"id":"en","name":"x"},"positions":{"KeyA":{"scanCode":"1E"}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a"}}]}`

// TestVersions: 0.12 and 0.13 files read and are written back with their own `kbl` and `$schema` (kbl D340); a
// layout without `kbl` is written as 0.13; a file of any other `kbl`, the withdrawn 0.1 to 0.8 included, is refused
// with one error at /kbl that names 0.12 and 0.13 and no schema errors.
func TestVersions(t *testing.T) {
	host := `,"hostLayout":{"characters":{"a":{"position":"KeyA"}}}`
	for _, c := range []struct{ doc, kbl string }{
		{`{"$schema":"` + s12 + `","kbl":"0.12",` + body + `}`, "0.12"},
		{`{"kbl":"0.12",` + body + host + `,"targets":{"qmk":{},"via":{}}}`, "0.12"},
		{`{"$schema":"` + s13 + `","kbl":"0.13",` + body + `}`, "0.13"},
		{`{"kbl":"0.13",` + body + `,"targets":{"keyd":{"ids":["*"],"capsLock":"host"}}}`, "0.13"},
		{`{"kbl":"0.13",` + body + `,"onLoss":{"kinds":{"keyd.*":"accept"}}}`, "0.13"},
	} {
		l, r := Read([]byte(c.doc), "t")
		if l == nil {
			t.Fatalf("%s: %s", c.doc, r.Summary())
		}
		out, wr := Write(l)
		if out == nil {
			t.Fatalf("%s: %s", c.doc, wr.Summary())
		}
		if len(wr.Entries) != 0 {
			t.Errorf("%s: write reported %s", c.doc, wr.Summary())
		}
		back, rr := Read(out, "back")
		if back == nil {
			t.Fatalf("written file: %s", rr.Summary())
		}
		if back.Kbl != c.kbl || back.Schema != l.Schema {
			t.Errorf("wrote kbl %q $schema %q, want %s %q", back.Kbl, back.Schema, c.kbl, l.Schema)
		}
		l.Kbl = ""
		if out, _ := Write(l); out == nil || l.Kbl != "0.13" {
			t.Errorf("without kbl: written as %q", l.Kbl)
		}
	}
	for _, kbl := range []string{"0.1", "0.4", "0.8", "0.9", "0.14", "1.0"} {
		// a 0.8 member as well, which must not give a schema error of its own
		r := Validate([]byte(`{"kbl":"`+kbl+`",`+body+`,"targets":{"hostLayout":{"characters":{}}}}`), "t")
		if len(r.Entries) != 1 || r.Entries[0].Where.Path != "/kbl" || !strings.Contains(r.Entries[0].Message, `format version "`+kbl+`" is not read by this yakbd: it reads formats 0.12 and 0.13`) {
			t.Errorf("kbl %s:\n%s\nwant one error at /kbl naming 0.12 and 0.13", kbl, r.Summary())
		}
	}
}

// TestNewIn013: a 0.13 member, loss kind or provenance format in a 0.12 file is one schema error with the fix.
func TestNewIn013(t *testing.T) {
	for _, c := range []struct{ doc, path, want string }{
		{`{"kbl":"0.12",` + body + `,"targets":{"keyd":{}}}`, "/targets/keyd",
			`unknown property: a member of format 0.13; set "kbl" to "0.13" and "$schema" to ` + s13},
		{`{"kbl":"0.12",` + body + `,"onLoss":{"kinds":{"keyd.tooManyMacros":"accept"}}}`, "/onLoss/kinds/keyd.tooManyMacros",
			`keyd.tooManyMacros is a loss kind of format 0.13; set "kbl" to "0.13" and "$schema" to ` + s13},
		{`{"kbl":"0.12",` + body + `,"onLoss":{"kinds":{"keydDefault.*":"error"}}}`, "/onLoss/kinds/keydDefault.*",
			`keydDefault.* is a loss kind of format 0.13; set "kbl" to "0.13" and "$schema" to ` + s13},
	} {
		r := Validate([]byte(c.doc), "t")
		if len(r.Entries) != 1 || r.Entries[0].Message != c.want || r.Entries[0].Where.Path != c.path {
			t.Errorf("%s:\n%s\nwant at %s: %s", c.doc, r.Summary(), c.path, c.want)
		}
	}
	doc := strings.Replace(`{"kbl":"0.12",`+body+`}`, `"name":"x"`, `"name":"x","provenance":{"format":"keyd"}`, 1)
	r := Validate([]byte(doc), "t")
	want := `the format "keyd" is a value of format 0.13; set "kbl" to "0.13" and "$schema" to ` + s13
	found := false
	for _, e := range r.Entries {
		found = found || (e.Message == want && e.Where.Path == "/metadata/provenance/format")
	}
	if !found {
		t.Errorf("provenance keyd in 0.12:\n%s\nwant: %s", r.Summary(), want)
	}
}

// TestRaise: a 0.12 layout that gains a 0.13 member is written as 0.13 with an info entry, its 0.12 `$schema`
// following; one that gains none stays 0.12.
func TestRaise(t *testing.T) {
	l, r := Read([]byte(`{"$schema":"`+s12+`","kbl":"0.12",`+body+`,"targets":{"xkb":{}}}`), "t")
	if l == nil {
		t.Fatal(r.Summary())
	}
	l.Add("keyd")
	out, wr := Write(l)
	if out == nil {
		t.Fatal(wr.Summary())
	}
	if l.Kbl != "0.13" || l.Schema != s13 || !strings.Contains(string(out), `"kbl": "0.13"`) {
		t.Errorf("written as %q %q", l.Kbl, l.Schema)
	}
	if len(wr.Entries) != 1 || wr.Entries[0].Code != "kbl.versionRaised" || wr.Entries[0].Message != "the file was format 0.12 and is written as format 0.13: it now uses targets.keyd, the provenance format keyd or a keyd loss kind, which are new in 0.13" {
		t.Errorf("report:\n%s", wr.Summary())
	}
	l2, _ := Read([]byte(`{"kbl":"0.12",`+body+`,"onLoss":{"kinds":{"xkb.*":"accept"}}}`), "t")
	l2.OnLoss.Kinds["keyd.unicodeNeedsCompose"] = "accept"
	if out, _ := Write(l2); out == nil || l2.Kbl != "0.13" {
		t.Errorf("keyd kind: written as %q", l2.Kbl)
	}
}

// TestKindsAdded013: the loss kinds and families of the 0.13 schema's onLoss that the 0.12 schema lacks are
// model.KindsAddedIn013.
func TestKindsAdded013(t *testing.T) {
	kinds := func(v string) map[string]bool {
		b, err := os.ReadFile("schema/" + v + "/kbl.schema.json")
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
		out := map[string]bool{}
		for _, k := range s.Defs.OnLoss.Properties.Kinds.PropertyNames.Enum {
			out[k] = true
		}
		return out
	}
	before, after := kinds("0.12"), kinds("0.13")
	var added []string
	for k := range after {
		if !before[k] {
			added = append(added, k)
		}
	}
	want := append([]string(nil), model.KindsAddedIn013...)
	sort.Strings(added)
	sort.Strings(want)
	if len(added) == 0 || strings.Join(added, " ") != strings.Join(want, " ") {
		t.Errorf("0.13 adds %v, model.KindsAddedIn013 is %v", added, want)
	}
}
