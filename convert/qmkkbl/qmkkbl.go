// Package qmkkbl converts between QMK's keymap.json and the model (kbl-spec targets/qmk.md §6-§7, coverage/qmk.md
// §2): the import reads layer 0 back into one hardware layer through the board (targets.qmk.keys) and the host table
// (targets.hostLayout) given with it; the export is the qmk target's build.
package qmkkbl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/qmk/board"
	"github.com/yakbd/yakbd-cli/target/qmk/build"
	"github.com/yakbd/yakbd-cli/target/qmk/keycode"
	"github.com/yakbd/yakbd-cli/target/remap"
)

// ToKeymap writes a layout as keymap.json, its losses resolved under the file's policies and extra.
func ToKeymap(l *model.Layout, extra *model.OnLoss) ([]byte, *loss.Report) {
	res, r := build.Build(l, build.Options{Policy: extra})
	if res == nil {
		return nil, r
	}
	return build.KeymapJSON(res), r
}

// MaxSize is the largest keymap.json read (a keymap of 32 layers of 1024 keys with long keycodes is well below).
const MaxSize = 8 << 20

type keymapFile struct {
	Keyboard string `json:"keyboard"`
	Keymap   string `json:"keymap"`
	Layout   string `json:"layout"`
	Layers   [][]string
}

// FromKeymap reads a keymap.json with the board and host table of base (its targets.qmk and targets.hostLayout; nil
// for none) into a 0.8 layout (targets/qmk.md §7). The report holds qmk.malformed or qmk.boardMissing (fatal) when
// there is nothing to read, qmk.keycodeNotImported and qmk.layerNotImported for what is left out.
func FromKeymap(data []byte, name string, base *model.Layout) (*model.Layout, *loss.Report) {
	r := &loss.Report{}
	malformed := func(format string, args ...any) (*model.Layout, *loss.Report) {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "qmk.malformed", Where: loss.Where{File: name},
			Message: fmt.Sprintf(format, args...)})
		return nil, r
	}
	if len(data) > MaxSize {
		return malformed("the file is larger than %d bytes", MaxSize)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return malformed("not a keymap.json: not a JSON object")
	}
	var f keymapFile
	for k, dst := range map[string]*string{"keyboard": &f.Keyboard, "keymap": &f.Keymap, "layout": &f.Layout} {
		if v, ok := raw[k]; ok && json.Unmarshal(v, dst) != nil {
			return malformed("not a keymap.json: %s is not a string", k)
		}
	}
	lv, ok := raw["layers"]
	if !ok || json.Unmarshal(lv, &f.Layers) != nil || f.Layers == nil {
		return malformed("not a keymap.json: layers is not an array of arrays of keycodes")
	}
	var q *model.QMKTarget
	var host *model.HostLayout
	if base != nil && base.Targets != nil {
		q, host = base.Targets.QMK, base.Targets.HostLayout
	}
	if q == nil || len(q.Keys) == 0 {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "qmk.boardMissing", Where: loss.Where{File: name},
			Message: "the board's keys are not given: nothing says which keycode is which position; give the board's info.json or a .kbl.json with targets.qmk.keys (-board)"})
		return nil, r
	}
	if len(f.Layers) == 0 {
		return malformed("not a keymap.json: it has no layers")
	}
	for n, layer := range f.Layers {
		if len(layer) != len(q.Keys) {
			return malformed("layer %d has %d keycodes and the board's layout has %d keys", n, len(layer), len(q.Keys))
		}
	}
	l := &model.Layout{Kbl: "0.8", Metadata: model.Metadata{ID: "und", Provenance: &model.Provenance{Format: "qmk", Source: name}}}
	l.Metadata.Name = strings.TrimSpace(f.Keyboard + " " + f.Keymap)
	if l.Metadata.Name == "" {
		l.Metadata.Name = "QMK keymap"
	}
	t := &model.QMKTarget{Keyboard: q.Keyboard, Layout: q.Layout, Keymap: q.Keymap}
	if board.KeyboardRE.MatchString(f.Keyboard) {
		t.Keyboard = f.Keyboard
	}
	if layoutRE(f.Layout) {
		t.Layout = f.Layout
	}
	if keymapName(f.Keymap) {
		t.Keymap = f.Keymap
	}
	t.Keys = make([]*model.QMKKey, len(q.Keys))
	l.Positions = map[string]*model.Position{}
	for i, k := range q.Keys {
		c := model.QMKKey{}
		if k != nil {
			c = *k
		}
		t.Keys[i] = &c
		if c.Position != "" {
			l.Positions[c.Position] = &model.Position{}
		}
	}
	l.Targets = &model.Targets{QMK: t}
	if host != nil {
		l.Targets.HostLayout = host
	}
	// presses of the host table: the first character in code-point order for each press
	press := map[string]string{}
	if host != nil {
		var chars []string
		for c := range host.Characters {
			chars = append(chars, c)
		}
		sort.Slice(chars, func(i, j int) bool { return []rune(chars[i])[0] < []rune(chars[j])[0] })
		for _, c := range chars {
			k := pressKey(host.Characters[c])
			if _, done := press[k]; !done && k != "" {
				press[k] = c
			}
		}
	}
	bindings := map[string]*model.Binding{}
	done := map[string]bool{}
	for i, k := range t.Keys {
		kc := strings.Join(strings.Fields(f.Layers[0][i]), "")
		if k.Position == "" || done[k.Position] {
			continue
		}
		done[k.Position] = true
		if st, ok := parsePress(kc); ok {
			if c, ok := press[pressKey(st)]; ok {
				bindings[k.Position] = model.TextBinding(c)
				continue
			}
		}
		if row, ok := keycode.ForName(kc); ok && row.Position == k.Position || noKey[kc] {
			continue
		}
		e := remap.Lost(r, "qmk.keycodeNotImported", fmt.Sprintf("/layers/0/%d", i), "board key %d (%s): %s is not a host press of targets.hostLayout nor the key's own keycode; the key gets no binding", i, k.Position, kc)
		e.Where.File = name
		if host == nil {
			e.Message += " (no host table is given: -host)"
		}
	}
	for n := 1; n < len(f.Layers); n++ {
		e := remap.Lost(r, "qmk.layerNotImported", fmt.Sprintf("/layers/%d", n), "layer %d is left out: only layer 0 is read", n)
		e.Where.File = name
	}
	l.Hardware = &model.Hardware{Layers: []*model.HardwareLayer{{Modifiers: []model.ModifierSet{{}}, Bindings: bindings}}}
	policy.Resolve(r, l, "qmk", nil)
	return l, r
}

// noKey are the keycodes that mean no key (KC_NO) or transparent (KC_TRNS), in QMK's spellings.
var noKey = map[string]bool{"KC_NO": true, "XXXXXXX": true, "KC_TRNS": true, "KC_TRANSPARENT": true, "_______": true}

// parsePress reads a keycode of the position table wrapped in modifier keycodes of targets/qmk.md §5, in any order:
// the host key and its modifiers.
func parsePress(kc string) (*model.HostStroke, bool) {
	mods := map[string]bool{}
	for {
		open := strings.IndexByte(kc, '(')
		if open < 0 || !strings.HasSuffix(kc, ")") {
			break
		}
		m, ok := wrappers[kc[:open]]
		if !ok || mods[m] {
			return nil, false
		}
		mods[m] = true
		kc = kc[open+1 : len(kc)-1]
	}
	row, ok := keycode.ForName(kc)
	if !ok || mods["alt"] && mods["altR"] {
		return nil, false
	}
	st := &model.HostStroke{Position: row.Position}
	for _, m := range model.HostModifiers {
		if mods[m] {
			st.Modifiers = append(st.Modifiers, m)
		}
	}
	return st, true
}

var wrappers = map[string]string{"LCTL": "ctrl", "RCTL": "ctrl", "LSFT": "shift", "RSFT": "shift", "LALT": "alt", "RALT": "altR",
	"LGUI": "gui", "RGUI": "gui"}

// pressKey is a press as a map key: the host key and its modifiers in a fixed order.
func pressKey(st *model.HostStroke) string {
	if st == nil {
		return ""
	}
	var b bytes.Buffer
	b.WriteString(st.Position)
	for _, m := range model.HostModifiers {
		for _, x := range st.Modifiers {
			if x == m {
				b.WriteString("+" + m)
			}
		}
	}
	return b.String()
}

func layoutRE(s string) bool {
	if !strings.HasPrefix(s, "LAYOUT") || len(s) > 247 {
		return false
	}
	rest := s[len("LAYOUT"):]
	if rest == "" {
		return true
	}
	if rest[0] != '_' || len(rest) < 2 {
		return false
	}
	for _, c := range rest[1:] {
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}

func keymapName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}
