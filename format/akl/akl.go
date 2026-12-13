// Package akl reads and writes the layout `.jsonc` files of akl.gg (kbl-spec coverage/akl.md): JSON with comments,
// the members as written. What the members mean is convert/aklkbl's.
package akl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/internal/ojson"
	"github.com/yakbd/yakbd-cli/loss"
)

// File is one layout .jsonc file.
type File struct {
	Board     *Board
	Fingers   []string // layout.fingers: 1 to 4 or 6 rows
	Thumbs    []string // layout.thumbs: left, right (missing ones "")
	Fingermap []string // one digit per cell of Fingers, rows as Fingers
	Rules     []Rule   // magic.rules, file order
}

// Board is the board member: its five members, each optional.
type Board struct {
	AlphaTopRow          *float64
	IsRowStaggered       *bool
	MirrorLeftRowStagger *bool
	RowOrColumnStagger   []float64
	SplitAngle           *float64
}

// Rule is one magic rule: typing Inputs gives Output.
type Rule struct {
	Inputs, Output string
}

// Parse reads a layout .jsonc file. Input that is not one (not JSON with comments, no layout.fingers array of
// strings, a number of rows other than 1 to 4 or 6) is akl.malformed (fatal) and gives no file. Members the format
// does not hold are reported: akl.memberDropped, akl.layersDropped, akl.comboDropped, akl.ruleDropped.
func Parse(data []byte, name string) (*File, *loss.Report) {
	r := &loss.Report{}
	bad := func(path, format string, args ...any) (*File, *loss.Report) {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "akl.malformed", Where: loss.Where{File: name, Path: path},
			Message: "not an akl.gg layout .jsonc: " + fmt.Sprintf(format, args...)})
		return nil, r
	}
	lost := func(kind, path, format string, args ...any) {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: kind, Where: loss.Where{File: name, Path: path},
			Message: fmt.Sprintf(format, args...)})
	}
	plain, err := ojson.StripComments(data)
	if err != nil {
		return bad("", "%v", err)
	}
	v, err := ojson.Parse(plain)
	if err != nil {
		return bad("", "%v", err)
	}
	if v.Kind != ojson.Object {
		return bad("", "the file is not a JSON object")
	}
	layout := v.Get("layout")
	fingers, ok := layout.Get("fingers").Strings()
	if !ok {
		return bad("/layout/fingers", "it has no layout.fingers array of strings")
	}
	if n := len(fingers); n < 1 || n > 6 || n == 5 {
		return bad("/layout/fingers", "layout.fingers has %d rows (1 to 4, or 6)", n)
	}
	f := &File{Fingers: fingers}
	for _, m := range layout.Members {
		switch m.Name {
		case "fingers":
		case "thumbs":
			s, ok := m.Value.Strings()
			if !ok || len(s) > 2 {
				lost("akl.memberDropped", "/layout/thumbs", "layout.thumbs is not two strings (left, right): left out")
				continue
			}
			for len(s) < 2 {
				s = append(s, "")
			}
			f.Thumbs = s
		default:
			lost("akl.memberDropped", "/layout/"+m.Name, "member layout.%s is not a member of the format: left out", m.Name)
		}
	}
	for _, m := range v.Members {
		val := m.Value
		switch m.Name {
		case "layout":
		case "board":
			f.Board = board(val, func(member string) {
				lost("akl.memberDropped", "/board"+member, "board member %q is not one of alphaTopRow, isRowStaggered, mirrorLeftRowStagger, rowOrColumnStagger and splitAngle with its type: left out", strings.TrimPrefix(member, "/"))
			})
		case "fingermap":
			s, ok := val.Strings()
			if !ok {
				lost("akl.memberDropped", "/fingermap", "fingermap is not an array of strings: left out")
				continue
			}
			f.Fingermap = s
		case "layers":
			if val.Kind != ojson.Null && !(val.Kind == ojson.Array && len(val.Items) == 0) && !(val.Kind == ojson.Object && len(val.Members) == 0) {
				lost("akl.layersDropped", "/layers", "layers (other layers): left out; the import reads the base layer only")
			}
		case "combos":
			if !(val.Kind == ojson.Null || val.Kind == ojson.Array && len(val.Items) == 0 || val.Kind == ojson.Object && len(val.Members) == 0) {
				lost("akl.comboDropped", "/combos", "combos (keys pressed together): left out; .kbl.json has no keys pressed together")
			}
		case "magic":
			if val.Kind != ojson.Object {
				lost("akl.memberDropped", "/magic", "magic is not an object: left out")
				continue
			}
			for _, mm := range val.Members {
				switch mm.Name {
				case "magicKeys":
					if !(mm.Value.Kind == ojson.Null || mm.Value.Kind == ojson.Array && len(mm.Value.Items) == 0) {
						lost("akl.memberDropped", "/magic/magicKeys", "magic.magicKeys is not empty: left out")
					}
				case "rules":
					if mm.Value.Kind != ojson.Array {
						lost("akl.memberDropped", "/magic/rules", "magic.rules is not an array: left out")
						continue
					}
					for i, it := range mm.Value.Items {
						p := fmt.Sprintf("/magic/rules/%d", i)
						out := it.Get("output")
						in := it.Get("inputs")
						var ins []string
						if in != nil && in.Kind == ojson.String {
							ins = []string{in.Str}
						} else if s, ok := in.Strings(); ok && len(s) > 0 {
							ins = s
						}
						okIn := len(ins) > 0
						for _, s := range ins {
							okIn = okIn && s != ""
						}
						if !okIn || out == nil || out.Kind != ojson.String || out.Str == "" {
							lost("akl.ruleDropped", p, "magic rule %d: inputs or output is not a non-empty string: left out", i)
							continue
						}
						for _, s := range ins {
							f.Rules = append(f.Rules, Rule{s, out.Str})
						}
					}
				default:
					lost("akl.memberDropped", "/magic/"+mm.Name, "member magic.%s is not a member of the format: left out", mm.Name)
				}
			}
		default:
			lost("akl.memberDropped", "/"+m.Name, "member %q is not a member of the format: left out", m.Name)
		}
	}
	return f, r
}

func board(v *ojson.Value, drop func(member string)) *Board {
	if v.Kind != ojson.Object {
		drop("")
		return nil
	}
	b := &Board{}
	num := func(x *ojson.Value) (*float64, bool) {
		if x.Kind != ojson.Number {
			return nil, false
		}
		f, err := strconv.ParseFloat(string(x.Num), 64)
		return &f, err == nil
	}
	for _, m := range v.Members {
		ok := true
		switch m.Name {
		case "alphaTopRow":
			b.AlphaTopRow, ok = num(m.Value)
		case "splitAngle":
			b.SplitAngle, ok = num(m.Value)
		case "isRowStaggered", "mirrorLeftRowStagger":
			if ok = m.Value.Kind == ojson.Bool; ok {
				x := m.Value.Bool
				if m.Name == "isRowStaggered" {
					b.IsRowStaggered = &x
				} else {
					b.MirrorLeftRowStagger = &x
				}
			}
		case "rowOrColumnStagger":
			if ok = m.Value.Kind == ojson.Array; ok {
				b.RowOrColumnStagger = []float64{}
				for _, it := range m.Value.Items {
					f, good := num(it)
					if !good {
						ok = false
						b.RowOrColumnStagger = nil
						break
					}
					b.RowOrColumnStagger = append(b.RowOrColumnStagger, *f)
				}
			}
		default:
			ok = false
		}
		if !ok {
			drop("/" + m.Name)
		}
	}
	return b
}

// Tokens splits a row of layout.fingers or layout.thumbs into its tokens: at white space, a token beginning with
// `(` or `<` running to the token ending with `)` or `>` (coverage/akl.md §3).
func Tokens(row string) []string {
	f := strings.Fields(row)
	var out []string
	for i := 0; i < len(f); i++ {
		t := f[i]
		if open := t[0]; (open == '(' || open == '<') && !closes(t, open, true) {
			j := i + 1
			for j < len(f) && !closes(f[j], open, false) {
				j++
			}
			if j < len(f) {
				t = strings.Join(f[i:j+1], " ")
				i = j
			}
		}
		out = append(out, t)
	}
	return out
}

func closes(t string, open byte, first bool) bool {
	c := byte(')')
	if open == '<' {
		c = '>'
	}
	if first && len(t) < 2 {
		return false
	}
	return t[len(t)-1] == c
}

// Write writes a layout .jsonc file in the shape akl.gg downloads: two-space indentation, members board, fingermap,
// layers (null), layout, magic.
func Write(f *File) []byte {
	var b bytes.Buffer
	b.WriteString("{\n")
	if f.Board != nil {
		var ms []string
		bd := f.Board
		if bd.AlphaTopRow != nil {
			ms = append(ms, `    "alphaTopRow": `+num(*bd.AlphaTopRow))
		}
		if bd.IsRowStaggered != nil {
			ms = append(ms, `    "isRowStaggered": `+strconv.FormatBool(*bd.IsRowStaggered))
		}
		if bd.MirrorLeftRowStagger != nil {
			ms = append(ms, `    "mirrorLeftRowStagger": `+strconv.FormatBool(*bd.MirrorLeftRowStagger))
		}
		if bd.RowOrColumnStagger != nil {
			var s []string
			for _, x := range bd.RowOrColumnStagger {
				s = append(s, num(x))
			}
			ms = append(ms, `    "rowOrColumnStagger": [`+strings.Join(s, ", ")+`]`)
		}
		if bd.SplitAngle != nil {
			ms = append(ms, `    "splitAngle": `+num(*bd.SplitAngle))
		}
		if len(ms) == 0 {
			b.WriteString("  \"board\": {},\n")
		} else {
			b.WriteString("  \"board\": {\n" + strings.Join(ms, ",\n") + "\n  },\n")
		}
	}
	b.WriteString("  \"fingermap\": " + list(f.Fingermap, "  ") + ",\n")
	b.WriteString("  \"layers\": null,\n")
	thumbs := f.Thumbs
	if thumbs == nil {
		thumbs = []string{"", ""}
	}
	b.WriteString("  \"layout\": {\n    \"fingers\": " + list(f.Fingers, "    ") + ",\n    \"thumbs\": " + list(thumbs, "    ") + "\n  },\n")
	var rs []string
	for _, r := range f.Rules {
		rs = append(rs, "      {\n        \"inputs\": "+str(r.Inputs)+",\n        \"output\": "+str(r.Output)+"\n      }")
	}
	rules := "[]"
	if len(rs) > 0 {
		rules = "[\n" + strings.Join(rs, ",\n") + "\n    ]"
	}
	b.WriteString("  \"magic\": {\n    \"magicKeys\": [],\n    \"rules\": " + rules + "\n  }\n}\n")
	return b.Bytes()
}

func num(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

func str(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

func list(s []string, indent string) string {
	if len(s) == 0 {
		return "[]"
	}
	rows := make([]string, len(s))
	for i, x := range s {
		rows[i] = indent + "  " + str(x)
	}
	return "[\n" + strings.Join(rows, ",\n") + "\n" + indent + "]"
}
