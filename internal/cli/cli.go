// Package cli implements the yakbd command line: one function per subcommand, each taking its arguments and
// output streams, so that tests can run them without a process.
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/convert/dllkbl"
	"github.com/yakbd/yakbd-cli/format/cldr"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/registry"
	"github.com/yakbd/yakbd-cli/target/remap"
	"github.com/yakbd/yakbd-cli/target/windows/wintarget"
)

// Version of the tool: the numbers (what DLL and installer version resources carry, which hold four numbers) and the
// pre-release suffix of a semantic version; VersionString joins them ("0.9.0", or "0.9.1-dev" between releases).
var Version = [4]uint16{0, 13, 0, 0}

// PreRelease is the semantic-version pre-release suffix after "-", or empty for a final release.
const PreRelease = ""

// VersionString is the tool's semantic version, major.minor.patch[-pre-release].
func VersionString() string {
	s := fmt.Sprintf("%d.%d.%d", Version[0], Version[1], Version[2])
	if PreRelease != "" {
		s += "-" + PreRelease
	}
	return s
}

// Release is the release version a release build writes here with -X (docs/release.md), for example
// "0.1.0-preview.3"; empty in every other build. `yakbd version` prints it when set.
var Release string

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1 // the input has errors, or the operation failed
	ExitUsage = 2
)

// usage is the top-level help. Its targets come from target/registry and its formats from the formats table, so
// a new target or format shows up here without an edit.
func usage() string {
	var targets, installers []string
	for _, n := range registry.Names() {
		t, _ := registry.Lookup(n)
		targets = append(targets, n)
		if t.Command("installer", flag.NewFlagSet("", flag.ContinueOnError)) != nil {
			installers = append(installers, n)
		}
	}
	return `usage: yakbd <command> [arguments]

commands:
  compile   build the installable files of a layout (` + extList(false) + `) for a target
  installer write one installer with every build of a layout (targets: ` + strings.Join(installers, ", ") + `)
  convert   convert a layout from one format to another
            reads:  ` + formatList(false) + `
            writes: ` + formatList(true) + `
  validate  check a layout file and, with -target, that it can be built for that target
  pin       write every default of a target into a .kbl.json file
  icon      make or check the taskbar icon of a Windows layout (.png or .ico) and put it into a .kbl.json file
  targets   list the targets, their commands and outputs, and the formats (-json: as JSON;
            -layout <file>: the outputs a layout file adds)
  version   print the version; -check asks whether a newer release exists

-target names the platform of compile, installer, pin and validate: ` + strings.Join(targets, ", ") + `;
the layout file must add it (targets.<target>). Without -target they use the file's only added build target.
Run "yakbd <command> -h" for the arguments of a command.
`
}

// formatList lists the formats convert can read (or write) with their suffixes: "kbl (.kbl.json), ..., xkb (-from)".
func formatList(write bool) string {
	var s []string
	for _, f := range formats {
		if (write && f.write == nil) || (!write && f.read == nil && f.readMany == nil) {
			continue
		}
		switch {
		case f.ext != "":
			s = append(s, f.name+" ("+f.ext+")")
		case write:
			s = append(s, f.name+" (-to)")
		default:
			s = append(s, f.name+" (-from)")
		}
	}
	return strings.Join(s, ", ")
}

// Run runs the command line args (without the program name) and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage())
		return ExitUsage
	}
	switch args[0] {
	case "compile", "installer", "pin", "validate":
		return targetCmd(args[0], args[1:], stdout, stderr)
	case "convert":
		return convert(args[1:], stdout, stderr)
	case "icon":
		return iconCmd(args[1:], stdout, stderr)
	case "targets":
		return targetsCmd(args[1:], stdout, stderr)
	case "version":
		return versionCmd(args[1:], stdout, stderr)
	case "-version", "--version":
		fmt.Fprintf(stdout, "yakbd %s\n", current())
		return ExitOK
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage())
		return ExitOK
	}
	fmt.Fprintf(stderr, "yakbd: unknown command %q\n\n%s", args[0], usage())
	return ExitUsage
}

// reportFlags are the flags every command shares.
type reportFlags struct {
	jsonPath       string
	strictDefaults bool
	quiet          bool
	command        string // the command, for the report file
	input          string // the input file, once known
	defaultsKind   string // the prefix -strict-defaults makes an error ("windowsDefault")
	layout         string // the layout of a bundle input the report is for (input.layout)
	accept         string // convert's -accept: kinds to accept for this run
}

func (rf *reportFlags) register(fs *flag.FlagSet, defaultsKind string) {
	rf.command = fs.Name()
	rf.defaultsKind = defaultsKind
	fs.StringVar(&rf.jsonPath, "report", "", "also write the report as JSON to this file")
	fs.BoolVar(&rf.strictDefaults, "strict-defaults", false, fmt.Sprintf(`treat every choice taken from a default rule as an error ("%s.*": "error")`, defaultsKind))
	fs.BoolVar(&rf.quiet, "q", false, "print only errors and warnings")
}

// extra is the policy of -strict-defaults and convert's -accept, nil without them.
func (rf *reportFlags) extra() *model.OnLoss {
	if !rf.strictDefaults && rf.accept == "" {
		return nil
	}
	p := &model.OnLoss{Kinds: map[string]string{}}
	if rf.strictDefaults {
		p.Kinds[rf.defaultsKind+".*"] = "error"
	}
	if rf.accept != "" {
		for _, k := range strings.Split(rf.accept, ",") {
			p.Kinds[strings.TrimSpace(k)] = "accept"
		}
	}
	return p
}

// extraWith adds the kinds of -accept to the command line's policy.
func (rf *reportFlags) extraWith(accept string) *model.OnLoss {
	if accept == "" {
		return rf.extra()
	}
	p := &model.OnLoss{Kinds: map[string]string{}}
	if base := rf.extra(); base != nil {
		for k, v := range base.Kinds {
			p.Kinds[k] = v
		}
	}
	for _, k := range strings.Split(accept, ",") {
		p.Kinds[strings.TrimSpace(k)] = "accept"
	}
	return p
}

// finish prints the report and writes its JSON form. It returns true when the report has no errors.
func (rf *reportFlags) finish(r *loss.Report, stderr io.Writer) bool {
	if rf.quiet {
		for _, e := range r.Entries {
			if e.Severity >= loss.Warning {
				fmt.Fprintln(stderr, e.String())
			}
		}
	} else {
		fmt.Fprint(stderr, r.Summary())
	}
	if rf.jsonPath != "" {
		rep := reportOf(r, rf.command, rf.input)
		if rep.Input != nil {
			rep.Input.Layout = rf.layout
		}
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(rf.jsonPath, append(b, '\n'), 0o644); err != nil {
			fmt.Fprintf(stderr, "yakbd: %v\n", err)
			return false
		}
	}
	return !r.HasErrors()
}

func newFlags(name, args string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: yakbd %s [flags] %s\n", name, args)
		fs.PrintDefaults()
	}
	return fs
}

// readLayout reads a layout in any input format into the model. testsPath, if not empty, names a CLDR keyboard
// test file whose tests are added.
func readLayout(path, testsPath string) (*model.Layout, *loss.Report) {
	if isBundle(path) {
		if testsPath != "" {
			r := &loss.Report{}
			r.Errorf("io.tests", loss.Where{File: testsPath}, "-tests is for a CLDR input")
			return nil, r
		}
		return readBundleLayout(path)
	}
	r := &loss.Report{}
	b, err := os.ReadFile(path)
	if err != nil {
		r.Errorf("io.read", loss.Where{File: path}, "%v", err)
		return nil, r
	}
	f := formatByPath(path)
	if forcedFormat.path == path && forcedFormat.name != "" {
		f = formatByName(forcedFormat.name)
	}
	if f != nil && f.read == nil && f.readMany != nil {
		if testsPath != "" {
			r.Errorf("io.tests", loss.Where{File: testsPath}, "-tests is for a CLDR input")
			return nil, r
		}
		return readOneOfMany(f, path)
	}
	if f == nil || f.read == nil {
		if f != nil {
			r.Errorf("io.format", loss.Where{File: path}, "%s is written only, not read (want %s)", f.name, extList(false))
			return nil, r
		}
		r.Errorf("io.format", loss.Where{File: path}, "unknown format (want %s; an XKB symbols file has no suffix: convert -from xkb)", extList(false))
		return nil, r
	}
	inputDir = filepath.Dir(path)
	l, fr := f.read(b, filepath.Base(path))
	r.Merge(fr)
	f.imported(l)
	if l == nil {
		return nil, r
	}
	if testsPath != "" {
		tb, err := os.ReadFile(testsPath)
		if err != nil {
			r.Errorf("io.read", loss.Where{File: testsPath}, "%v", err)
			return nil, r
		}
		tests, tr := cldr.ReadTests(tb, filepath.Base(testsPath))
		r.Merge(tr)
		l.Tests = append(l.Tests, tests...)
	}
	return l, r
}

func convert(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("convert", "input output", stderr)
	var rf reportFlags
	rf.register(fs, "windowsDefault") // a .klc output runs the Windows build
	fs.StringVar(&rf.accept, "accept", "", "comma-separated loss kinds (or prefix.*) to accept for this run, on top of the file's onLoss (for example klc.importPinsDropped)")
	forMSKLC := fs.Bool("msklc", false, "write a .klc file for MSKLC's editor: report what it would change")
	tests := fs.String("tests", "", "a CLDR keyboard test file to add to a CLDR input")
	outFlag := fs.String("o", "", "the output file (instead of the second argument)")
	langID := fs.String("langid", "", "LANGID (4 hex digits) to pin as targets.windows.registration.langId when the input has none (a DLL never has one; on Windows the import takes it from the registry when the DLL is installed there under one language); \"auto\": when the registry names the DLL under several languages, take the lowest KLID whose Layout Text is a plain layout name (no \" - \", as in \"Chinese (Traditional) - US Keyboard\")")
	keepType := fs.Bool("keep-keyboard-type", false, "keep dwType and dwSubType of an imported DLL (not kept by default: coverage/windows.md §11 item 11)")
	noRegistry := fs.Bool("no-registry", false, "dll on Windows: do not take langId and layoutText from the Keyboard Layouts registry key of this machine: the result depends on the DLL alone")
	from := fs.String("from", "", "the input's format by name, for a file without a suffix: "+formatNames())
	to := fs.String("to", "", "the output's format by name, for a file without a suffix")
	variant := fs.String("variant", "", "xkb: the xkb_symbols section to read (default: the file's default section)")
	compose := fs.String("compose", "", "xkb: the Compose file of the layout's dead keys (read with an XKB input; written with an XKB output, default <output>.XCompose)")
	include := fs.String("include", "", "xkb: folders of the symbols files an include names; kps: folders of the keyboards' .kmn sources; separated by ':' (default: the input's folder)")
	layoutFlag := fs.String("layout", "", "kbdgen: the layout of a bundle input to convert (its file layouts/<tag>.yaml); kps: the keyboard ID of a package input; without it an input of several layouts is written into the output folder")
	remapFill = remap.Flags(fs, true)
	defer func() { remapFill = nil }()
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return ExitUsage
	}
	auto := strings.EqualFold(*langID, "auto")
	if auto {
		*langID = ""
	}
	importOptions = dllkbl.Options{LangID: *langID, KeepKeyboardType: *keepType, AutoLangID: auto}
	if !*noRegistry {
		importOptions.Registry = dllkbl.SystemRegistry()
	}
	defer func() { importOptions = dllkbl.Options{} }()
	want, missing, hint := 2, "the input and the output file", "convert takes an input and an output file"
	switch {
	case *outFlag != "":
		want, missing, hint = 1, "the input file", "-o already names the output"
	case len(pos) == 1:
		missing = "the output file (a second argument, or -o)"
	}
	if !argsFit(fs, "convert", pos, want, want, missing, hint, stderr) {
		return ExitUsage
	}
	if *outFlag != "" {
		pos = append(pos, *outFlag)
	}
	in, outPath := pos[0], pos[1]
	rf.input = in
	for _, n := range []string{*from, *to} {
		if n != "" && formatByName(n) == nil {
			fmt.Fprintf(stderr, "yakbd convert: unknown format %q (known: %s)\n", n, formatNames())
			return ExitUsage
		}
	}
	if mf := formatByPath(in); *from != "" || mf != nil {
		if *from != "" {
			mf = formatByName(*from)
		}
		if mf != nil && mf.readMany != nil {
			o := manyOptions{}
			if *include != "" {
				o.dirs = filepath.SplitList(*include)
			}
			return convertMany(mf, in, outPath, *to, *layoutFlag, o, &rf, stdout, stderr)
		}
	}
	forcedFormat.path, forcedFormat.name = in, *from
	bundleLayout = *layoutFlag
	defer func() { bundleLayout = "" }()
	if isBundle(in) {
		// the report names the layout (input.layout) of a bundle converted to one file
		rf.layout = *layoutFlag
		if rf.layout == "" {
			rf.layout = oneLayoutBundle(in)
		}
	}
	if isBundle(in) && rf.layout == "" {
		var f *fileFormat
		if *to != "" {
			f = formatByName(*to)
		}
		return convertBundle(in, outPath, f, &rf, writeOptions{extra: rf.extra(), msklc: *forMSKLC}, stdout, stderr)
	}
	xkbIO = xkbOptions{variant: *variant, compose: *compose, dir: filepath.Dir(in)}
	if *include != "" {
		xkbIO.includes = filepath.SplitList(*include)
	}
	defer func() { forcedFormat.path, forcedFormat.name, xkbIO = "", "", xkbOptions{} }()
	f := formatByPath(outPath)
	if *to != "" {
		f = formatByName(*to)
	}
	l, r := readLayout(in, *tests)
	policy.Resolve(r, l, f.policyTarget(), rf.extra()) // the reader's kinds, under the file's policy and -accept (SPEC §17.2)
	if l == nil || r.HasErrors() {
		mustSayWhy(r, "the input was not read")
		rf.finish(r, stderr)
		return ExitError
	}
	if f == nil || f.write == nil {
		fmt.Fprintf(stderr, "yakbd convert: unknown output format of %s (want %s; an XKB symbols file has no suffix: -to xkb; an input of one layout is written as one file)\n", outPath, extList(true))
		return ExitUsage
	}
	if f.name != "kbdgen" && isDir(outPath) {
		fmt.Fprintf(stderr, "yakbd convert: %s is a directory; name the output file (its suffix gives the format)\n", outPath)
		return ExitUsage
	}
	if *langID != "" && !wintarget.HasLangID(l) {
		if f.name == "kbl" && !l.Adds("windows") {
			r.Warnf("cli.langid", loss.Where{}, "-langid %s is not written: the file does not add the windows output", *langID)
		} else {
			wintarget.SetLangID(l, *langID)
			r.Infof("cli.langid", loss.Where{}, "LANGID %s from -langid", *langID)
		}
	}
	if !f.writable(l, formatOfInput(in, *from), r) {
		rf.finish(r, stderr)
		return ExitError
	}
	if t := f.policyTarget(); readsBoard(t) && formatOfInput(in, *from) != "qmk" {
		if !remapFill.Apply(l, readOther, r) {
			rf.finish(r, stderr)
			return ExitError
		}
	} else if !readsBoard(t) && formatOfInput(in, *from) != "qmk" {
		unusedFill(remapFill, r)
	}
	if f.name == "kbdgen" {
		r.Merge(writeBundle(l, outPath, rf.extra()))
		if !rf.finish(r, stderr) {
			return ExitError
		}
		fmt.Fprintln(stdout, outPath)
		return ExitOK
	}
	var side []sideFile
	data, wr := f.write(l, writeOptions{extra: rf.extra(), msklc: *forMSKLC, out: outPath, side: &side})
	r.Merge(wr)
	if data == nil {
		mustSayWhy(r, "nothing was written to "+outPath)
	}
	// The files are written before the report, so that a write error is in it too.
	var written []string
	if !r.HasErrors() {
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			r.Errorf("io.write", loss.Where{File: outPath}, "%v", err)
		}
		for _, s := range side {
			if r.HasErrors() {
				break
			}
			if err := os.WriteFile(s.path, s.data, 0o644); err != nil {
				r.Errorf("io.write", loss.Where{File: s.path}, "%v", err)
			}
			written = append(written, s.path)
		}
	}
	if !rf.finish(r, stderr) {
		return ExitError
	}
	for _, p := range written {
		fmt.Fprintln(stdout, p)
	}
	return ExitOK
}

// isDir reports whether path is an existing directory: an output file there fails before the report (-o of an
// installer writes its default file name into it, target.OutFile).
func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// pinOutput reports whether path can be pin's output.
func pinOutput(path string) bool { return formatOf(path) == "kbl" }

// writePinned writes the layout a pin made.
func writePinned(l *model.Layout, r *loss.Report) []byte {
	data, wr := kbljson.Write(l)
	r.Merge(wr)
	return data
}

// argsFit checks the number of positional arguments of a command: between min and max. When it is not, it prints
// one error line (the first unexpected argument with hint, or what is missing) and then the usage once, and returns
// false; the caller exits with ExitUsage.
func argsFit(fs *flag.FlagSet, cmd string, pos []string, min, max int, missing, hint string, stderr io.Writer) bool {
	switch {
	case len(pos) > max:
		if hint != "" {
			hint = ": " + hint
		}
		fmt.Fprintf(stderr, "yakbd %s: unexpected argument %q%s\n", cmd, pos[max], hint)
	case len(pos) < min:
		fmt.Fprintf(stderr, "yakbd %s: missing %s\n", cmd, missing)
	default:
		return true
	}
	fs.Usage()
	return false
}
