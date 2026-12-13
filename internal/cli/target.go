package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/registry"
	"github.com/yakbd/yakbd-cli/target/windows/wintarget"
	"github.com/yakbd/yakbd-cli/typing"
)

// The commands that build for a target: compile, installer, pin and validate (docs/targets.md). -target picks the
// target; without it compile, installer and pin build the file's only added build target (SPEC §16, kbl D335). The
// target adds its own flags and does the work, the command line reads the layout, prints the report and writes the
// files. A target whose member the file does not add is refused (target.notAdded).

var targetArgs = map[string]string{
	"compile":   "layout",
	"installer": "layout",
	"pin":       "layout [output.kbl.json]",
	"validate":  "layout",
}

// findTarget finds -target (and validate's -windows) in args before they are parsed: the target's own flags must
// be registered first. It returns the target's name ("" for validate without either: no build check) and the
// arguments to parse. A compile -target whose value lists Windows builds (x64,wow64: its meaning before targets)
// still means -target windows -build <list>; the arguments then carry -build.
func findTarget(cmd string, args []string) (string, []string, error) {
	name, at, inline := "", -1, false
	windows := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") {
			continue
		}
		n, v, hasV := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-"), "=")
		switch {
		case n == "target":
			if !hasV {
				if i+1 >= len(args) {
					continue // the flag package reports the missing value
				}
				i++
				v = args[i]
			}
			name, at, inline = v, i, hasV
		case n == "windows" && cmd == "validate":
			b, err := strconv.ParseBool(v)
			windows = !hasV || (err == nil && b)
		}
	}
	if at < 0 {
		if windows {
			return "windows", args, nil
		}
		return "", args, nil
	}
	if _, ok := registry.Lookup(name); ok {
		if windows && name != "windows" {
			return "", nil, fmt.Errorf("-windows and -target %s disagree", name)
		}
		return name, args, nil
	}
	if cmd == "compile" {
		for _, s := range strings.Split(name, ",") {
			if wintarget.IsBuildName(s) {
				out := append([]string(nil), args...)
				if inline {
					out[at] = "-build=" + name
				} else {
					out[at-1] = "-build"
				}
				return "windows", out, nil
			}
		}
		return "", nil, fmt.Errorf("unknown target %q (known: %s; a list of Windows builds such as x64,wow64 means -target windows -build <list>)",
			name, strings.Join(registry.Names(), ", "))
	}
	return "", nil, fmt.Errorf("unknown target %q (known: %s)", name, strings.Join(registry.Names(), ", "))
}

func targetCmd(cmd string, args []string, stdout, stderr io.Writer) int {
	tname, args, err := findTarget(cmd, args)
	if err != nil {
		fmt.Fprintf(stderr, "yakbd %s: %v\n", cmd, err)
		return ExitUsage
	}
	// noTarget: a build that names no target in a file that adds no build target (target.notAdded once the layout
	// is read); tname is then only the target whose flags the command line parses with.
	noTarget := false
	if tname == "" && cmd != "validate" {
		var added []string
		tname, added = defaultTarget(cmd, args)
		switch {
		case len(added) == 1:
			tname = added[0]
		case len(added) > 1:
			fmt.Fprintf(stderr, "yakbd %s: the file adds several build targets (%s): name one with -target\n", cmd, strings.Join(added, ", "))
			return ExitUsage
		default:
			noTarget = true
		}
	}
	var t target.Target
	if tname != "" {
		t, _ = registry.Lookup(tname)
	}
	fs := newFlags(cmd, targetArgs[cmd], stderr)
	var rf reportFlags
	kind := "windowsDefault"
	if t != nil {
		kind = t.DefaultsKind()
	}
	rf.register(fs, kind)
	var accept *string
	switch cmd {
	case "validate":
		fs.String("target", "", "also check that the layout builds for this target ("+strings.Join(registry.Names(), ", ")+"): the build's report")
		fs.Bool("windows", false, "the same as -target windows")
	default:
		help := "the target to build for: " + strings.Join(registry.Names(), ", ") + "; the file must add it (targets.<target>); default: the file's only added build target"
		if cmd == "compile" {
			help += "; a list of Windows builds (x64,wow64) still means -target windows -build <list>"
		}
		fs.String("target", "", help)
	}
	if cmd == "compile" || cmd == "installer" {
		accept = fs.String("accept", "", "comma-separated loss kinds (or prefix.*) to accept for this run, on top of the file's onLoss")
	}
	if t != nil && target.LayersOf(t) != target.Hardware {
		usage := fs.Usage
		fs.Usage = func() {
			usage()
			msg := "The target %s builds an on-screen keyboard from the touch layers of the one layout given.\n"
			if target.LayersOf(t) == target.TouchOrDerived {
				msg = "The target %s builds an on-screen keyboard from the touch layers of the one layout given (or from touch\nlayers derived from its hardware layers when it has none).\n"
			}
			fmt.Fprintf(stderr, msg, tname)
		}
	}
	var c target.Command
	if t != nil {
		if c = t.Command(cmd, fs); c == nil {
			msg := ""
			if cmd == "installer" && t.Command("compile", flag.NewFlagSet("compile", flag.ContinueOnError)) != nil {
				msg = "; yakbd compile -target " + tname + " writes what the platform takes"
			}
			fmt.Fprintf(stderr, "yakbd %s: the target %s has no %s command%s\n", cmd, tname, cmd, msg)
			return ExitUsage
		}
	}
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return ExitUsage
	}
	maxArgs, hint := 1, cmd+" takes one layout"
	switch {
	case cmd == "pin":
		maxArgs, hint = 2, "pin takes a layout and the output file"
	case fs.Lookup("o") != nil:
		hint = "the output goes with -o"
	}
	if !argsFit(fs, cmd, pos, 1, maxArgs, "the layout file", hint, stderr) {
		return ExitUsage
	}
	outPath := pos[0]
	if cmd == "pin" {
		if len(pos) == 2 {
			outPath = pos[1]
		}
		if !pinOutput(outPath) {
			fmt.Fprintln(stderr, "yakbd pin: the output must be a .kbl.json file")
			return ExitUsage
		}
	}
	if c != nil {
		if err := c.Check(); err != nil {
			fmt.Fprintf(stderr, "yakbd %s: %v\n", cmd, err)
			return ExitUsage
		}
	}
	rf.input = pos[0]
	runPolicy := rf.extra()
	if accept != nil {
		runPolicy = rf.extraWith(*accept)
	}
	l, r := readLayout(pos[0], "")
	policy.Resolve(r, l, tname, runPolicy) // the kinds found while reading, under the file's policy (SPEC §17.2)
	if l == nil || r.HasErrors() {
		mustSayWhy(r, "the layout was not read")
		rf.finish(r, stderr)
		return ExitError
	}
	if noTarget {
		model.NotAdded(r, "", "yakbd "+cmd)
		rf.finish(r, stderr)
		return ExitError
	}
	// Every registered target is a member of the format; one that is not (a test's own) has no member to add.
	if tname != "" && slices.Contains(model.OutputMembers, tname) && !l.Adds(tname) {
		notAdded(r, tname, cmd+" -target "+tname, formatOf(pos[0]))
		rf.finish(r, stderr)
		return ExitError
	}
	if cmd == "validate" {
		r.Merge(typing.RunTests(l)) // the file's own tests, on the format's model (docs/commands.md)
	}
	var res *target.Result
	if c != nil {
		res = c.Run(&target.Job{Layout: l, Report: r, Policy: runPolicy, StrictPolicy: rf.extra(), ToolVersion: Version,
			ToolName: "yakbd " + VersionString(), Read: readOther})
	}
	if res != nil && res.Fail != "" {
		r.Errorf("build.failed", loss.Where{}, "%s", res.Fail)
	}
	if c != nil && cmd != "validate" && (res == nil || (cmd == "pin" && res.Layout == nil)) {
		mustSayWhy(r, "the "+tname+" "+cmd+" made nothing")
	}
	if res != nil {
		for _, f := range res.Files {
			if isDir(f.Path) {
				fmt.Fprintf(stderr, "yakbd %s: %s is a directory; name the output file\n", cmd, f.Path)
				return ExitUsage
			}
		}
	}
	// The files are written before the report, so that a write error is in it too.
	var lines []string
	if !r.HasErrors() {
		switch cmd {
		case "validate":
			lines = append(lines, pos[0]+": valid")
		case "pin":
			if pinned := writePinned(res.Layout, r); pinned != nil {
				if err := os.WriteFile(outPath, pinned, 0o644); err != nil {
					r.Errorf("io.write", loss.Where{File: outPath}, "%v", err)
				}
				lines = append(lines, outPath+": pinned")
			}
		default:
			for _, f := range res.Files {
				if err := writeFile(f.Path, f.Data, f.MkDir); err != nil {
					r.Errorf("io.write", loss.Where{File: f.Path}, "%v", err)
					break
				}
				if f.Line != "" {
					lines = append(lines, f.Line)
				}
			}
			lines = append(lines, res.Lines...)
		}
	}
	if !rf.finish(r, stderr) {
		return ExitError
	}
	for _, s := range lines {
		fmt.Fprintln(stdout, s)
	}
	return ExitOK
}

// writeFile writes one output file, its folder first when mkdir.
func writeFile(path string, data []byte, mkdir bool) error {
	if mkdir {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

// mustSayWhy gives a failed operation an error entry when its report has none (SPEC §17.1, kbl D312: a failure
// says why): what failed, as the diagnostic cli.failed.
func mustSayWhy(r *loss.Report, what string) {
	if !r.HasErrors() {
		r.Errorf("cli.failed", loss.Where{}, "%s, and no entry above says why: this is a fault of yakbd; please report it with the input", what)
	}
}

// defaultTarget finds the build targets the layout of a command line without -target adds (SPEC §16: the file's
// only added build target is the default). The target's flags are not known before the target is, so the command
// line is parsed with each target's flags in turn until one fits; that parse names the layout file, which is read.
// parsedWith is the first target whose flags fit (the command line is parsed with them when the file adds no build
// target); added is nil when no parse fits or the layout does not read (the command then reports why).
func defaultTarget(cmd string, args []string) (parsedWith string, added []string) {
	for _, t := range registry.Targets {
		fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.Usage = func() {}
		var rf reportFlags
		rf.register(fs, t.DefaultsKind())
		fs.String("target", "", "")
		if cmd == "compile" || cmd == "installer" {
			fs.String("accept", "", "")
		}
		if t.Command(cmd, fs) == nil {
			continue
		}
		pos, err := parseInterleaved(fs, args)
		if err != nil || len(pos) == 0 {
			continue
		}
		if parsedWith == "" {
			parsedWith = t.Name()
		}
		l, _ := readLayout(pos[0], "")
		if l == nil {
			return parsedWith, nil
		}
		return parsedWith, l.AddedBuildTargets()
	}
	return parsedWith, nil
}
