package kbljson

import (
	"strings"
	"testing"
)

// TestVersions: a 0.12 file reads and is written back with its `kbl` and `$schema`; a layout without `kbl` is
// written as 0.12; a file of any other `kbl`, the withdrawn 0.1 to 0.8 included, is refused with one error at /kbl
// that names 0.12 and no schema errors (kbl D334).
func TestVersions(t *testing.T) {
	body := `"metadata":{"id":"en","name":"x"},"positions":{"KeyA":{"scanCode":"1E"}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a"}}]}`
	host := `,"hostLayout":{"characters":{"a":{"position":"KeyA"}}}`
	for _, doc := range []string{
		`{"$schema":"` + SchemaID + `","kbl":"0.12",` + body + `}`,
		`{"kbl":"0.12",` + body + host + `,"targets":{"qmk":{},"via":{}}}`,
	} {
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
		if back.Kbl != "0.12" || back.Schema != l.Schema {
			t.Errorf("wrote kbl %q $schema %q, want 0.12 %q", back.Kbl, back.Schema, l.Schema)
		}
		l.Kbl = ""
		if out, _ := Write(l); out == nil || l.Kbl != "0.12" {
			t.Errorf("without kbl: written as %q", l.Kbl)
		}
	}
	for _, kbl := range []string{"0.1", "0.4", "0.8", "0.9", "1.0"} {
		// a 0.8 member as well, which must not give a schema error of its own
		r := Validate([]byte(`{"kbl":"`+kbl+`",`+body+`,"targets":{"hostLayout":{"characters":{}}}}`), "t")
		if len(r.Entries) != 1 || r.Entries[0].Where.Path != "/kbl" || !strings.Contains(r.Entries[0].Message, `format version "`+kbl+`" is not read by this yakbd: it reads format 0.12 only`) {
			t.Errorf("kbl %s:\n%s\nwant one error at /kbl naming 0.12", kbl, r.Summary())
		}
	}
}
