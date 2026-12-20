// Package kbljson reads and writes `.kbl.json` files, the YAKBD canonical format (kbl-spec). It reads formats 0.12
// and 0.13 (SPEC §1.1, kbl D334, D340): a file is checked against the embedded schema of the version its `kbl` names,
// and a file of any other `kbl`, the withdrawn 0.1 to 0.8 included, is refused with one error that names them.
package kbljson

import (
	"embed"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/jsonschema"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// Version is one format version this package reads.
type Version struct {
	Kbl string // the `kbl` value
	// SchemaID is the `$id` of its schema, the value a file's `$schema` names.
	SchemaID string
	// SchemaCommit is the kbl-spec commit the embedded schema was copied from.
	SchemaCommit string
	schemaJSON   []byte
	schema       *jsonschema.Schema
}

// Versions are the format versions this package reads, oldest first; their schemas are embedded unchanged from
// kbl-spec `schema/<version>/kbl.schema.json`. The last one is model.FormatVersion, the version of new files.
var Versions = []*Version{
	{Kbl: "0.12", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.12/kbl.schema.json",
		SchemaCommit: "53f859d1fa44cf4293542487d32ea50e3e29b0eb"}, // tag v0.12.1
	{Kbl: "0.13", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.13/kbl.schema.json",
		SchemaCommit: "27166a4e4a4f90c875c88345eac7e7a0ab053708"}, // main; tag v0.13.0 at release
}

// SchemaID is the `$id` of the newest schema (model.FormatVersion).
var SchemaID = Versions[len(Versions)-1].SchemaID

//go:embed schema
var schemaFiles embed.FS

func init() {
	for _, v := range Versions {
		b, err := schemaFiles.ReadFile("schema/" + v.Kbl + "/kbl.schema.json")
		if err != nil {
			panic(err)
		}
		if v.schema, err = jsonschema.Compile(b); err != nil {
			panic(err)
		}
		v.schemaJSON = b
	}
	if Versions[len(Versions)-1].Kbl != model.FormatVersion || Versions[0].Kbl != model.OldestFormatVersion {
		panic("kbljson: Versions do not run from model.OldestFormatVersion to model.FormatVersion")
	}
}

// VersionOf returns the version whose `kbl` value is kbl, nil for one this package does not read.
func VersionOf(kbl string) *Version {
	for _, v := range Versions {
		if v.Kbl == kbl {
			return v
		}
	}
	return nil
}

// reads is the list of versions read, "0.12 and 0.13".
func reads() string {
	var list []string
	for _, v := range Versions {
		list = append(list, v.Kbl)
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}

// notRead is the error message for a `kbl` value this package does not read. Formats 0.4 to 0.8 are withdrawn (kbl
// D334): their files are brought over by hand (the spec's RECIPES.md), so the message names the version and no
// conversion.
func notRead(kbl string) string {
	newest := Versions[len(Versions)-1]
	return fmt.Sprintf("format version %q is not read by this yakbd: it reads formats %s (\"kbl\": %q, \"$schema\": %s); "+
		"formats 0.1 to 0.8 are withdrawn, and a newer format needs a newer yakbd", kbl, reads(), newest.Kbl, newest.SchemaID)
}

// Added are the members a format version added, by JSON Pointer: a file of an older version that has one gets the
// schema's "unknown property" error with the fix.
var Added = map[string][]string{
	"0.13": {"/targets/keyd"},
}

// AddedKinds are the loss kinds and families a format version added: an older file whose onLoss names one gets the
// schema's error with the fix.
var AddedKinds = map[string][]string{
	"0.13": model.KindsAddedIn013,
}

// AddedFormats are the values of metadata.provenance.format a format version added.
var AddedFormats = map[string][]string{
	"0.13": {"keyd"},
}

// Validate checks the bytes of a `.kbl.json` file: UTF-8 without a byte-order mark (§1), no lone surrogate escape
// (§2.1), and the schema of the version the file names (closed objects: unknown properties are errors, §1, §1.1).
// A file whose `kbl` is a string this package does not read gets one error and no schema check; a file without a
// `kbl` string is checked with the newest schema, which reports it. A member, loss kind or provenance format of a
// later version in an older file is the schema's error with the fix (raise `kbl` and `$schema`). Entries are of
// kind Diagnostic with codes "kbl.*"; the path is a JSON Pointer.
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
	v := Versions[len(Versions)-1]
	if obj, ok := doc.(map[string]any); ok {
		if k, ok := obj["kbl"].(string); ok {
			if v = VersionOf(k); v == nil {
				r.Errorf("kbl.schema", w("/kbl"), "%s", notRead(k))
				return r
			}
		}
	}
	for _, e := range v.schema.Validate(doc) {
		if since := laterVersion(v, func(later *Version) bool { return e.Message == "unknown property" && has(Added[later.Kbl], e.Path) }); since != nil {
			r.Errorf("kbl.schema", w(e.Path), "%s: a member of format %s; set \"kbl\" to %q and \"$schema\" to %s", e.Message, since.Kbl, since.Kbl, since.SchemaID)
			continue
		}
		if i := strings.LastIndex(e.Path, "/onLoss/kinds/"); i >= 0 {
			kind := strings.ReplaceAll(strings.ReplaceAll(e.Path[i+len("/onLoss/kinds/"):], "~1", "/"), "~0", "~")
			if since := laterVersion(v, func(later *Version) bool { return has(AddedKinds[later.Kbl], kind) }); since != nil {
				r.Errorf("kbl.schema", w(e.Path), "%s is a loss kind of format %s; set \"kbl\" to %q and \"$schema\" to %s", kind, since.Kbl, since.Kbl, since.SchemaID)
				continue
			}
		}
		if e.Path == "/metadata/provenance/format" {
			f := provenanceFormat(doc)
			if since := laterVersion(v, func(later *Version) bool { return has(AddedFormats[later.Kbl], f) }); since != nil {
				r.Errorf("kbl.schema", w(e.Path), "the format %q is a value of format %s; set \"kbl\" to %q and \"$schema\" to %s", f, since.Kbl, since.Kbl, since.SchemaID)
				continue
			}
		}
		r.Errorf("kbl.schema", w(e.Path), "%s", e.Message)
	}
	return r
}

// laterVersion returns the first version after v for which added holds, nil for none.
func laterVersion(v *Version, added func(*Version) bool) *Version {
	seen := false
	for _, later := range Versions {
		if !seen {
			seen = later == v
			continue
		}
		if added(later) {
			return later
		}
	}
	return nil
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// provenanceFormat is the string at /metadata/provenance/format of a decoded document, "" for none.
func provenanceFormat(doc any) string {
	m, _ := doc.(map[string]any)
	md, _ := m["metadata"].(map[string]any)
	p, _ := md["provenance"].(map[string]any)
	f, _ := p["format"].(string)
	return f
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
