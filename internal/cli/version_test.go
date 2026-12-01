package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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
		{"version", "-json"}, {"version", "-product", "editor"}, {"version", "-download", "."}, {"version", "-check", "-product", "gui"},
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

// TestVersionDownload: `version -check -download DIR` (docs/commands.md): JSON Lines for programs, one line for
// people, exit 1 when it fails, nothing downloaded when no newer release exists.
func TestVersionDownload(t *testing.T) {
	p := update.Products["editor"]
	name, kind, ok := update.AssetFor(p, runtime.GOOS, runtime.GOARCH)
	if !ok || runtime.GOOS == "windows" {
		t.Skip("no editor file for this machine, or Windows (the download mark)")
	}
	data := []byte(strings.Repeat("editor ", 1000))
	files := map[string][]byte{name: data}
	m, err := update.NewManifest("yakbd-gui", "0.4.1", files)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "release.json":
			w.Write(m)
		case name:
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	t.Setenv("YAKBD_UPDATE_URL", s.URL+"/release.json")
	dir := t.TempDir()
	file := filepath.Join(dir, name)

	code, out, errs := run("version", "-check", "-json", "-product", "editor", "-current", "0.4.0", "-download", dir)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != ExitOK || errs != "" || len(lines) < 3 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	var first, last map[string]any
	if json.Unmarshal([]byte(lines[0]), &first) != nil || first["event"] != "download" || first["part"] != file+".part" || first["size"] != float64(len(data)) {
		t.Errorf("first line %s", lines[0])
	}
	if json.Unmarshal([]byte(lines[len(lines)-1]), &last) != nil || last["file"] != file || last["kind"] != kind || last["newer"] != true || last["event"] != nil {
		t.Errorf("last line %s", lines[len(lines)-1])
	}
	if b, _ := os.ReadFile(file); string(b) != string(data) {
		t.Error("file differs")
	}

	// For people: one line; the same bytes are there already, so that file is the answer.
	code, out, _ = run("version", "-check", "-product", "editor", "-current", "0.4.0", "-download", dir)
	if code != ExitOK || out != "YAKBD Editor 0.4.1 downloaded: "+file+"\n" {
		t.Errorf("%d %q", code, out)
	}
	// Up to date: nothing downloaded, the check's answer.
	code, out, _ = run("version", "-check", "-json", "-product", "editor", "-current", "0.4.1", "-download", t.TempDir())
	if code != ExitOK || strings.Count(out, "\n") != 1 || strings.Contains(out, `"file"`) || !strings.Contains(out, `"newer":false`) {
		t.Errorf("%d %q", code, out)
	}
	// Failed: exit 1, the reason in the last object and on stderr, no file.
	empty := t.TempDir()
	data = []byte("changed")
	code, out, errs = run("version", "-check", "-json", "-product", "editor", "-current", "0.4.0", "-download", empty)
	lines = strings.Split(strings.TrimSpace(out), "\n")
	if code != ExitError || !strings.Contains(lines[len(lines)-1], `"error":"downloading `+name+`: `) || !strings.HasPrefix(errs, "yakbd version: downloading ") {
		t.Errorf("%d %q %q", code, out, errs)
	}
	if es, _ := os.ReadDir(empty); len(es) != 0 {
		t.Errorf("left %v", es)
	}
	// Offline: exit 1 too.
	t.Setenv("YAKBD_UPDATE_URL", "http://127.0.0.1:1/release.json")
	if code, _, _ := run("version", "-check", "-product", "editor", "-current", "0.4.0", "-download", empty); code != ExitError {
		t.Errorf("offline: exit %d", code)
	}
	// Elsewhere than this computer: refused for downloads.
	t.Setenv("YAKBD_UPDATE_URL", "https://example.invalid/release.json")
	if code, _, errs := run("version", "-check", "-download", empty); code != ExitError || errs == "" {
		t.Errorf("non-local override: exit %d %q", code, errs)
	}
}
