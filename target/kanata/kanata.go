// Package kanata is the kanata target behind the command line's target interface (package target): compile (one
// Kanata configuration file, .kbd), pin and validate's build check (kbl-spec targets/kanata.md). The build itself is
// target/kanata/build.
package kanata

import (
	"flag"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/kanata/build"
	mbuild "github.com/yakbd/yakbd-cli/target/macos/build"
	"github.com/yakbd/yakbd-cli/target/remap"
)

// Target is the kanata target.
type Target struct{}

// Name is "kanata".
func (Target) Name() string { return "kanata" }

// DefaultsKind is "kanataDefault".
func (Target) DefaultsKind() string { return "kanataDefault" }

// Command returns compile, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{fill: remap.Flags(fs, false)}
		c.out = fs.String("o", "", "output file (default <slug of metadata.id>.kbd), or an existing directory to write that file into")
		return c
	case "pin":
		return pinCmd{remap.Flags(fs, false)}
	case "validate":
		return validateCmd{remap.Flags(fs, false)}
	}
	return nil
}

type compileCmd struct {
	out  *string
	fill *remap.Fill
}

func (c *compileCmd) Check() error { return nil }

func (c *compileCmd) Run(j *target.Job) *target.Result {
	if !c.fill.Apply(j.Layout, j.Read, j.Report) {
		return nil
	}
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	path := target.OutFile(*c.out, mbuild.Slug(j.Layout.Metadata.ID)+".kbd")
	return &target.Result{Files: []target.File{{Path: path, Data: build.File(res), Line: path}}}
}

type pinCmd struct{ fill *remap.Fill }

func (c pinCmd) Check() error { return nil }

// Run writes every kanata default into the layout. The command line's policy is not applied: a pin records choices.
func (c pinCmd) Run(j *target.Job) *target.Result {
	if !c.fill.Apply(j.Layout, j.Read, j.Report) {
		return nil
	}
	pinned, pr := build.Pin(j.Layout, build.Options{})
	j.Report.Merge(pr)
	if pinned == nil {
		return nil
	}
	return &target.Result{Layout: pinned}
}

type validateCmd struct{ fill *remap.Fill }

func (c validateCmd) Check() error { return nil }

// Run builds the Kanata file without writing it: the build's report.
func (c validateCmd) Run(j *target.Job) *target.Result {
	if !c.fill.Apply(j.Layout, j.Read, j.Report) {
		return nil
	}
	_, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}

// Output: compile writes one file.
func (Target) Output(command string) target.Output {
	if command == "compile" {
		return target.FileOutput("<slug of metadata.id>.kbd", ".kbd")
	}
	return target.Output{}
}
