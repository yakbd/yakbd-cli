package update

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var cliProduct = Products["yakbd"]

// serve answers every request with body and records the requests' User-Agent and cookies.
func serve(t *testing.T, body string) (*httptest.Server, *[]*http.Request) {
	t.Helper()
	var reqs []*http.Request
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs = append(reqs, r)
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s, &reqs
}

func manifest(t *testing.T, product, v string) string {
	t.Helper()
	b, err := NewManifest(product, v, map[string][]byte{"yakbd-linux-amd64.tar.gz": []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		name, body, current string
		newer               bool
		err                 string
	}{
		{"newer", manifest(t, "yakbd", "0.4.1"), "0.4.0", true, ""},
		{"same", manifest(t, "yakbd", "0.4.0"), "0.4.0", false, ""},
		{"older", manifest(t, "yakbd", "0.3.9"), "0.4.0", false, ""},
		{"minor as integer", manifest(t, "yakbd", "0.10.0"), "0.9.0", true, ""},
		{"rehearsal build below its release", manifest(t, "yakbd", "0.4.0"), "0.4.0-rehearsal.1", true, ""},
		{"pre-release manifest", manifest(t, "yakbd", "0.4.1-rehearsal.1"), "0.4.0", false, "pre-release, not used"},
		{"other product", manifest(t, "yakbd-gui", "0.5.0"), "0.4.0", false, `product "yakbd-gui"`},
		{"other format", `{"format":2,"product":"yakbd","version":"0.5.0","tag":"v0.5.0"}`, "0.4.0", false, "format 2"},
		{"tag mismatch", `{"format":1,"product":"yakbd","version":"0.5.0","tag":"v0.6.0"}`, "0.4.0", false, "does not name"},
		{"not json", `<html>`, "0.4.0", false, "not a release manifest"},
		{"too large", strings.Repeat(" ", maxManifest+1), "0.4.0", false, "larger than"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, reqs := serve(t, tc.body)
			r := Check(context.Background(), cliProduct, tc.current, Options{URL: s.URL, UserAgent: "yakbd/0.4.0"})
			if r.Newer != tc.newer || !strings.Contains(r.Error, tc.err) || (tc.err == "") != (r.Error == "") {
				t.Fatalf("%+v", r)
			}
			if tc.err == "" && r.Page != "https://github.com/yakbd/yakbd-cli/releases/tag/v"+r.Latest {
				t.Errorf("page %q", r.Page)
			}
			q := (*reqs)[0]
			if q.Header.Get("User-Agent") != "yakbd/0.4.0" || q.Header.Get("Cookie") != "" || q.URL.RawQuery != "" {
				t.Errorf("request sends %v %q", q.Header, q.URL.RawQuery)
			}
		})
	}
}

// TestPageNotFromManifest: the page shown is built from the constant repository, whatever the file says.
func TestPageNotFromManifest(t *testing.T) {
	s, _ := serve(t, `{"format":1,"product":"yakbd","version":"9.0.0","tag":"v9.0.0","page":"https://example.com/evil","assets":{}}`)
	r := Check(context.Background(), cliProduct, "0.4.0", Options{URL: s.URL})
	if r.Page != "https://github.com/yakbd/yakbd-cli/releases/tag/v9.0.0" || !r.Newer {
		t.Errorf("%+v", r)
	}
	r = Check(context.Background(), Products["editor"], "0.4.0", Options{URL: s.URL})
	if r.Error == "" {
		t.Errorf("the editor accepted the CLI's manifest: %+v", r)
	}
}

func TestOfflineAndTimeout(t *testing.T) {
	s, _ := serve(t, "")
	addr := s.URL
	s.Close()
	if r := Check(context.Background(), cliProduct, "0.4.0", Options{URL: addr}); r.Error == "" || r.Newer {
		t.Errorf("offline: %+v", r)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	start := time.Now()
	r := Check(context.Background(), cliProduct, "0.4.0", Options{URL: slow.URL, Timeout: 200 * time.Millisecond})
	if !strings.Contains(r.Error, "timeout after 200ms") || time.Since(start) > 2*time.Second {
		t.Errorf("timeout: %+v after %v", r, time.Since(start))
	}
	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	if r := Check(context.Background(), cliProduct, "0.4.0", Options{URL: notFound.URL}); !strings.Contains(r.Error, "HTTP 404") {
		t.Errorf("404: %+v", r)
	}
}

func TestRedirectToHTTPRefused(t *testing.T) {
	target, _ := serve(t, manifest(t, "yakbd", "0.5.0"))
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer tls.Close()
	r := Check(context.Background(), cliProduct, "0.4.0", Options{URL: tls.URL, Transport: tls.Client().Transport})
	if !strings.Contains(r.Error, "redirect from https to http refused") {
		t.Errorf("%+v", r)
	}
}

func TestCheckURL(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://example.com/release.json": true, "http://127.0.0.1:8080/r.json": true, "http://localhost/r.json": true,
		"http://[::1]:9/r.json": true, "http://example.com/release.json": false, "file:///etc/passwd": false,
		"https://": false, "ftp://example.com/x": false,
	} {
		if err := CheckURL(u); (err == nil) != ok {
			t.Errorf("%s: %v", u, err)
		}
	}
	if r := Check(context.Background(), cliProduct, "0.4.0", Options{URL: "http://example.com/r.json"}); !strings.Contains(r.Error, "YAKBD_UPDATE_URL") {
		t.Errorf("%+v", r)
	}
}

func TestNewManifest(t *testing.T) {
	files := map[string][]byte{"b.tar.gz": []byte("bb"), "a.exe": []byte("a"), "SHA256SUMS": []byte("s"), "release.json": []byte("old")}
	b, err := NewManifest("yakbd-gui", "0.4.0", files)
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "format": 1,
  "product": "yakbd-gui",
  "version": "0.4.0",
  "tag": "v0.4.0",
  "page": "https://github.com/yakbd/yakbd-gui/releases/tag/v0.4.0",
  "assets": {
    "a.exe": {
      "size": 1,
      "sha256": "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb"
    },
    "b.tar.gz": {
      "size": 2,
      "sha256": "3b64db95cb55c763391c707108489ae18b4112d783300de38e033b4c98c3deaf"
    }
  }
}
`
	if string(b) != want {
		t.Errorf("got\n%s", b)
	}
	if m, err := ParseManifest(b, Products["editor"]); err != nil || m.Assets["a.exe"].Size != 1 {
		t.Errorf("%+v %v", m, err)
	}
	for _, bad := range [][2]string{{"yakbd", "0.4.0-preview.1"}, {"yakbd", "v0.4.0"}, {"editor", "0.4.0"}, {"yakbd", "0.4"}} {
		if _, err := NewManifest(bad[0], bad[1], files); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := NewManifest("yakbd", "0.4.0-rehearsal.2", files); err != nil {
		t.Error(err)
	}
	if _, err := NewManifest("yakbd", "0.4.0", map[string][]byte{"SHA256SUMS": nil}); err == nil {
		t.Error("an empty release accepted")
	}
}

// auto is an automatic check with a fake check, a cache in a temporary folder and a terminal.
func auto(t *testing.T, env map[string]string, result Result) (*Auto, *int) {
	t.Helper()
	calls := 0
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	return &Auto{
		Product:    cliProduct,
		Current:    "0.4.0",
		Getenv:     func(k string) string { return env[k] },
		IsTerminal: true,
		CacheFile:  filepath.Join(t.TempDir(), "yakbd", "update-check.json"),
		Now:        func() time.Time { return now },
		check:      func(Options) Result { calls++; return result },
	}, &calls
}

var newerResult = Result{Product: "yakbd", Current: "0.4.0", Latest: "0.4.1", Page: cliProduct.Page("0.4.1"), Newer: true}

func TestAutoDisabled(t *testing.T) {
	for _, tc := range []struct {
		env      map[string]string
		terminal bool
		current  string
		want     string
	}{
		{nil, true, "0.4.0", ""},
		{nil, false, "0.4.0", "not a terminal"},
		{map[string]string{"CI": "true"}, true, "0.4.0", "CI"},
		{map[string]string{"YAKBD_NO_UPDATE_CHECK": "1"}, true, "0.4.0", "YAKBD_NO_UPDATE_CHECK"},
		{map[string]string{"YAKBD_NO_UPDATE_CHECK": "0"}, true, "0.4.0", ""},
		{map[string]string{"NO_UPDATE_NOTIFIER": "1"}, true, "0.4.0", "NO_UPDATE_NOTIFIER"},
		{nil, true, "0.4.0-dev", "development or rehearsal"},
		{nil, true, "0.4.0-rehearsal.1", "development or rehearsal"},
		{map[string]string{"YAKBD_UPDATE_URL": "http://127.0.0.1:1/r.json"}, true, "0.4.0-rehearsal.1", ""},
	} {
		a, calls := auto(t, tc.env, newerResult)
		a.IsTerminal, a.Current = tc.terminal, tc.current
		got := a.Disabled()
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%v %v %s: %q", tc.env, tc.terminal, tc.current, got)
		}
		var w bytes.Buffer
		a.Start().Finish(&w, time.Second)
		if (got == "") != (*calls == 1) || (got == "") != (w.Len() > 0) {
			t.Errorf("%v: %d calls, printed %q", tc.env, *calls, w.String())
		}
	}
}

func TestAutoOncePerInterval(t *testing.T) {
	a, calls := auto(t, nil, newerResult)
	var w bytes.Buffer
	a.Start().Finish(&w, time.Second)
	if *calls != 1 || w.String() != "yakbd 0.4.1 is available (this is 0.4.0): https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.1 (YAKBD_NO_UPDATE_CHECK=1 turns this notice off)\n" {
		t.Fatalf("%d %q", *calls, w.String())
	}
	b, _ := os.ReadFile(a.CacheFile)
	var c cache
	if json.Unmarshal(b, &c) != nil || c.Latest != "0.4.1" || !c.CheckedAt.Equal(a.Now()) || c.URL != cliProduct.URL() {
		t.Errorf("cache %s", b)
	}
	if a.Start() != nil {
		t.Error("checked again at once")
	}
	base := a.Now()
	a.Now = func() time.Time { return base.Add(Interval - time.Minute) }
	if a.Start() != nil {
		t.Error("checked again within a day")
	}
	a.Now = func() time.Time { return base.Add(-time.Hour) } // clock set back: the record lies in the future
	if pd := a.Start(); pd == nil {
		t.Error("a check in the future kept")
	} else {
		pd.Finish(&w, time.Second)
	}
	a.Now = func() time.Time { return base.Add(Interval + time.Hour) }
	a.Start().Finish(&w, time.Second)
	if *calls != 3 {
		t.Errorf("%d calls", *calls)
	}
}

// TestAutoFailureRecorded: an offline machine tries once a day, and prints nothing.
func TestAutoFailureRecorded(t *testing.T) {
	a, calls := auto(t, nil, Result{Error: "offline"})
	var w bytes.Buffer
	a.Start().Finish(&w, time.Second)
	if w.Len() != 0 || a.Start() != nil || *calls != 1 {
		t.Errorf("%q, %d calls", w.String(), *calls)
	}
	os.WriteFile(a.CacheFile, []byte("{broken"), 0o600)
	if pd := a.Start(); pd == nil {
		t.Error("a broken cache stops the check")
	} else {
		pd.Finish(&w, time.Second)
	}
}

// TestAutoURLChange: a check against another address (YAKBD_UPDATE_URL) is not held back by the cache.
func TestAutoURLChange(t *testing.T) {
	env := map[string]string{}
	a, _ := auto(t, env, newerResult)
	a.Start().Finish(new(bytes.Buffer), time.Second)
	env["YAKBD_UPDATE_URL"] = "http://127.0.0.1:1/r.json"
	if pd := a.Start(); pd == nil {
		t.Error("cache of another address used")
	} else {
		pd.Finish(new(bytes.Buffer), time.Second)
	}
}

// TestAutoWaitBounded: a slow check costs the command at most the wait, and prints nothing.
func TestAutoWaitBounded(t *testing.T) {
	a, _ := auto(t, nil, newerResult)
	release := make(chan struct{})
	a.check = func(Options) Result { <-release; return newerResult }
	start := time.Now()
	var w bytes.Buffer
	pd := a.Start()
	pd.Finish(&w, 100*time.Millisecond)
	if d := time.Since(start); d > time.Second || w.Len() != 0 {
		t.Errorf("%v %q", d, w.String())
	}
	close(release)
	<-pd.done // the late check ends before the temporary folder goes
}

// TestAutoRealRequest: the automatic check against a test server, with YAKBD_UPDATE_URL.
func TestAutoRealRequest(t *testing.T) {
	s, reqs := serve(t, manifest(t, "yakbd", "0.5.0"))
	a, _ := auto(t, map[string]string{"YAKBD_UPDATE_URL": s.URL}, Result{})
	a.check = nil
	a.Options = Options{UserAgent: "yakbd/0.4.0"}
	var w bytes.Buffer
	a.Start().Finish(&w, 2*time.Second)
	if !strings.HasPrefix(w.String(), "yakbd 0.5.0 is available (this is 0.4.0): https://github.com/yakbd/yakbd-cli/releases/tag/v0.5.0") || len(*reqs) != 1 {
		t.Errorf("%q, %d requests", w.String(), len(*reqs))
	}
}

func TestMessage(t *testing.T) {
	if m := newerResult.Message(cliProduct); m != "yakbd 0.4.1 is available: https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.1" {
		t.Error(m)
	}
	if m := (Result{Current: "0.4.0", Latest: "0.4.0"}).Message(Products["editor"]); m != "YAKBD Editor 0.4.0 is up to date" {
		t.Error(m)
	}
}
