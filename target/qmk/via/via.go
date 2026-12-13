// Package via writes the saved layouts of the VIA and Vial applications from the qmk target's build (kbl-spec
// targets/qmk.md §6): VIA's .layout.json and Vial's .vil, the keycodes of each board key placed at its matrix place.
package via

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/qmk/build"
	"github.com/yakbd/yakbd-cli/target/qmk/keycode"
	"github.com/yakbd/yakbd-cli/target/remap"
)

// VIAFile builds l for VIA and writes its saved layout, a .layout.json (targets/qmk.md §6): name, vendorProductId
// and one array per built layer of matrix rows × cols keycodes, row by row, in VIA's spelling; KC_NO where no key
// is. No macros member. The result is nil when the report has errors.
func VIAFile(l *model.Layout, p *model.OnLoss) ([]byte, *loss.Report) {
	res, r := build.Build(l, build.Options{Policy: p, Output: build.VIA})
	if res == nil {
		return nil, r
	}
	grid := place(l, res, p, "VIA", r)
	if grid == nil {
		return nil, r
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"name\": %s,\n  \"vendorProductId\": %d,\n  \"layers\": [\n", quote(res.Pins.VIA.Name),
		usbID(res.Pins.VIA.VendorID)<<16|usbID(res.Pins.VIA.ProductID))
	for n, layer := range grid {
		var flat []string
		for _, row := range layer {
			flat = append(flat, row...)
		}
		b.WriteString("    " + list(flat))
		if n < len(grid)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  ]\n}\n")
	return b.Bytes(), r
}

// VialFile builds l for Vial and writes its saved layout, a .vil (targets/qmk.md §6): version 1, uid, layout per
// layer, row and column in VIA's spelling (KC_NO where no key is), encoder_layout, layout_options, empty tap_dance,
// combo, key_override and alt_repeat_key, settings, vial_protocol 6 and via_protocol 9. No macro member: Vial would
// replace the board's macros with it. The result is nil when the report has errors.
func VialFile(l *model.Layout, p *model.OnLoss) ([]byte, *loss.Report) {
	res, r := build.Build(l, build.Options{Policy: p, Output: build.Vial})
	if res == nil {
		return nil, r
	}
	grid := place(l, res, p, "Vial", r)
	if grid == nil {
		return nil, r
	}
	var b bytes.Buffer
	// uid is a JSON number of up to 20 digits, written as its decimal digits (no float rounding)
	fmt.Fprintf(&b, "{\n  \"version\": 1,\n  \"uid\": %s,\n  \"layout\": [\n", res.Pins.Vial.UID)
	for n, layer := range grid {
		b.WriteString("    [\n")
		for i, row := range layer {
			b.WriteString("      " + list(row))
			if i < len(layer)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString("    ]")
		if n < len(grid)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	enc := strings.TrimSuffix(strings.Repeat("[], ", len(grid)), ", ")
	fmt.Fprintf(&b, "  ],\n  \"encoder_layout\": [%s],\n  \"layout_options\": %d,\n", enc, *res.Pins.Vial.LayoutOptions)
	b.WriteString("  \"tap_dance\": [],\n  \"combo\": [],\n  \"key_override\": [],\n  \"alt_repeat_key\": [],\n" +
		"  \"settings\": {},\n  \"vial_protocol\": 6,\n  \"via_protocol\": 9\n}\n")
	return b.Bytes(), r
}

// place puts the keycodes of each board key at its matrix place, in VIA's spelling, KC_NO elsewhere. A key whose
// place lies outside targets.qmk.matrix has no place in the file: qmk.matrixMissing (fatal); nil then.
func place(l *model.Layout, res *build.Result, p *model.OnLoss, name string, r *loss.Report) [][][]string {
	m := res.Pins.Matrix
	own := &loss.Report{}
	for i, k := range res.Pins.Keys {
		if k.Matrix[0] >= m.Rows || k.Matrix[1] >= m.Cols {
			remap.Lost(own, "qmk.matrixMissing", fmt.Sprintf("/targets/qmk/keys/%d/matrix", i),
				"board key %d is at matrix place [%d, %d], outside the matrix of %d rows and %d columns: the %s file has no place for its keycode; "+
					"in the file: give targets.qmk.matrix the board's size, or the key its place, from the board's info.json",
				i, k.Matrix[0], k.Matrix[1], m.Rows, m.Cols, name)
		}
	}
	if len(own.Entries) > 0 {
		policy.Resolve(own, l, "qmk", p)
		r.Merge(own)
		return nil
	}
	for i, k := range res.Pins.Keys {
		if k.Keycode == "" {
			continue
		}
		if names := unchecked(keycode.VIASpelling(k.Keycode)); len(names) > 0 {
			r.Append(loss.Entry{Class: loss.Diagnostic, Severity: loss.Warning, Code: KindUnchecked,
				Where: loss.Where{Path: fmt.Sprintf("/targets/qmk/keys/%d/keycode", i)},
				Message: fmt.Sprintf("the pinned keycode %s of board key %d is written as it stands: %s %s not in the position table, and %s loads a name it does not know as KC_NO without a message; "+
					"in the file: targets.qmk.keys[%d].keycode", k.Keycode, i, strings.Join(names, ", "), isAre(len(names)), name, i),
				Detail: map[string]any{"keycode": k.Keycode, "names": names}})
		}
	}
	grid := make([][][]string, len(res.Layers))
	for n, layer := range res.Layers {
		g := make([][]string, m.Rows)
		for row := range g {
			g[row] = make([]string, m.Cols)
			for col := range g[row] {
				g[row][col] = "KC_NO"
			}
		}
		for i, kc := range layer {
			at := res.Pins.Keys[i].Matrix
			g[at[0]][at[1]] = keycode.VIASpelling(kc)
		}
		grid[n] = g
	}
	return grid
}

// KindUnchecked is the tool diagnostic (warning) of a pinned keycode with a name the position table does not hold.
const KindUnchecked = "via.keycodeUnchecked"

// checkedNames are the names besides the table's that the build writes: the wrappers of targets/qmk.md §5, the
// layer key and the two fillers.
var checkedNames = map[string]bool{"KC_NO": true, "KC_TRNS": true, "MO": true, "LCTL": true, "LSFT": true,
	"LALT": true, "LGUI": true, "RCTL": true, "RSFT": true, "RALT": true, "RGUI": true}

// unchecked returns the names in a keycode (VIA spelling) that are neither a via spelling of the position table nor
// one of checkedNames; numbers are not names.
func unchecked(kc string) []string {
	var out []string
	for _, n := range strings.FieldsFunc(kc, func(c rune) bool {
		return c != '_' && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9')
	}) {
		if n[0] >= '0' && n[0] <= '9' || checkedNames[n] {
			continue
		}
		if row, ok := keycode.ForName(n); ok && row.VIA == n {
			continue
		}
		out = append(out, n)
	}
	return out
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// usbID reads a "0xHHHH" id of targets.qmk.via (the schema's pattern).
func usbID(s string) uint32 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 16)
	return uint32(v)
}

func quote(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func list(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = quote(n)
	}
	return "[" + strings.Join(q, ", ") + "]"
}
