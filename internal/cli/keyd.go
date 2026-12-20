package cli

import (
	"strings"

	"github.com/yakbd/yakbd-cli/convert/keydkbl"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

func readKeyd(b []byte, name string) (*model.Layout, *loss.Report) {
	l, r := keydkbl.FromKeyd(b, name)
	checked(l, r)
	return l, r
}

// writeKeyd writes the .conf; the compose lines of its characters U+0080 and above go next to it as
// <output without .conf>.compose (writeOptions.side).
func writeKeyd(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	conf, comp, r := keydkbl.ToKeyd(l, o.extra)
	if conf != nil && len(comp) > 0 && o.side != nil {
		*o.side = append(*o.side, sideFile{path: strings.TrimSuffix(o.out, ".conf") + ".compose", data: comp})
	}
	return conf, r
}
