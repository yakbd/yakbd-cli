package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/internal/update"
	"github.com/yakbd/yakbd-cli/jsonschema"
)

// manifestSchema is the JSON Schema of release.json, the json block of docs/updates.md.
func manifestSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	b, err := os.ReadFile("../../docs/updates.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)\n```json\n(.*?)\n```\n").FindSubmatch(b)
	if m == nil {
		t.Fatal("docs/updates.md: no json block")
	}
	s, err := jsonschema.Compile(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func validate(t *testing.T, s *jsonschema.Schema, b []byte) []jsonschema.Error {
	t.Helper()
	doc, err := jsonschema.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(doc)
}

// TestManifest: -manifest writes release.json for the files of a folder, valid against the documented schema, and
// readable by the update check; SHA256SUMS of the release lists it.
func TestManifest(t *testing.T) {
	s := manifestSchema(t)
	dir := t.TempDir()
	for n, c := range map[string]string{"yakbd-gui-setup.exe": "exe", "yakbd-gui-linux-x86_64.AppImage": "app", "SHA256SUMS": "old", "release.json": "old"} {
		os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644)
	}
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	if err := writeManifest(dir, "yakbd-gui", "0.4.0"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "release.json"))
	if errs := validate(t, s, b); len(errs) > 0 {
		t.Errorf("%s: %v", b, errs)
	}
	m, err := update.ParseManifest(b, update.Products["editor"])
	if err != nil || len(m.Assets) != 2 || m.Assets["yakbd-gui-setup.exe"].Size != 3 {
		t.Errorf("%+v %v", m, err)
	}
	assets := map[string][]byte{"yakbd-linux-amd64.tar.gz": []byte("x")}
	if assets["release.json"], err = update.NewManifest("yakbd", "0.4.0-rehearsal.1", assets); err != nil {
		t.Fatal(err)
	}
	if errs := validate(t, s, assets["release.json"]); len(errs) > 0 {
		t.Errorf("rehearsal: %v", errs)
	}
	if !strings.Contains(string(sums(assets)), "  release.json\n") {
		t.Error("SHA256SUMS does not list release.json")
	}
	for _, bad := range [][2]string{{"yakbd", "0.4.0-preview.1"}, {"gui", "0.4.0"}} {
		if err := writeManifest(dir, bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	// The schema refuses what a reader refuses.
	for _, doc := range []string{
		`{"format":2,"product":"yakbd","version":"0.4.0","tag":"v0.4.0","page":"https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.0","assets":{"a":{"size":1,"sha256":"` + strings.Repeat("0", 64) + `"}}}`,
		`{"format":1,"product":"yakbd","version":"0.4.0-preview.1","tag":"v0.4.0","page":"https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.0","assets":{}}`,
		`{"format":1,"product":"yakbd","version":"0.4.0","tag":"v0.4.0","page":"https://example.com/","assets":{}}`,
		`{"format":1,"product":"yakbd","version":"0.4.0","tag":"v0.4.0","page":"https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.0","assets":{"SHA256SUMS":{"size":1,"sha256":"` + strings.Repeat("0", 64) + `"}}}`,
	} {
		if len(validate(t, s, []byte(doc))) == 0 {
			t.Errorf("schema accepts %s", doc)
		}
	}
}
