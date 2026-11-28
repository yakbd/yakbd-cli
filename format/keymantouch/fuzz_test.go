package keymantouch_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/kmnkbl"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/internal/fuzzcheck"
)

// FuzzRead: the touch layout reader keeps the bounds of docs/fuzzing.md; a file it reads writes, reads and writes
// again to the same bytes, and imports alone as a layout that writes as .kbl.json.
func FuzzRead(f *testing.F) {
	for _, b := range fuzzcheck.Read(f, append(fuzzcheck.Files(f, "testdata/*.keyman-touch-layout"),
		fuzzcheck.Files(f, "../../testdata/third_party/keymanapp-keyboards/*/*.keyman-touch-layout")...)) {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			l, r := keymantouch.Read(b, "fuzz.keyman-touch-layout")
			if l == nil {
				if !r.HasErrors() {
					return errors.New("refused without an error")
				}
				return nil
			}
			w1 := keymantouch.Write(l)
			l2, r2 := keymantouch.Read(w1, "again")
			if l2 == nil {
				return fmt.Errorf("the written file does not read again: %s\n%s", r2.Summary(), w1)
			}
			if w2 := keymantouch.Write(l2); string(w1) != string(w2) {
				return fmt.Errorf("write, read, write is not stable")
			}
			if k, kr := kmnkbl.FromTouch(l, "fuzz.keyman-touch-layout"); k != nil && !kr.HasErrors() {
				if data, jr := kbljson.Write(k); data == nil || jr.HasErrors() {
					return fmt.Errorf("an imported layout does not write as .kbl.json: %s", jr.Summary())
				}
			}
			return nil
		})
	})
}
