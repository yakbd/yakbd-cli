package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/registry"
)

// The command targets: what this tool builds and converts, for people and for programs such as the editor
// (docs/commands.md, "targets"). Everything comes from target/registry and the formats table.

// CapabilitiesFormat is the version of the JSON of `targets -json`; additive changes keep it.
const CapabilitiesFormat = 1

// Capabilities is the JSON of `targets -json`.
type Capabilities struct {
	Format  int          `json:"format"`
	Tool    string       `json:"tool"`
	Default string       `json:"defaultTarget"`
	Targets []TargetInfo `json:"targets"`
	Formats []FormatInfo `json:"formats"`
	Shared  []FlagInfo   `json:"sharedFlags"`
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
	Runtime string     `json:"runtime,omitempty"` // "file" or "folder" when -runtime applies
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
	c := Capabilities{Format: CapabilitiesFormat, Tool: VersionString(), Default: registry.Default}
	if Release != "" {
		c.Tool = Release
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
			ti.Commands[cmd] = CommandInfo{Output: o.Kind, Default: o.Default, Suffix: o.Suffix, Runtime: o.Runtime, Flags: flagsOf(fs)}
		}
		c.Targets = append(c.Targets, ti)
	}
	for _, f := range formats {
		c.Formats = append(c.Formats, FormatInfo{Name: f.name, Suffix: f.ext, Read: f.read != nil || f.readMany != nil,
			Write: f.write != nil, Folder: f.name == "kbdgen", ManyLayouts: f.readMany != nil})
	}
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	var rf reportFlags
	rf.register(fs, "<target>Default")
	c.Shared = flagsOf(fs)
	return c
}

func targetsCmd(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("targets", "", stderr)
	asJSON := fs.Bool("json", false, "print JSON for programs (docs/commands.md)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fs.Usage()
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
		if name == c.Default {
			name += " (the default)"
		}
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
			if ci.Runtime != "" {
				s += ", -runtime " + ci.Runtime
			}
			parts = append(parts, s)
		}
		from := map[string]string{"hardware": "hardware layers", "touch": "touch layers", "touchOrDerived": "touch layers, or derived from hardware"}[t.Layers]
		fmt.Fprintf(stdout, "%s\tfrom %s\t%s\n", name, from, strings.Join(parts, "; "))
	}
	fmt.Fprintf(stdout, "convert reads: %s\nconvert writes: %s\n", formatList(false), formatList(true))
	return ExitOK
}
