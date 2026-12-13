// Package ojson reads JSON into a tree that keeps the order of object members (the .dof and akl.gg readers need the
// file order of layers and members), and strips the comments and trailing commas of JSON with comments.
package ojson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Kind is the JSON type of a Value.
type Kind int

const (
	Null Kind = iota
	Bool
	Number
	String
	Array
	Object
)

// Value is one JSON value.
type Value struct {
	Kind    Kind
	Bool    bool
	Num     json.Number // Number
	Str     string      // String
	Items   []*Value    // Array
	Members []Member    // Object, in file order; a repeated name keeps its last value at its first place
}

// Member is one member of an object.
type Member struct {
	Name  string
	Value *Value
}

// Get returns the member name of an object, nil when there is none (or v is not an object).
func (v *Value) Get(name string) *Value {
	if v == nil || v.Kind != Object {
		return nil
	}
	for _, m := range v.Members {
		if m.Name == name {
			return m.Value
		}
	}
	return nil
}

// Strings returns the items of an array of strings; ok is false for anything else.
func (v *Value) Strings() (s []string, ok bool) {
	if v == nil || v.Kind != Array {
		return nil, false
	}
	s = make([]string, 0, len(v.Items))
	for _, it := range v.Items {
		if it.Kind != String {
			return nil, false
		}
		s = append(s, it.Str)
	}
	return s, true
}

// maxDepth bounds the nesting of arrays and objects.
const maxDepth = 512

// Parse reads one JSON value; anything after it other than white space is an error.
func Parse(data []byte) (*Value, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	v, err := parse(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("data after the JSON value")
	}
	return v, nil
}

func parse(d *json.Decoder, depth int) (*Value, error) {
	if depth > maxDepth {
		return nil, errors.New("nested too deeply")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	return value(d, t, depth)
}

func value(d *json.Decoder, t json.Token, depth int) (*Value, error) {
	switch t := t.(type) {
	case nil:
		return &Value{Kind: Null}, nil
	case bool:
		return &Value{Kind: Bool, Bool: t}, nil
	case json.Number:
		return &Value{Kind: Number, Num: t}, nil
	case string:
		return &Value{Kind: String, Str: t}, nil
	case json.Delim:
		switch t {
		case '[':
			v := &Value{Kind: Array, Items: []*Value{}}
			for d.More() {
				it, err := parse(d, depth+1)
				if err != nil {
					return nil, err
				}
				v.Items = append(v.Items, it)
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return v, nil
		case '{':
			v := &Value{Kind: Object}
			at := map[string]int{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return nil, err
				}
				name, ok := k.(string)
				if !ok {
					return nil, errors.New("object member name is not a string")
				}
				it, err := parse(d, depth+1)
				if err != nil {
					return nil, err
				}
				if i, seen := at[name]; seen {
					v.Members[i].Value = it
					continue
				}
				at[name] = len(v.Members)
				v.Members = append(v.Members, Member{name, it})
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return v, nil
		}
	}
	return nil, fmt.Errorf("unexpected %v", t)
}

// StripComments returns JSON with comments as JSON: `//` comments to the end of the line and `/* … */` comments
// outside strings become spaces (line ends kept), and a comma followed only by white space and comments before `}`
// or `]` is removed. An unterminated block comment is an error.
func StripComments(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data))
	lastComma := -1 // index in out of a comma that may still turn out to be trailing
	inString, esc := false, false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			lastComma = -1
			out = append(out, c)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				out = append(out, ' ')
				i++
			}
			if i < len(data) {
				out = append(out, '\n')
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			end := bytes.Index(data[i+2:], []byte("*/"))
			if end < 0 {
				return nil, errors.New("unterminated /* comment")
			}
			for _, b := range data[i : i+2+end+2] {
				if b == '\n' {
					out = append(out, '\n')
				} else {
					out = append(out, ' ')
				}
			}
			i += 2 + end + 1
		case c == ',':
			lastComma = len(out)
			out = append(out, c)
		case c == '}' || c == ']':
			if lastComma >= 0 {
				out[lastComma] = ' '
			}
			lastComma = -1
			out = append(out, c)
		case strings.IndexByte(" \t\r\n", c) >= 0:
			out = append(out, c)
		default:
			lastComma = -1
			out = append(out, c)
		}
	}
	return out, nil
}
