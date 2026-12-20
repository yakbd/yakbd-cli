package build

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

func read(t *testing.T, path string) *model.Layout {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

// TestSpecExample: the spec's example builds byte for byte into the .conf and compose lines that were checked with
// keyd's test harness (kbl-spec examples/keyd-latin-deadkey.kbl.json, targets/keyd.md §10).
func TestSpecExample(t *testing.T) {
	l := read(t, "../../../testdata/kbl-spec/examples/keyd-latin-deadkey.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	for _, e := range r.Entries {
		t.Logf("%s", e)
	}
	for _, c := range []struct {
		file string
		got  []byte
	}{{"testdata/keyd-latin-deadkey.conf", res.Conf}, {"testdata/keyd-latin-deadkey.compose", res.Compose}} {
		want, _ := os.ReadFile(c.file)
		if string(c.got) != string(want) {
			t.Errorf("%s differs; got:\n%s", c.file, c.got)
		}
	}
}

func parse(t *testing.T, doc string) *model.Layout {
	t.Helper()
	l, r := kbljson.Read([]byte(doc), "t")
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

func codes(r interface{ Codes() []string }) string { return strings.Join(r.Codes(), " ") }

// doc is a small 0.13 file: layers, extra top-level members, targets.keyd.
func doc(layers, extra, keyd string) string {
	return `{"kbl":"0.13","metadata":{"id":"x","name":"x"},"settings":{"normalization":"disabled"},"positions":{"KeyA":{"scanCode":"1E"},"KeyB":{"scanCode":"30"},"KeyQ":{"scanCode":"10"},"NumpadDecimal":{"scanCode":"53","numLock":true}},` +
		`"hardware":{"layers":[` + layers + `]}` + extra + `,"targets":{"keyd":` + keyd + `}}`
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{"fo-t-k0-keyd": "fo_t_k0_keyd", "": "layout", "Shift": "layout", "--a--b--": "a_b",
		"abcdefghijklmn-pq": "abcdefghijklmn", "ALTGR": "layout", "de-CH": "de_ch"} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestPinned: a pinned file builds the same .conf and reports no keydDefault entry (targets/keyd.md §9).
func TestPinned(t *testing.T) {
	l := read(t, "../../../testdata/kbl-spec/examples/keyd-latin-deadkey.kbl.json")
	pinned, r := Pin(l, Options{})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	first, _ := Build(l, Options{})
	res, r := Build(pinned, Options{})
	if res == nil || string(res.Conf) != string(first.Conf) {
		t.Fatalf("pinned build differs\n%s", r.Summary())
	}
	if strings.Contains(codes(r), "keydDefault.") {
		t.Errorf("pinned build used rules: %s", codes(r))
	}
	p := pinned.Targets.Keyd
	if strings.Join(p.IDs, ",") != "*" || p.Name != "fo_t_k0_keyd" || p.CapsLock != "layer" || strings.Join(p.DeadKeys, ",") != "acute" || len(p.Keys) != 10 || p.Keys["Quote"].Name != "apostrophe" {
		t.Errorf("pins %+v", p)
	}
}

// TestLosses: the kinds of targets/keyd.md with their accepted forms.
func TestLosses(t *testing.T) {
	cases := []struct {
		name, doc, want string // want: codes in the report (in order of first use) or a line of the .conf
		conf            []string
	}{
		{"no hardware layers", `{"kbl":"0.13","metadata":{"id":"x","name":"x"},"touch":[{"layers":[{"id":"base","rows":[["a"]]}]}],"keys":{"a":{"output":"a"}},"targets":{"keyd":{"onLoss":{"kinds":{"keyd.noHardwareLayers":"accept"}}}}}`,
			"keyd.noHardwareLayers", []string{"# x\n[ids]\n*\n\n[global]\ndefault_layout = x\n\n[x:layout]\n"}},
		{"layer not built, numLock", doc(`{"modifiers":[[]],"bindings":{"KeyA":"a","NumpadDecimal":","}},{"modifiers":[["ctrl"]],"bindings":{"KeyA":"x"}}`, "", `{"capsLock":"host"}`),
			"keyd.layerNotBuilt keyd.numLockKeyNotBuilt", []string{"[x:layout]\nshift = layer(x_shift)\na = a\n\n[x_shift:S]\na = noop\n"}},
		{"not typable, accepted", doc(`{"modifiers":[[]],"bindings":{"KeyA":"丁","KeyB":"b丁"}}`, "", `{"onLoss":{"kinds":{"keyd.characterNotTypable":"accept"}}}`),
			"keyd.characterNotTypable", []string{"a = noop\nb = noop\n"}},
		{"too long, accepted", doc(`{"modifiers":[[]],"bindings":{"KeyA":"`+strings.Repeat("ab", 129)+`"}}`, "", `{"onLoss":{"kinds":{"keyd.outputTooLong":"accept"}}}`),
			"keyd.outputTooLong", []string{"a = noop\n"}},
		{"host Caps Lock", doc(`{"modifiers":[[]],"bindings":{"KeyA":"ä"}}`, "", `{"capsLock":"host"}`),
			"keyd.capsLockFromHost", nil},
		{"dead key left out", doc(`{"modifiers":[[]],"bindings":{"KeyA":{"deadKey":"d"},"KeyB":"b"}}`, `,"deadKeys":{"d":{"spacing":"^","entries":[{"base":"b","result":"x"}]}}`, `{"deadKeys":[]}`),
			"keyd.deadKeyNotBuilt", []string{"a = noop\nb = b\n"}},
		{"name and ids pinned", doc(`{"modifiers":[[]],"bindings":{"KeyA":"a"}}`, "", `{"name":"mine","ids":["k:046d:c52b","-0001:0002"],"keys":{"KeyA":{"name":"q"},"KeyQ":{"name":"a"}},"capsLock":"host"}`),
			"", []string{"[ids]\nk:046d:c52b\n-0001:0002\n", "[mine:layout]\nshift = layer(mine_shift)\nq = a\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, r := Build(parse(t, c.doc), Options{})
			if res == nil {
				t.Fatal(r.Summary())
			}
			for _, k := range strings.Fields(c.want) {
				if !strings.Contains(codes(r), k) {
					t.Errorf("report lacks %s:\n%s", k, r.Summary())
				}
			}
			for _, s := range c.conf {
				if !strings.Contains(string(res.Conf), s) {
					t.Errorf(".conf lacks %q:\n%s", s, res.Conf)
				}
			}
		})
	}
	// errors by default
	for _, c := range []struct{ doc, kind string }{
		{doc(`{"modifiers":[[]],"bindings":{"KeyA":"丁"}}`, "", `{}`), "keyd.characterNotTypable"},
		{doc(`{"modifiers":[[]],"bindings":{"KeyA":"a","KeyB":"b"}}`, "", `{"keys":{"KeyA":{"name":"x"},"KeyB":{"name":"x"}}}`), "keyd.keyNameDuplicate"},
	} {
		if res, r := Build(parse(t, c.doc), Options{}); res != nil || !strings.Contains(codes(r), c.kind) {
			t.Errorf("%s: %s", c.kind, r.Summary())
		}
	}
}

// TestLimits: more dead keys than keyd's 26 layers hold, and more than 256 macros; accepted, the dead keys that do
// not fit and the macros after the 256th are left out, and the compose lines follow what is written.
func TestLimits(t *testing.T) {
	var dk []string
	b := `"KeyA":"a"`
	for i := 0; i < 13; i++ {
		dk = append(dk, fmt.Sprintf(`"d%02d":{"spacing":"^","entries":[{"base":"a","result":"%c"}]}`, i, rune(0xE0+i)))
	}
	b += `,"KeyB":{"deadKey":"d00"},"KeyQ":{"deadKey":"d12"}`
	l := parse(t, doc(`{"modifiers":[[]],"bindings":{`+b+`}}`, `,"deadKeys":{`+strings.Join(dk, ",")+`}`,
		`{"deadKeys":["d00","d01","d02","d03","d04","d05","d06","d07","d08","d09","d10","d11","d12"],"capsLock":"host","onLoss":{"kinds":{"keyd.tooManyLayers":"accept"}}}`))
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	// 2 layout sections + 12 dead keys x 2 = 26: d12 does not fit
	if !strings.Contains(codes(r), "keyd.tooManyLayers") || !strings.Contains(string(res.Conf), "q = noop") || strings.Contains(string(res.Conf), "_d13") {
		t.Errorf("layers:\n%s\n%s", r.Summary(), res.Conf)
	}
	if strings.Contains(string(res.Compose), "\"ì\"") || !strings.Contains(string(res.Compose), "\"ë\"") {
		t.Errorf("compose lines follow the written file:\n%s", res.Compose)
	}

	var binds, pins, poss []string
	for i := 0; i < 300; i++ {
		binds = append(binds, fmt.Sprintf(`"P%03d":"%c"`, i, rune(0x100+i)))
		pins = append(pins, fmt.Sprintf(`"P%03d":{"name":"k%03d"}`, i, i))
		poss = append(poss, fmt.Sprintf(`"P%03d":{}`, i))
	}
	l = parse(t, `{"kbl":"0.13","metadata":{"id":"x","name":"x"},"positions":{`+strings.Join(poss, ",")+`},"hardware":{"layers":[{"modifiers":[[]],"bindings":{`+strings.Join(binds, ",")+
		`}}]},"targets":{"keyd":{"capsLock":"host","keys":{`+strings.Join(pins, ",")+`},"onLoss":{"kinds":{"keyd.tooManyMacros":"accept","keyd.fileTooLarge":"accept"}}}}}`)
	res, r = Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if !strings.Contains(codes(r), "keyd.tooManyMacros") || strings.Count(string(res.Compose), "\n") != 256 {
		t.Errorf("macros: %d compose lines\n%s", strings.Count(string(res.Compose), "\n"), r.Summary())
	}
}
