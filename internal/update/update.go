// Package update finds out whether a newer release of yakbd or of the editor exists (docs/updates.md). Each
// release carries a small file, release.json (the Manifest), fetched from the release's constant download address
// https://github.com/yakbd/<repo>/releases/latest/download/release.json. The request sends no identifiers: a
// generic User-Agent, no cookies, nothing about the machine. Proxies come from the environment
// (net/http.ProxyFromEnvironment). The release page a caller shows is built from the constant repository and the
// checked version, never from the downloaded file. Download fetches a release's file for this machine only when the
// person asks (`yakbd version -check -download`, the editor's "Download and install"), checks it against the
// release.json and runs nothing.
//
// The layout installers (installer/stub) never import this package: they stay offline.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/yakbd/yakbd-cli/internal/semver"
)

// ManifestFormat is the "format" member of release.json this package writes and reads; a later shape that a reader
// of this format cannot use gets another number.
const ManifestFormat = 1

// ManifestName is the release asset's file name.
const ManifestName = "release.json"

// Product is one thing that is released with a release.json.
type Product struct {
	Name     string // as -product names it: "yakbd" or "editor"
	Manifest string // the manifest's "product": "yakbd" or "yakbd-gui"
	Repo     string // the repository in the organisation yakbd
	Display  string // in messages
}

// Products are the released products, by Name.
var Products = map[string]Product{
	"yakbd":  {Name: "yakbd", Manifest: "yakbd", Repo: "yakbd-cli", Display: "yakbd"},
	"editor": {Name: "editor", Manifest: "yakbd-gui", Repo: "yakbd-gui", Display: "YAKBD Editor"},
}

// ProductByManifest returns the product whose manifest names it so.
func ProductByManifest(name string) (Product, bool) {
	for _, p := range Products {
		if p.Manifest == name {
			return p, true
		}
	}
	return Product{}, false
}

// URL is the address of the product's newest release.json.
func (p Product) URL() string { return p.Download(ManifestName) }

// Download is the address of the file name in the product's newest release (the release's constant download path).
func (p Product) Download(name string) string {
	return "https://github.com/yakbd/" + p.Repo + "/releases/latest/download/" + name
}

// Page is the page of the product's release of version v.
func (p Product) Page(v string) string {
	return "https://github.com/yakbd/" + p.Repo + "/releases/tag/v" + v
}

// Asset is one file of a release in the manifest.
type Asset struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is release.json. Members in this order; no date, so a rebuild gives the same bytes.
type Manifest struct {
	Format  int              `json:"format"`
	Product string           `json:"product"`
	Version string           `json:"version"`
	Tag     string           `json:"tag"`
	Page    string           `json:"page"`
	Assets  map[string]Asset `json:"assets"`
}

// NewManifest writes the release.json of product (its manifest name, "yakbd" or "yakbd-gui") at version v, which is
// major.minor.patch or a rehearsal's major.minor.patch-rehearsal.N, listing every file except SHA256SUMS and
// release.json itself. SHA256SUMS lists release.json.
func NewManifest(product, v string, files map[string][]byte) ([]byte, error) {
	p, ok := ProductByManifest(product)
	if !ok {
		return nil, fmt.Errorf("product %q is not yakbd or yakbd-gui", product)
	}
	if !semver.IsRelease(v) && !semver.IsRehearsal(v) {
		return nil, fmt.Errorf("version %q is not major.minor.patch or major.minor.patch-rehearsal.N", v)
	}
	m := Manifest{Format: ManifestFormat, Product: p.Manifest, Version: v, Tag: "v" + v, Page: p.Page(v), Assets: map[string]Asset{}}
	names := make([]string, 0, len(files))
	for n := range files {
		if n != "SHA256SUMS" && n != ManifestName {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, errors.New("no files to list")
	}
	for _, n := range names {
		m.Assets[n] = Asset{Size: int64(len(files[n])), SHA256: sha256Hex(files[n])}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Result is the outcome of a check, also the JSON of `yakbd version -check -json` (docs/commands.md).
type Result struct {
	Product string `json:"product"`
	Current string `json:"current"`
	Latest  string `json:"latest,omitempty"`
	Page    string `json:"page,omitempty"`
	Newer   bool   `json:"newer"`
	Error   string `json:"error,omitempty"`
	File    string `json:"file,omitempty"` // with -download: the downloaded file
	Kind    string `json:"kind,omitempty"` // with -download: what the file is (KindSetup ...)
}

// Options of a check. The zero value checks the product's constant URL with a 3 s timeout.
type Options struct {
	URL       string        // the manifest's address instead of the product's (YAKBD_UPDATE_URL)
	Timeout   time.Duration // the whole request, redirects included; 0 means DefaultTimeout
	UserAgent string        // "yakbd/<version>"
	Transport http.RoundTripper
}

// DefaultTimeout bounds a check.
const DefaultTimeout = 3 * time.Second

// maxManifest bounds the bytes read; a release.json has a few hundred.
const maxManifest = 64 << 10

// CheckURL accepts a manifest address: https://, or http:// on this machine only (127.0.0.1, ::1, localhost), for
// test servers.
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch {
	case u.Scheme == "https" && u.Host != "":
		return nil
	case u.Scheme == "http" && isLoopback(u.Hostname()):
		return nil
	}
	return fmt.Errorf("%q is neither an https:// address nor an http:// address on 127.0.0.1 or localhost", raw)
}

func isLoopback(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Check fetches the product's release.json and compares its version with current.
func Check(ctx context.Context, p Product, current string, o Options) Result {
	r, _ := CheckManifest(ctx, p, current, o)
	return r
}

// newClient is the HTTP client of a check (timeout: the whole request) or a download (timeout 0: the caller bounds
// it): proxies from the environment, at most 10 redirects, never from https to http.
func newClient(o Options, timeout time.Duration) *http.Client {
	tr := o.Transport
	if tr == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = http.ProxyFromEnvironment
		tr = t
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("more than 10 redirects")
			}
			if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect from https to %s refused", req.URL.Scheme)
			}
			return nil
		},
	}
}

func fetch(ctx context.Context, p Product, o Options) (*Manifest, error) {
	addr := p.URL()
	if o.URL != "" {
		if err := CheckURL(o.URL); err != nil {
			return nil, fmt.Errorf("YAKBD_UPDATE_URL: %v", err)
		}
		addr = o.URL
	}
	timeout := o.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	client := newClient(o, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	if o.UserAgent != "" {
		req.Header.Set("User-Agent", o.UserAgent)
	}
	req.Header.Set("Accept", "application/json")
	what := "fetching the " + p.Display + " " + ManifestName
	if p.Name == "editor" {
		what = "fetching the editor's " + ManifestName
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return nil, fmt.Errorf("%s: timeout after %v", what, timeout)
		}
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("%s: %v", what, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %s", what, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxManifest+1))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() || errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s: timeout after %v", what, timeout)
		}
		return nil, fmt.Errorf("%s: %v", what, err)
	}
	if len(b) > maxManifest {
		return nil, fmt.Errorf("%s: larger than %d bytes", what, maxManifest)
	}
	m, err := ParseManifest(b, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", what, err)
	}
	return m, nil
}

// ParseManifest reads a release.json and checks that a reader can use it for p: format 1, p's product, a version
// major.minor.patch (a pre-release, such as a rehearsal, is not used) and the tag "v" + version.
func ParseManifest(b []byte, p Product) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("not a release manifest: %v", err)
	}
	switch {
	case m.Format != ManifestFormat:
		return nil, fmt.Errorf("format %d, this yakbd reads format %d", m.Format, ManifestFormat)
	case m.Product != p.Manifest:
		return nil, fmt.Errorf("product %q, want %q", m.Product, p.Manifest)
	case semver.Valid(m.Version) && !semver.IsRelease(m.Version):
		return nil, fmt.Errorf("version %s is a pre-release, not used", m.Version)
	case !semver.IsRelease(m.Version):
		return nil, fmt.Errorf("version %q is not major.minor.patch", m.Version)
	case m.Tag != "v"+m.Version:
		return nil, fmt.Errorf("tag %q does not name version %s", m.Tag, m.Version)
	}
	return &m, nil
}

// Message is the one line a check prints for people.
func (r Result) Message(p Product) string {
	switch {
	case r.Error != "":
		return r.Error
	case r.Newer:
		return fmt.Sprintf("%s %s is available: %s", p.Display, r.Latest, r.Page)
	}
	return fmt.Sprintf("%s %s is up to date", p.Display, r.Current)
}
