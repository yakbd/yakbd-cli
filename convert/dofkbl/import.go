package dofkbl

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/format/dof"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// specials are the special keys of coverage/dof.md §3 that type text, by every name libdof reads (lower case).
var specials = map[string]string{
	"spc": " ", "space": " ", "tb": "\t", "tab": "\t",
	"ret": "\r", "enter": "\r", "return": "\r", "ent": "\r", "rt": "\r",
	"bsp": "\b", "backspace": "\b", "bksp": "\b", "bcsp": "\b", "esc": "\u001b",
}

// modKeys are the special keys that type nothing, by every name libdof reads, with the positions they stand for.
var modKeys = map[string][]string{}

func init() {
	for names, pos := range map[string][]string{
		"shift shft sft st":            {"ShiftLeft", "ShiftRight"},
		"caps cps cp":                  {"CapsLock"},
		"ctrl ctl ct":                  {"ControlLeft", "ControlRight"},
		"alt lalt ralt lt":             {"AltLeft", "AltRight"},
		"meta mta met mt super sup sp": {"MetaLeft", "MetaRight"},
		"menu mnu mn":                  {"ContextMenu"},
		"fn":                           {"Fn"},
		"del":                          {"Delete"},
	} {
		for _, n := range strings.Fields(names) {
			modKeys[n] = pos
		}
	}
}

// key is one cell of a layer as libdof reads it.
type key struct {
	kind  int    // keyNone, keyTrans, keyText, keyMod, keyLayer, keyMagic, keyRepeat
	text  string // keyText: the text; keyLayer, keyMagic: the label; keyMod: the name
	token string
}

const (
	keyNone = iota
	keyTrans
	keyText
	keyMod
	keyLayer
	keyMagic
	keyRepeat
)

func readKey(tok string) key {
	k := key{token: tok}
	if utf8.RuneCountInString(tok) == 1 {
		switch tok {
		case "~":
			k.kind = keyNone
		case "*":
			k.kind = keyTrans
		case " ":
			k.kind, k.text = keyText, " "
		case "\n":
			k.kind, k.text = keyText, "\r"
		case "\t":
			k.kind, k.text = keyText, "\t"
		default:
			k.kind, k.text = keyText, tok
		}
		return k
	}
	low := strings.ToLower(tok)
	switch {
	case low == "\\~" || low == "\\*":
		k.kind, k.text = keyText, tok[1:]
	case low == "repeat" || low == "rpt":
		k.kind = keyRepeat
	case specials[low] != "":
		k.kind, k.text = keyText, specials[low]
	case modKeys[low] != nil:
		k.kind, k.text = keyMod, low
	case strings.HasPrefix(tok, "@"):
		k.kind, k.text = keyLayer, tok[1:]
	case strings.HasPrefix(tok, "&"):
		k.kind, k.text = keyMagic, tok[1:]
	case strings.HasPrefix(tok, "#") || strings.HasPrefix(tok, "\\#") || strings.HasPrefix(tok, "\\@") || strings.HasPrefix(tok, "\\&"):
		_, n := utf8.DecodeRuneInString(tok)
		k.kind, k.text = keyText, tok[n:]
	default:
		k.kind, k.text = keyText, tok
	}
	return k
}

var componentRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,31}$`)

// LayerNameOK reports whether a dof layer name other than main and shift can be a custom modifier component: the
// pattern of SPEC §2.5, not a built-in one.
func LayerNameOK(name string) bool { return componentRE.MatchString(name) && !model.Builtin[name] }

type importer struct {
	f      *dof.File
	r      *loss.Report
	l      *model.Layout
	file   string
	table  *Table
	anchor Cell
	pins   map[string]*model.DofCell
	space  *Cell // the layer cell of the thumb that becomes Space (thumbSpace), or nil
}

// FromDof imports a .dof file (coverage/dof.md). name is the file's name, for provenance and messages.
func FromDof(f *dof.File, name string) (*model.Layout, *loss.Report) {
	base := filepath.Base(name)
	im := &importer{f: f, r: &loss.Report{}, file: base, pins: map[string]*model.DofCell{}}
	l := &model.Layout{Kbl: model.FormatVersion, Positions: map[string]*model.Position{}}
	im.l = l
	im.metadata(base)
	im.target()
	im.thumbSpace()
	im.layers()
	if len(l.Positions) == 0 {
		l.Positions = nil
	}
	if len(im.pins) > 0 {
		l.Targets.Dof.Keys = im.pins
	}
	if f.Combos {
		Lost(im.r, "dof.comboDropped", im.at("/combos"), nil, "combos (keys pressed together): left out; .kbl.json has no keys pressed together")
	}
	l.Kbl = l.MinFormatVersion()
	return l, im.r
}

func (im *importer) at(path string) loss.Where { return loss.Where{File: im.file, Path: path} }

func (im *importer) metadata(base string) {
	f, m := im.f, &im.l.Metadata
	m.Name = f.Name
	if !f.HasName || strings.TrimSpace(f.Name) == "" {
		m.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	m.ID = Slug(m.Name, "dof")
	m.Description = f.Description
	for _, a := range f.Authors {
		m.Authors = append(m.Authors, model.Author{Name: a})
	}
	m.Year = f.Year
	m.URL = f.Link
	m.Provenance = &model.Provenance{Source: base, Format: "dof"}
}

func (im *importer) target() {
	f := im.f
	t := &model.DofTarget{}
	board := "ansi"
	if b := f.Board; b != nil {
		switch {
		case b.Keys != nil:
			t.BoardKeys = b.Keys
			board = ""
		case b.Rows != nil:
			t.Board = &model.DofBoard{Rows: b.Rows}
			board = ""
		default:
			t.Board = &model.DofBoard{Name: b.Name}
			board = b.Name
		}
	}
	im.table = TableFor(board)
	if board == "ansi" || board == "iso" {
		im.anchor = Cell{1, 1}
	}
	if f.Anchor != nil {
		t.Anchor = []int{f.Anchor[0], f.Anchor[1]}
		im.anchor = Cell{Row: f.Anchor[1], Col: f.Anchor[0]}
	}
	if fg := f.Fingering; fg != nil && fg.Rows == nil {
		t.Fingering = fg.Name
	}
	if len(f.Languages) > 0 {
		t.Languages = map[string]int64{}
		for _, l := range f.Languages {
			t.Languages[l.Name] = l.Weight
		}
	}
	im.l.Targets = &model.Targets{Dof: t}
}

// thumbSpace finds the thumb cell that becomes Space (rule cells, targets/dof.md §2): the first of ThumbLeft1 …
// ThumbLeft3, ThumbRight1 … ThumbRight3 whose main key types a space. It is reported as dofDefault.cells.
func (im *importer) thumbSpace() {
	main := im.f.Layer("main")
	if main == nil {
		return
	}
	best, bestRank := "", 0
	var at Cell
	for r, row := range main.Rows {
		for c, tok := range dof.Cells(row) {
			if r > 255 || c > 255 {
				continue
			}
			p := im.table.At(Cell{r + im.anchor.Row, c + im.anchor.Col})
			k := readKey(tok)
			rank := ThumbRank(p)
			if rank == 0 || k.kind != keyText || k.text != " " {
				continue
			}
			if best == "" || rank < bestRank {
				best, bestRank, at = p, rank, Cell{r, c}
			}
		}
	}
	if best == "" {
		return
	}
	im.space = &at
	im.pins["Space"] = &model.DofCell{Row: at.Row, Column: at.Col}
	im.r.Append(loss.Entry{Class: loss.Defaulted, Severity: SeverityOf("dofDefault.cells"), Code: "dofDefault.cells",
		Where: im.at(fmt.Sprintf("/layers/main/%d", at.Row)), Detail: map[string]any{"value": map[string]any{"Space": fmt.Sprintf("%d %d", at.Row, at.Col)}},
		Message: fmt.Sprintf("the thumb cell %d %d types a space: position Space (not %s), pinned in targets.dof.keys.Space", at.Row, at.Col, best)})
}

// ThumbRank orders the thumb positions ThumbLeft<n> (n) before ThumbRight<n> (100+n); 0 for any other position.
func ThumbRank(p string) int {
	for i, pre := range []string{"ThumbLeft", "ThumbRight"} {
		if strings.HasPrefix(p, pre) {
			if n, err := strconv.Atoi(p[len(pre):]); err == nil && n > 0 {
				return i*100 + n
			}
		}
	}
	return 0
}

// cellPosition is the position of layer cell (r, c), without a pin: see position.
func (im *importer) cellPosition(r, c int) string {
	if im.space != nil && *im.space == (Cell{r, c}) {
		return "Space"
	}
	if p := im.table.At(Cell{r + im.anchor.Row, c + im.anchor.Col}); p != "" {
		return p
	}
	return fmt.Sprintf("DofR%dC%d", r, c)
}

// position returns the position of layer cell (r, c) (targets/dof.md §2): Space for the thumb cell of thumbSpace,
// the table's position at the board cell, or DofR<r>C<c> with its pin.
func (im *importer) position(r, c int) string {
	p := im.cellPosition(r, c)
	if !strings.HasPrefix(p, "DofR") {
		return p
	}
	if r <= 255 && c <= 255 {
		im.pins[p] = &model.DofCell{Row: r, Column: c}
	}
	return p
}

// cell is one key of a layer at its position.
type cell struct {
	pos  string
	key  key
	path string
}

func (im *importer) cells(l *dof.Layer) []cell {
	var out []cell
	for r, row := range l.Rows {
		for c, tok := range dof.Cells(row) {
			if r > 255 || c > 255 {
				continue
			}
			out = append(out, cell{im.position(r, c), readKey(tok), fmt.Sprintf("/layers/%s/%d", l.Name, r)})
		}
	}
	return out
}

func (im *importer) layers() {
	f, l := im.f, im.l
	main := f.Layer("main")
	mainCells := im.cells(main)
	mainKey := map[string]key{}
	for _, c := range mainCells {
		if _, seen := mainKey[c.pos]; !seen {
			mainKey[c.pos] = c.key
		}
	}
	names := map[string]bool{}
	for _, ly := range f.Layers {
		if ly.Name != "main" && ly.Name != "shift" && LayerNameOK(ly.Name) {
			names[ly.Name] = true
		}
	}
	// the sets of each layer and the positions that operate each component
	sets := map[string][]model.ModifierSet{}
	operates := map[string]bool{}
	custom := map[string][]string{}
	setOf := map[string]model.ModifierSet{} // position -> the set its main key reaches
	for _, c := range mainCells {
		if c.key.kind != keyLayer {
			continue
		}
		x := c.key.text
		if !names[x] {
			Lost(im.r, "dof.layerKeyDropped", im.at(c.path), map[string]any{"position": c.pos, "key": c.key.token},
				"layer key %q on %s: no layer %q this format can hold; left out", c.key.token, c.pos, x)
			continue
		}
		operates[c.pos] = true
		if c.pos == "AltRight" {
			addSet(sets, x, model.ModifierSet{"altR"})
			setOf[c.pos] = model.ModifierSet{"altR"}
		} else {
			if !contains(custom[x], c.pos) {
				custom[x] = append(custom[x], c.pos)
			}
			addSet(sets, x, model.ModifierSet{x})
			setOf[c.pos] = model.ModifierSet{x}
		}
	}
	shift := f.Layer("shift")
	var shiftCells []cell
	if shift != nil {
		shiftCells = im.cells(shift)
		for _, c := range shiftCells {
			if c.key.kind != keyLayer {
				continue
			}
			y := c.key.text
			if s, ok := setOf[c.pos]; ok && names[y] {
				addSet(sets, y, append(model.ModifierSet{"shift"}, s...))
				continue
			}
			Lost(im.r, "dof.layerKeyDropped", im.at(c.path), map[string]any{"position": c.pos, "key": c.key.token},
				"layer key %q on %s in layer shift: only a position whose main key is a layer key reaches a layer from shift; left out", c.key.token, c.pos)
		}
	}
	for _, ly := range f.Layers {
		if ly.Name == "main" || ly.Name == "shift" {
			continue
		}
		if !names[ly.Name] {
			Lost(im.r, "dof.layerDropped", im.at("/layers/"+ly.Name), map[string]any{"layer": ly.Name},
				"layer %q: its name is not a modifier component name (a letter, then up to 31 letters and digits; not a built-in one such as shift or alt); left out", ly.Name)
		} else if len(sets[ly.Name]) == 0 {
			Lost(im.r, "dof.layerDropped", im.at("/layers/"+ly.Name), map[string]any{"layer": ly.Name},
				"layer %q: no layer key @%s in main reaches it; left out", ly.Name, ly.Name)
		}
	}
	// the magic labels that become markers
	magicOK := map[string]bool{}
	for _, m := range f.Magic {
		if MarkerOK(m.Label) {
			magicOK[m.Label] = true
		} else {
			Lost(im.r, "dof.layerKeyDropped", im.at("/magic/"+m.Label), map[string]any{"label": m.Label},
				"magic key %q: its label cannot be a marker id (no white space, comma, braces or backslash; not repeat); left out with its keys", m.Label)
		}
	}
	usedMagic := map[string]bool{}
	repeat := false
	// bind turns the cells of a layer into bindings
	bind := func(name string, cells []cell, isMain bool) map[string]*model.Binding {
		out := map[string]*model.Binding{}
		for _, c := range cells {
			if _, done := out[c.pos]; done {
				continue
			}
			var b *model.Binding
			k := c.key
			if k.kind == keyTrans {
				if isMain {
					continue
				}
				k = mainKey[c.pos]
			}
			switch k.kind {
			case keyText:
				b = model.TextBinding(k.text)
			case keyMod:
				if !contains(modKeys[k.text], c.pos) {
					Lost(im.r, "dof.specialKeyDropped", im.at(c.path), map[string]any{"position": c.pos, "key": k.token},
						"special key %q on %s, which is not that key: left out", k.token, c.pos)
				}
			case keyLayer:
				if !isMain && name != "shift" && c.key.kind != keyTrans {
					Lost(im.r, "dof.layerKeyDropped", im.at(c.path), map[string]any{"position": c.pos, "key": k.token},
						"layer key %q on %s in layer %s: a layer is reached from main or shift only; left out", k.token, c.pos, name)
				}
			case keyMagic:
				if magicOK[k.text] || (MarkerOK(k.text) && !hasMagic(f, k.text)) {
					b = &model.Binding{Kind: model.BindOutput, Output: model.MarkedText{Items: []model.MarkedItem{{Marker: k.text}}}}
					usedMagic[k.text] = true
				} else if !hasMagic(f, k.text) {
					Lost(im.r, "dof.layerKeyDropped", im.at(c.path), map[string]any{"position": c.pos, "key": k.token},
						"magic key %q on %s: its label cannot be a marker id; left out", k.token, c.pos)
				}
			case keyRepeat:
				b = &model.Binding{Kind: model.BindOutput, Output: model.MarkedText{Items: []model.MarkedItem{{Marker: "repeat"}}}}
				repeat = true
			}
			if b == nil {
				continue
			}
			if operates[c.pos] {
				Lost(im.r, "dof.layerKeyDropped", im.at(c.path), map[string]any{"position": c.pos, "key": k.token},
					"%q on %s in layer %s: the position operates a layer; left out", k.token, c.pos, name)
				continue
			}
			out[c.pos] = b
		}
		return out
	}
	hw := &model.Hardware{}
	hw.Layers = append(hw.Layers, &model.HardwareLayer{ID: "main", Modifiers: []model.ModifierSet{{}}, Bindings: bind("main", mainCells, true)})
	if shift != nil {
		hw.Layers = append(hw.Layers, &model.HardwareLayer{ID: "shift", Modifiers: []model.ModifierSet{{"shift"}}, Bindings: bind("shift", shiftCells, false)})
	} else {
		sb := map[string]*model.Binding{}
		for p, b := range hw.Layers[0].Bindings {
			sb[p] = ImpliedShift(b)
		}
		hw.Layers = append(hw.Layers, &model.HardwareLayer{ID: "shift", Modifiers: []model.ModifierSet{{"shift"}}, Bindings: sb})
	}
	for i := range f.Layers {
		ly := &f.Layers[i]
		if ly.Name == "main" || ly.Name == "shift" || !names[ly.Name] || len(sets[ly.Name]) == 0 {
			continue
		}
		hw.Layers = append(hw.Layers, &model.HardwareLayer{ID: ly.Name, Modifiers: sets[ly.Name], Bindings: bind(ly.Name, im.cells(ly), false)})
	}
	l.Hardware = hw
	if len(custom) > 0 {
		l.CustomModifiers = map[string]*model.CustomModifier{}
		for x, ps := range custom {
			if len(sets[x]) > 0 {
				l.CustomModifiers[x] = &model.CustomModifier{Kind: "held", Positions: ps}
			}
		}
	}
	// positions: every bound one and every one that operates a layer
	for _, ly := range hw.Layers {
		for p := range ly.Bindings {
			im.addPosition(p)
		}
	}
	for p := range operates {
		im.addPosition(p)
	}
	for p := range im.pins {
		if l.Positions[p] == nil {
			delete(im.pins, p)
		}
	}
	im.fingering()
	im.magic(usedMagic, repeat)
}

func hasMagic(f *dof.File, label string) bool {
	for _, m := range f.Magic {
		if m.Label == label {
			return true
		}
	}
	return false
}

func addSet(sets map[string][]model.ModifierSet, layer string, s model.ModifierSet) {
	for _, x := range sets[layer] {
		if strings.Join(x, " ") == strings.Join(s, " ") {
			return
		}
	}
	sets[layer] = append(sets[layer], s)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (im *importer) addPosition(p string) {
	if im.l.Positions[p] == nil {
		im.l.Positions[p] = &model.Position{ScanCode: model.ScanCodeOf(p)}
	}
}

// fingering gives positions their finger from a fingering given cell by cell (targets/dof.md §3).
func (im *importer) fingering() {
	fg := im.f.Fingering
	if fg == nil || fg.Rows == nil {
		return
	}
	bad := 0
	for r, row := range fg.Rows {
		for c, tok := range dof.Cells(row) {
			if r > 255 || c > 255 {
				continue
			}
			fi, ok := FingerOf(tok)
			if !ok {
				bad++
				continue
			}
			p := im.cellPosition(r, c)
			if pos := im.l.Positions[p]; pos != nil {
				pos.Finger = fi
			}
		}
	}
	if bad > 0 {
		Lost(im.r, "dof.memberDropped", im.at("/fingering"), map[string]any{"member": "fingering", "cells": bad},
			"fingering: %d cell(s) that are not a finger (LP … RP or 0 … 9): left out", bad)
	}
}

// magic writes the magic group (coverage/dof.md §4).
func (im *importer) magic(used map[string]bool, repeat bool) {
	var group []model.Transform
	labels := map[string]bool{}
	for k := range used {
		labels[k] = true
	}
	for _, m := range im.f.Magic {
		if MarkerOK(m.Label) {
			labels[m.Label] = true
		}
	}
	var sorted []string
	for k := range labels {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, label := range sorted {
		var rules []dof.Rule
		for _, m := range im.f.Magic {
			if m.Label == label {
				rules = m.Rules
			}
		}
		rules = append([]dof.Rule(nil), rules...)
		sort.SliceStable(rules, func(i, j int) bool {
			li, lj := utf8.RuneCountInString(rules[i].Leading), utf8.RuneCountInString(rules[j].Leading)
			if li != lj {
				return li > lj
			}
			return rules[i].Leading < rules[j].Leading
		})
		for _, r := range rules {
			to := Escape(r.Leading) + Escape(r.Output)
			group = append(group, model.Transform{From: Escape(r.Leading) + `\m{` + label + `}`, To: &to})
		}
		group = append(group, model.Transform{From: `\m{` + label + `}`})
	}
	if repeat {
		chars := map[rune]bool{}
		for _, ly := range im.l.Hardware.Layers {
			for _, b := range ly.Bindings {
				if b.Kind == model.BindText && utf8.RuneCountInString(b.Text) == 1 {
					r, _ := utf8.DecodeRuneInString(b.Text)
					chars[r] = true
				}
			}
		}
		var rs []rune
		for r := range chars {
			rs = append(rs, r)
		}
		sort.Slice(rs, func(i, j int) bool { return rs[i] < rs[j] })
		if len(rs) > 0 {
			to := "$1$1"
			group = append(group, model.Transform{From: "([" + Escape(string(rs)) + `])\m{repeat}`, To: &to})
		}
		group = append(group, model.Transform{From: `\m{repeat}`})
	}
	if len(group) > 0 {
		im.l.Transforms = &model.Transforms{Simple: []*model.TransformGroup{{Transforms: group}}}
	}
}
