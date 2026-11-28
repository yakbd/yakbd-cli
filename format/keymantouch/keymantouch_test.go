package keymantouch

import (
	"bytes"
	"os"
	"testing"
)

func TestReadWrite(t *testing.T) {
	b, err := os.ReadFile("testdata/touch_check.keyman-touch-layout")
	if err != nil {
		t.Fatal(err)
	}
	l, r := Read(b, "touch_check.keyman-touch-layout")
	if l == nil {
		t.Fatal(r.Summary())
	}
	names, ps := l.Platforms()
	if len(names) != 1 || names[0] != "phone" || len(ps[0].Layers) != 2 {
		t.Fatalf("platforms %v", names)
	}
	k := ps[0].Layers[0].Rows[1].Keys[0]
	if k.ID != "K_A" || len(k.Sk) != 1 || k.Sk[0].ID != "K_B" {
		t.Errorf("key %+v", k)
	}
	w1 := Write(l)
	l2, _ := Read(w1, "again")
	if l2 == nil || !bytes.Equal(w1, Write(l2)) {
		t.Errorf("write, read, write is not stable")
	}
}

func TestLegacyNumbers(t *testing.T) {
	l, r := Read([]byte(`{"tablet":{"layer":[{"id":"default","row":[{"id":"1","key":[{"id":"K_A","width":"120","pad":"","sp":"1"}]}]}]}}`), "x")
	if l == nil {
		t.Fatal(r.Summary())
	}
	k := l.Tablet.Layers[0].Rows[0].Keys[0]
	if *k.Width != 120 || *k.Pad != 0 || *k.Sp != 1 || l.Tablet.Layers[0].Rows[0].ID != 1 {
		t.Errorf("numbers %+v", k)
	}
}

func TestMalformed(t *testing.T) {
	for _, s := range []string{
		`{"phone":{"layer":[{"id":"default","row":[{"id":1,"key":[{"id":"X_A"}]}]}]}}`,
		`{"phone":{"layer":[{"id":"default","row":[{"id":1,"key":[{"id":"K_A","bogus":1}]}]}]}}`,
		`{"phone":{}}`,
		`{"phone":{"layer":[{"id":"default","row":[{"id":1,"key":[{"id":"K_A","sk":[{"id":"K_B","sk":[{"id":"K_C"}]}]}]}]}]}}`,
		`[1]`,
	} {
		if l, r := Read([]byte(s), "bad"); l != nil || !r.HasErrors() {
			t.Errorf("accepted %s", s)
		}
	}
}
