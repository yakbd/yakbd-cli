package aklkbl

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/convert/dofkbl"
	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

type exporter struct {
	l    *model.Layout
	t    *model.AklTarget
	r    *loss.Report
	said map[string]bool
}

func (ex *exporter) lost(kind, path string, detail map[string]any, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if ex.said[kind+path+msg] {
		return
	}
	ex.said[kind+path+msg] = true
	dofkbl.Lost(ex.r, kind, loss.Where{Path: path}, detail, "%s", msg)
}

func (ex *exporter) defaulted(rule, path string, value any, format string, args ...any) {
	ex.r.Append(loss.Entry{Class: loss.Defaulted, Severity: dofkbl.SeverityOf("aklDefault." + rule), Code: "aklDefault." + rule,
		Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

var defaultBoard = func() *akl.Board {
	z, q, sa := 0.0, true, false
	return &akl.Board{AlphaTopRow: &z, IsRowStaggered: &q, MirrorLeftRowStagger: &sa, RowOrColumnStagger: []float64{0, 0.25, 0.75}, SplitAngle: &z}
}

// ToAkl writes a layout as an akl.gg layout .jsonc file (coverage/akl.md, targets/akl.md), with the report of what
// the format cannot hold and of the default rules used, resolved under the layout's policies (targets.akl) and extra.
func ToAkl(l *model.Layout, extra *model.OnLoss) (*akl.File, *loss.Report) {
	ex := &exporter{l: l, r: &loss.Report{}, said: map[string]bool{}}
	if l.Targets != nil && l.Targets.Akl != nil {
		ex.t = l.Targets.Akl
	} else {
		ex.t = &model.AklTarget{}
	}
	f := &akl.File{}
	ex.general()
	if b := ex.t.Board; b != nil {
		f.Board = &akl.Board{AlphaTopRow: b.AlphaTopRow, IsRowStaggered: b.IsRowStaggered, MirrorLeftRowStagger: b.MirrorLeftRowStagger,
			RowOrColumnStagger: b.RowOrColumnStagger, SplitAngle: b.SplitAngle}
	} else {
		f.Board = defaultBoard()
		ex.defaulted("board", "/targets/akl/board", map[string]any{"alphaTopRow": 0, "isRowStaggered": true, "mirrorLeftRowStagger": false,
			"rowOrColumnStagger": []float64{0, 0.25, 0.75}, "splitAngle": 0}, "board: a row-staggered PC keyboard; targets.akl.board describes another")
	}
	// the [] layer
	var base *model.HardwareLayer
	basePath := ""
	if hw := l.Hardware; hw != nil {
		for i, ly := range hw.Layers {
			path := fmt.Sprintf("/hardware/layers/%d", i)
			isBase := false
			for _, s := range ly.Modifiers {
				if len(s) == 0 && base == nil {
					isBase = true
				}
			}
			if isBase {
				base, basePath = ly, path
				continue
			}
			if len(ly.Modifiers) == 1 && len(ly.Modifiers[0]) == 1 && ly.Modifiers[0][0] == "shift" && ex.impliedShift(base, ly) {
				continue
			}
			ex.lost("akl.layerDropped", path, map[string]any{"layer": ly.ID},
				"layer %s: an akl.gg layout file has the base layer only (and the implied shift layer): left out", ly.ID)
		}
	}
	// tokens by position
	tok := map[string]string{}
	owner := map[string]string{} // character -> the position that types it
	if base != nil {
		for _, p := range sortedKeys(base.Bindings) {
			path := basePath + "/bindings/" + model.Escape(p)
			kind, s := dofkbl.OutputOf(l, base.Bindings[p])
			switch kind {
			case dofkbl.OutNone:
				continue
			case dofkbl.OutDead:
				ex.lost("akl.deadKeyDropped", path, nil, "a dead key: written as skip")
				continue
			case dofkbl.OutText:
				if s == " " {
					tok[p] = "space"
					continue
				}
				if utf8.RuneCountInString(s) == 1 && !unicode.IsSpace([]rune(s)[0]) && s != "␣" {
					if q, dup := owner[s]; dup {
						ex.lost("akl.duplicateOutput", path, map[string]any{"text": s, "position": q},
							"%q is typed by %s too (akl.gg refuses a layout with a character twice): written as skip", s, q)
						continue
					}
					owner[s] = p
					tok[p] = s
					continue
				}
			}
			ex.lost("akl.outputNotExpressible", path, nil, "an output that is not one character: written as skip")
		}
	}
	// cells
	cells := map[string]Cell{}
	by := map[Cell]string{}
	defaulted := map[string]any{}
	spaceThumb := false // Space without a pin or table cell: placed on a thumb after the others
	for _, p := range sortedKeys(tok) {
		var c Cell
		if _, inTable := tableCell(p); p == "Space" && ex.t.Keys[p] == nil && !inTable {
			spaceThumb = true
			continue
		}
		if pin := ex.t.Keys[p]; pin != nil {
			c = Cell{pin.Row, pin.Column}
		} else if tc, ok := tableCell(p); ok {
			c = tc
			defaulted[p] = c.Row + " " + strconv.Itoa(c.Col)
		} else {
			ex.lost("akl.positionNotExpressible", "/positions/"+model.Escape(p), map[string]any{"position": p},
				"position %s has no cell in akl-default-cell.tsv and no pin: left out", p)
			ex.way("targets.akl.keys." + p + " = {\"row\": \"home\", \"column\": c}")
			continue
		}
		if q, taken := by[c]; taken {
			ex.lost("akl.positionNotExpressible", "/positions/"+model.Escape(p), map[string]any{"position": p},
				"position %s has the cell %s %d of %s: left out", p, c.Row, c.Col, q)
			ex.way("targets.akl.keys." + p)
			continue
		}
		cells[p], by[c] = c, p
	}
	if spaceThumb {
		// rule cells: the first leftThumb cell that no other position has (D330 reads it back as Space)
		c := Cell{"leftThumb", 0}
		for by[c] != "" {
			c.Col++
		}
		cells["Space"], by[c] = c, "Space"
		defaulted["Space"] = c.Row + " " + strconv.Itoa(c.Col)
	}
	if len(defaulted) > 0 {
		ex.defaulted("cells", "/targets/akl/keys", defaulted, "cells of %d position(s) from akl-default-cell.tsv; targets.akl.keys pins them", len(defaulted))
	}
	length := map[string]int{}
	for _, c := range cells {
		if c.Col+1 > length[c.Row] {
			length[c.Row] = c.Col + 1
		}
	}
	rows := Rows[1:]
	if length["number"] > 0 {
		rows = Rows
	}
	fingers := map[string]any{}
	finger := func(p string, c Cell) string {
		if pos := l.Positions[p]; pos != nil && pos.Finger != "" {
			return pos.Finger
		}
		fi := ruleFinger(p)
		if fi == "" {
			fi = "LI"
			if c.Col >= (length[c.Row]+1)/2 {
				fi = "RI"
			}
		}
		key := p
		if key == "" {
			key = fmt.Sprintf("%s %d", c.Row, c.Col)
		}
		fingers[key] = fi
		return fi
	}
	for _, rn := range rows {
		var ts, fs []string
		for c := 0; c < length[rn]; c++ {
			cell := Cell{rn, c}
			p := by[cell]
			if p == "" {
				ts = append(ts, "skip")
				p = positionAt(cell)
			} else {
				ts = append(ts, tok[p])
			}
			fs = append(fs, fingerDigit(finger(p, cell)))
		}
		f.Fingers = append(f.Fingers, strings.Join(ts, " "))
		f.Fingermap = append(f.Fingermap, strings.Join(fs, " "))
	}
	for _, rn := range []string{"leftThumb", "rightThumb"} {
		var ts []string
		for c := 0; c < length[rn]; c++ {
			if p := by[Cell{rn, c}]; p != "" {
				ts = append(ts, tok[p])
			} else {
				ts = append(ts, "skip")
			}
		}
		f.Thumbs = append(f.Thumbs, strings.Join(ts, " "))
	}
	if len(fingers) > 0 {
		ex.defaulted("finger", "/positions", fingers, "fingers of %d cell(s) from akl-default-cell.tsv; positions.<p>.finger sets them", len(fingers))
	}
	ex.rules(f)
	policy.Resolve(ex.r, l, "akl", extra)
	return f, ex.r
}

func fingerDigit(f string) string {
	for i, x := range dofkbl.Fingers {
		if x == f {
			return strconv.Itoa(i)
		}
	}
	return "3"
}

func sortedKeys[V any](m map[string]V) []string {
	var s []string
	for k := range m {
		s = append(s, k)
	}
	sort.Strings(s)
	return s
}

// impliedShift reports whether layer shift holds exactly the implied shift layer of base (coverage/dof.md §5).
func (ex *exporter) impliedShift(base, shift *model.HardwareLayer) bool {
	if base == nil {
		return len(shift.Bindings) == 0
	}
	same := func(a, b *model.Binding) bool {
		ka, sa := dofkbl.OutputOf(ex.l, a)
		kb, sb := dofkbl.OutputOf(ex.l, b)
		return ka == kb && sa == sb
	}
	for p, b := range base.Bindings {
		if !same(dofkbl.ImpliedShift(b), shift.Bindings[p]) {
			return false
		}
	}
	for p, b := range shift.Bindings {
		if base.Bindings[p] == nil && !same(nil, b) {
			return false
		}
	}
	return true
}

var (
	literalFromRE = regexp.MustCompile(`^(?:[^\\()\[\]{}.*+?|^$]|\\u\{[0-9A-Fa-f]{1,6}\})+$`)
	literalToRE   = regexp.MustCompile(`^(?:[^\\$]|\\u\{[0-9A-Fa-f]{1,6}\})+$`)
	escRE         = regexp.MustCompile(`\\u\{([0-9A-Fa-f]{1,6})\}`)
)

func unescape(s string) string {
	return escRE.ReplaceAllStringFunc(s, func(m string) string {
		v, err := strconv.ParseUint(m[3:len(m)-1], 16, 32)
		if err != nil || !utf8.ValidRune(rune(v)) {
			return m
		}
		return string(rune(v))
	})
}

// rules writes every literal transform as a magic rule (coverage/akl.md §4).
func (ex *exporter) rules(f *akl.File) {
	tr := ex.l.Transforms
	if tr == nil {
		return
	}
	for gi, g := range tr.Simple {
		for i, t := range g.Transforms {
			if t.To != nil && literalFromRE.MatchString(t.From) && literalToRE.MatchString(*t.To) {
				in, out := unescape(t.From), unescape(*t.To)
				if in != "" && out != "" {
					f.Rules = append(f.Rules, akl.Rule{Inputs: in, Output: out})
					continue
				}
			}
			ex.lost("akl.transformNotExpressible", fmt.Sprintf("/transforms/simple/%d/transforms/%d", gi, i), nil,
				"a transform that is not literal text to literal text: left out")
		}
		if len(g.Reorders) > 0 {
			ex.lost("akl.transformNotExpressible", fmt.Sprintf("/transforms/simple/%d/reorders", gi), nil, "reorders: left out")
		}
	}
	if len(tr.Backspace) > 0 {
		ex.lost("akl.transformNotExpressible", "/transforms/backspace", nil, "backspace transforms: left out")
	}
}

// general reports what the file has no place for at all.
func (ex *exporter) general() {
	l := ex.l
	m := l.Metadata
	md := []string{"id", "name"}
	for _, x := range []struct {
		name string
		set  bool
	}{{"locales", len(m.Locales) > 0}, {"localizedNames", len(m.LocalizedNames) > 0}, {"description", m.Description != ""},
		{"authors", len(m.Authors) > 0}, {"attribution", m.Attribution != ""}, {"version", m.Version != ""}, {"license", m.License != ""},
		{"copyright", m.Copyright != ""}, {"year", m.Year != nil}, {"url", m.URL != ""}} {
		if x.set {
			md = append(md, x.name)
		}
	}
	ex.lost("general.metadataDropped", "/metadata", map[string]any{"members": md}, "metadata: an akl.gg layout file has none (%s)", strings.Join(md, ", "))
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		ex.lost("general.touchDropped", "/touch", nil, "touch layouts: an akl.gg layout file has none")
	}
	if len(l.Tests) > 0 {
		ex.lost("general.testsDropped", "/tests", nil, "tests: an akl.gg layout file has none")
	}
	if len(l.Extensions) > 0 {
		ex.lost("general.extensionDropped", "/extensions", nil, "extensions: an akl.gg layout file has none")
	}
	if l.Displays != nil && len(l.Displays.Entries) > 0 {
		ex.lost("general.displayDropped", "/displays", nil, "displays: an akl.gg layout file has none")
	}
	if len(l.DeadKeys) > 0 {
		ex.lost("akl.deadKeyDropped", "/deadKeys", nil, "deadKeys: an akl.gg layout file has no dead keys; keys that are dead keys are written as skip")
	}
}

// way gives the last entry its way through in the file (policy.Way): member, and "the position is left out" when
// the kind is accepted.
func (ex *exporter) way(member string) {
	if n := len(ex.r.Entries); n > 0 {
		policy.Way(&ex.r.Entries[n-1], "akl", member, "the position is left out")
	}
}
