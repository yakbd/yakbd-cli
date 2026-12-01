package setup

import (
	"errors"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/installer/payload"
)

func noLang(m *payload.Manifest) {
	m.Layout.LangID = ""
	m.Layout.LocaleName = "qaa"
	m.Layout.CustomLanguageName = "Testish"
}

func kb(id uint16, err error) func() (uint16, string, error) {
	return func() (uint16, string, error) { return id, "test keyboard", err }
}

// TestChooseLangIDFresh: kbl targets/windows-install.md §6.1 for a fresh install.
func TestChooseLangIDFresh(t *testing.T) {
	cases := []struct {
		name     string
		mod      func(*payload.Manifest)
		in       LangInput
		lang     string
		src      string
		locale   string
		code     int
		transTag string // a user language with transient LANGID 2000
	}{
		{"file", nil, LangInput{Keyboard: kb(0x0438, nil)}, "0409", SourceFile, "", 0, ""},
		{"property over file", nil, LangInput{Property: "0407", Keyboard: kb(0x0438, nil)}, "0407", SourceProperty, "", 0, ""},
		{"keyboard", noLang, LangInput{Keyboard: kb(0x0438, nil)}, "0438", SourceKeyboard, "", 0, ""},
		{"property", noLang, LangInput{Property: "0438"}, "0438", SourceProperty, "", 0, ""},
		{"property 0C00 keeps the file's tag", noLang, LangInput{Property: "0C00"}, "0C00", SourceProperty, "qaa", 0, ""},
		{"elevated copy: the first process's choice", noLang, LangInput{Property: "0C00", Locale: "qaa-Latn", Source: SourceKeyboard}, "0C00", SourceKeyboard, "qaa-Latn", 0, ""},
		{"transient keyboard", noLang, LangInput{Keyboard: kb(0x2000, nil)}, "0C00", SourceKeyboard, "qaa-Latn", 0, "qaa-Latn"},
		{"transient without a tag", noLang, LangInput{Keyboard: kb(0x2400, nil)}, "", "", "", ExitFailed, "qaa-Latn"},
		{"keyboard 0000", noLang, LangInput{Keyboard: kb(0, nil)}, "", "", "", ExitFailed, ""},
		{"keyboard 1000", noLang, LangInput{Keyboard: kb(0x1000, nil)}, "", "", "", ExitFailed, ""},
		{"keyboard unreadable", noLang, LangInput{Keyboard: kb(0, errors.New("x"))}, "", "", "", ExitFailed, ""},
		{"deployment without LANGID", noLang, LangInput{Keyboard: kb(0, ErrNoSessionUser)}, "", "", "", ExitFailed, ""},
		{"no keyboard reader", noLang, LangInput{}, "", "", "", ExitFailed, ""},
		{"property transient", noLang, LangInput{Property: "2000"}, "", "", "", ExitFailed, ""},
		{"property 1400", noLang, LangInput{Property: "1400"}, "", "", "", ExitFailed, ""},
		{"property against a fixed KLID", func(m *payload.Manifest) { m.Layout.KLID = "a0000409" }, LangInput{Property: "0407"}, "", "", "", ExitFailed, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			if c.transTag != "" {
				_ = f.AddLanguageTag(c.transTag)
				f.tagCalls = nil
			}
			s := newSetup(t, f, allBuilds, c.mod)
			ch, err := s.ChooseLangID(c.in)
			if c.code != 0 {
				wantCode(t, err, c.code)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if ch.LangID != c.lang || ch.Source != c.src || ch.Locale != c.locale || ch.Installed {
				t.Fatalf("%+v", ch)
			}
			if c.locale != "" && s.m().Layout.LocaleName != c.locale {
				t.Errorf("manifest locale %q", s.m().Layout.LocaleName)
			}
			res, err := s.Install()
			if err != nil {
				t.Fatal(err)
			}
			custom := false
			for _, v := range f.keys[strings.ToLower(klidKey(res.KLID))].vals {
				custom = custom || v.Name == "Custom Language Name" || v.Name == "Layout Locale Name"
			}
			if custom != (c.lang == "0C00") {
				t.Errorf("custom-language values written: %v", custom)
			}
			if !strings.EqualFold(res.KLID[4:], c.lang) || val(t, f, s.arpKey(), RecLangID).Str != c.lang || val(t, f, s.arpKey(), RecLangIDSource).Str != c.src {
				t.Errorf("KLID %s, record %s", res.KLID, f.snapshot())
			}
		})
	}
}

// TestChooseLangIDKeyboardTransientEnable: a per-user language chosen from the keyboard is filed as 0C00 with the
// user's tag, enabled through that tag, which the installer did not add and so leaves at uninstall.
func TestChooseLangIDKeyboardTransientEnable(t *testing.T) {
	f := newFake()
	_ = f.AddLanguageTag("qaa-Latn")
	f.tagCalls = nil
	s := newSetup(t, f, allBuilds, noLang)
	if _, err := s.ChooseLangID(LangInput{Keyboard: kb(0x2000, nil)}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Install()
	if err != nil {
		t.Fatal(err)
	}
	if res.KLID != "a0000c00" || val(t, f, klidKey(res.KLID), "Layout Locale Name").Str != "qaa-Latn" {
		t.Fatal(f.snapshot())
	}
	if _, err := s.Enable(); err != nil {
		t.Fatal(err)
	}
	if len(f.ilot) != 1 || f.ilot[0] != "2000:A0000C00/0" || len(f.tagCalls) != 0 {
		t.Fatalf("%v %v", f.ilot, f.tagCalls)
	}
	if _, err := s.Uninstall(false); err != nil {
		t.Fatal(err)
	}
	if len(f.tagCalls) != 0 {
		t.Errorf("the user's own language was touched: %v", f.tagCalls)
	}
}

// TestChooseLangIDInstalled: upgrade, repair, uninstall and a second user take the recorded LANGID; a LANGID
// property that differs is refused with nothing changed.
func TestChooseLangIDInstalled(t *testing.T) {
	f := newFake()
	s := newSetup(t, f, allBuilds, noLang)
	if _, err := s.ChooseLangID(LangInput{Keyboard: kb(0x0438, nil)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Install(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		in   LangInput
		code int
	}{
		{"another keyboard", LangInput{Keyboard: kb(0x0409, nil)}, 0},
		{"no keyboard (deployment)", LangInput{Keyboard: kb(0, ErrNoSessionUser)}, 0},
		{"same property", LangInput{Property: "0438"}, 0},
		{"other property", LangInput{Property: "0407"}, ExitFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := f.snapshot()
			s2 := newSetup(t, f, allBuilds, func(m *payload.Manifest) { noLang(m); m.Product.Version = "1.1.0.0" })
			ch, err := s2.ChooseLangID(c.in)
			if c.code != 0 {
				wantCode(t, err, c.code)
				if f.snapshot() != before {
					t.Error("changed")
				}
				return
			}
			if err != nil || ch.LangID != "0438" || ch.Source != SourceKeyboard || !ch.Installed {
				t.Fatalf("%+v %v", ch, err)
			}
			res, err := s2.Install()
			if err != nil || res.KLID != "a0000438" || !res.Upgraded || val(t, f, s2.arpKey(), RecLangIDSource).Str != SourceKeyboard {
				t.Fatalf("%+v %v", res, err)
			}
		})
	}
	// A KLID with the product code but no record (a damaged entry): its LANGID still wins.
	f2 := newFake()
	s5 := newSetup(t, f2, allBuilds, noLang)
	if _, err := s5.ChooseLangID(LangInput{Keyboard: kb(0x0438, nil)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s5.Install(); err != nil {
		t.Fatal(err)
	}
	_ = f2.DeleteValue(s5.arpKey(), RecKLID)
	if ch, err := newSetup(t, f2, allBuilds, noLang).ChooseLangID(LangInput{Keyboard: kb(0x0409, nil)}); err != nil || ch.LangID != "0438" || !ch.Installed {
		t.Errorf("owned KLID: %+v %v", ch, err)
	}
	// A file's LANGID against the record: the old check of the upgrade.
	s3 := newSetup(t, f, allBuilds, func(m *payload.Manifest) { m.Product.Version = "1.2.0.0" })
	_, err := s3.ChooseLangID(LangInput{})
	wantCode(t, err, ExitFailed)
	// Uninstall takes the record's LANGID too.
	s4 := newSetup(t, f, allBuilds, noLang)
	if ch, err := s4.ChooseLangID(LangInput{Uninstall: true, Property: "0407"}); err != nil || s4.m().Layout.LangID != "0438" {
		t.Fatalf("%+v %v", ch, err)
	}
	if _, err := s4.Uninstall(false); err != nil {
		t.Fatal(err)
	}
}

// TestRemovedSinceStart: an uninstall records the KLID and Layout Id it removed until Windows restarts; a fresh
// install in the same boot skips both (Windows keeps the removed layout's tables in the session, and a layout with
// the same HKL would type them); a pinned KLID or Layout Id that was removed is refused; after a restart the record is
// gone. An upgrade that replaces the file of a loaded layout says to sign out.
func TestRemovedSinceStart(t *testing.T) {
	f := newFake()
	s := newSetup(t, f, allBuilds, nil)
	res, err := s.Install()
	if err != nil || res.KLID != "a0000409" || res.LayoutID != "00ff" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := s.Uninstall(false); err != nil {
		t.Fatal(err)
	}
	if val(t, f, RemovedRoot+`\a0000409`, "Layout Id").Str != "00ff" || !f.volatile[strings.ToLower(RemovedRoot)] || f.keys[`hklm\software\yakbd`] != nil {
		t.Fatal("removed KLID not recorded in a volatile key")
	}
	// The record owns no other key: the editor's admin policy key (docs/updates.md) can still be created, and it
	// survives the restart.
	if _, err := f.CreateKey(`HKLM\Software\YAKBD\YAKBD Editor`); err != nil {
		t.Fatalf("admin key after an uninstall: %v", err)
	}
	res, err = s.Install()
	if err != nil || res.KLID != "a0010409" || res.LayoutID != "00fe" {
		t.Fatalf("same boot: %+v %v", res, err)
	}
	if _, err := s.Uninstall(false); err != nil {
		t.Fatal(err)
	}
	if got := s.removedSinceStart(); len(got) != 2 || got["a0000409"] != 0xFF || got["a0010409"] != 0xFE {
		t.Fatalf("records %v", got)
	}
	// Pinned: refused, nothing changed.
	for _, mod := range []func(*payload.Manifest){
		func(m *payload.Manifest) { m.Layout.LayoutID = "00ff" },
		func(m *payload.Manifest) { m.Layout.KLID = "a0000409" },
	} {
		before := f.snapshot()
		_, err := newSetup(t, f, allBuilds, mod).Install()
		wantCode(t, err, ExitFailed)
		if !strings.Contains(err.Error(), "Restart Windows") || f.snapshot() != before {
			t.Errorf("%v / changed: %v", err, f.snapshot() != before)
		}
	}
	// After a restart the records are gone and the first KLID and Layout Id are free again.
	f.restart()
	if len(s.removedSinceStart()) != 0 {
		t.Fatal("records survived the restart")
	}
	if f.keys[`hklm\software\yakbd\yakbd editor`] == nil {
		t.Fatal("the admin key did not survive the restart")
	}
	res, err = s.Install()
	if err != nil || res.KLID != "a0000409" || res.LayoutID != "00ff" {
		t.Fatalf("after restart: %+v %v", res, err)
	}
	// Upgrade with new bytes while the HKL is loaded: a note.
	f.layouts = []uint32{0x04090409, 0xF0FF0409}
	up := &Setup{Sys: f, P: testPayload(t, allBuilds, func(m *payload.Manifest) { m.Product.Version = "1.1.0.0" }), Log: t.Logf}
	for b := range up.P.Data {
		up.P.Data[b] = append(append([]byte(nil), up.P.Data[b]...), 9)
	}
	r2, err := up.Install()
	if err != nil || !strings.Contains(strings.Join(r2.Notes, " "), "Sign out") {
		t.Fatalf("%+v %v", r2, err)
	}
}

// TestRemovedSince051: a layout built with yakbd 0.5.1 recorded its removal at the 0.5.1 place; an install in the
// same boot still skips that KLID and Layout Id.
func TestRemovedSince051(t *testing.T) {
	f := newFake()
	if _, err := f.CreateVolatileKey(removedRoot051 + `\a0000409`); err != nil {
		t.Fatal(err)
	}
	f.set(removedRoot051+`\a0000409`, Value{Name: "Layout Id", Type: RegSZ, Str: "00ff"})
	res, err := newSetup(t, f, allBuilds, nil).Install()
	if err != nil || res.KLID != "a0010409" || res.LayoutID != "00fe" {
		t.Fatalf("%+v %v", res, err)
	}
}
