package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConvertVIA: convert writes .layout.json and .vil by suffix and by -to; reading either is refused with the
// formats yakbd reads.
func TestConvertVIA(t *testing.T) {
	dir := t.TempDir()
	in := addMembers(t, "../../testdata/kbl-spec/examples/qmk-ansi-colemak.kbl.json", dir, "vial")
	for _, c := range []struct{ args []string }{
		{[]string{"convert", "-q", in, filepath.Join(dir, "a.layout.json")}},
		{[]string{"convert", "-q", in, filepath.Join(dir, "a.vil")}},
		{[]string{"convert", "-q", "-to", "via", in, filepath.Join(dir, "b.json")}},
		{[]string{"convert", "-q", "-to", "vial", in, filepath.Join(dir, "b.txt")}},
	} {
		var out, errb bytes.Buffer
		if code := Run(c.args, &out, &errb); code != ExitOK {
			t.Fatalf("%v: exit %d: %s", c.args, code, errb.String())
		}
	}
	a, _ := os.ReadFile(filepath.Join(dir, "a.layout.json"))
	b, _ := os.ReadFile(filepath.Join(dir, "b.json"))
	if !bytes.Contains(a, []byte(`"vendorProductId": 4276969568`)) || !bytes.Equal(a, b) {
		t.Errorf("VIA output by suffix and by -to differ or lack the ids:\n%s", a)
	}
	v, _ := os.ReadFile(filepath.Join(dir, "a.vil"))
	w, _ := os.ReadFile(filepath.Join(dir, "b.txt"))
	if !bytes.Contains(v, []byte(`"vial_protocol": 6`)) || !bytes.Equal(v, w) {
		t.Errorf("Vial output by suffix and by -to differ:\n%s", v)
	}
	for _, c := range []struct{ args []string }{
		{[]string{"convert", filepath.Join(dir, "a.layout.json"), filepath.Join(dir, "x.kbl.json")}},
		{[]string{"convert", "-from", "vial", filepath.Join(dir, "a.vil"), filepath.Join(dir, "y.kbl.json")}},
		{[]string{"validate", filepath.Join(dir, "a.vil")}},
	} {
		code, _, e := run(c.args...)
		if code != ExitError || !strings.Contains(e, "is written only, not read (want .kbl.json") {
			t.Errorf("%v: exit %d: %s", c.args, code, e)
		}
	}
	if _, o, e := run("convert", "-h"); !strings.Contains(o+e, "kps, via, vial") {
		t.Errorf("convert -h does not name via and vial:\n%s%s", o, e)
	}
}
