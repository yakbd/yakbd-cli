package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestKLCExportPolicy: a Windows kind of the build behind a .klc export is lowered by targets.klc.onLoss, by
// targets.windows.onLoss, by the file's onLoss and by -accept, and refused by default with the way through
// (SPEC §17.2; before, targets.windows was undone and targets.klc gave exit 1 with no error).
func TestKLCExportPolicy(t *testing.T) {
	b, err := os.ReadFile("../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, change func(doc map[string]any)) string {
		var doc map[string]any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		tg, _ := doc["targets"].(map[string]any)
		if tg == nil {
			tg = map[string]any{}
			doc["targets"] = tg
		}
		w, _ := tg["windows"].(map[string]any)
		if w == nil {
			w = map[string]any{}
			tg["windows"] = w
		}
		w["keys"] = map[string]any{"KeyQ": map[string]any{"vk": "W"}} // KeyQ and KeyW both W: windows.vkDuplicate
		if _, ok := tg["klc"]; !ok {
			tg["klc"] = map[string]any{} // the .klc output is added (SPEC §16)
		}
		change(doc)
		out, _ := json.Marshal(doc)
		p := filepath.Join(dir, name+".kbl.json")
		if err := os.WriteFile(p, out, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	accept := map[string]any{"kinds": map[string]any{"windows.vkDuplicate": "accept"}}
	target := func(name string) func(map[string]any) {
		return func(doc map[string]any) {
			tg := doc["targets"].(map[string]any)
			s, _ := tg[name].(map[string]any)
			if s == nil {
				s = map[string]any{}
				tg[name] = s
			}
			s["onLoss"] = accept
		}
	}
	def := write("def", func(map[string]any) {})
	for _, c := range []struct {
		name string
		args []string
		code int
	}{
		{"default", []string{def}, ExitError},
		{"-accept", []string{"-accept", "windows.vkDuplicate", def}, ExitOK},
		{"targets.klc", []string{write("tklc", target("klc"))}, ExitOK},
		{"targets.windows", []string{write("twin", target("windows"))}, ExitOK},
		{"file", []string{write("file", func(doc map[string]any) { doc["onLoss"] = accept })}, ExitOK},
	} {
		out := filepath.Join(dir, c.name+".klc")
		code, _, errOut := run(append(append([]string{"convert"}, c.args...), out)...)
		_, statErr := os.Stat(out)
		if code != c.code || (code == ExitOK) != (statErr == nil) {
			t.Errorf("%s: exit %d (want %d), .klc written %v\n%s", c.name, code, c.code, statErr == nil, errOut)
		}
		if code == ExitError && !strings.Contains(errOut, `in the file: set targets.windows.onLoss.kinds["windows.vkDuplicate"]`) {
			t.Errorf("%s: no way through:\n%s", c.name, errOut)
		}
	}
}
