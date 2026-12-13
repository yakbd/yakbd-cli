package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
)

// a hand-written info.json of three keys in one row and one below
const testBoard = `{"usb":{"vid":"0xFEED","pid":"0x0001"},"layouts":{"LAYOUT_t":{"layout":[
{"matrix":[0,0],"x":0,"y":0},{"matrix":[0,1],"x":1,"y":0},{"matrix":[0,2],"x":2,"y":0},{"matrix":[1,0],"x":0,"y":1,"w":3}]}}}`

// TestQMKCommands: pin fills the board and host table from files and writes 0.8; compile writes keymap.json;
// convert reads it back with the pinned board; kanata compiles; the failures name the member to set.
func TestQMKCommands(t *testing.T) {
	dir := t.TempDir()
	ex := "../../testdata/kbl-spec/examples/"
	info := filepath.Join(dir, "info.json")
	if err := os.WriteFile(info, []byte(testBoard), 0o644); err != nil {
		t.Fatal(err)
	}
	minimal := addMembers(t, ex+"minimal-qwerty.kbl.json", dir, "qmk", "kanata", "macos")
	pinned := filepath.Join(dir, "p.kbl.json")
	code, out, errOut := run("pin", "-target", "qmk", "-board", info, "-keyboard", "test/board", "-host", ex+"qmk-ortho-altgr-layer.kbl.json",
		minimal, pinned)
	if code != 0 {
		t.Fatalf("pin: %d %s %s", code, out, errOut)
	}
	b, _ := os.ReadFile(pinned)
	l, r := kbljson.Read(b, "p")
	if l == nil || l.Kbl != "0.12" || l.Targets.QMK.Keyboard != "test/board" || len(l.Targets.QMK.Keys) != 4 || l.HostLayout == nil ||
		!strings.Contains(l.Schema, "/0.12/") {
		t.Fatalf("pinned: %v %s", l, r.Summary())
	}
	// rule positions: the bottom board row is the row of ControlLeft, the one above it the row of ShiftLeft
	if k := l.Targets.QMK.Keys; k[3].Position != "ControlLeft" || k[0].Position != "ShiftLeft" || k[2].Position != "KeyX" {
		t.Errorf("positions %s %s %s", k[0].Position, k[2].Position, k[3].Position)
	}
	km := filepath.Join(dir, "keymap.json")
	if code, out, errOut := run("compile", "-target", "qmk", "-o", km, pinned); code != 0 || !strings.Contains(out, km) || strings.Contains(errOut, "qmkDefault") {
		t.Fatalf("compile: %d %s %s", code, out, errOut)
	}
	back := filepath.Join(dir, "back.kbl.json")
	if code, out, errOut := run("convert", "-board", pinned, km, back); code != 0 {
		t.Fatalf("import: %d %s %s", code, out, errOut)
	}
	b, _ = os.ReadFile(back)
	if !strings.Contains(string(b), `"format": "qmk"`) {
		t.Errorf("import wrote %s", b)
	}
	// an info.json of two layouts: without -board-layout the import takes the keymap.json's own layout (cli.boardLayout)
	two := filepath.Join(dir, "two.json")
	twoBoard := strings.Replace(testBoard, `"layouts":{`, `"layouts":{"LAYOUT_u":{"layout":[{"matrix":[0,0],"x":0,"y":0}]},`, 1)
	if err := os.WriteFile(two, []byte(twoBoard), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := filepath.Join(dir, "two.report.json")
	if code, out, errOut := run("convert", "-report", rep, "-board", two, "-host", ex+"qmk-ortho-altgr-layer.kbl.json", km, back); code != 0 {
		t.Fatalf("import with two layouts: %d %s %s", code, out, errOut)
	}
	if b, _ := os.ReadFile(rep); !strings.Contains(string(b), `"cli.boardLayout"`) || !strings.Contains(string(b), "LAYOUT_t") {
		t.Errorf("report: %s", b)
	}
	if code, _, errOut := run("convert", "-board", two, "-board-layout", "LAYOUT_u", "-host", ex+"qmk-ortho-altgr-layer.kbl.json", km, back); code != 1 || !strings.Contains(errOut, "qmk.malformed") {
		t.Errorf("-board-layout wins: %d %s", code, errOut)
	}
	kbd := filepath.Join(dir, "x.kbd")
	if code, out, errOut := run("convert", pinned, kbd); code != 0 {
		t.Fatalf("kanata: %d %s %s", code, out, errOut)
	}
	b, _ = os.ReadFile(kbd)
	if !strings.HasPrefix(string(b), ";; Minimal QWERTY (example), for the host layout US\n(defsrc ") {
		t.Errorf("kanata file %s", b)
	}
	if code, _, errOut := run("convert", kbd, back); code != 1 || !strings.Contains(errOut, "kanata is written only") {
		t.Errorf("kbd input: %d %s", code, errOut)
	}
	// no board: fatal, the message names the members and the flags
	if code, _, errOut := run("compile", "-target", "qmk", "-o", km, minimal); code != 1 || !strings.Contains(errOut, "-board") {
		t.Errorf("no board: %d %s", code, errOut)
	}
	// a board file that is not one, and a layout it lacks: the report says why
	if code, _, errOut := run("validate", "-target", "qmk", "-board", pinned+"x", pinned); code != 1 || !strings.Contains(errOut, "io.read") {
		t.Errorf("missing board: %d %s", code, errOut)
	}
	if code, _, errOut := run("validate", "-target", "qmk", "-board", info, "-board-layout", "LAYOUT_x", pinned); code != 1 || !strings.Contains(errOut, "LAYOUT_t") {
		t.Errorf("unknown layout: %d %s", code, errOut)
	}
	// -host on an output that has no host table: a warning, the file is written
	if code, _, errOut := run("convert", "-host", ex+"qmk-ortho-altgr-layer.kbl.json", pinned, filepath.Join(dir, "x.keylayout")); code != 0 || !strings.Contains(errOut, "cli.fillUnused") {
		t.Errorf("unused -host: %d %s", code, errOut)
	}
	if code, _, errOut := run("convert", "-host", ex+"qmk-ortho-altgr-layer.kbl.json", pinned, kbd); code != 0 || strings.Contains(errOut, "cli.fillUnused") {
		t.Errorf("used -host: %d %s", code, errOut)
	}
}
