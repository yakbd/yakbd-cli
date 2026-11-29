package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/yakbd/yakbd-cli/internal/cli"
)

// stampedVersion is the default of the `version` input of the reusable workflow build-layouts.yml. A caller that
// pins the workflow to the tag vV (or to that tag's commit SHA, which names no version) must get yakbd V,
// so the default is the tool's own version at the same commit: the commit that sets the
// version for a release (docs/release.md §2 step 1) also sets this default, and the tag points to that commit.
var stampedVersion = regexp.MustCompile(`(?m)^      version:\n(?:        [a-z]+: .*\n)*?        default: '([^']*)'`)

func TestReusableWorkflowDefaultIsToolVersion(t *testing.T) {
	b, err := os.ReadFile("../../.github/workflows/build-layouts.yml")
	if err != nil {
		t.Fatal(err)
	}
	m := stampedVersion.FindSubmatch(b)
	if m == nil {
		t.Fatal("build-layouts.yml: no default of the version input found")
	}
	if got, want := string(m[1]), cli.VersionString(); got != want {
		t.Errorf("build-layouts.yml: version input defaults to %s, the tool's version is %s: set the default to %s (docs/release.md §2)", got, want, want)
	}
}
