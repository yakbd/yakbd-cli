package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"time"

	"github.com/yakbd/yakbd-cli/internal/semver"
	"github.com/yakbd/yakbd-cli/internal/update"
)

// current is the running tool's version: the release version of a release build, VersionString otherwise.
func current() string {
	if Release != "" {
		return Release
	}
	return VersionString()
}

// userAgent is the only thing an update check says about the tool (docs/updates.md).
func userAgent() string { return "yakbd/" + current() }

// versionCmd is `yakbd version [-check [-json] [-product yakbd|editor] [-current V]]` (docs/commands.md).
func versionCmd(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("version", "", stderr)
	check := fs.Bool("check", false, "ask whether a newer release exists (docs/updates.md)")
	asJSON := fs.Bool("json", false, "with -check: print one JSON object")
	product := fs.String("product", "yakbd", "with -check: yakbd or editor")
	cur := fs.String("current", "", "with -check: the version to compare with (default: this tool's own; required with -product editor)")
	dir := fs.String("download", "", "with -check: download the newer release's file for this computer into this folder")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if !argsFit(fs, "version", fs.Args(), 0, 0, "", "version takes no arguments", stderr) {
		return ExitUsage
	}
	if !*check {
		set := false
		fs.Visit(func(f *flag.Flag) { set = true })
		if set {
			fmt.Fprintln(stderr, "yakbd version: -json, -product, -current and -download need -check")
			return ExitUsage
		}
		fmt.Fprintf(stdout, "yakbd %s\n", current())
		return ExitOK
	}
	p, ok := update.Products[*product]
	if !ok {
		fmt.Fprintf(stderr, "yakbd version: -product %q is not yakbd or editor\n", *product)
		return ExitUsage
	}
	c := *cur
	switch {
	case c == "" && p.Name == "editor":
		fmt.Fprintln(stderr, "yakbd version: -product editor needs -current (the editor's version)")
		return ExitUsage
	case c == "":
		c = current()
	case !semver.Valid(c):
		fmt.Fprintf(stderr, "yakbd version: -current %q is not a semantic version such as 0.4.0\n", c)
		return ExitUsage
	}
	o := update.Options{URL: os.Getenv("YAKBD_UPDATE_URL"), UserAgent: userAgent()}
	if *dir != "" {
		return download(p, c, *dir, *asJSON, o, stdout, stderr)
	}
	r := update.Check(context.Background(), p, c, o)
	if r.Error != "" {
		fmt.Fprintf(stderr, "yakbd version: %s\n", r.Error)
	}
	if *asJSON {
		b, _ := json.Marshal(r)
		fmt.Fprintf(stdout, "%s\n", b)
	} else if r.Error == "" {
		fmt.Fprintln(stdout, r.Message(p))
	}
	return ExitOK
}

// download is `version -check -download DIR` (docs/commands.md "Downloading a release"): the check, then, when a
// newer release exists, its file for this machine into dir. Exit 1 when the check or the download failed or Ctrl+C
// stopped it (the .part file is deleted).
func download(p update.Product, current, dir string, asJSON bool, o update.Options, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	line := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(stdout, "%s\n", b)
	}
	r, m := update.CheckManifest(ctx, p, current, o)
	if r.Error == "" && r.Newer {
		d, err := update.Download(ctx, p, m, update.DownloadOptions{Options: o, Dir: dir, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
			Progress: func(e update.Event) {
				if !asJSON {
					return
				}
				switch e.Event {
				case "download":
					line(struct {
						Event string `json:"event"`
						Part  string `json:"part"`
						Size  int64  `json:"size"`
					}{e.Event, e.Part, e.Size})
				case "progress":
					line(struct {
						Event    string `json:"event"`
						Received int64  `json:"received"`
						Size     int64  `json:"size"`
					}{e.Event, e.Received, e.Size})
				}
			}})
		switch {
		case err != nil && ctx.Err() != nil:
			r.Error = "the download was interrupted"
		case err != nil:
			r.Error = err.Error()
		default:
			r.File, r.Kind = d.File, d.Kind
			if d.Warning != "" {
				fmt.Fprintf(stderr, "yakbd version: %s\n", d.Warning)
			}
		}
	}
	if r.Error != "" {
		fmt.Fprintf(stderr, "yakbd version: %s\n", r.Error)
	}
	switch {
	case asJSON:
		line(r)
	case r.File != "":
		fmt.Fprintf(stdout, "%s %s downloaded: %s\n", p.Display, r.Latest, r.File)
	case r.Error == "":
		fmt.Fprintln(stdout, r.Message(p))
	}
	if r.Error != "" {
		return ExitError
	}
	return ExitOK
}

// StartUpdateNotice begins the automatic update check for a command line (docs/updates.md "When"); the caller
// runs the command, then calls Finish on the result (nil when no check runs) with stderr.
func StartUpdateNotice(args []string, stderr *os.File) *UpdateNotice {
	if len(args) > 0 && (args[0] == "version" || args[0] == "-version" || args[0] == "--version") { // `version -check` checks anyway
		return nil
	}
	a := &update.Auto{
		Product:    update.Products["yakbd"],
		Current:    current(),
		Getenv:     os.Getenv,
		IsTerminal: update.IsTerminal(stderr),
		CacheFile:  update.CacheFile(),
		Now:        time.Now,
		Options:    update.Options{UserAgent: userAgent()},
	}
	return &UpdateNotice{p: a.Start()}
}

// UpdateNotice is a running automatic check.
type UpdateNotice struct{ p *update.Pending }

// Finish prints the notice, if any, waiting at most update.NoticeWait.
func (n *UpdateNotice) Finish(stderr io.Writer) {
	if n != nil {
		n.p.Finish(stderr, update.NoticeWait)
	}
}
