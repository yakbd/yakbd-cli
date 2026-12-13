package kbljson

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExamplesValidate(t *testing.T) {
	files := exampleFiles()
	if len(files) < 4 {
		t.Fatalf("examples missing: %v", files)
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if r := Validate(b, filepath.Base(f)); len(r.Entries) != 0 {
			t.Errorf("%s:\n%s", f, r.Summary())
		}
	}
}

func TestValidateRejects(t *testing.T) {
	ok := `{"kbl":"0.12","metadata":{"id":"en","name":"x"}}`
	tests := []struct{ name, doc, code, path string }{
		{"unknown property", `{"kbl":"0.12","metadata":{"id":"en","name":"x"},"colour":1}`, "kbl.schema", "/colour"},
		{"missing metadata", `{"kbl":"0.12"}`, "kbl.schema", ""},
		{"unknown version", `{"kbl":"9.9","metadata":{"id":"en","name":"x"}}`, "kbl.schema", "/kbl"},
		{"version not a string", `{"kbl":2,"metadata":{"id":"en","name":"x"}}`, "kbl.schema", "/kbl"},
		{"unknown target", `{"kbl":"0.12","metadata":{"id":"en","name":"x"},"targets":{"amiga":{}}}`, "kbl.schema", "/targets"},
		{"lone high", `{"kbl":"0.12","metadata":{"id":"en","name":"\ud83d"}}`, "kbl.loneSurrogate", ""},
		{"lone low", `{"kbl":"0.12","metadata":{"id":"en","name":"a\ude00"}}`, "kbl.loneSurrogate", ""},
		{"bom", "\xef\xbb\xbf" + ok, "kbl.bom", ""},
		{"not json", `{"kbl":`, "kbl.json", ""},
		{"trailing", ok + `{}`, "kbl.json", ""},
	}
	for _, tt := range tests {
		r := Validate([]byte(tt.doc), "t")
		found := false
		for _, e := range r.Entries {
			if e.Code == tt.code && strings.HasPrefix(e.Where.Path, tt.path) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want %s at %s, got\n%s", tt.name, tt.code, tt.path, r.Summary())
		}
	}
	if r := Validate([]byte(`{"kbl":"0.12","metadata":{"id":"en","name":"\ud83d\ude00 \\ud83d"}}`), "t"); len(r.Entries) != 0 {
		t.Errorf("a pair or an escaped backslash was taken as a lone surrogate: %s", r.Summary())
	}
	if r := Validate([]byte(ok), "t"); len(r.Entries) != 0 {
		t.Errorf("minimal file: %s", r.Summary())
	}
}

func TestExamplesRoundTrip(t *testing.T) {
	files := exampleFiles()
	for _, f := range files {
		b, _ := os.ReadFile(f)
		l, r := Read(b, f)
		if l == nil {
			t.Fatalf("%s: %s", f, r.Summary())
		}
		out, wr := Write(l)
		if out == nil {
			t.Fatalf("%s: %s", f, wr.Summary())
		}
		if !SameJSON(b, out) {
			t.Errorf("%s: written file differs from the original at %s", f, DiffJSON(b, out))
		}
		l2, _ := Read(out, f)
		out2, _ := Write(l2)
		if string(out) != string(out2) {
			t.Errorf("%s: second write differs", f)
		}
	}
}

// exampleFiles are the specification's examples copied to testdata: examples/*.kbl.json and examples/reference/*.kbl.json.
func exampleFiles() []string {
	files, _ := filepath.Glob("../../testdata/kbl-spec/examples/*.kbl.json")
	ref, _ := filepath.Glob("../../testdata/kbl-spec/examples/reference/*.kbl.json")
	return append(files, ref...)
}

// TestIntegerWithFraction: the schema's integers include 1.0 and 1e0; the model reads them as integers.
func TestIntegerWithFraction(t *testing.T) {
	b, err := os.ReadFile("../../testdata/kbl-spec/examples/windows-features.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1.0", "1e0", "10E-1"} {
		doc := strings.Replace(string(b), `"kbdVersion": 1,`, `"kbdVersion": `+n+`,`, 1)
		l, r := Read([]byte(doc), "t")
		if l == nil || l.Targets.Windows.KbdVersion == nil || *l.Targets.Windows.KbdVersion != 1 {
			t.Errorf("kbdVersion %s: %s", n, r.Summary())
		}
	}
}

// TestIntegerMaxima: the six integers 0.7 gives a maximum (kbl D319) refuse a larger value as a schema error that
// names the member, never as kbl.decode, and read at the maximum.
func TestIntegerMaxima(t *testing.T) {
	file := func(prov, lp, tc, typ, sub string) string {
		return `{"kbl": "0.12", "metadata": {"id": "en-t-k0-max", "name": "Maxima",
  "provenance": {"format": "cldr", "cldrConformsTo": ` + prov + `}},
 "keys": {"a": {"output": "a"}},
 "tests": [{"info": {"name": "t"}, "suites": [{"name": "s", "tests": [{"name": "x", "steps": [
   {"keystroke": {"key": "a", "longPress": ` + lp + `}}, {"keystroke": {"key": "a", "tapCount": ` + tc + `}}]}]}]}],
 "targets": {"cldr": {"conformsTo": 45},
  "windows": {"dispatcher": {"tables": [{"dllName": "x.dll", "type": ` + typ + `, "subType": ` + sub + `}]}}}}`
	}
	ok := []string{"999", "999", "999", "4294967295", "4294967295"}
	if l, r := Read([]byte(file(ok[0], ok[1], ok[2], ok[3], ok[4])), "t"); l == nil {
		t.Fatalf("at the maxima: %s", r.Summary())
	}
	huge := "99999999999999999999"
	for i, path := range []string{"/metadata/provenance/cldrConformsTo", "/tests/0/suites/0/tests/0/steps/0/keystroke",
		"/tests/0/suites/0/tests/0/steps/1/keystroke", "/targets/windows/dispatcher/tables/0/type", "/targets/windows/dispatcher/tables/0/subType"} {
		v := append([]string(nil), ok...)
		v[i] = huge
		l, r := Read([]byte(file(v[0], v[1], v[2], v[3], v[4])), "t")
		codes := strings.Join(r.Codes(), " ")
		if l != nil || strings.Contains(codes, "kbl.decode") || !strings.Contains(codes, "kbl.schema") {
			t.Errorf("%s: %s", path, r.Summary())
			continue
		}
		found := false
		for _, e := range r.Entries {
			found = found || strings.HasPrefix(e.Where.Path, path)
		}
		if !found {
			t.Errorf("%s: no entry at the member: %s", path, r.Summary())
		}
	}
	doc := strings.Replace(file(ok[0], ok[1], ok[2], ok[3], ok[4]), `"conformsTo": 45`, `"conformsTo": `+huge, 1)
	if l, r := Read([]byte(doc), "t"); l != nil || strings.Contains(strings.Join(r.Codes(), " "), "kbl.decode") {
		t.Errorf("targets.cldr.conformsTo: %s", r.Summary())
	}
}
