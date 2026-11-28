package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/kmnkbl"
	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/model"
)

var kmnStates = []model.State{{}, {Shift: true}, {Caps: true}, {Shift: true, Caps: true}, {AltR: true},
	{AltR: true, Shift: true}, {CtrlL: true, AltL: true}}

// TestKeymanCorpus: every pinned keymanapp/keyboards source imports without error, writes as .kmn and touch
// layout, and reads back typing the same on every key of the table in the common states, with the same dead keys
// and touch sets.
func TestKeymanCorpus(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/third_party/keymanapp-keyboards/*/*.kmn")
	if len(files) < 20 {
		t.Fatalf("%d corpus sources, want at least 20", len(files))
	}
	for _, p := range files {
		b, _ := os.ReadFile(p)
		l, r := readKMNWith(b, filepath.Base(p), filepath.Dir(p), kmnkbl.ImportOptions{ID: "und"})
		if l == nil || r.HasErrors() {
			t.Errorf("%s: %s", p, r.Summary())
			continue
		}
		f, touch, wr := kmnkbl.ToKMN(l, kmnkbl.Options{ID: "rt"})
		if wr.HasErrors() {
			t.Errorf("%s: export: %s", p, wr.Summary())
			continue
		}
		f2, r2 := kmn.Read(kmn.Write(f), "rt.kmn")
		if f2 == nil {
			t.Errorf("%s: the written source does not read: %s", p, r2.Summary())
			continue
		}
		o := kmnkbl.ImportOptions{ID: "und"}
		if touch != nil {
			o.Touch, _ = keymantouch.Read(keymantouch.Write(touch), "rt.keyman-touch-layout")
		}
		l2, r3 := kmnkbl.FromKMN(f2, "rt.kmn", o)
		if l2 == nil {
			t.Errorf("%s: the written source does not import: %s", p, r3.Summary())
			continue
		}
		diffs := 0
		for pos := range scanPositions() {
			for _, s := range kmnStates {
				a, b := l.Effective(l.Resolve(pos, s)), l2.Effective(l2.Resolve(pos, s))
				if string(u16(a.Units)) != string(u16(b.Units)) || a.DeadKey != b.DeadKey {
					if diffs < 3 {
						t.Errorf("%s: %s %+v types %q/%s, after the round trip %q/%s", p, pos, s, u16(a.Units), a.DeadKey, u16(b.Units), b.DeadKey)
					}
					diffs++
				}
			}
		}
		if len(l.DeadKeys) != len(l2.DeadKeys) || len(l.Touch) != len(l2.Touch) {
			t.Errorf("%s: %d dead keys and %d touch sets, after the round trip %d and %d", p, len(l.DeadKeys), len(l.Touch), len(l2.DeadKeys), len(l2.Touch))
		}
	}
}

func u16(u []uint16) []rune {
	var r []rune
	for _, c := range u {
		r = append(r, rune(c))
	}
	return r
}

func scanPositions() map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields("Backquote Digit1 Digit2 Digit3 Digit4 Digit5 Digit6 Digit7 Digit8 Digit9 Digit0 Minus Equal " +
		"KeyQ KeyW KeyE KeyR KeyT KeyY KeyU KeyI KeyO KeyP BracketLeft BracketRight Backslash KeyA KeyS KeyD KeyF KeyG KeyH " +
		"KeyJ KeyK KeyL Semicolon Quote IntlBackslash KeyZ KeyX KeyC KeyV KeyB KeyN KeyM Comma Period Slash Space") {
		m[p] = true
	}
	return m
}

// TestConvertKPS: a package source with three keyboards converts to three .kbl.json files and three reports.
func TestConvertKPS(t *testing.T) {
	dir := t.TempDir()
	c := "../../testdata/third_party/keymanapp-keyboards/"
	var out, errb bytes.Buffer
	code := Run([]string{"convert", "-q", "-include", c + "aramaic_hebrew:" + c + "syriac_arabic:" + c + "syriac_phonetic",
		"-report", filepath.Join(dir, "reports"), c + "syriac_aramaic/syriac_aramaic.kps", filepath.Join(dir, "out")}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, id := range []string{"aramaic_hebrew", "syriac_arabic", "syriac_phonetic"} {
		b, err := os.ReadFile(filepath.Join(dir, "out", id+".kbl.json"))
		if err != nil || !bytes.Contains(b, []byte(`"id": "syr"`)) {
			t.Errorf("%s: %v %.200s", id, err, b)
		}
		if _, err := os.Stat(filepath.Join(dir, "reports", id+".report.json")); err != nil {
			t.Errorf("no report: %v", err)
		}
	}
	out.Reset()
	if code := Run([]string{"convert", "-q", "-layout", "syriac_arabic", "-include", c + "syriac_arabic",
		c + "syriac_aramaic/syriac_aramaic.kps", filepath.Join(dir, "one.kbl.json")}, &out, &errb); code != ExitOK {
		t.Errorf("-layout: exit %d: %s", code, errb.String())
	}
	if code := Run([]string{"convert", "-q", c + "syriac_aramaic/syriac_aramaic.kps", filepath.Join(dir, "none")}, &out, &errb); code != ExitError {
		t.Errorf("missing sources: exit %d, want %d", code, ExitError)
	}
}

// TestConvertKMN: .kbl.json -> .kmn writes the touch layout beside it; .kmn -> .kbl.json reads it back.
func TestConvertKMN(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	if code := Run([]string{"convert", "-q", "../../tools/keyman-check/cases/kmnb-touch/layout.kbl.json", filepath.Join(dir, "x.kmn")}, &out, &errb); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "x.keyman-touch-layout")); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"convert", "-q", filepath.Join(dir, "x.kmn"), filepath.Join(dir, "back.kbl.json")}, &out, &errb); code != ExitOK {
		t.Fatalf("back: exit %d: %s", code, errb.String())
	}
	b, _ := os.ReadFile(filepath.Join(dir, "back.kbl.json"))
	if !bytes.Contains(b, []byte(`"T_ka"`)) || !bytes.Contains(b, []byte(`"returnLayerId": "base"`)) {
		t.Errorf("the import lost the touch layout:\n%.400s", b)
	}
	if code := Run([]string{"convert", "-q", filepath.Join(dir, "x.keyman-touch-layout"), filepath.Join(dir, "t.kbl.json")}, &out, &errb); code != ExitOK {
		t.Errorf("touch layout alone: exit %d: %s", code, errb.String())
	}
}
