package keyman

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// TestRouteKMN: a file with touch sets builds on route kmn by default: a .kmn, its touch layout, a .kps naming the
// .kmx and the .js, and kmc steps for both and the package.
func TestRouteKMN(t *testing.T) {
	l := read(t, "touch-qwerty.kbl.json")
	r := &loss.Report{}
	if got := Route(l, "", r); got != "kmn" || codes(r)["keymanDefault.route"].Code == "" {
		t.Fatalf("route %s: %s", got, r.Summary())
	}
	if got := Route(read(t, "minimal-qwerty.kbl.json"), "", &loss.Report{}); got != "ldml" {
		t.Errorf("hardware-only route %s", got)
	}
	l.Targets = &model.Targets{Keyman: &model.KeymanTarget{Route: "ldml"}}
	if got := Route(l, "", &loss.Report{}); got != "ldml" {
		t.Errorf("pinned route %s", got)
	}
	if got := Route(l, "kmn", &loss.Report{}); got != "kmn" {
		t.Errorf("flag route %s", got)
	}
	res, br := BuildKMN(l, Options{})
	if res == nil {
		t.Fatal(br.Summary())
	}
	if res.Touch == nil || !strings.Contains(string(res.KMN), "store(&LAYOUTFILE) '"+res.Pins.KeyboardID+".keyman-touch-layout'") {
		t.Errorf("touch layout not named:\n%s", res.KMN)
	}
	kps := string(res.KPS)
	if !strings.Contains(kps, res.Pins.KeyboardID+".js") || !strings.Contains(kps, res.Pins.KeyboardID+".kmx") || strings.Count(kps, "<Keyboard>") != 1 {
		t.Errorf("kps:\n%s", kps)
	}
	if _, ok := codes(br)["keyman.desktopOnly"]; ok {
		t.Errorf("route kmn reports keyman.desktopOnly")
	}
	cr := &loss.Report{}
	b := Run(fakeKMC{version: DefaultKMCVersion}, "", res.Sources(), res.Steps(), cr)
	if b == nil || cr.HasErrors() {
		t.Fatal(cr.Summary())
	}
	for _, p := range []string{res.KMXPath(), res.JSPath(), res.KMPPath()} {
		if len(b.Files[p]) == 0 {
			t.Errorf("no %s", p)
		}
	}
}
