// Package kbljson reads and writes `.kbl.json` files, the YAKBD canonical format (kbl-spec). It reads format 0.12
// only (SPEC §1.1, kbl D334): a file is checked against the embedded 0.12 schema, and a file of any other `kbl`,
// the withdrawn 0.1 to 0.8 included, is refused with one error that names 0.12.
package kbljson

import (
	_ "embed"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/jsonschema"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// SchemaID is the `$id` of the 0.12 schema, the value a file's `$schema` names.
const SchemaID = "https://yakbd.github.io/kbl-spec/schema/0.12/kbl.schema.json"

// SchemaCommit is the kbl-spec commit the embedded schema was copied from.
const SchemaCommit = "5156c299ef2f247257478a0cacff6fecc124069f" // tag v0.12.0

//go:embed schema/0.12/kbl.schema.json
var schemaJSON []byte

var schema *jsonschema.Schema

func init() {
	var err error
	if schema, err = jsonschema.Compile(schemaJSON); err != nil {
		panic(err)
	}
}

// notRead is the error message for a `kbl` value other than 0.12. Formats 0.4 to 0.8 are withdrawn (kbl D334):
// their files are brought over by hand (the spec's RECIPES.md), so the message names the version and no conversion.
func notRead(kbl string) string {
	return fmt.Sprintf("format version %q is not read by this yakbd: it reads format %s only (\"kbl\": %q, \"$schema\": %s); "+
		"formats 0.1 to 0.8 are withdrawn, and a newer format needs a newer yakbd", kbl, model.FormatVersion, model.FormatVersion, SchemaID)
}

// Validate checks the bytes of a `.kbl.json` file: UTF-8 without a byte-order mark (§1), no lone surrogate escape
// (§2.1), and the 0.12 schema (closed objects: unknown properties are errors, §1, §1.1). A file whose `kbl` is a
// string other than "0.12" gets one error and no schema check. Entries are of kind Diagnostic with codes "kbl.*";
// the path is a JSON Pointer.
func Validate(data []byte, name string) *loss.Report {
	r := &loss.Report{}
	w := func(path string) loss.Where { return loss.Where{File: name, Path: path} }
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		r.Errorf("kbl.bom", w(""), "a .kbl.json file is UTF-8 without a byte-order mark")
		data = data[3:]
	}
	if !utf8.Valid(data) {
		r.Errorf("kbl.utf8", w(""), "the file is not valid UTF-8")
		return r
	}
	if off, ok := loneSurrogate(data); ok {
		r.Errorf("kbl.loneSurrogate", w(""), "byte %d: a lone surrogate escape; use CodeUnits for such a value (§2.1, §2.2)", off)
	}
	doc, err := jsonschema.Decode(data)
	if err != nil {
		r.Errorf("kbl.json", w(""), "%v", err)
		return r
	}
	if obj, ok := doc.(map[string]any); ok {
		if k, ok := obj["kbl"].(string); ok && k != model.FormatVersion {
			r.Errorf("kbl.schema", w("/kbl"), "%s", notRead(k))
			return r
		}
	}
	for _, e := range schema.Validate(doc) {
		r.Errorf("kbl.schema", w(e.Path), "%s", e.Message)
	}
	return r
}

// loneSurrogate finds a \uD800-\uDFFF escape inside a JSON string that is not part of a high-low pair.
func loneSurrogate(b []byte) (int, bool) {
	inString := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if i+1 < len(b) && b[i+1] == 'u' && i+5 < len(b) {
				u, err := strconv.ParseUint(string(b[i+2:i+6]), 16, 16)
				if err == nil && u >= 0xD800 && u <= 0xDFFF {
					if u >= 0xDC00 {
						return i, true
					}
					// high surrogate: a low surrogate escape must follow
					if i+11 >= len(b) || b[i+6] != '\\' || b[i+7] != 'u' {
						return i, true
					}
					lo, err := strconv.ParseUint(string(b[i+8:i+12]), 16, 16)
					if err != nil || lo < 0xDC00 || lo > 0xDFFF {
						return i, true
					}
					i += 11
					continue
				}
				i += 5
				continue
			}
			i++ // skip the escaped character
		}
	}
	return 0, false
}
