package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/registry"
)

// The command targets: what this tool builds and converts, for people and for programs such as the editor
// (docs/commands.md, "targets"). Everything comes from target/registry and the formats table.

// CapabilitiesFormat is the version of the JSON of `targets -json`; additive changes keep it. 2: no defaultTarget
// (a file names its targets, kbl D335); outputs, and each format's member and adds.
const CapabilitiesFormat = 2

// Capabilities is the JSON of `targets -json`.
type Capabilities struct {
	Format  int          `json:"format"`
	Tool    string       `json:"tool"`
	Outputs []OutputInfo `json:"outputs"`
	Targets []TargetInfo `json:"targets"`
	Formats []FormatInfo `json:"formats"`
	Shared  []FlagInfo   `json:"sharedFlags"`
}

// OutputInfo is one member of `targets` (SPEC §16): an output a file can add.
type OutputInfo struct {
	Name string `json:"name"`
	// Kind is "target" for a build target (-target) and "format" for a format only convert writes.
	Kind string `json:"kind"`
}

// TargetInfo is one target.
type TargetInfo struct {
	Name         string `json:"name"`
	DefaultsKind string `json:"defaultsKind"`
	// Layers is what the target builds from: "hardware", "touch" or "touchOrDerived" (docs/targets.md §5).
	Layers   string                 `json:"layers"`
	Commands map[string]CommandInfo `json:"commands"`
}

// CommandInfo is one command of a target: what it writes and its own flags.
type CommandInfo struct {
	Output  string     `json:"output,omitempty"` // "dir", "folder" or "file" (target.Output)
	Default string     `json:"default,omitempty"`
	Suffix  string     `json:"suffix,omitempty"`
	Flags   []FlagInfo `json:"flags"`
}

// FlagInfo is one flag.
type FlagInfo struct {
	Name  string `json:"name"`
	Usage string `json:"usage"`
}

// FormatInfo is one format of convert.
type FormatInfo struct {
	Name   string `json:"name"`
	Suffix string `json:"suffix,omitempty"` // empty: named only with -from / -to
	Read   bool   `json:"read"`
	Write  bool   `json:"write"`
	// Folder: the format is a folder (a kbdgen bundle); ManyLayouts: a read gives several layouts (a .kps).
	Folder      bool `json:"folder,omitempty"`
	ManyLayouts bool `json:"manyLayouts,omitempty"`
	// Member is the output a file must add for convert to write the format; Adds are the members an import of the
	// format adds to the .kbl.json it writes (SPEC §16).
	Member string   `json:"member,omitempty"`
	Adds   []string `json:"adds,omitempty"`
}

var targetCommands = []string{"compile", "installer", "pin", "validate"}

var layerNames = map[target.Layers]string{target.Hardware: "hardware", target.Touch: "touch", target.TouchOrDerived: "touchOrDerived"}

func flagsOf(fs *flag.FlagSet) []FlagInfo {
	out := []FlagInfo{}
	fs.VisitAll(func(f *flag.Flag) { out = append(out, FlagInfo{Name: f.Name, Usage: f.Usage}) })
	return out
}

// capabilities collects what the registry and the formats table say.
func capabilities() Capabilities {
	c := Capabilities{Format: CapabilitiesFormat, Tool: VersionString()}
	if Release != "" {
		c.Tool = Release
	}
	for _, m := range model.OutputMembers {
		kind := "format"
		if slices.Contains(model.BuildTargets, m) {
			kind = "target"
		}
		c.Outputs = append(c.Outputs, OutputInfo{Name: m, Kind: kind})
	}
	for _, n := range registry.Names() {
		t, _ := registry.Lookup(n)
		ti := TargetInfo{Name: n, DefaultsKind: t.DefaultsKind(), Layers: layerNames[target.LayersOf(t)], Commands: map[string]CommandInfo{}}
		for _, cmd := range targetCommands {
			fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
			if t.Command(cmd, fs) == nil {
				continue
			}
			o := t.Output(cmd)
			ti.Commands[cmd] = CommandInfo{Output: o.Kind, Default: o.Default, Suffix: o.Suffix, Flags: flagsOf(fs)}
		}
		c.Targets = append(c.Targets, ti)
	}
	for _, f := range formats {
		c.Formats = append(c.Formats, FormatInfo{Name: f.name, Suffix: f.ext, Read: f.read != nil || f.readMany != nil,
			Write: f.write != nil, Folder: f.name == "kbdgen", ManyLayouts: f.readMany != nil, Member: f.target, Adds: f.adds})
	}
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	var rf reportFlags
	rf.register(fs, "<target>Default")
	c.Shared = flagsOf(fs)
	return c
}

func targetsCmd(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("targets", "", stderr)
	asJSON := fs.Bool("json", false, "print the list as one JSON object (docs/commands.md)")
	layout := fs.String("layout", "", "list instead the outputs this layout file adds (targets.<member>), one per line: the member and \"target\" or \"format\"")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if *layout != "" {
		if !argsFit(fs, "targets", fs.Args(), 0, 0, "", "-layout names the file", stderr) {
			return ExitUsage
		}
		return addedCmd(*layout, *asJSON, stdout, stderr)
	}
	if !argsFit(fs, "targets", fs.Args(), 0, 0, "", "targets takes no arguments", stderr) {
		return ExitUsage
	}
	c := capabilities()
	if *asJSON {
		e := json.NewEncoder(stdout)
		e.SetEscapeHTML(false)
		e.SetIndent("", "  ")
		e.Encode(c)
		return ExitOK
	}
	for _, t := range c.Targets {
		name := t.Name
		var parts []string
		for _, cmd := range targetCommands {
			ci, ok := t.Commands[cmd]
			if !ok {
				continue
			}
			s := cmd
			switch ci.Output {
			case "dir":
				s += ": into a folder"
			case "folder":
				s += ": a folder " + ci.Default
			case "file":
				s += ": " + ci.Default
			}
			parts = append(parts, s)
		}
		from := map[string]string{"hardware": "hardware layers", "touch": "touch layers", "touchOrDerived": "touch layers, or derived from hardware"}[t.Layers]
		fmt.Fprintf(stdout, "%s\tfrom %s\t%s\n", name, from, strings.Join(parts, "; "))
	}
	fmt.Fprintf(stdout, "convert reads: %s\nconvert writes: %s\n", formatList(false), formatList(true))
	return ExitOK
}

// Added is the JSON of `targets -layout <file> -json`: the outputs the file adds (SPEC §16), in schema order.
type Added struct {
	Layout       string   `json:"layout"`
	Outputs      []string `json:"outputs"`
	BuildTargets []string `json:"buildTargets"`
}

// addedCmd lists the outputs a layout file adds; a file that does not read gets its report and exit 1.
func addedCmd(path string, asJSON bool, stdout, stderr io.Writer) int {
	l, r := readLayout(path, "")
	if l == nil || r.HasErrors() {
		mustSayWhy(r, "the layout was not read")
		fmt.Fprint(stderr, r.Summary())
		return ExitError
	}
	a := Added{Layout: path, Outputs: append([]string{}, l.Added()...), BuildTargets: append([]string{}, l.AddedBuildTargets()...)}
	if asJSON {
		e := json.NewEncoder(stdout)
		e.SetEscapeHTML(false)
		e.SetIndent("", "  ")
		e.Encode(a)
		return ExitOK
	}
	for _, m := range a.Outputs {
		kind := "format"
		if slices.Contains(a.BuildTargets, m) {
			kind = "target"
		}
		fmt.Fprintf(stdout, "%s\t%s\n", m, kind)
	}
	return ExitOK
}
