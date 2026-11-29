package keyman

import (
	"flag"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/target"
)

// TestPin: a pinned file, written and read back, builds on the same route with no default left (route ldml: the
// same CLDR source; the form is pinned as hardware.formId with the implied form inlined).
func TestPin(t *testing.T) {
	for _, c := range []struct{ file, route string }{{"minimal-qwerty.kbl.json", "ldml"}, {"touch-qwerty.kbl.json", "kmn"}} {
		l := read(t, c.file)
		l.Metadata.Copyright = "© 2026 Test"
		pinned, r := Pin(l, Options{})
		if pinned == nil {
			t.Fatalf("%s: %s", c.file, r.Summary())
		}
		if codes(r)["keymanDefault.kmcVersion"].Code == "" || codes(r)["keymanDefault.route"].Code == "" {
			t.Errorf("%s: pin reports no kmcVersion or route default: %s", c.file, r.Summary())
		}
		data, wr := kbljson.Write(pinned)
		if wr.HasErrors() {
			t.Fatal(wr.Summary())
		}
		back, br := kbljson.Read(data, c.file)
		if br.HasErrors() {
			t.Fatalf("%s: %s", c.file, br.Summary())
		}
		if back.Targets.Keyman.Route != c.route {
			t.Errorf("%s: route %q", c.file, back.Targets.Keyman.Route)
		}
		again, ar := Pin(back, Options{})
		if again == nil {
			t.Fatal(ar.Summary())
		}
		for _, e := range ar.Entries {
			if strings.HasPrefix(e.Code, "keymanDefault.") {
				t.Errorf("%s: still defaulted after pin: %s", c.file, e.String())
			}
		}
		if c.route == "ldml" {
			before, _ := Build(l, Options{})
			after, _ := Build(back, Options{})
			if before == nil || after == nil || string(before.XML) != string(after.XML) {
				t.Errorf("%s: the pinned form changes the CLDR source", c.file)
			}
		}
	}
}

// TestInstaller: installer writes the .kmp alone; without kmc it fails and writes nothing.
func TestInstaller(t *testing.T) {
	run := func(k KMC, out string) (*target.Result, *loss.Report) {
		fs := flag.NewFlagSet("installer", flag.ContinueOnError)
		c := Target{}.Command("installer", fs).(*installerCmd)
		if err := fs.Parse([]string{"-o", out, "-kmc", "/nonexistent/kmc"}); err != nil {
			t.Fatal(err)
		}
		if err := c.Check(); err != nil {
			t.Fatal(err)
		}
		c.runner = k
		j := &target.Job{Layout: read(t, "touch-qwerty.kbl.json"), Report: &loss.Report{}}
		return c.Run(j), j.Report
	}
	res, r := run(fakeKMC{version: DefaultKMCVersion}, "")
	if res == nil || len(res.Files) != 1 {
		t.Fatalf("%+v %s", res, r.Summary())
	}
	if f := res.Files[0]; !strings.HasSuffix(f.Path, ".kmp") || !strings.Contains(string(f.Data), ".kps") {
		t.Errorf("file %s: %q", f.Path, f.Data)
	}
	if res, _ := run(fakeKMC{version: DefaultKMCVersion}, "x/mine.kmp"); res.Files[0].Path != "x/mine.kmp" {
		t.Errorf("-o: %s", res.Files[0].Path)
	}
	fs := flag.NewFlagSet("installer", flag.ContinueOnError)
	c := Target{}.Command("installer", fs)
	fs.Parse([]string{"-kmc", "off"})
	if c.Check() == nil {
		t.Error("-kmc off accepted")
	}
}
