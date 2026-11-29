package semver

import (
	"sort"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	order := []string{"0.1.0-preview.2", "0.1.0-preview.3", "0.1.0-preview.10", "0.1.0-rc.1", "0.1.0", "0.1.1", "0.2.0", "0.10.0", "1.0.0"}
	for i := range order {
		for j := range order {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(order[i], order[j]); got != want {
				t.Errorf("%s vs %s: %d, want %d", order[i], order[j], got, want)
			}
		}
	}
	vs := append([]string(nil), order...)
	sort.Slice(vs, func(i, j int) bool { return Compare(vs[i], vs[j]) < 0 })
	if strings.Join(vs, " ") != strings.Join(order, " ") {
		t.Error(vs)
	}
}

func TestForms(t *testing.T) {
	for v, want := range map[string][3]bool{ // Valid, IsRelease, IsRehearsal
		"0.4.0": {true, true, false}, "10.20.30": {true, true, false}, "0.4.0-rehearsal.1": {true, false, true},
		"0.4.0-preview.2": {true, false, false}, "0.4.0-dev": {true, false, false}, "0.4.0-rehearsal.01": {true, false, false},
		"v0.4.0": {false, false, false}, "0.4": {false, false, false}, "01.4.0": {false, false, false}, "0.4.0+b": {false, false, false},
		"0.4.0-": {false, false, false}, "": {false, false, false},
	} {
		if got := [3]bool{Valid(v), IsRelease(v), IsRehearsal(v)}; got != want {
			t.Errorf("%q: %v, want %v", v, got, want)
		}
	}
}
