package remap

import (
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// TestHostTable reads the host table of the spec's minimal QWERTY: each character the press with the fewest
// modifiers, the main block before the numeric keypad.
func TestHostTable(t *testing.T) {
	b, err := os.ReadFile("../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, "minimal-qwerty")
	if l == nil {
		t.Fatal(r.Summary())
	}
	h := HostTable(l)
	if h.Name != l.Metadata.Name {
		t.Errorf("name %q", h.Name)
	}
	for c, want := range map[string]string{"a": "KeyA", "A": "KeyA shift", "1": "Digit1", "!": "Digit1 shift", " ": "Space"} {
		st := h.Characters[c]
		got := ""
		if st != nil {
			got = st.Position
			for _, m := range st.Modifiers {
				got += " " + m
			}
		}
		if got != want {
			t.Errorf("%q: %q, want %q", c, got, want)
		}
	}
}
