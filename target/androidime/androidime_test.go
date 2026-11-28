package androidime

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/apk"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

// fakeRuntime is a runtime APK of the shape the YAKBD runtime has (no code: only what the build rewrites).
func fakeRuntime(t *testing.T, manifest string) []byte {
	t.Helper()
	m := apk.E("manifest", []*apk.Attr{
		{Name: "package", Value: apk.String("org.yakbd.runtime")},
		apk.A("versionCode", apk.Int(1)), apk.A("versionName", apk.String("0.1.0")),
	},
		apk.E("application", []*apk.Attr{apk.A("label", apk.Ref(0x7f010000)), apk.A("allowBackup", apk.Bool(false))},
			apk.E("service", []*apk.Attr{apk.A("name", apk.String("org.yakbd.runtime.YakbdIme")),
				apk.A("permission", apk.String("android.permission.BIND_INPUT_METHOD")), apk.A("exported", apk.Bool(true))},
				apk.E("intent-filter", nil, apk.E("action", []*apk.Attr{apk.A("name", apk.String("android.view.InputMethod"))})),
				apk.E("meta-data", []*apk.Attr{apk.A("name", apk.String("android.view.im")), apk.A("resource", apk.Ref(0x7f020000))}))))
	m.Namespaces = []apk.Namespace{{Prefix: "android", URI: apk.AndroidNS}}
	md, err := apk.EncodeXML(m)
	if err != nil {
		t.Fatal(err)
	}
	im := apk.E("input-method", []*apk.Attr{apk.A("supportsSwitchingToNextInputMethod", apk.Bool(true))},
		apk.E("subtype", []*apk.Attr{apk.A("languageTag", apk.String("und")), apk.A("imeSubtypeLocale", apk.String("und")),
			apk.A("imeSubtypeMode", apk.String("keyboard"))}))
	im.Namespaces = m.Namespaces
	imd, err := apk.EncodeXML(im)
	if err != nil {
		t.Fatal(err)
	}
	a := &apk.Archive{Entries: []*apk.Entry{
		{Name: "AndroidManifest.xml", Data: md},
		{Name: "classes.dex", Data: []byte("dex\n035\x00")},
		{Name: "res/xml/method.xml", Data: imd},
		{Name: "res/xml/other.xml", Data: md},
		{Name: ManifestPath, Data: []byte(manifest)},
		{Name: "assets/yakbd/layout.json", Data: []byte("{}")},
	}}
	s, err := apk.GenerateSigner()
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.Sign(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const goodManifest = `{"touchRuntime":[1],"target":"androidime","version":"0.1.0","layoutPath":"assets/yakbd/layout.json"}`

func readLayout(t *testing.T, path string) *model.Layout {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(data, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	return l
}

func TestPackage(t *testing.T) {
	l := readLayout(t, "../../testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	s, _ := apk.GenerateSigner()
	out, m, err := Package(fakeRuntime(t, goodManifest), res, s)
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "0.1.0" {
		t.Error(m.Version)
	}
	a, err := apk.Read(out)
	if err != nil {
		t.Fatal(err)
	}
	root, err := apk.ParseXML(a.Get("AndroidManifest.xml").Data)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := apk.ManifestPackage(root); p != "org.example.keyboards.da_touch" {
		t.Errorf("package %s", p)
	}
	if v := root.Attr(apk.AndroidNS, "versionCode").Value; v.Data != 20001 {
		t.Errorf("versionCode %d", v.Data)
	}
	if v := root.Attr(apk.AndroidNS, "versionName").Value; v.Str != "0.2.1" {
		t.Errorf("versionName %s", v.Str)
	}
	app := root.Elements("application")[0]
	if v := app.Attr(apk.AndroidNS, "label").Value; v.Str != "Dansk (eksempel)" {
		t.Errorf("label %+v", v)
	}
	if v := app.Elements("service")[0].Attr(apk.AndroidNS, "name").Value.Str; v != "org.yakbd.runtime.YakbdIme" {
		t.Errorf("service class %s", v)
	}
	im, _ := apk.ParseXML(a.Get("res/xml/method.xml").Data)
	sub := im.Elements("subtype")[0]
	if sub.Attr(apk.AndroidNS, "languageTag").Value.Str != "da" || sub.Attr(apk.AndroidNS, "imeSubtypeLocale").Value.Str != "da" {
		t.Errorf("subtype %+v", sub.Attrs)
	}
	if string(a.Get("assets/yakbd/layout.json").Data) != string(res.JSON) {
		t.Error("layout asset")
	}
	if a.Get("META-INF/CERT.SF") == nil {
		t.Error("not signed")
	}
	var f map[string]any
	if err := json.Unmarshal(res.JSON, &f); err != nil || f["target"] != "androidime" {
		t.Errorf("touch file %v", err)
	}
	// two layouts, two packages: the second build of the same runtime with another layout differs in package only
	l2 := readLayout(t, "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json")
	res2, r2 := Build(l2, Options{})
	if res2 == nil {
		t.Fatal(r2.Summary())
	}
	if res2.Pins.PackageName != "org.yakbd.keyboard.en_t_k0_kbltouch.ime" {
		t.Errorf("default package %s", res2.Pins.PackageName)
	}
}

func TestRefusedRuntimes(t *testing.T) {
	l := readLayout(t, "../../testdata/kbl-spec/examples/touch-qwerty.kbl.json")
	res, _ := Build(l, Options{})
	s, _ := apk.GenerateSigner()
	for _, c := range []struct{ manifest, want string }{
		{`{"touchRuntime":[2],"target":"androidime","version":"9","layoutPath":"assets/yakbd/layout.json"}`, "this tool writes version 1"},
		{`{"touchRuntime":[1],"target":"ios","version":"9","layoutPath":"assets/yakbd/layout.json"}`, "not androidime"},
		{`{"touchRuntime":[1],"target":"androidime","version":"9","layoutPath":"../x"}`, "not under assets/"},
		{`{"touchRuntime":[1],"target":"androidime","version":"9","layoutPath":"assets/x","extra":1}`, "unknown field"},
	} {
		_, _, err := Package(fakeRuntime(t, c.manifest), res, s)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.manifest, err)
		}
	}
	if _, _, err := Package([]byte("not a zip"), res, s); err == nil {
		t.Error("a non-APK runtime was accepted")
	}
}

func TestRules(t *testing.T) {
	for in, want := range map[string]string{"fo-t-k0-windows": "fo_t_k0_windows", "--": "layout", "9x": "l9x", "Ab__C": "ab_c"} {
		if got := PackageSlug(in); got != want {
			t.Errorf("PackageSlug(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]int{"": 1, "0.0.0": 1, "1.2.3": 10203, "2.0": 20000, "1.200.5-beta": 19905, "v1": 1} {
		if got := VersionCode(in); got != want {
			t.Errorf("VersionCode(%q) = %d, want %d", in, got, want)
		}
	}
	if VersionName("") != "1.0" || len([]rune(VersionName(strings.Repeat("ä", 70)))) != 64 {
		t.Error("VersionName")
	}
	if LanguageOf("FO-t-k0-x") != "fo" {
		t.Error("LanguageOf")
	}
}

func TestPin(t *testing.T) {
	l := readLayout(t, "../../testdata/kbl-spec/examples/minimal-qwerty.kbl.json")
	pinned, r := Pin(l, Options{})
	if pinned == nil {
		t.Fatal(r.Summary())
	}
	p := pinned.Targets.AndroidIME
	if p.PackageName != "org.yakbd.keyboard.en_t_k0_kblmin.ime" || p.PopupColumns != 8 || len(p.SystemRow) != 4 || len(pinned.Touch) != 1 {
		t.Fatalf("pins %+v", p)
	}
	// the pinned file builds with no default rule but keyCode (the android target's table is not here yet)
	data, wr := kbljson.Write(pinned)
	if wr.HasErrors() {
		t.Fatal(wr.Summary())
	}
	again, rr := kbljson.Read(data, "pinned.kbl.json")
	if again == nil {
		t.Fatal(rr.Summary())
	}
	_, br := Build(again, Options{})
	for _, c := range br.Codes() {
		if strings.HasPrefix(c, "androidimeDefault.") {
			t.Errorf("pinned file still uses %s", c)
		}
	}
}
