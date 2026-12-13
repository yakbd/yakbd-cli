// Package build is the qmk target's build (kbl-spec targets/qmk.md): the keycodes of each board key in each layer
// of a programmable keyboard, by the pins of targets.qmk and its default rules, the characters sent as the host
// presses of targets.hostLayout (package remap). It writes QMK's keymap.json; the VIA and Vial files are written
// from the same Result (Output "via", "vial"), placed by each key's matrix place.
package build

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/qmk/keycode"
	"github.com/yakbd/yakbd-cli/target/remap"
)

// Outputs of Options.Output.
const (
	Keymap = "keymap" // keymap.json (the default)
	VIA    = "via"    // VIA .layout.json: needs matrix places and the USB ids of targets.via
	Vial   = "vial"   // Vial .vil: needs matrix places
	PinAll = "pin"    // every rule decided, for pin -target qmk (targets/qmk.md §8)
)

// Options are the build's options.
type Options struct {
	// Policy is the command line's policy, applied after the file's.
	Policy *model.OnLoss
	// Output is Keymap (""), VIA, Vial or PinAll: which rules and kinds apply.
	Output string
}

// Result is a built keymap.
type Result struct {
	// Pins holds every value of targets.qmk the output uses, pinned by the file or decided by a rule: Keyboard,
	// Layout, Keymap, Keys (Keys[i].Keycode set where rule keycode decided it, for PinAll), Layers; for VIA, Vial
	// and PinAll also Matrix and LayerCount.
	Pins *model.QMKTarget
	// VIA is targets.via with its name decided (VIA, and PinAll when the file adds via); Vial is targets.vial with
	// its uid and layout options decided (Vial, and PinAll when the file adds vial).
	VIA  *model.VIATarget
	Vial *model.VialTarget
	// Layers holds the keycodes of each built layer, the base layer first: one per entry of Pins.Keys, in QMK's
	// short spelling (keycode.VIASpelling gives VIA's and Vial's). For VIA and Vial at most Pins.LayerCount layers.
	Layers [][]string
}

// Build builds l for the output opt.Output. The result is nil when the report has errors after the file's onLoss
// policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	r := &loss.Report{}
	res := build(l, opt, r)
	policy.Resolve(r, l, member(opt.Output), opt.Policy)
	if res == nil || r.HasErrors() {
		return nil, r
	}
	return res, r
}

const tp = "/targets/qmk/"

// member is the output whose onLoss governs the build (SPEC §16.17, §16.18).
func member(output string) string {
	if output == VIA || output == Vial {
		return output
	}
	return "qmk"
}

func defaulted(r *loss.Report, rule, field string, value any, format string, args ...any) {
	r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "qmkDefault." + rule,
		Where: loss.Where{Path: field}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

func build(l *model.Layout, opt Options, r *loss.Report) *Result {
	file := &model.QMKTarget{}
	if l.Targets != nil && l.Targets.QMK != nil {
		file = l.Targets.QMK
	}
	output := opt.Output
	if output == "" {
		output = Keymap
	}
	var missing []string
	if file.Keyboard == "" {
		missing = append(missing, "keyboard")
	}
	if file.Layout == "" {
		missing = append(missing, "layout")
	}
	if len(file.Keys) == 0 {
		missing = append(missing, "keys")
	}
	if len(missing) > 0 {
		remap.Lost(r, "qmk.boardMissing", "/targets/qmk", "targets.qmk has no %s: nothing says which key of the board is which position; "+
			"in the file: give targets.qmk.keyboard, layout and keys (yakbd fills layout and keys from the board's info.json with -board, keyboard with -keyboard)",
			strings.Join(missing, ", "))
		return nil
	}
	pins := *file
	pins.Keys = make([]*model.QMKKey, len(file.Keys))
	var ps []string
	seen := map[string]bool{}
	for i, k := range file.Keys {
		c := model.QMKKey{}
		if k != nil {
			c = *k
		}
		pins.Keys[i] = &c
		if c.Position != "" && !seen[c.Position] {
			seen[c.Position] = true
			ps = append(ps, c.Position)
		}
	}
	plan := remap.Build(l, file.Layers, ps, remap.Options{Family: "qmk", HasKey: hasKey, No: "KC_NO", Trans: "KC_TRNS",
		OneCharWay: "a binding of one character, or targets.qmk.keys[].keycode for the key"}, r)
	if plan.LayersRule {
		empty := []*model.RemapLayer{}
		pins.Layers = &empty
		defaulted(r, "layers", tp+"layers", []any{}, "no layers above the base layer: Shift, AltGr and the other modifier keys are the host's own keys")
	}
	positionsWithoutKey(l, plan, seen, r)

	// the base layer
	layers := make([][]string, len(plan.Layers)+1)
	for n := range layers {
		layers[n] = make([]string, len(pins.Keys))
	}
	ruled := map[string]any{}
	for i, k := range pins.Keys {
		ix := strconv.Itoa(i)
		switch {
		case k.Keycode != "":
			layers[0][i] = k.Keycode
		case k.Position == "":
			layers[0][i] = "KC_NO"
			ruled[ix] = "KC_NO"
		default:
			c := plan.Cells[k.Position][0]
			switch c.Kind {
			case remap.LayerKey:
				layers[0][i] = fmt.Sprintf("MO(%d)", c.Layer)
			case remap.Press:
				layers[0][i] = Press(c.Stroke)
			case remap.Nothing:
				layers[0][i] = "KC_NO"
			default:
				if row, ok := keycode.ForPosition(k.Position); ok {
					layers[0][i] = row.Keycode
				} else {
					layers[0][i] = "KC_NO"
					remap.Lost(r, "qmk.keycodeMissing", fmt.Sprintf("%skeys/%d", tp, i),
						"board key %d (%s) has no row in the position table and no pinned keycode: it holds KC_NO", i, k.Position)
				}
				ruled[ix] = layers[0][i]
			}
		}
		for n := 1; n < len(layers); n++ {
			layers[n][i] = "KC_TRNS"
			if k.Position == "" {
				continue
			}
			c := plan.Cells[k.Position][n]
			switch c.Kind {
			case remap.Press:
				layers[n][i] = Press(c.Stroke)
			case remap.Nothing:
				layers[n][i] = "KC_NO"
			}
		}
	}
	if len(ruled) > 0 {
		defaulted(r, "keycode", tp+"keys", ruled, "keycodes of %d board keys from the position table (KC_NO for a key without a position)", len(ruled))
		if output == PinAll {
			for ix, kc := range ruled {
				i, _ := strconv.Atoi(ix)
				pins.Keys[i].Keycode = kc.(string)
			}
		}
	}
	if pins.Keymap == "" {
		pins.Keymap = "yakbd"
		defaulted(r, "keymap", tp+"keymap", "yakbd", "keymap name yakbd")
	}
	if output == Keymap {
		return &Result{Pins: &pins, Layers: layers}
	}

	// VIA, Vial and pin: the matrix, the layer count and the files' own values (targets/qmk.md §6, §8)
	complete := true
	for i, k := range pins.Keys {
		if k.Matrix == nil {
			complete = false
			if output != PinAll {
				remap.Lost(r, "qmk.matrixMissing", fmt.Sprintf("%skeys/%d", tp, i), "board key %d has no matrix place: the %s file has no place for its keycode; "+
					"in the file: give every key of targets.qmk.keys its matrix [row, column] from the board's info.json", i, outputName(output))
			}
		}
	}
	var via *model.VIATarget
	if t := l.Targets; t != nil && t.VIA != nil {
		v := *t.VIA
		via = &v
	}
	if output == VIA && (via == nil || via.VendorID == "" || via.ProductID == "") {
		remap.Lost(r, "qmk.viaIdMissing", "/targets/via", "the VIA output needs the board's USB ids: VIA loads a file only on the board with them; "+
			"in the file: give targets.via.vendorId and productId from the board's info.json (usb.vid, usb.pid)")
	}
	if pins.Matrix == nil && complete {
		m := &model.QMKMatrix{}
		for _, k := range pins.Keys {
			m.Rows = max(m.Rows, k.Matrix[0]+1)
			m.Cols = max(m.Cols, k.Matrix[1]+1)
		}
		pins.Matrix = m
		defaulted(r, "matrix", tp+"matrix", map[string]any{"rows": m.Rows, "cols": m.Cols}, "matrix of %d rows and %d columns from the keys' matrix places", m.Rows, m.Cols)
	}
	if pins.LayerCount == 0 {
		pins.LayerCount = 4
		defaulted(r, "layerCount", tp+"layerCount", 4, "the board holds 4 layers (QMK's default for VIA and Vial)")
	}
	if (output == VIA || output == Vial) && len(layers) > pins.LayerCount {
		e := remap.Lost(r, "qmk.tooManyLayers", tp+"layers", "%d layers are built (the base layer and %d of targets.qmk.layers) and the board holds %d",
			len(layers), len(layers)-1, pins.LayerCount)
		policy.Way(e, "qmk", "targets.qmk.layers (fewer) or targets.qmk.layerCount (the board's real count)",
			"the layers past layerCount are left out, and the keys that turn them on hold KC_NO")
		layers = layers[:pins.LayerCount]
		for n := range layers {
			for i, kc := range layers[n] {
				if strings.HasPrefix(kc, "MO(") && pins.Keys[i].Keycode != kc {
					if m, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(kc, "MO("), ")")); err == nil && m >= pins.LayerCount {
						layers[n][i] = "KC_NO"
					}
				}
			}
		}
	}
	if via != nil && (output == VIA || output == PinAll) && via.Name == "" {
		via.Name = cut(l.Metadata.Name, 250)
		defaulted(r, "viaName", "/targets/via/name", via.Name, "the VIA file's name from metadata.name")
	}
	var vial *model.VialTarget
	if t := l.Targets; output == Vial || (output == PinAll && t != nil && t.Vial != nil) {
		v := model.VialTarget{}
		if t != nil && t.Vial != nil {
			v = *t.Vial
		}
		if v.UID == "" {
			v.UID = "0"
			defaulted(r, "vialUid", "/targets/vial/uid", "0", "Vial keyboard id 0")
		}
		if v.LayoutOptions == nil {
			var zero uint32
			v.LayoutOptions = &zero
			defaulted(r, "vialLayoutOptions", "/targets/vial/layoutOptions", 0, "Vial layout options 0")
		}
		vial = &v
	}
	return &Result{Pins: &pins, VIA: via, Vial: vial, Layers: layers}
}

func outputName(o string) string {
	if o == Vial {
		return "Vial"
	}
	return "VIA"
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func hasKey(p string) bool {
	_, ok := keycode.ForPosition(p)
	return ok
}

// positionsWithoutKey reports the positions a built layer binds that no board key has.
func positionsWithoutKey(l *model.Layout, plan *remap.Plan, onBoard map[string]bool, r *loss.Report) {
	if plan.NoHardware {
		return
	}
	states := []model.State{{}}
	for _, rl := range plan.Layers {
		if !rl.Modifiers.IsOther() {
			states = append(states, remap.StateOf(rl.Modifiers))
		}
	}
	for _, p := range remap.Bound(l) {
		if onBoard[p] {
			continue
		}
		for _, s := range states {
			if l.Resolve(p, s) != nil {
				remap.Lost(r, "qmk.positionWithoutBoardKey", "/targets/qmk/keys",
					"%s is bound but no key of targets.qmk.keys is it: the board has no key for it; its bindings are left out", p)
				break
			}
		}
	}
}

// Press is the keycode of a host press (targets/qmk.md §5): the host key's keycode in the position table, wrapped in
// one modifier keycode per held modifier, outermost first Control, Shift, Alt, GUI; with altR every wrapper is
// right-hand. The host key must have a row.
func Press(st *model.HostStroke) string {
	row, _ := keycode.ForPosition(st.Position)
	kc := row.Keycode
	mods := remap.Wrapped(st)
	right := false
	for _, m := range mods {
		right = right || m == "altR"
	}
	for i := len(mods) - 1; i >= 0; i-- {
		kc = wrapper(mods[i], right) + "(" + kc + ")"
	}
	return kc
}

func wrapper(m string, right bool) string {
	side := "L"
	if right {
		side = "R"
	}
	switch m {
	case "ctrl":
		return side + "CTL"
	case "shift":
		return side + "SFT"
	case "alt":
		return "LALT"
	case "altR":
		return "RALT"
	}
	return side + "GUI"
}

// KeymapJSON writes a keymap.json (targets/qmk.md §6): keyboard, keymap, layout and layers, one line per layer.
func KeymapJSON(res *Result) []byte {
	var b bytes.Buffer
	str := func(s string) string {
		q, _ := json.Marshal(s)
		return string(q)
	}
	p := res.Pins
	fmt.Fprintf(&b, "{\n  \"keyboard\": %s,\n  \"keymap\": %s,\n  \"layout\": %s,\n  \"layers\": [\n", str(p.Keyboard), str(p.Keymap), str(p.Layout))
	for n, layer := range res.Layers {
		b.WriteString("    [")
		for i, kc := range layer {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(str(kc))
		}
		b.WriteString("]")
		if n < len(res.Layers)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  ]\n}\n")
	return b.Bytes()
}
