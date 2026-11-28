package keyman

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

const examples = "../../testdata/kbl-spec/examples/"

func read(t *testing.T, name string) *model.Layout {
	t.Helper()
	data, err := os.ReadFile(examples + name)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(data, name)
	if r.HasErrors() {
		t.Fatal(r.Summary())
	}
	return l
}

func codes(r *loss.Report) map[string]loss.Entry {
	m := map[string]loss.Entry{}
	for _, e := range r.Entries {
		if _, ok := m[e.Code]; !ok {
			m[e.Code] = e
		}
	}
	return m
}

func TestRules(t *testing.T) {
	for in, want := range map[string]string{"fo-FO": "fo_fo", "und-Latn-t-k0-kbldemo": "und_latn_t_k0_kbldemo", "--A..b--": "a_b"} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"": "1.0.0", "1": "1.0.0", "1.0": "1.0.0", "01.2": "1.2.0", "2.3.4.5": "2.3.4",
		"1.0-beta": "1.0.0", "v2": "1.0.0", "0.10.007": "0.10.7"} {
		if got := Version(in); got != want {
			t.Errorf("Version(%q) = %q, want %q", in, got, want)
		}
	}
	if got := strings.Join(Languages("pt-t-k0-abnt2", []string{"pt-BR", "PT", "fo-x-priv"}), " "); got != "pt pt-BR fo" {
		t.Errorf("Languages: %s", got)
	}
	h := func(ps ...string) *model.Hardware {
		b := map[string]*model.Binding{}
		for _, p := range ps {
			b[p] = model.TextBinding("x")
		}
		return &model.Hardware{Layers: []*model.HardwareLayer{{Bindings: b}}}
	}
	for want, hw := range map[string]*model.Hardware{"us": h("KeyA"), "iso": h("IntlBackslash"), "jis": h("IntlYen"),
		"abnt2": h("IntlRo", "IntlBackslash")} {
		if got := FormFor(hw); got != want {
			t.Errorf("FormFor: %s, want %s", got, want)
		}
	}
}

func TestBuild(t *testing.T) {
	l := read(t, "windows-features.kbl.json")
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	xml, kps := string(res.XML), string(res.KPS)
	for _, bad := range []string{"<special", "draft=", "attribution=", `<version number="1.0" />`} {
		if strings.Contains(xml, bad) {
			t.Errorf("the source holds %q", bad)
		}
	}
	if !strings.Contains(xml, `<version number="`+res.Pins.Version+`" />`) || strings.Count(res.Pins.Version, ".") != 2 {
		t.Errorf("version %s not written", res.Pins.Version)
	}
	c := codes(r)
	for _, k := range []string{"keyman.desktopOnly", "keyman.controlKeyLeftOut", "keyman.positionUnreachable", "general.metadataDropped",
		"keymanDefault.keyboardId", "keymanDefault.form"} {
		if _, ok := c[k]; !ok {
			t.Errorf("no %s entry:\n%s", k, r.Summary())
		}
	}
	if _, ok := c["cldr.positionNotInForm"]; ok {
		t.Errorf("cldr.positionNotInForm reported")
	}
	if p := c["keyman.controlKeyLeftOut"].Detail["positions"].([]string); strings.Join(p, " ") != "Backspace Enter Escape NumpadEnter Tab" {
		t.Errorf("control keys %v", p)
	}
	for _, s := range []string{"<ID>" + res.Pins.KeyboardID + "</ID>", `<Name>..\build\` + res.Pins.KeyboardID + ".kvk</Name>",
		"<Version URL=\"\">" + res.Pins.Version + "</Version>", "<KeymanDeveloperVersion>" + DefaultKMCVersion} {
		if !strings.Contains(kps, s) {
			t.Errorf("the .kps lacks %q:\n%s", s, kps)
		}
	}
	// the layout itself is not changed
	if l.Metadata.Draft == "" || l.Targets == nil || l.Targets.Windows == nil {
		t.Errorf("Build changed the layout")
	}
}

func TestPins(t *testing.T) {
	l := read(t, "latin-altgr-deadkeys.kbl.json")
	l.Targets = &model.Targets{Keyman: &model.KeymanTarget{KeyboardID: "fo_x", PackageID: "fo_pkg", Name: "Ø & <x>", Version: "2.0.1",
		Copyright: "© me", Languages: []string{"fo"}}}
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	for _, e := range r.Entries {
		if e.Class == loss.Defaulted && e.Code != "keymanDefault.form" {
			t.Errorf("defaulted with every pin: %s", e)
		}
	}
	if res.KPSPath() != "source/fo_pkg.kps" || res.KMXPath() != "build/fo_x.kmx" || res.KMPPath() != "build/fo_pkg.kmp" {
		t.Errorf("paths %s %s %s", res.KPSPath(), res.KMXPath(), res.KMPPath())
	}
	if !strings.Contains(string(res.KPS), "<Name URL=\"\">Ø &amp; &lt;x&gt;</Name>") || !strings.Contains(string(res.XML), `name="Ø &amp; &lt;x&gt;"`) {
		t.Errorf("name not escaped:\n%s", res.KPS)
	}
}

func TestTouch(t *testing.T) {
	l := read(t, "touch-qwerty.kbl.json")
	if _, r := Build(l, Options{}); !r.HasErrors() || codes(r)["keyman.noHardwareLayers"].Code == "" {
		t.Fatalf("no hardware: %s", r.Summary())
	}
	l.Hardware = &model.Hardware{Layers: []*model.HardwareLayer{{Modifiers: []model.ModifierSet{{}},
		Bindings: map[string]*model.Binding{"KeyA": model.TextBinding("a")}}}}
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if _, ok := codes(r)["keyman.touchNotCompiled"]; !ok {
		t.Errorf("no keyman.touchNotCompiled:\n%s", r.Summary())
	}
	if _, ok := codes(r)["cldr.touchDataDropped"]; ok {
		t.Errorf("cldr.touchDataDropped reported for touch data that is not written")
	}
	if strings.Contains(string(res.XML), `formId="touch"`) || strings.Contains(string(res.XML), "<flicks") {
		t.Errorf("touch written:\n%s", res.XML)
	}
}

// fakeKMC writes each output file with the source's name in it.
type fakeKMC struct {
	version string
	fail    bool
}

func (f fakeKMC) Version() (string, error) { return f.version, nil }

func (f fakeKMC) Build(dir, src, out string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, src)); err != nil {
		return "", err
	}
	if f.fail {
		return src + " - error KM01001: Error validating LDML XML file\n", errors.New("exit status 1")
	}
	outs := []string{out}
	if strings.HasSuffix(out, ".kmx") {
		outs = append(outs, strings.TrimSuffix(out, ".kmx")+".kvk")
	}
	for _, o := range outs {
		p := filepath.Join(dir, filepath.FromSlash(o))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("built from "+src), 0o644); err != nil {
			return "", err
		}
	}
	return src + " - hint KM00008: Locale is not minimal\n" + src + " - info KM05006: built successfully.\n", nil
}

func TestCompile(t *testing.T) {
	res, r := Build(read(t, "minimal-qwerty.kbl.json"), Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	cr := &loss.Report{}
	b := Compile(res, fakeKMC{version: DefaultKMCVersion}, cr)
	if b == nil || cr.HasErrors() {
		t.Fatal(cr.Summary())
	}
	for _, p := range []string{res.KMXPath(), res.KVKPath(), res.KMPPath()} {
		if len(b.Files[p]) == 0 {
			t.Errorf("no %s", p)
		}
	}
	if len(b.Messages) != 2 || !strings.Contains(b.Messages[0], "KM00008") {
		t.Errorf("messages %v", b.Messages)
	}
	if _, ok := codes(cr)["keyman.kmcVersionUntested"]; ok {
		t.Errorf("version warning for the tested version")
	}
	cr = &loss.Report{}
	if b := Compile(res, fakeKMC{version: "19.0.1"}, cr); b == nil || codes(cr)["keyman.kmcVersionUntested"].Code == "" {
		t.Errorf("another version: %s", cr.Summary())
	}
	cr = &loss.Report{}
	if b := Compile(res, fakeKMC{version: DefaultKMCVersion, fail: true}, cr); b != nil || !cr.HasErrors() {
		t.Errorf("a failing kmc: %s", cr.Summary())
	} else if m := codes(cr)["keyman.compilerRejected"].Detail["messages"].([]string); len(m) != 1 || !strings.Contains(m[0], "KM01001") {
		t.Errorf("messages %v", m)
	}
}

// TestControlCharacters: a control character on a key of the form (a Control layer of a .klc) is left to the system
// too; kmc's on-screen view of it breaks Keyman for Linux's package installer, and Control shortcuts stay the
// system's.
func TestControlCharacters(t *testing.T) {
	l := read(t, "minimal-qwerty.kbl.json")
	l.Hardware.Layers = append(l.Hardware.Layers, &model.HardwareLayer{Modifiers: []model.ModifierSet{{"ctrl"}},
		Bindings: map[string]*model.Binding{"KeyC": model.TextBinding("\x03"), "KeyX": model.TextBinding("x")}})
	res, r := Build(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	if p := codes(r)["keyman.controlKeyLeftOut"].Detail["positions"].([]string); strings.Join(p, " ") != "Backspace Enter Escape KeyC Tab" {
		t.Errorf("control keys %v", p)
	}
	if strings.Contains(string(res.XML), `\u{3}`) || strings.Contains(string(res.XML), "&#x3;") {
		t.Errorf("U+0003 written:\n%s", res.XML)
	}
}
