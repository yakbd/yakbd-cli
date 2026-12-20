package compose

import (
	"bufio"
	"os"
	"path/filepath"
	"testing"
)

// TestTable: the table's size and the indexes of the spec example's compose lines (kbl-spec targets/keyd.md §6.2).
func TestTable(t *testing.T) {
	if Count != 34493 {
		t.Errorf("Count %d, want 34493 (the lines of keyd v2.6.0's data/keyd.compose)", Count)
	}
	for _, c := range []struct {
		r    rune
		line string
	}{{'«', `<Cancel> <0> <1> <7> : "«"`}, {'é', `<Cancel> <0> <2> <x> : "é"`}, {'Ǿ', `<Cancel> <0> <a> <m> : "Ǿ"`}, {'€', `<Cancel> <5> <p> <a> : "€"`}} {
		n, ok := Index(c.r)
		if !ok || Line(n, c.r) != c.line {
			t.Errorf("%c: %d %v %q, want %q", c.r, n, ok, Line(n, c.r), c.line)
		}
	}
	for _, r := range []rune{'a', 0x7F, 0x80, 0xD800, 0x4E01, 0xAC01, 0xE001, 0x10FFFF} {
		if n, ok := Index(r); ok {
			t.Errorf("U+%04X: index %d, want not found", r, n)
		}
	}
	for _, r := range []rune{0x4E00, 0xAC00, 0xE000, 0x81, 0x79C1} {
		if _, ok := Index(r); !ok {
			t.Errorf("U+%04X: not found", r)
		}
	}
	if got := string(Lines([]rune("€«é«"))); got != "<Cancel> <0> <1> <7> : \"«\"\n<Cancel> <0> <2> <x> : \"é\"\n<Cancel> <5> <p> <a> : \"€\"\n" {
		t.Errorf("Lines: %q", got)
	}
}

// TestKeydComposeFile compares every line with keyd's own data/keyd.compose when KEYD_DIR names a keyd v2.6.0
// checkout (the file is not part of this repository).
func TestKeydComposeFile(t *testing.T) {
	dir := os.Getenv("KEYD_DIR")
	if dir == "" {
		t.Skip("KEYD_DIR not set")
	}
	f, err := os.Open(filepath.Join(dir, "data", "keyd.compose"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want := map[int]string{}
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		want[n] = sc.Text()
		n++
	}
	if n != Count {
		t.Fatalf("%d lines, table %d", n, Count)
	}
	for _, rg := range runs {
		for c := rg.first; c <= rg.last; c++ {
			i, ok := Index(rune(c))
			if c == 0x80 {
				continue
			}
			if !ok || Line(i, rune(c)) != want[i] {
				t.Fatalf("U+%04X: %q, keyd %q", c, Line(i, rune(c)), want[i])
			}
		}
	}
}
