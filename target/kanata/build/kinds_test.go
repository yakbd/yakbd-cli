package build

import (
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

func read(t *testing.T, doc []byte) *model.Layout {
	t.Helper()
	l, r := kbljson.Read(doc, "t")
	if l == nil || r.HasErrors() {
		t.Fatal(r.Summary())
	}
	return l
}

// TestOrthoExample: the spec's example with an AltGr layer, as targets/kanata.md §3-§5 build it.
func TestOrthoExample(t *testing.T) {
	b, err := os.ReadFile("../../../testdata/kbl-spec/examples/qmk-ortho-altgr-layer.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	res, r := Build(read(t, b), Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	want := `;; QWERTY with a symbol layer on a 4 x 12 board (example), for the host layout US
(defsrc q w e r t y u i o p a s d f g h j k l scln apos z x c v b n m comm . / spc ralt)
(deflayer base q w e r t y u i o p a s d f g h j k l scln apos z x c v b n m comm . / spc (layer-while-held layer1))
(deflayer layer1 1 2 3 4 5 6 7 8 9 0 S-1 S-2 S-3 S-4 S-5 S-6 S-7 S-8 S-9 S-0 XX min eql lbrc rbrc bksl grv S-grv XX XX XX XX _)
`
	if got := string(File(res)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestKinds: names pinned twice and positions without a name, chords with AltGr, a file without hardware layers.
func TestKinds(t *testing.T) {
	l := read(t, []byte(`{"kbl":"0.12","metadata":{"id":"und","name":"t"},"positions":{"KeyA":{},"KeyB":{},"PrintScreen":{}},
"hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"€","KeyB":"b","PrintScreen":"a"}}]},
"hostLayout":{"characters":{"€":{"position":"KeyE","modifiers":["shift","altR","ctrl"]},"b":{"position":"KeyB"},"a":{"position":"KeyA"}}},
"targets":{"kanata":{"keys":{"KeyB":{"name":"a"}},"onLoss":{"default":"accept"}}}}`))
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if got := string(File(res)); !strings.Contains(got, "(defsrc a)\n(deflayer base C-RA-S-e)") {
		t.Errorf("file %s", got)
	}
	codes := strings.Join(r.Codes(), " ")
	for _, k := range []string{"kanata.keyNameDuplicate", "kanata.keyNameMissing"} {
		if !strings.Contains(codes, k) {
			t.Errorf("no %s: %s", k, codes)
		}
	}
	l.Hardware = nil
	res, r = Build(l, Options{})
	if res == nil || !strings.Contains(strings.Join(r.Codes(), " "), "kanata.noHardwareLayers") || len(res.Source) < 100 || res.Layers[0][0] != res.Names[0] {
		t.Errorf("no hardware layers: %s", r.Summary())
	}
}
