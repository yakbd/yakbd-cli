package aklkbl

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
)

var update = flag.Bool("update", false, "rewrite the golden files of testdata/akl")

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
		t.Fatalf("%v (run go test ./convert/aklkbl -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs; got:\n%s", path, got)
	}
}

// importFile reads and imports a layout .jsonc file with the checks of SPEC §19, as yakbd convert does.
func importFile(t *testing.T, data []byte, name string) ([]byte, *loss.Report) {
	t.Helper()
	f, r := akl.Parse(data, name)
	if f == nil {
		t.Fatalf("%s: %s", name, r.Summary())
	}
	l, ir := FromAkl(f, name)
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

// TestFixtures imports each fixture of testdata/akl (golden .kbl.json and report), exports the import again
// (golden .back.jsonc and report) and imports that without errors.
func TestFixtures(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/akl/*.jsonc")
	n := 0
	for _, path := range files {
		if strings.HasSuffix(path, ".back.jsonc") {
			continue
		}
		n++
		base := strings.TrimSuffix(path, ".jsonc")
		data, _ := os.ReadFile(path)
		out, r := importFile(t, data, filepath.Base(path))
		golden(t, base+".kbl.json", out)
		golden(t, base+".import.txt", reportText(r))
		l, rr := kbljson.Read(out, "x.kbl.json")
		if rr.HasErrors() {
			t.Fatal(rr.Summary())
		}
		f, er := ToAkl(l, nil)
		if er.HasErrors() {
			t.Fatalf("%s: export: %s", path, reportText(er))
		}
		back := akl.Write(f)
		golden(t, base+".back.jsonc", back)
		golden(t, base+".export.txt", reportText(er))
		importFile(t, back, filepath.Base(path))
	}
	if n < 2 {
		t.Fatalf("%d fixtures", n)
	}
}

// TestExamples exports every example of the spec as akl.gg .jsonc (golden files in testdata/akl/examples); each export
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
		f, er := ToAkl(l, nil)
		if er.HasErrors() {
			t.Errorf("%s: export: %s", path, reportText(er))
			continue
		}
		name := strings.TrimSuffix(filepath.Base(path), ".kbl.json")
		out := akl.Write(f)
		golden(t, "../../testdata/akl/examples/"+name+".jsonc", out)
		golden(t, "../../testdata/akl/examples/"+name+".export.txt", reportText(er))
		importFile(t, out, name+".jsonc")
	}
}

func TestMalformed(t *testing.T) {
	for _, in := range []string{``, `[]`, `{}`, `{"layout": {"fingers": "a"}}`, `{"layout": {"fingers": []}}`,
		`{"layout": {"fingers": ["a","b","c","d","e"]}}`, `{"layout": {"fingers": [1]}}`, `/* x`, `{"layout": {"fingers": ["a"]}} x`} {
		f, r := akl.Parse([]byte(in), "x.jsonc")
		if f != nil || !r.HasErrors() || r.Entries[0].Code != "akl.malformed" {
			t.Errorf("%q: %v %s", in, f, r.Summary())
		}
	}
}

func TestTokens(t *testing.T) {
	got := strings.Join(akl.Tokens("a (b c) <d> e) ( f g"), "|")
	if got != "a|(b c)|<d>|e)|(|f|g" {
		t.Errorf("tokens %q", got)
	}
}
