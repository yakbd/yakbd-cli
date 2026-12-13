package typing_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/typing"
)

func examples(t *testing.T) []string {
	var files []string
	err := filepath.Walk("../testdata/kbl-spec/examples", func(p string, fi os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".kbl.json") {
			files = append(files, p)
		}
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("examples: %v", err)
	}
	return files
}

func read(t *testing.T, p string) *model.Layout {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, filepath.Base(p))
	if l == nil || r.HasErrors() {
		t.Fatalf("%s: %v", p, r.Err())
	}
	return l
}

func codes(r *loss.Report, code string) []loss.Entry {
	var out []loss.Entry
	for _, e := range r.Entries {
		if e.Code == code {
			out = append(out, e)
		}
	}
	return out
}

// TestExamplesPass: every test of the spec's examples passes, and at least one runs.
func TestExamplesPass(t *testing.T) {
	ran := 0
	for _, p := range examples(t) {
		l := read(t, p)
		r := typing.RunTests(l)
		for _, e := range codes(r, typing.KindFailed) {
			t.Errorf("%s: %s", p, e.String())
		}
		for _, e := range codes(r, typing.KindTests) {
			if !strings.Contains(e.Message, "tests: 0 passed") {
				ran++
			}
		}
	}
	if ran < 5 {
		t.Errorf("tests ran in only %d examples", ran)
	}
}

// TestWrongCheckFails: a wrong check in any test of the examples is an error at that step, naming the suite and the
// test, unless the test is listed as not run.
func TestWrongCheckFails(t *testing.T) {
	n := 0
	for _, p := range examples(t) {
		l := read(t, p)
		for fi, tf := range l.Tests {
			for si, s := range tf.Suites {
				for ti, tc := range s.Tests {
					last := -1
					for i, st := range tc.Steps {
						if st.Check != nil {
							last = i
						}
					}
					if last < 0 {
						continue
					}
					l := read(t, p)
					wrong := *l.Tests[fi].Suites[si].Tests[ti].Steps[last].Check + "?"
					l.Tests[fi].Suites[si].Tests[ti].Steps[last].Check = &wrong
					r := typing.RunTests(l)
					path := fmt.Sprintf("/tests/%d/suites/%d/tests/%d", fi, si, ti)
					ok := false
					for _, e := range r.Entries {
						switch {
						case e.Code == typing.KindFailed && e.Where.Path == fmt.Sprintf("%s/steps/%d", path, last) &&
							e.Severity == loss.Error && strings.Contains(e.Message, s.Name+"/"+tc.Name):
							ok = true
							n++
						case e.Code == typing.KindNotRun && e.Where.Path == path:
							ok = true
						}
					}
					if !ok {
						t.Errorf("%s %s: a wrong check is neither an error nor not run:\n%s", p, path, r.Summary())
					}
				}
			}
		}
	}
	if n < 20 {
		t.Errorf("only %d wrong checks failed", n)
	}
}

const layout = `{"kbl":"0.12","metadata":{"id":"und","name":"t"},
 "positions":{"KeyA":{"scanCode":"1E"},"KeyE":{"scanCode":"12"},"Quote":{"scanCode":"28"},"Backspace":{"scanCode":"0E"},"Space":{"scanCode":"39"},"KeyQ":{"scanCode":"10"}},
 "keys":{"lp":{"output":"o","longPressKeyIds":["e"]}},
 "settings":{"bidiMarksOnShiftBackspace":true},
 "hardware":{"layers":[
  {"modifiers":[[]],"bindings":{"KeyA":"a","KeyE":"e","Quote":{"deadKey":"acute"},"Backspace":"\b","Space":" ","KeyQ":"\u0302"}},
  {"modifiers":[["shift"]],"bindings":{"KeyA":"A","KeyE":"E","Quote":{"deadKey":"grave"}}},
  {"modifiers":[["caps"]],"bindings":{"KeyA":"A"}}]},
 "deadKeys":{"acute":{"spacing":"´","entries":[{"base":"e","result":"é"},{"base":{"deadKey":"acute"},"result":"´"}]},
             "grave":{"spacing":"` + "`" + `","entries":[{"base":"e","result":"è"}],"noMatch":"emitText"}},
 "transforms":{"simple":[{"transforms":[{"from":"aa","to":"å"},{"from":"a\\u{302}","to":"x"}]}]},
 "tests":[{"info":{"name":"t"},"suites":[{"name":"s","tests":[%s]}]}]}`

func run(t *testing.T, test string) *loss.Report {
	t.Helper()
	l, r := kbljson.Read([]byte(fmt.Sprintf(layout, test)), "t.kbl.json")
	if l == nil || r.HasErrors() {
		t.Fatalf("%v", r.Err())
	}
	return typing.RunTests(l)
}

func TestModel(t *testing.T) {
	ks := func(pos string, mods ...string) string {
		m := ""
		if len(mods) > 0 {
			m = `,"modifiers":["` + strings.Join(mods, `","`) + `"]`
		}
		return `{"keystroke":{"position":"` + pos + `"` + m + `}}`
	}
	caps := `{"keystroke":{"position":"KeyA","locks":["caps"]}}`
	check := func(s string) string { return fmt.Sprintf(`{"check":%q}`, s) }
	for _, c := range []struct {
		name  string
		steps []string
		fail  bool
	}{
		{"dead key", []string{ks("Quote"), ks("KeyE"), check("é")}, false},
		{"dead key twice", []string{ks("Quote"), ks("Quote"), check("´")}, false},
		{"emitBoth", []string{ks("Quote"), ks("KeyA"), check("´a")}, false},
		{"emitBoth wrong", []string{ks("Quote"), ks("KeyA"), check("a")}, true},
		{"emitText", []string{ks("Quote", "shift"), ks("KeyA"), check("a")}, false},
		{"caps", []string{caps, check("A")}, false},
		{"caps fallback", []string{`{"keystroke":{"position":"KeyE","locks":["caps"]}}`, check("e")}, false},
		{"transform", []string{ks("KeyA"), ks("KeyA"), check("å")}, false},
		{"backspace", []string{ks("KeyA"), ks("KeyE"), ks("Backspace"), check("a")}, false},
		{"backspace step", []string{ks("KeyA"), `{"backspace":true}`, check("")}, false},
		{"emit into a dead key", []string{ks("Quote"), `{"emit":"e"}`, check("é")}, false},
		{"bidi left", []string{ks("Backspace", "shiftL"), check("‎")}, false},
		{"bidi right", []string{ks("Backspace", "shiftR"), check("‏")}, false},
		{"start context", []string{ks("KeyA"), check("xa")}, false},
		{"key", []string{`{"keystroke":{"key":"e"}}`, check("e")}, false},
		{"transform across keys, NFC", []string{ks("KeyA"), ks("KeyQ"), check("x")}, false},
		{"second check", []string{ks("KeyA"), check("a"), ks("KeyE"), check("aE")}, true},
	} {
		test := fmt.Sprintf(`{"name":%q,"steps":[%s]}`, c.name, strings.Join(c.steps, ","))
		if c.name == "start context" {
			test = fmt.Sprintf(`{"name":%q,"startContext":"x","steps":[%s]}`, c.name, strings.Join(c.steps, ","))
		}
		r := run(t, test)
		failed := codes(r, typing.KindFailed)
		if nr := codes(r, typing.KindNotRun); len(nr) > 0 {
			t.Errorf("%s: not run: %s", c.name, nr[0].Message)
		}
		if (len(failed) > 0) != c.fail {
			t.Errorf("%s: failed %v, want %v\n%s", c.name, len(failed) > 0, c.fail, r.Summary())
		}
	}
}

func TestNotRun(t *testing.T) {
	r := run(t, `{"name":"lp","steps":[{"keystroke":{"key":"e","longPress":2}},{"check":"x"}]}`)
	if len(codes(r, typing.KindNotRun)) != 1 || r.HasErrors() {
		t.Errorf("long press 2: %s", r.Summary())
	}
	r = run(t, `{"name":"lp0","steps":[{"keystroke":{"key":"lp","longPress":0}},{"check":"x"}]}`)
	if len(codes(r, typing.KindNotRun)) != 1 || r.HasErrors() {
		t.Errorf("long press 0 without a default: %s", r.Summary())
	}
}
