package aklkbl

import (
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/dofkbl"
	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/format/dof"
	"github.com/yakbd/yakbd-cli/model"
)

// spaceOf returns the base-layer binding of Space ("" when none) and whether a position other than Space types a
// space there.
func spaceOf(t *testing.T, l *model.Layout) (string, bool) {
	t.Helper()
	if l.Hardware == nil || len(l.Hardware.Layers) == 0 {
		t.Fatal("no layers")
	}
	other := false
	got := ""
	for p, b := range l.Hardware.Layers[0].Bindings {
		if b == nil || b.Kind != model.BindText || b.Text != " " {
			continue
		}
		if p == "Space" {
			got = " "
		} else {
			other = true
		}
	}
	return got, other
}

// TestSpaceThumbRoundTrip: a space thumb of one community format reaches the other's thumb and back as Space with
// no pins of its own (kbl D330): dof -> kbl -> akl -> kbl, and akl -> kbl -> dof (ortho board) -> kbl.
func TestSpaceThumbRoundTrip(t *testing.T) {
	data, err := os.ReadFile("../../testdata/kbl-spec/formats/dof/lyng.dof")
	if err != nil {
		t.Fatal(err)
	}
	df, r := dof.Parse(data, "lyng.dof")
	if r.HasErrors() {
		t.Fatal(r.Err())
	}
	l, _ := dofkbl.FromDof(df, "lyng.dof")
	af, _ := ToAkl(l, nil)
	out := akl.Write(af)
	af2, r2 := akl.Parse(out, "lyng.jsonc")
	if r2.HasErrors() {
		t.Fatal(r2.Err())
	}
	l2, _ := FromAkl(af2, "lyng.jsonc")
	if s, other := spaceOf(t, l2); s != " " || other {
		t.Errorf("dof -> akl: Space %q, another space position %v\n%s", s, other, out)
	}
	if k := l2.Targets.Akl.Keys["Space"]; k == nil || k.Row != "leftThumb" || k.Column != 0 {
		t.Errorf("dof -> akl: Space pin %+v", k)
	}

	data, err = os.ReadFile("../../testdata/kbl-spec/formats/akl/lyng.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	af, r = akl.Parse(data, "lyng.jsonc")
	if r.HasErrors() {
		t.Fatal(r.Err())
	}
	l, _ = FromAkl(af, "lyng.jsonc")
	l.Targets.Dof = &model.DofTarget{Board: &model.DofBoard{Name: "ortho"}}
	df, er := dofkbl.ToDof(l, nil)
	saw := false
	for _, e := range er.Entries {
		if e.Code == "dofDefault.cells" {
			if v, ok := e.Detail["value"].(map[string]any); ok && v["Space"] == "3 0" {
				saw = true
			}
		}
	}
	if !saw {
		t.Errorf("akl -> dof: no dofDefault.cells entry with Space 3 0: %v", er.Entries)
	}
	dout := dof.Write(df)
	df2, r3 := dof.Parse(dout, "lyng.dof")
	if r3.HasErrors() {
		t.Fatal(r3.Err())
	}
	l3, _ := dofkbl.FromDof(df2, "lyng.dof")
	if s, other := spaceOf(t, l3); s != " " || other {
		t.Errorf("akl -> dof: Space %q, another space position %v\n%s", s, other, dout)
	}
}
