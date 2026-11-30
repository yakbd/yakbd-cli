package toolsetup

import (
	"reflect"
	"testing"
)

// TestWizardUpdate: when the wizard checks for a newer release, which product it asks for, and what a found version
// shows; the note never changes the request.
func TestWizardUpdate(t *testing.T) {
	f := newFake()
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	cli, gui := cliSetup(t, f, "0.4.0"), guiSetup(t, f, "0.4.0", "0.5.0")
	st, _ := cli.Detect()
	wc, _ := NewWizard(cli, st, BuildX64, false, false)
	wg, _ := NewWizard(gui, st, BuildX64, false, false)
	if p, n := wc.UpdateProduct(); p != "yakbd" || n != "yakbd-cli-setup.exe" {
		t.Errorf("cli setup asks for %s, %s", p, n)
	}
	if p, n := wg.UpdateProduct(); p != "editor" || n != "yakbd-gui-setup.exe" {
		t.Errorf("gui setup asks for %s, %s", p, n)
	}
	rehearsal, _ := NewWizard(cliSetup(t, f, "0.4.0-rehearsal.1"), st, BuildX64, false, false)
	mustRun(t, gui, Request{})
	st2, _ := gui.Detect()
	un, _ := NewWizard(gui, st2, BuildX64, true, false)
	for _, c := range []struct {
		name     string
		w        *Wizard
		elevated bool
		env      func(string) string
		want     bool
	}{
		{"release", wc, false, env(), true},
		{"editor release", wg, false, env(), true},
		{"YAKBD_NO_UPDATE_CHECK=0", wc, false, env("YAKBD_NO_UPDATE_CHECK", "0"), true},
		{"YAKBD_NO_UPDATE_CHECK=1", wc, false, env("YAKBD_NO_UPDATE_CHECK", "1"), false},
		{"YAKBD_NO_UPDATE_CHECK=yes with a test URL", wc, false, env("YAKBD_NO_UPDATE_CHECK", "yes", "YAKBD_UPDATE_URL", "http://127.0.0.1:1/r.json"), false},
		{"run as administrator", wc, true, env("YAKBD_UPDATE_URL", "http://127.0.0.1:1/r.json"), false},
		{"uninstall wizard", un, false, env("YAKBD_UPDATE_URL", "http://127.0.0.1:1/r.json"), false},
		{"rehearsal", rehearsal, false, env(), false},
		{"rehearsal with a test URL", rehearsal, false, env("YAKBD_UPDATE_URL", "http://127.0.0.1:1/r.json"), true},
		{"CI and NO_UPDATE_NOTIFIER are the CLI's, not the wizard's", wc, false, env("CI", "1", "NO_UPDATE_NOTIFIER", "1"), true},
	} {
		if got, why := c.w.ChecksUpdates(c.elevated, c.env); got != c.want || got == (why != "") {
			t.Errorf("%s: checks %v (%q), want %v", c.name, got, why, c.want)
		}
	}

	req := wc.Request()
	for _, c := range []struct{ latest, note string }{
		{"0.4.1", "YAKBD 0.4.1 is available. This installer has 0.4.0."},
		{"0.10.0", "YAKBD 0.10.0 is available. This installer has 0.4.0."},
		{"1.0.0", "YAKBD 1.0.0 is available. This installer has 0.4.0."},
		{"0.4.0", ""},
		{"0.3.9", ""},
		{"0.5.0-rehearsal.1", ""},
		{"", ""},
		{"garbage", ""},
	} {
		wc.SetLatest(c.latest)
		if wc.Update.Note != c.note || wc.Update.Visible != (c.note != "") || wc.Update.Visible && (!wc.Update.Enabled || wc.Update.Label != "Download") {
			t.Errorf("latest %q: %+v, want note %q", c.latest, wc.Update, c.note)
		}
		if !reflect.DeepEqual(wc.Request(), req) {
			t.Errorf("latest %q changed the request: %+v", c.latest, wc.Request())
		}
	}
	// The editor installer compares with its own (the editor's) version.
	wg.SetLatest("0.4.1")
	if wg.Update.Visible {
		t.Error("gui setup 0.5.0: 0.4.1 shown as newer")
	}
	wg.SetLatest("0.5.1")
	if wg.Update.Note != "YAKBD 0.5.1 is available. This installer has 0.5.0." {
		t.Errorf("gui setup: %q", wg.Update.Note)
	}
	un.SetLatest("9.0.0")
	if un.Update.Visible {
		t.Error("the uninstall wizard shows an update")
	}
}
