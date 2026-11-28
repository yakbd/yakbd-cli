package cli

import (
	"bytes"
	"encoding/json"
	"flag"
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
	if c.Format != CapabilitiesFormat || c.Default != registry.Default || len(c.Shared) == 0 {
		t.Errorf("header %+v", c)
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

// TestTargetOutputs: what each target says its commands write (target.Output) agrees with their -o and -runtime
// flags, so the list cannot go stale.
func TestTargetOutputs(t *testing.T) {
	for _, tg := range registry.Targets {
		for _, cmd := range targetCommands {
			fs := flag.NewFlagSet("", flag.ContinueOnError)
			c := tg.Command(cmd, fs)
			o := tg.Output(cmd)
			where := tg.Name() + " " + cmd
			of, rf := fs.Lookup("o"), fs.Lookup("runtime")
			if c == nil || of == nil {
				if o != (target.Output{}) {
					t.Errorf("%s: an Output %+v without -o", where, o)
				}
				continue
			}
			u := of.Usage
			switch o.Kind {
			case "dir":
				if !strings.Contains(u, "directory") || of.DefValue != o.Default {
					t.Errorf("%s: dir %q, -o %q default %q", where, o.Default, u, of.DefValue)
				}
			case "folder", "file":
				if strings.Contains(u, "directory") || (o.Kind == "folder") != strings.Contains(u, "folder") ||
					!strings.Contains(u, "(default "+o.Default+")") {
					t.Errorf("%s: %s %q, -o %q", where, o.Kind, o.Default, u)
				}
				if o.Kind == "file" && (o.Suffix == "" || !strings.HasSuffix(o.Default, o.Suffix)) {
					t.Errorf("%s: suffix %q of %q", where, o.Suffix, o.Default)
				}
			default:
				t.Errorf("%s: kind %q", where, o.Kind)
			}
			switch {
			case rf == nil && o.Runtime != "", rf != nil && o.Runtime == "":
				t.Errorf("%s: runtime %q, flag %v", where, o.Runtime, rf != nil)
			case rf != nil && (o.Runtime == "folder") != strings.Contains(rf.Usage, "folder"):
				t.Errorf("%s: runtime %q, -runtime %q", where, o.Runtime, rf.Usage)
			}
		}
	}
}
