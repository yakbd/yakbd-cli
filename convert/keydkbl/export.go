package keydkbl

import (
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/keyd/build"
)

// ToKeyd writes l as the keyd target's .conf and its compose lines (targets/keyd.md), under the file's policies
// and extra. Both are nil when the report has errors; the compose lines are empty when the .conf sends no character
// U+0080 and above.
func ToKeyd(l *model.Layout, extra *model.OnLoss) (conf, compose []byte, r *loss.Report) {
	res, r := build.Build(l, build.Options{Policy: extra})
	if res == nil {
		return nil, nil, r
	}
	return res.Conf, res.Compose, r
}
