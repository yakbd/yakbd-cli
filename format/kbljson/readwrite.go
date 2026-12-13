package kbljson

import (
	"bytes"
	"encoding/json"
	"math/big"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Read validates a `.kbl.json` file and decodes it into the model. The layout is nil when the report has errors.
func Read(data []byte, name string) (*model.Layout, *loss.Report) {
	r := Validate(data, name)
	if r.HasErrors() {
		return nil, r
	}
	var l model.Layout
	if err := decode(data, &l); err != nil {
		r.Errorf("kbl.decode", loss.Where{File: name}, "%v", err)
		return nil, r
	}
	// The rules of SPEC §19 that the schema cannot check.
	r.Merge(l.Check())
	if r.HasErrors() {
		return nil, r
	}
	return &l, r
}

// Write encodes a layout as `.kbl.json`: UTF-8, two-space indentation, object properties in a fixed order (struct
// fields in schema order, map keys sorted), no HTML escaping, a final newline. The output is validated; a
// layout the schema refuses gives a report with errors and no bytes. A layout without `kbl` is written as
// the oldest version that holds it (model.Layout.MinFormatVersion); a layout of an older version than that is raised to
// it, `$schema` with it when set (SPEC §1.1: a writer raises the version only when it adds a member or kind of a later
// one); `kbl` and `$schema` are otherwise written as they are.
func Write(l *model.Layout) ([]byte, *loss.Report) {
	if l.Kbl == "" {
		l.Kbl = l.MinFormatVersion()
	} else if min := l.MinFormatVersion(); older(l.Kbl, min) {
		l.Kbl = min
		if l.Schema != "" {
			l.Schema = VersionOf(min).SchemaID
		}
	}
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	r := &loss.Report{}
	if err := e.Encode(l); err != nil {
		r.Errorf("kbl.encode", loss.Where{}, "%v", err)
		return nil, r
	}
	out := buf.Bytes()
	vr := Validate(out, "(written)")
	if vr.HasErrors() {
		return nil, vr
	}
	return out, r
}

// decode decodes a document the schema accepted into the model. The schema's integers include numbers written
// with a fraction or an exponent (1.0, 1e2), which Go's integer fields refuse: when the plain decode fails, those
// numbers are written as integers and the document is decoded again.
func decode(data []byte, l *model.Layout) error {
	err := strict(data, l)
	if err == nil {
		return nil
	}
	var doc any
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&doc) != nil {
		return err
	}
	b, e := json.Marshal(integers(doc))
	if e != nil {
		return err
	}
	*l = model.Layout{}
	if strict(b, l) != nil {
		return err
	}
	return nil
}

func strict(data []byte, l *model.Layout) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(l)
}

// integers writes every number of v whose value is an integer without fraction or exponent.
func integers(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = integers(x)
		}
	case []any:
		for i, x := range t {
			t[i] = integers(x)
		}
	case json.Number:
		if r, ok := new(big.Rat).SetString(string(t)); ok && r.IsInt() {
			return json.Number(r.Num().String())
		}
	}
	return v
}

// older reports whether format version a comes before b; false when either is not a version this package reads.
func older(a, b string) bool {
	ia, ib := -1, -1
	for i, v := range Versions {
		if v.Kbl == a {
			ia = i
		}
		if v.Kbl == b {
			ib = i
		}
	}
	return ia >= 0 && ib >= 0 && ia < ib
}
