package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yakbd/yakbd-cli/internal/semver"
)

// The kinds of a release file (docs/commands.md, `version -download`): what the person or the editor does with it.
const (
	KindSetup    = "setup"    // a Windows installer: run it
	KindDMG      = "dmg"      // a macOS disk image: open it, drag the app to Applications
	KindAppImage = "appimage" // the Linux editor itself: start it
	KindArchive  = "archive"  // a .tar.gz of yakbd: unpack it
)

// assets is the file of each product per machine (GOOS/GOARCH of the running yakbd); Windows has one installer for
// every machine. The name comes from here, never from release.json.
var assets = map[string]map[string]string{
	"yakbd": {
		"windows": "yakbd-cli-setup.exe", "darwin": "yakbd-macos.tar.gz",
		"linux/amd64": "yakbd-linux-amd64.tar.gz", "linux/arm64": "yakbd-linux-arm64.tar.gz",
	},
	"editor": {
		"windows": "yakbd-gui-setup.exe", "darwin": "yakbd-gui.dmg",
		"linux/amd64": "yakbd-gui-x86_64.AppImage", "linux/arm64": "yakbd-gui-aarch64.AppImage",
	},
}

// AssetFor is the release file of p for a machine and its kind; ok is false when the release has none for it.
func AssetFor(p Product, goos, goarch string) (name, kind string, ok bool) {
	m := assets[p.Name]
	name, ok = m[goos]
	if !ok {
		name, ok = m[goos+"/"+goarch]
	}
	switch {
	case !ok:
		return "", "", false
	case strings.HasSuffix(name, ".exe"):
		kind = KindSetup
	case strings.HasSuffix(name, ".dmg"):
		kind = KindDMG
	case strings.HasSuffix(name, ".AppImage"):
		kind = KindAppImage
	default:
		kind = KindArchive
	}
	return name, kind, true
}

// Event is a step of a download for the caller's progress: "download" (the .part file and the size, first) and
// "progress" (bytes received so far).
type Event struct {
	Event    string
	Part     string
	Received int64
	Size     int64
}

// DownloadOptions of a download. URL (YAKBD_UPDATE_URL), UserAgent and Transport are the check's.
type DownloadOptions struct {
	Options
	Dir           string        // an existing folder
	GOOS, GOARCH  string        // the machine the file is for
	Stall         time.Duration // a download with no byte for this long fails; 0 means 30 s
	Progress      func(Event)   // may be nil
	ProgressEvery time.Duration // the shortest time between two "progress" events; 0 means 200 ms
}

// Downloaded is a downloaded file: its full path and kind, and a warning (the download mark could not be written).
type Downloaded struct {
	File, Kind, Warning string
}

// maxAsset bounds the size release.json may give a file.
const maxAsset = 1 << 30

var sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// CheckManifest is Check that also returns the release.json it read (nil when the check failed).
func CheckManifest(ctx context.Context, p Product, current string, o Options) (Result, *Manifest) {
	r := Result{Product: p.Name, Current: current}
	m, err := fetch(ctx, p, o)
	if err != nil {
		r.Error = err.Error()
		return r, nil
	}
	r.Latest, r.Page = m.Version, p.Page(m.Version)
	r.Newer = semver.Compare(m.Version, current) > 0
	return r, m
}

// Download fetches the file of release m for the machine into o.Dir (docs/commands.md, `version -download`): as
// `<file>.part`, checked against the size and SHA-256 that m lists, marked as downloaded on Windows, then renamed to
// `<file>`, or `<stem> (N)<suffix>` when another file has that name; a file of that name with the same bytes is the
// result. On any failure, a cancelled ctx among them, the .part file is deleted.
func Download(ctx context.Context, p Product, m *Manifest, o DownloadOptions) (Downloaded, error) {
	name, kind, ok := AssetFor(p, o.GOOS, o.GOARCH)
	if !ok {
		return Downloaded{}, fmt.Errorf("the %s release has no file for %s/%s", p.Display, o.GOOS, o.GOARCH)
	}
	a, ok := m.Assets[name]
	switch {
	case !ok:
		return Downloaded{}, fmt.Errorf("%s %s lists no %s", ManifestName, m.Version, name)
	case a.Size <= 0 || a.Size > maxAsset:
		return Downloaded{}, fmt.Errorf("%s gives %s the size %d", ManifestName, name, a.Size)
	case !sha256RE.MatchString(a.SHA256):
		return Downloaded{}, fmt.Errorf("%s gives %s no SHA-256", ManifestName, name)
	}
	addr, err := assetURL(p, m.Version, name, o.URL)
	if err != nil {
		return Downloaded{}, err
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return Downloaded{}, err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return Downloaded{}, fmt.Errorf("%s is not a folder", o.Dir)
	}
	part := filepath.Join(dir, name+".part")
	progress := o.Progress
	if progress == nil {
		progress = func(Event) {}
	}
	progress(Event{Event: "download", Part: part, Size: a.Size})
	d := Downloaded{Kind: kind}
	if err := fetchTo(ctx, addr, part, a, o, progress); err != nil {
		_ = os.Remove(part)
		return Downloaded{}, fmt.Errorf("downloading %s: %v", name, err)
	}
	if o.GOOS == "windows" {
		if err := markDownloaded(part); err != nil {
			d.Warning = fmt.Sprintf("Windows' download mark could not be written on %s (%v): Windows will not check it as a download", name, err)
		}
	}
	d.File, err = place(part, dir, name, a, kind)
	if err != nil {
		_ = os.Remove(part)
		return Downloaded{}, err
	}
	return d, nil
}

// assetURL is the file's address: the release's download address of the constant repository, or, under
// YAKBD_UPDATE_URL, the same folder as that release.json on this computer.
func assetURL(p Product, version, name, override string) (string, error) {
	if override == "" {
		return "https://github.com/yakbd/" + p.Repo + "/releases/download/v" + version + "/" + name, nil
	}
	u, err := url.Parse(override)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !isLoopback(u.Hostname()) {
		return "", fmt.Errorf("YAKBD_UPDATE_URL: %q is not on this computer (127.0.0.1, ::1 or localhost); -download refuses it", override)
	}
	return u.ResolveReference(&url.URL{Path: name}).String(), nil
}

// fetchTo writes the answer of addr into part, at most a.Size bytes, and checks size and SHA-256.
func fetchTo(ctx context.Context, addr, part string, a Asset, o DownloadOptions, progress func(Event)) error {
	stall := o.Stall
	if stall == 0 {
		stall = 30 * time.Second
	}
	every := o.ProgressEvery
	if every == 0 {
		every = 200 * time.Millisecond
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stalled := fmt.Errorf("no data for %v", stall)
	timer := time.AfterFunc(stall, func() { cancel(stalled) })
	defer timer.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return err
	}
	if o.UserAgent != "" {
		req.Header.Set("User-Agent", o.UserAgent)
	}
	resp, err := newClient(o.Options, 0).Do(req)
	if err != nil {
		if c := context.Cause(ctx); c != nil {
			return c
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != a.Size {
		return fmt.Errorf("the server sends %d bytes, %s says %d", resp.ContentLength, ManifestName, a.Size)
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	var n int64
	last := time.Now()
	buf := make([]byte, 64<<10)
	body := io.LimitReader(resp.Body, a.Size+1)
	for {
		k, rerr := body.Read(buf)
		if k > 0 {
			timer.Reset(stall)
			if _, err := f.Write(buf[:k]); err != nil {
				f.Close()
				return err
			}
			h.Write(buf[:k])
			n += int64(k)
			if now := time.Now(); now.Sub(last) >= every {
				last = now
				progress(Event{Event: "progress", Received: n, Size: a.Size})
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if c := context.Cause(ctx); c != nil {
				return c
			}
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if n != a.Size {
		return fmt.Errorf("%d bytes received, %s says %d", n, ManifestName, a.Size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != a.SHA256 {
		return fmt.Errorf("SHA-256 %s, %s says %s", got, ManifestName, a.SHA256)
	}
	progress(Event{Event: "progress", Received: n, Size: a.Size})
	return nil
}

// markDownloaded writes Windows' download mark, the stream Zone.Identifier with the Internet zone (MS-FSCC
// "Zone.Identifier Stream Name"; docs/updates.md "Windows' download mark").
func markDownloaded(path string) error {
	return os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}

// place gives the checked .part file its name in dir: name, or name (N) when another file has it; an existing file
// with the same bytes is the result (the .part file is deleted). An AppImage is made executable.
func place(part, dir, name string, a Asset, kind string) (string, error) {
	mode := fs.FileMode(0o644)
	if kind == KindAppImage {
		mode = 0o755
	}
	for i := 0; i < 100; i++ {
		target := filepath.Join(dir, numbered(name, i))
		st, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Chmod(part, mode); err != nil {
				return "", err
			}
			if err := os.Rename(part, target); err != nil {
				return "", err
			}
			return target, nil
		}
		if err == nil && st.Mode().IsRegular() && st.Size() == a.Size && sameHash(target, a.SHA256) {
			_ = os.Remove(part)
			if kind == KindAppImage {
				_ = os.Chmod(target, mode)
			}
			return target, nil
		}
	}
	return "", fmt.Errorf("%s: no free name (%s up to %s)", dir, name, numbered(name, 99))
}

// numbered is name for 0, else name with " (i)" before its suffix (".tar.gz" counts as one suffix).
func numbered(name string, i int) string {
	if i == 0 {
		return name
	}
	ext := filepath.Ext(name)
	if strings.HasSuffix(name, ".tar.gz") {
		ext = ".tar.gz"
	}
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext)
}

func sameHash(path, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == want
}
