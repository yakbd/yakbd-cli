package akl_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/aklkbl"
	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/internal/fuzzcheck"
)

// FuzzRead: the reader keeps the bounds of docs/fuzzing.md on any bytes and refuses only with akl.malformed; a file it
// reads imports (aklkbl) without an error, passes the checks of SPEC §19 and writes as .kbl.json (D314); the
// import exports, the export reads again, and write → read → write of that export is stable.
func FuzzRead(f *testing.F) {
	if fuzzcheck.Seeds(f, "../../testdata/akl/*.jsonc", "../../testdata/kbl-spec/formats/akl/*.jsonc") == 0 {
		f.Fatal("no seeds")
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			file, r := akl.Parse(b, "fuzz.jsonc")
			if file == nil {
				if !r.HasErrors() || r.Entries[len(r.Entries)-1].Code != "akl.malformed" {
					return fmt.Errorf("refused without akl.malformed: %s", r.Summary())
				}
				return nil
			}
			if r.HasErrors() {
				return fmt.Errorf("read with errors: %s", r.Summary())
			}
			l, ir := aklkbl.FromAkl(file, "fuzz.jsonc")
			r.Merge(ir)
			r.Merge(l.Check())
			if r.HasErrors() {
				return fmt.Errorf("the import has errors: %s", r.Summary())
			}
			if data, wr := kbljson.Write(l); data == nil || wr.HasErrors() {
				return fmt.Errorf("the import does not write as .kbl.json: %s", wr.Summary())
			}
			out, er := aklkbl.ToAkl(l, nil)
			if er.HasErrors() {
				return fmt.Errorf("the export has errors: %s", er.Summary())
			}
			w1 := akl.Write(out)
			back, br := akl.Parse(w1, "fuzz.jsonc")
			if back == nil || br.HasErrors() {
				return fmt.Errorf("the export does not read again: %s\n%s", br.Summary(), w1)
			}
			if w2 := akl.Write(back); !bytes.Equal(w1, w2) {
				return fmt.Errorf("write → read → write differs:\n%s\n%s", w1, w2)
			}
			return nil
		})
	})
}
