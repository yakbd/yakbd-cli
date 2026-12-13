package chromeos

import (
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/target/chromeos/build"
)

// TestNoHardwareLayersAccepted: accepted, chromeos.noHardwareLayers builds an input method with no key handlers
// (kbl D312); by default it is an error.
func TestNoHardwareLayersAccepted(t *testing.T) {
	body := `"keys":{"a":{"output":"a"}},"touch":[{"layers":[{"id":"base","rows":[["a"]]}]}]}`
	for _, acc := range []string{"", `"onLoss":{"default":"accept"},`} {
		l, rr := kbljson.Read([]byte(`{"kbl":"0.12","metadata":{"id":"en-t-k0-test","name":"T","version":"1.0"},`+acc+body), "t.kbl.json")
		if l == nil {
			t.Fatal(rr.Summary())
		}
		res, r := build.Build(l, build.Options{})
		if (res != nil) != (acc != "") || len(r.Codes()) == 0 {
			t.Fatalf("accept %q: %v %s", acc, res != nil, r.Summary())
		}
		if res != nil && (len(res.Data.Keys) != 0 || len(res.Positions) != 0) {
			t.Errorf("key handlers: %v %v", res.Data.Keys, res.Positions)
		}
	}
}
