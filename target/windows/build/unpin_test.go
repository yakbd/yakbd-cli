package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/target/windows"
)

// numpadTiny is tiny with a number-pad key (numLock by Table A) bound in the base and Shift layers.
func numpadTiny(base, shift string) string {
	src := strings.Replace(tiny, `"Backquote":{"scanCode":"29"}`, `"Backquote":{"scanCode":"29"},"NumpadDecimal":{"scanCode":"53","numLock":true}`, 1)
	src = strings.Replace(src, `"KeyQ":"q",`, `"KeyQ":"q","NumpadDecimal":"`+base+`",`, 1)
	return strings.Replace(src, `"KeyQ":"Q",`, `"KeyQ":"Q","NumpadDecimal":"`+shift+`",`, 1)
}

// TestNumpadShiftDuplicate: a Shift output of a number-pad key that repeats its output without Shift (as Windows'
// own layouts hold it) is not windows.numpadShiftUnreachable; a different one is, once per key (D297).
func TestNumpadShiftDuplicate(t *testing.T) {
	for _, c := range []struct {
		shift string
		n     int
	}{{",", 0}, {".", 1}} {
		l, r := kbljson.Read([]byte(numpadTiny(",", c.shift)), "t")
		if l == nil {
			t.Fatal(r.Summary())
		}
		_, r = Lower(l, Options{})
		n := 0
		for _, e := range r.Entries {
			if e.Code == "windows.numpadShiftUnreachable" {
				n++
			}
		}
		if n != c.n {
			t.Errorf("Shift %q: %d entries, want %d\n%s", c.shift, n, c.n, r.Summary())
		}
	}
}

// TestUnpin: the pins Pin writes are what the rules give, so Unpin removes all of them and the file builds the same
// DLL; a pin the rules do not reproduce (a column order of Windows' own files) stays (D296).
func TestUnpin(t *testing.T) {
	l, r := kbljson.Read([]byte(tiny), "tiny")
	if l == nil {
		t.Fatal(r.Summary())
	}
	pinned, _ := Pin(l, Options{})
	ref, _ := Lower(pinned, Options{})
	out, removed := Unpin(pinned, Options{})
	w := out.Targets.Windows
	if w.Modifiers != nil || w.Tables != nil || w.Keys != nil || w.LocaleFlags != nil || w.KbdVersion != nil || len(removed) == 0 {
		t.Errorf("left pins: %+v\nremoved %v", w, removed)
	}
	got, _ := Lower(out, Options{})
	if d := windows.Differences(&ref.DLL.Tables, &got.DLL.Tables); len(d) > 0 {
		t.Errorf("tables differ: %v", d)
	}

	// AltGr before Shift: ModNumber [0, 2, -, -, -, -, 1]; the rule numbers columns by state.
	two, one := 2, 1
	pinned.Targets.Windows.Modifiers.ModNumber[1], pinned.Targets.Windows.Modifiers.ModNumber[6] = &two, &one
	pinned.Targets.Windows.Tables = nil
	ref, rr := Lower(pinned, Options{})
	if ref == nil {
		t.Fatal(rr.Summary())
	}
	out, removed = Unpin(pinned, Options{})
	w = out.Targets.Windows
	if w.Modifiers == nil || w.Modifiers.ModNumber == nil || w.Keys != nil {
		t.Errorf("column order: modifiers %+v keys %v\nremoved %v", w.Modifiers, w.Keys, removed)
	}
	got, _ = Lower(out, Options{})
	if d := windows.Differences(&ref.DLL.Tables, &got.DLL.Tables); len(d) > 0 {
		t.Errorf("column order: tables differ: %v", d)
	}

	// A file that does not build is returned as it is.
	bad := *pinned
	bad.Targets = nil
	if o, rm := Unpin(&bad, Options{}); o != &bad || rm != nil {
		t.Error("no target: changed")
	}
}
