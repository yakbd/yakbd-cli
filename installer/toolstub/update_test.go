package main

import (
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yakbd/yakbd-cli/installer/toolsetup"
	"github.com/yakbd/yakbd-cli/internal/update"
)

// wizardOf makes the install wizard of a test payload on a machine with nothing installed: the CLI installer, or the
// editor installer with editor.
func wizardOf(t *testing.T, cliV, editorV string) *toolsetup.Wizard {
	t.Helper()
	exe := make([]byte, 0x100) // a PE header of an x64 program, all the payload checks
	copy(exe, "MZ")
	binary.LittleEndian.PutUint32(exe[0x3c:], 0x80)
	copy(exe[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(exe[0x84:], 0x8664)
	comps := []toolsetup.ComponentInput{{ID: toolsetup.CLI, Version: cliV, Builds: []string{toolsetup.BuildX64},
		Files: []toolsetup.Input{{Path: toolsetup.CLIExe, Build: toolsetup.BuildX64, Data: exe}}}}
	m := toolsetup.Manifest{Product: toolsetup.Product{Name: "YAKBD", Publisher: "test", Code: "{F257BACA-1D4A-509F-9245-821ACEAAA3CC}"}, AddToPath: editorV == ""}
	if editorV != "" {
		comps = append(comps, toolsetup.ComponentInput{ID: toolsetup.Editor, Version: editorV, Builds: []string{toolsetup.BuildX64},
			Files: []toolsetup.Input{{Path: "yakbd-gui.exe", Build: toolsetup.BuildX64, Data: exe}}})
	}
	enc, err := toolsetup.Encode(m, comps)
	if err != nil {
		t.Fatal(err)
	}
	p, err := toolsetup.Decode(enc)
	if err != nil {
		t.Fatal(err)
	}
	w, err := toolsetup.NewWizard(&toolsetup.Setup{P: p, Log: t.Logf}, &toolsetup.State{}, toolsetup.BuildX64, false, false)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func manifest(product, v string) string {
	repo := map[string]string{"yakbd": "yakbd-cli", "yakbd-gui": "yakbd-gui"}[product]
	return `{"format":1,"product":"` + product + `","version":"` + v + `","tag":"v` + v + `","page":"https://github.com/yakbd/` + repo + `/releases/tag/v` + v + `","assets":{"a":{"size":1,"sha256":"` + strings.Repeat("0", 64) + `"}}}`
}

// TestUpdateCheck: the wizard's check against a local release.json: what it asks for and sends, what a newer, the
// same, an older or a pre-release version shows, and that an unreachable or silent server only costs the timeout.
func TestUpdateCheck(t *testing.T) {
	var body, ua, path string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		ua, path = r.Header.Get("User-Agent"), r.URL.Path
		if r.Header.Get("Cookie") != "" {
			t.Errorf("cookie sent: %q", r.Header.Get("Cookie"))
		}
		rw.Write([]byte(body))
	}))
	defer srv.Close()
	env := func(url string) func(string) string {
		return func(k string) string {
			if k == "YAKBD_UPDATE_URL" {
				return url
			}
			return ""
		}
	}
	for _, c := range []struct {
		name, cliV, editorV, product, latest, note string
	}{
		{"newer", "0.4.0", "", "yakbd", "0.4.1", "YAKBD 0.4.1 is available. This installer has 0.4.0."},
		{"same", "0.4.0", "", "yakbd", "0.4.0", ""},
		{"older", "0.4.0", "", "yakbd", "0.3.9", ""},
		{"pre-release manifest", "0.4.0", "", "yakbd", "0.5.0-rehearsal.1", ""},
		{"another product's manifest", "0.4.0", "", "yakbd-gui", "0.9.0", ""},
		{"rehearsal installer with a test URL", "0.4.0-rehearsal.2", "", "yakbd", "0.4.0", "YAKBD 0.4.0 is available. This installer has 0.4.0-rehearsal.2."},
		{"editor installer, newer editor", "0.4.0", "0.4.0", "yakbd-gui", "0.4.2", "YAKBD 0.4.2 is available. This installer has 0.4.0."},
		{"editor installer reads the editor's", "0.4.0", "0.4.0", "yakbd", "0.4.2", ""},
	} {
		w := wizardOf(t, c.cliV, c.editorV)
		body = manifest(c.product, c.latest)
		check := updateCheck(w, false, env(srv.URL+"/release.json"), t.Logf)
		if check == nil {
			t.Fatalf("%s: no check", c.name)
		}
		w.SetLatest(check())
		if w.Update.Note != c.note || w.Update.Visible != (c.note != "") {
			t.Errorf("%s: %+v, want %q", c.name, w.Update, c.note)
		}
		if ua != "yakbd-setup/"+w.Version() || path != "/release.json" {
			t.Errorf("%s: User-Agent %q, path %q", c.name, ua, path)
		}
	}

	// Off: nothing is fetched.
	w := wizardOf(t, "0.4.0", "")
	if updateCheck(w, true, env(srv.URL), t.Logf) != nil {
		t.Error("checks when started with administrator rights")
	}
	if updateCheck(wizardOf(t, "0.4.0-rehearsal.1", ""), false, env(""), t.Logf) != nil {
		t.Error("a rehearsal installer checks the real release without a test URL")
	}

	// Refused connection: no note, at once.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := "http://" + l.Addr().String() + "/release.json"
	l.Close()
	if got := updateCheck(w, false, env(refused), t.Logf)(); got != "" {
		t.Errorf("refused: %q", got)
	}
	// A server that never answers: given up after the timeout.
	hang := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { <-hang }))
	defer slow.Close()
	defer close(hang)
	start := time.Now()
	if got := updateCheck(w, false, env(slow.URL), t.Logf)(); got != "" {
		t.Errorf("silent server: %q", got)
	}
	if d := time.Since(start); d < update.DefaultTimeout-100*time.Millisecond || d > update.DefaultTimeout+2*time.Second {
		t.Errorf("silent server: gave up after %v, want about %v", d, update.DefaultTimeout)
	}
	// Not loopback http: refused before any request.
	if got := updateCheck(w, false, env("http://example.com/release.json"), t.Logf)(); got != "" {
		t.Errorf("http to another host: %q", got)
	}
}

// TestDownloadURL: Download opens the newest release's installer of the wizard's own product, a constant address,
// whatever release.json or YAKBD_UPDATE_URL say.
func TestDownloadURL(t *testing.T) {
	if got, want := downloadURL(wizardOf(t, "0.4.0", "")), "https://github.com/yakbd/yakbd-cli/releases/latest/download/yakbd-cli-setup.exe"; got != want {
		t.Errorf("cli setup: %s, want %s", got, want)
	}
	if got, want := downloadURL(wizardOf(t, "0.4.0", "0.4.0")), "https://github.com/yakbd/yakbd-gui/releases/latest/download/yakbd-gui-setup.exe"; got != want {
		t.Errorf("gui setup: %s, want %s", got, want)
	}
}
