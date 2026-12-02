package cli

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/target/registry"
)

// TestArgumentCount: every command answers a wrong number of arguments with one error line, then its usage once,
// and exit code 2.
func TestArgumentCount(t *testing.T) {
	type tc struct {
		args  []string
		first string // the first line of stderr
	}
	cases := []tc{
		{[]string{"convert", example, "out.kbl.json", "more"}, `yakbd convert: unexpected argument "more": convert takes an input and an output file`},
		{[]string{"convert", example, "-o", "out.kbl.json", "more"}, `yakbd convert: unexpected argument "more": -o already names the output`},
		{[]string{"convert", example}, `yakbd convert: missing the output file (a second argument, or -o)`},
		{[]string{"convert"}, `yakbd convert: missing the input and the output file`},
		{[]string{"validate", example, "more"}, `yakbd validate: unexpected argument "more": validate takes one layout`},
		{[]string{"validate"}, `yakbd validate: missing the layout file`},
		{[]string{"pin", example, "out.kbl.json", "more"}, `yakbd pin: unexpected argument "more": pin takes a layout and the output file`},
		{[]string{"targets", "more"}, `yakbd targets: unexpected argument "more": targets takes no arguments`},
		{[]string{"version", "more"}, `yakbd version: unexpected argument "more": version takes no arguments`},
	}
	for _, name := range registry.Names() {
		for _, cmd := range []string{"compile", "installer"} {
			if code, _, _ := run(cmd, "-target", name, "-h"); code != ExitOK && code != ExitUsage {
				continue
			}
			cases = append(cases,
				tc{[]string{cmd, "-target", name, "-q", example, "somefolder/"}, `yakbd ` + cmd + `: unexpected argument "somefolder/": the output goes with -o`},
				tc{[]string{cmd, "-target", name}, `yakbd ` + cmd + `: missing the layout file`})
		}
	}
	checked := 0
	for _, c := range cases {
		code, out, se := run(c.args...)
		if strings.Contains(se, "has no") && strings.Contains(se, "command") {
			continue // a target without this command
		}
		lines := strings.Split(se, "\n")
		if code != ExitUsage || out != "" || lines[0] != c.first {
			t.Errorf("%v: exit %d, first line %q, want %q", c.args, code, lines[0], c.first)
			continue
		}
		checked++
		if !strings.HasPrefix(lines[1], "usage: yakbd ") || strings.Count(se, "usage: ") != 1 {
			t.Errorf("%v: the usage should follow once:\n%s", c.args, se)
		}
		if n := strings.Count(se, "\n  -q"); strings.Contains(se, "  -q") && n != 1 {
			t.Errorf("%v: flag -q listed %d times:\n%s", c.args, n, se)
		}
	}
	if checked < 20 {
		t.Errorf("only %d cases checked", checked)
	}
}
