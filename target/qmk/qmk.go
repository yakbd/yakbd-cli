// Package qmk is the qmk target behind the command line's target interface (package target): compile (QMK's
// keymap.json for one board), pin and validate's build check (kbl-spec targets/qmk.md). The build itself is
// target/qmk/build; the board and host table can be filled from the board's info.json and the host's layout file
// (target/qmk/board, target/remap; the command line's -board and -host).
package qmk

import (
	"flag"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/qmk/build"
	"github.com/yakbd/yakbd-cli/target/remap"
)

// Target is the qmk target.
type Target struct{}

// Name is "qmk".
func (Target) Name() string { return "qmk" }

// DefaultsKind is "qmkDefault".
func (Target) DefaultsKind() string { return "qmkDefault" }

// Command returns compile, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{fill: remap.Flags(fs, true)}
		c.out = fs.String("o", "", "output file (default keymap.json), or an existing directory to write that file into")
		return c
	case "pin":
		return pinCmd{remap.Flags(fs, true)}
	case "validate":
		return validateCmd{remap.Flags(fs, true)}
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
	path := target.OutFile(*c.out, "keymap.json")
	return &target.Result{Files: []target.File{{Path: path, Data: build.KeymapJSON(res), Line: path}}}
}

type pinCmd struct{ fill *remap.Fill }

func (c pinCmd) Check() error { return nil }

// Run writes every qmk default into the layout. The command line's policy is not applied: a pin records choices.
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

// Run builds the keymap.json without writing it: the build's report.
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
		return target.FileOutput("keymap.json", ".json")
	}
	return target.Output{}
}
