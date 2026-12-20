// Package keyd is the keyd target behind the command line's target interface (package target): compile (one keyd
// configuration file, <name>.conf, and the compose lines its characters need, <name>.compose), installer (the
// release archive with an install script and a README), pin and validate's build check (kbl-spec targets/keyd.md).
// The build itself is target/keyd/build.
package keyd

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/keyd/build"
)

// Target is the keyd target.
type Target struct{}

// Name is "keyd".
func (Target) Name() string { return "keyd" }

// DefaultsKind is "keydDefault".
func (Target) DefaultsKind() string { return "keydDefault" }

// Command returns compile, installer, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", ".", "output directory: <name>.conf and, for characters U+0080 and above, <name>.compose are written into it")
		return c
	case "installer":
		c := &installerCmd{}
		c.out = fs.String("o", "", "output file (default <name>.tar.gz), or an existing directory to write that file into")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

// Files are the files of a build by name: <name>.conf, and <name>.compose when the .conf sends characters U+0080
// and above.
func Files(res *build.Result) []File {
	n := LayoutName(res)
	fs := []File{{Path: n + ".conf", Data: res.Conf}}
	if len(res.Compose) > 0 {
		fs = append(fs, File{Path: n + ".compose", Data: res.Compose})
	}
	return fs
}

// LayoutName is the layout's name, the names of its files and the archive's folder.
func LayoutName(res *build.Result) string { return res.Name }

type compileCmd struct{ out *string }

func (c *compileCmd) Check() error { return nil }

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	out := &target.Result{}
	for _, f := range Files(res) {
		p := filepath.Join(*c.out, f.Path)
		kind := "keyd"
		if filepath.Ext(f.Path) == ".compose" {
			kind = "compose"
		}
		out.Files = append(out.Files, target.File{Path: p, Data: f.Data, MkDir: true, Line: kind + "\t" + p})
	}
	return out
}

type installerCmd struct{ out *string }

func (c *installerCmd) Check() error { return nil }

func (c *installerCmd) Run(j *target.Job) *target.Result {
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	data, err := Archive(res, j.Layout.Metadata.Name)
	if err != nil {
		return &target.Result{Fail: err.Error()}
	}
	n := LayoutName(res)
	p := target.OutFile(*c.out, n+".tar.gz")
	what := n + ".conf"
	if len(res.Compose) > 0 {
		what += ", " + n + ".compose"
	}
	return &target.Result{Files: []target.File{{Path: p, Data: data,
		Line: fmt.Sprintf("%s\t%d bytes\t%s/: %s, install.sh (--uninstall), README", p, len(data), n, what)}}}
}

type pinCmd struct{}

func (pinCmd) Check() error { return nil }

// Run writes every keyd default into the layout. The command line's policy is not applied: a pin records choices,
// it does not judge them.
func (pinCmd) Run(j *target.Job) *target.Result {
	pinned, pr := build.Pin(j.Layout, build.Options{})
	j.Report.Merge(pr)
	if pinned == nil {
		return nil
	}
	return &target.Result{Layout: pinned}
}

type validateCmd struct{}

func (validateCmd) Check() error { return nil }

// Run builds the layout for keyd without writing anything: the build's report.
func (validateCmd) Run(j *target.Job) *target.Result {
	_, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}

// Output: compile writes into a folder, installer a .tar.gz.
func (Target) Output(command string) target.Output {
	switch command {
	case "compile":
		return target.Dir
	case "installer":
		return target.FileOutput("<name>.tar.gz", ".tar.gz")
	}
	return target.Output{}
}
