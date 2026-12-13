// Package dof reads and writes `.dof` files, the JSON layout files of libdof (kbl-spec coverage/dof.md): the
// members as written, layers in file order, layer rows as strings. What the members mean is convert/dofkbl's.
package dof

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/internal/ojson"
	"github.com/yakbd/yakbd-cli/loss"
)

// File is one .dof file. A member that is absent, or whose value has the wrong type, is its zero value.
type File struct {
	Name        string
	HasName     bool
	Authors     []string
	Year        *int // 0 to 9999
	Description string
	Link        string
	Languages   []Language
	Board       *Board
	Anchor      *[2]int // [x, y]: column, row
	Fingering   *Fingering
	Layers      []Layer // file order; Parse makes sure a layer main is there
	Magic       []Magic // file order
	Combos      bool    // the file has a combos member
}

// Language is one entry of languages.
type Language struct {
	Name   string
	Weight int64 // 0 to 4294967295
}

// Board is the board member: a name, rows of a relative board, or rows of keys ("x y w h").
type Board struct {
	Name string
	Rows []string   // non-nil: a relative board
	Keys [][]string // non-nil: a board key by key
}

// Fingering is a named fingering or one finger per cell.
type Fingering struct {
	Name string
	Rows []string // non-nil: cell by cell
}

// Layer is one layer: its rows, each a string of whitespace-separated keys.
type Layer struct {
	Name string
	Rows []string
}

// Magic is one magic key with its rules.
type Magic struct {
	Label string
	Rules []Rule // file order
}

// Rule is one rule of a magic key: after Leading the key types Output.
type Rule struct {
	Leading, Output string
}

// Layer returns the layer name, nil for none.
func (f *File) Layer(name string) *Layer {
	for i := range f.Layers {
		if f.Layers[i].Name == name {
			return &f.Layers[i]
		}
	}
	return nil
}

// Parse reads a .dof file. Input that is not a dof file (not JSON, not an object, no layers.main, a layer row that
// is not a string) is dof.malformed (fatal) and gives no file; a member coverage/dof.md does not list, or one whose
// value is not of its type, is dof.memberDropped.
func Parse(data []byte, name string) (*File, *loss.Report) {
	r := &loss.Report{}
	bad := func(path, format string, args ...any) (*File, *loss.Report) {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "dof.malformed", Where: loss.Where{File: name, Path: path},
			Message: "not a .dof file: " + fmt.Sprintf(format, args...)})
		return nil, r
	}
	v, err := ojson.Parse(data)
	if err != nil {
		return bad("", "%v", err)
	}
	if v.Kind != ojson.Object {
		return bad("", "the file is not a JSON object")
	}
	f := &File{}
	dropped := func(member, why string) {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "dof.memberDropped", Where: loss.Where{File: name, Path: "/" + member},
			Message: fmt.Sprintf("member %q %s: left out", member, why), Detail: map[string]any{"member": member}})
	}
	layers := v.Get("layers")
	if layers == nil || layers.Kind != ojson.Object || layers.Get("main") == nil {
		return bad("/layers", "it has no layers.main")
	}
	for _, m := range layers.Members {
		rows, ok := m.Value.Strings()
		if !ok {
			return bad("/layers/"+m.Name, "layer %q is not an array of strings", m.Name)
		}
		f.Layers = append(f.Layers, Layer{Name: m.Name, Rows: rows})
	}
	for _, m := range v.Members {
		val := m.Value
		switch m.Name {
		case "layers":
		case "name":
			if val.Kind != ojson.String {
				dropped(m.Name, "is not a string")
				continue
			}
			f.Name, f.HasName = val.Str, true
		case "authors":
			s, ok := val.Strings()
			if !ok {
				dropped(m.Name, "is not an array of strings")
				continue
			}
			f.Authors = s
		case "year":
			y, ok := integer(val)
			if !ok || y < 0 {
				dropped(m.Name, "is not a year")
				continue
			}
			if y > 9999 {
				dropped(m.Name, "is above 9999")
				continue
			}
			yy := int(y)
			f.Year = &yy
		case "description", "link":
			if val.Kind != ojson.String {
				dropped(m.Name, "is not a string")
				continue
			}
			if m.Name == "link" {
				f.Link = val.Str
			} else {
				f.Description = val.Str
			}
		case "languages":
			if val.Kind != ojson.Object {
				dropped(m.Name, "is not an object")
				continue
			}
			for _, l := range val.Members {
				w, ok := integer(l.Value)
				if !ok || w < 0 || w > 4294967295 || l.Name == "" {
					dropped(m.Name+"/"+l.Name, "is not a language name with a weight (an integer 0 to 4294967295)")
					continue
				}
				f.Languages = append(f.Languages, Language{l.Name, w})
			}
		case "board":
			if b := board(val); b != nil {
				f.Board = b
			} else {
				dropped(m.Name, "is not a board name, rows of strings or rows of keys (none empty)")
			}
		case "anchor":
			x, okx := 0, false
			y, oky := 0, false
			if val.Kind == ojson.Array && len(val.Items) == 2 {
				var a, b int64
				a, okx = integer(val.Items[0])
				b, oky = integer(val.Items[1])
				okx = okx && a >= 0 && a <= 255
				oky = oky && b >= 0 && b <= 255
				x, y = int(a), int(b)
			}
			if !okx || !oky {
				dropped(m.Name, "is not [x, y] with integers 0 to 255")
				continue
			}
			f.Anchor = &[2]int{x, y}
		case "fingering":
			if val.Kind == ojson.String && val.Str != "" {
				f.Fingering = &Fingering{Name: val.Str}
			} else if s, ok := val.Strings(); ok {
				f.Fingering = &Fingering{Rows: s}
			} else {
				dropped(m.Name, "is not a name (not empty) or rows of strings")
			}
		case "magic":
			if val.Kind != ojson.Object {
				dropped(m.Name, "is not an object")
				continue
			}
			for _, k := range val.Members {
				if k.Value.Kind != ojson.Object {
					dropped(m.Name+"/"+k.Name, "is not an object of rules")
					continue
				}
				mg := Magic{Label: k.Name}
				for _, rule := range k.Value.Members {
					if rule.Value.Kind != ojson.String {
						dropped(m.Name+"/"+k.Name+"/"+rule.Name, "is not a string")
						continue
					}
					mg.Rules = append(mg.Rules, Rule{rule.Name, rule.Value.Str})
				}
				f.Magic = append(f.Magic, mg)
			}
		case "combos":
			f.Combos = true
		default:
			dropped(m.Name, "is not a member of the format")
		}
	}
	return f, r
}

func integer(v *ojson.Value) (int64, bool) {
	if v == nil || v.Kind != ojson.Number {
		return 0, false
	}
	n, err := strconv.ParseInt(string(v.Num), 10, 64)
	return n, err == nil
}

func board(v *ojson.Value) *Board {
	if v.Kind == ojson.String && v.Str != "" {
		return &Board{Name: v.Str}
	}
	if v.Kind != ojson.Array || len(v.Items) == 0 {
		return nil
	}
	if s, ok := v.Strings(); ok {
		return &Board{Rows: s}
	}
	keys := [][]string{}
	for _, row := range v.Items {
		s, ok := row.Strings()
		if !ok {
			return nil
		}
		keys = append(keys, s)
	}
	return &Board{Keys: keys}
}

// Cells splits a layer or fingering row into its keys (at white space, as libdof does).
func Cells(row string) []string { return strings.Fields(row) }

// Write writes a .dof file: four-space indentation, members in the order name, authors, year, description, link,
// languages, board, anchor, layers, magic, fingering; rows on one line each.
func Write(f *File) []byte {
	var b bytes.Buffer
	var members []string
	add := func(name, val string) { members = append(members, "    "+str(name)+": "+val) }
	add("name", str(f.Name))
	if len(f.Authors) > 0 {
		add("authors", strList(f.Authors, "    "))
	}
	if f.Year != nil {
		add("year", strconv.Itoa(*f.Year))
	}
	if f.Description != "" {
		add("description", str(f.Description))
	}
	if f.Link != "" {
		add("link", str(f.Link))
	}
	if len(f.Languages) > 0 {
		var ls []string
		for _, l := range f.Languages {
			ls = append(ls, "        "+str(l.Name)+": "+strconv.FormatInt(l.Weight, 10))
		}
		add("languages", "{\n"+strings.Join(ls, ",\n")+"\n    }")
	}
	if bd := f.Board; bd != nil {
		switch {
		case bd.Keys != nil:
			var rows []string
			for _, r := range bd.Keys {
				rows = append(rows, "        "+inline(r))
			}
			add("board", block(rows, "    "))
		case bd.Rows != nil:
			add("board", strList(bd.Rows, "    "))
		default:
			add("board", str(bd.Name))
		}
	}
	if f.Anchor != nil {
		add("anchor", fmt.Sprintf("[%d, %d]", f.Anchor[0], f.Anchor[1]))
	}
	var ls []string
	for _, l := range f.Layers {
		ls = append(ls, "        "+str(l.Name)+": "+strList(l.Rows, "        "))
	}
	add("layers", "{\n"+strings.Join(ls, ",\n")+"\n    }")
	if len(f.Magic) > 0 {
		var ms []string
		for _, m := range f.Magic {
			var rs []string
			for _, r := range m.Rules {
				rs = append(rs, str(r.Leading)+": "+str(r.Output))
			}
			ms = append(ms, "        "+str(m.Label)+": { "+strings.Join(rs, ", ")+" }")
		}
		add("magic", "{\n"+strings.Join(ms, ",\n")+"\n    }")
	}
	if fg := f.Fingering; fg != nil {
		if fg.Rows != nil {
			add("fingering", strList(fg.Rows, "    "))
		} else {
			add("fingering", str(fg.Name))
		}
	}
	b.WriteString("{\n" + strings.Join(members, ",\n") + "\n}\n")
	return b.Bytes()
}

func str(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

func inline(s []string) string {
	q := make([]string, len(s))
	for i, x := range s {
		q[i] = str(x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func strList(s []string, indent string) string {
	if len(s) == 0 {
		return "[]"
	}
	rows := make([]string, len(s))
	for i, x := range s {
		rows[i] = indent + "    " + str(x)
	}
	return block(rows, indent)
}

func block(rows []string, indent string) string {
	if len(rows) == 0 {
		return "[]"
	}
	return "[\n" + strings.Join(rows, ",\n") + "\n" + indent + "]"
}
