package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

// withOutputs writes a copy of the layout file path (any format the tool reads) into dir as a .kbl.json file that
// adds the members, as a person adds an output to a file (SPEC §16), and returns its path.
func withOutputs(t *testing.T, path, dir string, members ...string) string {
	t.Helper()
	l, r := readLayout(path, "")
	if l == nil {
		t.Fatalf("%s: %s", path, r.Summary())
	}
	for _, m := range members {
		l.Add(m)
	}
	out, wr := kbljson.Write(l)
	if out == nil {
		t.Fatalf("%s: %s", path, wr.Summary())
	}
	name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".kbl.json"), filepath.Ext(path))
	p := filepath.Join(dir, name+"+"+strings.Join(members, "+")+".kbl.json")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// coreOnly writes a copy of a .kbl.json file without targets.
func coreOnly(t *testing.T, path, dir string) string {
	t.Helper()
	b, _ := os.ReadFile(path)
	l, r := kbljson.Read(b, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	l.Targets = nil
	out, wr := kbljson.Write(l)
	if out == nil {
		t.Fatal(wr.Summary())
	}
	p := filepath.Join(dir, "core-"+filepath.Base(path))
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// notAddedEntry reads a -report file and returns detail.member of its target.notAdded entry ("-" for none).
func notAddedEntry(t *testing.T, report string) string {
	t.Helper()
	b, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Entries []struct {
			Kind     string         `json:"kind"`
			Severity string         `json:"severity"`
			Detail   map[string]any `json:"detail"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	for _, e := range rep.Entries {
		if e.Kind == "target.notAdded" {
			if e.Severity != "error" {
				t.Errorf("target.notAdded is %s", e.Severity)
			}
			m, _ := e.Detail["member"].(string)
			return m
		}
	}
	return "-"
}

// TestNotAdded: every build target and every written format refuses a file that does not add its member, with
// target.notAdded (detail.member) in the report and nothing written; with the member added the refusal is gone
// (SPEC §16, kbl D335).
func TestNotAdded(t *testing.T) {
	dir := t.TempDir()
	core := coreOnly(t, example, dir)
	for _, tn := range model.BuildTargets {
		for _, cmd := range []string{"compile", "installer", "validate", "pin"} {
			rep := filepath.Join(dir, cmd+"-"+tn+".json")
			out := filepath.Join(dir, cmd+"-"+tn)
			args := []string{cmd, "-target", tn, "-report", rep, core}
			switch cmd {
			case "compile", "installer":
				args = append(args[:len(args)-1], "-o", out, core)
			case "pin":
				args = append(args, out+".kbl.json")
			}
			code, _, errOut := run(args...)
			if cmd == "installer" && code == ExitUsage && strings.Contains(errOut, "has no installer command") {
				continue
			}
			if code != ExitError || notAddedEntry(t, rep) != tn || !strings.Contains(errOut, `"targets": {"`+tn+`": {}}`) {
				t.Errorf("%s -target %s of a core-only file: exit %d, member %q\n%s", cmd, tn, code, notAddedEntry(t, rep), errOut)
			}
			if _, err := os.Stat(out); err == nil {
				t.Errorf("%s -target %s wrote %s", cmd, tn, out)
			}
			if _, err := os.Stat(out + ".kbl.json"); err == nil {
				t.Errorf("%s -target %s wrote %s.kbl.json", cmd, tn, out)
			}
		}
	}
	for _, f := range formats {
		if f.write == nil || f.target == "" {
			continue
		}
		rep := filepath.Join(dir, "convert-"+f.name+".json")
		out := filepath.Join(dir, "out-"+f.name+f.ext)
		code, _, errOut := run("convert", "-to", f.name, "-report", rep, core, out)
		if code != ExitError || notAddedEntry(t, rep) != f.target {
			t.Errorf("convert to %s of a core-only file: exit %d, member %q\n%s", f.name, code, notAddedEntry(t, rep), errOut)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("convert to %s wrote %s", f.name, out)
		}
		// with the member, no target.notAdded (the output may still fail for its own reasons)
		with := withOutputs(t, core, dir, f.target)
		run("convert", "-to", f.name, "-report", rep, with, filepath.Join(dir, "with-"+f.name+f.ext))
		if m := notAddedEntry(t, rep); m != "-" {
			t.Errorf("convert to %s with targets.%s: target.notAdded %q", f.name, f.target, m)
		}
	}
	// A core-only file validates without a target; a build that names none has none to build.
	if code, out, errOut := run("validate", core); code != ExitOK || !strings.Contains(out, "valid") {
		t.Errorf("validate of a core-only file: exit %d\n%s", code, errOut)
	}
	rep := filepath.Join(dir, "none.json")
	if code, _, errOut := run("compile", "-report", rep, "-o", filepath.Join(dir, "none"), core); code != ExitError || notAddedEntry(t, rep) != "" ||
		!strings.Contains(errOut, "adds no build target") {
		t.Errorf("compile of a core-only file: exit %d\n%s", code, errOut)
	}
	// The only added build target is the default; several must be named.
	mac := withOutputs(t, core, dir, "macos", "klc")
	if code, out, errOut := run("compile", "-o", filepath.Join(dir, "mac"), mac); code != ExitOK || !strings.Contains(out, ".bundle") {
		t.Errorf("compile of a file that adds macos: exit %d\n%s\n%s", code, out, errOut)
	}
	two := withOutputs(t, core, dir, "macos", "xkb")
	if code, _, errOut := run("compile", "-o", filepath.Join(dir, "two"), two); code != ExitUsage || !strings.Contains(errOut, "several build targets (macos, xkb)") {
		t.Errorf("compile of a file that adds two: exit %d\n%s", code, errOut)
	}
	// A foreign input adds only its own member: a build for another target says how to add it.
	if code, _, errOut := run("compile", "-target", "macos", "-o", filepath.Join(dir, "k"), kbdtst); code != ExitError ||
		!strings.Contains(errOut, "the input is a klc file, which adds only windows and klc") {
		t.Errorf("compile -target macos of a .klc: exit %d\n%s", code, errOut)
	}
}

// TestImportAddsItsMember: a conversion to .kbl.json adds the member of its source format and no other (SPEC §16,
// kbl D338); kbl to kbl adds nothing.
func TestImportAddsItsMember(t *testing.T) {
	dir := t.TempDir()
	check := func(name string, args []string, out string, want ...string) {
		t.Helper()
		code, _, errOut := run(append(append([]string{"convert"}, args...), out)...)
		if code != ExitOK {
			t.Fatalf("%s: exit %d\n%s", name, code, errOut)
		}
		b, _ := os.ReadFile(out)
		l, r := kbljson.Read(b, out)
		if l == nil {
			t.Fatalf("%s: %s", name, r.Summary())
		}
		if got := l.Added(); !slices.Equal(got, want) {
			t.Errorf("%s adds %v, want %v", name, got, want)
		}
	}
	check("klc", []string{kbdtst}, filepath.Join(dir, "klc.kbl.json"), "windows", "klc")
	check("cldr", []string{cldrPT}, filepath.Join(dir, "cldr.kbl.json"), "cldr")
	check("xkb", []string{"-from", "xkb", "-variant", "nodeadkeys", xkbFO}, filepath.Join(dir, "xkb.kbl.json"), "xkb")
	check("kmn", []string{"../../testdata/third_party/keymanapp-keyboards/basic_kbdcz/basic_kbdcz.kmn"}, filepath.Join(dir, "kmn.kbl.json"), "keyman")
	check("kbdgen", []string{faoBundle}, filepath.Join(dir, "kbdgen.kbl.json"), "kbdgen")
	check("kps", []string{"../../testdata/third_party/keymanapp-keyboards/basic_kbdcz/basic_kbdcz.kps"}, filepath.Join(dir, "kps.kbl.json"), "keyman")
	check("dof", []string{"../../testdata/dof/skerry.dof"}, filepath.Join(dir, "dof.kbl.json"), "dof")
	check("keylayout", []string{"../../testdata/third_party/keylayout/de-coding.keylayout/de-coding.keylayout"}, filepath.Join(dir, "keylayout.kbl.json"), "macos")
	check("kcm", []string{"../../testdata/third_party/aosp-kcm/keyboard_layout_french_ca.kcm"}, filepath.Join(dir, "kcm.kbl.json"), "android")
	check("keymantouch", []string{"../../testdata/third_party/keymanapp-keyboards/sil_ipa/sil_ipa.keyman-touch-layout"}, filepath.Join(dir, "touch.kbl.json"), "keyman")
	check("akl", []string{"../../testdata/kbl-spec/formats/akl/lyng.jsonc"}, filepath.Join(dir, "akl.kbl.json"), "akl")
	// A DLL adds windows only.
	if code, _, e := run("compile", "-q", "-o", dir, "-build", "x64", kbdtst); code != ExitOK {
		t.Fatal(e)
	}
	check("dll", []string{"-langid", "0409", filepath.Join(dir, "x64", "kbdtst.dll")}, filepath.Join(dir, "dll.kbl.json"), "windows")
	// A keymap.json adds qmk only, also when the board file (-board) adds other outputs.
	if err := os.WriteFile(filepath.Join(dir, "info.json"), []byte(testBoard), 0o644); err != nil {
		t.Fatal(err)
	}
	board := filepath.Join(dir, "board.kbl.json")
	if code, _, e := run("pin", "-target", "qmk", "-board", filepath.Join(dir, "info.json"), "-keyboard", "test/board",
		"-host", "../../testdata/kbl-spec/examples/qmk-ortho-altgr-layer.kbl.json",
		addMembers(t, "../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json", dir, "qmk", "kanata", "macos", "via"), board); code != ExitOK {
		t.Fatal(e)
	}
	km := filepath.Join(dir, "keymap.json")
	if code, _, e := run("compile", "-q", "-target", "qmk", "-o", km, board); code != ExitOK {
		t.Fatal(e)
	}
	check("qmk", []string{"-board", board, km}, filepath.Join(dir, "qmk.kbl.json"), "qmk")
	check("kbl", []string{coreOnly(t, example, dir)}, filepath.Join(dir, "kbl.kbl.json"))
	check("kbl with outputs", []string{example}, filepath.Join(dir, "kbl2.kbl.json"), "windows")
}

// TestTargetsLayout: targets -layout lists the outputs a file adds.
func TestTargetsLayout(t *testing.T) {
	dir := t.TempDir()
	f := withOutputs(t, example, dir, "klc", "macos")
	code, out, errOut := run("targets", "-layout", f)
	if code != ExitOK || out != "windows\ttarget\nklc\tformat\nmacos\ttarget\n" {
		t.Errorf("targets -layout: exit %d %q %s", code, out, errOut)
	}
	code, out, _ = run("targets", "-json", "-layout", f)
	var a Added
	if code != ExitOK || json.Unmarshal([]byte(out), &a) != nil || !slices.Equal(a.BuildTargets, []string{"windows", "macos"}) ||
		!slices.Equal(a.Outputs, []string{"windows", "klc", "macos"}) {
		t.Errorf("targets -json -layout: exit %d %s", code, out)
	}
}

// addMembers writes a copy of the .kbl.json file path into dir with the members added to targets as {} where absent,
// changing nothing else in the document, and returns its path.
func addMembers(t *testing.T, path, dir string, members ...string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	tg, _ := doc["targets"].(map[string]any)
	if tg == nil {
		tg = map[string]any{}
		doc["targets"] = tg
	}
	for _, m := range members {
		if _, ok := tg[m]; !ok {
			tg[m] = map[string]any{}
		}
	}
	out, _ := json.MarshalIndent(doc, "", "  ")
	p := filepath.Join(dir, "m-"+filepath.Base(path))
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
