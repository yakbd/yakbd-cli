package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/apk"
)

// runtimeAPK writes a runtime APK of the YAKBD runtime's shape (manifest, input-method declaration, runtime
// manifest; no code) into dir.
func runtimeAPK(t *testing.T, dir string) string {
	t.Helper()
	ns := []apk.Namespace{{Prefix: "android", URI: apk.AndroidNS}}
	m := apk.E("manifest", []*apk.Attr{{Name: "package", Value: apk.String("org.yakbd.runtime")}},
		apk.E("application", []*apk.Attr{apk.A("label", apk.String("YAKBD"))},
			apk.E("service", []*apk.Attr{apk.A("name", apk.String("org.yakbd.runtime.YakbdIme"))})))
	m.Namespaces = ns
	im := apk.E("input-method", nil, apk.E("subtype", []*apk.Attr{apk.A("languageTag", apk.String("und"))}))
	im.Namespaces = ns
	md, err1 := apk.EncodeXML(m)
	imd, err2 := apk.EncodeXML(im)
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	a := &apk.Archive{Entries: []*apk.Entry{{Name: "AndroidManifest.xml", Data: md}, {Name: "res/xml/method.xml", Data: imd},
		{Name: "assets/yakbd/runtime.json", Data: []byte(`{"touchRuntime":[1],"target":"androidime","version":"test","layoutPath":"assets/yakbd/layout.json"}`)}}}
	s, _ := apk.GenerateSigner()
	b, err := a.Sign(s)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "runtime.apk")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestAndroidIME runs the androidime target's commands end to end.
func TestAndroidIME(t *testing.T) {
	const demo = "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json"
	dir := t.TempDir()
	if code, _, se := run("compile", "-target", "androidime", demo); code != ExitUsage || !strings.Contains(se, "-runtime is required") {
		t.Errorf("no -runtime: %d %s", code, se)
	}
	rt := runtimeAPK(t, dir)
	out := filepath.Join(dir, "kb.apk")
	touch := filepath.Join(dir, "layout.json")
	code, so, se := run("compile", "-target", "androidime", "-runtime", rt, "-o", out, "-touch-file", touch, demo)
	if code != ExitOK || !strings.Contains(so, "package org.yakbd.keyboard.en_t_k0_kbltouch.ime") || !strings.Contains(se, "apk.testKey") {
		t.Fatalf("compile: %d %s %s", code, so, se)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	a, err := apk.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	tf, _ := os.ReadFile(touch)
	if e := a.Get("assets/yakbd/layout.json"); e == nil || string(e.Data) != string(tf) {
		t.Error("the APK's layout asset is not the touch file")
	}
	if code, _, se := run("validate", "-target", "androidime", demo); code != ExitOK {
		t.Errorf("validate: %d %s", code, se)
	}
	pinned := filepath.Join(dir, "pinned.kbl.json")
	if code, _, se := run("pin", "-target", "androidime", demo, pinned); code != ExitOK {
		t.Errorf("pin: %d %s", code, se)
	}
	if code, _, se := run("compile", "-target", "androidime", "-runtime", dir, demo); code != ExitUsage || !strings.Contains(se, "not a file") {
		t.Errorf("-runtime folder: %d %s", code, se)
	}
}
