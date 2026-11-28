// Package ios is the iOS on-screen keyboard target behind the command line's target interface: compile (one
// folder with an Xcode project for one app with one keyboard extension for one layout: the YAKBD iOS runtime's
// sources with the layout's touch runtime file), pin and validate (kbl-spec targets/ios.md). The touch runtime
// file itself is compiled by target/touchrt; a Mac with Xcode builds the project, signed by the builder's team.
package ios

import (
	"flag"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/macos/build"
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
		c.runtime = target.RuntimeFlag(fs, "a YAKBD iOS runtime source folder")
		c.out = fs.String("o", "", "output folder (default <slug of metadata.id>-ios)")
		c.team = fs.String("team", "", "your Apple team id, written into the project's signing settings")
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
	runtime, out, team, touch *string
}

var teamRE = regexp.MustCompile(`^[A-Z0-9]{10}$`)

func (c *compileCmd) Check() error {
	if *c.team != "" && !teamRE.MatchString(*c.team) {
		return fmt.Errorf("-team %q: an Apple team id is 10 capital letters and digits", *c.team)
	}
	return target.CheckRuntime(*c.runtime, true)
}

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	files, m, err := Project(*c.runtime, res, ProjectOptions{Team: *c.team})
	if err != nil {
		return &target.Result{Fail: "-runtime " + *c.runtime + ": " + err.Error()}
	}
	dir := *c.out
	if dir == "" {
		dir = build.Slug(j.Layout.Metadata.ID) + "-ios"
	}
	j.Report.Append(loss.Entry{Severity: loss.Info, Code: "ios.runtime", Where: loss.Where{Path: *c.runtime},
		Message: "built on the runtime " + m.Version, Detail: map[string]any{"version": m.Version, "touchRuntime": 1}})
	out := &target.Result{}
	if *c.touch != "" {
		out.Files = append(out.Files, target.File{Path: *c.touch, Data: res.JSON, MkDir: true, Line: "touch runtime file\t" + *c.touch})
	}
	for _, f := range files {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(f.Path)), Data: f.Data, MkDir: true})
	}
	p := res.Pins
	out.Lines = append(out.Lines, fmt.Sprintf("%s\tXcode project %s.xcodeproj, scheme %s\tapp %s\tkeyboard %s", dir,
		ProjectName, AppTarget, p.BundleID, p.ExtensionBundleID))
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

// Output: compile writes the project folder, from a runtime source folder.
func (Target) Output(command string) target.Output {
	if command == "compile" {
		return target.Output{Kind: "folder", Default: "<slug of metadata.id>-ios", Runtime: "folder"}
	}
	return target.Output{}
}
