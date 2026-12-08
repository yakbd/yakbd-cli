package build

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/ico"
	"github.com/yakbd/yakbd-cli/model"
)

// TestIndicatorIcon: placement dll puts the frames into the DLL, placement file leaves the DLL without them; both carry
// the field into the pins; an unreadable icon is icon.invalid; an .ico with few sizes is icon.sizesMissing with the
// sizes in the detail.
func TestIndicatorIcon(t *testing.T) {
	frame := ico.Frame{Width: 16, Height: 16, Planes: 1, BitCount: 32, Data: dib16()}
	good := base64.StdEncoding.EncodeToString(ico.Encode([]ico.Frame{frame}))
	for _, c := range []struct {
		icon      *model.IndicatorIcon
		frames    int
		wantKinds string
	}{
		{&model.IndicatorIcon{ICO: good}, 1, "icon.sizesMissing"},
		{&model.IndicatorIcon{ICO: good, Placement: "file"}, 0, "icon.sizesMissing"},
		{&model.IndicatorIcon{ICO: "AAABAAEAEBA="}, -1, "icon.invalid"},
	} {
		l := read(t, "../../../testdata/kbl-spec/examples/latin-altgr-deadkeys.kbl.json")
		l.Kbl = "0.5"
		l.Targets.Windows.IndicatorIcon = c.icon
		res, r := Lower(l, Options{LangIDAtInstall: true})
		if !strings.Contains(kinds(r), c.wantKinds) {
			t.Errorf("%+v: kinds %s", c.icon, kinds(r))
		}
		if c.frames < 0 {
			if res != nil {
				t.Errorf("%+v: built", c.icon)
			}
			continue
		}
		if res == nil {
			t.Fatalf("%+v: %s", c.icon, r.Summary())
		}
		if len(res.DLL.Icon) != c.frames || res.Pins.IndicatorIcon != c.icon {
			t.Errorf("%+v: %d frames, pins %+v", c.icon, len(res.DLL.Icon), res.Pins.IndicatorIcon)
		}
		for _, e := range r.Entries {
			if e.Code == "icon.sizesMissing" {
				if s, _ := e.Detail["sizes"].([]int); len(s) != 9 {
					t.Errorf("detail %v", e.Detail)
				}
			}
		}
	}
}

// dib16 is a 16x16 32-bit bitmap frame, grey, opaque.
func dib16() []byte {
	b := []byte{40, 0, 0, 0, 16, 0, 0, 0, 32, 0, 0, 0, 1, 0, 32, 0}
	b = append(b, make([]byte, 24)...)
	for i := 0; i < 256; i++ {
		b = append(b, 128, 128, 128, 255)
	}
	return append(b, make([]byte, 4*16)...)
}
