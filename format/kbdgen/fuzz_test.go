package kbdgen_test

import (
	"errors"
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/yakbd/yakbd-cli/convert/kbdgenkbl"
	"github.com/yakbd/yakbd-cli/format/kbdgen"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/internal/fuzzcheck"
)

const corpus = "../../testdata/third_party/giellalt-keyboards"

// FuzzRead: the YAML reader keeps the bounds of docs/fuzzing.md on any bytes; ParseSkipping fails only with a
// SyntaxError outside the subset; a document Parse reads is written, read again and written again to the same bytes; as a layout file of a bundle it imports (convert/kbdgenkbl)
// without a panic, a layout without errors writes as .kbl.json, and its export reads again as a bundle.
func FuzzRead(f *testing.F) {
	fuzzcheck.Seeds(f, corpus+"/*/*.kbdgen/layouts/*.yaml", corpus+"/*/*.kbdgen/project.yaml")
	f.Fuzz(func(t *testing.T, b []byte) {
		var n *kbdgen.Node
		// the bytes as they are, as a bundle's layout file: entries outside the subset are left out, and what is
		// left imports without a panic; a layout without errors writes as .kbl.json
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			bundle, err := kbdgen.Read(fstest.MapFS{
				"project.yaml":    {Data: []byte("locales:\n  en:\n    name: x\n    description: x\nauthor: a\n")},
				"layouts/en.yaml": {Data: b},
			})
			if err != nil {
				return nil
			}
			l, r := kbdgenkbl.FromBundle(bundle, "en", "fuzz.kbdgen")
			if l == nil || r.HasErrors() {
				return nil
			}
			if r.Merge(l.Check()); r.HasErrors() {
				return nil
			}
			if data, wr := kbljson.Write(l); data == nil || wr.HasErrors() {
				return fmt.Errorf("an imported layout does not write as .kbl.json: %s", wr.Summary())
			}
			return nil
		})
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			// ParseSkipping fails only with a SyntaxError, and each entry it leaves out is one
			if _, skipped, err := kbdgen.ParseSkipping(b); err != nil {
				var se *kbdgen.SyntaxError
				if !errors.As(err, &se) || se.Subset {
					return fmt.Errorf("ParseSkipping: %v", err)
				}
			} else {
				for _, s := range skipped {
					if !s.Subset {
						return fmt.Errorf("skipped a non-subset error: %v", s)
					}
				}
			}
			var err error
			n, err = kbdgen.Parse(b)
			if err != nil {
				var se *kbdgen.SyntaxError
				if !errors.As(err, &se) {
					return fmt.Errorf("not a SyntaxError: %v", err)
				}
				n = nil
				return nil
			}
			if n.Kind != kbdgen.Map || len(n.Pairs) == 0 {
				n = nil
				return nil
			}
			w1 := kbdgen.Marshal(n)
			n2, err := kbdgen.Parse(w1)
			if err != nil {
				return fmt.Errorf("the written document does not read again: %v\n%s", err, w1)
			}
			if w2 := kbdgen.Marshal(n2); string(w1) != string(w2) {
				return fmt.Errorf("write, read, write is not stable:\n--- first\n%s\n--- second\n%s", w1, w2)
			}
			return nil
		})
		if n == nil {
			return
		}
		fuzzcheck.Check(t, fuzzcheck.Default, len(b), func() error {
			fs := fstest.MapFS{
				"project.yaml":    {Data: []byte("locales:\n  en:\n    name: x\n    description: x\nauthor: a\n")},
				"layouts/en.yaml": {Data: kbdgen.Marshal(n)},
			}
			bundle, err := kbdgen.Read(fs)
			if err != nil {
				return nil
			}
			l, r := kbdgenkbl.FromBundle(bundle, "en", "fuzz.kbdgen")
			if l == nil || r.HasErrors() {
				return nil
			}
			r.Merge(l.Check())
			if r.HasErrors() {
				return nil
			}
			if data, wr := kbljson.Write(l); data == nil || wr.HasErrors() {
				return fmt.Errorf("an imported layout does not write as .kbl.json: %s", wr.Summary())
			}
			out, _ := kbdgenkbl.ToBundle(l)
			files := fstest.MapFS{}
			for p, d := range out.Files() {
				files[p] = &fstest.MapFile{Data: d}
			}
			if _, err := kbdgen.Read(files); err != nil {
				return fmt.Errorf("the exported bundle does not read: %v", err)
			}
			return nil
		})
	})
}
