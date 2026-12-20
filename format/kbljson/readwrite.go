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
// layout the schema refuses gives a report with errors and no bytes. A layout without `kbl` is written as format
// 0.13 (model.FormatVersion). A 0.12 layout stays 0.12 (SPEC §1.1, kbl D340) unless it uses something new in 0.13
// (model.Layout.NeedsFormat013): then it is written as 0.13, its `$schema` (when it names the 0.12 schema) follows,
// and the report says so (info kbl.versionRaised).
func Write(l *model.Layout) ([]byte, *loss.Report) {
	r := &loss.Report{}
	if l.Kbl == "" {
		l.Kbl = model.FormatVersion
	}
	if old := VersionOf(l.Kbl); old != nil && old.Kbl != model.FormatVersion && l.NeedsFormat013() {
		newest := Versions[len(Versions)-1]
		r.Infof("kbl.versionRaised", loss.Where{Path: "/kbl"}, "the file was format %s and is written as format %s: it now uses targets.keyd, the provenance format keyd or a keyd loss kind, which are new in %s",
			old.Kbl, newest.Kbl, newest.Kbl)
		l.Kbl = newest.Kbl
		if l.Schema == old.SchemaID {
			l.Schema = newest.SchemaID
		}
	}
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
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
