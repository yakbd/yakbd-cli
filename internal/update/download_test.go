package update

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAssetFor(t *testing.T) {
	for _, c := range []struct{ product, goos, goarch, name, kind string }{
		{"editor", "windows", "386", "yakbd-gui-setup.exe", KindSetup},
		{"editor", "windows", "arm64", "yakbd-gui-setup.exe", KindSetup},
		{"editor", "darwin", "arm64", "yakbd-gui.dmg", KindDMG},
		{"editor", "linux", "amd64", "yakbd-gui-x86_64.AppImage", KindAppImage},
		{"editor", "linux", "arm64", "yakbd-gui-aarch64.AppImage", KindAppImage},
		{"yakbd", "windows", "amd64", "yakbd-cli-setup.exe", KindSetup},
		{"yakbd", "darwin", "amd64", "yakbd-macos.tar.gz", KindArchive},
		{"yakbd", "linux", "arm64", "yakbd-linux-arm64.tar.gz", KindArchive},
	} {
		name, kind, ok := AssetFor(Products[c.product], c.goos, c.goarch)
		if !ok || name != c.name || kind != c.kind {
			t.Errorf("%v: %s %s %v", c, name, kind, ok)
		}
	}
	if _, _, ok := AssetFor(Products["editor"], "linux", "386"); ok {
		t.Error("linux/386 has a file")
	}
	if _, _, ok := AssetFor(Products["yakbd"], "freebsd", "amd64"); ok {
		t.Error("freebsd has a file")
	}
}

func TestNumbered(t *testing.T) {
	for _, c := range []struct {
		name string
		i    int
		want string
	}{
		{"yakbd-gui-setup.exe", 0, "yakbd-gui-setup.exe"},
		{"yakbd-gui-setup.exe", 1, "yakbd-gui-setup (1).exe"},
		{"yakbd-linux-amd64.tar.gz", 2, "yakbd-linux-amd64 (2).tar.gz"},
		{"yakbd-gui-x86_64.AppImage", 1, "yakbd-gui-x86_64 (1).AppImage"},
	} {
		if got := numbered(c.name, c.i); got != c.want {
			t.Errorf("%s %d: %s", c.name, c.i, got)
		}
	}
}

// release serves a release.json of the editor at version v listing the AppImage (and what else files has) and the
// files themselves; body, when set, replaces what is sent for the AppImage (the listed bytes stay files').
type release struct {
	files    map[string][]byte
	body     func(w http.ResponseWriter, r *http.Request)
	requests []string
}

const appImage = "yakbd-gui-x86_64.AppImage"

func newRelease(t *testing.T, v string, data []byte) (*release, string) {
	t.Helper()
	rel := &release{files: map[string][]byte{appImage: data, "yakbd-gui-setup.exe": []byte("MZ setup")}}
	m, err := NewManifest("yakbd-gui", v, rel.files)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/rel/")
		rel.requests = append(rel.requests, name+" "+r.Header.Get("User-Agent"))
		switch {
		case name == ManifestName:
			w.Write(m)
		case name == appImage && rel.body != nil:
			rel.body(w, r)
		case rel.files[name] != nil:
			w.Header().Set("Content-Length", strconv.Itoa(len(rel.files[name])))
			w.Write(rel.files[name])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return rel, s.URL + "/rel/" + ManifestName
}

// get checks and downloads the editor for linux/amd64 into dir.
func get(t *testing.T, ctx context.Context, url, dir string, events *[]Event) (Downloaded, error) {
	t.Helper()
	p := Products["editor"]
	r, m := CheckManifest(ctx, p, "0.4.0", Options{URL: url, UserAgent: "yakbd/test"})
	if r.Error != "" || !r.Newer {
		t.Fatalf("check: %+v", r)
	}
	return Download(ctx, p, m, DownloadOptions{Options: Options{URL: url, UserAgent: "yakbd/test"}, Dir: dir, GOOS: "linux",
		GOARCH: "amd64", Stall: 300 * time.Millisecond, ProgressEvery: time.Nanosecond,
		Progress: func(e Event) {
			if events != nil {
				*events = append(*events, e)
			}
		}})
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestDownload(t *testing.T) {
	data := bytes.Repeat([]byte("appimage "), 50000)
	rel, url := newRelease(t, "0.4.1", data)
	dir := t.TempDir()
	var events []Event
	d, err := get(t, context.Background(), url, dir, &events)
	want := filepath.Join(dir, appImage)
	if err != nil || d.File != want || d.Kind != KindAppImage || d.Warning != "" {
		t.Fatalf("%+v %v", d, err)
	}
	if b, _ := os.ReadFile(want); !bytes.Equal(b, data) {
		t.Error("bytes differ")
	}
	if st, _ := os.Stat(want); st.Mode().Perm() != 0o755 {
		t.Errorf("mode %v", st.Mode())
	}
	if len(events) < 2 || events[0].Event != "download" || events[0].Part != want+".part" || events[0].Size != int64(len(data)) ||
		events[len(events)-1] != (Event{Event: "progress", Received: int64(len(data)), Size: int64(len(data))}) {
		t.Errorf("events %+v", events)
	}
	if got := strings.Join(rel.requests, ", "); got != "release.json yakbd/test, "+appImage+" yakbd/test" {
		t.Errorf("requests %s", got)
	}

	// Again: the same bytes are there, so that file is the answer; nothing new is left.
	d, err = get(t, context.Background(), url, dir, nil)
	if err != nil || d.File != want || strings.Join(leftovers(t, dir), ",") != appImage {
		t.Errorf("%+v %v %v", d, err, leftovers(t, dir))
	}
	// Another file of that name is never overwritten.
	if err := os.WriteFile(want, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err = get(t, context.Background(), url, dir, nil)
	if err != nil || d.File != filepath.Join(dir, "yakbd-gui-x86_64 (1).AppImage") {
		t.Errorf("%+v %v", d, err)
	}
	if b, _ := os.ReadFile(want); string(b) != "mine" {
		t.Error("overwritten")
	}
}

func TestDownloadRefusals(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 100000)
	for _, c := range []struct {
		name string
		body func(w http.ResponseWriter, r *http.Request)
		want string
	}{
		{"hash mismatch", func(w http.ResponseWriter, r *http.Request) {
			b := bytes.Clone(data)
			b[500] = 'y'
			w.Write(b)
		}, "SHA-256 "},
		{"size mismatch (header)", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "99999")
			w.Write(data[:99999])
		}, "the server sends 99999 bytes, release.json says 100000"},
		{"too short", func(w http.ResponseWriter, r *http.Request) {
			w.(http.Flusher).Flush() // chunked: no length announced
			w.Write(data[:5000])
		}, "5000 bytes received, release.json says 100000"},
		{"too long", func(w http.ResponseWriter, r *http.Request) {
			w.(http.Flusher).Flush()
			w.Write(append(bytes.Clone(data), 'z'))
		}, "100001 bytes received"},
		{"not found", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }, "HTTP 404"},
		{"stalled", func(w http.ResponseWriter, r *http.Request) {
			w.(http.Flusher).Flush()
			w.Write(data[:1000])
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}, "no data for 300ms"},
	} {
		rel, url := newRelease(t, "0.4.1", data)
		rel.body = c.body
		dir := t.TempDir()
		_, err := get(t, context.Background(), url, dir, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.HasPrefix(err.Error(), "downloading "+appImage+": ") {
			t.Errorf("%s: %v", c.name, err)
		}
		if l := leftovers(t, dir); len(l) != 0 {
			t.Errorf("%s: left %v", c.name, l)
		}
	}
}

// TestDownloadCancel: a cancelled download deletes its .part file.
func TestDownloadCancel(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 1<<20)
	rel, url := newRelease(t, "0.4.1", data)
	rel.body = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data[:1<<16])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	p := Products["editor"]
	_, m := CheckManifest(ctx, p, "0.4.0", Options{URL: url})
	_, err := Download(ctx, p, m, DownloadOptions{Options: Options{URL: url}, Dir: dir, GOOS: "linux", GOARCH: "amd64",
		ProgressEvery: time.Nanosecond, Progress: func(e Event) {
			if e.Event == "progress" && e.Received > 0 {
				cancel()
			}
		}})
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("%v", err)
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Errorf("left %v", l)
	}
}

// TestDownloadAddress: the address is the constant repository's for the checked version; YAKBD_UPDATE_URL moves it
// next to that release.json, and only on this computer.
func TestDownloadAddress(t *testing.T) {
	p := Products["editor"]
	if a, err := assetURL(p, "0.4.1", "yakbd-gui.dmg", ""); err != nil || a != "https://github.com/yakbd/yakbd-gui/releases/download/v0.4.1/yakbd-gui.dmg" {
		t.Errorf("%s %v", a, err)
	}
	if a, err := assetURL(p, "0.4.1", "yakbd-gui.dmg", "http://127.0.0.1:8080/a/release.json"); err != nil || a != "http://127.0.0.1:8080/a/yakbd-gui.dmg" {
		t.Errorf("%s %v", a, err)
	}
	for _, o := range []string{"https://example.com/release.json", "http://192.168.1.2/release.json", "file:///tmp/release.json"} {
		if _, err := assetURL(p, "0.4.1", "yakbd-gui.dmg", o); err == nil || !strings.Contains(err.Error(), "-download refuses it") {
			t.Errorf("%s: %v", o, err)
		}
	}
	// Names that release.json does not list, or a machine without a file.
	m := &Manifest{Version: "0.4.1", Assets: map[string]Asset{}}
	if _, err := Download(context.Background(), p, m, DownloadOptions{Dir: t.TempDir(), GOOS: "linux", GOARCH: "amd64"}); err == nil || !strings.Contains(err.Error(), "lists no yakbd-gui-x86_64.AppImage") {
		t.Errorf("%v", err)
	}
	if _, err := Download(context.Background(), p, m, DownloadOptions{Dir: t.TempDir(), GOOS: "plan9", GOARCH: "amd64"}); err == nil || !strings.Contains(err.Error(), "no file for plan9/amd64") {
		t.Errorf("%v", err)
	}
	m.Assets[appImage] = Asset{Size: 10, SHA256: strings.Repeat("0", 64)}
	if _, err := Download(context.Background(), p, m, DownloadOptions{Dir: filepath.Join(t.TempDir(), "missing"), GOOS: "linux", GOARCH: "amd64"}); err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("%v", err)
	}
}
