package androidime

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// TestNameInvalid: a pinned packageName with a keyword segment is androidime.nameInvalid (error, naming the member);
// accepted, the package of rule packageName is used (kbl D315).
func TestNameInvalid(t *testing.T) {
	body := `"positions":{"KeyQ":{}},"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyQ":"q"}}]},` +
		`"targets":{"androidime":{"packageName":"a.class.b"}}}`
	for _, acc := range []string{"", `"onLoss":{"default":"accept"},`} {
		l, rr := kbljson.Read([]byte(`{"kbl":"0.12","metadata":{"id":"en-t-k0-test","name":"T","version":"1.0"},`+acc+body), "t.kbl.json")
		if l == nil {
			t.Fatal(rr.Summary())
		}
		res, r := Build(l, Options{})
		found := false
		for _, e := range r.Entries {
			if e.Code == "androidime.nameInvalid" {
				found = true
				key := "inFile" // only an error names the way through (policy.Way); accepted, the member stays in inFileMember
				if acc != "" {
					key = "inFileMember"
				}
				if in, _ := e.Detail[key].(string); !strings.Contains(in, "targets.androidime.packageName") {
					t.Errorf("message %q", e.Message)
				}
			}
		}
		if !found || (res != nil) != (acc != "") {
			t.Fatalf("accept %q: %v %s", acc, res != nil, r.Summary())
		}
		if res != nil && res.Pins.PackageName != "org.yakbd.keyboard.en_t_k0_test.ime" {
			t.Errorf("package %s", res.Pins.PackageName)
		}
	}
}
