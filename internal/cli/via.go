package cli

import (
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/qmk/via"
)

// writeVIA writes VIA's saved layout (.layout.json) of the qmk target's build (kbl-spec targets/qmk.md §6).
func writeVIA(l *model.Layout, o writeOptions) ([]byte, *loss.Report) { return via.VIAFile(l, o.extra) }

// writeVial writes Vial's saved layout (.vil) of the qmk target's build (kbl-spec targets/qmk.md §6).
func writeVial(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	return via.VialFile(l, o.extra)
}
