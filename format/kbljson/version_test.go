package kbljson

import (
	"strings"
	"testing"
)

// TestVersions: a 0.4 file reads and is written back as 0.4 with its `$schema`; a file of a withdrawn preview
// (0.1 to 0.3) is refused with the two strings that make it a 0.4 file (kbl COMPATIBILITY.md, D281); any other
// `kbl` is refused as one a newer yakbd may read.
func TestVersions(t *testing.T) {
	const s04 = "https://yakbd.github.io/kbl-spec/schema/0.4/kbl.schema.json"
	body := `"metadata":{"id":"en","name":"x"},"positions":{"KeyA":{"scanCode":"1E"}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a"}}]}`
	for _, doc := range []string{`{"$schema":"` + s04 + `","kbl":"0.4",` + body + `}`, `{"kbl":"0.4",` + body + `}`} {
		l, r := Read([]byte(doc), "t")
		if l == nil {
			t.Fatalf("%s: %s", doc, r.Summary())
		}
		out, wr := Write(l)
		if out == nil {
			t.Fatalf("%s: %s", doc, wr.Summary())
		}
		back, rr := Read(out, "back")
		if back == nil {
			t.Fatalf("written file: %s", rr.Summary())
		}
		if back.Kbl != "0.4" || back.Schema != l.Schema {
			t.Errorf("wrote kbl %q $schema %q, want 0.4 %q", back.Kbl, back.Schema, l.Schema)
		}
	}
	for _, kbl := range []string{"0.1", "0.2", "0.3"} {
		r := Validate([]byte(`{"$schema":"https://yakbd.github.io/kbl-spec/schema/`+kbl+`/kbl.schema.json","kbl":"`+kbl+`",`+body+`}`), "t")
		want := `format version "` + kbl + `" is not read by this yakbd (it reads 0.4); 0.1–0.3 files become 0.4 files by changing "kbl" to "0.4" and "$schema" to ` + s04
		if len(r.Entries) != 1 || r.Entries[0].Message != want || r.Entries[0].Where.Path != "/kbl" {
			t.Errorf("kbl %s:\n%s\nwant one error at /kbl: %s", kbl, r.Summary(), want)
		}
	}
	r := Validate([]byte(`{"kbl":"0.5",`+body+`}`), "t")
	if len(r.Entries) != 1 || !strings.Contains(r.Entries[0].Message, `format version "0.5" is not read by this yakbd (it reads 0.4); a newer yakbd may read it`) {
		t.Errorf("kbl 0.5:\n%s", r.Summary())
	}
}
