package keyman

import (
	"flag"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target"
)

// Target is the Keyman target: compile and validate.
type Target struct{}

// Name is "keyman".
func (Target) Name() string { return "keyman" }

// DefaultsKind is "keymanDefault".
func (Target) DefaultsKind() string { return "keymanDefault" }

// Command returns compile and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", ".", "output directory: the package folder is written as <dir>/<keyboardId>/")
		c.kmc = fs.String("kmc", "", `Keyman's compiler kmc (default: kmc on PATH; "off": write the sources only)`)
		c.route = fs.String("route", "ldml", "the keyboard source: ldml (a CLDR keyboard file; desktop Keyman)")
		return c
	case "validate":
		return validateCmd{}
	}
	return nil
}

type compileCmd struct {
	out, kmc, route *string
	// runner replaces kmc in tests.
	runner KMC
}

func (c *compileCmd) Check() error {
	if *c.route != "ldml" {
		return fmt.Errorf("-route %s: unknown (ldml)", *c.route)
	}
	return nil
}

// find returns the kmc to run, or nil with the reason why none runs.
func (c *compileCmd) find() (KMC, string) {
	if c.runner != nil {
		return c.runner, ""
	}
	switch *c.kmc {
	case "off":
		return nil, "-kmc off"
	case "":
		p, err := exec.LookPath("kmc")
		if err != nil {
			return nil, "kmc is not on PATH"
		}
		return Exec{Path: p}, ""
	}
	return Exec{Path: *c.kmc}, ""
}

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	dir := filepath.Join(*c.out, res.Folder())
	out := &target.Result{}
	add := func(p string, data []byte) {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(p)), Data: data, MkDir: true})
	}
	add(res.XMLPath(), res.XML)
	add(res.KPSPath(), res.KPS)
	k, why := c.find()
	if k == nil {
		out.Lines = append(out.Lines, fmt.Sprintf("keyman\t%s\tsources only (%s); build the package in that folder with:", dir, why))
		for _, cmd := range Commands(res.Steps()) {
			out.Lines = append(out.Lines, "\t"+cmd)
		}
		return out
	}
	cr := &loss.Report{}
	built := Compile(res, k, cr)
	policy.Resolve(cr, j.Layout, "keyman", j.Policy)
	j.Report.Merge(cr)
	if built == nil || cr.HasErrors() {
		return nil
	}
	var paths []string
	for p := range built.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		add(p, built.Files[p])
	}
	for _, m := range built.Messages {
		out.Lines = append(out.Lines, "kmc\t"+m)
	}
	out.Lines = append(out.Lines, fmt.Sprintf("keyman\t%s\tkeyboard %s\tpackage %q\tdesktop Keyman (Windows, macOS, Linux); install the .kmp with Keyman",
		filepath.Join(dir, filepath.FromSlash(res.KMPPath())), res.Pins.KeyboardID, res.Pins.Name))
	return out
}

type validateCmd struct{}

func (validateCmd) Check() error { return nil }

// Run builds the sources without writing them or running kmc: the build's report.
func (validateCmd) Run(j *target.Job) *target.Result {
	_, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}
