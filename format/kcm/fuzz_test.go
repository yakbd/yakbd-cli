package kcm_test

import (
	"fmt"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/kcmkbl"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/internal/fuzzcheck"
	"github.com/yakbd/yakbd-cli/target/android/build"
)

// FuzzRead: the .kcm reader keeps the bounds of docs/fuzzing.md on any bytes; a file it reads writes, reads again
// and writes again to the same bytes, with the same character in every build state; it imports
// (convert/kcmkbl) without an error as a layout that writes as .kbl.json and builds for Android again.
func FuzzRead(f *testing.F) {
	fuzzcheck.Seeds(f, "../../testdata/third_party/aosp-kcm/*.kcm", "../../tools/android-check/kcm-nocode/res/raw/*.kcm")
	f.Fuzz(func(t *testing.T, b []byte) {
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			k, r := kcm.Read(b, "fuzz.kcm")
			if k == nil {
				if !r.HasErrors() {
					return fmt.Errorf("refused without an error")
				}
				return nil
			}
			w1 := kcm.Write(k)
			k2, r2 := kcm.Read(w1, "again.kcm")
			if k2 == nil {
				return fmt.Errorf("the written file does not read again: %s\n%s", r2.Summary(), w1)
			}
			if w2 := kcm.Write(k2); string(w1) != string(w2) {
				return fmt.Errorf("write, read, write is not stable:\n%s\n---\n%s", w1, w2)
			}
			for _, key := range k.Keys {
				k2key := k2.KeyByCode(key.KeyCode)
				for s := 0; s < build.States; s++ {
					if key.Char(build.Meta(s)) != k2key.Char(build.Meta(s)) {
						return fmt.Errorf("key %s state %d differs after the round trip", key.KeyCode, s)
					}
				}
			}
			l, ir := kcmkbl.FromKCM(k, "fuzz.kcm")
			if ir.HasErrors() {
				return fmt.Errorf("the import reports an error: %s", ir.Summary())
			}
			if l.Check().HasErrors() {
				return nil
			}
			if data, jr := kbljson.Write(l); data == nil || jr.HasErrors() {
				return fmt.Errorf("an imported layout does not write as .kbl.json: %s", jr.Summary())
			}
			build.Build(l, build.Options{})
			return nil
		})
	})
}
