// Package androidime is the Android on-screen keyboard target behind the command line's target interface:
// compile (one input-method APK for one layout: a prebuilt YAKBD runtime APK with the layout's touch runtime file,
// renamed and signed with the builder's key), pin and validate (kbl-spec targets/androidime.md). The touch runtime
// file itself is compiled by target/touchrt.
package androidime

import (
	"flag"
	"fmt"
	"os"

	"github.com/yakbd/yakbd-cli/apk"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/target"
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
		c.runtime = target.RuntimeFlag(fs, "a YAKBD Android input-method runtime APK")
		c.key = apk.KeyFlag(fs)
		c.out = fs.String("o", "", "output APK (default <packageName>.apk)")
		c.touch = fs.String("touch-file", "", "also write the touch runtime file (the APK's layout asset) to this file")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

type compileCmd struct {
	runtime, key, out, touch *string
}

func (c *compileCmd) Check() error { return target.CheckRuntime(*c.runtime, false) }

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	rt, err := os.ReadFile(*c.runtime)
	if err != nil {
		return &target.Result{Fail: err.Error()}
	}
	s, err := apk.SignerFor(*c.key)
	if err != nil {
		return &target.Result{Fail: "-key: " + err.Error()}
	}
	data, m, err := Package(rt, res, s)
	if err != nil {
		return &target.Result{Fail: "-runtime " + *c.runtime + ": " + err.Error()}
	}
	p := *c.out
	if p == "" {
		p = res.Pins.PackageName + ".apk"
	}
	j.Report.Append(loss.Entry{Severity: loss.Info, Code: "androidime.runtime", Where: loss.Where{Path: *c.runtime},
		Message: "built on the runtime " + m.Version, Detail: map[string]any{"version": m.Version, "touchRuntime": 1}})
	apk.ReportSigned(j.Report, p, res.Pins.PackageName, s)
	out := &target.Result{}
	if *c.touch != "" {
		out.Files = append(out.Files, target.File{Path: *c.touch, Data: res.JSON, MkDir: true, Line: "touch runtime file\t" + *c.touch})
	}
	out.Files = append(out.Files, target.File{Path: p, Data: data, MkDir: true,
		Line: fmt.Sprintf("%s\tpackage %s\tinput method %s/org.yakbd.runtime.YakbdIme\tcertificate SHA-256 %s", p,
			res.Pins.PackageName, res.Pins.PackageName, s.Fingerprint())})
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

// Output: compile writes one APK, built on a runtime APK.
func (Target) Output(command string) target.Output {
	if command == "compile" {
		o := target.FileOutput("<packageName>.apk", ".apk")
		o.Runtime = "file"
		return o
	}
	return target.Output{}
}
