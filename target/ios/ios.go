// Package ios is the iOS on-screen keyboard target behind the command line's target interface: compile (one
// folder with a keyboard extension's sources for one layout: the YAKBD iOS keyboard, its Info.plist and the
// layout's touch runtime file, for a developer to put into their own app), pin and validate (kbl-spec
// targets/ios.md). The touch runtime file itself is compiled by target/touchrt; the Swift sources are
// runtime/ios, embedded in the tool.
package ios

import (
	"flag"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/yakbd/yakbd-cli/loss"
	iosruntime "github.com/yakbd/yakbd-cli/runtime/ios"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/macos/build"
	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// Target is the ios target.
type Target struct{}

// Name is "ios".
func (Target) Name() string { return "ios" }

// DefaultsKind is "iosDefault".
func (Target) DefaultsKind() string { return "iosDefault" }

// Layers is TouchOrDerived: the touch layers, or rule touchFromHardware.
func (Target) Layers() target.Layers { return target.TouchOrDerived }

// Command returns compile, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", "", "output folder (default <slug of metadata.id>-ios)")
		c.touch = fs.String("touch-file", "", "also write the touch runtime file to this file")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

type compileCmd struct {
	out, touch *string
}

func (c *compileCmd) Check() error { return nil }

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	dir := *c.out
	if dir == "" {
		dir = build.Slug(j.Layout.Metadata.ID) + "-ios"
	}
	j.Report.Append(loss.Entry{Severity: loss.Info, Code: "ios.runtime",
		Message: "the YAKBD iOS keyboard " + iosruntime.Version,
		Detail:  map[string]any{"version": iosruntime.Version, "touchRuntime": touchrt.Version}})
	out := &target.Result{}
	if *c.touch != "" {
		out.Files = append(out.Files, target.File{Path: *c.touch, Data: res.JSON, MkDir: true, Line: "touch runtime file\t" + *c.touch})
	}
	for _, f := range Files(res) {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(f.Path)), Data: f.Data, MkDir: true})
	}
	out.Lines = append(out.Lines, fmt.Sprintf("%s\tkeyboard extension sources (%s), language %s\tadd them to your app: %s",
		dir, res.Touch.File.Layout.Name, res.Pins.Language, filepath.Join(dir, "README.md")))
	return out
}

type pinCmd struct{}

func (pinCmd) Check() error { return nil }

// Run writes every ios default into the layout; the command line's policy is not applied.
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

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Output: compile writes the keyboard folder.
func (Target) Output(command string) target.Output {
	if command == "compile" {
		return target.Output{Kind: "folder", Default: "<slug of metadata.id>-ios"}
	}
	return target.Output{}
}
