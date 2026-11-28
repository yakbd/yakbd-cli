package build

import (
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Pin returns l with every Android default written into targets.android (targets/android.md §6), and the build's
// report. It is nil when the build fails.
func Pin(l *model.Layout, opt Options) (*model.Layout, *loss.Report) {
	res, r := Build(l, opt)
	if res == nil {
		return nil, r
	}
	out := *l
	t := model.Targets{}
	if l.Targets != nil {
		t = *l.Targets
	}
	a := *res.Pins
	if l.Targets != nil && l.Targets.Android != nil {
		a.OnLoss = l.Targets.Android.OnLoss
	}
	t.Android = &a
	out.Targets = &t
	return &out, r
}
