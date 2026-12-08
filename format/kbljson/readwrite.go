package kbljson

import (
	"bytes"
	"encoding/json"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Read validates a `.kbl.json` file and decodes it into the model. The layout is nil when the report has errors.
func Read(data []byte, name string) (*model.Layout, *loss.Report) {
	r := Validate(data, name)
	if r.HasErrors() {
		return nil, r
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var l model.Layout
	if err := d.Decode(&l); err != nil {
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
// the oldest version that holds it (model.Layout.MinFormatVersion); `kbl` and `$schema` are otherwise written as they are.
func Write(l *model.Layout) ([]byte, *loss.Report) {
	if l.Kbl == "" {
		l.Kbl = l.MinFormatVersion()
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
