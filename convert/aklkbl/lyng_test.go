package aklkbl

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/format/kbljson"
)

func TestLyng(t *testing.T) {
	data, err := os.ReadFile("../../testdata/kbl-spec/formats/akl/lyng.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	f, r := akl.Parse(data, "lyng.jsonc")
	if r.HasErrors() {
		t.Fatal(r.Err())
	}
	l, ir := FromAkl(f, "lyng.jsonc")
	r.Merge(ir)
	for _, e := range r.Entries {
		t.Logf("%s", e)
	}
	l.Schema = "https://yakbd.github.io/kbl-spec/schema/0.12/kbl.schema.json"
	got, _ := json.Marshal(l)
	want, _ := os.ReadFile("../../testdata/kbl-spec/examples/akl-lyng.kbl.json")
	if d := kbljson.DiffJSON(got, want); d != "" {
		t.Errorf("import differs: %s", d)
	}
	back, er := ToAkl(l, nil)
	for _, e := range er.Entries {
		t.Logf("export: %s", e)
	}
	out := akl.Write(back)
	t.Logf("%s", out)
	f2, r2 := akl.Parse(out, "lyng.jsonc")
	if r2.HasErrors() {
		t.Fatal(r2.Err())
	}
	l2, _ := FromAkl(f2, "lyng.jsonc")
	l2.Kbl, l2.Schema = l.Kbl, l.Schema
	got2, _ := json.Marshal(l2)
	if d := kbljson.DiffJSON(got2, want); d != "" {
		t.Errorf("round trip differs: %s", d)
	}
}
