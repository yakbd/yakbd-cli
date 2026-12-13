package build

import (
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

func TestExamples(t *testing.T) {
	for _, name := range []string{"qmk-ansi-colemak.kbl.json", "qmk-ortho-altgr-layer.kbl.json"} {
		b, err := os.ReadFile("../../../testdata/kbl-spec/examples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		l, r := kbljson.Read(b, name)
		if l == nil {
			t.Fatal(r.Summary())
		}
		res, r := Build(l, Options{})
		if res == nil {
			t.Fatalf("%s: %s", name, r.Summary())
		}
		t.Logf("%s\n%s\n%s", name, r.Summary(), File(res))
	}
}
