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
		c.route = fs.String("route", "", "the keyboard source: ldml (a CLDR keyboard file; desktop Keyman) or kmn (a Keyman keyboard source with its touch layout; every Keyman platform); default targets.keyman.route, else kmn with touch sets")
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
	if *c.route != "" && *c.route != "ldml" && *c.route != "kmn" {
		return fmt.Errorf("-route %s: unknown (ldml or kmn)", *c.route)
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
	rr := &loss.Report{}
	route := Route(j.Layout, *c.route, rr)
	policy.Resolve(rr, j.Layout, "keyman", j.Policy)
	j.Report.Merge(rr)
	if route == "kmn" {
		return c.runKMN(j)
	}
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
	rr := &loss.Report{}
	route := Route(j.Layout, "", rr)
	policy.Resolve(rr, j.Layout, "keyman", j.Policy)
	j.Report.Merge(rr)
	if route == "kmn" {
		_, br := BuildKMN(j.Layout, Options{Policy: j.Policy})
		j.Report.Merge(br)
		return nil
	}
	_, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}

// runKMN is compile on route kmn (targets/keyman.md §9).
func (c *compileCmd) runKMN(j *target.Job) *target.Result {
	res, br := BuildKMN(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	dir := filepath.Join(*c.out, res.Pins.KeyboardID)
	out := &target.Result{}
	add := func(p string, data []byte) {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(p)), Data: data, MkDir: true})
	}
	srcs := res.Sources()
	var sp []string
	for p := range srcs {
		sp = append(sp, p)
	}
	sort.Strings(sp)
	for _, p := range sp {
		add(p, srcs[p])
	}
	k, why := c.find()
	if k == nil {
		out.Lines = append(out.Lines, fmt.Sprintf("keyman\t%s\tsources only (%s); build the package in that folder with:", dir, why))
		for _, cmd := range Commands(res.Steps()) {
			out.Lines = append(out.Lines, "\t"+cmd)
		}
		return out
	}
	cr := &loss.Report{}
	built := Run(k, res.Pins.KMCVersion, srcs, res.Steps(), cr)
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
	where := "desktop Keyman (Windows, macOS, Linux)"
	if res.Touch != nil {
		where += ", Keyman for Android, iOS and the web"
	}
	out.Lines = append(out.Lines, fmt.Sprintf("keyman\t%s\tkeyboard %s\tpackage %q\t%s; install the .kmp with Keyman",
		filepath.Join(dir, filepath.FromSlash(res.KMPPath())), res.Pins.KeyboardID, res.Pins.Name, where))
	return out
}
