package dofkbl

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/format/dof"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// writeNames are the names the writer gives the special keys that type nothing (the first name coverage/dof.md
// §3 lists), by position.
var writeNames = map[string]string{
	"ShiftLeft": "shft", "ShiftRight": "shft", "CapsLock": "cps", "ControlLeft": "ctrl", "ControlRight": "ctrl",
	"AltLeft": "alt", "AltRight": "alt", "MetaLeft": "meta", "MetaRight": "meta", "ContextMenu": "menu", "Fn": "fn",
	"Delete": "del",
}

var specialWrite = map[string]string{" ": "spc", "\t": "tb", "\r": "ret", "\b": "bsp", "\u001b": "esc"}

// reserved are the names a word must not be read as: every special key name, case ignored.
func reserved(s string) bool {
	low := strings.ToLower(s)
	return specials[low] != "" || modKeys[low] != nil || low == "rpt" || low == "repeat" || low == "\\~" || low == "\\*"
}

// dofLayer is a layer of the .dof file being written.
type dofLayer struct {
	name    string
	layer   *model.HardwareLayer
	path    string
	reaches []reach // how the layer is reached
}

// reach is a way to a layer: holding the positions that operate comp, in main or (shift) in shift.
type reach struct {
	comp  string
	shift bool
}

type exporter struct {
	l      *model.Layout
	t      *model.DofTarget
	r      *loss.Report
	said   map[string]bool
	labels map[string]bool // the magic labels of the magic group
	repeat bool            // the magic group has the repeat rules
}

func (ex *exporter) lost(kind, path string, detail map[string]any, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if ex.said[kind+path+msg] {
		return
	}
	ex.said[kind+path+msg] = true
	Lost(ex.r, kind, loss.Where{Path: path}, detail, "%s", msg)
}

func (ex *exporter) defaulted(rule, path string, value any, format string, args ...any) {
	ex.r.Append(loss.Entry{Class: loss.Defaulted, Severity: SeverityOf("dofDefault." + rule), Code: "dofDefault." + rule,
		Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

// ToDof writes a layout as a .dof file (coverage/dof.md, targets/dof.md), with the report of what the format cannot
// hold and of the default rules used, resolved under the layout's policies (targets.dof) and extra.
func ToDof(l *model.Layout, extra *model.OnLoss) (*dof.File, *loss.Report) {
	ex := &exporter{l: l, r: &loss.Report{}, said: map[string]bool{}, labels: map[string]bool{}}
	if l.Targets != nil && l.Targets.Dof != nil {
		ex.t = l.Targets.Dof
	} else {
		ex.t = &model.DofTarget{}
	}
	f := &dof.File{Name: l.Metadata.Name, HasName: true, Year: l.Metadata.Year, Description: l.Metadata.Description, Link: l.Metadata.URL}
	for _, a := range l.Metadata.Authors {
		f.Authors = append(f.Authors, a.Name)
	}
	MetadataDropped(ex.r, l.Metadata, "dof", "description", "authors", "year", "url")
	ex.general()
	var langs []string
	for k := range ex.t.Languages {
		langs = append(langs, k)
	}
	sort.Strings(langs)
	for _, k := range langs {
		f.Languages = append(f.Languages, dof.Language{Name: k, Weight: ex.t.Languages[k]})
	}
	board := ""
	switch t := ex.t; {
	case t.Board != nil && t.Board.Rows != nil:
		f.Board = &dof.Board{Rows: t.Board.Rows}
	case t.Board != nil:
		f.Board = &dof.Board{Name: t.Board.Name}
		board = t.Board.Name
	case t.BoardKeys != nil:
		f.Board = &dof.Board{Keys: t.BoardKeys}
	default:
		board = "ansi"
		f.Board = &dof.Board{Name: "ansi"}
		ex.defaulted("board", "/targets/dof/board", "ansi", "board: ansi (a row-staggered PC keyboard); targets.dof.board names another")
	}
	table := TableFor(board)
	anchor := Cell{}
	if board == "ansi" || board == "iso" {
		anchor = Cell{1, 1}
	}
	if a := ex.t.Anchor; len(a) == 2 {
		f.Anchor = &[2]int{a[0], a[1]}
		anchor = Cell{Row: a[1], Col: a[0]}
	}
	ex.magicGroup(f)
	layers := ex.layers()
	// operators: position -> the layer each reaches from main and from shift
	opMain, opShift := map[string]string{}, map[string]string{}
	operators := map[string][]string{}
	for c, cm := range ex.l.CustomModifiers {
		if cm.Kind == "held" {
			operators[c] = cm.Positions
		}
	}
	operators["altR"] = []string{"AltRight"}
	for _, d := range layers[2:] {
		for _, rc := range d.reaches {
			for _, p := range operators[rc.comp] {
				if rc.shift {
					opShift[p] = d.name
				} else {
					opMain[p] = d.name
				}
			}
		}
	}
	// the tokens of each layer, by position
	tokens := make([]map[string]string, len(layers))
	used := map[string]bool{}
	for i, d := range layers {
		tokens[i] = map[string]string{}
		if d.layer != nil {
			for _, p := range sortedKeys(d.layer.Bindings) {
				if _, op := opMain[p]; op {
					continue
				}
				tok, ok := ex.token(d.layer.Bindings[p], fmt.Sprintf("%s/bindings/%s", d.path, model.Escape(p)))
				if ok {
					tokens[i][p] = tok
					used[p] = true
				}
			}
		}
	}
	for p, name := range opMain {
		used[p] = true
		tokens[0][p] = "@" + name
		if n, ok := opShift[p]; ok {
			tokens[1][p] = "@" + n
		} else {
			tokens[1][p] = "*"
		}
		for i := 2; i < len(layers); i++ {
			tokens[i][p] = "*"
		}
	}
	// cells
	cellOf := map[string]Cell{}
	byCell := map[Cell]string{}
	defaulted := map[string]any{}
	spaceThumb := false // Space without a pin or table cell on a board with thumb cells: placed after the others
	for _, p := range sortedKeys(used) {
		var c Cell
		_, thumbs := table.CellOf("ThumbLeft1")
		if _, inTable := table.CellOf(p); p == "Space" && ex.t.Keys[p] == nil && !inTable && thumbs {
			spaceThumb = true
			continue
		}
		if pin := ex.t.Keys[p]; pin != nil {
			c = Cell{pin.Row, pin.Column}
		} else if bc, ok := table.CellOf(p); ok {
			c = Cell{bc.Row - anchor.Row, bc.Col - anchor.Col}
			if c.Row >= 0 && c.Col >= 0 {
				defaulted[p] = fmt.Sprintf("%d %d", c.Row, c.Col)
			}
		} else {
			ex.lost("dof.positionNotExpressible", "/positions/"+model.Escape(p), map[string]any{"position": p},
				"position %s has no cell in %s and no pin: left out", p, table.Name)
			ex.way("targets.dof.keys." + p + " = {\"row\": r, \"column\": c}")
			continue
		}
		if c.Row < 0 || c.Col < 0 {
			ex.lost("dof.positionNotExpressible", "/positions/"+model.Escape(p), map[string]any{"position": p},
				"position %s: its cell is outside the layers (above or left of the anchor [%d, %d]): left out", p, anchor.Col, anchor.Row)
			ex.way("targets.dof.anchor, or targets.dof.keys." + p)
			continue
		}
		if q, taken := byCell[c]; taken {
			ex.lost("dof.positionNotExpressible", "/positions/"+model.Escape(p), map[string]any{"position": p, "cell": []int{c.Row, c.Col}},
				"position %s has the cell %d %d of %s: left out", p, c.Row, c.Col, q)
			ex.way("targets.dof.keys." + p)
			continue
		}
		cellOf[p], byCell[c] = c, p
	}
	if spaceThumb {
		// rule cells: the first thumb cell, ThumbLeft1 … ThumbRight3, that no other position has (D330 reads it back)
		placed := false
		for _, t := range []string{"ThumbLeft1", "ThumbLeft2", "ThumbLeft3", "ThumbRight1", "ThumbRight2", "ThumbRight3"} {
			bc, _ := table.CellOf(t)
			c := Cell{bc.Row - anchor.Row, bc.Col - anchor.Col}
			if _, taken := byCell[c]; taken || c.Row < 0 || c.Col < 0 {
				continue
			}
			cellOf["Space"], byCell[c] = c, "Space"
			defaulted["Space"] = fmt.Sprintf("%d %d", c.Row, c.Col)
			placed = true
			break
		}
		if !placed {
			ex.lost("dof.positionNotExpressible", "/positions/Space", map[string]any{"position": "Space"}, "position Space: every thumb cell of %s is taken: left out", table.Name)
			ex.way("targets.dof.keys.Space")
		}
	}
	if len(defaulted) > 0 {
		ex.defaulted("cells", "/targets/dof/keys", defaulted, "cells of %d position(s) from %s (minus the anchor); targets.dof.keys pins them", len(defaulted), table.Name)
	}
	// the grid: rows as long as the longest any layer needs
	rowLen := map[int]int{}
	maxRow := 0
	for _, c := range cellOf {
		if c.Col+1 > rowLen[c.Row] {
			rowLen[c.Row] = c.Col + 1
		}
		if c.Row > maxRow {
			maxRow = c.Row
		}
	}
	if len(cellOf) == 0 {
		rowLen[0] = 1
	}
	at := func(r, c int) string {
		if p := byCell[Cell{r, c}]; p != "" {
			return p
		}
		return table.At(Cell{r + anchor.Row, c + anchor.Col})
	}
	for i, d := range layers {
		var rows []string
		for r := 0; r <= maxRow; r++ {
			n := rowLen[r]
			if n == 0 {
				rows = append(rows, "~")
				continue
			}
			cells := make([]string, n)
			for c := 0; c < n; c++ {
				p := at(r, c)
				if tok, ok := tokens[i][p]; ok && byCell[Cell{r, c}] == p {
					cells[c] = tok
				} else if s := writeNames[p]; s != "" {
					cells[c] = s
				} else {
					cells[c] = "~"
				}
			}
			rows = append(rows, strings.Join(cells, " "))
		}
		f.Layers = append(f.Layers, dof.Layer{Name: d.name, Rows: rows})
	}
	ex.fingering(f, board, table, anchor, maxRow, rowLen, at)
	policy.Resolve(ex.r, l, "dof", extra)
	return f, ex.r
}

func sortedKeys[V any](m map[string]V) []string {
	var s []string
	for k := range m {
		s = append(s, k)
	}
	sort.Strings(s)
	return s
}

// general reports what a .dof file has no place for at all.
func (ex *exporter) general() {
	l := ex.l
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		ex.lost("general.touchDropped", "/touch", nil, "touch layouts: a .dof file has none")
	}
	if len(l.Tests) > 0 {
		ex.lost("general.testsDropped", "/tests", nil, "tests: a .dof file has none")
	}
	if len(l.Extensions) > 0 {
		ex.lost("general.extensionDropped", "/extensions", nil, "extensions: a .dof file has none")
	}
	if l.Displays != nil && len(l.Displays.Entries) > 0 {
		ex.lost("general.displayDropped", "/displays", nil, "displays: a .dof file has none")
	}
	if len(l.DeadKeys) > 0 {
		ex.lost("dof.deadKeyDropped", "/deadKeys", nil, "deadKeys: a .dof file has no dead keys; keys that are dead keys are written as ~")
	}
}

// layers picks the dof layers (targets/dof.md §4): main, shift, then each layer reached by one component (from main)
// or by shift and one component (from shift), in file order; the others are reported.
func (ex *exporter) layers() []dofLayer {
	out := []dofLayer{{name: "main"}, {name: "shift"}}
	l := ex.l
	if l.Hardware == nil {
		return out
	}
	held := func(c string) bool {
		if c == "altR" {
			return true
		}
		cm := l.CustomModifiers[c]
		return cm != nil && cm.Kind == "held"
	}
	// the components whose layer without shift exists: a shift layer is reached only through it
	plain := map[string]bool{}
	for _, ly := range l.Hardware.Layers {
		for _, s := range ly.Modifiers {
			if len(s) == 1 && held(s[0]) {
				plain[s[0]] = true
			}
		}
	}
	taken := map[string]bool{"main": true, "shift": true}
	seen := map[reach]bool{}
	for i, ly := range l.Hardware.Layers {
		path := fmt.Sprintf("/hardware/layers/%d", i)
		d := dofLayer{layer: ly, path: path}
		for _, s := range ly.Modifiers {
			var r reach
			switch {
			case len(s) == 0 && out[0].layer == nil:
				out[0].layer, out[0].path = ly, path
				continue
			case len(s) == 1 && s[0] == "shift" && out[1].layer == nil:
				out[1].layer, out[1].path = ly, path
				continue
			case len(s) == 1 && held(s[0]):
				r = reach{s[0], false}
			case len(s) == 2 && s[0] == "shift" && held(s[1]) && plain[s[1]]:
				r = reach{s[1], true}
			case len(s) == 2 && s[1] == "shift" && held(s[0]) && plain[s[0]]:
				r = reach{s[0], true}
			default:
				ex.lost("dof.layerNotExpressible", path, map[string]any{"modifiers": s},
					"layer %s with the modifiers %v: a .dof layer is main, shift, or reached by one held layer key (or AltRight), alone or with shift when the layer key alone reaches a layer too: left out", ly.ID, []string(s))
				continue
			}
			if !seen[r] {
				seen[r] = true
				d.reaches = append(d.reaches, r)
			}
		}
		if len(d.reaches) == 0 {
			continue
		}
		id := ly.ID
		if id == "" || taken[id] || strings.ContainsFunc(id, unicode.IsSpace) || strings.HasPrefix(id, "@") {
			name := d.reaches[0].comp
			if d.reaches[0].shift {
				name += "-shift"
			}
			for taken[name] {
				name += "-"
			}
			ex.defaulted("layerNames", path+"/id", name, "layer %s: dof name %q from its modifiers; hardware.layers[].id names it", ly.ID, name)
			id = name
		}
		taken[id] = true
		d.name = id
		out = append(out, d)
	}
	return out
}

// token writes a binding as a .dof key; ok false: nothing to write (~).
func (ex *exporter) token(b *model.Binding, path string) (string, bool) {
	kind, s := OutputOf(ex.l, b)
	switch kind {
	case OutNone:
		return "", false
	case OutDead:
		ex.lost("dof.deadKeyDropped", path, nil, "a dead key: written as ~")
		return "", false
	case OutOther:
		ex.lost("dof.outputNotExpressible", path, nil, "an output with variables, markers other than magic keys, or CodeUnits: written as ~")
		return "", false
	case OutMarker:
		if s == "repeat" && ex.repeat {
			return "rpt", true
		}
		if ex.labels[s] {
			return "&" + s, true
		}
		ex.lost("dof.outputNotExpressible", path, map[string]any{"marker": s}, "marker %q is not a magic key of the magic group (coverage/dof.md §4): written as ~", s)
		return "", false
	}
	if w, ok := specialWrite[s]; ok {
		return w, true
	}
	if strings.ContainsFunc(s, unicode.IsSpace) {
		ex.lost("dof.outputNotExpressible", path, map[string]any{"text": s}, "text %q holds white space: written as ~", s)
		return "", false
	}
	if utf8.RuneCountInString(s) == 1 {
		if s == "~" || s == "*" {
			return "\\" + s, true
		}
		return s, true
	}
	if reserved(s) || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "&") ||
		strings.HasPrefix(s, "\\#") || strings.HasPrefix(s, "\\@") || strings.HasPrefix(s, "\\&") {
		return "#" + s, true
	}
	return s, true
}

var (
	ruleRE     = regexp.MustCompile(`^((?:[A-Za-z0-9]|\\u\{[0-9A-Fa-f]{1,6}\})*)\\m\{([^{}\\]+)\}$`)
	repeatRE   = regexp.MustCompile(`^\(\[((?:[A-Za-z0-9]|\\u\{[0-9A-Fa-f]{1,6}\})+)\]\)\\m\{repeat\}$`)
	plainEscRE = regexp.MustCompile(`^(?:[A-Za-z0-9]|\\u\{[0-9A-Fa-f]{1,6}\})*$`)
)

// magicGroup reads the magic group (coverage/dof.md §4): the first group of transforms.simple, when it has a
// transform of that form; its other transforms and every other group are reported.
func (ex *exporter) magicGroup(f *dof.File) {
	tr := ex.l.Transforms
	if tr == nil {
		return
	}
	start := 0
	if len(tr.Simple) > 0 {
		g := tr.Simple[0]
		var magic []dof.Magic
		idx := map[string]int{}
		var rest []int
		found := false
		for i, t := range g.Transforms {
			to := ""
			if t.To != nil {
				to = *t.To
			}
			if m := repeatRE.FindStringSubmatch(t.From); m != nil && to == "$1$1" {
				ex.repeat, found = true, true
				continue
			}
			if m := ruleRE.FindStringSubmatch(t.From); m != nil && MarkerOK(m[2]) || m != nil && m[2] == "repeat" {
				lead, label := m[1], m[2]
				if label == "repeat" {
					if t.To == nil && lead == "" {
						found = true
						continue
					}
					rest = append(rest, i)
					continue
				}
				if t.To == nil && lead == "" {
					found = true
					if _, ok := idx[label]; !ok {
						idx[label] = len(magic)
						magic = append(magic, dof.Magic{Label: label})
					}
					continue
				}
				if t.To != nil && strings.HasPrefix(to, lead) && plainEscRE.MatchString(to[len(lead):]) {
					found = true
					if _, ok := idx[label]; !ok {
						idx[label] = len(magic)
						magic = append(magic, dof.Magic{Label: label})
					}
					leading, _ := Unescape(lead)
					out, _ := Unescape(to[len(lead):])
					magic[idx[label]].Rules = append(magic[idx[label]].Rules, dof.Rule{Leading: leading, Output: out})
					continue
				}
			}
			rest = append(rest, i)
		}
		if found {
			start = 1
			sort.SliceStable(magic, func(i, j int) bool { return magic[i].Label < magic[j].Label })
			for _, m := range magic {
				ex.labels[m.Label] = true
				if len(m.Rules) > 0 {
					f.Magic = append(f.Magic, m)
				}
			}
			for _, i := range rest {
				ex.lost("dof.transformNotExpressible", fmt.Sprintf("/transforms/simple/0/transforms/%d", i), nil,
					"a transform of the magic group that is not a magic or repeat rule (coverage/dof.md §4): left out")
			}
			if len(g.Reorders) > 0 {
				ex.lost("dof.transformNotExpressible", "/transforms/simple/0/reorders", nil, "reorders: a .dof file has none; left out")
			}
		}
	}
	for i := start; i < len(tr.Simple); i++ {
		ex.lost("dof.transformNotExpressible", fmt.Sprintf("/transforms/simple/%d", i), nil,
			"a transform group other than the magic group (coverage/dof.md §4): left out")
	}
	if len(tr.Backspace) > 0 {
		ex.lost("dof.transformNotExpressible", "/transforms/backspace", nil, "backspace transforms: a .dof file has none; left out")
	}
}

// fingering writes targets.dof.fingering, or the fingers cell by cell when a position has one or the board has no
// named fingering in libdof (targets/dof.md §3).
func (ex *exporter) fingering(f *dof.File, board string, table *Table, anchor Cell, maxRow int, rowLen map[int]int, at func(r, c int) string) {
	if ex.t.Fingering != "" {
		f.Fingering = &dof.Fingering{Name: ex.t.Fingering}
		return
	}
	hasFinger := false
	for _, p := range ex.l.Positions {
		if p.Finger != "" {
			hasFinger = true
		}
	}
	if !hasFinger && (board == "ansi" || board == "iso" || board == "ortho" || board == "colstag") {
		return
	}
	defaulted := map[string]any{}
	var rows []string
	for r := 0; r <= maxRow; r++ {
		n := rowLen[r]
		if n == 0 {
			n = 1
		}
		cells := make([]string, n)
		for c := 0; c < n; c++ {
			p := at(r, c)
			var fi string
			if pos := ex.l.Positions[p]; pos != nil && pos.Finger != "" {
				fi = pos.Finger
			} else {
				fi = ruleFinger(table, p, c, n)
				if p == "" {
					p = fmt.Sprintf("DofR%dC%d", r, c)
				}
				defaulted[p] = fi
			}
			cells[c] = fi
		}
		rows = append(rows, strings.Join(cells, " "))
	}
	if len(defaulted) > 0 {
		ex.defaulted("finger", "/positions", defaulted, "fingers of %d cell(s) from %s; positions.<p>.finger sets them", len(defaulted), table.Name)
	}
	f.Fingering = &dof.Fingering{Rows: rows}
}

// ruleFinger is rule finger: the table's finger column, LT/RT for thumb positions; a cell the table does not know
// takes the index finger of its half of the row.
func ruleFinger(table *Table, p string, col, n int) string {
	switch {
	case strings.HasPrefix(p, "ThumbLeft"):
		return "LT"
	case strings.HasPrefix(p, "ThumbRight"):
		return "RT"
	}
	if fi := table.Finger(p); fi != "" {
		return fi
	}
	if col < (n+1)/2 {
		return "LI"
	}
	return "RI"
}

// way gives the last entry its way through in the file (policy.Way): member, and "the position is left out" when
// the kind is accepted.
func (ex *exporter) way(member string) {
	if n := len(ex.r.Entries); n > 0 {
		policy.Way(&ex.r.Entries[n-1], "dof", member, "the position is left out")
	}
}
