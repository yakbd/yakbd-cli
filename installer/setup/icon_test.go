package setup

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/installer/payload"
)

const iconDir = `C:\Program Files (x86)\YAKBD\{01234567-89AB-CDEF-0123-456789ABCDEF}`

func iconDLL(m *payload.Manifest) { m.Layout.Icon = &payload.Icon{Placement: "dll"} }

func iconFileWith(b string) func(*payload.Manifest) {
	return func(m *payload.Manifest) {
		m.Layout.Icon = &payload.Icon{Placement: "file", ICO: []byte(b)}
		m.Product.Version = "2.0.0.0"
	}
}

// iconKey returns the IconFile and IconIndex of LayoutIcon\0409\a0000409 under a hive root, "" when the key is missing.
func iconKey(f *fakeSys, root string) (string, uint32, uint32) {
	k := f.keys[strings.ToLower(root+`\`+LayoutIconKey+`\0409\a0000409`)]
	if k == nil {
		return "", 0, 0
	}
	var file string
	var typ, idx uint32 = 0, 99
	for _, v := range k.vals {
		switch strings.ToLower(v.Name) {
		case "iconfile":
			file, typ = v.Str, v.Type
		case "iconindex":
			idx = v.DWord
		}
	}
	return file, typ, idx
}

// TestIndicatorIcon: placement dll registers the System32 DLL (REG_EXPAND_SZ, index 0) for the enabling user and
// the §7.1 places; an upgrade to placement file writes the .ico into the install folder and points every listing
// hive at it; an upgrade without an icon deletes keys and file; uninstall leaves no key and no file.
func TestIndicatorIcon(t *testing.T) {
	f := withPlaces(newFake())
	user := Users + `\` + f.sid
	s := newSetup(t, f, allBuilds, func(m *payload.Manifest) { iconDLL(m); signInOn(m) })
	res, err := s.installSI()
	if err != nil || res.SignInFailed != nil {
		t.Fatal(err, res.SignInFailed)
	}
	if !strings.Contains(strings.Join(res.Notes, " "), "sign out") {
		t.Errorf("notes %v", res.Notes)
	}
	if _, err := s.Enable(); err != nil {
		t.Fatal(err)
	}
	for _, r := range iconRoots(user) {
		if file, typ, idx := iconKey(f, r); file != `%SystemRoot%\system32\kbdtst.dll` || typ != RegExpandSZ || idx != 0 {
			t.Errorf("%s: %q type %d index %d", r, file, typ, idx)
		}
	}

	s2 := newSetup(t, f, allBuilds, func(m *payload.Manifest) { iconFileWith("ICO1")(m); signInOn(m) })
	if _, err := s2.installSI(); err != nil {
		t.Fatal(err)
	}
	ico := iconDir + `\` + IconFileName
	if string(f.files[strings.ToLower(ico)]) != "ICO1" {
		t.Errorf("icon file %q", f.files[strings.ToLower(ico)])
	}
	for _, r := range iconRoots(user) {
		if file, typ, idx := iconKey(f, r); file != ico || typ != RegExpandSZ || idx != 0 {
			t.Errorf("after upgrade %s: %q type %d index %d", r, file, typ, idx)
		}
	}

	s3 := newSetup(t, f, allBuilds, func(m *payload.Manifest) { m.Product.Version = "3.0.0.0"; signInOn(m) })
	if _, err := s3.installSI(); err != nil {
		t.Fatal(err)
	}
	if f.files[strings.ToLower(ico)] != nil {
		t.Error("icon file left after an upgrade without an icon")
	}
	for _, r := range iconRoots(user) {
		if file, _, _ := iconKey(f, r); file != "" {
			t.Errorf("after upgrade without icon %s: %q", r, file)
		}
	}

	s4 := newSetup(t, f, allBuilds, func(m *payload.Manifest) { iconFileWith("ICO2")(m); m.Product.Version = "4.0.0.0"; signInOn(m) })
	if _, err := s4.installSI(); err != nil {
		t.Fatal(err)
	}
	f.self = iconDir + `\setup.exe`
	f.files[strings.ToLower(f.self)] = []byte("MZ installer itself")
	if _, err := s4.Uninstall(true); err != nil {
		t.Fatal(err)
	}
	if f.files[strings.ToLower(ico)] != nil {
		t.Error("icon file left after uninstall")
	}
	for k := range f.keys {
		if strings.Contains(k, `\layouticon\`) {
			t.Errorf("left after uninstall: %s", k)
		}
	}
}

// TestIndicatorIconPayloadCheck: placement file carries the bytes, placement dll none.
func TestIndicatorIconPayloadCheck(t *testing.T) {
	m := payload.Manifest{Format: payload.Version, Product: payload.Product{Name: "x", Version: "1", Code: "{01234567-89AB-CDEF-0123-456789ABCDEF}"},
		Layout: payload.Layout{File: "kbdtst.dll", LangID: "0409", LayoutText: "x", Icon: &payload.Icon{Placement: "file"}}}
	if m.Check() == nil {
		t.Error("placement file without bytes accepted")
	}
	m.Layout.Icon = &payload.Icon{Placement: "dll", ICO: []byte("x")}
	if m.Check() == nil {
		t.Error("placement dll with bytes accepted")
	}
}

// iconRoots are the places that get the key: .DEFAULT, the Default profile and the user; and S-1-5-19/20, which
// must not, are checked by the caller.
func iconRoots(user string) []string {
	return []string{Users + `\.DEFAULT`, defaultHive(), user}
}

// TestIndicatorIconNotInServiceHives: S-1-5-19 and S-1-5-20 get no key; a key that cannot be written does not fail
// the install, and the end message says so.
func TestIndicatorIconNotInServiceHives(t *testing.T) {
	f := withPlaces(newFake())
	f.failSet = "IconFile"
	s := newSetup(t, f, allBuilds, func(m *payload.Manifest) { iconDLL(m); signInOn(m) })
	res, err := s.installSI()
	if err != nil || res.SignInFailed != nil {
		t.Fatal(err, res.SignInFailed)
	}
	if !strings.Contains(strings.Join(res.Notes, " "), "icon could not be registered") {
		t.Errorf("notes %v", res.Notes)
	}
	f.failSet = ""
	if _, err := s.installSI(); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"S-1-5-19", "S-1-5-20"} {
		if file, _, _ := iconKey(f, Users+`\`+h); file != "" {
			t.Errorf("%s has the key", h)
		}
	}
	if file, _, _ := iconKey(f, Users+`\.DEFAULT`); file == "" {
		t.Error(".DEFAULT has no key after the repair")
	}
}
