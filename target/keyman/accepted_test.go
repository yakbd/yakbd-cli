package keyman

import (
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// TestNoHardwareLayersTakesKMN: route ldml without hardware layers reports keyman.noHardwareLayers; accepted, pin
// writes route kmn (kbl D312).
func TestNoHardwareLayersTakesKMN(t *testing.T) {
	for _, acc := range []string{"", `"onLoss":{"default":"accept"},`} {
		l, rr := kbljson.Read([]byte(`{"kbl":"0.12",`+acc+`"metadata":{"id":"en-t-k0-empty","name":"Empty","version":"0.1.0"}}`), "t.kbl.json")
		if l == nil {
			t.Fatal(rr.Summary())
		}
		p, r := Pin(l, Options{})
		if _, ok := codes(r)["keyman.noHardwareLayers"]; !ok {
			t.Fatalf("no keyman.noHardwareLayers: %s", r.Summary())
		}
		if acc == "" {
			if p != nil {
				t.Errorf("built by default")
			}
			continue
		}
		if p == nil || p.Targets.Keyman.Route != "kmn" {
			t.Fatalf("accepted: %v %s", p, r.Summary())
		}
	}
}
