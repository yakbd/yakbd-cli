package build

import (
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Pin returns l with every value a rule of the qmk target decided written into targets.qmk (targets/qmk.md §8):
// keymap, the keycodes rule keycode gave, layers ([] for rule layers), layerCount, matrix (when every key has its
// matrix place), and, for the outputs the file adds, targets.via.name and targets.vial.uid and layoutOptions; and the build's report. It is nil
// when the build fails.
func Pin(l *model.Layout, opt Options) (*model.Layout, *loss.Report) {
	opt.Output = PinAll
	res, r := Build(l, opt)
	if res == nil {
		return nil, r
	}
	out := *l
	t := model.Targets{}
	if l.Targets != nil {
		t = *l.Targets
	}
	t.QMK = res.Pins
	if t.VIA != nil {
		t.VIA = res.VIA
	}
	if t.Vial != nil {
		t.Vial = res.Vial
	}
	out.Targets = &t
	return &out, r
}
