// Command yakbd converts, validates and compiles keyboard layouts. See internal/cli for the commands.
package main

import (
	"os"

	"github.com/yakbd/yakbd-cli/internal/cli"
)

func main() {
	n := cli.StartUpdateNotice(os.Args[1:], os.Stderr) // at most once a day, on a terminal (docs/updates.md)
	code := cli.Run(os.Args[1:], os.Stdout, os.Stderr)
	n.Finish(os.Stderr)
	os.Exit(code)
}
