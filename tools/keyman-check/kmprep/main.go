// Command kmprep prepares the cases of tools/keyman-check: it writes a copy of a .kbl.json with some loss kinds
// downgraded to warnings (a named harness step, so a case can still reach kmc where the CLDR writer stops), and
// the layout's CLDR keyboard test file (keyboardTest3), which yakbd convert does not write.
//
//	kmprep -warn cldr.positionNotInForm in.kbl.json out.kbl.json
//	kmprep -tests out-test.xml in.kbl.json
//
// MIT-0.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/yakbd/yakbd-cli/format/cldr"
	"github.com/yakbd/yakbd-cli/format/kbljson"
)

func main() {
	warn := flag.String("warn", "", "loss kinds (comma-separated) to set to \"warning\" in the copy's onLoss")
	tests := flag.String("tests", "", "write the layout's first test file as CLDR keyboardTest3 XML to this file")
	flag.Parse()
	if flag.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: kmprep [-warn KINDS] [-tests FILE] in.kbl.json [out.kbl.json]")
		os.Exit(2)
	}
	data, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	if *warn != "" {
		if flag.NArg() < 2 {
			fail(fmt.Errorf("-warn needs an output file"))
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			fail(err)
		}
		ol, _ := doc["onLoss"].(map[string]any)
		if ol == nil {
			ol = map[string]any{}
		}
		kinds, _ := ol["kinds"].(map[string]any)
		if kinds == nil {
			kinds = map[string]any{}
		}
		for _, k := range strings.Split(*warn, ",") {
			kinds[k] = "warning"
		}
		ol["kinds"] = kinds
		doc["onLoss"] = ol
		out, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(flag.Arg(1), append(out, '\n'), 0o644); err != nil {
			fail(err)
		}
	}
	if *tests != "" {
		l, r := kbljson.Read(data, flag.Arg(0))
		if r.HasErrors() || l == nil {
			fail(fmt.Errorf("%s: cannot read the layout", flag.Arg(0)))
		}
		if len(l.Tests) == 0 {
			fail(fmt.Errorf("%s has no tests", flag.Arg(0)))
		}
		x, tr := cldr.WriteTests(l.Tests[0])
		if c := tr.Codes(); len(c) > 0 {
			fmt.Fprintln(os.Stderr, "kmprep: test file losses:", strings.Join(c, " "))
		}
		if err := os.WriteFile(*tests, x, 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "kmprep:", err)
	os.Exit(1)
}
