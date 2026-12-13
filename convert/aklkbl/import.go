// Package aklkbl converts between the layout `.jsonc` files of akl.gg (format/akl) and the model by kbl-spec
// coverage/akl.md and targets/akl.md.
package aklkbl

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/convert/dofkbl"
	"github.com/yakbd/yakbd-cli/format/akl"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Rows are the row names of layout.fingers, top to bottom.
var Rows = []string{"number", "top", "home", "bottom"}

// rowNames gives the row of each row of layout.fingers (and fingermap): 4 rows start with number, 1 to 3 with top;
// 6 rows are left and right halves of top, home and bottom.
func rowNames(n int) []string {
	switch {
	case n == 4:
		return Rows
	case n == 6:
		return []string{"top", "top", "home", "home", "bottom", "bottom"}
	case n >= 1 && n <= 3:
		return Rows[1 : 1+n]
	}
	return nil
}

type importer struct {
	f     *akl.File
	r     *loss.Report
	l     *model.Layout
	file  string
	pins  map[string]*model.AklCell
	space *Cell // the thumb cell that becomes Space (thumbSpace), or nil
}

// tokenCell is one token of the file at its cell.
type tokenCell struct {
	cell Cell
	tok  string
	path string
}

// cells lists the tokens of layout.fingers with their cells, and of fingermap when fm is true.
func (im *importer) cells(rows []string, fm bool) []tokenCell {
	var out []tokenCell
	names := rowNames(len(im.f.Fingers))
	col := map[string]int{}
	member := "/layout/fingers"
	if fm {
		member = "/fingermap"
	}
	for i, row := range rows {
		if i >= len(names) {
			break
		}
		name := names[i]
		var toks []string
		if fm {
			toks = strings.Fields(row)
		} else {
			toks = akl.Tokens(row)
		}
		for _, t := range toks {
			out = append(out, tokenCell{Cell{name, col[name]}, t, fmt.Sprintf("%s/%d", member, i)})
			col[name]++
		}
	}
	return out
}

// thumbSpace finds the thumb cell that becomes Space (rule cells, targets/akl.md §2): the first cell of leftThumb,
// then of rightThumb, left to right, that is space or ␣. It is pinned and reported as aklDefault.cells.
func (im *importer) thumbSpace() {
	for side, row := range im.f.Thumbs {
		rn := "leftThumb"
		if side == 1 {
			rn = "rightThumb"
		}
		for i, t := range akl.Tokens(row) {
			if (t != "space" && t != "␣") || i > 255 {
				continue
			}
			c := Cell{rn, i}
			im.space = &c
			im.pins["Space"] = &model.AklCell{Row: rn, Column: i}
			im.r.Append(loss.Entry{Class: loss.Defaulted, Severity: dofkbl.SeverityOf("aklDefault.cells"), Code: "aklDefault.cells",
				Where:   loss.Where{File: im.file, Path: fmt.Sprintf("/layout/thumbs/%d", side)},
				Detail:  map[string]any{"value": map[string]any{"Space": fmt.Sprintf("%s %d", rn, i)}},
				Message: fmt.Sprintf("the thumb cell %s %d types a space: position Space (not %s), pinned in targets.akl.keys.Space", rn, i, positionAt(c))})
			return
		}
	}
}

func (im *importer) position(c Cell) string {
	if im.space != nil && *im.space == c {
		return "Space"
	}
	if p := positionAt(c); p != "" {
		return p
	}
	p := fmt.Sprintf("Akl%s%s%d", strings.ToUpper(c.Row[:1]), c.Row[1:], c.Col)
	if c.Col <= 255 {
		im.pins[p] = &model.AklCell{Row: c.Row, Column: c.Col}
	}
	return p
}

// FromAkl imports a layout .jsonc file (coverage/akl.md). name is the file's name: the layout's name and provenance.
func FromAkl(f *akl.File, name string) (*model.Layout, *loss.Report) {
	base := filepath.Base(name)
	im := &importer{f: f, r: &loss.Report{}, file: base, pins: map[string]*model.AklCell{}}
	l := &model.Layout{Kbl: model.FormatVersion, Positions: map[string]*model.Position{}}
	im.l = l
	n := strings.TrimSuffix(base, filepath.Ext(base))
	if strings.TrimSpace(n) == "" {
		n = "akl"
	}
	l.Metadata = model.Metadata{ID: dofkbl.Slug(n, "akl"), Name: n, Provenance: &model.Provenance{Source: base, Format: "akl"}}
	im.thumbSpace()
	base0 := map[string]*model.Binding{}
	bind := func(tc tokenCell) {
		if tc.cell.Col > 255 {
			return
		}
		var b *model.Binding
		switch {
		case tc.tok == "space" || tc.tok == "␣":
			b = model.TextBinding(" ")
		case tc.tok == "skip":
		case utf8.RuneCountInString(tc.tok) == 1:
			b = model.TextBinding(tc.tok)
		default:
			dofkbl.Lost(im.r, "akl.tokenDropped", loss.Where{File: base, Path: tc.path}, map[string]any{"token": tc.tok},
				"token %q is not one character, space, ␣ or skip: left out", tc.tok)
		}
		if b == nil {
			return
		}
		p := im.position(tc.cell)
		if _, dup := base0[p]; !dup {
			base0[p] = b
		}
	}
	for _, tc := range im.cells(f.Fingers, false) {
		bind(tc)
	}
	for side, row := range f.Thumbs {
		rn := "leftThumb"
		if side == 1 {
			rn = "rightThumb"
		}
		for i, t := range akl.Tokens(row) {
			bind(tokenCell{Cell{rn, i}, t, fmt.Sprintf("/layout/thumbs/%d", side)})
		}
	}
	shift := map[string]*model.Binding{}
	for p, b := range base0 {
		shift[p] = dofkbl.ImpliedShift(b)
		l.Positions[p] = &model.Position{ScanCode: model.ScanCodeOf(p)}
		if strings.HasPrefix(p, "ThumbLeft") {
			l.Positions[p].Finger = "LT"
		} else if strings.HasPrefix(p, "ThumbRight") {
			l.Positions[p].Finger = "RT"
		} else if p == "Space" {
			l.Positions[p].Finger = map[string]string{"leftThumb": "LT", "rightThumb": "RT"}[im.space.Row]
		}
	}
	if f.Fingermap != nil {
		bad := 0
		for _, tc := range im.cells(f.Fingermap, true) {
			fi, ok := dofkbl.FingerOf(tc.tok)
			if !ok || len(tc.tok) != 1 {
				bad++
				continue
			}
			p := positionAt(tc.cell)
			if p == "" {
				p = fmt.Sprintf("Akl%s%s%d", strings.ToUpper(tc.cell.Row[:1]), tc.cell.Row[1:], tc.cell.Col)
			}
			if pos := l.Positions[p]; pos != nil {
				pos.Finger = fi
			}
		}
		if bad > 0 {
			dofkbl.Lost(im.r, "akl.memberDropped", loss.Where{File: base, Path: "/fingermap"}, map[string]any{"member": "fingermap", "cells": bad},
				"fingermap: %d cell(s) that are not a digit 0 to 9: left out", bad)
		}
	}
	if len(base0) > 0 {
		l.Hardware = &model.Hardware{Layers: []*model.HardwareLayer{
			{ID: "base", Modifiers: []model.ModifierSet{{}}, Bindings: base0},
			{ID: "shift", Modifiers: []model.ModifierSet{{"shift"}}, Bindings: shift},
		}}
	} else {
		l.Positions = nil
	}
	for p := range im.pins {
		if l.Positions[p] == nil {
			delete(im.pins, p)
		}
	}
	if f.Board != nil || len(im.pins) > 0 {
		t := &model.AklTarget{}
		if b := f.Board; b != nil {
			t.Board = &model.AklBoard{AlphaTopRow: b.AlphaTopRow, IsRowStaggered: b.IsRowStaggered, MirrorLeftRowStagger: b.MirrorLeftRowStagger,
				RowOrColumnStagger: b.RowOrColumnStagger, SplitAngle: b.SplitAngle}
		}
		if len(im.pins) > 0 {
			t.Keys = im.pins
		}
		l.Targets = &model.Targets{Akl: t}
	}
	if len(f.Rules) > 0 {
		var g []model.Transform
		for _, r := range f.Rules {
			to := dofkbl.Escape(r.Output)
			g = append(g, model.Transform{From: dofkbl.Escape(r.Inputs), To: &to})
		}
		l.Transforms = &model.Transforms{Simple: []*model.TransformGroup{{Transforms: g}}}
	}
	l.Kbl = l.MinFormatVersion()
	return l, im.r
}
