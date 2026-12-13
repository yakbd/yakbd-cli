package cli

import (
	"github.com/yakbd/yakbd-cli/convert/aklkbl"
	"github.com/yakbd/yakbd-cli/convert/dofkbl"
	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/format/dof"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// readDof reads a .dof file (docs/dof.md): an input that holds a layout always imports, its losses in the report.
func readDof(b []byte, name string) (*model.Layout, *loss.Report) {
	f, r := dof.Parse(b, name)
	if f == nil {
		return nil, r
	}
	l, ir := dofkbl.FromDof(f, name)
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func writeDof(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	f, r := dofkbl.ToDof(l, o.extra)
	if r.HasErrors() {
		return nil, r
	}
	return dof.Write(f), r
}

// readAkl reads a layout .jsonc file of akl.gg (docs/akl.md).
func readAkl(b []byte, name string) (*model.Layout, *loss.Report) {
	f, r := akl.Parse(b, name)
	if f == nil {
		return nil, r
	}
	l, ir := aklkbl.FromAkl(f, name)
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func writeAkl(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	f, r := aklkbl.ToAkl(l, o.extra)
	if r.HasErrors() {
		return nil, r
	}
	return akl.Write(f), r
}
