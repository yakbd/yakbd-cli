package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/registry"
)

// TestTargetsJSON: `targets -json` lists every target of the registry with the commands it has, and every format.
func TestTargetsJSON(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"targets", "-json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var c Capabilities
	if err := json.Unmarshal(out.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if c.Format != CapabilitiesFormat || len(c.Shared) == 0 || len(c.Outputs) != 17 {
		t.Errorf("header %+v", c)
	}
	// every build target is an output of kind "target"
	for _, n := range registry.Names() {
		if !slices.Contains(c.Outputs, OutputInfo{Name: n, Kind: "target"}) {
			t.Errorf("target %s is not an output of kind target: %v", n, c.Outputs)
		}
	}
	if len(c.Targets) != len(registry.Targets) {
		t.Fatalf("%d targets, registry %d", len(c.Targets), len(registry.Targets))
	}
	for _, ti := range c.Targets {
		tg, ok := registry.Lookup(ti.Name)
		if !ok {
			t.Fatalf("unknown target %s", ti.Name)
		}
		for _, cmd := range targetCommands {
			_, listed := ti.Commands[cmd]
			if has := tg.Command(cmd, flag.NewFlagSet("", flag.ContinueOnError)) != nil; has != listed {
				t.Errorf("%s %s: listed %v, has %v", ti.Name, cmd, listed, has)
			}
		}
	}
	if len(c.Formats) != len(formats) {
		t.Errorf("%d formats, table %d", len(c.Formats), len(formats))
	}
	if code := Run([]string{"targets", "x"}, &out, &errb); code != ExitUsage {
		t.Errorf("an argument: exit %d", code)
	}
}

// TestTargetOutputs: what each target says its commands write (target.Output) agrees with their -o flag,
// so the list cannot go stale; no command takes -runtime any more (the keyboard sources are part of yakbd).
func TestTargetOutputs(t *testing.T) {
	for _, tg := range registry.Targets {
		for _, cmd := range targetCommands {
			fs := flag.NewFlagSet("", flag.ContinueOnError)
			c := tg.Command(cmd, fs)
			o := tg.Output(cmd)
			where := tg.Name() + " " + cmd
			of := fs.Lookup("o")
			if c == nil || of == nil {
				if o != (target.Output{}) {
					t.Errorf("%s: an Output %+v without -o", where, o)
				}
				continue
			}
			u := of.Usage
			switch o.Kind {
			case "dir":
				if !strings.HasPrefix(u, "output directory") || of.DefValue != o.Default {
					t.Errorf("%s: dir %q, -o %q default %q", where, o.Default, u, of.DefValue)
				}
			case "folder", "file":
				if strings.HasPrefix(u, "output directory") || (o.Kind == "folder") != strings.Contains(u, "folder") ||
					!strings.Contains(u, "(default "+o.Default+")") {
					t.Errorf("%s: %s %q, -o %q", where, o.Kind, o.Default, u)
				}
				if o.Kind == "file" && (o.Suffix == "" || !strings.HasSuffix(o.Default, o.Suffix)) {
					t.Errorf("%s: suffix %q of %q", where, o.Suffix, o.Default)
				}
			default:
				t.Errorf("%s: kind %q", where, o.Kind)
			}
			if fs.Lookup("runtime") != nil {
				t.Errorf("%s: a -runtime flag", where)
			}
		}
	}
}
