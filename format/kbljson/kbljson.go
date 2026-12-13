// Package kbljson reads and writes `.kbl.json` files, the YAKBD canonical format (kbl-spec). It reads every format
// version it implements (0.4 to 0.8, SPEC §1.1): a file is checked against the schema of the version its `kbl` names, and a
// `kbl` it does not implement is an error (D3, D108). The withdrawn previews 0.1 to 0.3 are not read; their error
// says how such a file becomes a 0.4 file (kbl COMPATIBILITY.md, D281).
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

// Version is one format version this package implements.
type Version struct {
	Kbl string // the `kbl` value
	// SchemaID is the `$id` of its schema.
	SchemaID string
	// SchemaCommit is the kbl-spec commit the embedded schema was copied from.
	SchemaCommit string
	schemaJSON   []byte
	schema       *jsonschema.Schema
}

// Versions are the format versions this package reads, oldest first; their schemas are embedded unchanged from
// kbl-spec `schema/<version>/kbl.schema.json`. A later format version is added to the list.
var Versions = []*Version{
	{Kbl: "0.4", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.4/kbl.schema.json",
		SchemaCommit: "c3ae9fe7f317f8ce99ba12b098d69b6f55febdb8"}, // tag v0.4.0
	{Kbl: "0.5", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.5/kbl.schema.json",
		SchemaCommit: "217599bf7df2876ab962d0c4579bde8b70793f08"}, // tag v0.5.0
	{Kbl: "0.6", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.6/kbl.schema.json",
		SchemaCommit: "a248fe3d8e03e470bb96469fc2a32e61c9f9e53e"}, // tag v0.6.0
	{Kbl: "0.7", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.7/kbl.schema.json",
		SchemaCommit: "11f1541a267b016a51ad1258369b121eedd9417b"}, // tag v0.7.0
	{Kbl: "0.8", SchemaID: "https://yakbd.github.io/kbl-spec/schema/0.8/kbl.schema.json",
		SchemaCommit: "5d646381c5d875c7aa621a23a6cf0ffe8b01c22f"}, // main; tag v0.8.0 at release
}

// Withdrawn are the `kbl` values of the withdrawn previews (D281): such a file means the same as a 0.4 file once its
// `kbl` and `$schema` name 0.4, and the tool says so instead of reading it.
var Withdrawn = []string{"0.1", "0.2", "0.3"}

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
	if Versions[len(Versions)-1].Kbl != model.NewestFormatVersion || Versions[0].Kbl != model.FormatVersion {
		panic("kbljson: Versions do not run from model.FormatVersion to model.NewestFormatVersion")
	}
}

// VersionOf returns the implemented version whose `kbl` value is kbl, nil for none.
func VersionOf(kbl string) *Version {
	for _, v := range Versions {
		if v.Kbl == kbl {
			return v
		}
	}
	return nil
}

// notRead is the error message for a `kbl` value this package does not implement: for a withdrawn preview, how the
// file becomes a 0.4 file (the two strings of kbl COMPATIBILITY.md); else that a newer yakbd may read it.
func notRead(kbl string) string {
	oldest := Versions[0]
	var list []string
	for _, v := range Versions {
		list = append(list, v.Kbl)
	}
	reads := strings.Join(list, ", ")
	for _, w := range Withdrawn {
		if w == kbl {
			return fmt.Sprintf("format version %q is not read by this yakbd (it reads %s); %s–%s files become %s files by changing \"kbl\" to %q and \"$schema\" to %s",
				kbl, reads, Withdrawn[0], Withdrawn[len(Withdrawn)-1], oldest.Kbl, oldest.Kbl, oldest.SchemaID)
		}
	}
	return fmt.Sprintf("format version %q is not read by this yakbd (it reads %s); a newer yakbd may read it", kbl, reads)
}

// Validate checks the bytes of a `.kbl.json` file: UTF-8 without a byte-order mark (§1), no lone surrogate escape
// (§2.1), and the schema of the version the file names (closed objects: unknown properties are errors, §1, §1.1).
// A file without a `kbl` string is checked with the newest schema, which reports it. Entries are of kind
// Diagnostic with codes "kbl.*"; the path is a JSON Pointer.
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
		if since := addedIn(v, e); since != nil {
			r.Errorf("kbl.schema", w(e.Path), "%s: a member of format %s; set \"kbl\" to %q and \"$schema\" to %s", e.Message, since.Kbl, since.Kbl, since.SchemaID)
			continue
		}
		if since, kind := kindAddedIn(v, e); since != nil {
			family := strings.SplitN(kind, ".", 2)[0] + ".*"
			if newFamily(since, family) {
				r.Errorf("kbl.schema", w(e.Path), "%s is a loss kind of format %s; set \"kbl\" to %q and \"$schema\" to %s", kind, since.Kbl, since.Kbl, since.SchemaID)
				continue
			}
			r.Errorf("kbl.schema", w(e.Path), "%s is a loss kind of format %s; set \"kbl\" to %q and \"$schema\" to %s, or name it by its family (\"%s\")", kind, since.Kbl, since.Kbl, since.SchemaID, family)
			continue
		}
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

// ErrNotImplemented is returned by the parts of phase 2 that do not exist yet.
var ErrNotImplemented = fmt.Errorf("kbljson: decoding into the model is not implemented yet")

// Added are the members a format version added, by JSON Pointer: a file of an
// older version that has one gets the schema's "unknown property" error with the fix.
var Added = map[string][]string{
	"0.5": {"/targets/windows/indicatorIcon"},
	"0.8": {"/targets/hostLayout", "/targets/qmk", "/targets/kanata", "/targets/dof", "/targets/akl", "/metadata/year", "/metadata/url"},
}

// AddedKinds are the loss kinds a format version added: an older file whose onLoss names one gets the schema's
// error with the fix.
var AddedKinds = map[string][]string{
	"0.6": model.KindsAddedIn06,
	"0.7": model.KindsAddedIn07,
	"0.8": append(append([]string(nil), model.KindsAddedIn08...), model.FamiliesAddedIn08...),
}

// kindAddedIn returns the later version that added the loss kind a schema error at .../onLoss/kinds/<kind> names, and
// the kind; nil when none did.
func kindAddedIn(v *Version, e jsonschema.Error) (*Version, string) {
	i := strings.LastIndex(e.Path, "/onLoss/kinds/")
	if i < 0 {
		return nil, ""
	}
	kind := strings.ReplaceAll(strings.ReplaceAll(e.Path[i+len("/onLoss/kinds/"):], "~1", "/"), "~0", "~")
	seen := false
	for _, later := range Versions {
		if !seen {
			seen = later == v
			continue
		}
		for _, k := range AddedKinds[later.Kbl] {
			if k == kind {
				return later, kind
			}
		}
	}
	return nil, ""
}

// addedIn returns the version that added the unknown member of a schema error in a file of version v, nil when
// none did.
func addedIn(v *Version, e jsonschema.Error) *Version {
	if e.Message != "unknown property" {
		return nil
	}
	seen := false
	for _, later := range Versions {
		if !seen {
			seen = later == v
			continue
		}
		for _, p := range Added[later.Kbl] {
			if p == e.Path {
				return later
			}
		}
	}
	return nil
}

// newFamily reports whether the family pattern ("qmk.*") is itself new in version v: naming it is no way for an
// older file.
func newFamily(v *Version, family string) bool {
	for _, k := range AddedKinds[v.Kbl] {
		if k == family {
			return true
		}
	}
	return false
}
