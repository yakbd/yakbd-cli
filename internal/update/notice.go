package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/yakbd/yakbd-cli/internal/semver"
)

// Interval is the shortest time between two automatic checks.
const Interval = 24 * time.Hour

// NoticeWait is the longest a command waits, after it finished, for an automatic check still running.
const NoticeWait = time.Second

// Auto is the automatic check a command runs alongside its work (docs/updates.md "When").
type Auto struct {
	Product    Product
	Current    string               // the running tool's version
	Getenv     func(string) string  // os.Getenv
	IsTerminal bool                 // stderr is a terminal
	CacheFile  string               // CacheFile(); "" means no check
	Now        func() time.Time     // time.Now
	Options    Options              // URL comes from YAKBD_UPDATE_URL
	check      func(Options) Result // Check, replaced by tests
}

// CacheFile is where the time of the last automatic check is kept: <user cache folder>/yakbd/update-check.json.
func CacheFile() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "yakbd", "update-check.json")
}

// cache is the cache file's content.
type cache struct {
	CheckedAt time.Time `json:"checkedAt"`        // when the last automatic check started
	URL       string    `json:"url"`              // the address it asked
	Latest    string    `json:"latest,omitempty"` // what it found
}

// Disabled says why the automatic check does not run, or "" when it runs.
func (a *Auto) Disabled() string {
	env := a.Getenv
	switch {
	case !a.IsTerminal:
		return "stderr is not a terminal"
	case env("CI") != "":
		return "CI is set"
	case env("YAKBD_NO_UPDATE_CHECK") != "" && env("YAKBD_NO_UPDATE_CHECK") != "0":
		return "YAKBD_NO_UPDATE_CHECK is set"
	case env("NO_UPDATE_NOTIFIER") != "":
		return "NO_UPDATE_NOTIFIER is set"
	case !semver.IsRelease(a.Current) && env("YAKBD_UPDATE_URL") == "":
		return "a development or rehearsal build (" + a.Current + ")"
	case a.CacheFile == "":
		return "no cache folder"
	}
	return ""
}

func (a *Auto) url() string {
	if u := a.Getenv("YAKBD_UPDATE_URL"); u != "" {
		return u
	}
	return a.Product.URL()
}

// due reads the cache: true when the last check is older than Interval, asked another address, lies in the future
// or cannot be read.
func (a *Auto) due() bool {
	b, err := os.ReadFile(a.CacheFile)
	if err != nil {
		return true
	}
	var c cache
	if json.Unmarshal(b, &c) != nil || c.URL != a.url() {
		return true
	}
	now := a.Now()
	return c.CheckedAt.After(now) || now.Sub(c.CheckedAt) >= Interval
}

// record writes the cache file: through a temporary file and a rename, so a reader never sees half of it.
func (a *Auto) record(c cache) {
	dir := filepath.Dir(a.CacheFile)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	b, _ := json.Marshal(c)
	f, err := os.CreateTemp(dir, ".update-check-*")
	if err != nil {
		return
	}
	_, werr := f.Write(append(b, '\n'))
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), a.CacheFile) != nil {
		os.Remove(f.Name())
	}
}

// Pending is a running automatic check.
type Pending struct {
	done   chan Result
	p      Product
	cancel context.CancelFunc
}

// Start begins the automatic check when it is enabled and due, and returns nil otherwise. The attempt is recorded
// before the request, so an offline machine tries once a day, not on every command.
func (a *Auto) Start() *Pending {
	if a.Disabled() != "" || !a.due() {
		return nil
	}
	started := a.Now()
	u := a.url()
	a.record(cache{CheckedAt: started, URL: u})
	o := a.Options
	o.URL = a.Getenv("YAKBD_UPDATE_URL")
	check := a.check
	ctx, cancel := context.WithCancel(context.Background())
	if check == nil {
		check = func(o Options) Result { return Check(ctx, a.Product, a.Current, o) }
	}
	pd := &Pending{done: make(chan Result, 1), p: a.Product, cancel: cancel}
	ac := *a // the goroutine keeps its own copy
	go func() {
		r := check(o)
		if r.Error == "" {
			ac.record(cache{CheckedAt: started, URL: u, Latest: r.Latest})
		}
		pd.done <- r
	}()
	return pd
}

// Finish waits at most wait for the check and prints one line on w when a newer release exists. Nothing is printed
// when the check failed or did not finish in time. A nil Pending does nothing.
func (pd *Pending) Finish(w io.Writer, wait time.Duration) {
	if pd == nil {
		return
	}
	defer pd.cancel()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case r := <-pd.done:
		if r.Error == "" && r.Newer {
			fmt.Fprintf(w, "%s %s is available (this is %s): %s (YAKBD_NO_UPDATE_CHECK=1 turns this notice off)\n",
				pd.p.Display, r.Latest, r.Current, r.Page)
		}
	case <-t.C:
	}
}
