// Package androidime is the Android on-screen keyboard target behind the command line's target interface:
// compile (one folder with the keyboard for one layout: the Kotlin sources of the YAKBD input method service, its
// input-method declaration and the layout's touch runtime file, for a developer to build into their own app), pin
// and validate (kbl-spec targets/androidime.md). The touch runtime file itself is compiled by target/touchrt.
package androidime

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/macos/build"
)

// Target is the androidime target.
type Target struct{}

// Name is "androidime".
func (Target) Name() string { return "androidime" }

// DefaultsKind is "androidimeDefault".
func (Target) DefaultsKind() string { return "androidimeDefault" }

// Layers is TouchOrDerived: the touch layers, or rule touchFromHardware.
func (Target) Layers() target.Layers { return target.TouchOrDerived }

// Command returns compile, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", "", "output folder (default <slug of metadata.id>-androidime)")
		c.pkg = fs.String("package", "", "the Kotlin package of the keyboard's sources (default targets.androidime.packageName, else org.yakbd.keyboard.<id>.ime)")
		c.touch = fs.String("touch-file", "", "also write the touch runtime file (the keyboard's asset) to this file")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

type compileCmd struct {
	out, pkg, touch *string
}

func (c *compileCmd) Check() error {
	if *c.pkg != "" {
		if err := CheckPackage(*c.pkg); err != nil {
			return fmt.Errorf("-package: %v", err)
		}
	}
	return nil
}

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := Build(j.Layout, Options{Policy: j.Policy, Package: *c.pkg})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	files, err := Keyboard(res)
	if err != nil {
		return &target.Result{Fail: err.Error()}
	}
	dir := *c.out
	if dir == "" {
		dir = build.Slug(j.Layout.Metadata.ID) + "-androidime"
	}
	out := &target.Result{}
	if *c.touch != "" {
		out.Files = append(out.Files, target.File{Path: *c.touch, Data: res.JSON, MkDir: true, Line: "touch runtime file\t" + *c.touch})
	}
	for _, f := range files {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(f.Path)), Data: f.Data, MkDir: true})
	}
	out.Lines = append(out.Lines, fmt.Sprintf("%s\tinput method service %s\tsubtype %s", dir, NamesOf(res.Pins.PackageName).Service, res.Pins.Language))
	return out
}

type pinCmd struct{}

func (pinCmd) Check() error { return nil }

// Run writes every androidime default into the layout; the command line's policy is not applied.
func (pinCmd) Run(j *target.Job) *target.Result {
	pinned, pr := Pin(j.Layout, Options{})
	j.Report.Merge(pr)
	if pinned == nil {
		return nil
	}
	return &target.Result{Layout: pinned}
}

type validateCmd struct{}

func (validateCmd) Check() error { return nil }

// Run builds the touch runtime file without writing anything: the build's report.
func (validateCmd) Run(j *target.Job) *target.Result {
	_, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}

// Output: compile writes the keyboard folder.
func (Target) Output(command string) target.Output {
	if command == "compile" {
		return target.Output{Kind: "folder", Default: "<slug of metadata.id>-androidime"}
	}
	return target.Output{}
}
