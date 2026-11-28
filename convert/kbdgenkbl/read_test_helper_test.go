package kbdgenkbl

import (
	"testing/fstest"

	"github.com/yakbd/yakbd-cli/format/kbdgen"
)

// readFiles reads a bundle from its files (Bundle.Files).
func readFiles(files map[string][]byte) (*kbdgen.Bundle, error) {
	m := fstest.MapFS{}
	for p, b := range files {
		m[p] = &fstest.MapFile{Data: b}
	}
	return kbdgen.Read(m)
}
