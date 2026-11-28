package kmn_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/kmnkbl"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/internal/fuzzcheck"
)

// FuzzRead: the .kmn reader keeps the bounds of docs/fuzzing.md on any bytes; a source it reads is written, read
// again and written again to the same bytes, and the layout imported from it writes as .kbl.json.
func FuzzRead(f *testing.F) {
	for _, b := range fuzzcheck.Read(f, append(fuzzcheck.Files(f, "testdata/*.kmn"),
		fuzzcheck.Files(f, "../../testdata/third_party/keymanapp-keyboards/*/*.kmn")...)) {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			k, r := kmn.Read(b, "fuzz.kmn")
			if k == nil || r.HasErrors() {
				if !r.HasErrors() {
					return errors.New("refused without an error")
				}
				return nil
			}
			w1 := kmn.Write(k)
			k2, r2 := kmn.Read(w1, "again.kmn")
			if k2 == nil {
				return fmt.Errorf("the written source does not read again: %s\n%s", r2.Summary(), w1)
			}
			if w2 := kmn.Write(k2); string(w1) != string(w2) {
				return fmt.Errorf("write, read, write is not stable:\n--- first\n%s\n--- second\n%s", w1, w2)
			}
			l, ir := kmnkbl.FromKMN(k, "fuzz.kmn", kmnkbl.ImportOptions{})
			if l != nil && !ir.HasErrors() {
				if data, jr := kbljson.Write(l); data == nil || jr.HasErrors() {
					return fmt.Errorf("an imported layout does not write as .kbl.json: %s", jr.Summary())
				}
			}
			return nil
		})
	})
}
