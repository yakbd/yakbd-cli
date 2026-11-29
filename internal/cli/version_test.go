package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/internal/update"
)

// releaseServer serves a release.json of product at version v.
func releaseServer(t *testing.T, product, v string) string {
	t.Helper()
	b, err := update.NewManifest(product, v, map[string][]byte{"f": []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(b) }))
	t.Cleanup(s.Close)
	return s.URL
}

func TestVersionCheck(t *testing.T) {
	t.Setenv("YAKBD_UPDATE_URL", releaseServer(t, "yakbd", "99.0.0"))
	code, out, errs := run("version", "-check")
	if code != ExitOK || out != "yakbd 99.0.0 is available: https://github.com/yakbd/yakbd-cli/releases/tag/v99.0.0\n" || errs != "" {
		t.Errorf("%d %q %q", code, out, errs)
	}
	code, out, _ = run("version", "-check", "-current", "99.0.0")
	if code != ExitOK || out != "yakbd 99.0.0 is up to date\n" {
		t.Errorf("%d %q", code, out)
	}
	code, out, _ = run("version", "-check", "-json")
	var r map[string]any
	if code != ExitOK || json.Unmarshal([]byte(out), &r) != nil || r["product"] != "yakbd" || r["current"] != current() ||
		r["latest"] != "99.0.0" || r["newer"] != true || r["error"] != nil {
		t.Errorf("%d %s", code, out)
	}
}

func TestVersionCheckEditor(t *testing.T) {
	t.Setenv("YAKBD_UPDATE_URL", releaseServer(t, "yakbd-gui", "0.4.1"))
	code, out, _ := run("version", "-check", "-json", "-product", "editor", "-current", "0.4.0")
	want := `{"product":"editor","current":"0.4.0","latest":"0.4.1","page":"https://github.com/yakbd/yakbd-gui/releases/tag/v0.4.1","newer":true}` + "\n"
	if code != ExitOK || out != want {
		t.Errorf("%d %s", code, out)
	}
	code, out, _ = run("version", "-check", "-json", "-product", "editor", "-current", "0.4.1")
	if code != ExitOK || !strings.Contains(out, `"newer":false`) {
		t.Errorf("%d %s", code, out)
	}
	code, out, _ = run("version", "-check", "-json") // the CLI's check refuses the editor's file
	if code != ExitOK || !strings.Contains(out, `"error":"fetching the yakbd release.json: product \"yakbd-gui\", want \"yakbd\""`) {
		t.Errorf("%d %s", code, out)
	}
}

func TestVersionCheckOffline(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	addr := s.URL
	s.Close()
	t.Setenv("YAKBD_UPDATE_URL", addr)
	code, out, errs := run("version", "-check")
	if code != ExitOK || out != "" || strings.Count(errs, "\n") != 1 || !strings.HasPrefix(errs, "yakbd version: fetching the yakbd release.json: ") {
		t.Errorf("%d %q %q", code, out, errs)
	}
	code, out, errs = run("version", "-check", "-json", "-product", "editor", "-current", "0.4.0")
	var r map[string]any
	if code != ExitOK || json.Unmarshal([]byte(out), &r) != nil || r["error"] == nil || r["newer"] != false || r["latest"] != nil || errs == "" {
		t.Errorf("%d %q %q", code, out, errs)
	}
}

func TestVersionUsage(t *testing.T) {
	for _, args := range [][]string{
		{"version", "-json"}, {"version", "-product", "editor"}, {"version", "-check", "-product", "gui"},
		{"version", "-check", "-product", "editor"}, {"version", "-check", "-current", "v1"}, {"version", "extra"},
	} {
		if code, _, _ := run(args...); code != ExitUsage {
			t.Errorf("%v: %d", args, code)
		}
	}
	if code, out, _ := run("--version"); code != ExitOK || out != "yakbd "+VersionString()+"\n" {
		t.Errorf("%d %q", code, out)
	}
}

// TestNoAutomaticCheckInTests: a command line whose stderr is not a terminal never checks by itself.
func TestNoAutomaticCheckInTests(t *testing.T) {
	if n := StartUpdateNotice([]string{"targets"}, nil); n != nil && n.p != nil {
		t.Error("a check started")
	}
}
