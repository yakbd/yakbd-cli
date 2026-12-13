package board

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// a hand-written board: two rows of keys and a top row of three, two layouts
const boardJSON = `{
  "keyboard_name": "test board",
  "usb": {"vid": "0xfeed", "pid": 24576},
  "layouts": {
    "LAYOUT_small": {"layout": [
      {"matrix": [0, 0], "x": 0, "y": 0}, {"matrix": [0, 1], "x": 1, "y": 0}, {"matrix": [0, 2], "x": 2, "y": 0},
      {"matrix": [1, 1], "x": 1.25, "y": 1.5}, {"matrix": [1, 0], "x": 0, "y": 1}, {"matrix": [1, 2], "x": 2.5, "y": 1},
      {"matrix": [2, 0], "x": 0, "y": 2, "w": 6.25}
    ]},
    "LAYOUT_other": {"layout": [{"matrix": [0, 0], "x": 0, "y": 0}]}
  }
}`

func TestRead(t *testing.T) {
	if _, err := Read([]byte(boardJSON), ""); err == nil || !strings.Contains(err.Error(), "LAYOUT_other, LAYOUT_small") {
		t.Errorf("two layouts, none named: %v", err)
	}
	b, err := Read([]byte(boardJSON), "LAYOUT_small")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, k := range b.Keys {
		got = append(got, k.Position)
	}
	// bottom row (y 2) = row 1 of the rule, y 1 and 1.5 = row 2 ordered by x, y 0 = row 3
	if want := "CapsLock KeyA KeyS KeyZ ShiftLeft KeyX ControlLeft"; strings.Join(got, " ") != want {
		t.Errorf("positions %v, want %s", got, want)
	}
	if b.Keys[3].Matrix == nil || *b.Keys[3].Matrix != [2]int{1, 1} {
		t.Errorf("matrix %v", b.Keys[3].Matrix)
	}
	if b.VIA == nil || b.VIA.VendorID != "0xFEED" || b.VIA.ProductID != "0x6000" {
		t.Errorf("usb %+v", b.VIA)
	}
	for _, bad := range []string{`[]`, `{}`, `{"layouts":{"LAYOUT_x":{"layout":[{"matrix":[0],"x":0,"y":0}]}}}`,
		`{"layouts":{"LAYOUT_x":{"layout":[{"matrix":[0,256],"x":0,"y":0}]}}}`, `{"layouts":{"bad name":{"layout":[{"matrix":[0,0],"x":0,"y":0}]}}}`} {
		if _, err := Read([]byte(bad), ""); err == nil {
			t.Errorf("%s read", bad)
		}
	}
}

func TestFill(t *testing.T) {
	b, err := Read([]byte(boardJSON), "LAYOUT_small")
	if err != nil {
		t.Fatal(err)
	}
	l := &model.Layout{Positions: map[string]*model.Position{"KeyA": {ScanCode: "1E"}}, Targets: &model.Targets{VIA: &model.VIATarget{}}}
	r := &loss.Report{}
	Fill(l, b, "test/board", r)
	q := l.Targets.QMK
	if q.Keyboard != "test/board" || q.Layout != "LAYOUT_small" || len(q.Keys) != 7 || l.Targets.VIA.VendorID == "" {
		t.Errorf("filled %+v", q)
	}
	if l.Positions["KeyA"].ScanCode != "1E" || l.Positions["ShiftLeft"] == nil {
		t.Errorf("positions %v", l.Positions)
	}
	if got := strings.Join(r.Codes(), " "); !strings.Contains(got, "qmkDefault.positions") || !strings.Contains(got, "board.positionAdded") {
		t.Errorf("report %s", got)
	}
	added := 0
	for _, e := range r.Entries {
		if e.Code == "board.positionAdded" {
			added++
		}
	}
	if added != len(l.Positions)-1 {
		t.Errorf("board.positionAdded %d times for %d added positions", added, len(l.Positions)-1)
	}
}
