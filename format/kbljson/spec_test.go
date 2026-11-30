package kbljson

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yakbd/yakbd-cli/jsonschema"
)

// TestSchemaMatchesSpec fails when an embedded schema or the copied examples differ from the specification's, and
// checks the specification's schema test cases (testdata/schema/<version>/valid, invalid) with this reader.
// It runs when the spec repository is checked out next to this one (or YAKBD_SPEC_DIR names it).
func TestSchemaMatchesSpec(t *testing.T) {
	dir := specDir()
	if _, err := os.Stat(filepath.Join(dir, "SPEC.md")); err != nil {
		t.Skipf("specification not found (%v); set YAKBD_SPEC_DIR", err)
	}
	for _, v := range Versions {
		b, err := os.ReadFile(filepath.Join(dir, "schema", v.Kbl, "kbl.schema.json"))
		if err != nil {
			t.Logf("schema %s not in the checkout, not compared (%v): a draft version needs its spec branch", v.Kbl, err)
			continue
		}
		if string(b) != string(v.schemaJSON) {
			t.Errorf("format/kbljson/schema/%s/kbl.schema.json differs from %s; copy it and update its SchemaCommit", v.Kbl, dir)
		}
		for _, valid := range []bool{true, false} {
			sub := "invalid"
			if valid {
				sub = "valid"
			}
			cases, _ := filepath.Glob(filepath.Join(dir, "testdata", "schema", v.Kbl, sub, "*.json"))
			for _, c := range cases {
				data, _ := os.ReadFile(c)
				doc, err := jsonschema.Decode(data)
				if err != nil {
					t.Errorf("%s: %v", c, err)
					continue
				}
				// The case against its version's schema; a valid case also through Validate, which picks the schema itself.
				if errs := v.schema.Validate(doc); (len(errs) == 0) != valid {
					t.Errorf("%s/%s/%s: schema errors %v", v.Kbl, sub, filepath.Base(c), errs)
				}
				if r := Validate(data, filepath.Base(c)); valid && r.HasErrors() {
					t.Errorf("%s/%s/%s:\n%s", v.Kbl, sub, filepath.Base(c), r.Summary())
				}
			}
		}
	}
	// examples/*.kbl.json and examples/reference/*.kbl.json, both ways: every file copied unchanged, no file left over.
	copyDir := filepath.Join("..", "..", "testdata", "kbl-spec", "examples")
	for _, sub := range []string{"", "reference"} {
		examples, _ := filepath.Glob(filepath.Join(dir, "examples", sub, "*.kbl.json"))
		if len(examples) == 0 {
			t.Errorf("no examples in %s", filepath.Join(dir, "examples", sub))
		}
		for _, e := range examples {
			want, _ := os.ReadFile(e)
			got, err := os.ReadFile(filepath.Join(copyDir, sub, filepath.Base(e)))
			if err != nil || string(got) != string(want) {
				t.Errorf("testdata copy of %s differs", filepath.Join(sub, filepath.Base(e)))
			}
		}
		copies, _ := filepath.Glob(filepath.Join(copyDir, sub, "*.kbl.json"))
		for _, c := range copies {
			if _, err := os.Stat(filepath.Join(dir, "examples", sub, filepath.Base(c))); err != nil {
				t.Errorf("testdata copy %s is not in the specification", filepath.Join(sub, filepath.Base(c)))
			}
		}
	}
}

// specDir is YAKBD_SPEC_DIR, else the spec repository checked out next to this one, ../kbl-spec.
func specDir() string {
	if d := os.Getenv("YAKBD_SPEC_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "kbl-spec")
}
