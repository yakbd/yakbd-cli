package dofkbl

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/dof"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

var update = flag.Bool("update", false, "rewrite the golden files of testdata/dof")

// reportText is a report as golden text: one line per entry.
func reportText(r *loss.Report) []byte {
	var b bytes.Buffer
	for _, e := range r.Entries {
		fmt.Fprintf(&b, "%s %s %s: %s\n", e.Severity, e.Code, e.Where.Path, e.Message)
	}
	return b.Bytes()
}

func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./convert/dofkbl -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs; got:\n%s", path, got)
	}
}

// importFile reads and imports a .dof file with the checks of SPEC §19, as yakbd convert does.
func importFile(t *testing.T, data []byte, name string) ([]byte, *loss.Report) {
	t.Helper()
	f, r := dof.Parse(data, name)
	if f == nil {
		t.Fatalf("%s: %s", name, r.Summary())
	}
	l, ir := FromDof(f, name)
	r.Merge(ir)
	r.Merge(l.Check())
	if r.HasErrors() {
		t.Fatalf("%s: import has errors: %s", name, reportText(r))
	}
	out, wr := kbljson.Write(l)
	if wr.HasErrors() {
		t.Fatalf("%s: the import does not write as .kbl.json: %s", name, reportText(wr))
	}
	return out, r
}

// TestFixtures imports each fixture of testdata/dof (golden .kbl.json and report), exports the import again
// (golden .back.dof and report) and imports that without errors.
func TestFixtures(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/dof/*.dof")
	n := 0
	for _, path := range files {
		if strings.HasSuffix(path, ".back.dof") {
			continue
		}
		n++
		base := strings.TrimSuffix(path, ".dof")
		data, _ := os.ReadFile(path)
		out, r := importFile(t, data, filepath.Base(path))
		golden(t, base+".kbl.json", out)
		golden(t, base+".import.txt", reportText(r))
		l, rr := kbljson.Read(out, "x.kbl.json")
		if rr.HasErrors() {
			t.Fatal(rr.Summary())
		}
		f, er := ToDof(l, nil)
		if er.HasErrors() {
			t.Fatalf("%s: export: %s", path, reportText(er))
		}
		back := dof.Write(f)
		golden(t, base+".back.dof", back)
		golden(t, base+".export.txt", reportText(er))
		importFile(t, back, filepath.Base(path))
	}
	if n < 2 {
		t.Fatalf("%d fixtures", n)
	}
}

// TestExamples exports every example of the spec as .dof (golden files in testdata/dof/examples); each export
// imports again without errors.
func TestExamples(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/kbl-spec/examples/*.kbl.json")
	if len(files) == 0 {
		t.Fatal("no examples")
	}
	for _, path := range files {
		data, _ := os.ReadFile(path)
		l, r := kbljson.Read(data, filepath.Base(path))
		if r.HasErrors() {
			t.Fatalf("%s: %s", path, r.Summary())
		}
		f, er := ToDof(l, nil)
		if er.HasErrors() {
			t.Errorf("%s: export: %s", path, reportText(er))
			continue
		}
		name := strings.TrimSuffix(filepath.Base(path), ".kbl.json")
		out := dof.Write(f)
		golden(t, "../../testdata/dof/examples/"+name+".dof", out)
		golden(t, "../../testdata/dof/examples/"+name+".export.txt", reportText(er))
		importFile(t, out, name+".dof")
	}
}

func TestMalformed(t *testing.T) {
	for _, in := range []string{``, `[]`, `{"layers": {}}`, `{"layers": {"main": [1]}}`, `{"layers": {"main": ["a"], "x": "y"}}`, `{"layers": []}`, `{} x`} {
		f, r := dof.Parse([]byte(in), "x.dof")
		if f != nil || !r.HasErrors() || r.Entries[0].Code != "dof.malformed" {
			t.Errorf("%q: %v %s", in, f, r.Summary())
		}
	}
}

// TestToken: a text is written as the key that libdof reads as that text.
func TestToken(t *testing.T) {
	for _, tc := range []struct{ text, want string }{{"~", `\~`}, {"*", `\*`}, {" ", "spc"}, {"\r", "ret"}, {"\b", "bsp"},
		{"ab", "ab"}, {"#x", "##x"}, {"@x", "#@x"}, {"&x", "#&x"}, {"SPC", "#SPC"}, {"rpt", "#rpt"}, {"Shift", "#Shift"},
		{`\#x`, `#\#x`}, {`\~`, `#\~`}, {"#", "#"}, {"@", "@"}} {
		ex := &exporter{l: &model.Layout{}, said: map[string]bool{}, r: &loss.Report{}}
		got, ok := ex.token(model.TextBinding(tc.text), "")
		if !ok || got != tc.want {
			t.Errorf("%q written as %q, want %q", tc.text, got, tc.want)
		}
		if k := readKey(got); k.kind != keyText || k.text != tc.text {
			t.Errorf("%q reads as %+v, want the text %q", got, k, tc.text)
		}
	}
	ex := &exporter{l: &model.Layout{}, said: map[string]bool{}, r: &loss.Report{}}
	if _, ok := ex.token(model.TextBinding("a b"), ""); ok || ex.r.Entries[0].Code != "dof.outputNotExpressible" {
		t.Errorf("text with a space: %v", ex.r.Entries)
	}
}

func TestSlugAndEscape(t *testing.T) {
	for in, want := range map[string]string{"Skerry Test": "und-x-skerry-test", "Ærøskøbing 2": "und-x-r-sk-bing-2", "": "und-x-dof",
		"Abcdefghijkl": "und-x-abcdefgh", "--": "und-x-dof"} {
		if got := Slug(in, "dof"); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Escape("a* é"); got != `a\u{2a}\u{20}\u{e9}` {
		t.Errorf("Escape: %q", got)
	}
	if s, n := Unescape(`a\u{2a}\u{e9}\m{x}`); s != "a*é" || n != 13 {
		t.Errorf("Unescape: %q %d", s, n)
	}
}
