package wintarget

import (
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/windows"
	"github.com/yakbd/yakbd-cli/target/windows/build"
)

// minimal reads examples/minimal-qwerty with targets.windows replaced by w.
func minimal(t *testing.T, w map[string]any) *model.Layout {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["targets"] = map[string]any{"windows": w}
	if b, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, "t")
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

func codes(r *loss.Report) map[string]loss.Severity {
	out := map[string]loss.Severity{}
	for _, e := range r.Entries {
		if s, ok := out[e.Code]; !ok || e.Severity > s {
			out[e.Code] = e.Severity
		}
	}
	return out
}

var accept = &model.OnLoss{Kinds: map[string]string{"windows.*": "accept"}}

// TestValidateAgreesWithInstaller: validate -target windows reports what the installer build reports, with the same
// errors (SPEC §17.1, D312): the machine kinds (installer.empty) and the installation rules (windows.registrationInvalid).
func TestValidateAgreesWithInstaller(t *testing.T) {
	for _, c := range []struct {
		name, code string
		w          map[string]any
	}{
		{"builds x64 only", "installer.empty", map[string]any{"builds": []string{"x64"}, "registration": map[string]any{"langId": "0409"}}},
		{"layoutId 0000", "windows.registrationInvalid", map[string]any{"registration": map[string]any{"langId": "0409", "layoutId": "0000"}}},
		{"LANGID 1000", "windows.registrationInvalid", map[string]any{"registration": map[string]any{"langId": "1000"}}},
	} {
		for _, cmd := range []string{"validate", "installer"} {
			fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
			cm := Target{}.Command(cmd, fs)
			if err := cm.Check(); err != nil {
				t.Fatal(err)
			}
			j := &target.Job{Layout: minimal(t, c.w), Report: &loss.Report{}, ToolName: "yakbd test"}
			res := cm.Run(j)
			if res != nil || codes(j.Report)[c.code] != loss.Error {
				t.Errorf("%s, %s: want error %s:\n%s", c.name, cmd, c.code, j.Report.Summary())
			}
		}
	}
}

// TestPinAcceptsRegistrationInvalid: pin applies the file's onLoss to the installation rules' entries too.
func TestPinAcceptsRegistrationInvalid(t *testing.T) {
	for _, onLoss := range []any{nil, map[string]any{"kinds": map[string]any{"windows.registrationInvalid": "accept"}}} {
		w := map[string]any{"registration": map[string]any{"langId": "0409", "layoutId": "0000"}}
		if onLoss != nil {
			w["onLoss"] = onLoss
		}
		j := &target.Job{Layout: minimal(t, w), Report: &loss.Report{}}
		pinCmd{}.Run(j)
		if got, want := j.Report.HasErrors(), onLoss == nil; got != want {
			t.Errorf("onLoss %v: errors %v, want %v:\n%s", onLoss, got, want, j.Report.Summary())
		}
	}
}

// TestArchitectureUnsupportedAccepted: a build the tool cannot make, accepted, leaves the other builds made.
func TestArchitectureUnsupportedAccepted(t *testing.T) {
	l := minimal(t, map[string]any{"registration": map[string]any{"langId": "0409"}})
	lr, r := build.Lower(l, build.Options{})
	if lr == nil {
		t.Fatal(r.Summary())
	}
	res := lr.DLL
	for _, p := range []*model.OnLoss{nil, accept} {
		set := compileSet(l, res, []windows.Target{windows.TargetX86, windows.TargetARM64}, p, false)
		if sev := codes(set.Report)["windows.architectureUnsupported"]; p == nil && sev != loss.Error || p != nil && sev != loss.Accepted {
			t.Errorf("policy %v: severity %v", p, sev)
		}
		if len(set.Builds) != 1 || set.Builds[0].Target != windows.TargetX86 {
			t.Errorf("policy %v: builds %v", p, set.Builds)
		}
	}
}
