package board

import (
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// FuzzRead reads info.json bytes: a board it accepts fills a layout that writes as .kbl.json.
func FuzzRead(f *testing.F) {
	f.Add([]byte(boardJSON), "LAYOUT_small")
	f.Add([]byte(`{"usb":{"vid":"0x1","pid":2},"layouts":{"LAYOUT":{"layout":[{"matrix":[0,0],"x":0,"y":-3.5}]}}}`), "")
	f.Fuzz(func(t *testing.T, data []byte, name string) {
		b, err := Read(data, name)
		if err != nil {
			return
		}
		l := &model.Layout{Metadata: model.Metadata{ID: "und", Name: "t"}}
		Fill(l, b, "k", &loss.Report{})
		if out, r := kbljson.Write(l); out == nil {
			t.Fatalf("not written: %s", r.Summary())
		}
	})
}
