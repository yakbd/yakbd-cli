package kcmkbl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/android/build"
	"github.com/yakbd/yakbd-cli/target/android/keycode"
)

// Every AOSP layout imports, goes through .kbl.json, builds again, and the built map types what the original types
// in every build state (both-sided states aside), with the same map lines.
func TestCorpusRoundTrip(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/third_party/aosp-kcm/keyboard_layout_*.kcm")
	if len(files) < 48 {
		t.Fatalf("%d corpus files", len(files))
	}
	for _, p := range files {
		data, _ := os.ReadFile(p)
		f, r := kcm.Read(data, p)
		if f == nil {
			t.Fatalf("%s: %s", p, r.Summary())
		}
		l, ir := FromKCM(f, filepath.Base(p))
		if ir.HasErrors() {
			t.Errorf("%s: import: %s", p, ir.Summary())
			continue
		}
		if cr := l.Check(); cr.HasErrors() {
			t.Errorf("%s: check: %s", p, cr.Summary())
			continue
		}
		js, jr := kbljson.Write(l)
		if js == nil || jr.HasErrors() {
			t.Errorf("%s: kbl.json: %s", p, jr.Summary())
			continue
		}
		l2, rr := kbljson.Read(js, "x.kbl.json")
		if l2 == nil || rr.HasErrors() {
			t.Errorf("%s: kbl.json read: %s", p, rr.Summary())
			continue
		}
		res, br := build.Build(l2, build.Options{})
		if res == nil {
			t.Errorf("%s: build: %s", p, br.Summary())
			continue
		}
		for _, e := range br.Entries {
			if e.Class.String() == "loss" && !strings.HasPrefix(e.Code, "general.") {
				t.Errorf("%s: build loss %s: %s", p, e.Code, e.Message)
			}
		}
		for _, k := range f.Keys {
			k2 := res.KCM.KeyByCode(k.KeyCode)
			for s := 0; s < build.States; s++ {
				if both(s) {
					continue
				}
				want := k.Char(build.Meta(s))
				var got uint16
				if k2 != nil {
					got = k2.Char(build.Meta(s))
				}
				if want != got {
					t.Errorf("%s: key %s %s: %#x, built %#x", filepath.Base(p), k.KeyCode, build.StateName(s), want, got)
				}
			}
		}
		// what each scan code gives: the map lines over the generic key layout (a line equal to it is a no-op)
		eff := func(ms []kcm.Map) map[int]string {
			m := map[int]string{}
			for _, x := range append(append([]kcm.Map(nil), f.Maps...), res.KCM.Maps...) {
				m[x.Code] = strings.TrimPrefix(keycode.GenericKeyCode(x.Code), "KEYCODE_")
			}
			for _, x := range ms {
				if !x.Usage {
					m[x.Code] = x.KeyCode
				}
			}
			return m
		}
		if a, b := eff(f.Maps), eff(res.KCM.Maps); fmt.Sprint(a) != fmt.Sprint(b) {
			t.Errorf("%s: scan codes give %v, built %v", p, a, b)
		}
		_ = model.FormatVersion
	}
}
