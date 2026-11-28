package kcm

import (
	"os"
	"path/filepath"
	"testing"
)

func corpus(t *testing.T) []string {
	files, err := filepath.Glob("../../testdata/third_party/aosp-kcm/*.kcm")
	if err != nil || len(files) < 50 {
		t.Fatalf("corpus: %v, %d files", err, len(files))
	}
	return files
}

// Every AOSP file reads, writes, and reads again to the same lookups in every meta state of interest.
func TestCorpusRoundTrip(t *testing.T) {
	for _, p := range corpus(t) {
		data, _ := os.ReadFile(p)
		f, r := Read(data, p)
		if f == nil {
			t.Errorf("%s: %s", p, r.Summary())
			continue
		}
		w := Write(f)
		g, r2 := Read(w, "again")
		if g == nil {
			t.Errorf("%s: written file does not read: %s\n%s", p, r2.Summary(), w)
			continue
		}
		if string(Write(g)) != string(w) {
			t.Errorf("%s: write is not stable", p)
		}
		for _, k := range f.Keys {
			k2 := g.KeyByCode(k.KeyCode)
			for m := int32(0); m < 64; m++ {
				ev := stateMeta(m)
				if k.Char(ev) != k2.Char(ev) {
					t.Errorf("%s: key %s state %#x differs", p, k.KeyCode, ev)
				}
			}
		}
	}
}

// stateMeta turns six bits (shift, caps, lctrl, rctrl, lalt, ralt) into an event meta state.
func stateMeta(bits int32) int32 {
	var m int32
	for i, b := range []int32{MetaShiftLeftOn, MetaCapsLockOn, MetaCtrlLeftOn, MetaCtrlRightOn, MetaAltLeftOn, MetaAltRightOn} {
		if bits&(1<<i) != 0 {
			m |= b
		}
	}
	return Normalize(m)
}

func TestLookup(t *testing.T) {
	src := "type OVERLAY\nkey A {\n    label: 'A'\n    base: 'a'\n    shift, capslock: 'A'\n    shift+capslock: 'a'\n    ralt: '\\u00e6'\n    lctrl: none fallback B\n}\n"
	f, r := Read([]byte(src), "t")
	if f == nil {
		t.Fatal(r.Summary())
	}
	k := f.Keys[0]
	cases := []struct {
		ev   int32
		want uint16
	}{
		{0, 'a'}, {MetaShiftLeftOn, 'A'}, {MetaCapsLockOn, 'A'}, {MetaShiftLeftOn | MetaCapsLockOn, 'a'},
		{MetaAltRightOn, 0xe6}, {MetaAltRightOn | MetaShiftLeftOn, 0xe6}, {MetaAltLeftOn, 0}, {MetaCtrlLeftOn, 0},
		{MetaCtrlRightOn, 0}, {MetaAltRightOn | MetaAltLeftOn, 0},
	}
	for _, c := range cases {
		if got := k.Char(c.ev); got != c.want {
			t.Errorf("meta %#x: %#x, want %#x", c.ev, got, c.want)
		}
	}
	if b, ok := k.Lookup(MetaCtrlLeftOn); !ok || b.Fallback != "B" {
		t.Errorf("lctrl fallback: %+v %v", b, ok)
	}
}

func TestRefused(t *testing.T) {
	bad := map[string]string{
		"utf8":       "type OVERLAY\nkey A {\n    base: 'ð'\n}\n",
		"nul":        "type OVERLAY\nkey A {\n    base: '\\u0000'\n}\n",
		"no type":    "key A {\n    base: 'a'\n}\n",
		"label":      "type OVERLAY\nkey FOO {\n}\n",
		"dup key":    "type OVERLAY\nkey A {\n}\nkey A {\n}\n",
		"dup meta":   "type OVERLAY\nkey A {\n    shift+ralt: 'a'\n    ralt+shift: 'b'\n}\n",
		"dup map":    "type OVERLAY\nmap key 16 A\nmap key 16 B\n",
		"unclosed":   "type OVERLAY\nkey A {\n    base: 'a'\n",
		"trailing":   "type OVERLAY\nkey A {\n    base: 'a'x\n}\n",
		"two chars":  "type OVERLAY\nkey A {\n    base: 'a' 'b'\n}\n",
		"replace+ch": "type OVERLAY\nkey A {\n    base: 'a' replace B\n}\n",
		"modifier":   "type OVERLAY\nkey A {\n    hyper: 'a'\n}\n",
		"octal":      "type OVERLAY\nmap key 08 A\n",
		"go 0o":      "type OVERLAY\nmap key 0o17 A\n",
	}
	for name, src := range bad {
		if f, r := Read([]byte(src), name); f != nil || !r.HasErrors() {
			t.Errorf("%s: read", name)
		}
	}
	good := "type OVERLAY # c\nmap key 0x56 PLUS\nmap key usage 0x0c0067 A\nkey A { # c\n    label, number: 'a' # c\n    base: fallback B\n}\n"
	if f, r := Read([]byte(good), "good"); f == nil {
		t.Errorf("good: %s", r.Summary())
	} else if f.Maps[0].Code != 0x56 {
		t.Errorf("hex map code %d", f.Maps[0].Code)
	}
}

func TestDeadChar(t *testing.T) {
	cases := [][3]uint16{{0x0301, 'a', 0xe1}, {0x0301, ' ', 0xb4}, {0x0301, 0xb4, 0xb4}, {0x0302, 'e', 0xea},
		{0x0335, 'o', 0xf8}, {0x0301, 'q', 0}, {0x0308, 'u', 0xfc}, {0x031B, 'a', 0xe1}}
	for _, c := range cases {
		if got := DeadChar(c[0], c[1]); got != c[2] {
			t.Errorf("DeadChar(%#x, %#x) = %#x, want %#x", c[0], c[1], got, c[2])
		}
	}
	if n := len(Compositions(0x0301)); n < 30 {
		t.Errorf("acute composes %d characters", n)
	}
}

// The one-pass enumeration finds what trying every BMP character finds.
func TestCompositionsComplete(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, cm := range []uint16{0x0301, 0x0323, 0x0302, 0x0335} {
		got := map[uint16]uint16{}
		for _, p := range Compositions(cm) {
			got[p[0]] = p[1]
		}
		for c := 0x21; c < 0xFFFF; c++ {
			if c >= 0xD800 && c < 0xE000 || uint16(c) == AccentOf(cm) {
				continue
			}
			if r := DeadChar(cm, uint16(c)); r != 0 && got[uint16(c)] != r {
				t.Errorf("U+%04X + U+%04X = U+%04X missing", c, cm, r)
			}
		}
	}
}
