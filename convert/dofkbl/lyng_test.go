package dofkbl

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/format/dof"
	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// TestLyng imports the spec's fixture and compares it with the spec's expected import.
func TestLyng(t *testing.T) {
	data, err := os.ReadFile("../../testdata/kbl-spec/formats/dof/lyng.dof")
	if err != nil {
		t.Fatal(err)
	}
	f, r := dof.Parse(data, "lyng.dof")
	if r.HasErrors() {
		t.Fatal(r.Err())
	}
	l, ir := FromDof(f, "lyng.dof")
	for _, e := range ir.Entries {
		t.Logf("%s", e)
	}
	l.Schema = "https://yakbd.github.io/kbl-spec/schema/0.13/kbl.schema.json"
	got, _ := json.Marshal(l)
	want, err := os.ReadFile("../../testdata/kbl-spec/examples/dof-lyng.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	if d := kbljson.DiffJSON(got, want); d != "" {
		t.Errorf("import differs from the spec's example: %s", d)
	}
	back, er := ToDof(l, nil)
	for _, e := range er.Entries {
		t.Logf("export: %s", e)
	}
	out := dof.Write(back)
	t.Logf("%s", out)
	f2, r2 := dof.Parse(out, "lyng.dof")
	if r2.HasErrors() {
		t.Fatal(r2.Err())
	}
	l2, _ := FromDof(f2, "lyng.dof")
	l2.Kbl, l2.Schema = l.Kbl, l.Schema
	got2, _ := json.Marshal(l2)
	if d := kbljson.DiffJSON(got2, want); d != "" {
		t.Errorf("round trip differs: %s", d)
	}
}
