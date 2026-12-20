package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// TestKeydCommands: compile writes <name>.conf and <name>.compose, installer <name>.tar.gz; convert -to keyd writes
// the compose lines next to the .conf, and convert -from keyd reads it back as a 0.13 file that adds keyd only.
func TestKeydCommands(t *testing.T) {
	dir := t.TempDir()
	ex := "../../testdata/kbl-spec/examples/keyd-latin-deadkey.kbl.json"
	if code, out, e := run("compile", "-target", "keyd", "-o", dir, ex); code != 0 || !strings.Contains(out, "keyd\t"+filepath.Join(dir, "fo_t_k0_keyd.conf")) ||
		!strings.Contains(out, "compose\t"+filepath.Join(dir, "fo_t_k0_keyd.compose")) {
		t.Fatalf("compile: %d %s %s", code, out, e)
	}
	if code, out, e := run("installer", "-target", "keyd", "-o", dir, ex); code != 0 || !strings.Contains(out, "fo_t_k0_keyd.tar.gz") {
		t.Fatalf("installer: %d %s %s", code, out, e)
	}
	conf := filepath.Join(dir, "x.conf")
	if code, out, e := run("convert", ex, conf); code != 0 {
		t.Fatalf("convert -to: %d %s %s", code, out, e)
	}
	if _, err := os.Stat(filepath.Join(dir, "x.compose")); err != nil {
		t.Error("no x.compose next to x.conf")
	}
	back := filepath.Join(dir, "back.kbl.json")
	if code, out, e := run("convert", "-from", "keyd", conf, back); code != 0 {
		t.Fatalf("convert -from: %d %s %s", code, out, e)
	}
	b, _ := os.ReadFile(back)
	l, r := kbljson.Read(b, "back")
	if l == nil || l.Kbl != "0.13" || strings.Join(l.Added(), " ") != "keyd" {
		t.Fatalf("imported: %v %s", l, r.Summary())
	}
}

// TestFormat012Kept: a 0.12 file stays 0.12 through a pin of a target of 0.12 (kbl D340; the raise to 0.13 is
// format/kbljson's TestRaise).
func TestFormat012Kept(t *testing.T) {
	dir := t.TempDir()
	b, _ := os.ReadFile("../../testdata/kbl-spec/examples/xkb-caps-deadkeys.kbl.json")
	s := strings.Replace(strings.Replace(string(b), `"kbl": "0.13"`, `"kbl": "0.12"`, 1), "/schema/0.13/", "/schema/0.12/", 1)
	in := filepath.Join(dir, "old.kbl.json")
	os.WriteFile(in, []byte(s), 0o644)
	out := filepath.Join(dir, "pinned.kbl.json")
	if code, o, e := run("pin", "-target", "xkb", in, out); code != 0 {
		t.Fatalf("pin: %d %s %s", code, o, e)
	}
	p, _ := os.ReadFile(out)
	if !strings.Contains(string(p), `"kbl": "0.12"`) || !strings.Contains(string(p), "/schema/0.12/") {
		t.Errorf("pinned 0.12 file written as:\n%.200s", p)
	}
}
