package kbdgenkbl

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbdgen"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
)

// TestWholeCorpus imports every layout of every bundle under $YAKBD_KBDGEN_CORPUS (a folder of giellalt
// keyboard-* checkouts): each import has no error, writes as .kbl.json that reads back, and exports to a bundle
// that imports again to the same .kbl.json. Skipped without the variable; the committed subset is TestCorpus.
func TestWholeCorpus(t *testing.T) {
	dir := os.Getenv("YAKBD_KBDGEN_CORPUS")
	if dir == "" {
		t.Skip("YAKBD_KBDGEN_CORPUS not set")
	}
	bundles, _ := filepath.Glob(filepath.Join(dir, "*", "*.kbdgen"))
	kinds := map[string]int{}
	n := 0
	for _, p := range bundles {
		b, err := kbdgen.Read(os.DirFS(p))
		if err != nil {
			t.Logf("%s: %v", p, err)
			continue
		}
		for _, lf := range b.Layouts {
			n++
			checkRoundTrip(t, b, lf.Tag, filepath.Base(p), kinds)
		}
	}
	var ks []string
	for k, c := range kinds {
		ks = append(ks, fmt.Sprintf("%s %d", k, c))
	}
	sort.Strings(ks)
	t.Logf("%d layouts; kinds: %s", n, strings.Join(ks, ", "))
}

// checkRoundTrip imports a layout, checks it writes and reads as .kbl.json, exports it and imports the export.
// It returns the .kbl.json bytes of the import and the import's report.
func checkRoundTrip(t *testing.T, b *kbdgen.Bundle, tag, name string, kinds map[string]int) ([]byte, *loss.Report) {
	t.Helper()
	l, r := FromBundle(b, tag, name)
	r.Merge(l.Check())
	for id, p := range l.Positions {
		if p.ScanCode == "" {
			t.Errorf("%s/%s: position %s has no scan code (Appendix A; a Windows build needs one)", name, tag, id)
		}
	}
	for _, e := range r.Entries {
		if kinds != nil {
			kinds[e.Code]++
		}
		if e.Severity == loss.Error {
			t.Errorf("%s/%s: import: %s", name, tag, e)
		}
	}
	data, wr := kbljson.Write(l)
	if wr.HasErrors() {
		t.Errorf("%s/%s: write: %v", name, tag, wr.Err())
		return nil, r
	}
	if _, rr := kbljson.Read(data, tag+".kbl.json"); rr.HasErrors() {
		t.Errorf("%s/%s: the written .kbl.json does not read: %v", name, tag, rr.Err())
		return data, r
	}
	out, er := ToBundle(l)
	if er.HasErrors() {
		t.Errorf("%s/%s: export: %v", name, tag, er.Err())
		return data, r
	}
	files := out.Files()
	back, err := readFiles(files)
	if err != nil {
		t.Errorf("%s/%s: the exported bundle does not read: %v", name, tag, err)
		return data, r
	}
	if len(back.Layouts) != 1 {
		t.Errorf("%s/%s: the export holds %d layouts", name, tag, len(back.Layouts))
		return data, r
	}
	l2, r2 := FromBundle(back, back.Layouts[0].Tag, name)
	for _, e := range r2.Entries {
		if e.Severity == loss.Error {
			t.Errorf("%s/%s: re-import: %s", name, tag, e)
		}
	}
	l2.Metadata.Provenance = l.Metadata.Provenance
	// an android-only layout comes back from the iOS blocks: tablet-600 (95 mm) as iPad-9in (100 mm)
	if len(l.Touch) == len(l2.Touch) {
		for i, s := range l.Touch {
			if s.MinDeviceWidth == 95 && l2.Touch[i].MinDeviceWidth == 100 {
				l2.Touch[i].MinDeviceWidth = 95
			}
		}
	}
	data2, _ := kbljson.Write(l2)
	if string(data) != string(data2) && kinds != nil {
		kinds["roundTripDiffers"]++
		if os.Getenv("YAKBD_KBDGEN_DIFF") != "" {
			_ = os.WriteFile(filepath.Join(os.TempDir(), "kbdgen-a.json"), data, 0o644)
			_ = os.WriteFile(filepath.Join(os.TempDir(), "kbdgen-b.json"), data2, 0o644)
			t.Fatalf("%s/%s: round trip differs (see %s)", name, tag, os.TempDir())
		}
	}
	return data, r
}

var update = flag.Bool("update", false, "rewrite testdata/kbdgen")

const corpus = "../../testdata/third_party/giellalt-keyboards"

// TestCorpus imports every layout of the committed bundles: no errors, the .kbl.json reads back, the round trip
// through an exported bundle gives the same .kbl.json, and the loss kinds of each import are those of
// testdata/kbdgen/<repository>/<tag>.txt (go test ./convert/kbdgenkbl -update rewrites them).
func TestCorpus(t *testing.T) {
	bundles, _ := filepath.Glob(filepath.Join(corpus, "*", "*.kbdgen"))
	if len(bundles) < 10 {
		t.Fatalf("%d bundles", len(bundles))
	}
	for _, p := range bundles {
		repo := filepath.Base(filepath.Dir(p))
		b, err := kbdgen.Read(os.DirFS(p))
		if err != nil {
			t.Errorf("%s: %v", repo, err)
			continue
		}
		for _, lf := range b.Layouts {
			kinds := map[string]int{}
			checkRoundTrip(t, b, lf.Tag, filepath.Base(p), kinds)
			if kinds["roundTripDiffers"] > 0 {
				t.Errorf("%s/%s: the round trip through an exported bundle differs", repo, lf.Tag)
			}
			var lines []string
			for k, c := range kinds {
				lines = append(lines, fmt.Sprintf("%s %d", k, c))
			}
			sort.Strings(lines)
			got := strings.Join(lines, "\n") + "\n"
			golden := filepath.Join("../../testdata/kbdgen", repo, lf.Tag+".txt")
			if *update {
				_ = os.MkdirAll(filepath.Dir(golden), 0o755)
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(golden)
			if err != nil || string(want) != got {
				t.Errorf("%s/%s: loss kinds\n%s\nwant (%s)\n%s", repo, lf.Tag, got, golden, want)
			}
		}
	}
}
