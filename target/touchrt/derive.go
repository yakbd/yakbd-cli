package touchrt

import (
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Derive is rule touchFromHardware for a writer of another format (a Keyman touch layout of a file without touch
// sets, targets/keyman.md): the derived set and its keys, nil for a file without hardware layers, and the paths of
// the hardware layers it does not take.
func Derive(l *model.Layout) (*model.TouchLayerSet, map[string]*model.Key, []string) {
	if l.Hardware == nil || len(l.Hardware.Layers) == 0 {
		return nil, nil, nil
	}
	c := &compiler{l: l, opt: Options{Target: "derive"}, r: &loss.Report{}}
	set, keys := c.derive()
	var left []string
	for _, e := range c.r.Entries {
		if e.Code == c.kind("layerNotDerived") {
			left = append(left, e.Where.Path)
		}
	}
	return set, keys, left
}
