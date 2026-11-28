package kbdgenkbl

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
)

// TestExamples exports every example of the spec as a bundle: the bundle reads back, holds one layout, and imports
// without errors. (The examples are not kbdgen's own shapes, so the round trip may lose data; the losses are
// reported.)
func TestExamples(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/kbl-spec/examples/*.kbl.json")
	if len(files) == 0 {
		t.Fatal("no examples")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		l, r := kbljson.Read(data, filepath.Base(f))
		if r.HasErrors() {
			t.Fatalf("%s: %v", f, r.Err())
		}
		b, er := ToBundle(l)
		if er.HasErrors() {
			t.Errorf("%s: export: %v", f, er.Err())
			continue
		}
		back, err := readFiles(b.Files())
		if err != nil || len(back.Layouts) != 1 {
			t.Errorf("%s: the exported bundle does not read: %v", f, err)
			continue
		}
		l2, r2 := FromBundle(back, back.Layouts[0].Tag, "x.kbdgen")
		r2.Merge(l2.Check())
		for _, e := range r2.Entries {
			if e.Severity == loss.Error {
				t.Errorf("%s: re-import: %s", f, e)
			}
		}
		if _, wr := kbljson.Write(l2); wr.HasErrors() {
			t.Errorf("%s: %v", f, wr.Err())
		}
	}
}
