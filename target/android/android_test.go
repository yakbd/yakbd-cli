package android

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/target/android/build"
)

func TestResString(t *testing.T) {
	for in, want := range map[string]string{"Dansk": "Dansk", "Bob's": `Bob\'s`, `a"b`: `a\&quot;b`, "@x?": `\@x?`,
		"?q": `\?q`, `a\b`: `a\\b`, "a&<b": "a&amp;&lt;b"} {
		if got := resString(in); got != want {
			t.Errorf("resString(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFiles: the layout folder of the 0.3 example; its XML files parse, and the names agree with each other.
func TestFiles(t *testing.T) {
	data, err := os.ReadFile("../../testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json")
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(data, "x.kbl.json")
	if l == nil {
		t.Fatal(r.Summary())
	}
	l.Metadata.Name = `Bob's "Dansk" @home`
	res, br := build.Build(l, build.Options{})
	if res == nil {
		t.Fatal(br.Summary())
	}
	byPath := map[string]string{}
	for _, f := range Files(res) {
		byPath[f.Path] = string(f.Data)
	}
	n := res.Pins.LayoutName
	for _, p := range []string{"src/main/res/raw/" + n + ".kcm", "README.md", "src/main/java/org/yakbd/keyboard/da_t_k0_kbltouch/kcm/Layouts.java"} {
		if byPath[p] == "" {
			t.Errorf("no %s in %v", p, byPath)
		}
	}
	kl := byPath["src/main/res/xml/yakbd_layouts_"+n+".xml"]
	for _, x := range []string{kl, byPath["receiver.xml"]} {
		if err := xml.Unmarshal([]byte(x), new(struct{})); err != nil {
			t.Errorf("%v:\n%s", err, x)
		}
	}
	if !strings.Contains(kl, `android:keyboardLayout="@raw/`+n+`"`) || !strings.Contains(byPath["receiver.xml"], "@xml/yakbd_layouts_"+n+`"`) {
		t.Errorf("names:\n%s\n%s", kl, byPath["receiver.xml"])
	}
}
