// Package board fills targets.qmk from a board's QMK info.json (or keyboard.json) the user names (kbl-spec
// coverage/qmk.md §5, targets/qmk.md §3): the layout macro, its keys with their matrix places and the positions
// rule positions gives them, and the USB ids for VIA.
package board

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Rows are the six rows of rule positions, the bottom row first (targets/qmk.md §3).
var Rows = [][]string{
	strings.Fields("ControlLeft MetaLeft AltLeft Space AltRight MetaRight ContextMenu ControlRight"),
	strings.Fields("ShiftLeft KeyZ KeyX KeyC KeyV KeyB KeyN KeyM Comma Period Slash ShiftRight"),
	strings.Fields("CapsLock KeyA KeyS KeyD KeyF KeyG KeyH KeyJ KeyK KeyL Semicolon Quote Enter"),
	strings.Fields("Tab KeyQ KeyW KeyE KeyR KeyT KeyY KeyU KeyI KeyO KeyP BracketLeft BracketRight Backslash"),
	strings.Fields("Backquote Digit1 Digit2 Digit3 Digit4 Digit5 Digit6 Digit7 Digit8 Digit9 Digit0 Minus Equal Backspace"),
	strings.Fields("Escape F1 F2 F3 F4 F5 F6 F7 F8 F9 F10 F11 F12"),
}

// Board is what an info.json gives targets.qmk.
type Board struct {
	Layout string
	Keys   []*model.QMKKey
	// VIA holds the USB ids, nil when the file has none.
	VIA *model.QMKVIA
	// Assigned maps each key (by its index) that rule positions gave a position to that position.
	Assigned map[int]string
}

type info struct {
	USB *struct {
		VID any `json:"vid"`
		PID any `json:"pid"`
	} `json:"usb"`
	Layouts map[string]*struct {
		Layout []struct {
			Matrix []float64 `json:"matrix"`
			X      *float64  `json:"x"`
			Y      *float64  `json:"y"`
		} `json:"layout"`
	} `json:"layouts"`
}

var layoutRE = regexp.MustCompile(`^LAYOUT(_[0-9A-Za-z_]{1,240})?$`)

// KeyboardRE is the pattern of targets.qmk.keyboard.
var KeyboardRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./+-]{0,249}$`)

// MaxKeys is the most keys targets.qmk.keys holds.
const MaxKeys = 1024

// Read reads an info.json and returns the board of its layout macro name; name "" takes the file's only layout.
// An error is an info.json that is not a board: not a JSON object with layouts, no layout of that name, a key
// without matrix, x or y, or a value out of the format's range.
func Read(data []byte, name string) (*Board, error) {
	var f info
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("not a QMK info.json: %v", err)
	}
	if len(f.Layouts) == 0 {
		return nil, fmt.Errorf("not a QMK info.json: it has no layouts")
	}
	var names []string
	for n := range f.Layouts {
		names = append(names, n)
	}
	sort.Strings(names)
	if name == "" {
		if len(names) > 1 {
			return nil, fmt.Errorf("the board has the layouts %s: name one with -board-layout (or targets.qmk.layout)", strings.Join(names, ", "))
		}
		name = names[0]
	}
	lay, ok := f.Layouts[name]
	if !ok || lay == nil {
		return nil, fmt.Errorf("the board has no layout %s (it has %s)", name, strings.Join(names, ", "))
	}
	if !layoutRE.MatchString(name) {
		return nil, fmt.Errorf("layout name %q is not a QMK layout macro name (LAYOUT or LAYOUT_<name>)", name)
	}
	if len(lay.Layout) == 0 || len(lay.Layout) > MaxKeys {
		return nil, fmt.Errorf("layout %s has %d keys (1 to %d)", name, len(lay.Layout), MaxKeys)
	}
	b := &Board{Layout: name, Assigned: map[int]string{}}
	type place struct {
		i    int
		x, y float64
	}
	rows := map[int][]place{}
	for i, k := range lay.Layout {
		if len(k.Matrix) != 2 || k.X == nil || k.Y == nil {
			return nil, fmt.Errorf("layout %s key %d: matrix, x and y are required", name, i)
		}
		var m [2]int
		for j, v := range k.Matrix {
			if v != math.Trunc(v) || v < 0 || v > 255 {
				return nil, fmt.Errorf("layout %s key %d: matrix %v is not two integers 0 to 255", name, i, k.Matrix)
			}
			m[j] = int(v)
		}
		if math.IsInf(*k.Y, 0) || math.IsNaN(*k.Y) || math.Abs(*k.Y) > 1e6 {
			return nil, fmt.Errorf("layout %s key %d: y %v out of range", name, i, *k.Y)
		}
		b.Keys = append(b.Keys, &model.QMKKey{Matrix: &m})
		y := int(math.Floor(*k.Y))
		rows[y] = append(rows[y], place{i, *k.X, *k.Y})
	}
	var ys []int
	for y := range rows {
		ys = append(ys, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ys))) // bottom row first
	for ri, y := range ys {
		if ri >= len(Rows) {
			break
		}
		row := rows[y]
		sort.SliceStable(row, func(a, c int) bool { return row[a].x < row[c].x })
		for k, p := range row {
			if k < len(Rows[ri]) {
				b.Keys[p.i].Position = Rows[ri][k]
				b.Assigned[p.i] = Rows[ri][k]
			}
		}
	}
	if f.USB != nil {
		vid, vok := usbID(f.USB.VID)
		pid, pok := usbID(f.USB.PID)
		if vok && pok {
			b.VIA = &model.QMKVIA{VendorID: vid, ProductID: pid}
		}
	}
	return b, nil
}

// usbID is a USB id of an info.json ("0xFEED" or a number) as 0x and four hexadecimal digits.
func usbID(v any) (string, bool) {
	var n uint64
	switch x := v.(type) {
	case string:
		if _, err := fmt.Sscanf(strings.ToLower(x), "0x%x", &n); err != nil || !strings.HasPrefix(strings.ToLower(x), "0x") {
			return "", false
		}
	case float64:
		if x != math.Trunc(x) || x < 0 {
			return "", false
		}
		n = uint64(x)
	default:
		return "", false
	}
	if n > 0xFFFF {
		return "", false
	}
	return fmt.Sprintf("0x%04X", n), true
}

// Fill writes the board into l's targets.qmk: layout, keys (positions by rule positions) and, when the file has
// none, via's USB ids; keyboard when not empty. Every position a key gets that l does not define is added to
// l.positions (without a scan code), so that the file stays valid (SPEC §19), and reported as board.positionAdded, one entry each (targets/qmk.md §3). The use of rule positions is reported
// as qmkDefault.positions with the positions in detail.value, by key index.
func Fill(l *model.Layout, b *Board, keyboard string, r *loss.Report) {
	if l.Targets == nil {
		l.Targets = &model.Targets{}
	}
	t := l.Targets.QMK
	if t == nil {
		t = &model.QMKTarget{}
	} else {
		c := *t
		t = &c
	}
	l.Targets.QMK = t
	if keyboard != "" {
		t.Keyboard = keyboard
	}
	t.Layout = b.Layout
	t.Keys = b.Keys
	t.Matrix = nil // the rule decides it from the new keys
	if t.VIA == nil && b.VIA != nil {
		t.VIA = b.VIA
	} else if t.VIA != nil && b.VIA != nil {
		v := *t.VIA
		v.VendorID, v.ProductID = b.VIA.VendorID, b.VIA.ProductID
		t.VIA = &v
	}
	var added []string
	for _, k := range b.Keys {
		if k.Position == "" {
			continue
		}
		if _, ok := l.Positions[k.Position]; !ok {
			if l.Positions == nil {
				l.Positions = map[string]*model.Position{}
			}
			l.Positions[k.Position] = &model.Position{}
			added = append(added, k.Position)
		}
	}
	value := map[string]any{}
	for i, p := range b.Assigned {
		value[fmt.Sprint(i)] = p
	}
	r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "qmkDefault.positions", Where: loss.Where{Path: "/targets/qmk/keys"},
		Message: fmt.Sprintf("positions of %d of the %d keys of %s by their row and place (%d keys without one)", len(b.Assigned), len(b.Keys), b.Layout,
			len(b.Keys)-len(b.Assigned)), Detail: map[string]any{"value": value}})
	sort.Strings(added)
	for _, p := range added {
		r.Infof("board.positionAdded", loss.Where{Path: "/positions/" + model.Escape(p)}, "position %s added for a key of the board (the file had none)", p)
	}
}
