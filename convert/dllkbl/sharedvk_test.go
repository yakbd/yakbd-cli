package dllkbl

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/knownvalues"
	"github.com/yakbd/yakbd-cli/loss"
	macbuild "github.com/yakbd/yakbd-cli/target/macos/build"
	"github.com/yakbd/yakbd-cli/target/windows"
	xkbbuild "github.com/yakbd/yakbd-cli/target/xkb/build"
)

// TestSharedVKUnnamed: a scan code without a position name that gives the VK of a named position (kbdda.dll: 7C
// gives TAB; here 5A gives the VK of a letter key) gets no bindings of its own, an info entry says so, the rebuilt tables are the same, and the macOS and
// XKB builds have no error at that position.
func TestSharedVKUnnamed(t *testing.T) {
	for _, a := range windows.Arches {
		tb := randomTables(42)
		ti, k := rowAt(tb, plain)
		v := tb.CharTables[ti].Rows[k].VK
		for i, sv := range tb.ScanToVK {
			if byte(sv) == v && i != 0x5A {
				tb.ScanToVK[0x5A] = sv // sc5A has no name; scan code i is named and has a row
				break
			}
		}
		dll := encodeForeign(tb, shape{arch: a, seed: 9})
		if diffs, r, _ := roundTrip(t, dll, "shared.dll"); len(diffs) > 0 || !codes(r)["dll.sharedVK"] {
			t.Fatalf("%v: diffs %v\n%s", a, diffs, r.Summary())
		}
		l, _ := FromDLL(dll, "shared.dll", Options{LangID: "0409"})
		for _, layer := range l.Hardware.Layers {
			if _, ok := layer.Bindings["sc5A"]; ok {
				t.Errorf("%v: sc5A has a binding", a)
			}
		}
		_, mr := macbuild.Build(l, macbuild.Options{})
		_, xr := xkbbuild.Build(l, xkbbuild.Options{})
		for _, e := range append(mr.Entries, xr.Entries...) {
			if e.Severity == loss.Error && strings.Contains(e.Where.Path, "sc5A") {
				t.Errorf("%v: %s", a, e)
			}
		}
	}
}

// TestMetadataIDFromLangID: metadata.id is the tag of a known LANGID; without one it stays und and the report says
// what it names.
func TestMetadataIDFromLangID(t *testing.T) {
	dll := encodeForeign(randomTables(7), shape{arch: windows.AMD64, seed: 1})
	for _, c := range []struct{ langID, id, msg string }{
		{"0438", "fo-FO", "metadata.id fo-FO is the language of LANGID 0438"},
		{"0C00", "und", `metadata.id to the layout's language tag (it stays "und")`},
		{"", "und", "it names the built files"},
	} {
		l, r := FromDLL(dll, "x.dll", Options{LangID: c.langID})
		if l.Metadata.ID != c.id || !strings.Contains(r.Summary(), c.msg) {
			t.Errorf("langId %q: id %q\n%s", c.langID, l.Metadata.ID, r.Summary())
		}
	}
	reg := func() ([]KeyboardLayout, error) {
		return []KeyboardLayout{{KLID: "00000406", LayoutFile: "x.dll", LayoutText: "Danish"}}, nil
	}
	if l, _ := FromDLL(dll, "x.dll", Options{Registry: reg}); l.Metadata.ID != "da-DK" {
		t.Errorf("registry 0406: id %q", l.Metadata.ID)
	}
}

// TestEveryLangIDTagIsAnID: every known LANGID with a tag gives an import that writes and reads back as a valid
// .kbl.json (the tag fits metadata.id).
func TestEveryLangIDTagIsAnID(t *testing.T) {
	dll := encodeForeign(randomTables(7), shape{arch: windows.AMD64, seed: 1})
	n := 0
	for _, v := range knownvalues.Get("windowsLangId").Values {
		if v.Tag == "" {
			continue
		}
		l, r := FromDLL(dll, "x.dll", Options{LangID: v.Value})
		if l == nil || l.Metadata.ID != v.Tag {
			t.Fatalf("%s: %v", v.Value, r.Summary())
		}
		data, wr := kbljson.Write(l)
		if data == nil || wr.HasErrors() {
			t.Fatalf("%s (%s): %s", v.Value, v.Tag, wr.Summary())
		}
		if l2, rr := kbljson.Read(data, "x.kbl.json"); l2 == nil || rr.HasErrors() {
			t.Fatalf("%s (%s): %s", v.Value, v.Tag, rr.Summary())
		}
		n++
	}
	if n < 200 {
		t.Errorf("only %d LANGIDs with a tag", n)
	}
}
