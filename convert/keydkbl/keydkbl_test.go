package keydkbl

import (
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
)

func readKBL(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	conf, _, wr := ToKeyd(l, nil)
	if conf == nil {
		t.Fatal(wr.Summary())
	}
	return conf
}

// roundTrip imports conf, checks that the layout is a valid 0.13 file, and exports it again.
func roundTrip(t *testing.T, conf []byte) ([]byte, *loss.Report) {
	t.Helper()
	l, r := FromKeyd(conf, "in.conf")
	if l == nil {
		t.Fatal(r.Summary())
	}
	data, wr := kbljson.Write(l)
	if data == nil {
		t.Fatalf("%s\n%s", wr.Summary(), r.Summary())
	}
	back, rr := kbljson.Read(data, "imported")
	if back == nil {
		t.Fatalf("%s\n%s", rr.Summary(), data)
	}
	out, _, er := ToKeyd(back, nil)
	if out == nil {
		t.Fatal(er.Summary())
	}
	return out, r
}

// fromLine2 drops the first line, the comment with metadata.name, which an import sets to the layout name.
func fromLine2(b []byte) string {
	_, rest, _ := strings.Cut(string(b), "\n")
	return rest
}

// TestRoundTripSpecExample: export -> import -> export gives a .conf with every line of the first (the comment
// line apart), plus the US keys keyd types where the layout section leaves them out; a second round trip gives
// the same bytes.
func TestRoundTripSpecExample(t *testing.T) {
	conf := readKBL(t, "../../testdata/kbl-spec/examples/keyd-latin-deadkey.kbl.json")
	back, r := roundTrip(t, conf)
	// the import binds the US keys the layout section leaves out (coverage/keyd.md §3), which type the same
	if missing := notIn(conf, back); len(missing) > 0 {
		t.Errorf("lines of the first export missing from the second: %q\n%s", missing, back)
	}
	again, _ := roundTrip(t, back)
	if string(again) != string(back) {
		t.Errorf("second round trip differs:\n%s\nwant:\n%s", again, back)
	}
	for _, e := range r.Entries {
		if e.Code != "keyd.syntaxDetailsIgnored" {
			t.Errorf("import reported %s", e)
		}
	}
}

// notIn lists the lines of a (from its second line) that b lacks in the same section.
func notIn(a, b []byte) []string {
	have := map[string]bool{}
	sec := ""
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "[") {
			sec = l
		}
		have[sec+"\x00"+l] = true
	}
	var out []string
	sec = ""
	for _, l := range strings.Split(fromLine2(a), "\n") {
		if strings.HasPrefix(l, "[") {
			sec = l
		}
		if !have[sec+"\x00"+l] {
			out = append(out, sec+" "+l)
		}
	}
	return out
}

// TestRoundTripOwnLayouts: layouts that bind every character key of the US layout come back from export -> import
// -> export as the same .conf, from its second line.
func TestRoundTripOwnLayouts(t *testing.T) {
	for _, f := range []string{"keyd-latin-full", "keyd-ascii-dvorak", "keyd-cyrillic"} {
		t.Run(f, func(t *testing.T) {
			conf := readKBL(t, "../../testdata/keyd/"+f+".kbl.json")
			back, r := roundTrip(t, conf)
			if fromLine2(back) != fromLine2(conf) {
				t.Errorf("round trip differs:\n%s\nwant:\n%s\n%s", back, conf, r.Summary())
			}
		})
	}
}

// TestSnippet: a small snippet of our own in the shape of keyd's layouts, with what keyd types where a section
// leaves a key out (coverage/keyd.md §3) and the parts an import drops, reported by kind.
func TestSnippet(t *testing.T) {
	src := "# own test snippet\r\n[ids]\r\n*\r\nm:046d:c52b\r\n\r\n[main]\r\ncapslock = overload(control, esc)\r\n\r\ninclude layouts/de\r\n" +
		"[xx:layout]\nshift = layer(xx_shift)\naltgr = layer(xx_altgr)\ny = z\nz = y\n' = ä\nleft = right\nq = C-a\n\n" +
		"[xx_shift:S]\nw = \n' = Ä\n\n[xx_altgr:G]\ne = €\nw = %\n2 = @\nq = \n[ = [\n\n[xx_altgr+xx_shift]\ne = ¢\n"
	l, r := FromKeyd([]byte(src), "xx")
	if l == nil {
		t.Fatal(r.Summary())
	}
	got := strings.Join(r.Codes(), " ")
	for _, k := range []string{"keyd.memberDropped", "keyd.sectionDropped", "keyd.includeDropped", "keyd.entryDropped", "keyd.syntaxDetailsIgnored"} {
		if !strings.Contains(got, k) {
			t.Errorf("report lacks %s: %s", k, got)
		}
	}
	b := func(layer, p string) string {
		for _, hl := range l.Hardware.Layers {
			if hl.ID == layer {
				if x := hl.Bindings[p]; x != nil {
					if x.Kind == 0 {
						return x.Text
					}
					return "?"
				}
			}
		}
		return "unbound"
	}
	for _, c := range []struct{ layer, p, want string }{
		{"base", "KeyY", "z"}, {"base", "KeyA", "a"}, {"base", "Quote", "ä"}, {"shift", "KeyY", "Z"}, {"shift", "Digit2", "@"},
		{"shift", "Quote", "Ä"}, {"altgr", "KeyE", "€"}, {"altgr", "KeyA", "unbound"}, {"altgrShift", "KeyE", "¢"},
		{"altgrShift", "Digit2", "@"}, {"altgrShift", "KeyW", "%"}, {"base", "KeyQ", "q"}, {"shift", "KeyW", "W"},
		// keyd sends the AltGr value [ with Shift still held: { (coverage/keyd.md §3)
		{"altgr", "BracketLeft", "["}, {"altgrShift", "BracketLeft", "{"},
	} {
		if g := b(c.layer, c.p); g != c.want {
			t.Errorf("%s %s = %q, want %q", c.layer, c.p, g, c.want)
		}
	}
	if k := l.Targets.Keyd; k.Name != "xx" || strings.Join(k.IDs, ",") != "*" || k.CapsLock != "host" || l.Kbl != "0.13" || len(l.Added()) != 1 {
		t.Errorf("targets.keyd %+v kbl %s added %v", k, l.Kbl, l.Added())
	}
	// no Shift section: keyd's own Shift types the US Shift character of the key keyd sends
	if l, r := FromKeyd([]byte("[yy:layout]\na = b\n1 = é\n"), "yy"); l == nil || len(l.Hardware.Layers) != 2 ||
		l.Hardware.Layers[1].Bindings["KeyA"].Text != "B" || l.Hardware.Layers[1].Bindings["Digit2"].Text != "@" || l.Hardware.Layers[1].Bindings["Digit1"] != nil {
		t.Errorf("no Shift section: %s", r.Summary())
	}
	if l, r := FromKeyd([]byte("[x]\na = b\n"), "x"); l != nil || !strings.Contains(strings.Join(r.Codes(), " "), "keyd.malformed") {
		t.Errorf("no layout section: %s", r.Summary())
	}
}
