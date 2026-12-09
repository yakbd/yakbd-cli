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

// Target is the Keyman target: compile, installer, pin and validate.
type Target struct{}

// Name is "keyman".
func (Target) Name() string { return "keyman" }

// DefaultsKind is "keymanDefault".
func (Target) DefaultsKind() string { return "keymanDefault" }

const routeHelp = "the keyboard source: ldml (a CLDR keyboard file; desktop Keyman) or kmn (a Keyman keyboard source with its touch layout; every Keyman platform); default targets.keyman.route, else kmn with touch sets"

// Command returns compile, installer, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", ".", "output directory: the package folder is written as <dir>/<keyboardId>/")
		c.kmc = fs.String("kmc", "", `Keyman's compiler kmc (default: kmc on PATH; "off": write the sources only)`)
		c.route = fs.String("route", "", routeHelp)
		return c
	case "installer":
		c := &installerCmd{}
		c.out = fs.String("o", "", "output file (default <packageId>.kmp), or an existing directory to write that file into")
		c.kmc = fs.String("kmc", "", "Keyman's compiler kmc (default: kmc on PATH); the package needs it")
		c.route = fs.String("route", "", routeHelp)
		return c
	case "pin":
		return pinCmd{}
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

func checkRoute(route string) error {
	if route != "" && route != "ldml" && route != "kmn" {
		return fmt.Errorf("-route %s: unknown (ldml or kmn)", route)
	}
	return nil
}

func (c *compileCmd) Check() error { return checkRoute(*c.route) }

// find returns the kmc to run, or nil with the reason why none runs.
func find(runner KMC, kmc string) (KMC, string) {
	if runner != nil {
		return runner, ""
	}
	switch kmc {
	case "off":
		return nil, "-kmc off"
	case "":
		p, err := exec.LookPath("kmc")
		if err != nil {
			return nil, "kmc is not on PATH"
		}
		return Exec{Path: p}, ""
	}
	return Exec{Path: kmc}, ""
}

// source is a package's sources on one route, by path inside the package folder <keyboardId>/.
type source struct {
	pins  Pins
	files map[string][]byte
	steps []Step
	kmp   string // the package's path
	where string // the Keyman platforms it runs on
}

// sources builds the sources of the route the command line, the file or the rule picks; nil when the report has
// errors.
func sources(j *target.Job, flagRoute string) *source {
	rr := &loss.Report{}
	route := Route(j.Layout, flagRoute, rr)
	noHW := NoHardware(j.Layout, route, rr)
	policy.Resolve(rr, j.Layout, "keyman", j.Policy)
	j.Report.Merge(rr)
	if rr.HasErrors() {
		return nil
	}
	if noHW {
		route = "kmn"
	}
	if route == "kmn" {
		res, br := BuildKMN(j.Layout, Options{Policy: j.Policy})
		j.Report.Merge(br)
		if res == nil {
			return nil
		}
		s := &source{pins: res.Pins, files: res.Sources(), steps: res.Steps(), kmp: res.KMPPath(), where: "desktop Keyman (Windows, macOS, Linux)"}
		if res.Touch != nil {
			s.where += ", Keyman for Android, iOS and the web"
		}
		return s
	}
	res, br := Build(j.Layout, Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	return &source{pins: res.Pins, files: map[string][]byte{res.XMLPath(): res.XML, res.KPSPath(): res.KPS},
		steps: res.Steps(), kmp: res.KMPPath(), where: "desktop Keyman (Windows, macOS, Linux)"}
}

// build runs kmc on s; nil when the report has errors.
func (s *source) build(j *target.Job, k KMC) *Built {
	cr := &loss.Report{}
	built := Run(k, s.pins.KMCVersion, s.files, s.steps, cr)
	policy.Resolve(cr, j.Layout, "keyman", j.Policy)
	j.Report.Merge(cr)
	if built == nil || cr.HasErrors() {
		return nil
	}
	return built
}

func sorted(m map[string][]byte) []string {
	var p []string
	for k := range m {
		p = append(p, k)
	}
	sort.Strings(p)
	return p
}

func (c *compileCmd) Run(j *target.Job) *target.Result {
	s := sources(j, *c.route)
	if s == nil {
		return nil
	}
	dir := filepath.Join(*c.out, s.pins.KeyboardID)
	out := &target.Result{}
	add := func(p string, data []byte) {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(p)), Data: data, MkDir: true})
	}
	for _, p := range sorted(s.files) {
		add(p, s.files[p])
	}
	k, why := find(c.runner, *c.kmc)
	if k == nil {
		out.Lines = append(out.Lines, fmt.Sprintf("keyman\t%s\tsources only (%s); build the package in that folder with:", dir, why))
		for _, cmd := range Commands(s.steps) {
			out.Lines = append(out.Lines, "\t"+cmd)
		}
		return out
	}
	built := s.build(j, k)
	if built == nil {
		return nil
	}
	for _, p := range sorted(built.Files) {
		add(p, built.Files[p])
	}
	for _, m := range built.Messages {
		out.Lines = append(out.Lines, "kmc\t"+m)
	}
	out.Lines = append(out.Lines, fmt.Sprintf("keyman\t%s\tkeyboard %s\tpackage %q\t%s; install the .kmp with Keyman",
		filepath.Join(dir, filepath.FromSlash(s.kmp)), s.pins.KeyboardID, s.pins.Name, s.where))
	return out
}

type installerCmd struct {
	out, kmc, route *string
	// runner replaces kmc in tests.
	runner KMC
}

func (c *installerCmd) Check() error {
	if *c.kmc == "off" {
		return fmt.Errorf(`-kmc off: the package needs kmc (compile -target keyman -kmc off writes the sources only)`)
	}
	return checkRoute(*c.route)
}

// Run builds the package with kmc and writes the .kmp alone. Without kmc nothing is written: the command fails and
// says how to get the package (docs/keyman.md).
func (c *installerCmd) Run(j *target.Job) *target.Result {
	s := sources(j, *c.route)
	if s == nil {
		return nil
	}
	k, why := find(c.runner, *c.kmc)
	if k == nil {
		return &target.Result{Fail: why + ": install Keyman's compiler (npm install -g @keymanapp/kmc@" + DefaultKMCVersion +
			") or name it with -kmc; compile -target keyman -kmc off writes the sources and the kmc commands"}
	}
	built := s.build(j, k)
	if built == nil {
		return nil
	}
	p := target.OutFile(*c.out, s.pins.PackageID+".kmp")
	out := &target.Result{Files: []target.File{{Path: p, Data: built.Files[s.kmp],
		Line: fmt.Sprintf("%s\tkeyboard %s\tpackage %q\t%s; install it with Keyman", p, s.pins.KeyboardID, s.pins.Name, s.where)}}}
	for _, m := range built.Messages {
		out.Lines = append(out.Lines, "kmc\t"+m)
	}
	return out
}

type pinCmd struct{}

func (pinCmd) Check() error { return nil }

// Run writes every Keyman default into the layout; the command line's policy is not applied.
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

// Run builds the sources without writing them or running kmc: the build's report.
func (validateCmd) Run(j *target.Job) *target.Result {
	sources(j, "")
	return nil
}

// Output: compile writes the package folder into a folder, installer the .kmp.
func (Target) Output(command string) target.Output {
	switch command {
	case "compile":
		return target.Dir
	case "installer":
		return target.FileOutput("<packageId>.kmp", ".kmp")
	}
	return target.Output{}
}
