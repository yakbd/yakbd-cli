// Package knownvalues is the spec's list of known values of some fields (kbl-spec schema/0.13/kbl.known-values.json,
// embedded unchanged; kbl D285): the Windows LANGIDs, virtual keys and keyboard types with English labels. The tool
// uses it for messages only, never to choose a value (D16, D30).
package knownvalues

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
)

//go:embed kbl.known-values.json
var file []byte

// SpecCommit is the kbl-spec revision (release tag or commit) whose schema/0.13/kbl.known-values.json the embedded file equals.
const SpecCommit = "27166a4e4a4f90c875c88345eac7e7a0ab053708"

// Value is one known value: Value is its JSON value as text (a string as it is, an integer in decimal).
type Value struct {
	Value string
	Label string
	Tag   string // the language tag of a LANGID, else ""
}

// List is one list of known values.
type List struct {
	ID, Title string
	Values    []Value
}

type rawValue struct {
	Value json.RawMessage `json:"value"`
	Label string          `json:"label"`
	Tag   string          `json:"tag"`
}

type rawFile struct {
	SpecVersion string            `json:"specVersion"`
	Fields      map[string]string `json:"fields"`
	Lists       map[string]struct {
		ID     string     `json:"id"`
		Title  string     `json:"title"`
		Values []rawValue `json:"values"`
	} `json:"lists"`
}

var lists, fields = parse(file)

func parse(b []byte) (map[string]*List, map[string]string) {
	var f rawFile
	if err := json.Unmarshal(b, &f); err != nil {
		panic("knownvalues: " + err.Error())
	}
	out := map[string]*List{}
	for id, l := range f.Lists {
		list := &List{ID: id, Title: l.Title}
		for _, v := range l.Values {
			var s string
			if json.Unmarshal(v.Value, &s) != nil {
				var n int64
				if err := json.Unmarshal(v.Value, &n); err != nil {
					panic("knownvalues: list " + id + ": value " + string(v.Value))
				}
				s = strconv.FormatInt(n, 10)
			}
			list.Values = append(list.Values, Value{Value: s, Label: v.Label, Tag: v.Tag})
		}
		out[id] = list
	}
	return out, f.Fields
}

// Get returns the list with the id ("windowsLangId"), or nil.
func Get(id string) *List { return lists[id] }

// ForField returns the list a schema node names (a pointer of the published schema such as
// "#/$defs/WindowsRegistration/properties/langId"), or nil.
func ForField(pointer string) *List { return lists[fields[pointer]] }

// Label is the label of v (case-insensitive for hex values), or "".
func (l *List) Label(v string) string {
	for _, x := range l.Values {
		if strings.EqualFold(x.Value, v) {
			return x.Label
		}
	}
	return ""
}

// LangIDsFor are the known LANGIDs whose tag has the language subtag of the tag id ("fo", "pt-t-k0-abnt2"):
// the LANGID of id's own tag first, then by value.
func LangIDsFor(id string) []Value {
	lang := strings.ToLower(strings.Split(id, "-")[0])
	if lang == "" {
		return nil
	}
	var exact, rest []Value
	for _, v := range Get("windowsLangId").Values {
		if strings.ToLower(strings.Split(v.Tag, "-")[0]) != lang {
			continue
		}
		if strings.EqualFold(v.Tag, id) {
			exact = append(exact, v)
		} else {
			rest = append(rest, v)
		}
	}
	return append(exact, rest...)
}

// Find returns the known value v (case-insensitive for hex values), or nil.
func (l *List) Find(v string) *Value {
	for i := range l.Values {
		if strings.EqualFold(l.Values[i].Value, v) {
			return &l.Values[i]
		}
	}
	return nil
}
